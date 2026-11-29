package main

import (
	_ "embed"

	"github.com/egoist/mygo"

	"github.com/egoist/mygo/plugins/updater"

	"quotawatcher/internal/board"
)

//go:embed resources/tray.png
var trayIcon []byte

// appIcon 作为窗口默认图标（X11/XWayland 写入 _NET_WM_ICON）：没有安装 .desktop
// 的场景（开发模式、AppImage 未集成）下 Dock 也能显示应用图标。
//
//go:embed assets/window-icon.png
var appIcon []byte // 128px：X11 单次请求放不下 1024px 的图标数据

// setupTray 创建托盘：打开看板、立即刷新、各账号最紧张窗口摘要、退出。
func setupTray(a *app, show func()) error {
	// 黑色 + 透明的模板图标：macOS 按菜单栏着色，Windows 深色任务栏与 Linux 深色主题下显示为白色
	tray, err := mygo.NewTray(mygo.TrayOptions{ID: "quotawatcher", Icon: trayIcon, IconIsTemplate: true, ToolTip: "QuotaWatcher"})
	if err != nil {
		return err
	}
	tray.OnClick(show)
	render := func(b board.Board) {
		items := []*mygo.MenuItem{
			{Label: "打开看板", Click: func(*mygo.MenuItem, *mygo.Window) { show() }},
			{Label: "立即刷新", Click: func(*mygo.MenuItem, *mygo.Window) { a.sched.RefreshNow() }},
			{Label: "检查更新…（当前 " + versionLabel() + "）", Click: func(*mygo.MenuItem, *mygo.Window) { updater.CheckForUpdates() }},
			{Label: "显示悬浮窗", Type: mygo.MenuItemCheckbox, Checked: a.store.Settings().WidgetEnabled,
				Click: func(it *mygo.MenuItem, _ *mygo.Window) { _ = a.setWidgetVisible(!a.store.Settings().WidgetEnabled) }},
			mygo.Separator(),
		}
		lines := board.Tightest(b, a.store.Settings())
		if len(lines) == 0 {
			items = append(items, &mygo.MenuItem{Label: "暂无数据", Disabled: true})
		}
		for _, l := range lines {
			items = append(items, &mygo.MenuItem{Label: levelMark(l.Level) + " " + l.Text, Disabled: true})
		}
		items = append(items, mygo.Separator(), &mygo.MenuItem{Label: "退出", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }})
		tray.SetMenu(mygo.NewMenu(items))
		tip := "QuotaWatcher"
		if len(lines) > 0 {
			tip = lines[0].Text
		}
		tray.SetToolTip(tip)
	}
	render(a.buildBoard())
	a.onBoard(render)
	return nil
}

func levelMark(level string) string {
	switch level {
	case "crit":
		return "🔴"
	case "warn":
		return "🟡"
	}
	return "🟢"
}
