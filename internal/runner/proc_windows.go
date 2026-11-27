//go:build windows

package runner

import (
	"os/exec"
	"strconv"
	"syscall"
)

// createNoWindow：图形界面程序启动控制台程序时不弹出黑色控制台窗口。
const createNoWindow = 0x08000000

// setProcessGroup 在 Windows 上隐藏 CLI 的控制台窗口；超时时用 taskkill /T 结束整个进程树。
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid))
		kill.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: createNoWindow}
		if err := kill.Run(); err != nil {
			return cmd.Process.Kill()
		}
		return nil
	}
}
