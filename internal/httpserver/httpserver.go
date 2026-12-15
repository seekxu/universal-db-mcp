// Package httpserver 提供 HTTP 模式使用的中间件：Bearer Token 鉴权与 MCP 会话空闲清理。
package httpserver

import (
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
func SessionTracker(timeout time.Duration, clear func(sessionID string), next http.Handler) http.Handler {
	if timeout <= 0 {
		return next
	}
	var mu sync.Mutex
	lastSeen := map[string]time.Time{}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sid := r.Header.Get("Mcp-Session-Id")
		if sid != "" {
			mu.Lock()
			lastSeen[sid] = time.Now()
			for k, t := range lastSeen {
				if time.Since(t) > timeout {
					delete(lastSeen, k)
					clear(k)
				}
			}
			mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}
