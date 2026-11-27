# 准备端到端测试环境：备份已有配置，写入指向假 CLI 的配置，创建测试用默认目录。
param([string]$Root)
$ErrorActionPreference = 'Stop'
$cfgDir = Join-Path $env:APPDATA 'quotawatcher'
$cfg = Join-Path $cfgDir 'config.json'
New-Item -ItemType Directory -Force $cfgDir | Out-Null
if ((Test-Path $cfg) -and -not (Test-Path "$cfg.qwtest-bak")) { Copy-Item $cfg "$cfg.qwtest-bak" }
Remove-Item -Recurse -Force (Join-Path $env:LOCALAPPDATA 'QuotaWatcher') -ErrorAction SilentlyContinue
$bin = Join-Path $Root 'bin'
$settings = @{
  intervalMin = 0; warnPercent = 50; critPercent = 80; openAtLogin = $false; keepInTray = $true
  widgetEnabled = $true; widgetOpacity = 80; widgetHintDismissed = $false; widgetPins = @{}; resetDisplay = 'both'
  binaries = @{ 'claude-code' = (Join-Path $bin 'claude.exe'); 'antigravity-cli' = (Join-Path $bin 'agy.exe'); 'codex-cli' = (Join-Path $bin 'codex.exe') }
}
@{ instances = @(); settings = $settings } | ConvertTo-Json -Depth 5 | Set-Content -Encoding UTF8 $cfg
# 测试用默认目录（记录哪些是本次创建的，清理时只删这些）
$created = @()
foreach ($d in @((Join-Path $HOME '.gemini\antigravity-cli'), (Join-Path $HOME '.codex'))) {
  # 记录第一个原本不存在的上级目录（如 ~\.gemini），清理时从那一级删起
  $top = $d
  while (-not (Test-Path (Split-Path $top -Parent))) { $top = Split-Path $top -Parent }
  if (-not (Test-Path $top)) { $created += $top; New-Item -ItemType Directory -Force $d | Out-Null }
}
if (-not (Test-Path (Join-Path $HOME '.codex\config.toml'))) { Set-Content (Join-Path $HOME '.codex\config.toml') '# qwtest' }
$created | Set-Content (Join-Path $Root 'created-dirs.txt')
Remove-Item (Join-Path $bin 'calls.log') -ErrorAction SilentlyContinue
'setup ok'
