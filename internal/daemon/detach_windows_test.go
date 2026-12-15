//go:build windows

package daemon

import (
	"os/exec"
	"syscall"
	"testing"
)

// TestDetachFlags 验证 Windows 下 detach 设置了脱离控制台所需的进程创建标志，
// 否则关闭启动时的 cmd 窗口会连带结束后台子进程。
func TestDetachFlags(t *testing.T) {
	cmd := exec.Command("cmd.exe")
	detach(cmd)
	if cmd.SysProcAttr == nil {
		t.Fatal("SysProcAttr should be set")
	}
	if cmd.SysProcAttr.CreationFlags&detachedProcess == 0 {
		t.Fatalf("DETACHED_PROCESS not set, CreationFlags=0x%x", cmd.SysProcAttr.CreationFlags)
	}
	if cmd.SysProcAttr.CreationFlags&createNewProcessGroup == 0 {
		t.Fatalf("CREATE_NEW_PROCESS_GROUP not set, CreationFlags=0x%x", cmd.SysProcAttr.CreationFlags)
	}
	if !cmd.SysProcAttr.HideWindow {
		t.Fatal("HideWindow should be true")
	}
}

var _ = syscall.SysProcAttr{}
