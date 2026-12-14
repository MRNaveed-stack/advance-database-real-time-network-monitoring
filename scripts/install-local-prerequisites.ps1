#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'

$winget = (Get-Command winget -ErrorAction Stop).Source
$mongoService = Get-Service -Name MongoDB -ErrorAction SilentlyContinue
if (-not $mongoService) {
    & $winget install --id MongoDB.Server --version 8.0.23 --source winget --exact --accept-source-agreements --accept-package-agreements --silent --override 'ADDLOCAL=ServerService REBOOT=ReallySuppress'
    if ($LASTEXITCODE -ne 0) { throw 'MongoDB Community Server installation failed.' }
}

if (-not (Get-Command mongosh -ErrorAction SilentlyContinue)) {
    & $winget install --id MongoDB.Shell --version 2.14.4 --source winget --exact --accept-source-agreements --accept-package-agreements --silent
    if ($LASTEXITCODE -ne 0) { throw 'mongosh installation failed.' }
}

$mongoService = Get-Service -Name MongoDB -ErrorAction Stop
if ($mongoService.Status -eq 'Running') { Stop-Service -Name MongoDB -Force }
Set-Service -Name MongoDB -StartupType Manual

$firewallName = 'RMS local API from VirtualBox host-only network'
Get-NetFirewallRule -DisplayName $firewallName -ErrorAction SilentlyContinue | Remove-NetFirewallRule
New-NetFirewallRule -DisplayName $firewallName -Direction Inbound -Action Allow -Enabled True -Profile Any -Protocol TCP -LocalAddress '192.168.56.1' -LocalPort 8080 -RemoteAddress '192.168.56.0/24' | Out-Null

Write-Output 'MongoDB Community 8.0.23 and mongosh 2.14.4 are installed.'
Write-Output 'MongoDB service is stopped and set to Manual until localhost authentication is configured.'
Write-Output 'TCP 8080 is allowed only on 192.168.56.1 from 192.168.56.0/24.'
