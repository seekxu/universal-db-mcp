//go:build !windows

package daemon

import (
	"os/exec"
	"syscall"
)

// detach 在类 Unix 上让子进程脱离父进程的会话与控制终端（setsid），
// 父进程退出后子进程继续在后台运行。
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
}
