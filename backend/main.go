// uwuverse 后端入口。/health 探活并真探数据库；/api/ 是读接口（第 4 步），装配在 internal/httpapi。
// 运维件第一天配齐（D42）：slog 结构化日志、panic 恢复、请求日志、每请求超时、优雅退出。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/mike-scarlet/uwuverse-backend/internal/db"
	"github.com/mike-scarlet/uwuverse-backend/internal/httpapi"
	"github.com/mike-scarlet/uwuverse-backend/internal/logic"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		logger.Error("DATABASE_URL is required")
		os.Exit(1)
	}
	// 图床的对外地址。库里只存 key，缺了它拼不出缩略图地址，所以同样是必填（D31）
	imageBaseURL := os.Getenv("IMAGE_BASE_URL")
	if imageBaseURL == "" {
		logger.Error("IMAGE_BASE_URL is required")
		os.Exit(1)
	}

	// 监听端口：默认 8080，可用 PORT 换。验收要在独立端口再起一份时，和平时在跑的这份并存
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	pool, err := pgxpool.New(context.Background(), dsn)
	if err != nil {
		logger.Error("connect to postgres failed", slog.Any("err", err))
		os.Exit(1)
	}
	defer pool.Close()

	// 启动 fail-fast（D42）：连不上数据库就不起来
	pingCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	err = pool.Ping(pingCtx)
	cancel()
	if err != nil {
		logger.Error("ping postgres failed", slog.Any("err", err))
		os.Exit(1)
	}

	// 契约坏了会在这里报错：起不来，好过起来以后接口全不对
	api, err := httpapi.NewRouter(logic.New(db.New(pool), imageBaseURL))
	if err != nil {
		logger.Error("build api router failed", slog.Any("err", err))
		os.Exit(1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(ctx); err != nil {
			writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "db_down"})
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.Handle("/api/", api)

	handler := withRequestLog(withRecover(mux))
	srv := &http.Server{
		Addr:              ":" + port,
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

	logger.Info("listening", slog.String("addr", srv.Addr))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		logger.Error("server exited", slog.Any("err", err))
		os.Exit(1)
	}
	<-done
}

func withRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				slog.Error("panic recovered",
					slog.Any("panic", v),
					slog.String("stack", string(debug.Stack())),
				)
				// 接口的错误体是 D46 的形状，业务码 50001。原因只进日志
				writeJSON(w, http.StatusInternalServerError, map[string]any{"code": 50001, "message": "internal error"})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func withRequestLog(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		// /health 是探针，不进访问日志
		if r.URL.Path == "/health" {
			return
		}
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

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
