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
