package paths

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestInstanceIDSameForSymlink(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(root, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	id1, r1, err := InstanceID("claude-code", real)
	if err != nil {
		t.Fatal(err)
	}
	id2, r2, err := InstanceID("claude-code", link)
	if err != nil {
		t.Fatal(err)
	}
	if id1 != id2 || r1 != r2 {
		t.Fatalf("got %q %q vs %q %q", id1, r1, id2, r2)
	}
	if len(id1) != len("claude-code-")+12 {
		t.Fatalf("id format: %q", id1)
	}
	other, _, _ := InstanceID("antigravity-cli", real)
	if other == id1 {
		t.Fatal("provider must be part of id")
	}
}

func TestInstanceIDMissingDir(t *testing.T) {
	if _, _, err := InstanceID("claude-code", filepath.Join(t.TempDir(), "nope")); err == nil {
		t.Fatal("expected error for missing dir")
	}
}

func TestDataDirXDG(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("linux only")
	}
	t.Setenv("XDG_DATA_HOME", "/x")
	if got := DataDir(); got != "/x/quotawatcher" {
		t.Fatalf("got %q", got)
	}
	t.Setenv("XDG_DATA_HOME", "")
	t.Setenv("HOME", "/h")
	if got := DataDir(); got != "/h/.local/share/quotawatcher" {
		t.Fatalf("got %q", got)
	}
	if got := StatePath("abc"); got != "/h/.local/share/quotawatcher/state/abc.json" {
		t.Fatalf("got %q", got)
	}
	if got := WorkDir(); got != "/h/.local/share/quotawatcher/workdir" {
		t.Fatalf("got %q", got)
	}
}

func TestDisplayFor(t *testing.T) {
	cases := []struct{ goos, home, p, want string }{
		{"linux", "/home/u", "/home/u/.claude", "~/.claude"},
		{"darwin", "/Users/u", "/Users/u", "~"},
		{"linux", "/home/u", "/opt/claude", "/opt/claude"},
		{"linux", "/home/u", "/home/user2/.claude", "/home/user2/.claude"},
		{"windows", `C:\Users\u`, `C:\Users\u\.claude`, `%USERPROFILE%\.claude`},
		{"windows", `C:\Users\u`, `c:\users\U\.codex`, `%USERPROFILE%\.codex`},
		{"windows", `C:\Users\u`, `D:\profiles\.claude`, `D:\profiles\.claude`},
	}
	for _, c := range cases {
		if got := displayFor(c.goos, c.home, c.p); got != c.want {
			t.Errorf("displayFor(%s, %q) = %q, want %q", c.goos, c.p, got, c.want)
		}
	}
}

func TestExpandFor(t *testing.T) {
	env := func(k string) string {
		return map[string]string{"USERPROFILE": `C:\Users\u`, "APPDATA": `C:\Users\u\AppData\Roaming`, "HOME": "/home/u", "XDG": "/x"}[k]
	}
	cases := []struct{ goos, home, in, want string }{
		{"linux", "/home/u", "~/.claude-pro", "/home/u/.claude-pro"},
		{"linux", "/home/u", "~", "/home/u"},
		{"linux", "/home/u", "$HOME/.c", "/home/u/.c"},
		{"linux", "/home/u", "${XDG}/c", "/x/c"},
		{"linux", "/home/u", "/abs/path", "/abs/path"},
		{"windows", `C:\Users\u`, `%USERPROFILE%\.claude-pro`, `C:\Users\u\.claude-pro`},
		{"windows", `C:\Users\u`, `%userprofile%\.codex`, `C:\Users\u\.codex`},
		{"windows", `C:\Users\u`, `~\.claude`, `C:\Users\u\.claude`},
		{"windows", `C:\Users\u`, `%APPDATA%\x`, `C:\Users\u\AppData\Roaming\x`},
		{"windows", `C:\Users\u`, `%NOPE%\x`, `%NOPE%\x`},
		{"windows", `C:\Users\u`, `  D:\p  `, `D:\p`},
	}
	for _, c := range cases {
		if got := expandFor(c.goos, c.home, c.in, env); got != c.want {
			t.Errorf("expandFor(%s, %q) = %q, want %q", c.goos, c.in, got, c.want)
		}
	}
}
