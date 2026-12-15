//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// detach 在 Windows 上通过 HideWindow 让子进程不创建可见的控制台窗口。
// 子进程仍继承重定向好的 stdout/stderr 文件句柄。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
