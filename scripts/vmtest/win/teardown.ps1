# 结束应用、删除计划任务、恢复配置、删除本次创建的测试目录。
param([string]$Root)
Stop-Process -Name QuotaWatcher -Force -ErrorAction SilentlyContinue
foreach ($t in 'qwtest-app', 'qwtest-shot') { Unregister-ScheduledTask -TaskName $t -Confirm:$false -ErrorAction SilentlyContinue }
$cfg = Join-Path $env:APPDATA 'quotawatcher\config.json'
if (Test-Path "$cfg.qwtest-bak") { Move-Item -Force "$cfg.qwtest-bak" $cfg } else { Remove-Item $cfg -ErrorAction SilentlyContinue }
$list = Join-Path $Root 'created-dirs.txt'
if (Test-Path $list) { Get-Content $list | Where-Object { $_ } | ForEach-Object { Remove-Item -Recurse -Force $_ -ErrorAction SilentlyContinue } }
'teardown ok'
