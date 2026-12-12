package main

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// panic 恢复之后回的是 D46 的错误体（业务码 50001），不是纯文本；panic 的内容只进日志。
func TestRecoverWritesErrorBody(t *testing.T) {
	// 默认的日志会往 stderr 打一大段堆栈，测试里不要
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))

	handler := withRecover(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		panic("boom")
	}))
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media/1", nil))

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("状态码 = %d，要 500。响应体：%s", rec.Code, rec.Body.String())
	}
	var got map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("响应体不是 JSON：%v。响应体：%s", err, rec.Body.String())
	}
	if got["code"] != float64(50001) || got["message"] != "internal error" {
		t.Fatalf("错误体 = %v", got)
	}
	if strings.Contains(rec.Body.String(), "boom") {
		t.Fatalf("panic 的内容漏进了响应体：%s", rec.Body.String())
	}
}
