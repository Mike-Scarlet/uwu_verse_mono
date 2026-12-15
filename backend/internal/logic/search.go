package logic

import (
	"context"
	"fmt"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
)

// SearchLimit 是搜索接口每组（媒体、媒体创作者、脚本创作者）最多给的条数。由服务端定，不做参数，
// 理由同 PageSize（D52）。不分页、不给总数：第 8、9 节定的「各给前几条」，宽泛的词靠加词收窄。
const SearchLimit = 20

// Search 查作品名（含番号）、两类创作者的名字，连同别名（D20）。
// 归一、匹配、排序都在 SQL 里（D36），这里只管按排好序的 id 把块拼出来，拼法和列表接口是同一套。
// 查不到、或者查询词归一后是空的，三组都是空数组，不是错误。
func (s *Service) Search(ctx context.Context, q string) (gen.SearchResults, error) {
	mediaIDs, err := s.q.SearchMedia(ctx, db.SearchMediaParams{MaxRows: SearchLimit, Q: q})
	if err != nil {
		return gen.SearchResults{}, fmt.Errorf("search media: %w", err)
	}
	media, err := s.q.ListMedia(ctx, mediaIDs)
	if err != nil {
		return gen.SearchResults{}, fmt.Errorf("load media found by search: %w", err)
	}
	cards, err := s.mediaCards(ctx, media)
	if err != nil {
		return gen.SearchResults{}, err
	}

	mediaCreatorIDs, err := s.q.SearchMediaCreators(ctx, db.SearchMediaCreatorsParams{MaxRows: SearchLimit, Q: q})
	if err != nil {
		return gen.SearchResults{}, fmt.Errorf("search media creators: %w", err)
	}
	mediaCreators, err := s.mediaCreatorSummaries(ctx, mediaCreatorIDs)
	if err != nil {
		return gen.SearchResults{}, err
	}

	scriptCreatorIDs, err := s.q.SearchScriptCreators(ctx, db.SearchScriptCreatorsParams{MaxRows: SearchLimit, Q: q})
	if err != nil {
		return gen.SearchResults{}, fmt.Errorf("search script creators: %w", err)
	}
	scriptCreators, err := s.scriptCreatorSummaries(ctx, scriptCreatorIDs)
	if err != nil {
		return gen.SearchResults{}, err
	}

	return gen.SearchResults{
		Limit:          SearchLimit,
		Media:          pickInOrder(mediaIDs, cardsByID(cards)),
		MediaCreators:  pickInOrder(mediaCreatorIDs, mediaCreators),
		ScriptCreators: pickInOrder(scriptCreatorIDs, scriptCreators),
	}, nil
}
