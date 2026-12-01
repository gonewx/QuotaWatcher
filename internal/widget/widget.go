// Package widget 由看板视图计算悬浮小窗的行，并标注看板中的 📌 状态。
package widget

import (
	"slices"
	"strings"
	"time"

	"quotawatcher/internal/board"
	"quotawatcher/internal/model"
)

// Item 是悬浮窗一行中的一项。
type Item struct {
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Level       string     `json:"level"`
	Type        string     `json:"type"` // "" 百分比 | balance | count
	UsedPercent float64    `json:"usedPercent"`
	ResetsAt    *time.Time `json:"resetsAt"`
	Estimated   bool       `json:"estimated"`
	Value       float64    `json:"value"`
	Unit        string     `json:"unit"`
	DepletesAt  *time.Time `json:"depletesAt"`
	Hint        string     `json:"hint"` // 窗口全名与来源
}

// Row 是悬浮窗的一行（一个账号的一个配额组）。
type Row struct {
	Key          string `json:"key"`
	Label        string `json:"label"`
	Provider     string `json:"provider"`     // 工具简称 GE / CL / CO / CB，前端据此显示图标
	ProviderName string `json:"providerName"` // 工具名，用作图标提示
	Stale        bool   `json:"stale"`
	Items        []Item `json:"items"`
}

// Data 是推送给悬浮窗页面的全部数据。
type Data struct {
	Rows     []Row `json:"rows"`
	ShowHint bool  `json:"showHint"`
	Opacity  int   `json:"opacity"`
}

// RowKey 由卡片键与组名组成。
func RowKey(cardKey, group string) string { return cardKey + "|" + group }

var groupShort = map[string]string{"Gemini Models": "Gemini", "Claude and GPT models": "Claude·GPT"}

func shortTitle(s string) string {
	if i := strings.Index(s, "@"); i > 0 {
		s = s[:i]
	}
	if r := []rune(s); len(r) > 10 {
		s = string(r[:10]) + "…"
	}
	return s
}

// rowLabel：工具由前端按 Row.Provider 显示图标区分，行名本身不带前缀。
// 多组卡片（Antigravity）用组名：Gemini、Claude·GPT；单组用账号或实例名：bob、user。
func rowLabel(c board.Card, g board.GroupView) string {
	name := g.Name
	if len(c.Groups) > 1 {
		if s, ok := groupShort[g.Name]; ok {
			name = s
		}
	} else {
		base := c.BaseTitle
		if base == "" {
			base = c.Title
		}
		name = shortTitle(base)
	}
	return name
}

func itemLabel(w board.WindowView) string {
	switch w.Kind {
	case "5h":
		return "5h"
	case "week":
		// "本周 · 全部模型"/"每周" 记为"周"；"本周 · Fable" 这类附加窗口记为"周·Fable"
		if i := strings.LastIndex(w.Label, " · "); i >= 0 {
			if x := w.Label[i+len(" · "):]; x != "全部模型" {
				return "周·" + x
			}
		}
		return "周"
	}
	return w.Label
}

// defaultKeys 取每类（5h、week）已用最高的一项，按 5h、week 顺序；
// 没有这两类窗口的组（如 Colab）默认显示全部余额与计数。
func defaultKeys(g board.GroupView) []string {
	var out []string
	for _, kind := range []string{"5h", "week"} {
		best := -1
		for i, w := range g.Windows {
			if w.Kind == kind && (best < 0 || w.UsedPercent > g.Windows[best].UsedPercent) {
				best = i
			}
		}
		if best >= 0 {
			out = append(out, g.Windows[best].Key)
		}
	}
	if len(out) == 0 {
		for _, w := range g.Windows {
			if w.Type == model.TypeBalance || w.Type == model.TypeCount {
				out = append(out, w.Key)
			}
		}
	}
	return out
}

// selected 返回该组在悬浮窗中显示的窗口键，以及是否为自选。
func selected(g board.GroupView, rowKey string, pins map[string][]string) ([]string, bool) {
	if p, ok := pins[rowKey]; ok {
		return p, true
	}
	return defaultKeys(g), false
}

// hintPath 用 " · " 连接非空的各段（Colab 等单组卡片的组名为空）。
func hintPath(parts ...string) string {
	return strings.Join(slices.DeleteFunc(parts, func(s string) bool { return s == "" }), " · ")
}

func sources(c board.Card) string {
	var names []string
	for _, s := range c.Sources {
		names = append(names, s.Name)
	}
	return strings.Join(names, "、")
}

// Rows 计算悬浮窗的行；没有任何行时返回一行"暂无数据"。
func Rows(b board.Board, pins map[string][]string) []Row {
	var rows []Row
	for _, s := range b.Sections {
		for _, c := range s.Cards {
			for _, g := range c.Groups {
				rk := RowKey(c.Key, g.Name)
				keys, _ := selected(g, rk, pins)
				row := Row{Key: rk, Label: rowLabel(c, g), Provider: c.ProviderCode, ProviderName: c.ProviderShort, Stale: c.Stale}
				for _, w := range g.Windows { // 按窗口顺序
					if !slices.Contains(keys, w.Key) {
						continue
					}
					row.Items = append(row.Items, Item{
						Key: w.Key, Label: itemLabel(w), Level: w.Level, Type: w.Type, UsedPercent: w.UsedPercent,
						ResetsAt: w.ResetsAt, Estimated: w.Estimated, Value: w.Value, Unit: w.Unit, DepletesAt: w.DepletesAt,
						Hint: hintPath(c.Title, g.Name, w.Label) + "（来源：" + sources(c) + "）",
					})
				}
				if len(row.Items) > 0 {
					rows = append(rows, row)
				}
			}
		}
	}
	if len(rows) == 0 {
		rows = []Row{{Key: "empty", Label: "暂无数据"}}
	}
	return rows
}

// Annotate 标注看板中每组的 RowKey/Custom 与每个窗口是否显示在悬浮窗。
func Annotate(b *board.Board, pins map[string][]string) {
	for si := range b.Sections {
		for ci := range b.Sections[si].Cards {
			c := &b.Sections[si].Cards[ci]
			for gi := range c.Groups {
				g := &c.Groups[gi]
				g.RowKey = RowKey(c.Key, g.Name)
				keys, custom := selected(*g, g.RowKey, pins)
				g.Custom = custom
				for wi := range g.Windows {
					g.Windows[wi].Pinned = slices.Contains(keys, g.Windows[wi].Key)
				}
			}
		}
	}
}

// TogglePin 打开或关闭某行中某窗口的显示；未自选过的行先以默认项初始化。返回新的 pins。
func TogglePin(pins map[string][]string, b board.Board, rowKey, windowKey string, on bool) map[string][]string {
	out := make(map[string][]string, len(pins)+1)
	for k, v := range pins {
		out[k] = slices.Clone(v)
	}
	cur, ok := out[rowKey]
	if !ok {
		cur = defaultKeys(findGroup(b, rowKey))
	}
	cur = slices.DeleteFunc(cur, func(k string) bool { return k == windowKey })
	if on {
		cur = append(cur, windowKey)
	}
	out[rowKey] = cur
	return out
}

func findGroup(b board.Board, rowKey string) board.GroupView {
	for _, s := range b.Sections {
		for _, c := range s.Cards {
			for _, g := range c.Groups {
				if RowKey(c.Key, g.Name) == rowKey {
					return g
				}
			}
		}
	}
	return board.GroupView{}
}
