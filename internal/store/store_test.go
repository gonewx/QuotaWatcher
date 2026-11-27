package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"quotawatcher/internal/model"
)

func setupHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("CODEX_HOME", "")
	return home
}

func mkClaudeDir(t *testing.T, dir string) {
	t.Helper()
	os.MkdirAll(filepath.Join(dir, "projects"), 0o755)
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte(`{}`), 0o600)
}

func TestOpenCreatesDefaults(t *testing.T) {
	home := setupHome(t)
	mkClaudeDir(t, filepath.Join(home, ".claude"))
	s, err := Open(filepath.Join(home, "cfg", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	insts := s.Instances()
	if len(insts) != 1 || insts[0].Provider != "claude-code" || !insts[0].IsDefault || insts[0].Name != "默认" || insts[0].IntervalMin != -1 {
		t.Fatalf("%+v", insts)
	}
	// 再次打开不重复添加
	s2, _ := Open(filepath.Join(home, "cfg", "config.json"))
	if len(s2.Instances()) != 1 {
		t.Fatalf("%+v", s2.Instances())
	}
}

func TestAddValidates(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	if _, err := s.Add("claude-code", t.TempDir(), ""); err == nil {
		t.Fatal("empty dir must be rejected")
	}
	if _, err := s.Add("nope", t.TempDir(), ""); err == nil {
		t.Fatal("unknown provider")
	}
	d := filepath.Join(home, "pro")
	mkClaudeDir(t, d)
	inst, err := s.Add("claude-code", d, "")
	if err != nil || inst.Name != "pro" || inst.IsDefault || inst.IntervalMin != -1 {
		t.Fatalf("%+v %v", inst, err)
	}
}

func TestAddRejectsSymlinkDuplicate(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	d := filepath.Join(home, "real")
	mkClaudeDir(t, d)
	link := filepath.Join(home, "link")
	os.Symlink(d, link)
	if _, err := s.Add("claude-code", d, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Add("claude-code", link, "b"); err == nil || !strings.Contains(err.Error(), "已添加") {
		t.Fatalf("got %v", err)
	}
}

func TestRemoveDefaultFails(t *testing.T) {
	home := setupHome(t)
	mkClaudeDir(t, filepath.Join(home, ".claude"))
	s, _ := Open(filepath.Join(home, "config.json"))
	if err := s.Remove(s.Instances()[0].ID); err == nil || !strings.Contains(err.Error(), "可停用") {
		t.Fatalf("got %v", err)
	}
	d := filepath.Join(home, "x")
	mkClaudeDir(t, d)
	inst, _ := s.Add("claude-code", d, "")
	if err := s.Remove(inst.ID); err != nil || len(s.Instances()) != 1 {
		t.Fatalf("%v", err)
	}
}

func TestUpdateDisableAndInterval(t *testing.T) {
	home := setupHome(t)
	mkClaudeDir(t, filepath.Join(home, ".claude"))
	path := filepath.Join(home, "config.json")
	s, _ := Open(path)
	id := s.Instances()[0].ID
	if err := s.Update(id, func(i *model.Instance) { i.Disabled = true; i.IntervalMin = 30; i.Name = "主力" }); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(path)
	got := s2.Instances()[0]
	if !got.Disabled || got.IntervalMin != 30 || got.Name != "主力" {
		t.Fatalf("%+v", got)
	}
	if err := s.Update("missing", func(*model.Instance) {}); err == nil {
		t.Fatal("missing id")
	}
}

func TestPersistRoundTrip(t *testing.T) {
	home := setupHome(t)
	path := filepath.Join(home, "config.json")
	s, _ := Open(path)
	d := filepath.Join(home, "x")
	mkClaudeDir(t, d)
	s.Add("claude-code", d, "X")
	set := s.Settings()
	set.IntervalMin = 30
	set.Binaries = map[string]string{"claude-code": "/opt/claude"}
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
	s2, _ := Open(path)
	if s2.Instances()[0].Name != "X" || s2.Settings().IntervalMin != 30 || s2.Settings().Binaries["claude-code"] != "/opt/claude" {
		t.Fatalf("%+v %+v", s2.Instances(), s2.Settings())
	}
}

func TestDefaultSettings(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	set := s.Settings()
	if set.IntervalMin != 15 || set.WarnPercent != 50 || set.CritPercent != 80 || !set.KeepInTray || set.OpenAtLogin ||
		!set.WidgetEnabled || set.WidgetOpacity != 80 || set.WidgetHintDismissed || set.ResetDisplay != "both" || set.WidgetPins == nil {
		t.Fatalf("%+v", set)
	}
}

func TestSaveSettingsRejectsBadInterval(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	for _, bad := range []int{-1, 1, 7, 240} {
		set := s.Settings()
		set.IntervalMin = bad
		if err := s.SaveSettings(set); err == nil {
			t.Fatalf("%d accepted", bad)
		}
	}
	set := s.Settings()
	set.WarnPercent, set.CritPercent = 90, 80
	if err := s.SaveSettings(set); err == nil {
		t.Fatal("warn >= crit accepted")
	}
	set = s.Settings()
	set.IntervalMin = 0
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
}

func TestEffectiveInterval(t *testing.T) {
	set := DefaultSettings()
	if got := EffectiveInterval(model.Instance{IntervalMin: -1}, set); got != 15*time.Minute {
		t.Fatal(got)
	}
	if got := EffectiveInterval(model.Instance{IntervalMin: 30}, set); got != 30*time.Minute {
		t.Fatal(got)
	}
	if got := EffectiveInterval(model.Instance{IntervalMin: 0}, set); got != 0 {
		t.Fatal(got)
	}
	set.IntervalMin = 0
	if got := EffectiveInterval(model.Instance{IntervalMin: -1}, set); got != 0 {
		t.Fatal(got)
	}
	if !ValidInstanceInterval(-1) || ValidInstanceInterval(3) || !ValidInstanceInterval(120) {
		t.Fatal("ValidInstanceInterval")
	}
}

func TestOpenOldConfigGetsWidgetDefaults(t *testing.T) {
	home := setupHome(t)
	path := filepath.Join(home, "config.json")
	os.WriteFile(path, []byte(`{"instances":[],"settings":{"intervalMin":30,"warnPercent":50,"critPercent":80,"binaries":{},"openAtLogin":false,"keepInTray":true}}`), 0o600)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	set := s.Settings()
	if set.IntervalMin != 30 || !set.WidgetEnabled || set.WidgetOpacity != 80 || set.ResetDisplay != "both" || set.WidgetPins == nil {
		t.Fatalf("%+v", set)
	}
}

func TestSaveSettingsRejectsBadWidgetValues(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	for _, op := range []int{39, 101} {
		set := s.Settings()
		set.WidgetOpacity = op
		if err := s.SaveSettings(set); err == nil {
			t.Fatalf("opacity %d accepted", op)
		}
	}
	set := s.Settings()
	set.ResetDisplay = "x"
	if err := s.SaveSettings(set); err == nil {
		t.Fatal("bad resetDisplay accepted")
	}
	set = s.Settings()
	set.WidgetOpacity, set.ResetDisplay = 40, "absolute"
	if err := s.SaveSettings(set); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsCopyIsolatesPins(t *testing.T) {
	home := setupHome(t)
	s, _ := Open(filepath.Join(home, "config.json"))
	set := s.Settings()
	set.WidgetPins["r"] = []string{"a"}
	s.SaveSettings(set)
	got := s.Settings()
	got.WidgetPins["r"][0] = "changed"
	got.WidgetPins["x"] = nil
	again := s.Settings()
	if again.WidgetPins["r"][0] != "a" || len(again.WidgetPins) != 1 {
		t.Fatalf("%+v", again.WidgetPins)
	}
}

func TestOpenConfigWithUTF8BOM(t *testing.T) {
	// Windows 记事本、PowerShell 5.1 保存的 UTF-8 文件带 BOM
	home := setupHome(t)
	path := filepath.Join(home, "config.json")
	os.WriteFile(path, append([]byte{0xEF, 0xBB, 0xBF}, []byte(`{"instances":[],"settings":{"intervalMin":30,"warnPercent":50,"critPercent":80}}`)...), 0o600)
	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if s.Settings().IntervalMin != 30 {
		t.Fatalf("%+v", s.Settings())
	}
}
