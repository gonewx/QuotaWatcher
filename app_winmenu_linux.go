//go:build linux

package main

import (
	"math"
	"os"
	"sync"
	"unsafe"

	"github.com/ebitengine/purego"
	"github.com/egoist/mygo"
)

// GTK3 函数（mygo 已在进程中加载 libgtk-3），用于请合成器弹出系统窗口菜单。
var gtkMenu struct {
	once            sync.Once
	ok              bool
	widgetGetWindow func(uintptr) uintptr
	windowDisplay   func(uintptr) uintptr
	defaultSeat     func(uintptr) uintptr
	seatPointer     func(uintptr) uintptr
	eventNew        func(int32) unsafe.Pointer
	eventSetDevice  func(unsafe.Pointer, uintptr)
	eventFree       func(unsafe.Pointer)
	objectRef       func(uintptr) uintptr
	showWindowMenu  func(uintptr, unsafe.Pointer) bool
}

func loadGtkMenu() bool {
	gtkMenu.once.Do(func() {
		lib, err := purego.Dlopen("libgtk-3.so.0", purego.RTLD_NOW|purego.RTLD_GLOBAL)
		if err != nil {
			return
		}
		g := &gtkMenu
		purego.RegisterLibFunc(&g.widgetGetWindow, lib, "gtk_widget_get_window")
		purego.RegisterLibFunc(&g.windowDisplay, lib, "gdk_window_get_display")
		purego.RegisterLibFunc(&g.defaultSeat, lib, "gdk_display_get_default_seat")
		purego.RegisterLibFunc(&g.seatPointer, lib, "gdk_seat_get_pointer")
		purego.RegisterLibFunc(&g.eventNew, lib, "gdk_event_new")
		purego.RegisterLibFunc(&g.eventSetDevice, lib, "gdk_event_set_device")
		purego.RegisterLibFunc(&g.eventFree, lib, "gdk_event_free")
		purego.RegisterLibFunc(&g.objectRef, lib, "g_object_ref")
		purego.RegisterLibFunc(&g.showWindowMenu, lib, "gdk_window_show_window_menu")
		g.ok = true
	})
	return gtkMenu.ok
}

// showSystemWindowMenu 请窗口管理器在 (x, y) 处弹出它自己的窗口菜单（含"置顶"）。
// Wayland 下即 xdg_toplevel.show_window_menu；GTK 使用该指针最近一次按下的 serial。
func showSystemWindowMenu(w *mygo.Window, x, y float64) bool {
	// 只在 Wayland 后端使用：X11 下 GTK 读取根坐标（我们未设置）会把菜单弹到左上角，
	// 而且 X11 下程序本可直接置顶，用应用菜单即可
	if os.Getenv("WAYLAND_DISPLAY") == "" || os.Getenv("GDK_BACKEND") == "x11" {
		return false
	}
	if w == nil || !loadGtkMenu() {
		return false
	}
	h := w.NativeHandle()
	if h == 0 {
		return false
	}
	result := make(chan bool, 1)
	mygo.RunOnMain(func() {
		g := &gtkMenu
		gdkWin := g.widgetGetWindow(h)
		if gdkWin == 0 {
			result <- false
			return
		}
		pointer := g.seatPointer(g.defaultSeat(g.windowDisplay(gdkWin)))
		ev := g.eventNew(4) // GDK_BUTTON_PRESS
		// GdkEventButton（64 位）：window@8、x@24、y@32、button@52
		base := ev // C 侧分配的内存
		*(*uintptr)(unsafe.Add(base, 8)) = g.objectRef(gdkWin) // gdk_event_free 会释放
		*(*uint64)(unsafe.Add(base, 24)) = math.Float64bits(x)
		*(*uint64)(unsafe.Add(base, 32)) = math.Float64bits(y)
		*(*uint32)(unsafe.Add(base, 52)) = 3
		g.eventSetDevice(ev, pointer)
		ok := g.showWindowMenu(gdkWin, ev)
		g.eventFree(ev)
		result <- ok
	})
	return <-result
}
