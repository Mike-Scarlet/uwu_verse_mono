// Package httpapi 是接口层（D42 的 handler）：把生成的服务端骨架接到业务层上。
// 这一层只做三件事：按契约校验请求、把参数交给业务层、把错误翻成契约里的错误体。
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
	"github.com/mike-scarlet/uwuverse-backend/internal/logic"
)

// 业务码（D46）：HTTP 状态码 × 100 + 两位序号。契约里用到的是这四个。
const (
	codeBadRequest     = 40001 // 参数不合法
	codeNotFound       = 40401 // 没有这条记录，或者它是隐藏的
	codePageOutOfRange = 40402 // 页码大于总页数
	codeInternal       = 50001 // 服务端内部错误
)

// Server 实现生成的严格接口。每个方法只把参数交给业务层，把结果包成契约里的响应；
// 业务层的错误原样往回带，由 writeHandlerError 统一翻成错误体。
type Server struct {
	logic *logic.Service
}

// pageNumber 把 query 里的 page 翻成页码，缺省是 1（D52）。
// 0 和负数走不到这里，契约的校验在前面就拦了。
func pageNumber(p *int) int {
	if p == nil {
		return 1
	}
	return *p
}

func (s *Server) GetMediaCreator(ctx context.Context, req gen.GetMediaCreatorRequestObject) (gen.GetMediaCreatorResponseObject, error) {
	creator, err := s.logic.GetMediaCreator(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetMediaCreator200JSONResponse(creator), nil
}

func (s *Server) ListMediaCreatorMedia(ctx context.Context, req gen.ListMediaCreatorMediaRequestObject) (gen.ListMediaCreatorMediaResponseObject, error) {
	page, err := s.logic.ListMediaCreatorMedia(ctx, req.ID, pageNumber(req.Params.Page))
	if err != nil {
		return nil, err
	}
	return gen.ListMediaCreatorMedia200JSONResponse(page), nil
}

func (s *Server) GetScriptCreator(ctx context.Context, req gen.GetScriptCreatorRequestObject) (gen.GetScriptCreatorResponseObject, error) {
	creator, err := s.logic.GetScriptCreator(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetScriptCreator200JSONResponse(creator), nil
}

func (s *Server) ListScriptCreatorMedia(ctx context.Context, req gen.ListScriptCreatorMediaRequestObject) (gen.ListScriptCreatorMediaResponseObject, error) {
	page, err := s.logic.ListScriptCreatorMedia(ctx, req.ID, pageNumber(req.Params.Page))
	if err != nil {
		return nil, err
	}
	return gen.ListScriptCreatorMedia200JSONResponse(page), nil
}

func (s *Server) GetTag(ctx context.Context, req gen.GetTagRequestObject) (gen.GetTagResponseObject, error) {
	tag, err := s.logic.GetTag(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetTag200JSONResponse(tag), nil
}

func (s *Server) ListTagMedia(ctx context.Context, req gen.ListTagMediaRequestObject) (gen.ListTagMediaResponseObject, error) {
	page, err := s.logic.ListTagMedia(ctx, req.ID, pageNumber(req.Params.Page))
	if err != nil {
		return nil, err
	}
	return gen.ListTagMedia200JSONResponse(page), nil
}

// type 不在枚举里的值在路由前的契约校验就拦了（40001），到这里的一定是 video、audio 或者没有
func (s *Server) ListMedia(ctx context.Context, req gen.ListMediaRequestObject) (gen.ListMediaResponseObject, error) {
	mediaType := ""
	if req.Params.Type != nil {
		mediaType = string(*req.Params.Type)
	}
	page, err := s.logic.ListMedia(ctx, mediaType, pageNumber(req.Params.Page))
	if err != nil {
		return nil, err
	}
	return gen.ListMedia200JSONResponse(page), nil
}

func (s *Server) GetMedia(ctx context.Context, req gen.GetMediaRequestObject) (gen.GetMediaResponseObject, error) {
	media, err := s.logic.GetMedia(ctx, req.ID)
	if err != nil {
		return nil, err
	}
	return gen.GetMedia200JSONResponse(media), nil
}

func (s *Server) ListScriptUnits(ctx context.Context, req gen.ListScriptUnitsRequestObject) (gen.ListScriptUnitsResponseObject, error) {
	page, err := s.logic.ListScriptUnits(ctx, pageNumber(req.Params.Page))
	if err != nil {
		return nil, err
	}
	return gen.ListScriptUnits200JSONResponse(page), nil
}

// q 是必填的，缺了、空了在契约校验那层就拦了；归一后在 SQL 里做，这里原样往下交（D36）。
func (s *Server) Search(ctx context.Context, req gen.SearchRequestObject) (gen.SearchResponseObject, error) {
	results, err := s.logic.Search(ctx, req.Params.Q)
	if err != nil {
		return nil, err
	}
	return gen.Search200JSONResponse(results), nil
}

// newStrictHandler 把 Server 包成生成的骨架认得的接口。两个出错时的写法都换成 D46 的错误体：
// 骨架默认写的是纯文本。
func newStrictHandler(svc *logic.Service) gen.ServerInterface {
	return gen.NewStrictHandlerWithOptions(&Server{logic: svc}, nil, gen.StrictHTTPServerOptions{
		// 业务层往回带错误时走这里
		ResponseErrorHandlerFunc: writeHandlerError,
		// 正常走不到：参数错误在更前面的契约校验就拦了。留着是不让纯文本的错误漏出去
		RequestErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, codeBadRequest, err.Error())
		},
	})
}

// writeHandlerError 把业务层的错误翻成契约里的错误体（D46）。
func writeHandlerError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, logic.ErrNotFound):
		writeError(w, http.StatusNotFound, codeNotFound, "record not found")
	case errors.Is(err, logic.ErrPageOutOfRange):
		writeError(w, http.StatusNotFound, codePageOutOfRange, "page out of range")
	default:
		// 数据库出错之类的。原因只进日志，不回给外面
		slog.ErrorContext(r.Context(), "request failed",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Any("err", err),
		)
		writeError(w, http.StatusInternalServerError, codeInternal, "internal error")
	}
}

// writeError 写 D46 的错误体。message 恒为英文，只给开发看。
func writeError(w http.ResponseWriter, status, code int, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(gen.Error{Code: code, Message: message})
}
