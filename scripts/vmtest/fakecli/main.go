// fakecli 是虚拟机端到端测试用的假 CLI：按自身文件名（claude/agy/codex）
// 原样输出 fixtures 目录（与可执行文件同目录）中的真实抓取数据。
// codex 模式模拟 app-server：读取 stdin 请求后输出响应，并保持运行直到被结束。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// 样本里的重置时间是抓取时刻的绝对时间，会过期。输出前整体平移：
// 让最早的重置时间落在 now+lead，各窗口之间的间隔保持不变。
const lead = 2*time.Hour + 37*time.Minute

func shiftRFC3339(b []byte) []byte {
	re := regexp.MustCompile(`"reset_time":\s*"(\d{4}-\d\d-\d\dT[^"]+)"`)
	var earliest time.Time
	for _, m := range re.FindAllSubmatch(b, -1) {
		if t, err := time.Parse(time.RFC3339, string(m[1])); err == nil && t.Unix() > 0 && (earliest.IsZero() || t.Before(earliest)) {
			earliest = t
		}
	}
	if earliest.IsZero() {
		return b
	}
	off := time.Now().Add(lead).Sub(earliest)
	return re.ReplaceAllFunc(b, func(m []byte) []byte {
		t, err := time.Parse(time.RFC3339, string(re.FindSubmatch(m)[1]))
		if err != nil || t.Unix() <= 0 {
			return m
		}
		return []byte(`"reset_time":"` + t.Add(off).UTC().Format(time.RFC3339) + `"`)
	})
}

func shiftUnix(b []byte) []byte {
	re := regexp.MustCompile(`"resetsAt":\s*(\d+)`)
	var earliest int64
	for _, m := range re.FindAllSubmatch(b, -1) {
		if v, _ := strconv.ParseInt(string(m[1]), 10, 64); v > 0 && (earliest == 0 || v < earliest) {
			earliest = v
		}
	}
	if earliest == 0 {
		return b
	}
	off := time.Now().Add(lead).Unix() - earliest
	return re.ReplaceAllFunc(b, func(m []byte) []byte {
		v, _ := strconv.ParseInt(string(re.FindSubmatch(m)[1]), 10, 64)
		return []byte(`"resetsAt": ` + strconv.FormatInt(v+off, 10))
	})
}

// shiftClaude 平移 "resets Nov 26, 8pm (America/Los_Angeles)" 这类文字时间。
func shiftClaude(b []byte) []byte {
	re := regexp.MustCompile(`resets ([A-Z][a-z]{2} \d{1,2}, \d{1,2}(?::\d\d)?[ap]m) \(([^)]+)\)`)
	parse := func(s, tz string) (time.Time, *time.Location, bool) {
		loc, err := time.LoadLocation(tz)
		if err != nil {
			return time.Time{}, nil, false
		}
		for _, l := range []string{"Jan 2, 3pm 2006", "Jan 2, 3:04pm 2006"} {
			if t, err := time.ParseInLocation(l, s+" 2026", loc); err == nil {
				return t, loc, true
			}
		}
		return time.Time{}, nil, false
	}
	var earliest time.Time
	for _, m := range re.FindAllSubmatch(b, -1) {
		if t, _, ok := parse(string(m[1]), string(m[2])); ok && (earliest.IsZero() || t.Before(earliest)) {
			earliest = t
		}
	}
	if earliest.IsZero() {
		return b
	}
	off := time.Now().Add(lead).Sub(earliest).Round(time.Hour) // 文字只精确到分钟，取整点平移更自然
	return re.ReplaceAllFunc(b, func(m []byte) []byte {
		sm := re.FindSubmatch(m)
		t, loc, ok := parse(string(sm[1]), string(sm[2]))
		if !ok {
			return m
		}
		t = t.Add(off).In(loc)
		f := "Jan 2, 3:04pm"
		if t.Minute() == 0 {
			f = "Jan 2, 3pm"
		}
		return []byte("resets " + t.Format(f) + " (" + string(sm[2]) + ")")
	})
}

func main() {
	exe, _ := os.Executable()
	dir := filepath.Dir(exe)
	name := strings.TrimSuffix(strings.ToLower(filepath.Base(exe)), ".exe")
	fixture := func(f string) []byte {
		b, err := os.ReadFile(filepath.Join(dir, "fixtures", f))
		if err != nil {
			fmt.Fprintln(os.Stderr, "fakecli:", err)
			os.Exit(2)
		}
		return b
	}
	// 记录被调用的参数与环境，供测试核对
	log := fmt.Sprintf("%s %s args=%q CLAUDE_CONFIG_DIR=%q CODEX_HOME=%q\n", time.Now().Format(time.RFC3339), name, os.Args[1:], os.Getenv("CLAUDE_CONFIG_DIR"), os.Getenv("CODEX_HOME"))
	if f, err := os.OpenFile(filepath.Join(dir, "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		f.WriteString(log)
		f.Close()
	}
	switch name {
	case "claude":
		os.Stdout.Write(shiftClaude(fixture("claude-usage.json")))
	case "agy":
		// 像真实 agy 一样把登录账号写进 --log-file 指定的日志
		for i, a := range os.Args {
			if a == "--log-file" && i+1 < len(os.Args) {
				os.WriteFile(os.Args[i+1], []byte("I1126 00:00:00.000000 1 server_oauth.go:226] OAuth: authenticated successfully as dev@example.com\n"), 0o644)
			}
		}
		os.Stdout.Write(shiftRFC3339(fixture("agy-quota.json")))
	case "codex":
		sc := bufio.NewScanner(os.Stdin)
		for i := 0; i < 4 && sc.Scan(); i++ {
		}
		os.Stdout.Write(shiftUnix(fixture("codex-appserver.jsonl")))
		time.Sleep(30 * time.Second) // 像真实 app-server 一样不主动退出
	default:
		fmt.Fprintln(os.Stderr, "fakecli: unknown name", name)
		os.Exit(2)
	}
}
