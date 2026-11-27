package main

import "os"

// preferXWayland 在 GNOME Wayland 会话中让应用改走 XWayland（GDK_BACKEND=x11）。
// GNOME 原生 Wayland 不允许应用置顶窗口、也不允许窗口不进 Dock；XWayland 下
// GNOME 遵守 X11 的置顶（_NET_WM_STATE_ABOVE）与不进任务栏（SKIP_TASKBAR），
// 悬浮窗因此自动置顶且不在 Dock 中计数。100% 缩放下不会发糊；分数缩放发糊时
// 可设 QUOTAWATCHER_NATIVE_WAYLAND=1 回到原生 Wayland（届时右键 → 置顶）。
func preferXWayland() {
	if isGnomeWayland() && os.Getenv("GDK_BACKEND") == "" && os.Getenv("QUOTAWATCHER_NATIVE_WAYLAND") != "1" {
		os.Setenv("GDK_BACKEND", "x11")
	}
}
