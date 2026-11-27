#!/usr/bin/env bash
# 用 macOS 虚拟机 + 假 CLI 示例数据生成 README 截图（docs/images/）。
# 建议先在虚拟机里关闭桌面图标与小组件：
#   defaults write com.apple.finder CreateDesktop -bool false; killall Finder
#   defaults write com.apple.WindowManager StandardHideWidgets -bool true
# 用法：scripts/vmtest/macos-screenshots.sh [ssh 主机，默认 imacvm-tahoe]
# 前提：同 macos-e2e.sh；宿主机可访问该虚拟机的 QEMU monitor（用于截屏）。
set -euo pipefail
cd "$(dirname "$0")/../.."
HOST=${1:-imacvm-tahoe}
R() { ssh -T -o BatchMode=yes "$HOST" "$@"; }

# 1. 复用端到端测试完成部署与配置，保持应用运行
KEEP=1 scripts/vmtest/macos-e2e.sh "$HOST" >/dev/null 2>&1

# 2. 摆好窗口、放示例 Claude 账号，重新启动应用
R 'set -e
  pkill -f "QuotaWatcher.app/Contents/MacOS" || true
  # 等旧进程完全退出：否则单实例锁仍被占用，新启动的实例会直接退出
  for i in $(seq 1 30); do pgrep -f "QuotaWatcher.app/Contents/MacOS" >/dev/null || break; sleep 0.5; done
  sleep 1
  killall Calendar "System Settings" 2>/dev/null || true
  AS="$HOME/Library/Application Support/QuotaWatcher"
  cat > "$AS/window-state.json" <<JSON
{"main":{"x":60,"y":70,"width":1000,"height":760},"widget":{"x":1110,"y":90,"width":300,"height":120}}
JSON
  if [ ! -e "$HOME/.claude.json" ]; then
    echo "{\"oauthAccount\":{\"accountUuid\":\"demo\",\"organizationUuid\":\"demo\",\"emailAddress\":\"alice@example.com\",\"planDisplayName\":\"Max\"}}" > "$HOME/.claude.json"
    touch /tmp/qwtest-e2e/created-claude-json
  fi
  rm -rf "$AS/state"
  open -n /tmp/qwtest-e2e/QuotaWatcher.app'
# 等三个实例刷新完成再截屏
for i in $(seq 1 30); do
  n=$(R 'ls "$HOME/Library/Application Support/QuotaWatcher/state" 2>/dev/null | wc -l' | tr -d ' ')
  [[ "$n" -ge 3 ]] && break; sleep 2
done
sleep 4

# 3. 宿主机通过 QEMU monitor 截屏，裁出看板与悬浮窗
port=$(ssh -G "$HOST" | awk '/^port /{print $2}')
MON=""
for pid in $(pgrep -f qemu-system); do
  args=$(tr '\0' ' ' < /proc/$pid/cmdline 2>/dev/null) || continue
  [[ "$args" == *"hostfwd=tcp::$port-"* ]] || continue
  MON=$(grep -oE -- '-monitor unix:[^, ]+' <<<"$args" | head -1 | sed 's/-monitor unix://')
  [[ "$MON" = /* ]] || MON="$(readlink /proc/$pid/cwd)/$MON"
done
OUT=build/vmtest/screenshots; mkdir -p "$OUT" docs/images
printf 'screendump %s -f png\n' "$PWD/$OUT/full.png" | timeout 10 socat - "UNIX-CONNECT:$MON" >/dev/null
sleep 1
python3 - "$OUT/full.png" <<'PY'
import sys
from PIL import Image
im = Image.open(sys.argv[1]).convert("RGB")
im.crop((63, 69, 1066, 840)).save("docs/images/dashboard.png", optimize=True)
# 悬浮窗：按卡片描边自动找边界，圆角外透明，不带桌面背景
from PIL import ImageDraw
reg = im.crop((1096, 80, 1420, 210))
mask = reg.convert("L").point(lambda v: 255 if v < 236 else 0)
x0, y0, x1, y1 = mask.getbbox()
card = reg.crop((x0, y0, x1, y1)).convert("RGBA")
round_ = Image.new("L", card.size, 0)
ImageDraw.Draw(round_).rounded_rectangle([0, 0, card.width - 1, card.height - 1], 10, fill=255)
card.putalpha(round_)
card.save("docs/images/widget.png", optimize=True)
PY

# 3b. 整屏合成到 macOS Sonoma 默认壁纸上（虚拟机无 GPU，画不出壁纸），作为 README 主图
R 'sips -s format jpeg -s formatOptions 92 "/System/Library/Desktop Pictures/Sonoma.heic" --out /tmp/qw-wallpaper.jpg >/dev/null 2>&1'
scp -q "$HOST:/tmp/qw-wallpaper.jpg" "$OUT/wallpaper.jpg" && R 'rm -f /tmp/qw-wallpaper.jpg'
python3 scripts/vmtest/compose_desktop.py "$OUT/full.png" "$OUT/wallpaper.jpg" docs/images/overview.jpg

# 4. 清理
R '[ -f /tmp/qwtest-e2e/created-claude-json ] && rm -f "$HOME/.claude.json"; true'
scripts/vmtest/macos-e2e.sh --cleanup "$HOST" >/dev/null
echo "✓ docs/images/overview.jpg、dashboard.png、widget.png（原图：$OUT/full.png）"
