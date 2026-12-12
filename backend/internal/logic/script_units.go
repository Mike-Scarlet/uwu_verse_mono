package logic

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// GetScriptUnit 是脚本单元块，带着媒体卡片和脚本创作者。
func (s *Service) GetScriptUnit(ctx context.Context, id int64) (gen.ScriptUnitBlock, error) {
	unit, err := s.q.GetScriptUnit(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.ScriptUnitBlock{}, ErrNotFound
	}
	if err != nil {
		return gen.ScriptUnitBlock{}, fmt.Errorf("get script unit %d: %w", id, err)
	}
	blocks, err := s.scriptUnitBlocks(ctx, []db.VisibleScriptUnit{unit}, nil)
	if err != nil {
		return gen.ScriptUnitBlock{}, err
	}
	if len(blocks) == 0 {
		// 媒体或脚本创作者在这一步之前刚好被隐藏
		return gen.ScriptUnitBlock{}, ErrNotFound
	}
	return blocks[0], nil
}

// ListScriptUnits 是首页的「最新」：按脚本的发布时间倒序，最新的在前，同一时间 id 大的在前（D29）。
func (s *Service) ListScriptUnits(ctx context.Context, page int) (gen.ScriptUnitPage, error) {
	total, err := s.q.CountScriptUnits(ctx)
	if err != nil {
		return gen.ScriptUnitPage{}, fmt.Errorf("count script units: %w", err)
	}
	if err := checkPage(page, total); err != nil {
		return gen.ScriptUnitPage{}, err
	}
	units, err := s.q.ListScriptUnits(ctx, db.ListScriptUnitsParams{Limit: PageSize, Offset: offset(page)})
	if err != nil {
		return gen.ScriptUnitPage{}, fmt.Errorf("list script units: %w", err)
	}
	blocks, err := s.scriptUnitBlocks(ctx, units, nil)
	if err != nil {
		return gen.ScriptUnitPage{}, err
	}
	return gen.ScriptUnitPage{
		Items:      blocks,
		Page:       page,
		PageSize:   PageSize,
		TotalItems: int(total),
		TotalPages: pages(total),
	}, nil
}

// scriptUnitBlocks 把一批单元行拼成脚本单元块，顺序不变。
// known 是已经拼好的媒体卡片，按媒体 id 放着：媒体页上所有单元嵌的都是同一个媒体，不用再取。
// 媒体或脚本创作者取不到的行跳过，理由同 mediaCards。
func (s *Service) scriptUnitBlocks(
	ctx context.Context,
	units []db.VisibleScriptUnit,
	known map[int64]gen.MediaCard,
) ([]gen.ScriptUnitBlock, error) {
	blocks := make([]gen.ScriptUnitBlock, 0, len(units))
	if len(units) == 0 {
		return blocks, nil
	}

	unitIDs := make([]int64, 0, len(units))
	creatorIDs := make([]int64, 0, len(units))
	mediaIDs := make([]int64, 0, len(units))
	for _, u := range units {
		unitIDs = append(unitIDs, u.ID)
		creatorIDs = append(creatorIDs, u.ScriptCreatorID)
		if _, ok := known[u.MediaID]; !ok {
			mediaIDs = append(mediaIDs, u.MediaID)
		}
	}

	creators, err := s.scriptCreatorSummaries(ctx, uniqueIDs(creatorIDs))
	if err != nil {
		return nil, err
	}

	cards := make(map[int64]gen.MediaCard, len(known)+len(mediaIDs))
	for id, card := range known {
		cards[id] = card
	}
	if len(mediaIDs) > 0 {
		media, err := s.q.ListMedia(ctx, uniqueIDs(mediaIDs))
		if err != nil {
			return nil, fmt.Errorf("load media of script units: %w", err)
		}
		loaded, err := s.mediaCards(ctx, media)
		if err != nil {
			return nil, err
		}
		for _, card := range loaded {
			cards[card.ID] = card
		}
	}

	// 先给每个单元放一个空数组：没有脚本种类、没有 post 的都要回 []，不能回 null
	kindsByUnit := make(map[int64][]gen.ScriptKind, len(units))
	postsByUnit := make(map[int64][]gen.Post, len(units))
	for _, id := range unitIDs {
		kindsByUnit[id] = []gen.ScriptKind{}
		postsByUnit[id] = []gen.Post{}
	}
	kinds, err := s.q.ListScriptUnitKinds(ctx, unitIDs)
	if err != nil {
		return nil, fmt.Errorf("list script unit kinds: %w", err)
	}
	for _, k := range kinds {
		kindsByUnit[k.ScriptUnitID] = append(kindsByUnit[k.ScriptUnitID], gen.ScriptKind(k.Kind))
	}
	posts, err := s.q.ListPosts(ctx, unitIDs)
	if err != nil {
		return nil, fmt.Errorf("list posts of script units: %w", err)
	}
	for _, p := range posts {
		postsByUnit[p.ScriptUnitID] = append(postsByUnit[p.ScriptUnitID], gen.Post{
			URL:         p.Url,
			Platform:    p.Platform,
			IsFree:      !p.IsPaid,
			PublishedAt: utc(p.PublishedAt),
		})
	}

	for _, u := range units {
		card, ok := cards[u.MediaID]
		if !ok {
			continue
		}
		creator, ok := creators[u.ScriptCreatorID]
		if !ok {
			continue
		}
		blocks = append(blocks, gen.ScriptUnitBlock{
			ID:            u.ID,
			CreatedAt:     u.CreatedAt.UTC(),
			PublishedAt:   utc(u.PublishedAt),
			ScriptKinds:   kindsByUnit[u.ID],
			ScriptCreator: creator,
			Media:         card,
			Posts:         postsByUnit[u.ID],
		})
	}
	return blocks, nil
}
