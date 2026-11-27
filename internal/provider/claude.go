package provider

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
	_ "time/tzdata" // Windows 等无系统时区库的平台也能解析 "(America/Los_Angeles)"

	"quotawatcher/internal/model"
)

// Claude 是 Claude Code 提供商：运行 `claude -p /usage` 并解析其文本输出。
type Claude struct{}

func (Claude) ID() string         { return "claude-code" }
func (Claude) Name() string       { return "Claude Code" }
func (Claude) ShortName() string  { return "Claude" }
func (Claude) Code() string       { return "CL" }
func (Claude) BinaryName() string { return "claude" }

func claudeDefaultDir() string { return filepath.Join(home(), ".claude") }

func (Claude) DefaultDirs() []string {
	var out []string
	def := claudeDefaultDir()
	if isDir(def) {
		out = append(out, def)
	}
	if env := os.Getenv("CLAUDE_CONFIG_DIR"); env != "" && isDir(env) && !sameDir(env, def) {
		out = append(out, env)
	}
	return out
}

func (Claude) ValidateDir(dir string) error {
	if !isDir(dir) {
		return fmt.Errorf("目录不存在：%s", dir)
	}
	if !exists(filepath.Join(dir, "settings.json")) && !exists(filepath.Join(dir, ".claude.json")) && !exists(filepath.Join(dir, ".credentials.json")) {
		return errors.New("不是 Claude Code 配置目录（缺少 settings.json / .claude.json / .credentials.json）")
	}
	// 只判断存在，不读取 .credentials.json 内容
	if exists(filepath.Join(dir, "projects")) || exists(filepath.Join(dir, ".claude.json")) || exists(filepath.Join(dir, ".credentials.json")) {
		return nil
	}
	return errors.New("不是 Claude Code 配置目录（缺少 projects/、.claude.json 或 .credentials.json）")
}

// accountFile 返回账号文件：默认目录的在 ~/.claude.json，其余在目录内。
func (Claude) accountFile(dir string) string {
	if sameDir(dir, claudeDefaultDir()) {
		return filepath.Join(home(), ".claude.json")
	}
	return filepath.Join(dir, ".claude.json")
}

func (c Claude) ReadAccount(dir string) (model.Account, error) {
	b, err := os.ReadFile(c.accountFile(dir))
	if err != nil {
		if os.IsNotExist(err) {
			return model.Account{}, nil
		}
		return model.Account{}, err
	}
	var f struct {
		OAuthAccount *struct {
			AccountUUID      string `json:"accountUuid"`
			OrganizationUUID string `json:"organizationUuid"`
			EmailAddress     string `json:"emailAddress"`
			PlanDisplayName  string `json:"planDisplayName"`
		} `json:"oauthAccount"`
	}
	if err := json.Unmarshal(b, &f); err != nil {
		return model.Account{}, fmt.Errorf("无法解析账号文件：%w", err)
	}
	a := f.OAuthAccount
	if a == nil || a.AccountUUID == "" {
		return model.Account{}, nil
	}
	return model.Account{Key: a.AccountUUID + ":" + a.OrganizationUUID, Email: a.EmailAddress, Plan: a.PlanDisplayName}, nil
}

func (Claude) Command(dir string, baseEnv []string) (args, env []string) {
	args = []string{"-p", "/usage", "--output-format", "json", "--no-session-persistence", "--strict-mcp-config"}
	env = withoutEnv(baseEnv, "CLAUDE_CONFIG_DIR")
	// 默认目录不能显式设置 CLAUDE_CONFIG_DIR，否则 Claude 改读并新建 ~/.claude/.claude.json
	if !sameDir(dir, claudeDefaultDir()) {
		env = append(env, "CLAUDE_CONFIG_DIR="+dir)
	}
	return args, env
}

var (
	claudeLineRe  = regexp.MustCompile(`^([^:]+): (\d+(?:\.\d+)?)% used(.*)$`)
	claudeResetRe = regexp.MustCompile(`resets (.+?) \(([^)]+)\)`)
	claudeWeekRe = regexp.MustCompile(`^Current week \((.+)\)$`)
	slugRe       = regexp.MustCompile(`[^a-z0-9]+`)
)

func (Claude) Parse(stdout []byte, fetchedAt time.Time) (model.ParseResult, error) {
	var out struct {
		IsError bool   `json:"is_error"`
		Result  string `json:"result"`
	}
	if err := json.Unmarshal(stdout, &out); err != nil {
		return model.ParseResult{}, fmt.Errorf("无法解析 CLI 输出：%w", err)
	}
	if out.IsError {
		return model.ParseResult{}, fmt.Errorf("CLI 返回错误：%s", truncate(out.Result, 300))
	}
	var res model.ParseResult
	others := 0
	for _, line := range strings.Split(out.Result, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "What's contributing") {
			break
		}
		m := claudeLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		pct, _ := strconv.ParseFloat(m[2], 64)
		w := model.QuotaWindow{Group: "Claude", UsedPercent: pct, Hint: line}
		switch label := m[1]; {
		case label == "Current session":
			w.Key, w.Label, w.Order, w.Kind = "session", "当前会话（5 小时）", 0, "5h"
		case label == "Current week (all models)":
			w.Key, w.Label, w.Order, w.Kind = "week_all", "本周 · 全部模型", 10, "week"
		case claudeWeekRe.MatchString(label):
			name := claudeWeekRe.FindStringSubmatch(label)[1]
			w.Key, w.Label, w.Order, w.Kind = "week_"+slug(name), "本周 · "+name, 20+others, "week"
			others++
		default:
			w.Key, w.Label, w.Order = slug(label), label, 20+others
			others++
		}
		// 重置部分单独提取：格式变化时只丢失重置时间，不丢百分比
		if r := claudeResetRe.FindStringSubmatch(m[3]); r != nil {
			w.ResetsAt = parseClaudeReset(r[1], r[2], fetchedAt)
		}
		res.Windows = append(res.Windows, w)
	}
	if len(res.Windows) == 0 {
		if strings.Contains(out.Result, "Estimated cost:") {
			return model.ParseResult{}, ErrNotLoggedIn
		}
		var keep []string
		for _, l := range strings.Split(out.Result, "\n") {
			if l = strings.TrimSpace(l); l != "" && len(keep) < 5 {
				keep = append(keep, l)
			}
		}
		res.RawFallback = strings.Join(keep, "\n")
	}
	return res, nil
}

func slug(s string) string { return strings.Trim(slugRe.ReplaceAllString(strings.ToLower(s), "_"), "_") }

// parseClaudeReset 解析 "Nov 26, 8pm" / "Nov 26, 6:39pm"，年份取离抓取时间最近的未来。
func parseClaudeReset(s, tz string, fetchedAt time.Time) *time.Time {
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return nil
	}
	year := fetchedAt.In(loc).Year()
	for _, layout := range []string{"Jan 2, 3pm 2006", "Jan 2, 3:04pm 2006"} {
		t, err := time.ParseInLocation(layout, s+" "+strconv.Itoa(year), loc)
		if err != nil {
			continue
		}
		if t.Before(fetchedAt.Add(-24 * time.Hour)) {
			t = t.AddDate(1, 0, 0)
		}
		return &t
	}
	return nil
}
