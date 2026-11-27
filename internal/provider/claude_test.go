package provider

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// setHome 让测试在各平台都使用临时 home 与数据目录（Windows 用 USERPROFILE/LOCALAPPDATA）。
func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	t.Setenv("LOCALAPPDATA", filepath.Join(home, "data"))
}

func mustRead(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func claudeResult(result string) []byte {
	b := []byte(`{"type":"result","is_error":false,"local_command":"usage","result":` + jsonString(result) + `}`)
	return b
}

func jsonString(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)
	return `"` + r.Replace(s) + `"`
}

func TestClaudeParseFixture(t *testing.T) {
	fetched := time.Date(2026, 11, 26, 7, 0, 0, 0, time.UTC)
	res, err := Claude{}.Parse(mustRead(t, "claude-usage.json"), fetched)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 3 {
		t.Fatalf("windows: %+v", res.Windows)
	}
	want := []struct {
		key, label string
		pct        float64
	}{{"session", "当前会话（5 小时）", 3}, {"week_all", "本周 · 全部模型", 94}, {"week_fable", "本周 · Fable", 1}}
	for i, w := range want {
		got := res.Windows[i]
		if got.Key != w.key || got.Label != w.label || got.UsedPercent != w.pct || got.Group != "Claude" {
			t.Fatalf("window %d: %+v", i, got)
		}
	}
	la, _ := time.LoadLocation("America/Los_Angeles")
	if want := time.Date(2026, 11, 26, 20, 0, 0, 0, la); res.Windows[0].ResetsAt == nil || !res.Windows[0].ResetsAt.Equal(want) {
		t.Fatalf("session reset: %v", res.Windows[0].ResetsAt)
	}
	if want := time.Date(2026, 11, 29, 17, 0, 0, 0, la); !res.Windows[1].ResetsAt.Equal(want) {
		t.Fatalf("week reset: %v", res.Windows[1].ResetsAt)
	}
	if res.Windows[0].Order >= res.Windows[1].Order || res.Windows[1].Order >= res.Windows[2].Order {
		t.Fatal("order must be session < week_all < others")
	}
}

func TestClaudeParseMinutesFormat(t *testing.T) {
	fetched := time.Date(2026, 11, 26, 7, 0, 0, 0, time.UTC)
	res, err := Claude{}.Parse(mustRead(t, "claude-usage-pro.json"), fetched)
	if err != nil {
		t.Fatal(err)
	}
	la, _ := time.LoadLocation("America/Los_Angeles")
	if want := time.Date(2026, 11, 26, 18, 39, 0, 0, la); !res.Windows[0].ResetsAt.Equal(want) {
		t.Fatalf("got %v", res.Windows[0].ResetsAt)
	}
	if res.Windows[0].UsedPercent != 64 || len(res.Windows) != 2 {
		t.Fatalf("%+v", res.Windows)
	}
}

func TestClaudeParseYearRollover(t *testing.T) {
	fetched := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	res, err := Claude{}.Parse(claudeResult("Current session: 10% used · resets Jan 2, 3pm (UTC)"), fetched)
	if err != nil {
		t.Fatal(err)
	}
	if want := time.Date(2027, 1, 2, 15, 0, 0, 0, time.UTC); !res.Windows[0].ResetsAt.Equal(want) {
		t.Fatalf("got %v", res.Windows[0].ResetsAt)
	}
}

func TestClaudeParseNoReset(t *testing.T) {
	res, err := Claude{}.Parse(claudeResult("Current session: 0% used\nCurrent week (all models): 12.5% used"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 2 || res.Windows[0].ResetsAt != nil || res.Windows[1].UsedPercent != 12.5 {
		t.Fatalf("%+v", res.Windows)
	}
}

func TestClaudeParseUnknownLinesFallback(t *testing.T) {
	text := "\nSomething new\n\nline2\nline3\nline4\nline5\nline6"
	res, err := Claude{}.Parse(claudeResult(text), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 0 || res.RawFallback != "Something new\nline2\nline3\nline4\nline5" {
		t.Fatalf("%+v", res)
	}
}

func TestClaudeParseNotLoggedIn(t *testing.T) {
	_, err := Claude{}.Parse(mustRead(t, "claude-usage-notloggedin.json"), time.Now())
	if !errors.Is(err, ErrNotLoggedIn) {
		t.Fatalf("got %v", err)
	}
}

func TestClaudeParseIgnoresContributionSection(t *testing.T) {
	text := "Current session: 5% used\n\nWhat's contributing to your usage?\nFoo: 50% used"
	res, _ := Claude{}.Parse(claudeResult(text), time.Now())
	if len(res.Windows) != 1 {
		t.Fatalf("%+v", res.Windows)
	}
}

func TestClaudeParseIsError(t *testing.T) {
	if _, err := (Claude{}).Parse([]byte(`{"is_error":true,"result":"boom"}`), time.Now()); err == nil || !strings.Contains(err.Error(), "boom") {
		t.Fatalf("got %v", err)
	}
	if _, err := (Claude{}).Parse([]byte(`not json`), time.Now()); err == nil {
		t.Fatal("expected error")
	}
}

func writeJSON(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

const oauthJSON = `{"oauthAccount":{"accountUuid":"a","organizationUuid":"o","emailAddress":"e@x","planDisplayName":"Max"},"primaryApiKey":null}`

func TestClaudeReadAccountDefaultDir(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	writeJSON(t, filepath.Join(home, ".claude.json"), oauthJSON)
	writeJSON(t, filepath.Join(home, ".claude", ".claude.json"), `{}`)
	acc, err := Claude{}.ReadAccount(filepath.Join(home, ".claude"))
	if err != nil {
		t.Fatal(err)
	}
	if acc.Key != "a:o" || acc.Email != "e@x" || acc.Plan != "Max" {
		t.Fatalf("%+v", acc)
	}
}

func TestClaudeReadAccountCustomDir(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	dir := filepath.Join(home, "other")
	writeJSON(t, filepath.Join(dir, ".claude.json"), oauthJSON)
	acc, err := Claude{}.ReadAccount(dir)
	if err != nil || acc.Key != "a:o" {
		t.Fatalf("%+v %v", acc, err)
	}
	empty := filepath.Join(home, "empty")
	writeJSON(t, filepath.Join(empty, ".claude.json"), `{}`)
	acc, err = Claude{}.ReadAccount(empty)
	if err != nil || acc.Key != "" {
		t.Fatalf("no oauthAccount must give empty key: %+v %v", acc, err)
	}
}

func envValue(env []string, key string) (string, int) {
	val, n := "", 0
	for _, kv := range env {
		if strings.HasPrefix(kv, key+"=") {
			val = strings.TrimPrefix(kv, key+"=")
			n++
		}
	}
	return val, n
}

func TestClaudeCommandEnv(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	def := filepath.Join(home, ".claude")
	os.MkdirAll(def, 0o755)
	base := []string{"PATH=/bin", "CLAUDE_CONFIG_DIR=/somewhere"}

	args, env := Claude{}.Command(def, base)
	want := []string{"-p", "/usage", "--output-format", "json", "--no-session-persistence", "--strict-mcp-config"}
	if strings.Join(args, " ") != strings.Join(want, " ") {
		t.Fatalf("args %v", args)
	}
	if _, n := envValue(env, "CLAUDE_CONFIG_DIR"); n != 0 {
		t.Fatalf("default dir must unset CLAUDE_CONFIG_DIR: %v", env)
	}
	if v, _ := envValue(env, "PATH"); v != "/bin" {
		t.Fatal("base env must be kept")
	}

	custom := filepath.Join(home, "pro")
	os.MkdirAll(custom, 0o755)
	_, env = Claude{}.Command(custom, base)
	if v, n := envValue(env, "CLAUDE_CONFIG_DIR"); n != 1 || v != custom {
		t.Fatalf("custom dir env: %v", env)
	}
}

func TestClaudeValidateDir(t *testing.T) {
	d := t.TempDir()
	if err := (Claude{}).ValidateDir(d); err == nil {
		t.Fatal("empty dir must fail")
	}
	writeJSON(t, filepath.Join(d, "settings.json"), `{}`)
	if err := (Claude{}).ValidateDir(d); err == nil {
		t.Fatal("settings only must fail")
	}
	writeJSON(t, filepath.Join(d, ".credentials.json"), `{}`)
	if err := (Claude{}).ValidateDir(d); err != nil {
		t.Fatal(err)
	}
	d2 := t.TempDir()
	writeJSON(t, filepath.Join(d2, "settings.json"), `{}`)
	os.Mkdir(filepath.Join(d2, "projects"), 0o755)
	if err := (Claude{}).ValidateDir(d2); err != nil {
		t.Fatal(err)
	}
}

func TestClaudeDefaultDirs(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	os.MkdirAll(filepath.Join(home, ".claude"), 0o755)
	extra := filepath.Join(home, "sig")
	os.MkdirAll(extra, 0o755)
	t.Setenv("CLAUDE_CONFIG_DIR", extra)
	got := Claude{}.DefaultDirs()
	if len(got) != 2 || got[0] != filepath.Join(home, ".claude") || got[1] != extra {
		t.Fatalf("%v", got)
	}
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(home, "missing"))
	if got := (Claude{}).DefaultDirs(); len(got) != 1 {
		t.Fatalf("missing dirs must be skipped: %v", got)
	}
}

func TestClaudeParseUnknownResetSuffixKeepsPercent(t *testing.T) {
	res, err := Claude{}.Parse(claudeResult("Current session: 3% used · resets in 2h\nCurrent week (all models): 40% used · resets Nov 29, 5pm (UTC) · extra"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Windows) != 2 || res.Windows[0].UsedPercent != 3 || res.Windows[0].ResetsAt != nil {
		t.Fatalf("%+v", res.Windows)
	}
	if res.Windows[1].UsedPercent != 40 || res.Windows[1].ResetsAt == nil {
		t.Fatalf("%+v", res.Windows[1])
	}
}

func TestClaudeKinds(t *testing.T) {
	res, _ := Claude{}.Parse(mustRead(t, "claude-usage.json"), time.Date(2026, 11, 26, 7, 0, 0, 0, time.UTC))
	want := map[string]string{"session": "5h", "week_all": "week", "week_fable": "week"}
	for _, w := range res.Windows {
		if w.Kind != want[w.Key] {
			t.Fatalf("%s kind %q", w.Key, w.Kind)
		}
	}
}
