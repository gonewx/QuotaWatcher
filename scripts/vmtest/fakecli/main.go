// fakecli 是虚拟机端到端测试用的假 CLI：按自身文件名（claude/agy/codex）
// 原样输出 fixtures 目录（与可执行文件同目录）中的真实抓取数据。
// codex 模式模拟 app-server：读取 stdin 请求后输出响应，并保持运行直到被结束。
package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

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
		os.Stdout.Write(fixture("claude-usage.json"))
	case "agy":
		// 像真实 agy 一样把登录账号写进 --log-file 指定的日志
		for i, a := range os.Args {
			if a == "--log-file" && i+1 < len(os.Args) {
				os.WriteFile(os.Args[i+1], []byte("I1126 00:00:00.000000 1 server_oauth.go:226] OAuth: authenticated successfully as dev@example.com\n"), 0o644)
			}
		}
		os.Stdout.Write(fixture("agy-quota.json"))
	case "codex":
		sc := bufio.NewScanner(os.Stdin)
		for i := 0; i < 4 && sc.Scan(); i++ {
		}
		os.Stdout.Write(fixture("codex-appserver.jsonl"))
		time.Sleep(30 * time.Second) // 像真实 app-server 一样不主动退出
	default:
		fmt.Fprintln(os.Stderr, "fakecli: unknown name", name)
		os.Exit(2)
	}
}
