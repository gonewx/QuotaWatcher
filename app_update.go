package main

import (
	"os"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/updater"
)

const releasesURL = "https://github.com/gonewx/QuotaWatcher/releases/latest"

// checkForUpdates 打开更新检查窗口。mygo 的更新器不支持 AppImage（只会提示一句含糊的英文），
// 因此 AppImage 运行时改为说明原因并提供下载页。
func checkForUpdates() {
	img := os.Getenv("APPIMAGE")
	if img == "" {
		updater.CheckForUpdates()
		return
	}
	go func() {
		r, err := mygo.Dialog.Message(mygo.MessageOptions{
			Type:    mygo.MessageInfo,
			Title:   "检查更新",
			Message: "AppImage 版不支持应用内自动更新",
			Detail: "当前版本：" + versionLabel() + "\n\n请到 GitHub Releases 下载最新的 AppImage，替换当前文件：\n" + img +
				"\n\n想要自动更新，可以改用一键安装脚本（装到 ~/.local）。",
			Buttons:      []string{"打开下载页", "关闭"},
			CancelButton: 1,
		})
		if err == nil && r.Button == 0 {
			_ = mygo.Shell.OpenExternal(releasesURL)
		}
	}()
}
