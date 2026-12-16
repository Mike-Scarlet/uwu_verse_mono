package logic

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// GetMedia 是媒体块：媒体卡片的全部，加下载方式和这个媒体上全部脚本单元。
func (s *Service) GetMedia(ctx context.Context, id int64) (gen.MediaBlock, error) {
	media, err := s.q.GetMedia(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return gen.MediaBlock{}, ErrNotFound
	}
	if err != nil {
		return gen.MediaBlock{}, fmt.Errorf("get media %d: %w", id, err)
	}
	cards, err := s.mediaCards(ctx, []db.VisibleMedia{media})
	if err != nil {
		return gen.MediaBlock{}, err
	}
	if len(cards) == 0 {
		// 名下创作者在这一步之前刚好被隐藏
		return gen.MediaBlock{}, ErrNotFound
	}
	card := cards[0]

	downloads, err := s.q.ListMediaDownloads(ctx, []int64{id})
	if err != nil {
		return gen.MediaBlock{}, fmt.Errorf("list downloads of media %d: %w", id, err)
	}
	list := make([]gen.Download, 0, len(downloads))
	for _, d := range downloads {
		list = append(list, gen.Download{Platform: d.Platform, URL: d.Url, AffiliateURL: d.AffiliateUrl})
	}

	units, err := s.q.ListScriptUnitsByMedia(ctx, id)
	if err != nil {
		return gen.MediaBlock{}, fmt.Errorf("list script units of media %d: %w", id, err)
	}
	// 脚本单元里嵌的媒体卡片就是这个媒体自己的，不用再取一遍
	blocks, err := s.scriptUnitBlocks(ctx, units, map[int64]gen.MediaCard{id: card})
	if err != nil {
		return gen.MediaBlock{}, err
	}

	// 平台发布时间：来源帖里最早的一条，一条都没有就是 null（D29）
	publishedAt, err := s.q.GetMediaPublishedAt(ctx, id)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return gen.MediaBlock{}, fmt.Errorf("get published time of media %d: %w", id, err)
	}

	return gen.MediaBlock{
		ID:           card.ID,
		Title:        card.Title,
		MediaType:    card.MediaType,
		ThumbnailURL: card.ThumbnailURL,
		CreatedAt:    card.CreatedAt,
		PublishedAt:  publishedAt,
		Tags:         card.Tags,
		MediaCreator: card.MediaCreator,
		Downloads:    list,
		ScriptUnits:  blocks,
	}, nil
}

// ListMedia 是「最新媒体」页的列表（D62）：全站可见的媒体，没挂脚本的一样在。
// mediaType 空是全部，非空只给这一种（契约的 MediaType 枚举，httpapi 已校验过）。
// 按收录时间倒序，同一时间 id 大的在前——和其他媒体列表同一口径。
func (s *Service) ListMedia(ctx context.Context, mediaType string, page int) (gen.MediaCardPage, error) {
	var (
		total int64
		media []db.VisibleMedia
		err   error
	)
	if mediaType == "" {
		if total, err = s.q.CountAllMedia(ctx); err != nil {
			return gen.MediaCardPage{}, fmt.Errorf("count all media: %w", err)
		}
	} else {
		if total, err = s.q.CountMediaByType(ctx, mediaType); err != nil {
			return gen.MediaCardPage{}, fmt.Errorf("count %s media: %w", mediaType, err)
		}
	}
	// 总数到手就先翻页，再算偏移去取列表：不然一个很大的页码会在 offset 里溢出（checkPage 的注释是同一条理由）
	if err := checkPage(page, total); err != nil {
		return gen.MediaCardPage{}, err
	}
	if mediaType == "" {
		if media, err = s.q.ListAllMedia(ctx, db.ListAllMediaParams{Limit: PageSize, Offset: offset(page)}); err != nil {
			return gen.MediaCardPage{}, fmt.Errorf("list all media: %w", err)
		}
	} else {
		if media, err = s.q.ListMediaByType(ctx, db.ListMediaByTypeParams{
			MediaType: mediaType,
			Limit:     PageSize,
			Offset:    offset(page),
		}); err != nil {
			return gen.MediaCardPage{}, fmt.Errorf("list %s media: %w", mediaType, err)
		}
	}
	cards, err := s.mediaCards(ctx, media)
	if err != nil {
		return gen.MediaCardPage{}, err
	}
	return newMediaCardPage(cards, page, total), nil
}

// mediaCards 把一批媒体行拼成媒体卡片，顺序不变。名下创作者取不到的行跳过
// （取的时候还在视图里，拼的时候已经被隐藏了）。
func (s *Service) mediaCards(ctx context.Context, media []db.VisibleMedia) ([]gen.MediaCard, error) {
	cards := make([]gen.MediaCard, 0, len(media))
	if len(media) == 0 {
		return cards, nil
	}
	creatorIDs := make([]int64, 0, len(media))
	mediaIDs := make([]int64, 0, len(media))
	for _, m := range media {
		creatorIDs = append(creatorIDs, m.MediaCreatorID)
		mediaIDs = append(mediaIDs, m.ID)
	}
	creators, err := s.mediaCreatorSummaries(ctx, uniqueIDs(creatorIDs))
	if err != nil {
		return nil, err
	}

	// 先给每个媒体放一个空数组：没 tag 的媒体要回 []，不能回 null
	tagsByMedia := make(map[int64][]gen.Tag, len(media))
	for _, id := range mediaIDs {
		tagsByMedia[id] = []gen.Tag{}
	}
	tags, err := s.q.ListMediaTags(ctx, mediaIDs)
	if err != nil {
		return nil, fmt.Errorf("list media tags: %w", err)
	}
	for _, t := range tags {
		tagsByMedia[t.MediaID] = append(tagsByMedia[t.MediaID], gen.Tag{ID: t.TagID, Name: t.Name})
	}

	for _, m := range media {
		creator, ok := creators[m.MediaCreatorID]
		if !ok {
			continue
		}
		cards = append(cards, gen.MediaCard{
			ID:           m.ID,
			Title:        m.Title,
			MediaType:    gen.MediaType(m.MediaType),
			ThumbnailURL: s.thumbnailURL(m.ThumbnailKey),
			CreatedAt:    m.CreatedAt.UTC(),
			Tags:         tagsByMedia[m.ID],
			MediaCreator: creator,
		})
	}
	return cards, nil
}

// thumbnailURL：库里存的是图床 key，域名由这里拼上（D31）。缺缩略图就是 nil。
func (s *Service) thumbnailURL(key *string) *string {
	if key == nil {
		return nil
	}
	url := s.imageBaseURL + "/" + *key
	return &url
}
