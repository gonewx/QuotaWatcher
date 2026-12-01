// Package provider 定义各提供商的 CLI 命令、账号读取与输出解析。
package provider

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"

	"quotawatcher/internal/model"
)

// Provider 描述一个通过官方 CLI 查询订阅配额的提供商。
type Provider interface {
	ID() string
	Name() string
	ShortName() string // 未识别账号卡片标题的前缀，如 "Claude"
	Code() string      // 两字母简称：GE / CL / CO / CB，悬浮窗据此选图标
	BinaryName() string
	DefaultDirs() []string
	ValidateDir(dir string) error
	ReadAccount(dir string) (model.Account, error)
	// Command 返回运行参数（不含可执行文件）与完整环境（基于 baseEnv）。
	Command(dir string, baseEnv []string) (args, env []string)
	Parse(stdout []byte, fetchedAt time.Time) (model.ParseResult, error)
}

// Session 是会话式提供商（如 codex app-server）：stdin 需保持打开，
// 写入请求后等待所需响应，Done 为真即可结束进程。
type Session interface {
	Stdin() []byte
	Done(stdout []byte) bool
}

// LoginPrompter 由可能在未登录时进入交互式登录（打开浏览器、等待回调）的提供商实现。
// LoginRequired 依据目前已收到的 stderr 判断 CLI 是否在等待登录；为真时运行器立即结束进程。
type LoginPrompter interface {
	LoginRequired(stderr []byte) bool
}

// ErrNotLoggedIn 表示 CLI 未登录或不处于订阅模式。
var ErrNotLoggedIn = errors.New("未登录或非订阅模式")

var all = []Provider{Agy{}, Claude{}, Codex{}, Colab{}}

// All 返回全部提供商，顺序即看板分区顺序。
func All() []Provider { return all }

// Get 按 ID 查找提供商。
func Get(id string) (Provider, bool) {
	for _, p := range all {
		if p.ID() == id {
			return p, true
		}
	}
	return nil, false
}

func home() string { h, _ := os.UserHomeDir(); return h }

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

func isDir(p string) bool { fi, err := os.Stat(p); return err == nil && fi.IsDir() }

// sameDir 比较两个路径解析软链接后是否相同。
func sameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	if err1 != nil || err2 != nil {
		return filepath.Clean(a) == filepath.Clean(b)
	}
	return ra == rb
}

// withoutEnv 返回去掉指定键的环境副本。
func withoutEnv(env []string, key string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if !strings.HasPrefix(kv, key+"=") {
			out = append(out, kv)
		}
	}
	return out
}

func truncate(s string, n int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > n {
		return string(r[:n]) + "…"
	}
	return string(r)
}
