package board

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"quotawatcher/internal/cache"
	"quotawatcher/internal/model"
	"quotawatcher/internal/runner"
	"quotawatcher/internal/store"
)

var now = time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)

func tp(t time.Time) *time.Time { return &t }

func input(id, prov, name, acc string, fetched *time.Time, wins ...model.QuotaWindow) Input {
	return Input{
		Instance: model.Instance{ID: id, Provider: prov, Name: name, Dir: "/d/" + name},
		Entry:    cache.Entry{InstanceID: id, Account: model.Account{Key: acc, Email: acc}, Windows: wins, FetchedAt: fetched},
		Interval: 15 * time.Minute,
	}
}

func win(key string, pct float64, order int) model.QuotaWindow {
	return model.QuotaWindow{Key: key, Group: "Claude", Label: key, UsedPercent: pct, Order: order}
}

func TestBuildMergesSameAccount(t *testing.T) {
	b := Build([]Input{
		input("1", "claude-code", "a", "k", tp(now.Add(-time.Hour)), win("session", 10, 0)),
		input("2", "claude-code", "b", "k", tp(now.Add(-time.Minute)), win("session", 40, 0)),
	}, store.DefaultSettings(), now)
	if len(b.Sections) != 1 || len(b.Sections[0].Cards) != 1 {
		t.Fatalf("%+v", b)
	}
	c := b.Sections[0].Cards[0]
	if c.Groups[0].Windows[0].UsedPercent != 40 || len(c.Sources) != 2 || c.Title != "k" {
		t.Fatalf("%+v", c)
	}
}

func TestBuildSeparatesDifferentOrgs(t *testing.T) {
	b := Build([]Input{
		input("1", "claude-code", "a", "u:o1", tp(now), win("s", 1, 0)),
		input("2", "claude-code", "b", "u:o2", tp(now), win("s", 1, 0)),
	}, store.DefaultSettings(), now)
	if len(b.Sections[0].Cards) != 2 {
		t.Fatalf("%+v", b.Sections[0].Cards)
	}
}

func TestBuildUnknownAccountSeparateCards(t *testing.T) {
	b := Build([]Input{
		input("1", "claude-code", "a", "", tp(now), win("s", 1, 0)),
		input("2", "claude-code", "b", "", tp(now), win("s", 1, 0)),
	}, store.DefaultSettings(), now)
	cards := b.Sections[0].Cards
	if len(cards) != 2 || cards[0].Title != "Claude·a" || cards[1].Title != "Claude·b" || !cards[0].Unidentified || cards[0].BaseTitle != "a" {
		t.Fatalf("%+v", cards)
	}
}

func TestBuildLevels(t *testing.T) {
	b := Build([]Input{input("1", "claude-code", "a", "k", tp(now), win("x", 49.9, 0), win("y", 50, 1), win("z", 80, 2))}, store.DefaultSettings(), now)
	ws := b.Sections[0].Cards[0].Groups[0].Windows
	if ws[0].Level != "ok" || ws[1].Level != "warn" || ws[2].Level != "crit" {
		t.Fatalf("%+v", ws)
	}
}

func TestBuildEstimatedAfterReset(t *testing.T) {
	w := win("x", 70, 0)
	w.ResetsAt = tp(now.Add(-time.Minute))
	b := Build([]Input{input("1", "claude-code", "a", "k", tp(now.Add(-time.Hour)), w)}, store.DefaultSettings(), now)
	got := b.Sections[0].Cards[0].Groups[0].Windows[0]
	if got.UsedPercent != 0 || !got.Estimated || got.Level != "ok" {
		t.Fatalf("%+v", got)
	}
}

func TestBuildStale(t *testing.T) {
	set := store.DefaultSettings()
	fresh := Build([]Input{input("1", "claude-code", "a", "k", tp(now.Add(-44*time.Minute)), win("x", 1, 0))}, set, now)
	if fresh.Sections[0].Cards[0].Stale {
		t.Fatal("44m not stale")
	}
	old := Build([]Input{input("1", "claude-code", "a", "k", tp(now.Add(-61*time.Minute)), win("x", 1, 0))}, set, now)
	if !old.Sections[0].Cards[0].Stale {
		t.Fatal("61m stale")
	}
	manual := input("1", "claude-code", "a", "k", tp(now.Add(-48*time.Hour)), win("x", 1, 0))
	manual.Interval = 0
	if Build([]Input{manual}, set, now).Sections[0].Cards[0].Stale {
		t.Fatal("manual never stale")
	}
	long := input("1", "claude-code", "a", "k", tp(now.Add(-5*time.Hour)), win("x", 1, 0))
	long.Interval = 2 * time.Hour // 阈值 6 小时
	if Build([]Input{long}, set, now).Sections[0].Cards[0].Stale {
		t.Fatal("5h with 2h interval not stale")
	}
}

func TestBuildErrorOnlyWhenNewer(t *testing.T) {
	in := input("1", "claude-code", "a", "k", tp(now), win("x", 1, 0))
	in.Entry.LastError = &runner.Error{Kind: runner.KindTimeout, Msg: "超时"}
	in.Entry.LastErrorAt = tp(now.Add(-time.Hour))
	if c := Build([]Input{in}, store.DefaultSettings(), now).Sections[0].Cards[0]; c.Error != "" {
		t.Fatalf("old error shown: %+v", c)
	}
	in.Entry.LastErrorAt = tp(now.Add(time.Minute))
	c := Build([]Input{in}, store.DefaultSettings(), now).Sections[0].Cards[0]
	if c.Error != "超时" || c.ErrorKind != "timeout" || len(c.Groups) != 1 {
		t.Fatalf("%+v", c)
	}
}

func TestBuildSkipsDisabled(t *testing.T) {
	in := input("1", "claude-code", "a", "k", tp(now), win("x", 1, 0))
	in.Instance.Disabled = true
	if b := Build([]Input{in}, store.DefaultSettings(), now); len(b.Sections) != 0 {
		t.Fatalf("%+v", b)
	}
}

func TestBuildNoDataCard(t *testing.T) {
	in := input("1", "antigravity-cli", "默认", "", nil)
	in.Refreshing = true
	c := Build([]Input{in}, store.DefaultSettings(), now).Sections[0].Cards[0]
	if c.FetchedAt != nil || len(c.Groups) != 0 || !c.Refreshing || c.Stale {
		t.Fatalf("%+v", c)
	}
}

func TestBuildGroupsAndSectionOrder(t *testing.T) {
	g := func(key, group string, order int) model.QuotaWindow {
		return model.QuotaWindow{Key: key, Group: group, Label: key, Order: order}
	}
	b := Build([]Input{
		input("1", "claude-code", "c", "k", tp(now), win("s", 1, 0)),
		input("2", "antigravity-cli", "默认", "e@g", tp(now), g("b", "Claude and GPT models", 101), g("a", "Gemini Models", 0), g("c", "Gemini Models", 10)),
	}, store.DefaultSettings(), now)
	if b.Sections[0].ProviderID != "antigravity-cli" || b.Sections[1].ProviderID != "claude-code" || b.Sections[0].ProviderName != "Antigravity CLI" {
		t.Fatalf("%+v", b.Sections)
	}
	gs := b.Sections[0].Cards[0].Groups
	if len(gs) != 2 || gs[0].Name != "Gemini Models" || len(gs[0].Windows) != 2 || gs[0].Windows[0].Key != "a" {
		t.Fatalf("%+v", gs)
	}
}

func TestTightest(t *testing.T) {
	b := Build([]Input{
		input("1", "claude-code", "a", "bob@x", tp(now), win("当前会话", 20, 0), win("本周", 94, 1)),
		input("2", "claude-code", "b", "amy@x", tp(now), win("当前会话", 50, 0)),
		input("3", "claude-code", "c", "nodata@x", nil),
	}, store.DefaultSettings(), now)
	lines := Tightest(b, store.DefaultSettings())
	if len(lines) != 2 || !strings.Contains(lines[0].Text, "bob@x") || !strings.Contains(lines[0].Text, "本周 94%") || lines[0].Level != "crit" || lines[1].Level != "warn" {
		t.Fatalf("%+v", lines)
	}
}

func TestBuildIdentifiedCardTitleIsEmail(t *testing.T) {
	c := Build([]Input{input("1", "claude-code", "a", "bob@x", tp(now), win("s", 1, 0))}, store.DefaultSettings(), now).Sections[0].Cards[0]
	if c.Title != "bob@x" || c.BaseTitle != "bob@x" || c.Unidentified || c.ProviderShort != "Claude" || c.ProviderCode != "CL" {
		t.Fatalf("%+v", c)
	}
}

func TestBuildSourceDirUsesTilde(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	in := input("1", "claude-code", "a", "k", tp(now), win("s", 1, 0))
	in.Instance.Dir = filepath.Join(home, ".claude")
	other := input("2", "claude-code", "b", "k2", tp(now), win("s", 1, 0))
	other.Instance.Dir = "/opt/claude"
	b := Build([]Input{in, other}, store.DefaultSettings(), now)
	got := map[string]string{}
	for _, c := range b.Sections[0].Cards {
		got[c.Sources[0].InstanceID] = c.Sources[0].Dir
	}
	want := "~/.claude"
	if runtime.GOOS == "windows" {
		want = `%USERPROFILE%\.claude`
	}
	if got["1"] != want || got["2"] != "/opt/claude" {
		t.Fatalf("%v", got)
	}
}

func balance(value, rate float64) model.QuotaWindow {
	return model.QuotaWindow{Key: "balance", Label: "余额", Type: model.TypeBalance, Value: value, Unit: "CU", RatePerHour: rate}
}

func TestBuildBalanceLevelsAndDepletion(t *testing.T) {
	cases := []struct {
		value, rate float64
		level       string
		hours       float64 // 0 = 不耗尽
	}{
		{100, 0, "ok", 0},
		{100, 2, "ok", 50},
		{40, 2, "warn", 20},
		{10, 2, "crit", 5},
		{0, 0, "crit", 0},
	}
	for _, c := range cases {
		b := Build([]Input{input("1", "colab-cli", "默认", "", tp(now), balance(c.value, c.rate))}, store.DefaultSettings(), now)
		w := b.Sections[0].Cards[0].Groups[0].Windows[0]
		if w.Level != c.level || w.Type != model.TypeBalance || w.Value != c.value || w.Unit != "CU" || w.RatePerHour != c.rate {
			t.Errorf("%+v: %+v", c, w)
		}
		switch {
		case c.hours == 0 && w.DepletesAt != nil:
			t.Errorf("%+v: 不应有耗尽时间 %v", c, w.DepletesAt)
		case c.hours > 0 && (w.DepletesAt == nil || !w.DepletesAt.Equal(now.Add(time.Duration(c.hours*float64(time.Hour))))):
			t.Errorf("%+v: DepletesAt = %v", c, w.DepletesAt)
		}
	}
}

func TestBuildBalanceDepletionCountsFromFetch(t *testing.T) {
	// 10 小时前取得：余额 40、每小时 2 → 20 小时后（取数时起算）耗尽，此刻只剩 10 小时 → warn
	b := Build([]Input{input("1", "colab-cli", "默认", "", tp(now.Add(-10*time.Hour)), balance(40, 2))}, store.DefaultSettings(), now)
	w := b.Sections[0].Cards[0].Groups[0].Windows[0]
	if w.DepletesAt == nil || !w.DepletesAt.Equal(now.Add(10*time.Hour)) || w.Level != "warn" {
		t.Fatalf("%+v", w)
	}
}

func TestBuildCountIsNeutral(t *testing.T) {
	b := Build([]Input{input("1", "colab-cli", "默认", "", tp(now),
		model.QuotaWindow{Key: "assignments", Label: "运行时", Type: model.TypeCount, Value: 3, ResetsAt: tp(now.Add(-time.Hour))})}, store.DefaultSettings(), now)
	w := b.Sections[0].Cards[0].Groups[0].Windows[0]
	if w.Level != "ok" || w.Value != 3 || w.Estimated {
		t.Fatalf("%+v", w)
	}
}

func TestTightestBalance(t *testing.T) {
	b := Build([]Input{
		input("1", "claude-code", "a", "bob@x", tp(now), win("当前会话", 60, 0)),
		input("2", "colab-cli", "默认", "", tp(now), balance(10, 2),
			model.QuotaWindow{Key: "assignments", Label: "运行时", Type: model.TypeCount, Value: 1, Order: 1}),
	}, store.DefaultSettings(), now)
	lines := Tightest(b, store.DefaultSettings())
	if len(lines) != 2 || !strings.Contains(lines[0].Text, "余额 10 CU") || lines[0].Level != "crit" || lines[1].Level != "warn" {
		t.Fatalf("%+v", lines)
	}
}
