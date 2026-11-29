#!/usr/bin/env bash
# 把 `mygo build` 的 Linux 产物封装为 AppImage。
# 用法：bun run build:appimage（或 scripts/build-appimage.sh --skip-build）
# 依赖：appimagetool（https://github.com/AppImage/appimagetool/releases）需在 PATH 中。
# 说明：与 mygo 的其他 Linux 包一样，运行时使用系统的 GTK3 与 WebKitGTK 4.1，不打包进 AppImage。
set -euo pipefail
cd "$(dirname "$0")/.."

ARCH=x86_64
OUTDIR=build/linux-amd64
NAME=quotawatcher
VERSION=$(sed -n 's/^[[:space:]]*"version":[[:space:]]*"\([^"]*\)".*/\1/p' package.json | head -1) # 唯一版本来源
[[ -n "$VERSION" ]] || { echo "无法从 package.json 读取 version" >&2; exit 1; }

TOOL=$(command -v appimagetool || true)
if [[ -z "$TOOL" ]]; then
  echo "未找到 appimagetool，请从 https://github.com/AppImage/appimagetool/releases 下载并放入 PATH" >&2
  exit 1
fi

if [[ "${1:-}" != "--skip-build" ]]; then
  bun run build
fi
[[ -x "$OUTDIR/$NAME" ]] || { echo "缺少 $OUTDIR/$NAME，请先运行 bun run build" >&2; exit 1; }

APPDIR=build/appimage/QuotaWatcher.AppDir
rm -rf "$APPDIR"
mkdir -p "$APPDIR/usr/bin" "$APPDIR/usr/share/applications" \
  "$APPDIR/usr/share/icons/hicolor/256x256/apps" "$APPDIR/usr/share/icons/hicolor/512x512/apps"

# 可执行文件与随包资源（与 tar.gz 布局一致：资源在可执行文件同目录）
cp "$OUTDIR/$NAME" "$APPDIR/usr/bin/"
cp resources/icon.png resources/tray.png "$APPDIR/usr/bin/"

# 图标：mygo 只在打 PKGBUILD 时生成 256/512 图标，没有时从主图标缩放（无 ImageMagick 则用原图）
icon() { # icon <尺寸> <目标>
  local sized="$OUTDIR/$NAME-$1x$1.png"
  if [[ -f "$sized" ]]; then cp "$sized" "$2"
  elif command -v convert >/dev/null; then convert "$OUTDIR/$NAME.png" -resize "$1x$1" "$2"
  else cp "$OUTDIR/$NAME.png" "$2"; fi
}
icon 256 "$APPDIR/usr/share/icons/hicolor/256x256/apps/$NAME.png"
icon 512 "$APPDIR/usr/share/icons/hicolor/512x512/apps/$NAME.png"
icon 256 "$APPDIR/$NAME.png"
ln -s "$NAME.png" "$APPDIR/.DirIcon"

# 桌面条目：StartupWMClass 与窗口类名一致，集成后 Dock 才能匹配到图标
cat > "$APPDIR/$NAME.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=QuotaWatcher
Comment=查看 Claude Code、Codex、Antigravity 等官方订阅配额与 Colab 计算单元余额
Exec=$NAME
Icon=$NAME
Categories=Utility;
Terminal=false
StartupWMClass=$NAME
X-AppImage-Version=$VERSION
DESKTOP
cp "$APPDIR/$NAME.desktop" "$APPDIR/usr/share/applications/"

cat > "$APPDIR/AppRun" <<'APPRUN'
#!/bin/sh
HERE="$(dirname "$(readlink -f "$0")")"
exec "$HERE/usr/bin/quotawatcher" "$@"
APPRUN
chmod +x "$APPDIR/AppRun"

OUT="$OUTDIR/QuotaWatcher-$VERSION-$ARCH.AppImage"
ARCH=$ARCH "$TOOL" --no-appstream "$APPDIR" "$OUT"
echo "✓ $OUT"
