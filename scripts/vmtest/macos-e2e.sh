#!/usr/bin/env bash
# macOS 虚拟机端到端测试：假 CLI → 应用刷新 → 核对缓存结果 → 截屏 → 清理。
# 用法：scripts/vmtest/macos-e2e.sh [ssh 主机，默认 imacvm-tahoe] [darwin 架构，默认 amd64]
#   KEEP=1 scripts/vmtest/macos-e2e.sh      测完保留应用运行，便于在虚拟机里手动查看
#   scripts/vmtest/macos-e2e.sh --cleanup   只执行清理（配合 KEEP=1 使用）
# 前提：虚拟机已开机且用户已登录桌面、可免密 SSH；已执行 mygo build -platform darwin/<架构>。
set -euo pipefail
cd "$(dirname "$0")/../.."
CLEANUP_ONLY=0; [[ "${1:-}" == "--cleanup" ]] && { CLEANUP_ONLY=1; shift; }
HOST=${1:-imacvm-tahoe}
ARCH=${2:-amd64}
REMOTE=/tmp/qwtest-e2e
OUT=build/vmtest/macos; rm -rf "$OUT"; mkdir -p "$OUT/stage/bin/fixtures"

# 1. 准备：应用、假 CLI（三个名字）、fixtures
cp -R "build/darwin-$ARCH/QuotaWatcher.app" "$OUT/stage/"
GOOS=darwin GOARCH=$ARCH CGO_ENABLED=0 go build -o "$OUT/stage/bin/claude" ./scripts/vmtest/fakecli
cp "$OUT/stage/bin/claude" "$OUT/stage/bin/agy"; cp "$OUT/stage/bin/claude" "$OUT/stage/bin/codex"
cp internal/provider/testdata/{claude-usage.json,agy-quota.json,codex-appserver.jsonl} "$OUT/stage/bin/fixtures/"

R() { ssh -o BatchMode=yes "$HOST" "$@"; }

# 远端：清理（可重复执行）。macOS 默认大小写不敏感：配置目录 quotawatcher 与数据目录
# QuotaWatcher 是同一文件夹，只删 state/ workdir/，不删整个文件夹。
TEARDOWN='
  pkill -f "QuotaWatcher.app/Contents/MacOS" 2>/dev/null || true
  AS="$HOME/Library/Application Support"
  cfg="$AS/quotawatcher/config.json"
  if [ -f "$cfg.qwtest-bak" ]; then mv -f "$cfg.qwtest-bak" "$cfg"; elif [ -f '"$REMOTE"'/created-config ]; then rm -f "$cfg"; fi
  rm -rf "$AS/QuotaWatcher/state" "$AS/QuotaWatcher/workdir"
  ws="$AS/QuotaWatcher/window-state.json"
  if [ -f "$ws.qwtest-bak" ]; then mv -f "$ws.qwtest-bak" "$ws"; else rm -f "$ws"; fi
  [ -f '"$REMOTE"'/created-dirs.txt ] && while IFS= read -r d; do [ -n "$d" ] && rm -rf "$d"; done < '"$REMOTE"'/created-dirs.txt
  true'
if [[ $CLEANUP_ONLY -eq 1 ]]; then R "$TEARDOWN; echo teardown ok"; exit 0; fi
R "$TEARDOWN; rm -rf $REMOTE; mkdir -p $REMOTE" >/dev/null 2>&1 || true
scp -q -r "$OUT/stage/"* "$HOST:$REMOTE/"

# 2. 配置：备份原配置，写入指向假 CLI 的配置；创建测试用默认目录（记录以便清理）
R "set -e
  AS=\"\$HOME/Library/Application Support\"; mkdir -p \"\$AS/quotawatcher\"; cfg=\"\$AS/quotawatcher/config.json\"
  if [ -f \"\$cfg\" ]; then cp \"\$cfg\" \"\$cfg.qwtest-bak\"; else touch $REMOTE/created-config; fi
  rm -rf \"\$AS/QuotaWatcher/state\" \"\$AS/QuotaWatcher/workdir\"
  # 窗口位置记录挪开，测试首次打开时的默认位置（清理时恢复）
  ws=\"\$AS/QuotaWatcher/window-state.json\"; [ -f \"\$ws\" ] && mv -f \"\$ws\" \"\$ws.qwtest-bak\"
  cat > \"\$cfg\" <<JSON
{\"instances\":[],\"settings\":{\"intervalMin\":0,\"warnPercent\":50,\"critPercent\":80,\"openAtLogin\":false,\"keepInTray\":true,
 \"widgetEnabled\":true,\"widgetOpacity\":80,\"widgetHintDismissed\":false,\"widgetPins\":{},\"resetDisplay\":\"both\",
 \"binaries\":{\"claude-code\":\"$REMOTE/bin/claude\",\"antigravity-cli\":\"$REMOTE/bin/agy\",\"codex-cli\":\"$REMOTE/bin/codex\"}}}
JSON
  : > $REMOTE/created-dirs.txt
  # 记录第一个原本不存在的上级目录（如 ~/.gemini），清理时从那一级删起
  for d in \"\$HOME/.claude\" \"\$HOME/.gemini/antigravity-cli\" \"\$HOME/.codex\"; do
    top=\"\$d\"; while [ ! -e \"\$(dirname \"\$top\")\" ]; do top=\$(dirname \"\$top\"); done
    if [ ! -e \"\$top\" ]; then echo \"\$top\" >> $REMOTE/created-dirs.txt; mkdir -p \"\$d\"; fi
  done
  [ -f \"\$HOME/.claude/settings.json\" ] || { echo '{}' > \"\$HOME/.claude/settings.json\"; mkdir -p \"\$HOME/.claude/projects\"; }
  rm -f $REMOTE/bin/calls.log
  open -n $REMOTE/QuotaWatcher.app"

# 3. 等待启动刷新完成
ok=0
for i in $(seq 1 45); do
  n=$(R 'ls "$HOME/Library/Application Support/QuotaWatcher/state" 2>/dev/null | wc -l' | tr -d ' ')
  [[ "$n" -ge 3 ]] && { ok=1; break; }; sleep 2
done
sleep 3
# 截屏：优先从宿主机通过 QEMU monitor 的 screendump 截取虚拟机画面（无需虚拟机内授权）；
# 可用 QEMU_MONITOR=<socket> 指定，否则按 SSH 端口在本机 qemu 进程的 hostfwd 中自动查找。
mkdir -p "$OUT/result"
find_monitor() {
  local port pid args sock
  port=$(ssh -G "$HOST" | awk '/^port /{print $2}')
  for pid in $(pgrep -f qemu-system); do
    args=$(tr '\0' ' ' < /proc/$pid/cmdline 2>/dev/null) || continue
    [[ "$args" == *"hostfwd=tcp::$port-"* ]] || continue
    sock=$(grep -oE -- '-monitor unix:[^, ]+' <<<"$args" | head -1 | sed 's/-monitor unix://')
    [[ "$sock" = /* ]] || sock="$(readlink /proc/$pid/cwd)/$sock"
    echo "$sock"; return
  done
}
MON=${QEMU_MONITOR:-$(find_monitor || true)}
if [[ -S "$MON" ]]; then
  printf 'screendump %s -f png\n' "$PWD/$OUT/result/screen.png" | timeout 10 socat - "UNIX-CONNECT:$MON" >/dev/null || true
  sleep 1
else
  R "timeout 15 screencapture -x $REMOTE/screen.png" >/dev/null 2>&1 || echo "（截屏失败：无 QEMU monitor，虚拟机内也无屏幕录制权限）"
fi

# 4. 取回结果
mkdir -p "$OUT/result/state"
[[ -s "$OUT/result/screen.png" ]] || scp -q "$HOST:$REMOTE/screen.png" "$OUT/result/" 2>/dev/null || true
scp -q "$HOST:$REMOTE/bin/calls.log" "$OUT/result/" 2>/dev/null || true
scp -q "$HOST:Library/Application\\ Support/QuotaWatcher/state/*" "$OUT/result/state/" 2>/dev/null || true
running=$(R 'pgrep -f "QuotaWatcher.app/Contents/MacOS" | wc -l' | tr -d ' ')

# 5. 清理（KEEP=1 时保留应用运行）
if [[ "${KEEP:-}" == "1" ]]; then echo "应用保留运行中；查看完毕后执行：$0 --cleanup $HOST"; else R "$TEARDOWN; echo teardown ok"; fi

# 6. 判定
fail=0
check() { if eval "$2"; then echo "✓ $1"; else echo "✗ $1"; fail=1; fi; }
check "应用进程在运行" '[[ "$running" -ge 1 ]]'
check "三个实例都有刷新结果" '[[ $ok -eq 1 ]]'
for f in "$OUT"/result/state/*.json; do
  [[ -e "$f" ]] || continue
  check "$(basename "$f" .json)：有配额窗口且无错误" "jq -e '(.windows|length) > 0 and .lastError == null' '$f' >/dev/null"
done
check "Claude 重置时间已解析" "jq -e '[.windows[]?|select(.key==\"session\")|.resetsAt] | .[0] != null' $OUT/result/state/claude-code-*.json >/dev/null"
check "Claude 默认目录未设置 CLAUDE_CONFIG_DIR" "grep -q 'claude args=.*CLAUDE_CONFIG_DIR=\"\"' $OUT/result/calls.log"
check "截屏已取回" '[[ -s $OUT/result/screen.png ]]'
echo "结果目录：$OUT/result"
exit $fail
