// uwuverse 图床服务入口。收图只验不加工（D54）：上传接口＋发文件＋sqlite 账本＋图片目录，
// 自成一体，跟主站的唯一约定是 key 在 {IMAGE_BASE_URL}/{key} 能取到。
// 运维件照 backend/main.go 的模式（D42）：slog 结构化日志、panic 恢复、请求日志、优雅退出。
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/mike-scarlet/uwuverse-imghost/internal/catalog"
	"github.com/mike-scarlet/uwuverse-imghost/internal/httpapi"
	"github.com/mike-scarlet/uwuverse-imghost/internal/store"
)

// 配置全走环境变量（docs/image-host.md §7）。默认值相对进程工作目录，
// 本机从 imghost/ 目录跑：`cd imghost && go run .`，数据落在 imghost/data/（不进 git）。
func loadConfig(logger *slog.Logger) (addr, dir, db, token string) {
	addr = getenv("IMGHOST_ADDR", "127.0.0.1:8090")
	dir = getenv("IMGHOST_DIR", "data/images")
	db = getenv("IMGHOST_DB", "data/ledger.sqlite3")
	token = os.Getenv("IMGHOST_TOKEN")
	if token == "" {
		logger.Error("IMGHOST_TOKEN is required")
		os.Exit(1)
	}
	return addr, dir, db, token
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger)

	addr, dir, db, token := loadConfig(logger)

	// sqlite 只建文件不建目录，目录先补上
	if err := os.MkdirAll(filepath.Dir(db), 0o755); err != nil {
		logger.Error("make db dir failed", slog.Any("err", err))
		os.Exit(1)
	}
	cat, err := catalog.Open(db)
	if err != nil {
		logger.Error("open catalog failed", slog.Any("err", err))
		os.Exit(1)
	}
	defer cat.Close()

	st, err := store.New(dir)
	if err != nil {
		logger.Error("open image dir failed", slog.Any("err", err))
		os.Exit(1)
	}

	handler := httpapi.New(httpapi.Deps{Store: st, Catalog: cat, Token: token})
	srv := &http.Server{
		Addr:              addr,
		Handler:           withRequestLog(withRecover(handler)),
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

	logger.Info("listening", slog.String("addr", addr), slog.String("dir", dir), slog.String("db", db))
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
				writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "internal_error"})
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
