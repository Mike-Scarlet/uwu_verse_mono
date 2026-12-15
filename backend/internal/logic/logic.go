// Package logic 是业务层（D42 的 handler → logic → model）：读数据库，按规则拼出接口返回的块。
// 这一层不碰 HTTP，不认识状态码。出错只分两种业务上认得的情况，ErrNotFound 和
// ErrPageOutOfRange，其余都是数据库出错；翻译成状态码是 httpapi 的事。
//
// 查询按资源分文件，和 db/queries/ 里的一一对应。
package logic

import (
	"errors"
	"strings"
	"time"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// PageSize 是每个分页接口的每页条数。由服务端定，不做参数（D52）。
const PageSize = 50

// ErrNotFound：没有这条记录，或者它是隐藏的（D30）。对外上这两种情况不分。
var ErrNotFound = errors.New("record not found")

// ErrPageOutOfRange：页码大于总页数（D52）。
var ErrPageOutOfRange = errors.New("page out of range")

// Service 是读侧的业务逻辑。零依赖 HTTP，拿一个 Querier 就能跑。
type Service struct {
	q            db.Querier
	imageBaseURL string
}

// New 的 imageBaseURL 是图床的对外地址。库里只存 key，完整地址在这里拼（D31）。
func New(q db.Querier, imageBaseURL string) *Service {
	return &Service{q: q, imageBaseURL: strings.TrimRight(imageBaseURL, "/")}
}

// pages 是 total 条按每页 PageSize 条算出来的总页数。一条都没有是 0（D52）。
func pages(total int64) int {
	return int((total + PageSize - 1) / PageSize)
}

// checkPage：页码大于总页数就翻出范围了。列表本来是空的时候第 1 页照常返回，
// 所以第 1 页永远不算翻出范围（D52）。要先查这一条，再算偏移，不然一个很大的页码
// 会在 offset 里溢出。
func checkPage(page int, total int64) error {
	if page != 1 && int64(page) > int64(pages(total)) {
		return ErrPageOutOfRange
	}
	return nil
}

// offset 是这一页第一行的位置。page 已经先过 checkPage，不会溢出。
func offset(page int) int32 {
	return int32((page - 1) * PageSize)
}

func newMediaCardPage(cards []gen.MediaCard, page int, total int64) gen.MediaCardPage {
	return gen.MediaCardPage{
		Items:      cards,
		Page:       page,
		PageSize:   PageSize,
		TotalItems: int(total),
		TotalPages: pages(total),
	}
}

// uniqueIDs 去重，给 ANY($1) 的参数用。
func uniqueIDs(ids []int64) []int64 {
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

// cardsByID 把媒体卡片按媒体 id 放进 map，给 pickInOrder 用。
func cardsByID(cards []gen.MediaCard) map[int64]gen.MediaCard {
	byID := make(map[int64]gen.MediaCard, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	return byID
}

// pickInOrder 按 ids 的顺序从 byID 里取。ids 是排序那一步给的结果（单元的顺序、搜索的相似度），
// 取块是另一步，取回来的顺序不算数。取不到的 id 跳过：两步之间记录被隐藏了就不在 byID 里，
// 理由同 mediaCards。
func pickInOrder[T any](ids []int64, byID map[int64]T) []T {
	out := make([]T, 0, len(ids))
	for _, id := range ids {
		if item, ok := byID[id]; ok {
			out = append(out, item)
		}
	}
	return out
}

// utc 把时间换成 UTC 再输出。pgx 给的是本机时区的时间，时刻是对的，
// 但输出跟着机器的时区走，两台开发机上同一个接口返回的字面量就不一样。
func utc(t *time.Time) *time.Time {
	if t == nil {
		return nil
	}
	u := t.UTC()
	return &u
}
