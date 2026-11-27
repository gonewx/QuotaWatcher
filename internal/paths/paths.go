// Package paths 定义 QuotaWatcher 的数据目录、配置文件与实例 ID 规则。
package paths

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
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

// Display 返回用于界面显示的路径：用户主目录显示为 ~（分享截图时不暴露用户名，也更短）。
func Display(p string) string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if rel, err := filepath.Rel(home, p); err == nil && rel != "." && !strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel) {
		return filepath.Join("~", rel)
	}
	return p
}
