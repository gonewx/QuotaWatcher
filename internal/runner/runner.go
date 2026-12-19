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
	Shell           *ShellPath // 用户 shell 的 PATH 缓存；nil 时每次查询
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

// userBinDirs 是取不到用户 shell 的 PATH 时兜底查找的常见安装位置，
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

// withBinDirs 重写 env 的 PATH：用户 shell 的 PATH、原有 PATH、存在的常见安装位置，去重。
// 仅找到 CLI 还不够：npm/pnpm 的包装脚本要靠 PATH 找 node；mise 的 shim 在工具不再由
// mise 管理时，也要靠 PATH 回退到其他方式安装的同名 CLI。
func withBinDirs(env []string, shellPath, home string) []string {
	out := append([]string(nil), env...)
	idx, key, val := -1, "PATH", ""
	for i, kv := range out {
		k, v, ok := strings.Cut(kv, "=")
		if ok && (k == "PATH" || (runtime.GOOS == "windows" && strings.EqualFold(k, "PATH"))) {
			idx, key, val = i, k, v // 重复时后者生效，与 os/exec 一致
		}
	}
	var dirs []string
	seen := map[string]bool{}
	add := func(d string) {
		if c := filepath.Clean(d); !seen[c] {
			seen[c] = true
			dirs = append(dirs, d)
		}
	}
	for _, d := range append(filepath.SplitList(shellPath), filepath.SplitList(val)...) {
		add(d)
	}
	for _, d := range userBinDirs(home) {
		if fi, err := os.Stat(d); err == nil && fi.IsDir() {
			add(d)
		}
	}
	kv := key + "=" + strings.Join(dirs, string(os.PathListSeparator))
	if idx < 0 {
		return append(out, kv)
	}
	out[idx] = kv
	return out
}

// ResolveBinary 依次尝试：设置中的路径、用户 shell 的 PATH、应用自身的 PATH、常见安装位置。
func (r *Runner) ResolveBinary(p provider.Provider) (string, error) {
	return r.resolve(p, r.Shell.Get(context.Background()))
}

func (r *Runner) resolve(p provider.Provider, shellPath string) (string, error) {
	name := exeName(p.BinaryName())
	if o := r.BinaryOverrides[p.ID()]; o != "" {
		if isExecutable(o) {
			return o, nil
		}
		return "", &Error{KindNotFound, fmt.Sprintf("设置中指定的 %s 不可执行：%s", p.BinaryName(), o)}
	}
	// shell 优先：与用户在终端里运行的是同一份，不会选中版本管理器残留的 shim
	if path := lookIn(shellPath, name); path != "" {
		return path, nil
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
	return "", &Error{KindNotFound, fmt.Sprintf("未找到 %s 可执行文件，请在设置中指定路径", p.BinaryName())}
}

// Fetch 运行一次用量命令并解析。返回的 error 一定是 *Error。
func (r *Runner) Fetch(ctx context.Context, p provider.Provider, dir string, now time.Time) (model.ParseResult, error) {
	shellPath := r.Shell.Get(ctx)
	res, err := r.fetch(ctx, p, dir, now, shellPath)
	var re *Error
	if r.Shell != nil && errors.As(err, &re) && (re.Kind == KindNotFound || re.Kind == KindExit) {
		// CLI 可能换了安装方式：重新读取 shell 的 PATH，有变化就立即重试一次
		if fresh := r.Shell.Reload(ctx); fresh != shellPath {
			return r.fetch(ctx, p, dir, now, fresh)
		}
	}
	return res, err
}

func (r *Runner) fetch(ctx context.Context, p provider.Provider, dir string, now time.Time, shellPath string) (model.ParseResult, error) {
	bin, err := r.resolve(p, shellPath)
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
	home, _ := os.UserHomeDir()
	env = withBinDirs(env, shellPath, home)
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
