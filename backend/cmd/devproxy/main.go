// 本机用的反向代理（第 7 步，D60）：浏览器那次同源的 /api 转给 Go，其余转给前端。
// 生产构建的前端进程不带开发期那个 Vite 代理（AGENTS.md「本机跑生产构建」），搜索页全靠
// 浏览器取数，没有这一层整页废。发布管线的代理按部署拓扑（D41）另选，这份是本机验收
// （scripts/test-acceptance.sh）和本机直跑生产构建时用的。
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	addr := envOr("DEVPROXY_ADDR", "127.0.0.1:3002")
	apiUpstream := mustURL(logger, "DEVPROXY_API_UPSTREAM", "http://127.0.0.1:8082")
	webUpstream := mustURL(logger, "DEVPROXY_WEB_UPSTREAM", "http://127.0.0.1:3003")

	handler := withRequestLog(newProxyHandler(logger, apiUpstream, webUpstream))
	srv := &http.Server{
		Addr:              addr,
		Handler:           http.TimeoutHandler(handler, 10*time.Second, "timeout\n"),
		ReadHeaderTimeout: 5 * time.Second,
	}

	// 优雅退出：先停收请求，再等在途请求结束
	done := make(chan struct{})
	go func() {
		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		<-sig
		logger.Info("shutting down")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		close(done)
	}()

	logger.Info("listening",
		slog.String("addr", addr),
		slog.String("api", apiUpstream.String()),
		slog.String("web", webUpstream.String()),
	)
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server exited", slog.Any("err", err))
		os.Exit(1)
	}
	<-done
}

// 路径前缀 /api 的请求转给 Go，其余转给前端。路径原样透传：契约路径自带 /api 前缀（D28），
// Go 按带前缀的路径服务，代理不改路径。
func newProxyHandler(logger *slog.Logger, apiUpstream, webUpstream *url.URL) http.Handler {
	api := singleHostProxy(logger, apiUpstream)
	web := singleHostProxy(logger, webUpstream)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		web.ServeHTTP(w, r)
	})
}

func singleHostProxy(logger *slog.Logger, target *url.URL) *httputil.ReverseProxy {
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		// 浏览器取消预取（NuxtLink 挂着就预取 _payload.json，取消很常见）：请求方都没了，不用喊
		if errors.Is(err, context.Canceled) {
			return
		}
		// 上游连不上：浏览器侧按 apiError.ts 的约定当 502，原因只进日志
		logger.Error("upstream failed",
			slog.String("upstream", target.String()),
			slog.String("path", r.URL.Path),
			slog.Any("err", err),
		)
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte("bad gateway\n"))
	}
	return proxy
}

func withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		slog.Info("request",
			slog.String("method", r.Method),
			slog.String("path", r.URL.Path),
			slog.Int("status", rec.status),
			slog.Duration("duration", time.Since(start)),
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) {
	r.status = code
	r.ResponseWriter.WriteHeader(code)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func mustURL(logger *slog.Logger, key, fallback string) *url.URL {
	raw := envOr(key, fallback)
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Host == "" {
		logger.Error("invalid upstream url", slog.String("key", key), slog.String("value", raw))
		os.Exit(1)
	}
	return u
}
