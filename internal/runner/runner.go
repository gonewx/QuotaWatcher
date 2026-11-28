// Package runner 负责定位并运行官方 CLI 的用量命令。
package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/provider"
)

// Kind 是刷新失败的分类。
type Kind string

const (
	KindNotFound    Kind = "not_found"
	KindTimeout     Kind = "timeout"
	KindExit        Kind = "exit"
	KindParse       Kind = "parse"
	KindNotLoggedIn Kind = "not_logged_in"
	KindEmpty       Kind = "empty"
)

// Error 是带分类的刷新错误，可直接序列化进缓存。
type Error struct {
	Kind Kind   `json:"kind"`
	Msg  string `json:"msg"`
}

func (e *Error) Error() string { return e.Msg }

// DefaultTimeout 是单次 CLI 运行的超时。
const DefaultTimeout = 60 * time.Second

// Runner 运行官方 CLI。
type Runner struct {
	BinaryOverrides map[string]string // providerID → 可执行文件绝对路径
	Timeout         time.Duration
	LookPath        func(string) (string, error)
}

func exeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

func isExecutable(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && !fi.IsDir() && (runtime.GOOS == "windows" || fi.Mode()&0o111 != 0)
}

// userBinDirs 是从桌面启动（PATH 不含 shell 配置里加的目录）时也要查找的常见安装位置，
// 版本管理器的 shims 排在包管理器全局目录之前。
func userBinDirs(home string) []string {
	return []string{
		filepath.Join(home, ".local", "bin"),
		filepath.Join(home, ".local", "share", "mise", "shims"),
		filepath.Join(home, ".asdf", "shims"),
		filepath.Join(home, ".volta", "bin"),
		filepath.Join(home, ".bun", "bin"),
		filepath.Join(home, ".npm-global", "bin"),
		filepath.Join(home, ".local", "share", "pnpm"),
		filepath.Join(home, "Library", "pnpm"),
		filepath.Join(home, "AppData", "Roaming", "npm"),
		filepath.Join(home, "AppData", "Local", "pnpm"),
		"/opt/homebrew/bin",
		"/usr/local/bin",
	}
}

// ResolveBinary 依次尝试：设置中的路径、PATH、常见安装位置、登录 shell、交互式 shell。
func (r *Runner) ResolveBinary(p provider.Provider) (string, error) {
	name := exeName(p.BinaryName())
	if o := r.BinaryOverrides[p.ID()]; o != "" {
		if isExecutable(o) {
			return o, nil
		}
		return "", &Error{KindNotFound, fmt.Sprintf("设置中指定的 %s 不可执行：%s", p.BinaryName(), o)}
	}
	look := r.LookPath
	if look == nil {
		look = exec.LookPath
	}
	if path, err := look(name); err == nil {
		return path, nil
	}
	home, _ := os.UserHomeDir()
	for _, d := range userBinDirs(home) {
		if c := filepath.Join(d, name); isExecutable(c) {
			return c, nil
		}
	}
	// 登录 shell 读 profile；交互式 shell 还读 .bashrc/.zshrc（mise、nvm 等常在那里配置 PATH）
	for _, flags := range []string{"-lc", "-ilc"} {
		if path := shellLookup(flags, p.BinaryName()); path != "" && isExecutable(path) {
			return path, nil
		}
	}
	return "", &Error{KindNotFound, fmt.Sprintf("未找到 %s 可执行文件，请在设置中指定路径", p.BinaryName())}
}

// shellLookup 用用户的 shell 查找命令；输出里可能有欢迎语等噪声，取最后一个绝对路径行。
func shellLookup(flags, name string) string {
	sh := os.Getenv("SHELL")
	if runtime.GOOS == "windows" || sh == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, sh, flags, "command -v "+name)
	cmd.Stdin = nil // 交互式 shell 不会等待输入
	setProcessGroup(cmd)
	out, _ := cmd.Output()
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if l := strings.TrimSpace(lines[i]); filepath.IsAbs(l) {
			return l
		}
	}
	return ""
}

// Fetch 运行一次用量命令并解析。返回的 error 一定是 *Error。
func (r *Runner) Fetch(ctx context.Context, p provider.Provider, dir string, now time.Time) (model.ParseResult, error) {
	bin, err := r.ResolveBinary(p)
	if err != nil {
		return model.ParseResult{}, err
	}
	wd := paths.WorkDir()
	if err := os.MkdirAll(wd, 0o755); err != nil {
		return model.ParseResult{}, &Error{KindExit, "无法创建工作目录：" + err.Error()}
	}
	timeout := r.Timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 会话式提供商：stdin 保持打开，收到所需响应后由我们结束进程
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	sess, isSession := p.(provider.Session)

	args, env := p.Command(dir, os.Environ())
	cmd := exec.CommandContext(runCtx, bin, args...)
	cmd.Dir, cmd.Env, cmd.Stdin = wd, env, nil
	var stdout, stderr bytes.Buffer
	sw := &sessionWriter{buf: &stdout}
	if isSession {
		sw.done = func(b []byte) bool { return sess.Done(b) }
		sw.stop = stop
		// 操作系统管道：请求在启动前写入缓冲区；管道保持打开直到进程退出（Wait 负责关闭），
		// 进程提前退出也不会有拷贝 goroutine 卡住 Wait
		stdin, err := cmd.StdinPipe()
		if err != nil {
			return model.ParseResult{}, &Error{KindExit, "无法创建 stdin 管道：" + err.Error()}
		}
		if _, err := stdin.Write(sess.Stdin()); err != nil {
			return model.ParseResult{}, &Error{KindExit, "无法写入请求：" + err.Error()}
		}
	}
	// 需要登录时 CLI 会尝试打开浏览器并等待回调：一旦在 stderr 看到登录提示就结束进程
	ew := &loginWatcher{buf: &stderr}
	if lp, ok := p.(provider.LoginPrompter); ok {
		ew.detect, ew.stop = lp.LoginRequired, stop
	}
	cmd.Stdout, cmd.Stderr = sw, ew
	setProcessGroup(cmd)
	cmd.WaitDelay = 2 * time.Second

	runErr := cmd.Run()
	if ew.triggered() || (runErr != nil && ew.detect != nil && ew.detect(ew.bytes())) {
		return model.ParseResult{}, &Error{KindNotLoggedIn, fmt.Sprintf("%s 需要登录：请在终端运行 %s 完成登录，然后手动刷新（已暂停自动刷新）", p.BinaryName(), p.BinaryName())}
	}
	if sw.finished() {
		runErr = nil // 我们在拿到完整响应后主动结束了进程
	} else if ctx.Err() == context.DeadlineExceeded {
		return model.ParseResult{}, &Error{KindTimeout, fmt.Sprintf("%s 运行超时（%s）", p.BinaryName(), timeout)}
	}
	if runErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = runErr.Error()
		}
		return model.ParseResult{}, &Error{KindExit, fmt.Sprintf("%s 运行失败：%s", p.BinaryName(), truncate(msg, 500))}
	}
	res, err := p.Parse(stdout.Bytes(), now)
	switch {
	case errors.Is(err, provider.ErrNotLoggedIn):
		return model.ParseResult{}, &Error{KindNotLoggedIn, "未登录或非订阅模式：请在该目录用订阅账号登录 " + p.BinaryName() + "，然后手动刷新（已暂停自动刷新）"}
	case err != nil:
		return model.ParseResult{}, &Error{KindParse, err.Error()}
	case len(res.Windows) == 0 && res.RawFallback == "":
		return model.ParseResult{}, &Error{KindEmpty, "CLI 输出中没有配额信息"}
	}
	return res, nil
}

// sessionWriter 收集 stdout；会话式提供商的 Done 为真时结束进程。
type sessionWriter struct {
	mu   sync.Mutex
	buf  *bytes.Buffer
	done func([]byte) bool
	stop func()
	ok   bool
}

func (w *sessionWriter) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(b)
	if w.done != nil && !w.ok && w.done(w.buf.Bytes()) {
		w.ok = true
		w.stop()
	}
	return n, err
}

// loginWatcher 收集 stderr；detect 判定 CLI 在等待登录时结束进程。
type loginWatcher struct {
	mu     sync.Mutex
	buf    *bytes.Buffer
	detect func([]byte) bool
	stop   func()
	hit    bool
}

func (w *loginWatcher) Write(b []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	n, err := w.buf.Write(b)
	if w.detect != nil && !w.hit && w.detect(w.buf.Bytes()) {
		w.hit = true
		w.stop()
	}
	return n, err
}

func (w *loginWatcher) triggered() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.hit }

func (w *loginWatcher) bytes() []byte {
	w.mu.Lock()
	defer w.mu.Unlock()
	return append([]byte(nil), w.buf.Bytes()...)
}

func (w *sessionWriter) finished() bool { w.mu.Lock(); defer w.mu.Unlock(); return w.ok }

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
