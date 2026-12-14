#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
$service = Get-Service -Name MongoDB -ErrorAction Stop
Set-Service -Name MongoDB -StartupType Automatic
if ($service.Status -ne 'Running') { Start-Service -Name MongoDB }
$mode = (Get-CimInstance Win32_Service -Filter "Name='MongoDB'").StartMode
if ($mode -ne 'Auto' -or (Get-Service -Name MongoDB).Status -ne 'Running') {
    throw 'MongoDB service did not reach automatic startup and running state.'
}
Write-Output 'MongoDB service is running with automatic startup.'
