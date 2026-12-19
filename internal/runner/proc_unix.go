//go:build !windows

package runner

import (
	"os/exec"
	"syscall"
)

// setProcessGroup 让 CLI 在独立进程组运行，超时时整组杀掉。
func setProcessGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	killGroupOnCancel(cmd)
}

// setSession 让 shell 在独立会话运行：没有控制终端，从终端启动应用时交互式 shell
// 不会因身处后台进程组而被挂起（SIGTTIN），也不会抢占终端。
func setSession(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	killGroupOnCancel(cmd)
}

func killGroupOnCancel(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	}
}
