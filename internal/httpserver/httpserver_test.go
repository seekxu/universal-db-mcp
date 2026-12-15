package httpserver

import (
	"context"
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

// TestSessionTrackerTimedSweep 验证传入 ctx 后，后台定时清理无需任何新请求即可回收
// 空闲会话状态，解决"会话空闲后无请求导致状态永久残留"的问题。
func TestSessionTrackerTimedSweep(t *testing.T) {
	var mu sync.Mutex
	cleared := map[string]bool{}
	clear := func(sid string) {
		mu.Lock()
		cleared[sid] = true
		mu.Unlock()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {})
	h := SessionTracker(15*time.Millisecond, clear, next, ctx)

	// 只发起一次请求注册会话，之后不再发送任何请求。
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("Mcp-Session-Id", "idle-session")
	h.ServeHTTP(httptest.NewRecorder(), req)

	// 等待超过 timeout + 一个 tick，依赖后台 goroutine 自行清理。
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		mu.Lock()
		done := cleared["idle-session"]
		mu.Unlock()
		if done {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("idle-session was not cleared by the background sweep without a new request")
}
