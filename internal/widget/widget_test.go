package widget

import (
	"reflect"
	"testing"
	"time"

	"quotawatcher/internal/board"
)

func wv(key, kind, label string, pct float64) board.WindowView {
	return board.WindowView{Key: key, Kind: kind, Label: label, UsedPercent: pct, Level: "ok"}
}

func claudeBoard() board.Board {
	return board.Board{Sections: []board.Section{{ProviderID: "claude-code", ProviderName: "Claude Code", Cards: []board.Card{{
		Key: "c1", Title: "someone.long.name@x.com", BaseTitle: "someone.long.name@x.com", ProviderShort: "Claude", ProviderCode: "CL",
		Groups: []board.GroupView{{Name: "Claude", Windows: []board.WindowView{
			wv("session", "5h", "当前会话（5 小时）", 4), wv("week_all", "week", "本周 · 全部模型", 94), wv("week_fable", "week", "本周 · Fable", 1),
		}}},
		Sources: []board.SourceView{{Name: "sig"}},
	}}}}}
}

func agyBoard() board.Board {
	return board.Board{Sections: []board.Section{{ProviderID: "antigravity-cli", Cards: []board.Card{{
		Key: "a1", Title: "z@g.com", BaseTitle: "z@g.com", ProviderShort: "Antigravity", ProviderCode: "GE",
		Groups: []board.GroupView{
			{Name: "Gemini Models", Windows: []board.WindowView{wv("gemini-5h", "5h", "5 小时", 100), wv("gemini-weekly", "week", "每周", 61)}},
			{Name: "Claude and GPT models", Windows: []board.WindowView{wv("3p-5h", "5h", "5 小时", 0), wv("3p-weekly", "week", "每周", 50)}},
		},
	}}}}}
}

func keys(r Row) []string {
	var out []string
	for _, it := range r.Items {
		out = append(out, it.Key)
	}
	return out
}

func TestRowsDefaultPicksMaxPerKind(t *testing.T) {
	rows := Rows(claudeBoard(), nil)
	if len(rows) != 1 || !reflect.DeepEqual(keys(rows[0]), []string{"session", "week_all"}) {
		t.Fatalf("%+v", rows)
	}
	if rows[0].Items[0].Label != "5h" || rows[0].Items[1].Label != "周" || rows[0].Key != RowKey("c1", "Claude") {
		t.Fatalf("%+v", rows[0])
	}
}

func TestRowsAgyTwoGroupsLabels(t *testing.T) {
	rows := Rows(agyBoard(), nil)
	if len(rows) != 2 || rows[0].Label != "Gemini" || rows[1].Label != "Claude·GPT" || rows[0].Provider != "GE" || rows[0].ProviderName != "Antigravity" {
		t.Fatalf("%+v", rows)
	}
	if !reflect.DeepEqual(keys(rows[0]), []string{"gemini-5h", "gemini-weekly"}) {
		t.Fatalf("%+v", rows[0])
	}
}

func TestRowLabelTruncation(t *testing.T) {
	rows := Rows(claudeBoard(), nil)
	if rows[0].Label != "someone.lo…" {
		t.Fatalf("%q", rows[0].Label)
	}
}

func TestRowsPinnedCustom(t *testing.T) {
	rows := Rows(claudeBoard(), map[string][]string{RowKey("c1", "Claude"): {"week_fable"}})
	if len(rows) != 1 || !reflect.DeepEqual(keys(rows[0]), []string{"week_fable"}) || rows[0].Items[0].Label != "周·Fable" {
		t.Fatalf("%+v", rows)
	}
}

func TestRowsPinnedOrderFollowsWindows(t *testing.T) {
	rows := Rows(claudeBoard(), map[string][]string{RowKey("c1", "Claude"): {"week_fable", "session"}})
	if !reflect.DeepEqual(keys(rows[0]), []string{"session", "week_fable"}) {
		t.Fatalf("%+v", rows[0])
	}
}

func TestRowsPinnedEmptyHidesRow(t *testing.T) {
	b := agyBoard()
	rows := Rows(b, map[string][]string{RowKey("a1", "Gemini Models"): {}})
	if len(rows) != 1 || rows[0].Label != "Claude·GPT" {
		t.Fatalf("%+v", rows)
	}
}

func TestRowsPinnedWindowMissing(t *testing.T) {
	rows := Rows(claudeBoard(), map[string][]string{RowKey("c1", "Claude"): {"week_gone", "session"}})
	if !reflect.DeepEqual(keys(rows[0]), []string{"session"}) {
		t.Fatalf("%+v", rows)
	}
	rows = Rows(claudeBoard(), map[string][]string{RowKey("c1", "Claude"): {"week_gone"}})
	if len(rows) != 1 || rows[0].Key != "empty" {
		t.Fatalf("all pinned gone → row hidden → empty placeholder: %+v", rows)
	}
}

func TestRowsUnknownRowKeyFallsBackToDefault(t *testing.T) {
	rows := Rows(claudeBoard(), map[string][]string{"old-card|Claude": {"week_fable"}})
	if !reflect.DeepEqual(keys(rows[0]), []string{"session", "week_all"}) {
		t.Fatalf("%+v", rows)
	}
}

func TestRowsEmptyBoard(t *testing.T) {
	rows := Rows(board.Board{}, nil)
	if len(rows) != 1 || rows[0].Key != "empty" || rows[0].Label != "暂无数据" {
		t.Fatalf("%+v", rows)
	}
}

func TestRowsCarryStaleAndHint(t *testing.T) {
	b := claudeBoard()
	b.Sections[0].Cards[0].Stale = true
	r := time.Date(2026, 11, 27, 4, 0, 0, 0, time.UTC)
	b.Sections[0].Cards[0].Groups[0].Windows[0].ResetsAt = &r
	rows := Rows(b, nil)
	if !rows[0].Stale || rows[0].Items[0].ResetsAt == nil || rows[0].Items[0].Hint == "" {
		t.Fatalf("%+v", rows[0])
	}
}

func TestTogglePinInitializesFromDefault(t *testing.T) {
	b := claudeBoard()
	rk := RowKey("c1", "Claude")
	pins := TogglePin(nil, b, rk, "week_fable", true)
	if !reflect.DeepEqual(pins[rk], []string{"session", "week_all", "week_fable"}) {
		t.Fatalf("%v", pins)
	}
	pins = TogglePin(pins, b, rk, "session", false)
	if !reflect.DeepEqual(pins[rk], []string{"week_all", "week_fable"}) {
		t.Fatalf("%v", pins)
	}
}

func TestTogglePinDoesNotMutateInput(t *testing.T) {
	rk := RowKey("c1", "Claude")
	in := map[string][]string{rk: {"session"}}
	out := TogglePin(in, claudeBoard(), rk, "week_all", true)
	if len(in[rk]) != 1 || len(out[rk]) != 2 {
		t.Fatalf("in %v out %v", in, out)
	}
}

func TestAnnotate(t *testing.T) {
	b := claudeBoard()
	Annotate(&b, nil)
	g := b.Sections[0].Cards[0].Groups[0]
	if g.RowKey != RowKey("c1", "Claude") || g.Custom || !g.Windows[0].Pinned || !g.Windows[1].Pinned || g.Windows[2].Pinned {
		t.Fatalf("%+v", g)
	}
	b = claudeBoard()
	Annotate(&b, map[string][]string{RowKey("c1", "Claude"): {"week_fable"}})
	g = b.Sections[0].Cards[0].Groups[0]
	if !g.Custom || g.Windows[0].Pinned || !g.Windows[2].Pinned {
		t.Fatalf("%+v", g)
	}
}

func TestRowLabelUnidentifiedUsesBaseTitle(t *testing.T) {
	b := claudeBoard()
	c := &b.Sections[0].Cards[0]
	c.Title, c.BaseTitle, c.Unidentified = "Claude·默认", "默认", true
	if rows := Rows(b, nil); rows[0].Label != "默认" {
		t.Fatalf("%q", rows[0].Label)
	}
}

func colabBoard() board.Board {
	dep := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	return board.Board{Sections: []board.Section{{ProviderID: "colab-cli", Cards: []board.Card{{
		Key: "k1", Title: "Colab·默认", BaseTitle: "默认", ProviderShort: "Colab", ProviderCode: "CB", Unidentified: true,
		Groups: []board.GroupView{{Name: "", Windows: []board.WindowView{
			{Key: "balance", Label: "余额", Type: "balance", Value: 194.61, Unit: "CU", RatePerHour: 2.33, DepletesAt: &dep, Level: "ok"},
			{Key: "assignments", Label: "运行时", Type: "count", Value: 1, Level: "ok"},
		}}},
	}}}}}
}

func TestRowsColabDefaultsToBalanceAndCount(t *testing.T) {
	rows := Rows(colabBoard(), nil)
	if len(rows) != 1 || rows[0].Label != "默认" || !reflect.DeepEqual(keys(rows[0]), []string{"balance", "assignments"}) {
		t.Fatalf("%+v", rows)
	}
	it := rows[0].Items[0]
	if it.Type != "balance" || it.Value != 194.61 || it.Unit != "CU" || it.DepletesAt == nil || it.Label != "余额" || it.Hint != "Colab·默认 · 余额（来源：）" {
		t.Fatalf("%+v", it)
	}
}

func TestRowsColabUnpinCount(t *testing.T) {
	rk := RowKey("k1", "")
	pins := TogglePin(nil, colabBoard(), rk, "assignments", false)
	rows := Rows(colabBoard(), pins)
	if !reflect.DeepEqual(keys(rows[0]), []string{"balance"}) {
		t.Fatalf("%+v", rows)
	}
}
