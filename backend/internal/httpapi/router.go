package httpapi

import (
	"fmt"
	"net/http"

	"github.com/getkin/kin-openapi/openapi3filter"
	"github.com/getkin/kin-openapi/routers"
	legacyrouter "github.com/getkin/kin-openapi/routers/legacy"

	gen "github.com/mike-scarlet/uwuverse-backend/internal/httpapi/gen"
	"github.com/mike-scarlet/uwuverse-backend/internal/logic"
)

// NewRouter 返回挂在 /api/ 下的整套接口，两层：外层按契约校验请求，内层是生成的骨架。
// 校验要放在骨架前面（第 3 步留给这一步的）：骨架自己绑不上参数时回的是纯文本的 400，
// 不是 D46 的错误体；校验先拦下来，错误体就由校验这一层写。
func NewRouter(svc *logic.Service) (http.Handler, error) {
	// 契约是生成代码时嵌进二进制的，和骨架一定是同一份
	spec, err := gen.GetSpec()
	if err != nil {
		return nil, fmt.Errorf("load embedded OpenAPI spec: %w", err)
	}
	// NewRouter 顺带把契约本身校验一遍：契约坏了，服务就不起来
	router, err := legacyrouter.NewRouter(spec)
	if err != nil {
		return nil, fmt.Errorf("build router from OpenAPI spec: %w", err)
	}
	api := gen.HandlerWithOptions(newStrictHandler(svc), gen.StdHTTPServerOptions{
		// 同 newStrictHandler：正常走不到，只是不让纯文本的错误漏出去
		ErrorHandlerFunc: func(w http.ResponseWriter, _ *http.Request, err error) {
			writeError(w, http.StatusBadRequest, codeBadRequest, err.Error())
		},
	})
	return validateRequest(router, api), nil
}

// validateRequest 按契约校验请求，过了才交给骨架。不在契约里的请求到不了业务层。
func validateRequest(router routers.Router, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// 契约里只有 GET。HEAD 和 GET 是同一个响应，照 GET 校验
		matched := r
		if r.Method == http.MethodHead {
			matched = r.Clone(r.Context())
			matched.Method = http.MethodGet
		}
		route, pathParams, err := router.FindRoute(matched)
		if err != nil {
			// 不在契约里的请求：没有这个路径，或者方法不对。交给路由器回它自己的
			// 404 / 405（405 带着 Allow 头），业务层到不了
			next.ServeHTTP(w, r)
			return
		}
		input := &openapi3filter.RequestValidationInput{
			Request:    matched,
			PathParams: pathParams,
			Route:      route,
			// 接口全是公开的 GET，没有要登录的，鉴权一律放行
			Options: &openapi3filter.Options{AuthenticationFunc: openapi3filter.NoopAuthenticationFunc},
		}
		if err := openapi3filter.ValidateRequest(r.Context(), input); err != nil {
			writeError(w, http.StatusBadRequest, codeBadRequest, err.Error())
			return
		}
		next.ServeHTTP(w, r)
	})
}
