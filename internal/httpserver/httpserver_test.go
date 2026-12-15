package httpserver

import (
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"
)

func TestAuth(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	// 未配置 token：直接放行，不校验 Authorization。
	h := Auth("", next)
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("no-token should pass, got %d", rec.Code)
	}

	h = Auth("secret", next)
	cases := []struct {
		name   string
		header string
		want   int
	}{
		{"correct", "Bearer secret", http.StatusOK},
		{"lowercase bearer", "bearer secret", http.StatusOK},
		{"wrong token", "Bearer other", http.StatusUnauthorized},
		{"missing header", "", http.StatusUnauthorized},
		{"no bearer prefix", "secret", http.StatusUnauthorized},
	}
	for _, c := range cases {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		if c.header != "" {
			req.Header.Set("Authorization", c.header)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != c.want {
			t.Errorf("%s: got %d want %d", c.name, rec.Code, c.want)
		}
		if c.want == http.StatusUnauthorized && rec.Header().Get("WWW-Authenticate") == "" {
			t.Errorf("%s: expected WWW-Authenticate header", c.name)
		}
	}
}

func TestSessionTracker(t *testing.T) {
	// timeout <= 0：不清理直接返回 next。
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	plain := SessionTracker(0, func(string) {}, next)
	rec := httptest.NewRecorder()
	plain.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/mcp", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d", rec.Code)
	}

	var mu sync.Mutex
	cleared := map[string]bool{}
	clear := func(sid string) {
		mu.Lock()
		cleared[sid] = true
		mu.Unlock()
	}
	h := SessionTracker(20*time.Millisecond, clear, next)

	call := func(sid string) {
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("Mcp-Session-Id", sid)
		h.ServeHTTP(httptest.NewRecorder(), req)
	}

	call("old-session")
	time.Sleep(35 * time.Millisecond)
	// 新请求触发清理：old-session 已超时应被清理，new-session 刚开始不应被清理。
	call("new-session")
	mu.Lock()
	if !cleared["old-session"] {
		t.Errorf("old-session should be cleared")
	}
	if cleared["new-session"] {
		t.Errorf("new-session should not be cleared yet")
	}
	mu.Unlock()
}
