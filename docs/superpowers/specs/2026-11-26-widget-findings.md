# 悬浮窗实测结论（Task 1，GNOME Wayland，2026-11-26）

- 无边框 + 透明 + 不进任务栏的窗口正常显示；`--app-region: drag` 可拖动。
- 拖动区内 `dblclick`、`contextmenu` 均能到达页面（DisableMaximize 下双击不会最大化）。
- 本机 GNOME 的 `activate-window-menu`（Alt+空格）与 `always-on-top` 快捷键均未绑定 → 不能依赖快捷键。
- **右键调用 GTK `gdk_window_show_window_menu`（Wayland `xdg_toplevel.show_window_menu`）可弹出 GNOME 系统窗口菜单，其中"置顶"有效**（用户确认）。实现：用 mygo `Window.NativeHandle()` 取 GtkWindow*，在主线程通过 purego 调 GTK3：构造 `GDK_BUTTON_PRESS` 事件（window、x/y、button=3、device=默认 seat 指针），GTK 使用该指针最近一次按下的 serial。
- `Window.IsAlwaysOnTop()` 在用户置顶后仍为 false（GNOME 不回报该状态）→ 提示无法自动消失，只能 ✕ 关闭。

## Rulings
- 右键 = 系统窗口菜单（Linux）；应用菜单移到悬停出现的 "⋯" 按钮；双击打开看板。
- 提示文案改为"📌 右键 → 置顶，让小窗保持在最上层"；不做置顶快捷键配置（Task 3b 取消，用户可再提）。
- 非 Linux 平台右键仍弹应用菜单（那里程序可直接 AlwaysOnTop）。

## 追加实测：XWayland（2026-11-26，用户确认）
- GNOME Wayland 下 Dock 把悬浮窗计为第二个窗口（原生 Wayland 无法跳过任务栏）。
- 应用改走 XWayland（`GDK_BACKEND=x11`，仅 GNOME Wayland 会话）后：悬浮窗带 `_NET_WM_STATE_SKIP_TASKBAR` 与 `_NET_WM_STATE_ABOVE`，不进 Dock、自动置顶；100% 缩放下清晰度无变化。用户确认采用。
- 因此 GNOME 下不再需要"右键 → 置顶"提示；右键改为应用菜单。原生 Wayland 路径保留，`QUOTAWATCHER_NATIVE_WAYLAND=1` 可切回。
- 窗口默认图标：`App.Dock.SetIcon` 写入 `_NET_WM_ICON`，1024px 超出 X11 单请求上限会被 GTK 丢弃，改用 128px（`assets/window-icon.png`）。无 .desktop 的场景（AppImage、解压运行）Dock 也显示应用图标。
