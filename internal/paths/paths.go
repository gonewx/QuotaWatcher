// Package paths 定义 QuotaWatcher 的数据目录、配置文件与实例 ID 规则。
package paths

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
)

// DataDir 返回应用数据目录（结果缓存、CLI 工作目录）。
func DataDir() string {
	home, _ := os.UserHomeDir()
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "QuotaWatcher")
	case "windows":
		if d := os.Getenv("LOCALAPPDATA"); d != "" {
			return filepath.Join(d, "QuotaWatcher")
		}
		return filepath.Join(home, "AppData", "Local", "QuotaWatcher")
	default:
		if d := os.Getenv("XDG_DATA_HOME"); d != "" {
			return filepath.Join(d, "quotawatcher")
		}
		return filepath.Join(home, ".local", "share", "quotawatcher")
	}
}

// ConfigFile 返回 config.json 的路径。
func ConfigFile() string {
	d, err := os.UserConfigDir()
	if err != nil {
		home, _ := os.UserHomeDir()
		d = filepath.Join(home, ".config")
	}
	return filepath.Join(d, "quotawatcher", "config.json")
}

// StatePath 返回实例结果缓存文件路径。
func StatePath(id string) string { return filepath.Join(DataDir(), "state", id+".json") }

// WorkDir 返回运行官方 CLI 时使用的专用工作目录。
func WorkDir() string { return filepath.Join(DataDir(), "workdir") }

// InstanceID 由提供商与目录真实路径（解析软链接后）得出稳定 ID。
func InstanceID(provider, dir string) (id, realDir string, err error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", "", err
	}
	realDir, err = filepath.EvalSymlinks(abs)
	if err != nil {
		return "", "", fmt.Errorf("目录不存在或无法访问：%s", dir)
	}
	sum := sha256.Sum256([]byte(realDir))
	return provider + "-" + hex.EncodeToString(sum[:])[:12], realDir, nil
}

// Display 返回用于界面显示的路径：用户主目录显示为 ~（Windows 为 %USERPROFILE%），
// 更简短，分享截图时也不暴露用户名。Windows 上的写法可直接粘贴到资源管理器地址栏。
func Display(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	return displayFor(runtime.GOOS, home, p)
}

func displayFor(goos, home, p string) string {
	if goos == "windows" {
		h := strings.TrimRight(strings.ReplaceAll(home, "/", `\`), `\`)
		q := strings.ReplaceAll(p, "/", `\`)
		switch {
		case strings.EqualFold(q, h):
			return "%USERPROFILE%"
		case len(q) > len(h) && strings.EqualFold(q[:len(h)], h) && q[len(h)] == '\\':
			return "%USERPROFILE%" + q[len(h):]
		}
		return p
	}
	h := strings.TrimRight(home, "/")
	switch {
	case p == h:
		return "~"
	case strings.HasPrefix(p, h+"/"):
		return "~" + p[len(h):]
	}
	return p
}

// Expand 展开用户输入的目录：~、~/…、$VAR、${VAR}，Windows 上还有 %VAR%（不区分大小写）。
func Expand(in string) string {
	home, _ := os.UserHomeDir()
	return expandFor(runtime.GOOS, home, in, os.Getenv)
}

var winVarRe = regexp.MustCompile(`%([A-Za-z0-9_()]+)%`)

func expandFor(goos, home, in string, getenv func(string) string) string {
	s := strings.TrimSpace(in)
	sep := "/"
	if goos == "windows" {
		sep = `\`
	}
	switch {
	case s == "~":
		s = home
	case strings.HasPrefix(s, "~/") || (goos == "windows" && strings.HasPrefix(s, `~\`)):
		s = strings.TrimRight(home, `/\`) + sep + s[2:]
	}
	if goos == "windows" {
		s = winVarRe.ReplaceAllStringFunc(s, func(m string) string {
			name := m[1 : len(m)-1]
			if v := getenv(name); v != "" {
				return v
			}
			if v := getenv(strings.ToUpper(name)); v != "" {
				return v
			}
			return m
		})
	}
	return os.Expand(s, func(name string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return "$" + name // 未定义的变量原样保留
	})
}
