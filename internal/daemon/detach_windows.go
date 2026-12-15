//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
)

// Windows 进程创建标志（syscall 包未导出，按 Win32 常量定义）。
const (
	createNewProcessGroup = 0x00000200
	detachedProcess       = 0x00000008
)

// detach 在 Windows 上让子进程脱离父进程的控制台：
//   - DETACHED_PROCESS：子进程不继承父进程的控制台，关闭父控制台窗口不会连带结束子进程；
//   - CREATE_NEW_PROCESS_GROUP：子进程成为独立进程组，不受父进程 Ctrl 事件影响；
//   - HideWindow 兜底隐藏窗口。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: createNewProcessGroup | detachedProcess,
	}
}
