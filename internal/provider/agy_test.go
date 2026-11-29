package provider

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestAgyParseFixture(t *testing.T) {
	res, err := Agy{}.Parse(mustRead(t, "agy-quota.json"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 4 {
		t.Fatalf("%+v", res.Windows)
	}
	byKey := map[string]int{}
	for i, w := range res.Windows {
		byKey[w.Key] = i
	}
	g5 := res.Windows[byKey["gemini-5h"]]
	if g5.Group != "Gemini Models" || g5.Label != "5 小时" || g5.UsedPercent != 100 || g5.Hint == "" {
		t.Fatalf("%+v", g5)
	}
	gw := res.Windows[byKey["gemini-weekly"]]
	if gw.Label != "每周" || gw.UsedPercent < 60.9 || gw.UsedPercent > 61 {
		t.Fatalf("%+v", gw)
	}
	if want := time.Date(2026, 12, 3, 7, 14, 44, 0, time.UTC); !gw.ResetsAt.Equal(want) {
		t.Fatalf("%v", gw.ResetsAt)
	}
	p := res.Windows[byKey["3p-weekly"]]
	if p.Group != "Claude and GPT models" || p.UsedPercent != 50 {
		t.Fatalf("%+v", p)
	}
	// Gemini 组在前；组内 5 小时在每周之前
	if !(g5.Order < gw.Order && gw.Order < p.Order) {
		t.Fatalf("order: %d %d %d", g5.Order, gw.Order, p.Order)
	}
}

func TestAgyParseEpochResetIsNil(t *testing.T) {
	res, _ := Agy{}.Parse(mustRead(t, "agy-quota.json"), time.Now())
	for _, w := range res.Windows {
		if w.Key == "3p-5h" {
			if w.ResetsAt != nil || w.UsedPercent != 0 {
				t.Fatalf("%+v", w)
			}
			return
		}
	}
	t.Fatal("3p-5h missing")
}

func TestAgyParseErrorStatus(t *testing.T) {
	if _, err := (Agy{}).Parse([]byte(`{"status":"ERROR","response":"Not signed in"}`), time.Now()); err == nil {
		t.Fatal("expected error")
	}
	if _, err := (Agy{}).Parse([]byte(`garbage`), time.Now()); err == nil {
		t.Fatal("expected error")
	}
}

func TestAgyValidateDirOnlyDefault(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	def := filepath.Join(home, ".gemini", "antigravity-cli")
	writeJSON(t, filepath.Join(def, "settings.json"), `{}`)
	if err := (Agy{}).ValidateDir(def); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(home, "x")
	writeJSON(t, filepath.Join(other, "settings.json"), `{}`)
	if err := (Agy{}).ValidateDir(other); err == nil {
		t.Fatal("non-default dir must be rejected")
	}
	if got := (Agy{}).DefaultDirs(); len(got) != 1 || got[0] != def {
		t.Fatalf("%v", got)
	}
}

func TestAgyReadAccountFromOwnLog(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	def := filepath.Join(home, ".gemini", "antigravity-cli")
	os.MkdirAll(def, 0o755)
	// google_accounts.json 的 active 可能是已退出的账号，必须忽略
	writeJSON(t, filepath.Join(home, ".gemini", "google_accounts.json"), `{"active":"old@g.com","old":[]}`)
	writeJSON(t, agyLogPath(), "I1126 16:06:39.977 1 server_oauth.go:221] applyAuthResult: email=x@g.com\n"+
		"I1126 16:06:39.977 1 server_oauth.go:226] OAuth: authenticated successfully as now@g.com\n")
	acc, err := Agy{}.ReadAccount(def)
	if err != nil || acc.Key != "now@g.com" || acc.Email != "now@g.com" {
		t.Fatalf("%+v %v", acc, err)
	}
}

func TestAgyReadAccountFallsBackToCliLog(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	def := filepath.Join(home, ".gemini", "antigravity-cli")
	writeJSON(t, filepath.Join(def, "cli.log"), "OAuth: authenticated successfully as a@g.com\nOAuth: authenticated successfully as b@g.com\n")
	acc, _ := Agy{}.ReadAccount(def)
	if acc.Key != "b@g.com" {
		t.Fatalf("%+v", acc)
	}
	os.Remove(filepath.Join(def, "cli.log"))
	if acc, err := (Agy{}).ReadAccount(def); err != nil || acc.Key != "" {
		t.Fatalf("no log → unknown account: %+v %v", acc, err)
	}
}

func TestAgyCommandUsesOwnLogFile(t *testing.T) {
	setHome(t, t.TempDir())
	args, _ := Agy{}.Command("/d", nil)
	want := []string{"-p", "/quota", "--output-format", "json", "--log-file", agyLogPath()}
	if len(args) != len(want) {
		t.Fatalf("%v", args)
	}
	for i := range want {
		if args[i] != want[i] {
			t.Fatalf("%v", args)
		}
	}
}

func TestRegistry(t *testing.T) {
	all := All()
	if len(all) != 4 || all[0].ID() != "antigravity-cli" || all[1].ID() != "claude-code" || all[2].ID() != "codex-cli" || all[3].ID() != "colab-cli" {
		t.Fatal("order")
	}
	codes := map[string]string{"antigravity-cli": "GE", "claude-code": "CL", "codex-cli": "CO", "colab-cli": "CB"}
	for _, p := range all {
		if p.Code() != codes[p.ID()] {
			t.Fatalf("%s code %q", p.ID(), p.Code())
		}
	}
	if p, ok := Get("claude-code"); !ok || p.BinaryName() != "claude" {
		t.Fatal("get")
	}
	if _, ok := Get("nope"); ok {
		t.Fatal("unknown")
	}
}

func TestAgyKinds(t *testing.T) {
	res, _ := Agy{}.Parse(mustRead(t, "agy-quota.json"), time.Now())
	for _, w := range res.Windows {
		want := "week"
		if strings.HasSuffix(w.Key, "5h") {
			want = "5h"
		}
		if w.Kind != want {
			t.Fatalf("%s kind %q", w.Key, w.Kind)
		}
	}
}

func TestAgyParseAuthErrorIsNotLoggedIn(t *testing.T) {
	_, err := Agy{}.Parse([]byte(`{"status":"ERROR","response":"","error":"authentication failed or timed out"}`), time.Now())
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("%v", err)
	}
	_, err = Agy{}.Parse([]byte(`{"status":"ERROR","response":"","error":"backend down"}`), time.Now())
	if err == nil || errors.Is(err, ErrNotLoggedIn) || !strings.Contains(err.Error(), "backend down") {
		t.Fatalf("%v", err)
	}
}

func TestAgyLoginRequired(t *testing.T) {
	if !(Agy{}).LoginRequired([]byte("\nAuthentication required. Please visit the URL to log in:\n  https://accounts.google.com/...")) {
		t.Fatal("marker not detected")
	}
	if (Agy{}).LoginRequired([]byte("some other warning")) {
		t.Fatal("false positive")
	}
}

func TestAgyCommandHidesBrowser(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows 不放浏览器替身")
	}
	setHome(t, t.TempDir())
	_, env := Agy{}.Command("/d", []string{"PATH=/usr/bin", "A=1"})
	var path string
	n := 0
	for _, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			path, n = strings.TrimPrefix(kv, "PATH="), n+1
		}
	}
	first := strings.Split(path, string(os.PathListSeparator))[0]
	if n != 1 || first != noBrowserDir() || !strings.HasSuffix(path, "/usr/bin") {
		t.Fatalf("%v", env)
	}
	fi, err := os.Stat(filepath.Join(first, "xdg-open"))
	if err != nil || fi.Mode()&0o111 == 0 {
		t.Fatalf("shim: %v %v", fi, err)
	}
	if out, err := exec.Command(filepath.Join(first, "xdg-open"), "https://example.com").CombinedOutput(); err != nil || len(out) != 0 {
		t.Fatalf("%q %v", out, err)
	}
}
