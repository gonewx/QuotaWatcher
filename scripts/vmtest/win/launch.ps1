# 在当前登录用户的交互式桌面会话中运行程序（SSH 会话没有桌面）。
param([string]$Name, [string]$Exe, [string]$Arguments = '')
$a = if ($Arguments) { New-ScheduledTaskAction -Execute $Exe -Argument $Arguments } else { New-ScheduledTaskAction -Execute $Exe }
$p = New-ScheduledTaskPrincipal -UserId $env:USERNAME -LogonType Interactive
Register-ScheduledTask -TaskName $Name -Action $a -Principal $p -Force | Out-Null
Start-ScheduledTask -TaskName $Name
"launched $Name"
