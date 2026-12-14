$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$deviceTokens = $env:RMS_DEVICE_TOKENS_JSON | ConvertFrom-Json
if (-not $deviceTokens.'windows-01') { throw 'windows-01 token is missing; run scripts/add-windows-agent-token.ps1 first.' }
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path

$hostOnly = Get-NetIPAddress -AddressFamily IPv4 -IPAddress '192.168.56.1' -ErrorAction Stop
$hostOnlyAdapter = Get-NetAdapter -InterfaceIndex $hostOnly.InterfaceIndex -ErrorAction Stop
if ($hostOnlyAdapter.InterfaceDescription -notmatch 'VirtualBox Host-Only') { throw '192.168.56.1 is no longer on the VirtualBox host-only adapter.' }
if ((Get-Service -Name MongoDB -ErrorAction Stop).Status -ne 'Running') { throw 'MongoDB is stopped; run Start-Service MongoDB from an elevated PowerShell, then rerun scripts/start-local.ps1.' }
$deadline = (Get-Date).AddSeconds(45)
do {
    Start-Sleep -Milliseconds 500
    $ready = Test-NetConnection 127.0.0.1 -Port 27017 -InformationLevel Quiet -WarningAction SilentlyContinue
} until ($ready -or (Get-Date) -gt $deadline)
if (-not $ready) { throw 'MongoDB is not listening on localhost:27017.' }

$mongoCheck = 'const c=new Mongo(process.env.RMS_MONGODB_URI); const a=c.getDB("admin"); if(!a.runCommand({hello:1}).isWritablePrimary) quit(2); print("mongo-ready")'
$mongoResult = Invoke-RmsMongoshScript -Code $mongoCheck -NoDB
if ($mongoResult.ExitCode -ne 0) { throw 'MongoDB authenticated readiness check failed; run scripts/setup-local-mongo.ps1.' }
Get-ChildItem Env:RMS_* | ForEach-Object { Remove-Item ("Env:" + $_.Name) }

New-Item -ItemType Directory -Path (Join-Path $root 'bin') -Force | Out-Null
Push-Location (Join-Path $root 'backend')
try { & go build -trimpath -o (Join-Path $root 'bin/rms-api.exe') ./cmd/api; if ($LASTEXITCODE -ne 0) { throw 'Go API build failed.' } } finally { Pop-Location }
Push-Location (Join-Path $root 'simulator')
try { & go build -trimpath -o (Join-Path $root 'bin/rms-sim.exe') ./cmd/rms-sim; if ($LASTEXITCODE -ne 0) { throw 'Simulator build failed.' } } finally { Pop-Location }
Push-Location (Join-Path $root 'agent')
try { & go build -trimpath -o (Join-Path $root 'bin/rms-agent.exe') ./cmd/rms-agent; if ($LASTEXITCODE -ne 0) { throw 'Windows agent build failed.' } } finally { Pop-Location }

Push-Location (Join-Path $root 'frontend')
try {
    if (-not (Test-Path (Join-Path $root 'frontend/node_modules'))) { & npm.cmd ci; if ($LASTEXITCODE -ne 0) { throw 'Frontend dependency installation failed.' } }
    & npm.cmd run build
    if ($LASTEXITCODE -ne 0) { throw 'Frontend production build failed.' }
} finally { Pop-Location }

$logs = Join-Path $root 'bin/local-logs'
New-Item -ItemType Directory -Path $logs -Force | Out-Null
if (Test-Path -LiteralPath (Join-Path $root 'bin/local-processes.json')) { throw 'Local process state already exists. Run scripts/stop-local.ps1 before starting another copy.' }
$processes = @()
foreach ($item in @(
    @{ Name = 'api'; Script = 'run-local-api.ps1'; Url = $null },
    @{ Name = 'frontend'; Script = 'run-local-frontend.ps1'; Url = 'http://127.0.0.1:5173' },
    @{ Name = 'simulator'; Script = 'run-local-simulator.ps1'; Url = $null },
    @{ Name = 'windows-agent'; Script = 'run-local-windows-agent.ps1'; Url = $null }
)) {
    $stdout = Join-Path $logs ($item.Name + '.stdout.log')
    $stderr = Join-Path $logs ($item.Name + '.stderr.log')
    Remove-Item -LiteralPath $stdout,$stderr -Force -ErrorAction SilentlyContinue
    $scriptPath = Join-Path $PSScriptRoot $item.Script
    $argumentLine = '-NoProfile -ExecutionPolicy Bypass -File "' + $scriptPath + '"'
    if ($item.Name -eq 'simulator') { $argumentLine += ' -Scenario normal' }
    $proc = Start-Process -FilePath (Join-Path $env:SystemRoot 'System32/WindowsPowerShell/v1.0/powershell.exe') -ArgumentList $argumentLine -WorkingDirectory $root -WindowStyle Hidden -PassThru -RedirectStandardOutput $stdout -RedirectStandardError $stderr
    $processes += [pscustomobject]@{ Name = $item.Name; PID = $proc.Id }
}
$pidFile = Join-Path $root 'bin/local-processes.json'
$processes | ConvertTo-Json | Set-Content -LiteralPath $pidFile -Encoding utf8

$apiDeadline = (Get-Date).AddSeconds(30)
$apiReady = $false
while ((Get-Date) -lt $apiDeadline) {
    try {
        $health = Invoke-RestMethod -Uri 'http://192.168.56.1:8080/readyz' -TimeoutSec 2
        if ($health.status -eq 'ready') { $apiReady = $true; break }
    } catch { Start-Sleep -Milliseconds 500 }
}
if (-not $apiReady) { throw 'RMS API did not become ready. Check bin/local-logs/api.stderr.log.' }
Start-Sleep -Seconds 2
$ui = Invoke-WebRequest -Uri 'http://127.0.0.1:5173/' -TimeoutSec 10
if ($ui.StatusCode -ne 200) { throw 'React dashboard did not answer on localhost.' }
Write-Output 'Local RMS is running: API ready at 192.168.56.1:8080, dashboard at http://127.0.0.1:5173, normal simulator active.'
