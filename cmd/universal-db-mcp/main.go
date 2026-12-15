package main

import (
	"context"
	"crypto/subtle"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/seekxu/universal-db-mcp/internal/config"
	"github.com/seekxu/universal-db-mcp/internal/daemon"
	"github.com/seekxu/universal-db-mcp/internal/server"
	"github.com/seekxu/universal-db-mcp/internal/version"
)

func initLogger(level slog.Level) {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level})))
}

func main() {
	transportFlag := flag.String("transport", "", "传输方式: stdio 或 http（默认读取 DB_TRANSPORT，否则 stdio）")
	addrFlag := flag.String("addr", "", "HTTP 监听地址（默认读取 DB_HTTP_ADDR，否则 127.0.0.1:18765）")
	envFileFlag := flag.String("env-file", "", "从 .env 文件加载环境变量（已存在的系统环境变量优先）")
	backgroundFlag := flag.Bool("background", false, "以无窗口后台方式运行（仅 HTTP 模式有效；日志写入 --log-file）")
	logFileFlag := flag.String("log-file", "", "后台运行的日志文件路径（默认写入可执行文件同目录的 universal-db-mcp.log）")
	showVersion := flag.Bool("version", false, "显示版本号")
	flag.Parse()
	if *showVersion {
		fmt.Println(version.Value)
		return
	}

	if *envFileFlag != "" {
		if err := config.LoadEnvFile(*envFileFlag); err != nil {
			initLogger(slog.LevelError)
			slog.Error("加载环境变量文件失败", "file", *envFileFlag, "err", err)
			os.Exit(1)
		}
	}

	cfg, err := config.Load()
	if err != nil {
		initLogger(slog.LevelError)
		slog.Error("数据库配置缺失，请设置 DB_HOST / DB_USER / DB_PASSWORD", "err", err)
		os.Exit(1)
	}
	initLogger(cfg.LogLevel)

	transport := cfg.Transport
	if strings.TrimSpace(*transportFlag) != "" {
		transport = strings.ToLower(strings.TrimSpace(*transportFlag))
	}
	addr := cfg.HTTPAddr
	if strings.TrimSpace(*addrFlag) != "" {
		addr = strings.TrimSpace(*addrFlag)
	}
	cfg.Transport = transport
	cfg.HTTPAddr = addr
	if transport != "stdio" && transport != "http" {
		initLogger(slog.LevelError)
		slog.Error("不支持的传输方式", "transport", transport)
		os.Exit(1)
	}
	if transport == "http" {
		if err := cfg.ValidateHTTPSecurity(); err != nil {
			initLogger(slog.LevelError)
			slog.Error("HTTP 模式安全校验失败", "err", err)
			os.Exit(1)
		}
	}

	// HTTP 模式 + --background：以隐藏窗口方式重新拉起自身（去掉 --background），父进程立即退出。
	// stdio 模式不支持后台运行（依赖 stdin/stdout 与 MCP 客户端通信）。
	if *backgroundFlag && transport == "http" && !daemon.IsChild() {
		logFile := *logFileFlag
		if logFile == "" {
			if exe, err := os.Executable(); err == nil {
				logFile = filepath.Join(filepath.Dir(exe), daemon.LogFileName())
			}
		}
		pid, err := daemon.Relaunch(os.Args[1:], daemon.Options{LogFile: logFile})
		if err != nil {
			initLogger(slog.LevelError)
			slog.Error("后台启动失败", "err", err)
			os.Exit(1)
		}
		fmt.Printf("universal-db-mcp 已在后台启动 (pid=%d)，日志: %s\n", pid, logFile)
		return
	} else if *backgroundFlag && transport == "stdio" && !daemon.IsChild() {
		initLogger(slog.LevelError)
		slog.Error("--background 仅支持 http 传输模式")
		os.Exit(1)
	}

	// 后台子进程：写出 pid 文件，便于 stop 脚本精确停止；退出时清理。
	// （子进程重新拉起时 --background 已被去掉，只能靠 daemon.IsChild() 判断。）
	if daemon.IsChild() {
		if pidPath, err := daemon.WritePIDFile(*logFileFlag); err == nil {
			defer os.Remove(pidPath)
		}
	}

	svc, err := server.New(cfg)
	if err != nil {
		initLogger(slog.LevelError)
		slog.Error("初始化数据库方言失败", "err", err)
		os.Exit(1)
	}
	mcpServer := svc.CreateMCPServer()

	allowed := strings.Join(cfg.AllowedSchemas, ", ")
	if allowed == "" {
		allowed = cfg.Schema
	}
	slog.Info("universal-db-mcp 服务器启动",
		"version", version.Value,
		"db_type", cfg.DBType,
		"transport", transport,
		"schema", cfg.Schema,
		"allowed_schemas", allowed,
		"read_only", cfg.ReadOnly,
		"sql_file_dirs", strings.Join(cfg.SQLFileDirs, string(os.PathListSeparator)),
	)

	if transport == "http" {
		runHTTP(cfg, svc, mcpServer, addr)
		return
	}
	// stdio 模式下 stdout 只能输出 MCP 协议消息，日志全部走 stderr。
	if err := mcpServer.Run(context.Background(), &mcp.StdioTransport{}); err != nil {
		slog.Error("MCP 服务器退出", "err", err)
		os.Exit(1)
	}
}

func runHTTP(cfg *config.Config, svc *server.Server, mcpServer *mcp.Server, addr string) {
	opts := &mcp.StreamableHTTPOptions{}
	if cfg.SessionTimeout > 0 {
		opts.SessionTimeout = time.Duration(cfg.SessionTimeout) * time.Minute
	}
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return mcpServer }, opts)
	mux := http.NewServeMux()
	mux.Handle("/mcp", authMiddleware(cfg, sessionTracker(cfg, svc, handler)))

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		_ = srv.Close()
	}()

	if cfg.HTTPToken == "" {
		slog.Warn("HTTP 模式未配置 DB_HTTP_TOKEN，任何能访问该地址的客户端都可操作数据库，请仅在内网或本机使用", "addr", addr)
	}
	slog.Info("HTTP 模式监听中", "addr", addr, "path", "/mcp", "session_timeout_min", cfg.SessionTimeout)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		slog.Error("HTTP 服务启动失败", "err", err)
		os.Exit(1)
	}
}

// sessionTracker 记录每个 MCP 会话的最后访问时间，超过空闲超时后清理 Store 中对应的 Schema 状态，
// 避免 HTTP 长运行时 Store.sessions 随已关闭会话持续增长。
func sessionTracker(cfg *config.Config, svc *server.Server, next http.Handler) http.Handler {
	timeout := time.Duration(cfg.SessionTimeout) * time.Minute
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
					svc.ClearSession(k)
				}
			}
			mu.Unlock()
		}
		next.ServeHTTP(w, r)
	})
}

// authMiddleware 在配置了 DB_HTTP_TOKEN 时校验 Authorization: Bearer <token>。
func authMiddleware(cfg *config.Config, next http.Handler) http.Handler {
	token := cfg.HTTPToken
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
