$ErrorActionPreference='Stop'
$name='TaskForge - '+$env:USERNAME
$account=[System.Security.Principal.WindowsIdentity]::GetCurrent().Name
$python=Join-Path (Split-Path (Get-Command python.exe).Source) 'pythonw.exe'
if (!(Test-Path $python)) {throw 'Python for Windows required'}
$path=Join-Path $PSScriptRoot 'launch.py'
$existing=Get-ScheduledTask -TaskName $name -ErrorAction SilentlyContinue
if ($existing -and !$existing.Actions.Arguments.Contains($path)) {throw 'Task name already in use'}
$action=New-ScheduledTaskAction -Execute $python -Argument ('"'+$path+'" --check') -WorkingDirectory $PSScriptRoot
$login=New-ScheduledTaskTrigger -AtLogOn -User $account
$monitor=New-ScheduledTaskTrigger -Once -At (Get-Date).AddMinutes(1) -RepetitionInterval (New-TimeSpan -Minutes 1)
$principal=New-ScheduledTaskPrincipal -UserId $account -LogonType Interactive -RunLevel Limited
$options=New-ScheduledTaskSettingsSet -StartWhenAvailable -MultipleInstances IgnoreNew -AllowStartIfOnBatteries -DontStopIfGoingOnBatteries -ExecutionTimeLimit (New-TimeSpan -Minutes 1)
Register-ScheduledTask -TaskName $name -Action $action -Trigger @($login,$monitor) -Principal $principal -Settings $options -Description 'Start local TaskForge on sign-in and check every minute.' -Force | Select-Object TaskName,State
