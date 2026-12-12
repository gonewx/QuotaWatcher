package main

import (
	"errors"
	"testing"
)

func TestApplyLoginItem(t *testing.T) {
	for _, c := range []struct {
		name              string
		dev, want, actual bool
		calls             int
		fails             bool
	}{
		{"正式版开启", false, true, false, 1, false},
		{"正式版关闭", false, false, true, 1, false},
		{"正式版未变", false, true, true, 0, false},
		{"开发版不注册", true, true, false, 0, true},
		{"开发版保存其他设置", true, false, false, 0, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			calls := 0
			err := applyLoginItem(c.dev, c.want, c.actual, func(v bool) error {
				calls++
				if v != c.want {
					t.Errorf("set(%v)，应为 %v", v, c.want)
				}
				return nil
			})
			if calls != c.calls || (err != nil) != c.fails {
				t.Errorf("calls=%d err=%v", calls, err)
			}
		})
	}
	if err := applyLoginItem(false, true, false, func(bool) error { return errors.New("x") }); err == nil {
		t.Error("注册失败应返回错误")
	}
}
