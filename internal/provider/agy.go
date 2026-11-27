package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"quotawatcher/internal/model"
	"quotawatcher/internal/paths"
)

// Agy 是 Antigravity CLI 提供商：运行 `agy -p /quota` 并解析其 JSON 输出。
// agy 的登录不随目录隔离，因此只支持默认目录。
type Agy struct{}

func (Agy) ID() string         { return "antigravity-cli" }
func (Agy) Name() string       { return "Antigravity CLI" }
func (Agy) ShortName() string  { return "Antigravity" }
func (Agy) Code() string       { return "GE" }
func (Agy) BinaryName() string { return "agy" }

func agyDefaultDir() string { return filepath.Join(home(), ".gemini", "antigravity-cli") }

func (Agy) DefaultDirs() []string {
	if d := agyDefaultDir(); isDir(d) {
		return []string{d}
	}
	return nil
}

func (Agy) ValidateDir(dir string) error {
	if !isDir(dir) {
		return fmt.Errorf("目录不存在：%s", dir)
	}
	if !sameDir(dir, agyDefaultDir()) {
		return errors.New("Antigravity CLI 的登录与目录无关，只支持默认位置 ~/.gemini/antigravity-cli")
	}
	return nil
}

// agyLogPath 是应用运行 agy 时指定的日志文件（agy 每次运行会覆盖它）。
func agyLogPath() string { return filepath.Join(paths.WorkDir(), "agy.log") }

var agyAuthRe = regexp.MustCompile(`OAuth: authenticated successfully as (\S+@\S+)`)

// ReadAccount 从 agy 自己的运行日志中取本次实际认证成功的账号。
// 不使用 ~/.gemini/google_accounts.json：其中的 active 可能是已退出的账号。
// 优先读应用自己指定的日志，没有时退回 agy 最近一次运行的 cli.log。
func (Agy) ReadAccount(dir string) (model.Account, error) {
	for _, f := range []string{agyLogPath(), filepath.Join(dir, "cli.log")} {
		b, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		if m := agyAuthRe.FindAllSubmatch(b, -1); len(m) > 0 {
			email := string(m[len(m)-1][1])
			return model.Account{Key: email, Email: email}, nil
		}
	}
	return model.Account{}, nil
}

func (Agy) Command(dir string, baseEnv []string) (args, env []string) {
	return []string{"-p", "/quota", "--output-format", "json", "--log-file", agyLogPath()}, append([]string(nil), baseEnv...)
}

var agyWindowLabels = map[string]struct {
	label string
	order int
	kind  string
}{"5h": {"5 小时", 0, "5h"}, "weekly": {"每周", 1, "week"}}

func (Agy) Parse(stdout []byte, fetchedAt time.Time) (model.ParseResult, error) {
	var out struct {
		Status   string `json:"status"`
		Response string `json:"response"`
		Command  struct {
			Data struct {
				Groups []struct {
					Name    string `json:"name"`
					Buckets []struct {
						ID                string   `json:"id"`
						Name              string   `json:"name"`
						Description       string   `json:"description"`
						Window            string   `json:"window"`
						RemainingFraction *float64 `json:"remaining_fraction"`
						ResetTime         string   `json:"reset_time"`
					} `json:"buckets"`
				} `json:"groups"`
			} `json:"data"`
		} `json:"command"`
	}
	if err := json.Unmarshal(stdout, &out); err != nil {
		return model.ParseResult{}, fmt.Errorf("无法解析 CLI 输出：%w", err)
	}
	if out.Status != "SUCCESS" {
		return model.ParseResult{}, fmt.Errorf("CLI 返回错误：%s", truncate(out.Response, 300))
	}
	var res model.ParseResult
	for gi, g := range out.Command.Data.Groups {
		for bi, b := range g.Buckets {
			if b.RemainingFraction == nil {
				continue
			}
			lbl, ok := agyWindowLabels[b.Window]
			if !ok {
				lbl.label, lbl.order = b.Name, 2
			}
			w := model.QuotaWindow{
				Key: b.ID, Group: g.Name, Label: lbl.label, Kind: lbl.kind, Hint: b.Description,
				UsedPercent: (1 - *b.RemainingFraction) * 100,
				Order:       gi*100 + lbl.order*10 + bi,
			}
			if t, err := time.Parse(time.RFC3339, b.ResetTime); err == nil && t.Unix() > 0 {
				w.ResetsAt = &t
			}
			res.Windows = append(res.Windows, w)
		}
	}
	if len(res.Windows) == 0 {
		res.RawFallback = truncate(out.Response, 500)
	}
	return res, nil
}
