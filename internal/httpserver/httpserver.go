// Package httpserver 提供 HTTP 模式使用的中间件：Bearer Token 鉴权与 MCP 会话空闲清理。
package httpserver

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"sync"
	"time"
)

// Auth 在配置了 token 时校验 Authorization: Bearer <token>；token 为空时直接放行 next。
func Auth(token string, next http.Handler) http.Handler {
	if token == "" {
		return next
	}
	expected := []byte(token)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		ok := false
		if strings.HasPrefix(strings.ToLower(auth), "bearer ") {
			got := []byte(strings.TrimSpace(auth[7:]))
			ok = subtle.ConstantTimeCompare(got, expected) == 1
		}
		if !ok {
			w.Header().Set("WWW-Authenticate", `Bearer realm="universal-db-mcp"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// SessionTracker 记录每个 MCP 会话的最后访问时间，超过 timeout 未访问时调用 clear 清理该会话状态。
// timeout <= 0 时不做清理，直接返回 next。
//
// 清理通过两条路径触发：
//   - 请求捎带：每次带 Mcp-Session-Id 的请求到达时顺带清理已超时会话；
//   - 定时清理：若传入 ctx，则启动后台 goroutine 每隔 timeout 主动清理一次。
//
// 定时清理解决了"某会话空闲后再无任何请求、且其他会话也不活跃时，其状态永久残留"的问题。
// ctx 取消（如 HTTP 服务关闭）时后台 goroutine 退出。
func SessionTracker(timeout time.Duration, clear func(sessionID string), next http.Handler, ctx ...context.Context) http.Handler {
	if timeout <= 0 {
		return next
	}
	var mu sync.Mutex
	lastSeen := map[string]time.Time{}

	// sweep 清理所有已超时会话，并返回清理出的会话 ID 列表（在锁外调用 clear，避免回调持有锁）。
	sweep := func() []string {
		mu.Lock()
		var expired []string
		now := time.Now()
		for k, t := range lastSeen {
			if now.Sub(t) > timeout {
				delete(lastSeen, k)
				expired = append(expired, k)
			}
		}
		mu.Unlock()
		return expired
	}
	clearAll := func() {
		for _, k := range sweep() {
			clear(k)
		}
	}

	// 定时清理：仅在调用方传入 ctx 时启用。
	if len(ctx) > 0 && ctx[0] != nil {
		done := ctx[0].Done()
		go func() {
			ticker := time.NewTicker(timeout)
			defer ticker.Stop()
			for {
				select {
				case <-done:
					return
				case <-ticker.C:
					clearAll()
				}
			}
		}()
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid := r.Header.Get("Mcp-Session-Id")
		if sid != "" {
			mu.Lock()
			lastSeen[sid] = time.Now()
			mu.Unlock()
			clearAll()
		}
		next.ServeHTTP(w, r)
	})
}
