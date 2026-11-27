package main

import (
	"context"
	"log"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"

	"quotawatcher/internal/provider"
)

func main() {
	preferXWayland() // 必须在 GTK 初始化之前
	if !mygo.App.RequestSingleInstanceLock() {
		return // 已有实例在运行，它会显示自己的窗口
	}
	// 自动更新：启动 10 秒后及每天在后台检查，发现新版本时弹出更新窗口
	mygo.Use(updater.Plugin)
	if v := mygo.App.Version(); v != "" {
		provider.ClientVersion = v
	}
	a, err := newApp()
	if err != nil {
		log.Fatal(err)
	}
	mygo.Bind(&Service{a: a})

	var win *mygo.Window
	var quitting, trayOK atomic.Bool
	show := func() {
		if win != nil {
			win.Show()
			win.Focus()
		}
	}
	mygo.App.OnSecondInstance(func([]string, string) { show() })
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) { quitting.Store(true) })
	mygo.App.OnWindowAllClosed(func() {
		if !a.store.Settings().KeepInTray || !trayOK.Load() {
			mygo.App.Quit()
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	mygo.App.WhenReady(func() {
		if err := mygo.App.Dock.SetIcon(appIcon); err != nil {
			log.Printf("设置窗口图标失败：%v", err)
		}
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:           "QuotaWatcher",
			Width:           1000,
			Height:          700,
			MinWidth:        560,
			MinHeight:       420,
			BackgroundColor: "light-dark(#f6f7f9, #0f1115)", // 与 src/style.css 的 --bg 一致
			StateKey:        "main",
			URL:             "/",
		})
		a.ui.main.Store(win)
		a.createWidget(&quitting)
		// 驻留托盘：关闭窗口时隐藏而不是退出
		win.OnClose(func(e *mygo.CloseEvent) {
			// 托盘不可用时不隐藏，否则窗口关闭后应用就没有可见入口了
			if quitting.Load() {
				return
			}
			if trayOK.Load() && a.store.Settings().KeepInTray {
				e.PreventDefault()
				win.Hide()
				return
			}
			// 不驻留托盘：看板关闭即退出。悬浮窗被隐藏而非关闭，
			// 不会触发 OnWindowAllClosed，所以这里要主动退出
			e.PreventDefault()
			go mygo.App.Quit()
		})
		if err := setupTray(a, show); err != nil {
			log.Printf("托盘不可用：%v", err)
		} else {
			trayOK.Store(true)
		}
		a.start(ctx)
	})
	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
