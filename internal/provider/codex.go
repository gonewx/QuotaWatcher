package provider

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"quotawatcher/internal/model"
)

// Codex 是 Codex CLI 提供商：通过官方 `codex app-server`（JSON-RPC over stdio）读取限额与账号。
type Codex struct{}

func (Codex) ID() string         { return "codex-cli" }
func (Codex) Name() string       { return "Codex CLI" }
func (Codex) ShortName() string  { return "Codex" }
func (Codex) Code() string       { return "CO" }
func (Codex) BinaryName() string { return "codex" }

func codexDefaultDir() string { return filepath.Join(home(), ".codex") }

func (Codex) DefaultDirs() []string {
	var out []string
	def := codexDefaultDir()
	if isDir(def) {
		out = append(out, def)
	}
	if env := os.Getenv("CODEX_HOME"); env != "" && isDir(env) && !sameDir(env, def) {
		out = append(out, env)
	}
	return out
}

func (Codex) ValidateDir(dir string) error {
	if !isDir(dir) {
		return fmt.Errorf("目录不存在：%s", dir)
	}
	// 只判断存在，不读取 auth.json 内容
	if exists(filepath.Join(dir, "config.toml")) || exists(filepath.Join(dir, "auth.json")) {
		return nil
	}
	return errors.New("不是 Codex 配置目录（缺少 config.toml 或 auth.json）")
}

// ReadAccount 不读本地文件：账号来自本次运行 account/read 的结果（ParseResult.Account）。
func (Codex) ReadAccount(string) (model.Account, error) { return model.Account{}, nil }

func (Codex) Command(dir string, baseEnv []string) (args, env []string) {
	env = withoutEnv(baseEnv, "CODEX_HOME")
	if !sameDir(dir, codexDefaultDir()) {
		env = append(env, "CODEX_HOME="+dir)
	}
	return []string{"app-server"}, env
}

// ClientVersion 是 initialize 时上报给 codex app-server 的客户端版本；main 启动时设为应用实际版本。
var ClientVersion = "dev"

func (Codex) Stdin() []byte {
	info, _ := json.Marshal(map[string]string{"name": "quotawatcher", "title": "QuotaWatcher", "version": ClientVersion})
	return []byte(`{"method":"initialize","id":0,"params":{"clientInfo":` + string(info) + `}}` + "\n" +
		`{"method":"initialized"}` + "\n" +
		`{"method":"account/rateLimits/read","id":1}` + "\n" +
		`{"method":"account/read","id":2,"params":{}}` + "\n")
}

type rpcMsg struct {
	ID     *int            `json:"id"`
	Result json.RawMessage `json:"result"`
	Error  json.RawMessage `json:"error"`
}

func rpcResponses(out []byte) map[int]rpcMsg {
	got := map[int]rpcMsg{}
	for _, line := range bytes.Split(out, []byte("\n")) {
		var m rpcMsg
		if json.Unmarshal(line, &m) == nil && m.ID != nil && (m.Result != nil || m.Error != nil) {
			got[*m.ID] = m
		}
	}
	return got
}

func (Codex) Done(out []byte) bool {
	r := rpcResponses(out)
	_, a := r[1]
	_, b := r[2]
	return a && b
}

type codexWindow struct {
	UsedPercent        float64 `json:"usedPercent"`
	WindowDurationMins int     `json:"windowDurationMins"`
	ResetsAt           int64   `json:"resetsAt"`
}

type codexLimit struct {
	LimitID   string       `json:"limitId"`
	LimitName *string      `json:"limitName"`
	Primary   *codexWindow `json:"primary"`
	Secondary *codexWindow `json:"secondary"`
	Credits   *struct {
		Balance string `json:"balance"`
	} `json:"credits"`
}

func codexLabel(mins int) (label, kind string) {
	switch {
	case mins == 300:
		return "5 小时", "5h"
	case mins == 10080:
		return "每周", "week"
	case mins%1440 == 0 && mins > 0:
		return fmt.Sprintf("%d 天", mins/1440), ""
	case mins%60 == 0 && mins > 0:
		return fmt.Sprintf("%d 小时", mins/60), ""
	}
	return fmt.Sprintf("%d 分钟", mins), ""
}

func (Codex) Parse(stdout []byte, _ time.Time) (model.ParseResult, error) {
	r := rpcResponses(stdout)
	rate, ok := r[1]
	if !ok {
		return model.ParseResult{}, errors.New("app-server 未返回限额信息")
	}
	var acc struct {
		Account *struct {
			Type     string `json:"type"`
			Email    string `json:"email"`
			PlanType string `json:"planType"`
		} `json:"account"`
		UserID string `json:"userId"`
	}
	if a, ok := r[2]; ok && a.Result != nil {
		_ = json.Unmarshal(a.Result, &acc)
	}
	if acc.Account == nil || acc.Account.Type != "chatgpt" {
		return model.ParseResult{}, ErrNotLoggedIn
	}
	if rate.Error != nil { // 已登录但查询失败（离线、服务端错误）：如实报告
		var e struct {
			Message string `json:"message"`
		}
		_ = json.Unmarshal(rate.Error, &e)
		if e.Message == "" {
			e.Message = truncate(string(rate.Error), 200)
		}
		return model.ParseResult{}, fmt.Errorf("查询限额失败：%s", e.Message)
	}
	var body struct {
		RateLimits        *codexLimit           `json:"rateLimits"`
		RateLimitsByID    map[string]codexLimit `json:"rateLimitsByLimitId"`
		ResetCreditsAvail *struct {
			AvailableCount int `json:"availableCount"`
		} `json:"rateLimitResetCredits"`
	}
	if err := json.Unmarshal(rate.Result, &body); err != nil {
		return model.ParseResult{}, fmt.Errorf("无法解析限额：%w", err)
	}
	limits := body.RateLimitsByID
	if len(limits) == 0 && body.RateLimits != nil {
		limits = map[string]codexLimit{body.RateLimits.LimitID: *body.RateLimits}
	}
	if len(limits) == 0 {
		return model.ParseResult{}, ErrNotLoggedIn
	}
	ids := make([]string, 0, len(limits))
	for id := range limits {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { // "codex" 在前，其余按 id
		if (ids[i] == "codex") != (ids[j] == "codex") {
			return ids[i] == "codex"
		}
		return ids[i] < ids[j]
	})
	var res model.ParseResult
	for gi, id := range ids {
		l := limits[id]
		group := "Codex"
		if id != "codex" {
			group = id
			if l.LimitName != nil && *l.LimitName != "" {
				group = *l.LimitName
			}
		}
		var hints []string
		if l.Credits != nil && l.Credits.Balance != "" {
			hints = append(hints, "credits 余额："+l.Credits.Balance)
		}
		if body.ResetCreditsAvail != nil && body.ResetCreditsAvail.AvailableCount > 0 {
			hints = append(hints, fmt.Sprintf("可用免费重置 %d 次", body.ResetCreditsAvail.AvailableCount))
		}
		hint := strings.Join(hints, "；")
		for wi, w := range []*codexWindow{l.Primary, l.Secondary} {
			if w == nil {
				continue
			}
			label, kind := codexLabel(w.WindowDurationMins)
			win := model.QuotaWindow{Key: fmt.Sprintf("%s-%d", id, w.WindowDurationMins), Group: group, Label: label, Kind: kind,
				UsedPercent: w.UsedPercent, Hint: hint, Order: gi*100 + wi*10}
			if w.ResetsAt > 0 {
				t := time.Unix(w.ResetsAt, 0)
				win.ResetsAt = &t
			}
			res.Windows = append(res.Windows, win)
		}
	}
	key := acc.UserID
	if key == "" {
		key = acc.Account.Email
	}
	res.Account = &model.Account{Key: key, Email: acc.Account.Email, Plan: acc.Account.PlanType}
	return res, nil
}
