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
VERSION=$(grep -oE 'version:[[:space:]]*"[^"]+"' mygo.config.ts | head -1 | grep -oE '"[^"]+"' | tr -d '"')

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

# 图标
cp "$OUTDIR/$NAME-256x256.png" "$APPDIR/usr/share/icons/hicolor/256x256/apps/$NAME.png"
cp "$OUTDIR/$NAME-512x512.png" "$APPDIR/usr/share/icons/hicolor/512x512/apps/$NAME.png"
cp "$OUTDIR/$NAME-256x256.png" "$APPDIR/$NAME.png"
ln -s "$NAME.png" "$APPDIR/.DirIcon"

# 桌面条目：StartupWMClass 与窗口类名一致，集成后 Dock 才能匹配到图标
cat > "$APPDIR/$NAME.desktop" <<DESKTOP
[Desktop Entry]
Type=Application
Name=QuotaWatcher
Comment=查看 Claude Code、Codex、Antigravity 等官方订阅配额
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
