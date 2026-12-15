// Package daemon 提供"后台运行"能力：当前进程以隐藏窗口（Windows）或脱离终端会话（Unix）
// 的方式重新启动自身，并把原进程与子进程的标准输出/错误重定向到日志文件。
//
// 用法：主程序解析到 --background 且非 daemon 子进程时调用 Relaunch，父进程立即退出；
// 子进程带上隐藏参数启动后正常进入前台服务逻辑（HTTP 监听），但没有任何可见窗口。
package daemon

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ChildEnvKey 是环境变量标记，标识"本进程是被后台重新拉起的子进程，不要再重新拉起自己"。
const ChildEnvKey = "UNIVERSAL_DB_MCP_DAEMON_CHILD"

// IsChild 判断当前进程是否为后台拉起的子进程。
func IsChild() bool {
	return os.Getenv(ChildEnvKey) == "1"
}

// Options 描述后台启动时的日志重定向选项。
type Options struct {
	// LogFile 是子进程 stdout/stderr 重定向的目标文件路径；为空时写入 os.DevNull（丢弃）。
	LogFile string
}

// Relaunch 用隐藏/脱离终端的方式重新启动当前可执行文件（去掉 --background 参数，
// 并设置 ChildEnvKey 防止无限递归），子进程输出写入 opts.LogFile。
// 成功启动子进程后返回子进程 PID。
func Relaunch(args []string, opts Options) (int, error) {
	exe, err := os.Executable()
	if err != nil {
		return 0, fmt.Errorf("无法定位当前可执行文件: %w", err)
	}
	childArgs := stripBackgroundFlag(args)

	devNull, err := os.OpenFile(os.DevNull, os.O_RDWR, 0)
	if err != nil {
		return 0, fmt.Errorf("打开空设备失败: %w", err)
	}
	defer devNull.Close()

	var logFile *os.File
	if opts.LogFile != "" {
		if err := os.MkdirAll(filepath.Dir(opts.LogFile), 0o755); err != nil {
			return 0, fmt.Errorf("创建日志目录失败: %w", err)
		}
		logFile, err = os.OpenFile(opts.LogFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return 0, fmt.Errorf("打开日志文件失败: %w", err)
		}
		defer logFile.Close()
	}

	out := io.Writer(devNull)
	if logFile != nil {
		out = logFile
	}
	cmd := exec.Command(exe, childArgs...)
	cmd.Stdin = devNull
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.Env = append(os.Environ(), ChildEnvKey+"=1")
	detach(cmd)

	if err := cmd.Start(); err != nil {
		return 0, fmt.Errorf("后台启动失败: %w", err)
	}
	pid := cmd.Process.Pid
	// 释放子进程句柄，父进程退出后子进程继续运行。
	_ = cmd.Process.Release()
	return pid, nil
}

// stripBackgroundFlag 从参数列表中移除 --background / -background / -b（及其 =true 形式）。
func stripBackgroundFlag(args []string) []string {
	out := make([]string, 0, len(args))
	for _, a := range args {
		if a == "--background" || a == "-background" || a == "-b" || a == "--b" ||
			strings.HasPrefix(a, "--background=") || strings.HasPrefix(a, "-background=") || strings.HasPrefix(a, "-b=") {
			continue
		}
		out = append(out, a)
	}
	return out
}

// LogFileName 返回默认日志文件名。
func LogFileName() string {
	return "universal-db-mcp.log"
}

// PIDFileName 返回默认 pid 文件名。
func PIDFileName() string {
	return "universal-db-mcp.pid"
}

// pidFileNameFor 由日志文件名派生对应的 pid 文件名（如 universal-db-mcp-work2.log -> universal-db-mcp-work2.pid），
// 使多实例（不同日志文件）各自拥有独立的 pid 文件。
func pidFileNameFor(logFile string) string {
	if logFile == "" {
		return PIDFileName()
	}
	base := filepath.Base(logFile)
	ext := filepath.Ext(base)
	if ext == "" {
		return base + ".pid"
	}
	return strings.TrimSuffix(base, ext) + ".pid"
}

// WritePIDFile 在后台子进程中写出自己的 PID（用于 stop 脚本精确停止）。
// pid 文件名由 logFile 的文件名派生（同名 .log 换 .pid），保证多实例互不覆盖；
// logFile 为空时写到当前目录的默认 pid 文件。
func WritePIDFile(logFile string) (string, error) {
	dir := "."
	if logFile != "" {
		dir = filepath.Dir(logFile)
	}
	path := filepath.Join(dir, pidFileNameFor(logFile))
	if err := os.WriteFile(path, []byte(fmt.Sprintf("%d\n", os.Getpid())), 0o644); err != nil {
		return "", err
	}
	return path, nil
}
