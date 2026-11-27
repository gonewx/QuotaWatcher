#!/usr/bin/env bash
# Windows 虚拟机端到端测试：假 CLI → 应用刷新 → 核对缓存结果 → 截屏 → 清理。
# 用法：scripts/vmtest/windows-e2e.sh [ssh 主机，默认 win11vm]
# 前提：虚拟机已开机、用户已登录桌面、可免密 SSH；已执行 mygo build -platform windows/amd64。
set -euo pipefail
cd "$(dirname "$0")/../.."
HOST=${1:-win11vm}
ROOT='C:\qwtest\e2e'
OUT=build/vmtest/windows; rm -rf "$OUT"; mkdir -p "$OUT/stage/bin/fixtures" "$OUT/stage/app"

# 1. 准备文件：应用、假 CLI（三个名字）、fixtures、PowerShell 脚本
cp build/windows-amd64/* "$OUT/stage/app/"
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -o "$OUT/stage/bin/claude.exe" ./scripts/vmtest/fakecli
cp "$OUT/stage/bin/claude.exe" "$OUT/stage/bin/agy.exe"; cp "$OUT/stage/bin/claude.exe" "$OUT/stage/bin/codex.exe"
cp internal/provider/testdata/{claude-usage.json,agy-quota.json,codex-appserver.jsonl} "$OUT/stage/bin/fixtures/"
# .ps1 必须带 UTF-8 BOM：Windows PowerShell 5.1 否则按系统代码页（如 GBK）读取，中文注释会吞掉 param 行
cp scripts/vmtest/win/*.ps1 "$OUT/stage/"

PS="powershell.exe -NoProfile -ExecutionPolicy Bypass -File"
ssh -o BatchMode=yes "$HOST" "$PS 'C:\\qwtest\\e2e\\teardown.ps1' -Root '$ROOT' >/dev/null 2>&1; rm -rf /c/qwtest/e2e; mkdir -p /c/qwtest/e2e"
scp -q -r "$OUT/stage/"* "$HOST:C:/qwtest/e2e/"

# 2. 配置并在桌面会话中启动应用
ssh -o BatchMode=yes "$HOST" "$PS 'C:\\qwtest\\e2e\\setup.ps1' -Root '$ROOT' && $PS 'C:\\qwtest\\e2e\\launch.ps1' -Name qwtest-app -Exe '$ROOT\\app\\QuotaWatcher.exe'"

# 3. 等待启动刷新完成（三个实例各有缓存）；截屏用 conhost --headless，避免 Windows Terminal 弹出窗口挡住画面
ok=0
for i in $(seq 1 45); do
  n=$(ssh -o BatchMode=yes "$HOST" 'ls "$LOCALAPPDATA/QuotaWatcher/state" 2>/dev/null | wc -l' | tr -d '\r')
  [[ "$n" -ge 3 ]] && { ok=1; break; }; sleep 2
done
sleep 3
ssh -o BatchMode=yes "$HOST" "$PS 'C:\\qwtest\\e2e\\launch.ps1' -Name qwtest-shot -Exe conhost.exe -Arguments '--headless powershell.exe -NoProfile -ExecutionPolicy Bypass -File $ROOT\\shot.ps1 -Out $ROOT\\screen.png'" >/dev/null
sleep 6

# 4. 取回结果
mkdir -p "$OUT/result/state"
scp -q "$HOST:C:/qwtest/e2e/screen.png" "$OUT/result/" || true
scp -q "$HOST:C:/qwtest/e2e/bin/calls.log" "$OUT/result/" || true
scp -q -r "$HOST:AppData/Local/QuotaWatcher/state/*" "$OUT/result/state/" 2>/dev/null || true
running=$(ssh -o BatchMode=yes "$HOST" 'tasklist //FI "IMAGENAME eq QuotaWatcher.exe" //NH' | grep -ci quotawatcher || true)

# 5. 清理
ssh -o BatchMode=yes "$HOST" "$PS 'C:\\qwtest\\e2e\\teardown.ps1' -Root '$ROOT'" | tr -d '\r'

# 6. 判定
fail=0
check() { if eval "$2"; then echo "✓ $1"; else echo "✗ $1"; fail=1; fi; }
check "应用进程在运行" '[[ "$running" -ge 1 ]]'
check "三个实例都有刷新结果" '[[ $ok -eq 1 ]]'
for f in "$OUT"/result/state/*.json; do
  [[ -e "$f" ]] || continue
  check "$(basename "$f" .json)：有配额窗口且无错误" "jq -e '(.windows|length) > 0 and .lastError == null' '$f' >/dev/null"
done
check "Claude 重置时间已解析（时区数据可用）" "jq -e '[.windows[]?|select(.key==\"session\")|.resetsAt] | .[0] != null' $OUT/result/state/claude-code-*.json >/dev/null"
check "Claude 默认目录未设置 CLAUDE_CONFIG_DIR" "grep -q 'claude args=.*CLAUDE_CONFIG_DIR=\"\"' $OUT/result/calls.log"
check "截屏已取回" '[[ -s $OUT/result/screen.png ]]'
echo "结果目录：$OUT/result"
exit $fail
