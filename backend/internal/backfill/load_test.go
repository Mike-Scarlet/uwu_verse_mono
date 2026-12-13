package backfill

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// testdata 读 testdata/ 下的文件
func testdata(t *testing.T, name string) ([]byte, error) {
	t.Helper()
	return os.ReadFile(filepath.Join("testdata", name))
}

// violationsOf 断言 err 是一份契约违例清单，把清单交出来
func violationsOf(t *testing.T, err error) Violations {
	t.Helper()
	var vs Violations
	if !errors.As(err, &vs) {
		t.Fatalf("要报契约违例，报的是 %v", err)
	}
	return vs
}

// hasProblem 问题列表里有没有一条提到 sub
func hasProblem(problems []Problem, sub string) bool {
	return slices.ContainsFunc(problems, func(p Problem) bool { return strings.Contains(p.Msg, sub) })
}

// 这组只测 ParseDump（纯逻辑，不碰库）。Ingest 的行为由真库上的实测覆盖，
// 不进 go test——testdb 约定一次 go test 只有一个包能用它（AGENTS.md）。

func TestParseDumpValid(t *testing.T) {
	data, err := testdata(t, "valid.json")
	if err != nil {
		t.Fatal(err)
	}
	dump, problems, err := ParseDump(data)
	if err != nil {
		t.Fatalf("不该报错: %v", err)
	}
	if len(problems) != 0 {
		t.Fatalf("样例文件没有软性问题，报了 %v", problems)
	}
	if len(dump.Media) != 2 || len(dump.Posts) != 2 {
		t.Fatalf("media/posts 数不对: %d / %d", len(dump.Media), len(dump.Posts))
	}
	// 圆按名字并、脚本创作者按账号并：样例是 2 个圆、1 位脚本创作者
	if len(dump.Circles) != 2 || len(dump.Creators) != 1 {
		t.Fatalf("归并后要是 2 个圆、1 位脚本创作者，现在是 %d / %d", len(dump.Circles), len(dump.Creators))
	}
	// 两帖各带了这位脚本创作者的一部分字段，并成一位后都在
	c := dump.Creators[0]
	if c.URL == "" || c.HomepageURL == "" || len(c.Aliases) != 1 {
		t.Fatalf("脚本创作者的字段要从各帖并齐，现在是 %+v", c)
	}
	if len(dump.Circles[0].Platforms) != 1 || dump.Circles[0].HomepageURL == "" {
		t.Fatalf("第一个圆的主页和平台身份要在归并结果里，现在是 %+v", dump.Circles[0])
	}
	// 别名跟着各自的属主走：圆的和作品的不会串（总数对不代表归属对）
	if got := dump.Circles[0].Aliases; len(got) != 1 || got[0] != "SC1" {
		t.Fatalf("第一个圆的别名要是 [SC1]，现在是 %q", got)
	}
	if got := dump.Media[0].Aliases; len(got) != 1 || got[0] != "rj00000001" {
		t.Fatalf("第一部作品的别名要是 [rj00000001]，现在是 %q", got)
	}
	if len(dump.Circles[1].Aliases) != 0 || len(dump.Media[1].Aliases) != 0 {
		t.Fatalf("第二个圆和第二部作品没有别名，现在是 %q / %q", dump.Circles[1].Aliases, dump.Media[1].Aliases)
	}
}

func TestParseDumpSoftProblems(t *testing.T) {
	data := []byte(`{
		"version": 1,
		"media": [
			{"key": "dlsite:RJ1", "title": "T1", "media_type": "audio", "circle": {"name": "C"},
			 "downloads": [{"url": "https://shop.example/RJ1"}]},
			{"key": "dlsite:RJ2", "title": "T2", "media_type": "video",
			 "circle": {"name": "C", "homepage_url": "https://first.example",
			            "platforms": [{"platform": "dlsite", "author_id": ""}]}},
			{"key": "dlsite:RJ3", "title": "T3", "media_type": "video",
			 "circle": {"name": "C", "homepage_url": "https://second.example"}}
		],
		"posts": [{
			"url": "https://p.example/1", "platform": "fantia", "platform_post_id": "1",
			"is_paid": true, "published_at": "2026年1月2日", "kinds": ["L0", "L0"],
			"script_creator": {"platform": "fantia", "author_id": "9", "name": "S"},
			"media_keys": ["dlsite:RJ1", "dlsite:RJ1"]
		}]
	}`)
	dump, problems, err := ParseDump(data)
	if err != nil {
		t.Fatalf("软性问题不该整份拒: %v", err)
	}
	// 坏时间戳、downloads 和 platforms 各一条缺必填项、圆的主页给了两个值
	if len(problems) != 4 {
		t.Fatalf("要报 4 条问题，报了 %v", problems)
	}
	for _, want := range []string{"RFC3339", "downloads", "platforms", "homepage_url"} {
		if !hasProblem(problems, want) {
			t.Fatalf("问题里要有 %q，报了 %v", want, problems)
		}
	}
	if dump.Posts[0].PublishedAt != "" {
		t.Fatalf("坏时间戳要清空，现在是 %q", dump.Posts[0].PublishedAt)
	}
	// 缺必填项的那一条丢掉，别的照留
	if len(dump.Media[0].Downloads) != 0 {
		t.Fatalf("缺 platform 的下载方式要丢掉，现在是 %v", dump.Media[0].Downloads)
	}
	if len(dump.Circles[0].Platforms) != 0 {
		t.Fatalf("缺 author_id 的平台身份要丢掉，现在是 %v", dump.Circles[0].Platforms)
	}
	if got := dump.Circles[0].HomepageURL; got != "https://first.example" {
		t.Fatalf("圆的主页取先到的，现在是 %q", got)
	}
	// 完全相同的两项按一项算，不报
	if len(dump.Posts[0].MediaKeys) != 1 || len(dump.Posts[0].Kinds) != 1 {
		t.Fatalf("重复项要去重，现在是 %v / %v", dump.Posts[0].MediaKeys, dump.Posts[0].Kinds)
	}
}

// 契约违例整份拒，错误信息要能指到出事的记录
func TestParseDumpRejects(t *testing.T) {
	media := `{"key": "dlsite:RJ1", "title": "T", "media_type": "audio", "circle": {"name": "C"}}`
	post := func(keys string) string {
		return `{"url": "https://p.example/1", "platform": "fantia", "platform_post_id": "1",
			"is_paid": true, "script_creator": {"platform": "fantia", "author_id": "9", "name": "S"},
			"media_keys": ` + keys + `}`
	}
	file := func(posts string) string {
		return `{"version": 1, "media": [` + media + `], "posts": [` + posts + `]}`
	}
	samePost := post(`["dlsite:RJ1"]`)

	cases := []struct {
		name string
		json string
		want string
	}{
		{"版本不对", `{"version": 2}`, "version"},
		{"不是 JSON", `{`, "JSON"},
		{"媒体缺标题", `{"version": 1, "media": [{"key": "k", "media_type": "audio", "circle": {"name": "C"}}]}`, "title"},
		{"媒体缺圆名", `{"version": 1, "media": [{"key": "k", "title": "T", "media_type": "audio"}]}`, "circle.name"},
		{"media_type 缺了", `{"version": 1, "media": [{"key": "k", "title": "T", "circle": {"name": "C"}}]}`, "media_type"},
		{"media_type 不认识", `{"version": 1, "media": [{"key": "k", "title": "T", "media_type": "manga", "circle": {"name": "C"}}]}`, "media_type"},
		{"媒体 key 重复", `{"version": 1, "media": [` + media + `,` + media + `]}`, "重复"},
		{"引用悬空", file(post(`["dlsite:RJ404"]`)), "不在本份文件里"},
		{"post 缺媒体", file(post(`[]`)), "media_keys"},
		{"post 缺 is_paid", file(`{"url": "https://p.example/1", "platform": "fantia", "platform_post_id": "1",
			"script_creator": {"platform": "fantia", "author_id": "9", "name": "S"}, "media_keys": ["dlsite:RJ1"]}`), "is_paid"},
		{"post 缺脚本创作者名", file(`{"url": "u", "platform": "fantia", "platform_post_id": "1", "is_paid": false,
			"script_creator": {"platform": "fantia", "author_id": "9"}, "media_keys": ["dlsite:RJ1"]}`), "script_creator"},
		{"post 重复", file(samePost + `,` + samePost), "重复"},
		{"同一个平台账号挂在两个圆名下", `{"version": 1, "media": [
			{"key": "dlsite:RJ1", "title": "T1", "media_type": "audio",
			 "circle": {"name": "Circle A", "platforms": [{"platform": "dlsite", "author_id": "RG1"}]}},
			{"key": "dlsite:RJ2", "title": "T2", "media_type": "video",
			 "circle": {"name": "Circle B", "platforms": [{"platform": "dlsite", "author_id": "RG1"}]}}]}`, "同时挂在"},
		{"一个圆在同一个平台上两个账号", `{"version": 1, "media": [
			{"key": "dlsite:RJ1", "title": "T1", "media_type": "audio", "circle": {"name": "C",
			 "platforms": [{"platform": "dlsite", "author_id": "RG1"}, {"platform": "dlsite", "author_id": "RG2"}]}}]}`,
			"两个账号"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, _, err := ParseDump([]byte(tc.json))
			if err == nil {
				t.Fatalf("要报错，没报")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("错误信息要含 %q，是 %q", tc.want, err.Error())
			}
		})
	}
}

// 违例一次报全：只报第一条的话，一份文件要来回导好几趟
func TestParseDumpReportsAllViolations(t *testing.T) {
	data := []byte(`{"version": 1, "media": [
		{"key": "dlsite:RJ1", "circle": {"name": "C"}},
		{"key": "dlsite:RJ2", "title": "T2", "media_type": "audio", "circle": {"name": "D"}},
		{"key": "dlsite:RJ2", "title": "T2 again", "media_type": "audio", "circle": {"name": "D"}}
	], "posts": [
		{"url": "https://p.example/1", "platform": "fantia", "platform_post_id": "1",
		 "script_creator": {"platform": "fantia", "author_id": "9", "name": "S"}, "media_keys": ["dlsite:RJ404"]}
	]}`)
	dump, _, err := ParseDump(data)
	if dump != nil {
		t.Fatalf("整份拒时不该交出解析结果，交了 %+v", dump)
	}
	// 缺标题、缺 media_type、key 重复、缺 is_paid、引用悬空
	vs := violationsOf(t, err)
	if len(vs) != 5 {
		t.Fatalf("要报 5 条违例，报了 %d 条：%v", len(vs), vs)
	}
	for _, want := range []string{"缺 title", "media_type", "重复", "is_paid", "不在本份文件里"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("违例里要有 %q，报了 %v", want, vs)
		}
	}
}
