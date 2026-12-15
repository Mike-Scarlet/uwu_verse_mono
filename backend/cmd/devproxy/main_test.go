package main

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

// 回声上游：第一行是自己的名字，后面是收到的 method、path、query、X-Forwarded-For，
// 代理把请求转给了谁、转发保真与否一看便知
func echoServer(t *testing.T, name string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(strings.Join([]string{
			name,
			r.Method,
			r.URL.Path,
			r.URL.RawQuery,
			r.Header.Get("X-Forwarded-For"),
		}, "\n")))
	}))
}

func newTestProxy(t *testing.T, apiRaw, webRaw string) http.Handler {
	t.Helper()
	logger := slog.New(slog.NewJSONHandler(io.Discard, nil))
	api, err := url.Parse(apiRaw)
	if err != nil {
		t.Fatalf("parse api upstream: %v", err)
	}
	web, err := url.Parse(webRaw)
	if err != nil {
		t.Fatalf("parse web upstream: %v", err)
	}
	return newProxyHandler(logger, api, web)
}

func TestRoutesByPathPrefix(t *testing.T) {
	api := echoServer(t, "api")
	defer api.Close()
	web := echoServer(t, "web")
	defer web.Close()
	handler := newTestProxy(t, api.URL, web.URL)

	cases := []struct {
		path       string
		toAPI      bool
		wantMethod string
		wantPath   string
		wantQuery  string
	}{
		// 契约路径自带 /api 前缀（D28），代理不改路径，path 和 query 原样到 Go
		{path: "/api/script_units?page=1", toAPI: true, wantMethod: http.MethodGet, wantPath: "/api/script_units", wantQuery: "page=1"},
		{path: "/api", toAPI: true, wantMethod: http.MethodGet, wantPath: "/api"},
		{path: "/api/search?q=ssis", toAPI: true, wantMethod: http.MethodPost, wantPath: "/api/search", wantQuery: "q=ssis"},
		// 其余全给前端，同样原样
		{path: "/", toAPI: false, wantMethod: http.MethodGet, wantPath: "/"},
		{path: "/media/2?author=2", toAPI: false, wantMethod: http.MethodGet, wantPath: "/media/2", wantQuery: "author=2"},
		// 前缀相似的别误伤：/apix 不是 /api
		{path: "/apix", toAPI: false, wantMethod: http.MethodGet, wantPath: "/apix"},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			req := httptest.NewRequest(tc.wantMethod, tc.path, nil)
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d, want 200", rec.Code)
			}
			parts := strings.SplitN(rec.Body.String(), "\n", 5)
			if len(parts) < 5 {
				t.Fatalf("echo body too short: %q", rec.Body.String())
			}
			wantName := "web"
			if tc.toAPI {
				wantName = "api"
			}
			if parts[0] != wantName {
				t.Errorf("routed to %s upstream, want %s", parts[0], wantName)
			}
			if parts[1] != tc.wantMethod || parts[2] != tc.wantPath || parts[3] != tc.wantQuery {
				t.Errorf("upstream saw %s %s?%s, want %s %s?%s", parts[1], parts[2], parts[3], tc.wantMethod, tc.wantPath, tc.wantQuery)
			}
			if parts[4] == "" {
				t.Error("X-Forwarded-For not set")
			}
		})
	}
}

func TestUpstreamDownIs502(t *testing.T) {
	dead := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	deadURL := dead.URL
	dead.Close() // 立刻关掉：端口没人听，连接必拒

	web := echoServer(t, "web")
	defer web.Close()
	handler := newTestProxy(t, deadURL, web.URL)

	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/media/1", nil))
	if rec.Code != http.StatusBadGateway {
		t.Errorf("status = %d, want 502", rec.Code)
	}

	// 另一边照常
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}
