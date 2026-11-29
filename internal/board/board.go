// Package board 把实例缓存聚合成前端看板与托盘使用的视图模型。
package board

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strconv"
	"time"

	"quotawatcher/internal/cache"
	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
	"quotawatcher/internal/provider"
	"quotawatcher/internal/store"
)

type WindowView struct {
	Key         string     `json:"key"`
	Label       string     `json:"label"`
	Kind        string     `json:"kind"`
	Type        string     `json:"type"`   // "" 百分比 | balance | count，见 model.Type*
	Pinned      bool       `json:"pinned"` // 是否显示在悬浮窗
	Hint        string     `json:"hint"`
	Level       string     `json:"level"` // ok | warn | crit
	UsedPercent float64    `json:"usedPercent"`
	ResetsAt    *time.Time `json:"resetsAt"`
	Estimated   bool       `json:"estimated"`
	Value       float64    `json:"value"`
	Unit        string     `json:"unit"`
	RatePerHour float64    `json:"ratePerHour"`
	DepletesAt  *time.Time `json:"depletesAt"` // 余额按取数时的消耗速率推算的耗尽时间；不在消耗时为空
}

type GroupView struct {
	Name    string       `json:"name"`
	RowKey  string       `json:"rowKey"`
	Custom  bool         `json:"custom"` // 悬浮窗该行是否为自选
	Windows []WindowView `json:"windows"`
}

type SourceView struct {
	InstanceID string `json:"instanceId"`
	Name       string `json:"name"`
	Dir        string `json:"dir"`
}

type Card struct {
	Key         string       `json:"key"`
	Title       string       `json:"title"`
	// Unidentified：识别不到账号，Title 为"工具简称·实例名"
	Unidentified  bool   `json:"unidentified"`
	BaseTitle     string `json:"baseTitle"` // 不带工具前缀的标题：邮箱或实例名
	ProviderShort string `json:"providerShort"`
	ProviderCode  string `json:"providerCode"` // GE / CL / CO / CB
	Plan        string       `json:"plan"`
	FetchedAt   *time.Time   `json:"fetchedAt"`
	Stale       bool         `json:"stale"`
	Refreshing  bool         `json:"refreshing"`
	Error       string       `json:"error"`
	ErrorKind   string       `json:"errorKind"`
	RawFallback string       `json:"rawFallback"`
	Groups      []GroupView  `json:"groups"`
	Sources     []SourceView `json:"sources"`
}

type Section struct {
	ProviderID   string `json:"providerId"`
	ProviderName string `json:"providerName"`
	Cards        []Card `json:"cards"`
}

type Board struct {
	Sections    []Section `json:"sections"`
	GeneratedAt time.Time `json:"generatedAt"`
}

// Input 是一个实例的数据。Interval 为有效刷新间隔（0 = 仅手动）。
type Input struct {
	Instance   model.Instance
	Entry      cache.Entry
	Interval   time.Duration
	Refreshing bool
}

// TrayLine 是托盘菜单中的一行摘要。
type TrayLine struct {
	Text  string `json:"text"`
	Level string `json:"level"`
	used  float64
}

func level(pct float64, set store.Settings) string {
	switch {
	case pct >= set.CritPercent:
		return "crit"
	case pct >= set.WarnPercent:
		return "warn"
	}
	return "ok"
}

// 余额按剩余可用时长告警。
const (
	balanceWarnLeft = 24 * time.Hour
	balanceCritLeft = 6 * time.Hour
)

func balanceLevel(w WindowView, now time.Time) string {
	switch {
	case w.Value <= 0:
		return "crit"
	case w.DepletesAt == nil:
		return "ok"
	case w.DepletesAt.Sub(now) <= balanceCritLeft:
		return "crit"
	case w.DepletesAt.Sub(now) <= balanceWarnLeft:
		return "warn"
	}
	return "ok"
}

// windowView 按指标类型生成视图：百分比窗口过了重置时间推测为 0%；余额推算耗尽时间。
func windowView(w model.QuotaWindow, fetchedAt *time.Time, set store.Settings, now time.Time) WindowView {
	v := WindowView{Key: w.Key, Label: w.Label, Kind: w.Kind, Type: w.Type, Hint: w.Hint, Value: w.Value, Unit: w.Unit, RatePerHour: w.RatePerHour}
	switch w.Type {
	case model.TypeBalance:
		if w.RatePerHour > 0 && w.Value > 0 && fetchedAt != nil {
			t := fetchedAt.Add(time.Duration(w.Value / w.RatePerHour * float64(time.Hour)))
			v.DepletesAt = &t
		}
		v.Level = balanceLevel(v, now)
	case model.TypeCount:
		v.Level = "ok"
	default:
		v.UsedPercent, v.ResetsAt = w.UsedPercent, w.ResetsAt
		if w.ResetsAt != nil && now.After(*w.ResetsAt) {
			v.UsedPercent, v.Estimated = 0, true
		}
		v.Level = level(v.UsedPercent, set)
	}
	return v
}

// FormatValue 把数值保留至多一位小数，如 194.6、10。
func FormatValue(v float64) string { return strconv.FormatFloat(math.Round(v*10)/10, 'f', -1, 64) }

// severity 用于在托盘中排序与挑选最紧张的指标：百分比即已用比例，余额按等级折算成告警阈值，计数不参与。
func severity(w WindowView, set store.Settings) (float64, bool) {
	switch w.Type {
	case model.TypeCount:
		return 0, false
	case model.TypeBalance:
		switch w.Level {
		case "crit":
			return set.CritPercent, true
		case "warn":
			return set.WarnPercent, true
		}
		return 0, true
	}
	return w.UsedPercent, true
}

func summary(w WindowView) string {
	if w.Type == model.TypeBalance {
		return fmt.Sprintf("%s %s %s", w.Label, FormatValue(w.Value), w.Unit)
	}
	return fmt.Sprintf("%s %.0f%%", w.Label, w.UsedPercent)
}

func newer(a, b *time.Time) bool { return a != nil && (b == nil || a.After(*b)) }

// Build 生成看板。
func Build(in []Input, set store.Settings, now time.Time) Board {
	type bucket struct {
		members []Input
	}
	byProv := map[string]map[string]*bucket{}
	for _, x := range in {
		if x.Instance.Disabled {
			continue
		}
		key := x.Instance.Provider + "|acc|" + x.Entry.Account.Key
		if x.Entry.Account.Key == "" {
			key = x.Instance.Provider + "|inst|" + x.Instance.ID
		}
		m := byProv[x.Instance.Provider]
		if m == nil {
			m = map[string]*bucket{}
			byProv[x.Instance.Provider] = m
		}
		if m[key] == nil {
			m[key] = &bucket{}
		}
		m[key].members = append(m[key].members, x)
	}

	b := Board{GeneratedAt: now}
	for _, p := range provider.All() {
		m := byProv[p.ID()]
		if len(m) == 0 {
			continue
		}
		sec := Section{ProviderID: p.ID(), ProviderName: p.Name()}
		for key, bk := range m {
			c := buildCard(key, bk.members, set, now)
			c.ProviderShort, c.ProviderCode, c.BaseTitle = p.ShortName(), p.Code(), c.Title
			if c.Unidentified {
				c.Title = p.ShortName() + "·" + c.Title
			}
			sec.Cards = append(sec.Cards, c)
		}
		sort.Slice(sec.Cards, func(i, j int) bool { return sec.Cards[i].Title < sec.Cards[j].Title })
		b.Sections = append(b.Sections, sec)
	}
	return b
}

func buildCard(key string, members []Input, set store.Settings, now time.Time) Card {
	sel := members[0]
	for _, x := range members[1:] {
		if newer(x.Entry.FetchedAt, sel.Entry.FetchedAt) {
			sel = x
		}
	}
	e := sel.Entry
	c := Card{Key: key, Title: e.Account.Email, Plan: e.Account.Plan, FetchedAt: e.FetchedAt, RawFallback: e.RawFallback}
	if c.Title == "" {
		c.Title, c.Unidentified = sel.Instance.Name, true
	}
	for _, x := range members {
		c.Refreshing = c.Refreshing || x.Refreshing
		c.Sources = append(c.Sources, SourceView{InstanceID: x.Instance.ID, Name: x.Instance.Name, Dir: paths.Display(x.Instance.Dir)})
	}
	sort.Slice(c.Sources, func(i, j int) bool { return c.Sources[i].Name < c.Sources[j].Name })
	if e.LastError != nil && newer(e.LastErrorAt, e.FetchedAt) {
		c.Error, c.ErrorKind = e.LastError.Msg, string(e.LastError.Kind)
	}
	if e.FetchedAt != nil && sel.Interval > 0 {
		limit := max(3*sel.Interval, time.Hour)
		c.Stale = now.Sub(*e.FetchedAt) > limit
	}

	wins := slices.Clone(e.Windows)
	sort.SliceStable(wins, func(i, j int) bool { return wins[i].Order < wins[j].Order })
	idx := map[string]int{}
	for _, w := range wins {
		v := windowView(w, e.FetchedAt, set, now)
		i, ok := idx[w.Group]
		if !ok {
			i = len(c.Groups)
			idx[w.Group] = i
			c.Groups = append(c.Groups, GroupView{Name: w.Group})
		}
		c.Groups[i].Windows = append(c.Groups[i].Windows, v)
	}
	return c
}

// Tightest 返回每张有数据的卡片中最紧张的指标，按紧张程度降序。
func Tightest(b Board, set store.Settings) []TrayLine {
	var out []TrayLine
	for _, s := range b.Sections {
		for _, c := range s.Cards {
			var best *WindowView
			bestSev := 0.0
			for gi := range c.Groups {
				for wi := range c.Groups[gi].Windows {
					w := &c.Groups[gi].Windows[wi]
					if sev, ok := severity(*w, set); ok && (best == nil || sev > bestSev) {
						best, bestSev = w, sev
					}
				}
			}
			if c.ErrorKind == "not_logged_in" {
				// 未登录时已暂停自动刷新，旧数据不再更新：托盘直接提示需要登录
				out = append(out, TrayLine{Text: fmt.Sprintf("%s · %s · 需要登录", s.ProviderName, c.Title), Level: "warn", used: 100})
				continue
			}
			if best == nil {
				continue
			}
			out = append(out, TrayLine{
				Text:  fmt.Sprintf("%s · %s · %s", s.ProviderName, c.Title, summary(*best)),
				Level: best.Level, used: bestSev,
			})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].used > out[j].used })
	return out
}
