//go:build !linux

package main

import "github.com/egoist/mygo"

// 其他平台程序可直接置顶，右键使用应用菜单。
func showSystemWindowMenu(*mygo.Window, float64, float64) bool { return false }
