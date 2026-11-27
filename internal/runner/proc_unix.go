//go:build !windows

package runner

import (
	"os/exec"
	"syscall"
)

// setProcessGroup 让 CLI 在独立进程组运行，超时时整组杀掉。
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
