package logic

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// ── tag ──────────────────────────────────────────────────────

// GetTag 是 tag 页的详情。tag 没有隐藏一说（D61），不存在就是 404。
func (s *Service) GetTag(ctx context.Context, id int64) (gen.Tag, error) {
	tag, err := s.q.GetTag(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.Tag{}, ErrNotFound
	}
	if err != nil {
		return gen.Tag{}, fmt.Errorf("get tag %d: %w", id, err)
	}
	return gen.Tag{ID: tag.ID, Name: tag.Name}, nil
}

// ListTagMedia 挂这个 tag 的媒体，一张卡片一条。
// 按媒体的收录时间倒序，同一时间 id 大的在前——和创作者页的媒体列表同一口径。
func (s *Service) ListTagMedia(ctx context.Context, tagID int64, page int) (gen.MediaCardPage, error) {
	// tag 自己先得存在：不存在回 404，不回「页码超出范围」
	if _, err := s.GetTag(ctx, tagID); err != nil {
		return gen.MediaCardPage{}, err
	}
	total, err := s.q.CountTagMedia(ctx, tagID)
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("count media of tag %d: %w", tagID, err)
	}
	if err := checkPage(page, total); err != nil {
		return gen.MediaCardPage{}, err
	}
	media, err := s.q.ListTagMedia(ctx, db.ListTagMediaParams{
		TagID:  tagID,
		Limit:  PageSize,
		Offset: offset(page),
	})
	if err != nil {
		return gen.MediaCardPage{}, fmt.Errorf("list media of tag %d: %w", tagID, err)
	}
	cards, err := s.mediaCards(ctx, media)
	if err != nil {
		return gen.MediaCardPage{}, err
	}
	return newMediaCardPage(cards, page, total), nil
}
