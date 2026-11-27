package main

import (
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"

	"github.com/egoist/mygo"

	"quotawatcher/internal/board"
	"quotawatcher/internal/store"
	"quotawatcher/internal/widget"
)

// WidgetChanged 在悬浮窗数据变化时广播。
var WidgetChanged = mygo.NewEvent[widget.Data]("widgetChanged")

// isGnomeWayland：GNOME Wayland 会话。
func isGnomeWayland() bool {
	return os.Getenv("XDG_SESSION_TYPE") == "wayland" &&
		strings.Contains(strings.ToUpper(os.Getenv("XDG_CURRENT_DESKTOP")), "GNOME")
}

// needsManualPin：原生 Wayland 下运行于 GNOME，应用无法自行置顶，需要用户右键 → 置顶。
func needsManualPin() bool { return isGnomeWayland() && os.Getenv("GDK_BACKEND") != "x11" }

// widgetUI 管理悬浮窗窗口与看板窗口的引用。
type widgetUI struct {
	win  atomic.Pointer[mygo.Window]
	main atomic.Pointer[mygo.Window]
}

func (a *app) widgetData(b board.Board) widget.Data {
	set := a.store.Settings()
	return widget.Data{Rows: widget.Rows(b, set.WidgetPins), ShowHint: needsManualPin() && !set.WidgetHintDismissed, Opacity: set.WidgetOpacity}
}

// createWidget 创建悬浮窗（隐藏或显示取决于设置）。
func (a *app) createWidget(quitting *atomic.Bool) {
	set := a.store.Settings()
	// 首次打开放在主屏可用区域（不含菜单栏、Dock、任务栏）的右上角；
	// 之后 StateKey 记住的位置优先，X/Y 不再生效
	wa := mygo.Screen.PrimaryDisplay().WorkArea
	const margin, estWidth = 16, 300
	x, y := wa.X+wa.Width-estWidth-margin, wa.Y+margin
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "QuotaWatcher 小窗", URL: "/widget.html", X: x, Y: y,
		Width: 260, Height: 90, MaxWidth: 360, FitContent: true,
		// DisableShadow：去掉系统给窗口画的直角边框与阴影（Windows DWM、GTK），只保留卡片自己的圆角
		Frameless: true, Transparent: true, SkipTaskbar: true, DisableShadow: true,
		DisableResize: true, DisableMaximize: true, DisableMinimize: true,
		AlwaysOnTop: !needsManualPin(),
		StateKey:    "widget",
		Hidden:      !set.WidgetEnabled,
	})
	w.OnClose(func(e *mygo.CloseEvent) {
		if quitting.Load() {
			return
		}
		e.PreventDefault()
		_ = a.setWidgetVisible(false)
	})
	a.ui.win.Store(w)
}

func (a *app) setWidgetVisible(visible bool) error {
	if err := a.updateSettings(func(s *store.Settings) { s.WidgetEnabled = visible }); err != nil {
		return err
	}
	if w := a.ui.win.Load(); w != nil {
		if visible {
			w.Show()
		} else {
			w.Hide()
		}
	}
	return nil
}

func (a *app) updateSettings(fn func(*store.Settings)) error {
	set := a.store.Settings()
	fn(&set)
	if err := a.store.SaveSettings(set); err != nil {
		return err
	}
	a.scheduleRebuild()
	return nil
}

func (a *app) showDashboard() {
	if w := a.ui.main.Load(); w != nil {
		w.Show()
		w.Focus()
	}
}

// widgetAppMenu 是悬浮窗 "⋯" 按钮（及非 Linux 右键）的应用菜单。
func (a *app) widgetAppMenu() *mygo.Menu {
	cur := a.store.Settings().WidgetOpacity
	var opacity []*mygo.MenuItem
	for _, v := range []int{40, 60, 80, 100} {
		v := v
		opacity = append(opacity, &mygo.MenuItem{Label: fmt.Sprintf("%d%%", v), Type: mygo.MenuItemRadio, Checked: v == cur,
			Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.updateSettings(func(s *store.Settings) { s.WidgetOpacity = v }) }})
	}
	items := []*mygo.MenuItem{
		{Label: "打开看板", Click: func(*mygo.MenuItem, *mygo.Window) { a.showDashboard() }},
		{Label: "立即刷新", Click: func(*mygo.MenuItem, *mygo.Window) { a.sched.RefreshNow() }},
		{Label: "不透明度", Submenu: opacity},
	}
	if needsManualPin() {
		items = append(items, &mygo.MenuItem{Label: "如何置顶", Click: func(*mygo.MenuItem, *mygo.Window) {
			_ = a.updateSettings(func(s *store.Settings) { s.WidgetHintDismissed = false })
		}})
	}
	items = append(items, mygo.Separator(), &mygo.MenuItem{Label: "隐藏悬浮窗", Click: func(*mygo.MenuItem, *mygo.Window) { _ = a.setWidgetVisible(false) }})
	return mygo.NewMenu(items)
}

// ---- 绑定 ----

// Widget 返回悬浮窗数据。
func (s *Service) Widget() widget.Data { return s.a.widgetData(s.a.buildBoard()) }

// SetWidgetPin 在看板中打开/关闭某窗口在悬浮窗的显示。
func (s *Service) SetWidgetPin(rowKey, windowKey string, on bool) error {
	b := s.a.buildBoard()
	return s.a.updateSettings(func(set *store.Settings) {
		set.WidgetPins = widget.TogglePin(set.WidgetPins, b, rowKey, windowKey, on)
	})
}

// ResetWidgetRow 让某行恢复默认显示。
func (s *Service) ResetWidgetRow(rowKey string) error {
	return s.a.updateSettings(func(set *store.Settings) { delete(set.WidgetPins, rowKey) })
}

// DismissWidgetHint 关闭置顶提示。
func (s *Service) DismissWidgetHint() error {
	return s.a.updateSettings(func(set *store.Settings) { set.WidgetHintDismissed = true })
}

// WidgetContextMenu 处理悬浮窗右键：Linux 弹出系统窗口菜单（含"置顶"），否则弹应用菜单。
func (s *Service) WidgetContextMenu(ctx context.Context, x, y float64) {
	w := mygo.CallerWindow(ctx)
	if showSystemWindowMenu(w, x, y) {
		return
	}
	s.a.widgetAppMenu().Popup(w)
}

// ShowWidgetMenu 弹出悬浮窗应用菜单（"⋯" 按钮）。
func (s *Service) ShowWidgetMenu(ctx context.Context) { s.a.widgetAppMenu().Popup(mygo.CallerWindow(ctx)) }

// OpenDashboard 显示看板窗口。
func (s *Service) OpenDashboard() { s.a.showDashboard() }

// SetWidgetVisible 显示或隐藏悬浮窗。
func (s *Service) SetWidgetVisible(visible bool) error { return s.a.setWidgetVisible(visible) }

// SetResetDisplay 设置看板重置时间的显示方式。
func (s *Service) SetResetDisplay(mode string) error {
	return s.a.updateSettings(func(set *store.Settings) { set.ResetDisplay = mode })
}

// SetWidgetOpacity 设置悬浮窗不透明度（40–100）。
func (s *Service) SetWidgetOpacity(v int) error {
	return s.a.updateSettings(func(set *store.Settings) { set.WidgetOpacity = v })
}

// IsGnomeWayland 告诉前端是否需要显示"右键 → 置顶"相关说明。
func (s *Service) IsGnomeWayland() bool { return needsManualPin() }
