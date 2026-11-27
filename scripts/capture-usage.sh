#!/usr/bin/env bash
# 抓取官方 CLI 的 0 token 用量命令输出，供解析器做 fixture。
# 用法: scripts/capture-usage.sh <outdir> [claude 配置目录 ...]
set -u
out="${1:?outdir}"; shift
mkdir -p "$out/workdir"
cd "$out/workdir" || exit 1
for dir in "$@"; do
  name=$(basename "$dir" | tr -c 'A-Za-z0-9_\n-' '_')
  CLAUDE_CONFIG_DIR="$dir" timeout 90 claude -p /usage --output-format json \
    --no-session-persistence --strict-mcp-config >"$out/claude-$name.json" 2>"$out/claude-$name.err"
  echo "claude $dir -> exit $?"
done
timeout 90 agy -p /quota --output-format json >"$out/agy.json" 2>"$out/agy.err"
echo "agy -> exit $?"
