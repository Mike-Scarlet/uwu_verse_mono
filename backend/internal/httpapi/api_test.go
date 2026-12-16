// 七个读接口的集成测试，第 4 步的完成标志。打的是整条链路：契约校验、生成的骨架、业务层、
// 真的 PostgreSQL。数据是 backend/db/seed/ 的样例数据，各边界情况的 id 写在它的头注释里。
//
// 每个响应都过一遍契约校验（D40）：状态码契约里得有、Content-Type 得对、body 得合 schema。
// 光能编译只说明实现和契约的类型对得上，值对不上要靠这里。
package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	legacyrouter "github.com/getkin/kin-openapi/routers/legacy"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	"github.com/mike-scarlet/uwuverse-backend/internal/httpapi"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
	"github.com/mike-scarlet/uwuverse-backend/internal/logic"
	"github.com/mike-scarlet/uwuverse-backend/internal/testdb"
)

// imageBaseURL 是测试里图床的对外地址。缩略图的完整地址都该是它拼上 key。
const imageBaseURL = "http://img.test"

var (
	router http.Handler
	// spec 用来校验响应，和路由用的是同一份嵌进二进制的契约
	spec routers.Router
	pool *pgxpool.Pool
)

func TestMain(m *testing.M) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	var err error
	pool, err = testdb.Setup(ctx)
	must(err, "准备测试库")

	router, err = httpapi.NewRouter(logic.New(db.New(pool), imageBaseURL))
	must(err, "装配接口")

	doc, err := gen.GetSpec()
	must(err, "读契约")
	spec, err = legacyrouter.NewRouter(doc)
	must(err, "按契约建校验用的路由")

	code := m.Run()
	pool.Close()
	os.Exit(code)
}

func must(err error, what string) {
	if err != nil {
		fmt.Fprintln(os.Stderr, what+"失败：", err)
		os.Exit(1)
	}
}

// ── 工具 ──────────────────────────────────────────────────────

// call 发一个 GET，断言状态码，校验响应合不合契约，返回响应体。
func call(t testing.TB, path string, wantStatus int) []byte {
	t.Helper()
	req, rec := doGet(path)
	if rec.Code != wantStatus {
		t.Fatalf("GET %s：状态码 = %d，要 %d。响应体：%s", path, rec.Code, wantStatus, rec.Body.String())
	}
	if err := specError(req, rec); err != nil {
		t.Fatalf("GET %s：响应不合契约：%v。响应体：%s", path, err, rec.Body.String())
	}
	return rec.Body.Bytes()
}

func doGet(path string) (*http.Request, *httptest.ResponseRecorder) {
	req := httptest.NewRequest(http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return req, rec
}

// callError 打一个预期出错的请求，断言状态码和业务码。错误体同样要合契约，所以也得是 JSON：
// 生成的骨架默认回的纯文本在这里过不了。
func callError(t testing.TB, path string, wantStatus, wantCode int) {
	t.Helper()
	body := call(t, path, wantStatus)
	var got gen.Error
	decode(t, path, body, &got)
	if got.Code != wantCode {
		t.Fatalf("GET %s：业务码 = %d，要 %d。响应体：%s", path, got.Code, wantCode, body)
	}
}

// specError 拿契约校验一个响应（D40）。契约里只有 GET，HEAD 的响应照 GET 的找。
func specError(req *http.Request, rec *httptest.ResponseRecorder) error {
	if req.Method == http.MethodHead {
		probe := req.Clone(req.Context())
		probe.Method = http.MethodGet
		req = probe
	}
	route, pathParams, err := spec.FindRoute(req)
	if err != nil {
		return fmt.Errorf("契约里没有这条路径: %w", err)
	}
	opts := &openapi3filter.Options{
		AuthenticationFunc:    openapi3filter.NoopAuthenticationFunc,
		IncludeResponseStatus: true, // 契约里没写的状态码也算错
	}
	return openapi3filter.ValidateResponse(context.Background(), &openapi3filter.ResponseValidationInput{
		RequestValidationInput: &openapi3filter.RequestValidationInput{
			Request:    req,
			PathParams: pathParams,
			Route:      route,
			Options:    opts,
		},
		Status:  rec.Code,
		Header:  rec.Header(),
		Body:    io.NopCloser(bytes.NewReader(rec.Body.Bytes())),
		Options: opts,
	})
}

func decode(t testing.TB, path string, body []byte, v any) {
	t.Helper()
	if err := json.Unmarshal(body, v); err != nil {
		t.Fatalf("GET %s：响应体解不开：%v。响应体：%s", path, err, body)
	}
}

// wantSlice 断言一个数组字段，顺序也要一样。want 一项都不给就是要 []：接口不能回 null，
// 所以拿一个空的切片去比（变长参数一项都不传时，拿到的是 nil，和空切片比不相等）。
func wantSlice[T any](t testing.TB, what string, got []T, want ...T) {
	t.Helper()
	if len(want) == 0 {
		want = []T{}
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s = %+v，要 %+v", what, got, want)
	}
}

// assertOldestLastByCreatedAt 核对一串媒体卡片的顺序：收录得晚的在前，同一时间 id 大的在前。
func assertOldestLastByCreatedAt(t testing.TB, cards []gen.MediaCard) {
	t.Helper()
	for i := 1; i < len(cards); i++ {
		prev, cur := cards[i-1], cards[i]
		a, b := prev.CreatedAt, cur.CreatedAt
		switch {
		case a.Before(b):
			t.Fatalf("媒体 %d 比排在它后面的媒体 %d 收录得早", prev.ID, cur.ID)
		case a.Equal(b) && prev.ID <= cur.ID:
			t.Fatalf("媒体 %d 和 %d 同一时间收录，要 id 大的在前", prev.ID, cur.ID)
		}
	}
}

// wantString 断言一个可空的字符串字段：want 是空串就是要 null。
func wantString(t testing.TB, what string, got *string, want string) {
	t.Helper()
	switch {
	case want == "" && got != nil:
		t.Fatalf("%s = %q，要 null", what, *got)
	case want != "" && (got == nil || *got != want):
		t.Fatalf("%s = %v，要 %q", what, got, want)
	}
}

// sortKey 是「最新」排序用的时刻：有发布时间按发布时间，没有按收录时间（D29）。
func sortKey(u gen.ScriptUnitBlock) time.Time {
	if u.PublishedAt != nil {
		return *u.PublishedAt
	}
	return u.CreatedAt
}

// assertNewestFirst 核对一串脚本单元的顺序：新的在前，同一时间 id 大的在前（D29）。
func assertNewestFirst(t testing.TB, units []gen.ScriptUnitBlock) {
	t.Helper()
	for i := 1; i < len(units); i++ {
		prev, cur := units[i-1], units[i]
		a, b := sortKey(prev), sortKey(cur)
		switch {
		case a.Before(b):
			t.Fatalf("单元 %d 比排在它后面的单元 %d 旧", prev.ID, cur.ID)
		case a.Equal(b) && prev.ID <= cur.ID:
			t.Fatalf("单元 %d 和 %d 同一时间，要 id 大的在前", prev.ID, cur.ID)
		}
	}
}

// allScriptUnits 把首页的「最新」翻完，顺带核对每页的翻页数字。
func allScriptUnits(t testing.TB) []gen.ScriptUnitBlock {
	t.Helper()
	// 样例数据里 118 个单元，隐藏的单元 10 和脚本创作者隐藏了的单元 11 不算
	const total = 116
	var all []gen.ScriptUnitBlock
	for page := 1; ; page++ {
		path := fmt.Sprintf("/api/script_units?page=%d", page)
		var got gen.ScriptUnitPage
		decode(t, path, call(t, path, 200), &got)
		if got.Page != page || got.PageSize != 50 || got.TotalItems != total || got.TotalPages != 3 {
			t.Fatalf("第 %d 页的翻页数字不对：page=%d page_size=%d total_items=%d total_pages=%d",
				page, got.Page, got.PageSize, got.TotalItems, got.TotalPages)
		}
		all = append(all, got.Items...)
		if page == got.TotalPages {
			if len(all) != total {
				t.Fatalf("翻完共 %d 条，要 %d 条", len(all), total)
			}
			return all
		}
	}
}

// ── 契约校验自己 ──────────────────────────────────────────────

// 契约校验得会报错，不然每个用例里的校验就是走形式。拿几份故意写坏的响应喂给它。
func TestSpecCheckCatchesBadResponses(t *testing.T) {
	const good = `{"id":1,"title":"x","media_type":"video","thumbnail_url":null,"created_at":"2026-12-12T00:00:00Z",` +
		`"tags":[],"media_creator":{"id":1,"name":"a","homepage_url":null,"platforms":[]},"downloads":[],"script_units":[]}`
	const prefix = `{"id":1,"title":"x","media_type":"video","thumbnail_url":null,"created_at":"2026-12-12T00:00:00Z",` +
		`"tags":[],"media_creator":{"id":1,"name":"a","homepage_url":null,"platforms":[]},"downloads":[],`

	bad := []struct {
		name   string
		status int
		ctype  string
		body   string
	}{
		{"时间格式不对", 200, "application/json", strings.Replace(good, "2026-12-12T00:00:00Z", "yesterday", 1)},
		{"空数组回成了 null", 200, "application/json", strings.Replace(good, `"tags":[]`, `"tags":null`, 1)},
		{"缺必填的字段", 200, "application/json", `{"id":1}`},
		{"枚举以外的值", 200, "application/json", strings.Replace(good, `"video"`, `"hologram"`, 1)},
		{"字段的类型不对", 200, "application/json", strings.Replace(good, `{"id":1,`, `{"id":"1",`, 1)},
		{"嵌套的块里写坏了", 200, "application/json", prefix + `"script_units":[{"id":2,"created_at":"x","published_at":null,"script_kinds":[],"script_creator":{"id":1,"name":"a","homepage_url":null,"platforms":[]},"media":{"id":1},"posts":[]}]}`},
		{"契约里没有的状态码", 201, "application/json", good},
		{"Content-Type 不对", 200, "text/plain", good},
	}
	for _, b := range bad {
		t.Run(b.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/api/media/1", nil)
			rec := httptest.NewRecorder()
			rec.Header().Set("Content-Type", b.ctype)
			rec.WriteHeader(b.status)
			rec.Body.WriteString(b.body)
			if err := specError(req, rec); err == nil {
				t.Fatalf("这份响应不合契约，校验却没有报出来：%d %s", b.status, b.body)
			}
		})
	}
}

// ── 媒体创作者 ────────────────────────────────────────────────

func TestGetMediaCreator(t *testing.T) {
	t.Run("有主页和一个平台入口", func(t *testing.T) {
		var got gen.CreatorSummary
		decode(t, "/api/media_creators/1", call(t, "/api/media_creators/1", 200), &got)
		if got.ID != 1 || got.Name != "Alice Studio" {
			t.Fatalf("拿到了 %+v", got)
		}
		wantString(t, "homepage_url", got.HomepageURL, "https://fantia.example/alice")
		wantSlice(t, "platforms", got.Platforms, gen.PlatformLink{Platform: "fantia", URL: "https://fantia.example/fanclubs/1001"})
	})

	t.Run("没有主页也没有平台入口", func(t *testing.T) {
		// media_creator 5：要回 null 和 []，不能回 null 数组，也不能把字段丢了
		var got gen.CreatorSummary
		decode(t, "/api/media_creators/5", call(t, "/api/media_creators/5", 200), &got)
		wantString(t, "homepage_url", got.HomepageURL, "")
		if got.Platforms == nil {
			t.Fatal("platforms 是 null，要 []")
		}
		wantSlice(t, "platforms", got.Platforms)
	})

	t.Run("隐藏的创作者当作不存在", func(t *testing.T) {
		callError(t, "/api/media_creators/4", 404, 40401)
	})

	t.Run("没有这位创作者", func(t *testing.T) {
		callError(t, "/api/media_creators/9999", 404, 40401)
	})
}

func TestListMediaCreatorMedia(t *testing.T) {
	const path = "/api/media_creators/1/media"

	var first gen.MediaCardPage
	decode(t, path, call(t, path, 200), &first)

	t.Run("第一页", func(t *testing.T) {
		// Alice 名下 63 个媒体：每页 50 条，共 2 页
		if first.Page != 1 || first.PageSize != 50 || first.TotalItems != 63 || first.TotalPages != 2 || len(first.Items) != 50 {
			t.Fatalf("page=%d page_size=%d total_items=%d total_pages=%d items=%d",
				first.Page, first.PageSize, first.TotalItems, first.TotalPages, len(first.Items))
		}
	})

	t.Run("页码缺省是 1", func(t *testing.T) {
		withPage := call(t, path+"?page=1", 200)
		if !bytes.Equal(withPage, call(t, path, 200)) {
			t.Fatal("带 page=1 和不带 page 返回的不一样")
		}
	})

	t.Run("按收录时间倒序，最新的在前", func(t *testing.T) {
		// 批量的媒体 id 越大收录得越早：这页是 13 到 62，最前是 13，最后是 62
		for _, want := range []struct{ index, id int }{{0, 13}, {1, 14}, {2, 15}, {47, 60}, {48, 61}, {49, 62}} {
			if got := first.Items[want.index].ID; got != int64(want.id) {
				t.Fatalf("第 %d 张是媒体 %d，要 %d", want.index, got, want.id)
			}
		}
		assertOldestLastByCreatedAt(t, first.Items)
	})

	t.Run("最后一页", func(t *testing.T) {
		var last gen.MediaCardPage
		decode(t, path, call(t, path+"?page=2", 200), &last)
		if last.Page != 2 || len(last.Items) != 13 || last.TotalItems != 63 || last.TotalPages != 2 {
			t.Fatalf("page=%d items=%d total_items=%d total_pages=%d",
				last.Page, len(last.Items), last.TotalItems, last.TotalPages)
		}
		// 63 个减去第一页的 50 个：63–72 这 10 个，加上更早收录的手写的 9、2、1
		for i := 0; i < 10; i++ {
			if got := last.Items[i].ID; got != int64(63+i) {
				t.Fatalf("最后一页第 %d 张是媒体 %d，要 %d", i, got, 63+i)
			}
		}
		for i, want := range []int64{9, 2, 1} {
			if got := last.Items[10+i].ID; got != want {
				t.Fatalf("最后一页第 %d 张是媒体 %d，要 %d", 10+i, got, want)
			}
		}
	})

	t.Run("卡片的内容", func(t *testing.T) {
		card := first.Items[0]
		if card.ID != 13 || card.Title != "Sample Work 013" || card.MediaType != gen.Video {
			t.Fatalf("拿到了 id=%d title=%q media_type=%q", card.ID, card.Title, card.MediaType)
		}
		// 库里存的是 key thumbs/sample-013.jpg，域名由 Go 拼上（D31）
		wantString(t, "thumbnail_url", card.ThumbnailURL, imageBaseURL+"/thumbs/sample-013.jpg")
		wantSlice(t, "tags", card.Tags, gen.Tag{ID: 7, Name: "Japanese"})
		if card.CreatedAt.IsZero() {
			t.Fatal("created_at 是空的")
		}
		// 带着媒体创作者摘要，链回媒体创作者页用
		if card.MediaCreator.ID != 1 || card.MediaCreator.Name != "Alice Studio" {
			t.Fatalf("media_creator = %+v", card.MediaCreator)
		}
		wantSlice(t, "platforms", card.MediaCreator.Platforms, gen.PlatformLink{Platform: "fantia", URL: "https://fantia.example/fanclubs/1001"})
	})

	t.Run("隐藏的媒体不出现", func(t *testing.T) {
		// Carol 名下 23 个媒体，media 8 隐藏，剩 22 个，一页装得下
		var got gen.MediaCardPage
		const p = "/api/media_creators/3/media"
		decode(t, p, call(t, p, 200), &got)
		if got.TotalItems != 22 || got.TotalPages != 1 || len(got.Items) != 22 {
			t.Fatalf("total_items=%d total_pages=%d items=%d，要 22、1、22", got.TotalItems, got.TotalPages, len(got.Items))
		}
		for _, card := range got.Items {
			if card.ID == 8 {
				t.Fatal("隐藏的 media 8 出现在列表里")
			}
		}
		// 最后一张是 media 6，它缺缩略图：要回 null
		wantString(t, "最后一张的 thumbnail_url", got.Items[21].ThumbnailURL, "")
		if got.Items[21].ID != 6 {
			t.Fatalf("最后一张是媒体 %d，要 6", got.Items[21].ID)
		}
	})

	t.Run("名下一个媒体都没有", func(t *testing.T) {
		// 列表本来是空的：第 1 页照常返回，只是没有条目（D52）
		const p = "/api/media_creators/6/media"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		if got.Page != 1 || got.PageSize != 50 || got.TotalItems != 0 || got.TotalPages != 0 {
			t.Fatalf("page=%d page_size=%d total_items=%d total_pages=%d", got.Page, got.PageSize, got.TotalItems, got.TotalPages)
		}
		if got.Items == nil {
			t.Fatal("items 是 null，要 []")
		}
	})

	t.Run("翻出范围", func(t *testing.T) {
		callError(t, path+"?page=3", 404, 40402) // 63 个只有 2 页
		// 本来就是空的列表，第 2 页就没有了
		callError(t, "/api/media_creators/6/media?page=2", 404, 40402)
		// 很大的页码也得是「翻出范围」，不能在算偏移的时候溢出成别的结果
		callError(t, path+"?page=9223372036854775807", 404, 40402)
	})

	t.Run("隐藏的创作者当作不存在，不是页码超出范围", func(t *testing.T) {
		callError(t, "/api/media_creators/4/media", 404, 40401)
	})
}

// ── 脚本创作者 ────────────────────────────────────────────────

func TestGetScriptCreator(t *testing.T) {
	t.Run("两个平台，按平台名升序", func(t *testing.T) {
		var got gen.CreatorSummary
		decode(t, "/api/script_creators/1", call(t, "/api/script_creators/1", 200), &got)
		if got.ID != 1 || got.Name != "Dave Scripts" {
			t.Fatalf("拿到了 %+v", got)
		}
		wantString(t, "homepage_url", got.HomepageURL, "https://dave-scripts.example")
		wantSlice(t, "platforms", got.Platforms,
			gen.PlatformLink{Platform: "fanbox", URL: "https://dave.fanbox.example/"},
			gen.PlatformLink{Platform: "fantia", URL: "https://fantia.example/fanclubs/4001"},
		)
	})

	t.Run("没抓到主页地址的平台不列", func(t *testing.T) {
		// script_creator 4：fanbox 上只有作者 id，主页还是空的
		var got gen.CreatorSummary
		decode(t, "/api/script_creators/4", call(t, "/api/script_creators/4", 200), &got)
		wantString(t, "homepage_url", got.HomepageURL, "https://grace.example")
		wantSlice(t, "platforms", got.Platforms)
	})

	t.Run("没有主页也没有平台入口", func(t *testing.T) {
		var got gen.CreatorSummary
		decode(t, "/api/script_creators/3", call(t, "/api/script_creators/3", 200), &got)
		wantString(t, "homepage_url", got.HomepageURL, "")
		wantSlice(t, "platforms", got.Platforms)
	})

	t.Run("隐藏的创作者当作不存在", func(t *testing.T) {
		callError(t, "/api/script_creators/5", 404, 40401)
	})
}

func TestListScriptCreatorMedia(t *testing.T) {
	const path = "/api/script_creators/1/media"

	var first gen.MediaCardPage
	decode(t, path, call(t, path, 200), &first)

	t.Run("第一页", func(t *testing.T) {
		// Dave 写过 65 个媒体：每页 50 条，共 2 页
		if first.Page != 1 || first.PageSize != 50 || first.TotalItems != 65 || first.TotalPages != 2 || len(first.Items) != 50 {
			t.Fatalf("page=%d page_size=%d total_items=%d total_pages=%d items=%d",
				first.Page, first.PageSize, first.TotalItems, first.TotalPages, len(first.Items))
		}
	})

	t.Run("按脚本的发布时间倒序", func(t *testing.T) {
		// 最靠前的是单元 12 的媒体 12：它那条 post 没有发布时间，按收录时间算，反而是最新的。
		// 后面是批量的单元 13、14…
		for i, want := range []int64{12, 13, 14} {
			if got := first.Items[i].ID; got != want {
				t.Fatalf("第 %d 张是媒体 %d，要 %d", i, got, want)
			}
		}
	})

	t.Run("最后一页", func(t *testing.T) {
		var last gen.MediaCardPage
		decode(t, path, call(t, path+"?page=2", 200), &last)
		if last.Page != 2 || len(last.Items) != 15 || last.TotalItems != 65 {
			t.Fatalf("page=%d items=%d total_items=%d", last.Page, len(last.Items), last.TotalItems)
		}
		// 批量的到 72 为止；再往后是手写的，发布时间一个比一个早
		for _, want := range []struct {
			index int
			id    int64
		}{{0, 62}, {10, 72}, {11, 6}, {12, 3}, {13, 2}, {14, 1}} {
			if got := last.Items[want.index].ID; got != want.id {
				t.Fatalf("最后一页第 %d 张是媒体 %d，要 %d", want.index, got, want.id)
			}
		}
	})

	t.Run("同一时间，单元 id 大的在前", func(t *testing.T) {
		// Erin 的单元 5 和 6 是同一条合集帖，发布时间相同。她的 24 个媒体一页装得下：
		// 这两个排在倒数第二、第三（单元 id 大的 6 在前），最早的是单元 3 的 media 2
		const p = "/api/script_creators/2/media"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		if len(got.Items) != 24 {
			t.Fatalf("items = %d，要 24", len(got.Items))
		}
		for i, want := range []int64{5, 4, 2} {
			if got := got.Items[21+i].ID; got != want {
				t.Fatalf("第 %d 张是媒体 %d，要 %d", 21+i, got, want)
			}
		}
	})

	t.Run("隐藏的单元不算他写过", func(t *testing.T) {
		// Frank 在 media 9 上的单元 10 隐藏了，media 9 不该出现在他的列表里
		const p = "/api/script_creators/3/media"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		if got.TotalItems != 20 || len(got.Items) != 20 {
			t.Fatalf("total_items=%d items=%d，要 20、20", got.TotalItems, len(got.Items))
		}
		for _, card := range got.Items {
			if card.ID == 9 {
				t.Fatal("media 9 的那个单元是隐藏的，却出现在列表里")
			}
		}
	})

	t.Run("名下一个媒体都没有", func(t *testing.T) {
		const p = "/api/script_creators/6/media"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		if got.TotalItems != 0 || got.TotalPages != 0 || got.Items == nil {
			t.Fatalf("total_items=%d total_pages=%d items=%v", got.TotalItems, got.TotalPages, got.Items)
		}
	})

	t.Run("翻出范围", func(t *testing.T) {
		callError(t, path+"?page=3", 404, 40402)
		callError(t, "/api/script_creators/6/media?page=2", 404, 40402)
	})

	t.Run("隐藏的创作者当作不存在", func(t *testing.T) {
		callError(t, "/api/script_creators/5/media", 404, 40401)
	})
}

// ── tag ───────────────────────────────────────────────────────

func TestGetTag(t *testing.T) {
	t.Run("有这个 tag", func(t *testing.T) {
		var got gen.Tag
		decode(t, "/api/tags/1", call(t, "/api/tags/1", 200), &got)
		if got.ID != 1 || got.Name != "4K" {
			t.Fatalf("拿到了 %+v", got)
		}
	})

	t.Run("没有这个 tag", func(t *testing.T) {
		// tag 没有隐藏一说（D61），只有不存在一种 404
		callError(t, "/api/tags/9999", 404, 40401)
	})
}

func TestListTagMedia(t *testing.T) {
	const path = "/api/tags/3/media" // Audio：手写的 media 7，加批量里 i%7==2 的 14 个，共 15 条

	var got gen.MediaCardPage
	decode(t, path, call(t, path, 200), &got)

	t.Run("一页装得下", func(t *testing.T) {
		if got.Page != 1 || got.PageSize != 50 || got.TotalItems != 15 || got.TotalPages != 1 || len(got.Items) != 15 {
			t.Fatalf("page=%d page_size=%d total_items=%d total_pages=%d items=%d",
				got.Page, got.PageSize, got.TotalItems, got.TotalPages, len(got.Items))
		}
	})

	t.Run("按收录时间倒序，最新的在前", func(t *testing.T) {
		// 批量的媒体收录得晚（now()−i 小时），16 最晚所以最前；手写的 media 7 是 6 天前，垫底
		for i, want := range []int64{16, 23, 30, 37, 44, 51, 58, 65, 72, 79, 86, 93, 100, 107, 7} {
			if id := got.Items[i].ID; id != want {
				t.Fatalf("第 %d 张是媒体 %d，要 %d", i, id, want)
			}
		}
		assertOldestLastByCreatedAt(t, got.Items)
	})

	t.Run("卡片的内容", func(t *testing.T) {
		card := got.Items[0]
		// media 16：Alice 的 Sample Work 016，视频，缩略图在；tag 只挂了 Audio 一个
		if card.ID != 16 || card.Title != "Sample Work 016" || card.MediaType != gen.Video {
			t.Fatalf("拿到了 id=%d title=%q media_type=%q", card.ID, card.Title, card.MediaType)
		}
		wantString(t, "thumbnail_url", card.ThumbnailURL, imageBaseURL+"/thumbs/sample-016.jpg")
		wantSlice(t, "tags", card.Tags, gen.Tag{ID: 3, Name: "Audio"})
		if card.MediaCreator.ID != 1 || card.MediaCreator.Name != "Alice Studio" {
			t.Fatalf("media_creator = %+v", card.MediaCreator)
		}
		// 垫底的 media 7 是手写的多 tag 边界：Audio、Japanese、耳かき 三个，按 tag id 升序
		wantSlice(t, "最后一个的 tags", got.Items[14].Tags,
			gen.Tag{ID: 3, Name: "Audio"}, gen.Tag{ID: 7, Name: "Japanese"}, gen.Tag{ID: 8, Name: "耳かき"})
	})

	t.Run("挂它的媒体一条都没有", func(t *testing.T) {
		// tag 9 '3D' 没有媒体挂它：列表本来是空的，第 1 页照常返回（D52）
		const p = "/api/tags/9/media"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		if got.Page != 1 || got.TotalItems != 0 || got.TotalPages != 0 || got.Items == nil {
			t.Fatalf("page=%d total_items=%d total_pages=%d items=%v", got.Page, got.TotalItems, got.TotalPages, got.Items)
		}
	})

	t.Run("翻出范围", func(t *testing.T) {
		callError(t, path+"?page=2", 404, 40402) // 15 条只有 1 页
		callError(t, "/api/tags/9/media?page=2", 404, 40402)
		// 很大的页码也得是「翻出范围」，不能在算偏移的时候溢出成别的结果
		callError(t, path+"?page=9223372036854775807", 404, 40402)
	})

	t.Run("没有这个 tag 当作不存在，不是页码超出范围", func(t *testing.T) {
		callError(t, "/api/tags/9999/media", 404, 40401)
	})
}

// ── 媒体 ──────────────────────────────────────────────────────

func TestGetMedia(t *testing.T) {
	var block gen.MediaBlock
	decode(t, "/api/media/1", call(t, "/api/media/1", 200), &block)

	t.Run("媒体自己的信息", func(t *testing.T) {
		if block.ID != 1 || block.Title != "SSIS-001 Sample Title" || block.MediaType != gen.Video {
			t.Fatalf("拿到了 id=%d title=%q media_type=%q", block.ID, block.Title, block.MediaType)
		}
		wantString(t, "thumbnail_url", block.ThumbnailURL, imageBaseURL+"/thumbs/ssis-001.jpg")
		wantSlice(t, "tags", block.Tags, gen.Tag{ID: 1, Name: "4K"}, gen.Tag{ID: 6, Name: "English Subtitles"})
		if block.MediaCreator.ID != 1 || block.MediaCreator.Name != "Alice Studio" {
			t.Fatalf("media_creator = %+v", block.MediaCreator)
		}
	})

	t.Run("发布时间是来源帖里最早的一条", func(t *testing.T) {
		// media 2 两个单元：Erin 的单元 3（post 发得晚）在前，Dave 的单元 2 在后，
		// 媒体的发布时间取更早的单元 2 那条 post
		var got gen.MediaBlock
		decode(t, "/api/media/2", call(t, "/api/media/2", 200), &got)
		want := *got.ScriptUnits[1].Posts[0].PublishedAt
		if got.PublishedAt == nil || !got.PublishedAt.Equal(want) {
			t.Fatalf("published_at = %v，要最早那条 %v", got.PublishedAt, want)
		}
	})

	t.Run("隐藏单元的 post 不替媒体定发布时间", func(t *testing.T) {
		// media 9：可见单元 9 的 post 发在 3 天 13 小时前，隐藏单元 10 的更早，不该算
		var got gen.MediaBlock
		decode(t, "/api/media/9", call(t, "/api/media/9", 200), &got)
		want := *got.ScriptUnits[0].Posts[0].PublishedAt
		if got.PublishedAt == nil || !got.PublishedAt.Equal(want) {
			t.Fatalf("published_at = %v，要可见单元那条 %v", got.PublishedAt, want)
		}
	})

	t.Run("post 都没有发布时间就是 null", func(t *testing.T) {
		// media 12：唯一的单元 12 只有一条 post，published_at 是 null
		var got gen.MediaBlock
		decode(t, "/api/media/12", call(t, "/api/media/12", 200), &got)
		if got.PublishedAt != nil {
			t.Fatalf("published_at = %v，要 null", got.PublishedAt)
		}
	})

	t.Run("下载方式带着回填的推广地址", func(t *testing.T) {
		// media 1 的两条都回填了（D57）
		want := []gen.Download{
			{
				Platform:     "store_a",
				URL:          "https://store-a.example/items/SSIS-001",
				AffiliateURL: ptr("https://store-a.example/items/SSIS-001?via=uwuverse"),
			},
			{
				Platform:     "store_b",
				URL:          "https://store-b.example/v/10001",
				AffiliateURL: ptr("https://store-b.example/v/10001?via=uwuverse"),
			},
		}
		if !reflect.DeepEqual(block.Downloads, want) {
			t.Fatalf("downloads = %+v，要 %+v", block.Downloads, want)
		}
	})

	t.Run("没回填的推广地址是 null，原始地址照给", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/2", call(t, "/api/media/2", 200), &got)
		if len(got.Downloads) != 1 {
			t.Fatalf("downloads = %+v", got.Downloads)
		}
		d := got.Downloads[0]
		if d.Platform != "store_a" || d.URL != "https://store-a.example/items/two-authors" || d.AffiliateURL != nil {
			t.Fatalf("download = %+v", d)
		}
	})

	t.Run("没有下载方式", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/4", call(t, "/api/media/4", 200), &got)
		if got.Downloads == nil {
			t.Fatal("downloads 是 null，要 []")
		}
	})

	t.Run("一个媒体多个作者，按脚本的发布时间倒序", func(t *testing.T) {
		// media 2：Erin 的单元（post 发得晚）在 Dave 的单元前面
		var got gen.MediaBlock
		decode(t, "/api/media/2", call(t, "/api/media/2", 200), &got)
		if len(got.ScriptUnits) != 2 || got.ScriptUnits[0].ID != 3 || got.ScriptUnits[1].ID != 2 {
			t.Fatalf("script_units = %+v", got.ScriptUnits)
		}
		if got.ScriptUnits[0].ScriptCreator.ID != 2 || got.ScriptUnits[1].ScriptCreator.ID != 1 {
			t.Fatalf("脚本创作者的顺序不对：%+v", got.ScriptUnits)
		}
		assertNewestFirst(t, got.ScriptUnits)
	})

	t.Run("脚本单元里嵌的是这个媒体的卡片", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/2", call(t, "/api/media/2", 200), &got)
		for _, u := range got.ScriptUnits {
			if u.Media.ID != got.ID || u.Media.Title != got.Title || u.Media.ThumbnailURL == nil || *u.Media.ThumbnailURL != *got.ThumbnailURL {
				t.Fatalf("单元 %d 的 media = %+v，要和媒体块自己是同一个媒体", u.ID, u.Media)
			}
		}
	})

	t.Run("tag 按 id 升序", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/7", call(t, "/api/media/7", 200), &got)
		wantSlice(t, "tags", got.Tags, gen.Tag{ID: 3, Name: "Audio"}, gen.Tag{ID: 7, Name: "Japanese"}, gen.Tag{ID: 8, Name: "耳かき"})
		if got.MediaType != gen.Audio {
			t.Fatalf("media_type = %q，要 audio", got.MediaType)
		}
	})

	t.Run("没有脚本", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/11", call(t, "/api/media/11", 200), &got)
		if got.ScriptUnits == nil {
			t.Fatal("script_units 是 null，要 []")
		}
	})

	t.Run("隐藏的单元不出现", func(t *testing.T) {
		// media 9 上有 Grace 的单元 9 和隐藏的单元 10
		var got gen.MediaBlock
		decode(t, "/api/media/9", call(t, "/api/media/9", 200), &got)
		if len(got.ScriptUnits) != 1 || got.ScriptUnits[0].ID != 9 {
			t.Fatalf("script_units = %+v", got.ScriptUnits)
		}
	})

	t.Run("缺缩略图", func(t *testing.T) {
		var got gen.MediaBlock
		decode(t, "/api/media/6", call(t, "/api/media/6", 200), &got)
		wantString(t, "thumbnail_url", got.ThumbnailURL, "")
	})

	t.Run("隐藏的媒体当作不存在", func(t *testing.T) {
		callError(t, "/api/media/8", 404, 40401)
	})

	t.Run("名下创作者隐藏了的媒体也当作不存在", func(t *testing.T) {
		callError(t, "/api/media/10", 404, 40401)
	})

	t.Run("没有这个媒体", func(t *testing.T) {
		callError(t, "/api/media/9999", 404, 40401)
	})
}

func TestListMedia(t *testing.T) {
	// 「最新媒体」页（D62）。可见媒体 110 部：112 部里 media 8 隐藏、media 10 挂在隐藏的创作者名下（D30）。
	// video 94、audio 16——批量段每 7 个一个音频（14、21、…、112），手写段只有 media 7
	const path = "/api/media"

	var got gen.MediaCardPage
	decode(t, path, call(t, path, 200), &got)

	t.Run("第一页", func(t *testing.T) {
		if got.Page != 1 || got.PageSize != 50 || got.TotalItems != 110 || got.TotalPages != 3 || len(got.Items) != 50 {
			t.Fatalf("page=%d page_size=%d total_items=%d total_pages=%d items=%d",
				got.Page, got.PageSize, got.TotalItems, got.TotalPages, len(got.Items))
		}
	})

	t.Run("按收录时间倒序，同一时间 id 大的在前", func(t *testing.T) {
		// 批量的媒体收录得晚（now()−i 小时），13 最晚所以最前。
		// 手写的和批量同小时的各有两处：media 12（1 天前）排在批量 24 后面，media 11（2 天前）排在批量 48 后面
		for pos, want := range map[int]int64{0: 13, 11: 24, 12: 12, 36: 48, 37: 11, 49: 60} {
			if id := got.Items[pos].ID; id != want {
				t.Fatalf("第 %d 张是媒体 %d，要 %d", pos, id, want)
			}
		}
		assertOldestLastByCreatedAt(t, got.Items)
	})

	t.Run("最后一页垫底的是最早收录的", func(t *testing.T) {
		// page 3 是最老的 10 部，页内仍按最新的在前：批量的 110–112 在前（收录得晚些），
		// 手写的 1–7（144–240 小时前）压底，垫底是 240 小时前的 media 1
		var last gen.MediaCardPage
		decode(t, path+"?page=3", call(t, path+"?page=3", 200), &last)
		if len(last.Items) != 10 || last.Items[len(last.Items)-1].ID != 1 {
			t.Fatalf("拿到了 %d 条，垫底是媒体 %d", len(last.Items), last.Items[len(last.Items)-1].ID)
		}
		wantSlice(t, "ids", mediaIDs(last.Items), 110, 111, 112, 7, 6, 5, 4, 3, 2, 1)
	})

	t.Run("隐藏的不出（D30）", func(t *testing.T) {
		// 三页翻全：media 8 自己隐藏，media 10 挂在隐藏的创作者名下
		seen := make(map[int64]bool, 110)
		for p := 1; p <= 3; p++ {
			var got gen.MediaCardPage
			decode(t, fmt.Sprintf("%s?page=%d", path, p), call(t, fmt.Sprintf("%s?page=%d", path, p), 200), &got)
			for _, card := range got.Items {
				seen[card.ID] = true
			}
		}
		if len(seen) != 110 || seen[8] || seen[10] {
			t.Fatalf("见了 %d 部，隐藏的 8、10 出现了：%v %v", len(seen), seen[8], seen[10])
		}
	})

	t.Run("type=audio", func(t *testing.T) {
		const p = "/api/media?type=audio"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		// 16 部一页装得下；批量里 7 的倍数按收录时间倒序，手写的 media 7（6 天前）垫底
		wantIDs := []int64{14, 21, 28, 35, 42, 49, 56, 63, 70, 77, 84, 91, 98, 105, 112, 7}
		if got.TotalItems != 16 || got.TotalPages != 1 || len(got.Items) != 16 {
			t.Fatalf("total_items=%d total_pages=%d items=%d", got.TotalItems, got.TotalPages, len(got.Items))
		}
		if ids := mediaIDs(got.Items); !slices.Equal(ids, wantIDs) {
			t.Fatalf("ids = %v", ids)
		}
		for _, card := range got.Items {
			if card.MediaType != gen.Audio {
				t.Fatalf("媒体 %d 是 %q，混进了音频列表", card.ID, card.MediaType)
			}
		}
	})

	t.Run("type=video", func(t *testing.T) {
		const p = "/api/media?type=video"
		var got gen.MediaCardPage
		decode(t, p, call(t, p, 200), &got)
		// 94 部两页；批量 13 是视频里收录最晚的，最前
		if got.TotalItems != 94 || got.TotalPages != 2 || len(got.Items) != 50 || got.Items[0].ID != 13 {
			t.Fatalf("total_items=%d total_pages=%d items=%d first=%d",
				got.TotalItems, got.TotalPages, len(got.Items), got.Items[0].ID)
		}
		var last gen.MediaCardPage
		decode(t, p+"&page=2", call(t, p+"&page=2", 200), &last)
		if len(last.Items) != 44 || last.Items[43].ID != 1 {
			t.Fatalf("第 2 页拿了 %d 条，垫底是媒体 %d", len(last.Items), last.Items[len(last.Items)-1].ID)
		}
		for _, card := range last.Items {
			if card.MediaType != gen.Video {
				t.Fatalf("媒体 %d 是 %q，混进了视频列表", card.ID, card.MediaType)
			}
		}
	})

	t.Run("翻出范围", func(t *testing.T) {
		callError(t, path+"?page=4", 404, 40402)            // 全部 3 页
		callError(t, path+"?type=audio&page=2", 404, 40402) // audio 只有 1 页
		callError(t, path+"?type=video&page=3", 404, 40402) // video 只有 2 页
		// 很大的页码也得是「翻出范围」，不能在算偏移的时候溢出成别的结果
		callError(t, path+"?page=9223372036854775807", 404, 40402)
	})
}

// ── 脚本单元 ──────────────────────────────────────────────────

func TestListScriptUnits(t *testing.T) {
	all := allScriptUnits(t)
	byID := make(map[int64]gen.ScriptUnitBlock, len(all))
	for _, u := range all {
		byID[u.ID] = u
	}

	t.Run("最新的在前", func(t *testing.T) {
		// 单元 12 的 post 没有发布时间，按收录时间算（12 小时前），是最新的。
		// 第二个是 Grace 的单元 301（36.25 小时前），比单元 13（36.5 小时前）早发布半个小时
		for i, want := range []int64{12, 301, 13, 14} {
			if got := all[i].ID; got != want {
				t.Fatalf("第 %d 条是单元 %d，要 %d", i, got, want)
			}
		}
		assertNewestFirst(t, all)
	})

	t.Run("没有重复", func(t *testing.T) {
		seen := make(map[int64]bool, len(all))
		for _, u := range all {
			if seen[u.ID] {
				t.Fatalf("单元 %d 出现了两次", u.ID)
			}
			seen[u.ID] = true
		}
	})

	t.Run("隐藏的都不在", func(t *testing.T) {
		for _, u := range all {
			if u.ID == 10 {
				t.Fatal("隐藏的单元 10 出现在列表里")
			}
			if u.Media.ID == 8 || u.Media.ID == 10 {
				t.Fatalf("单元 %d 带出了隐藏的 media %d", u.ID, u.Media.ID)
			}
			if u.ScriptCreator.ID == 5 {
				t.Fatalf("单元 %d 带出了隐藏的脚本创作者 5", u.ID)
			}
		}
	})

	t.Run("每条带着媒体卡片、脚本创作者和 post", func(t *testing.T) {
		first := all[0]
		if first.Media.ID != 12 || first.ScriptCreator.ID != 1 {
			t.Fatalf("media = %+v，script_creator = %+v", first.Media, first.ScriptCreator)
		}
		wantString(t, "thumbnail_url", first.Media.ThumbnailURL, imageBaseURL+"/thumbs/nihongo.jpg")
		want := []gen.Post{{URL: "https://fantia.example/posts/60013", Platform: "fantia", IsFree: true, PublishedAt: nil}}
		if !reflect.DeepEqual(first.Posts, want) {
			t.Fatalf("posts = %+v，要 %+v", first.Posts, want)
		}
		wantSlice(t, "script_kinds", all[1].ScriptKinds, gen.L0)
	})

	t.Run("同一个脚本发在两个平台，单元发布时间取最早的那条", func(t *testing.T) {
		// 单元 4 的 post 4（付费）比 post 5（免费）早一天
		unit := byID[4]
		want := []gen.Post{
			{URL: "https://fantia.example/posts/60004", Platform: "fantia", IsFree: false, PublishedAt: unit.Posts[0].PublishedAt},
			{URL: "https://fanbox.example/posts/60005", Platform: "fanbox", IsFree: true, PublishedAt: unit.Posts[1].PublishedAt},
		}
		if !reflect.DeepEqual(unit.Posts, want) {
			t.Fatalf("posts = %+v，要 %+v", unit.Posts, want)
		}
		if unit.PublishedAt == nil || *unit.PublishedAt != *unit.Posts[0].PublishedAt {
			t.Fatalf("published_at = %v，要等于第一条 post 的 %v", unit.PublishedAt, *unit.Posts[0].PublishedAt)
		}
	})

	t.Run("脚本种类按清单里的顺序", func(t *testing.T) {
		want := []gen.ScriptKind{gen.L0, gen.CYC, gen.PST} // 不是字母序：字母序会把 CYC 排最前
		if !reflect.DeepEqual(byID[4].ScriptKinds, want) {
			t.Fatalf("script_kinds = %+v，要 %+v", byID[4].ScriptKinds, want)
		}
	})

	t.Run("媒体卡片带着媒体创作者摘要，两个口径靠它互相通", func(t *testing.T) {
		unit := byID[4]
		if unit.Media.ID != 3 || unit.Media.Title != "Two Platforms Work" {
			t.Fatalf("media = %+v", unit.Media)
		}
		if unit.ScriptCreator.ID != 1 || unit.ScriptCreator.Name != "Dave Scripts" {
			t.Fatalf("script_creator = %+v", unit.ScriptCreator)
		}
		if unit.Media.MediaCreator.ID != 2 {
			t.Fatalf("media.media_creator = %+v", unit.Media.MediaCreator)
		}
	})

	t.Run("认不出脚本种类的是空数组", func(t *testing.T) {
		got := byID[7]
		if got.ScriptKinds == nil {
			t.Fatal("script_kinds 是 null，要 []")
		}
		wantSlice(t, "script_kinds", got.ScriptKinds)
		if len(got.Posts) != 1 || !got.Posts[0].IsFree || got.Posts[0].URL != "https://fantia.example/posts/60008" {
			t.Fatalf("posts = %+v，要一条免费的 60008", got.Posts)
		}
	})

	t.Run("合集帖在两个单元下各是一条", func(t *testing.T) {
		// post 6 和 7 是同一条合集帖，分别挂在单元 5 和 6 下
		for _, id := range []int64{5, 6} {
			got := byID[id]
			if len(got.Posts) != 1 || got.Posts[0].URL != "https://fanbox.example/posts/60006" || got.Posts[0].IsFree {
				t.Fatalf("单元 %d 的 posts = %+v，要一条付费的 60006", id, got.Posts)
			}
		}
	})

	t.Run("post 没有发布时间的单元也没有", func(t *testing.T) {
		// 单元 12 的 post 13 没有发布时间：post 上是 null，单元上也是 null
		got := byID[12]
		if got.PublishedAt != nil || len(got.Posts) != 1 || got.Posts[0].PublishedAt != nil {
			t.Fatalf("published_at = %v，posts = %+v", got.PublishedAt, got.Posts)
		}
	})

	t.Run("翻出范围", func(t *testing.T) {
		callError(t, "/api/script_units?page=4", 404, 40402)
	})
}

func ptr(s string) *string { return &s }

// ── 搜索 ──────────────────────────────────────────────────────

// search 发一次搜索，顺带核对每组都不超过上限。响应过契约校验：三组都得是数组，空的是 [] 不是 null。
func search(t testing.TB, q string) gen.SearchResults {
	t.Helper()
	path := "/api/search?q=" + url.QueryEscape(q)
	var got gen.SearchResults
	decode(t, path, call(t, path, 200), &got)
	if got.Limit != logic.SearchLimit {
		t.Fatalf("GET %s：limit = %d，要 %d", path, got.Limit, logic.SearchLimit)
	}
	for _, group := range []struct {
		what string
		n    int
	}{{"media", len(got.Media)}, {"media_creators", len(got.MediaCreators)}, {"script_creators", len(got.ScriptCreators)}} {
		if group.n > got.Limit {
			t.Fatalf("GET %s：%s 给了 %d 条，超过上限 %d", path, group.what, group.n, got.Limit)
		}
	}
	return got
}

// assertEmpty 断言一个词什么都搜不到。
func assertEmpty(t testing.TB, q string) {
	t.Helper()
	got := search(t, q)
	if n := len(got.Media) + len(got.MediaCreators) + len(got.ScriptCreators); n != 0 {
		t.Fatalf("q=%q 查出了 %d 部媒体、%d 位媒体创作者、%d 位脚本创作者，要都是空的",
			q, len(got.Media), len(got.MediaCreators), len(got.ScriptCreators))
	}
}

// mediaIDs、creatorIDs 抽出一组结果的 id，顺序就是接口给的顺序。
func mediaIDs(cards []gen.MediaCard) []int64 {
	ids := make([]int64, 0, len(cards))
	for _, c := range cards {
		ids = append(ids, c.ID)
	}
	return ids
}

func creatorIDs(list []gen.CreatorSummary) []int64 {
	ids := make([]int64, 0, len(list))
	for _, c := range list {
		ids = append(ids, c.ID)
	}
	return ids
}

func TestSearch(t *testing.T) {
	t.Run("番号的四种写法搜到一样的结果", func(t *testing.T) {
		// 第 6 步的完成标志（D36、D39）：媒体 1 的标题是 SSIS-001 Sample Title，别名是 ssis001，
		// 四种写法归一后都是 ssis001
		for _, q := range []string{"SSIS001", "ssis-001", "ＳＳＩＳ－００１", "ssis 001"} {
			got := search(t, q)
			wantSlice(t, "q="+q+" 的 media", mediaIDs(got.Media), 1)
			wantSlice(t, "q="+q+" 的 media_creators", creatorIDs(got.MediaCreators))
			wantSlice(t, "q="+q+" 的 script_creators", creatorIDs(got.ScriptCreators))
		}
	})

	t.Run("归一后完全相同的排最前", func(t *testing.T) {
		// D35。完全相同的相似度必然是 1，别的记录到不了。标题整串归一后和查询词相同也是一样
		wantSlice(t, "media", mediaIDs(search(t, "ssis001sampletitle").Media), 1)
	})

	t.Run("其余按相似度倒序，相同的 id 小的在前", func(t *testing.T) {
		// work 命中 106 部（隐藏的 Hidden Work 不算），给前 20 部。越短的相似度越高：
		// Work With Hidden Unit 和 Work Without Scripts 并列，id 小的在前；媒体 12 的标题是日文，
		// 靠别名 Nihongo Title Work 命中；100 部 Sample Work 相似度相同，按 id 排
		want := []int64{9, 11, 2, 6, 3, 12, 7, 13, 14, 15, 16, 17, 18, 19, 20, 21, 22, 23, 24, 25}
		wantSlice(t, "media", mediaIDs(search(t, "work").Media), want...)
	})

	t.Run("每组最多给到上限，给满了就是还有", func(t *testing.T) {
		// sample 命中 101 部，只给前 20 部：都是 Sample Work 013 起，SSIS-001 Sample Title 相似度低，排不进来
		got := search(t, "sample")
		if len(got.Media) != got.Limit {
			t.Fatalf("media 给了 %d 条，要给满 %d 条", len(got.Media), got.Limit)
		}
		want := make([]int64, 0, got.Limit)
		for id := int64(13); len(want) < got.Limit; id++ {
			want = append(want, id)
		}
		wantSlice(t, "media", mediaIDs(got.Media), want...)
	})

	t.Run("别名搜得到对应的作品", func(t *testing.T) {
		// 媒体 12 的标题是日文，英文名是 manual 别名 Nihongo Title Work
		wantSlice(t, "media", mediaIDs(search(t, "Nihongo").Media), 12)
	})

	t.Run("别名搜得到对应的创作者", func(t *testing.T) {
		// DaveScripts 是 Dave Scripts 的 crawler 别名，アリススタジオ 是 Alice Studio 的日文别名，
		// bob-circle 是 Bob Circle 的 manual 别名
		wantSlice(t, "script_creators", creatorIDs(search(t, "DaveScripts").ScriptCreators), 1)
		wantSlice(t, "media_creators", creatorIDs(search(t, "アリススタジオ").MediaCreators), 1)
		wantSlice(t, "media_creators", creatorIDs(search(t, "bob-circle").MediaCreators), 2)
	})

	t.Run("名字搜得到", func(t *testing.T) {
		// 三家 Studio：Alice Studio 和 Empty Studio 相似度相同，id 小的在前，No Account Studio 更长排最后。
		// 查询词里的空格归一后去掉，two platforms 命中 Two Platforms Work
		wantSlice(t, "media_creators", creatorIDs(search(t, "studio").MediaCreators), 1, 6, 5)
		wantSlice(t, "script_creators", creatorIDs(search(t, "erin").ScriptCreators), 2)
		wantSlice(t, "media", mediaIDs(search(t, "two platforms").Media), 3)
	})

	t.Run("结果是完整的块", func(t *testing.T) {
		// 媒体是完整的媒体卡片，带着 tag 和媒体创作者摘要；创作者是带着平台入口的摘要，和列表接口一个样
		card := search(t, "Nihongo").Media[0]
		if card.Title != "日本語タイトルの作品" || card.MediaCreator.ID != 5 || card.MediaCreator.Name != "No Account Studio" {
			t.Fatalf("media = %+v", card)
		}
		wantString(t, "thumbnail_url", card.ThumbnailURL, imageBaseURL+"/thumbs/nihongo.jpg")
		wantSlice(t, "tags", card.Tags, gen.Tag{ID: 7, Name: "Japanese"})

		dave := search(t, "davescripts").ScriptCreators[0]
		if dave.Name != "Dave Scripts" || len(dave.Platforms) != 2 {
			t.Fatalf("script_creator = %+v", dave)
		}
	})

	t.Run("隐藏的都不出", func(t *testing.T) {
		// D30。Hidden Work（媒体 8）自己隐藏；Work By Hidden Creator（媒体 10）的创作者隐藏；
		// Dan Circle（媒体创作者 4）和 Hidden Scripter（脚本创作者 5）自己隐藏。
		// Work With Hidden Unit（媒体 9）可见，隐藏的是它下面的单元 10，卡片照出
		wantSlice(t, "hidden 的 media", mediaIDs(search(t, "hidden").Media), 9)
		wantSlice(t, "hidden 的 media_creators", creatorIDs(search(t, "hidden").MediaCreators))
		wantSlice(t, "hidden 的 script_creators", creatorIDs(search(t, "hidden").ScriptCreators))
		assertEmpty(t, "dan")
	})

	t.Run("查不到是三个空数组，不是 404", func(t *testing.T) {
		assertEmpty(t, "zzzz-nothing-matches")
		// 上限是 100 个字符，给满是合法的
		assertEmpty(t, strings.Repeat("a", 100))
	})

	t.Run("归一后是空的也查不到", func(t *testing.T) {
		// 归一去掉空白和连字符，这几个归一后什么都不剩。查询里没有守卫的话模式是 %%，会把整表匹配上
		for _, q := range []string{"---", "   ", " - "} {
			assertEmpty(t, q)
		}
	})

	t.Run("LIKE 的通配符当普通字符", func(t *testing.T) {
		// % 和 _ 不转义的话会匹配到一大片
		for _, q := range []string{"100%", "100_", `\`} {
			assertEmpty(t, q)
		}
	})
}

// ── 参数校验和出错 ────────────────────────────────────────────

// 参数不合法时回的是 D46 的错误体。校验在生成的骨架前面，骨架默认的纯文本 400 到不了外面。
func TestRequestValidation(t *testing.T) {
	cases := []struct {
		name string
		path string
	}{
		{"id 不是数字", "/api/media/abc"},
		{"id 是 0", "/api/media/0"},
		{"id 是负数", "/api/media/-1"},
		{"id 后面拖了东西", "/api/media/1x"},
		{"id 大得离谱", "/api/media/99999999999999999999"},
		{"列表接口上的 id 不是数字", "/api/media_creators/abc/media"},
		{"page 是 0", "/api/script_units?page=0"},
		{"page 是负数", "/api/script_units?page=-1"},
		{"page 不是数字", "/api/script_units?page=abc"},
		{"page 是小数", "/api/script_units?page=1.5"},
		{"page 空着", "/api/script_units?page="},
		{"page 大得 int 都装不下", "/api/script_units?page=9223372036854775808"},
		{"创作者页上的 page 是 0", "/api/media_creators/1/media?page=0"},
		{"脚本创作者页上的 page 是 0", "/api/script_creators/1/media?page=0"},
		{"type 不在枚举里", "/api/media?type=movie"},
		{"搜索缺了 q", "/api/search"},
		{"搜索的 q 空着", "/api/search?q="},
		{"搜索的 q 超过 100 个字符", "/api/search?q=" + strings.Repeat("a", 101)},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			callError(t, c.path, 400, 40001)
		})
	}

	t.Run("没有这个接口", func(t *testing.T) {
		// 契约里没有的路径不在校验和业务层的范围内，由路由器回它自己的 404。
		// /api/media 自从「最新媒体」页（D62）进了契约，就不在这里当反例了
		for _, path := range []string{"/api/nope", "/api/media/1/extra", "/api/script_units/"} {
			if _, rec := doGet(path); rec.Code != http.StatusNotFound {
				t.Fatalf("GET %s：状态码 = %d，要 404。响应体：%s", path, rec.Code, rec.Body.String())
			}
		}
	})

	t.Run("路径在契约里、方法不在，回 405", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/api/media/1", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusMethodNotAllowed {
			t.Fatalf("状态码 = %d，要 405。响应体：%s", rec.Code, rec.Body.String())
		}
		if allow := rec.Header().Get("Allow"); !strings.Contains(allow, "GET") {
			t.Fatalf("Allow 头 = %q，要带着 GET", allow)
		}
	})

	t.Run("HEAD 照 GET 走", func(t *testing.T) {
		// 契约里只写了 GET。HEAD 拿到的是同一个响应，参数也照样校验
		req := httptest.NewRequest(http.MethodHead, "/api/media/1", nil)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != 200 {
			t.Fatalf("状态码 = %d，要 200。响应体：%s", rec.Code, rec.Body.String())
		}
		if err := specError(req, rec); err != nil {
			t.Fatalf("响应不合契约：%v", err)
		}
		req = httptest.NewRequest(http.MethodHead, "/api/media/abc", nil)
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("HEAD /api/media/abc：状态码 = %d，要 400", rec.Code)
		}
	})

	t.Run("契约里没写的 query 参数不管", func(t *testing.T) {
		// 页面认哪些参数是前端白名单的事（D16），接口只看自己要的
		plain := call(t, "/api/script_units", 200)
		if !bytes.Equal(plain, call(t, "/api/script_units?foo=bar", 200)) {
			t.Fatal("多带了一个不认识的参数，返回就不一样了")
		}
	})
}

// 数据库出错时回 50001。原因只进日志，响应体里不能带出来。
func TestInternalError(t *testing.T) {
	cfg := pool.Config()
	dead, err := pgxpool.NewWithConfig(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	dead.Close()
	broken, err := httpapi.NewRouter(logic.New(db.New(dead), imageBaseURL))
	if err != nil {
		t.Fatal(err)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/media/1", nil)
	rec := httptest.NewRecorder()
	broken.ServeHTTP(rec, req)

	if rec.Code != 500 {
		t.Fatalf("状态码 = %d，要 500。响应体：%s", rec.Code, rec.Body.String())
	}
	if err := specError(req, rec); err != nil {
		t.Fatalf("响应不合契约：%v", err)
	}
	var got gen.Error
	decode(t, "/api/media/1", rec.Body.Bytes(), &got)
	if got.Code != 50001 || got.Message != "internal error" {
		t.Fatalf("错误体 = %+v", got)
	}
	if strings.Contains(rec.Body.String(), "closed") {
		t.Fatalf("数据库出错的原因漏进了响应体：%s", rec.Body.String())
	}
}
