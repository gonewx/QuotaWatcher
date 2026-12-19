package runner

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const (
	shellTimeout    = 10 * time.Second // 每种 shell 启动方式的上限
	shellRetryEmpty = 10 * time.Minute // 没取到 PATH（如刚开机时 shell 超时）时多久后再试
	shellMinReload  = 10 * time.Second // 多个实例同时失败时不重复启动 shell
	shellMarker     = "__QUOTAWATCHER_PATH__"
)

// ShellPath 缓存用户 shell 中的 PATH。从桌面启动的应用 PATH 很短，而 CLI 及其依赖
// （如 node）装在哪里只有用户的 shell 配置知道。零值可用；nil 表示每次都重新查询。
type ShellPath struct {
	mu   sync.Mutex
	path string
	at   time.Time // 上次查询完成的时间；零值表示还没查过
}

// Get 返回缓存的 PATH，首次调用时查询；取不到时为空。
func (s *ShellPath) Get(ctx context.Context) string {
	if s == nil {
		return queryShellPath(ctx, shellTimeout)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.at.IsZero() || (s.path == "" && time.Since(s.at) > shellRetryEmpty) {
		s.query(ctx)
	}
	return s.path
}

// Reload 重新查询（用户可能改了 shell 配置或重装了 CLI）；查询失败时保留原值。
func (s *ShellPath) Reload(ctx context.Context) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.at) > shellMinReload {
		s.query(ctx)
	}
	return s.path
}

func (s *ShellPath) query(ctx context.Context) {
	if p := queryShellPath(ctx, shellTimeout); p != "" {
		s.path = p
	}
	s.at = time.Now()
}

// queryShellPath 启动用户的 shell 读取 PATH。先用交互式登录 shell（.bashrc/.zshrc 只在
// 交互模式下读取），失败再用普通登录 shell。Windows 图形程序已有完整 PATH，不需要查询。
func queryShellPath(ctx context.Context, timeout time.Duration) string {
	sh := os.Getenv("SHELL")
	if runtime.GOOS == "windows" || sh == "" {
		return ""
	}
	for _, flags := range []string{"-ilc", "-lc"} {
		if p := runShellPath(ctx, timeout, sh, flags); p != "" {
			return p
		}
	}
	return ""
}

func runShellPath(ctx context.Context, timeout time.Duration, sh, flags string) string {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	// 用 printenv 而不是 $PATH：fish 的 $PATH 是以空格分隔的列表
	cmd := exec.CommandContext(ctx, sh, flags, "echo "+shellMarker+"; /usr/bin/env printenv PATH")
	if home, err := os.UserHomeDir(); err == nil {
		cmd.Dir = home // 避免 mise、direnv 等按应用的当前目录套用项目配置
	}
	setSession(cmd)
	cmd.WaitDelay = time.Second // shell 配置启动的后台进程可能一直占着 stdout
	out, _ := cmd.Output()
	return parseShellPath(out)
}

// parseShellPath 取标记行之后的一行；标记前后可能有欢迎语等噪声。
func parseShellPath(out []byte) string {
	_, rest, ok := bytes.Cut(out, []byte(shellMarker+"\n"))
	if !ok {
		return ""
	}
	line, _, _ := strings.Cut(string(rest), "\n")
	line = strings.TrimSpace(line)
	for _, d := range filepath.SplitList(line) {
		if filepath.IsAbs(d) {
			return line
		}
	}
	return ""
}

// lookIn 在 PATH 形式的目录列表中查找可执行文件。
func lookIn(path, name string) string {
	for _, d := range filepath.SplitList(path) {
		if !filepath.IsAbs(d) {
			continue
		}
		if c := filepath.Join(d, name); isExecutable(c) {
			return c
		}
	}
	return ""
}
