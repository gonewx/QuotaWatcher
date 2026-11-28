package runner

import (
	"context"
	"runtime"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/provider"
)

// fakeProvider 运行测试写出的假 CLI 脚本。
type fakeProvider struct {
	parse func([]byte) (model.ParseResult, error)
}

func (fakeProvider) ID() string                                  { return "fake" }
func (fakeProvider) Name() string                                { return "Fake" }
func (fakeProvider) ShortName() string                           { return "Fake" }
func (fakeProvider) Code() string                                { return "FK" }
func (fakeProvider) BinaryName() string                          { return "fakecli" }
func (fakeProvider) DefaultDirs() []string                       { return nil }
func (fakeProvider) ValidateDir(string) error                    { return nil }
func (fakeProvider) ReadAccount(string) (model.Account, error)   { return model.Account{}, nil }
func (fakeProvider) Command(dir string, env []string) ([]string, []string) {
	return []string{"arg1"}, append(env, "FAKE_DIR="+dir)
}
func (f fakeProvider) Parse(b []byte, _ time.Time) (model.ParseResult, error) {
	if f.parse != nil {
		return f.parse(b)
	}
	return model.ParseResult{Windows: []model.QuotaWindow{{Key: "k", Label: strings.TrimSpace(string(b))}}}, nil
}

var _ provider.Provider = fakeProvider{}

func setupEnv(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "data"))
	t.Setenv("SHELL", "/nonexistent-shell")
	return home
}

func writeScript(t *testing.T, path, body string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("用 sh 脚本冒充 CLI；Windows 由 scripts/vmtest 的假 CLI 端到端覆盖")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func noLookPath(string) (string, error) { return "", errors.New("not in PATH") }

func kindOf(err error) Kind {
	var e *Error
	if errors.As(err, &e) {
		return e.Kind
	}
	return ""
}

func TestResolveBinaryOverride(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "custom", "fakecli"), "true")
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, LookPath: noLookPath}
	got, err := r.ResolveBinary(fakeProvider{})
	if err != nil || got != bin {
		t.Fatalf("%q %v", got, err)
	}
}

func TestResolveBinaryFallbacks(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, ".local", "bin", "fakecli"), "true")
	r := &Runner{LookPath: noLookPath}
	got, err := r.ResolveBinary(fakeProvider{})
	if err != nil || got != bin {
		t.Fatalf("%q %v", got, err)
	}
}

func TestResolveBinaryNotFound(t *testing.T) {
	setupEnv(t)
	r := &Runner{LookPath: noLookPath}
	_, err := r.ResolveBinary(fakeProvider{})
	if kindOf(err) != KindNotFound || !strings.Contains(err.Error(), "请在设置中指定") {
		t.Fatalf("%v", err)
	}
}

func TestFetchPassesEnvAndWorkdir(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo "$FAKE_DIR|$(pwd)|$1"`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}}
	res, err := r.Fetch(context.Background(), fakeProvider{}, "/the/dir", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	wd, _ := filepath.EvalSymlinks(paths.WorkDir()) // 各平台数据目录规则不同，以程序算出的为准
	if got, want := res.Windows[0].Label, "/the/dir|"+wd+"|arg1"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestFetchStdinIsEmpty(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `cat; echo done`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 2 * time.Second}
	res, err := r.Fetch(context.Background(), fakeProvider{}, "/d", time.Now())
	if err != nil || res.Windows[0].Label != "done" {
		t.Fatalf("%+v %v", res, err)
	}
}

func TestRunTimeoutKillsProcessGroup(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `sleep 30 & wait`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 200 * time.Millisecond}
	start := time.Now()
	_, err := r.Fetch(context.Background(), fakeProvider{}, "/d", time.Now())
	if kindOf(err) != KindTimeout {
		t.Fatalf("%v", err)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestFetchNonZeroExit(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo "bad things" >&2; exit 3`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}}
	_, err := r.Fetch(context.Background(), fakeProvider{}, "/d", time.Now())
	if kindOf(err) != KindExit || !strings.Contains(err.Error(), "bad things") {
		t.Fatalf("%v", err)
	}
}

func TestFetchParseErrorKinds(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo x`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}}
	cases := []struct {
		p    fakeProvider
		want Kind
	}{
		{fakeProvider{parse: func([]byte) (model.ParseResult, error) { return model.ParseResult{}, provider.ErrNotLoggedIn }}, KindNotLoggedIn},
		{fakeProvider{parse: func([]byte) (model.ParseResult, error) { return model.ParseResult{}, errors.New("bad json") }}, KindParse},
		{fakeProvider{parse: func([]byte) (model.ParseResult, error) { return model.ParseResult{}, nil }}, KindEmpty},
	}
	for _, c := range cases {
		if _, err := r.Fetch(context.Background(), c.p, "/d", time.Now()); kindOf(err) != c.want {
			t.Fatalf("want %s got %v", c.want, err)
		}
	}
	// RawFallback 非空不算 empty
	fb := fakeProvider{parse: func([]byte) (model.ParseResult, error) { return model.ParseResult{RawFallback: "x"}, nil }}
	if _, err := r.Fetch(context.Background(), fb, "/d", time.Now()); err != nil {
		t.Fatal(err)
	}
}

// sessionProvider 模拟 codex app-server：需要保持 stdin 打开。
type sessionProvider struct{ fakeProvider }

func (sessionProvider) Stdin() []byte { return []byte("req\n") }
func (sessionProvider) Done(out []byte) bool {
	return strings.Contains(string(out), `"id":1`) && strings.Contains(string(out), `"id":2`)
}

func TestRunnerSessionKeepsStdinOpen(t *testing.T) {
	home := setupEnv(t)
	// 读到一行后才输出；随后一直阻塞读 stdin（stdin 关闭则立即退出且不输出 id 2）
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `read line; sleep 0.3; echo '{"id":1}'; echo '{"id":2}'; cat >/dev/null`)
	// 超时设得很长：若 Done 后没有主动结束进程，就会一直等到超时
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 30 * time.Second}
	start := time.Now()
	res, err := r.Fetch(context.Background(), sessionProvider{}, "/d", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(res.Windows[0].Label, `{"id":2}`) || time.Since(start) > 10*time.Second {
		t.Fatalf("%+v %v", res, time.Since(start))
	}
}

func TestRunnerSessionTimeoutWithoutDone(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo '{"id":1}'; cat >/dev/null`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 300 * time.Millisecond}
	if _, err := r.Fetch(context.Background(), sessionProvider{}, "/d", time.Now()); kindOf(err) != KindTimeout {
		t.Fatalf("%v", err)
	}
}

func TestRunnerSessionEarlyExitIsNotWaitDelayFailure(t *testing.T) {
	home := setupEnv(t)
	// 进程自己提前以 0 退出（未输出 id 2）：应把已有输出交给解析，而不是报 WaitDelay 运行失败
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo '{"id":1}'; exit 0`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 5 * time.Second}
	start := time.Now()
	res, err := r.Fetch(context.Background(), sessionProvider{}, "/d", time.Now())
	if err != nil || !strings.Contains(res.Windows[0].Label, `{"id":1}`) || time.Since(start) > 1500*time.Millisecond {
		t.Fatalf("%+v %v %v", res, err, time.Since(start))
	}
}

func TestResolveBinaryVersionManagerShims(t *testing.T) {
	home := setupEnv(t)
	// mise shims 优先于 pnpm 全局目录（同名但可能是另一份安装）
	shim := writeScript(t, filepath.Join(home, ".local", "share", "mise", "shims", "fakecli"), "true")
	writeScript(t, filepath.Join(home, ".local", "share", "pnpm", "fakecli"), "true")
	r := &Runner{LookPath: noLookPath}
	got, err := r.ResolveBinary(fakeProvider{})
	if err != nil || got != shim {
		t.Fatalf("%q %v", got, err)
	}
}

func TestResolveBinaryInteractiveShell(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "opt", "fakecli"), "true")
	// 模拟只在 .bashrc 里配置 PATH 的 shell：仅交互模式（-i）能找到；输出带噪声行
	sh := writeScript(t, filepath.Join(home, "fakeshell"), `case "$1" in *i*) echo "welcome banner"; echo "`+bin+`";; *) exit 1;; esac`)
	t.Setenv("SHELL", sh)
	r := &Runner{LookPath: noLookPath}
	got, err := r.ResolveBinary(fakeProvider{})
	if err != nil || got != bin {
		t.Fatalf("%q %v", got, err)
	}
}

// loginProvider 模拟未登录时会等待 OAuth 回调的 CLI（如 agy）。
type loginProvider struct{ fakeProvider }

func (loginProvider) LoginRequired(b []byte) bool { return strings.Contains(string(b), "Authentication required") }

func TestFetchStopsWhenLoginRequired(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo "Authentication required. Please visit the URL" >&2; sleep 30 & wait`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}, Timeout: 20 * time.Second}
	start := time.Now()
	_, err := r.Fetch(context.Background(), loginProvider{}, "/d", time.Now())
	if kindOf(err) != KindNotLoggedIn {
		t.Fatalf("%v", err)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Fatalf("took %v", d)
	}
}

func TestFetchLoginMarkerIgnoredWithoutPrompter(t *testing.T) {
	home := setupEnv(t)
	bin := writeScript(t, filepath.Join(home, "b", "fakecli"), `echo "Authentication required" >&2; echo ok`)
	r := &Runner{BinaryOverrides: map[string]string{"fake": bin}}
	if _, err := r.Fetch(context.Background(), fakeProvider{}, "/d", time.Now()); err != nil {
		t.Fatalf("%v", err)
	}
}
