package main

import (
	"errors"

	"github.com/egoist/mygo"
)

var errDevLogin = errors.New("开发版不支持开机自启（脱离 mygo dev 后没有界面），请在正式版中设置；其他设置已保存")

// loginItemEnabled 返回系统中开机自启的实际状态。配置文件由开发版与正式版共用，
// 且自启项可能在应用外被删除，所以不能以配置中保存的值为准。
func loginItemEnabled() bool { return !mygo.IsDev() && mygo.App.OpenAtLogin() }

// applyLoginItem 让系统的开机自启与 want 一致。开发版从不注册：它的界面由
// mygo dev 提供，登录时单独启动只会显示 "No frontend"。
func applyLoginItem(dev, want, actual bool, set func(bool) error) error {
	if want == actual {
		return nil
	}
	if dev {
		return errDevLogin
	}
	if err := set(want); err != nil {
		return errors.New("设置开机自启失败：" + err.Error())
	}
	return nil
}
