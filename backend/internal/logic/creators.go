package logic

import (
	"context"
	"fmt"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// ── 媒体创作者 ────────────────────────────────────────────────

func (s *Service) GetMediaCreator(ctx context.Context, id int64) (gen.CreatorSummary, error) {
	summaries, err := s.mediaCreatorSummaries(ctx, []int64{id})
	if err != nil {
		return gen.CreatorSummary{}, err
	}
	summary, ok := summaries[id]
	if !ok {
		return gen.CreatorSummary{}, ErrNotFound
	}
	return summary, nil
}

// ListMediaCreatorMedia 按媒体的收录时间倒序，同一时间 id 大的在前。
func (s *Service) ListMediaCreatorMedia(ctx context.Context, creatorID int64, page int) (gen.MediaCardPage, error) {
	// 创作者自己先得可见：隐藏了和不存在一样回 404，不回「页码超出范围」
	if _, err := s.GetMediaCreator(ctx, creatorID); err != nil {
		return gen.MediaCardPage{}, err
	}
	total, err := s.q.CountMediaCreatorMedia(ctx, creatorID)
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("count media of media creator %d: %w", creatorID, err)
	}
	if err := checkPage(page, total); err != nil {
		return gen.MediaCardPage{}, err
	}
	media, err := s.q.ListMediaCreatorMedia(ctx, db.ListMediaCreatorMediaParams{
		MediaCreatorID: creatorID,
		Limit:          PageSize,
		Offset:         offset(page),
	})
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("list media of media creator %d: %w", creatorID, err)
	}
	cards, err := s.mediaCards(ctx, media)
	if err != nil {
		return gen.MediaCardPage{}, err
	}
	return newMediaCardPage(cards, page, total), nil
}

// ── 脚本创作者 ────────────────────────────────────────────────

func (s *Service) GetScriptCreator(ctx context.Context, id int64) (gen.CreatorSummary, error) {
	summaries, err := s.scriptCreatorSummaries(ctx, []int64{id})
	if err != nil {
		return gen.CreatorSummary{}, err
	}
	summary, ok := summaries[id]
	if !ok {
		return gen.CreatorSummary{}, ErrNotFound
	}
	return summary, nil
}

// ListScriptCreatorMedia 给他写过脚本的媒体，一个媒体一张卡片。
// 按这个创作者那个单元的发布时间倒序，同一时间脚本单元 id 大的在前（D29）。
func (s *Service) ListScriptCreatorMedia(ctx context.Context, creatorID int64, page int) (gen.MediaCardPage, error) {
	if _, err := s.GetScriptCreator(ctx, creatorID); err != nil {
		return gen.MediaCardPage{}, err
	}
	total, err := s.q.CountScriptCreatorMedia(ctx, creatorID)
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("count media of script creator %d: %w", creatorID, err)
	}
	if err := checkPage(page, total); err != nil {
		return gen.MediaCardPage{}, err
	}
	units, err := s.q.ListScriptCreatorMedia(ctx, db.ListScriptCreatorMediaParams{
		ScriptCreatorID: creatorID,
		Limit:           PageSize,
		Offset:          offset(page),
	})
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("list media of script creator %d: %w", creatorID, err)
	}
	mediaIDs := make([]int64, 0, len(units))
	for _, u := range units {
		mediaIDs = append(mediaIDs, u.MediaID)
	}
	media, err := s.q.ListMedia(ctx, mediaIDs)
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("load media of script creator %d: %w", creatorID, err)
	}
	cards, err := s.mediaCards(ctx, media)
	if err != nil {
		return gen.MediaCardPage{}, err
	}
	// 卡片按单元排好的顺序出，不按取回来的顺序
	byID := make(map[int64]gen.MediaCard, len(cards))
	for _, card := range cards {
		byID[card.ID] = card
	}
	ordered := make([]gen.MediaCard, 0, len(units))
	for _, u := range units {
		if card, ok := byID[u.MediaID]; ok {
			ordered = append(ordered, card)
		}
	}
	return newMediaCardPage(ordered, page, total), nil
}

// ── 创作者摘要 ────────────────────────────────────────────────

// creatorRow 和 platformRow 是两类创作者共同的形状。两张表、两组查询是分开的（第 5 节），
// 各自把取回来的行转成这两个，再走同一个拼法。
type creatorRow struct {
	id          int64
	name        string
	homepageURL *string
}

type platformRow struct {
	creatorID int64
	platform  string
	url       string
}

// mediaCreatorSummaries 按一批 id 取媒体创作者，拼成摘要。
// 取不到的 id 不在返回的 map 里（隐藏了，或不存在）。
func (s *Service) mediaCreatorSummaries(ctx context.Context, ids []int64) (map[int64]gen.CreatorSummary, error) {
	if len(ids) == 0 {
		return map[int64]gen.CreatorSummary{}, nil
	}
	creators, err := s.q.ListMediaCreators(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list media creators: %w", err)
	}
	rows := make([]creatorRow, 0, len(creators))
	for _, c := range creators {
		rows = append(rows, creatorRow{id: c.ID, name: c.Name, homepageURL: c.HomepageUrl})
	}
	links, err := s.q.ListMediaCreatorPlatforms(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list media creator platforms: %w", err)
	}
	platforms := make([]platformRow, 0, len(links))
	for _, p := range links {
		platforms = append(platforms, platformRow{creatorID: p.MediaCreatorID, platform: p.Platform, url: *p.Url})
	}
	return buildSummaries(rows, platforms), nil
}

// scriptCreatorSummaries 同 mediaCreatorSummaries，换的是脚本创作者那两张表。
func (s *Service) scriptCreatorSummaries(ctx context.Context, ids []int64) (map[int64]gen.CreatorSummary, error) {
	if len(ids) == 0 {
		return map[int64]gen.CreatorSummary{}, nil
	}
	creators, err := s.q.ListScriptCreators(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list script creators: %w", err)
	}
	rows := make([]creatorRow, 0, len(creators))
	for _, c := range creators {
		rows = append(rows, creatorRow{id: c.ID, name: c.Name, homepageURL: c.HomepageUrl})
	}
	links, err := s.q.ListScriptCreatorPlatforms(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("list script creator platforms: %w", err)
	}
	platforms := make([]platformRow, 0, len(links))
	for _, p := range links {
		platforms = append(platforms, platformRow{creatorID: p.ScriptCreatorID, platform: p.Platform, url: *p.Url})
	}
	return buildSummaries(rows, platforms), nil
}

// buildSummaries 把创作者和平台入口合起来。查询那边已经滤掉了没有主页地址的平台、
// 也按平台名排好了序，这里按顺序接上去就行（D33）。
func buildSummaries(creators []creatorRow, platforms []platformRow) map[int64]gen.CreatorSummary {
	out := make(map[int64]gen.CreatorSummary, len(creators))
	for _, c := range creators {
		// 没有平台入口的要回 []，不能回 null
		out[c.id] = gen.CreatorSummary{ID: c.id, Name: c.name, HomepageURL: c.homepageURL, Platforms: []gen.PlatformLink{}}
	}
	for _, p := range platforms {
		// 平台入口是按 id 整批取的，不知道创作者是不是隐藏了。创作者不在的不能接，
		// 不然会凭空拼出一个空壳摘要，把隐藏创作者的平台地址带出去
		summary, ok := out[p.creatorID]
		if !ok {
			continue
		}
		summary.Platforms = append(summary.Platforms, gen.PlatformLink{Platform: p.platform, URL: p.url})
		out[p.creatorID] = summary
	}
	return out
}
