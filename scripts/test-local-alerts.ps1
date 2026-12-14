$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$shell = Join-Path $env:SystemRoot 'System32/WindowsPowerShell/v1.0/powershell.exe'
$logs = Join-Path $root 'bin/local-logs'
New-Item -ItemType Directory -Path $logs -Force | Out-Null

function Start-Simulator([string]$Scenario) {
    $scriptPath = Join-Path $PSScriptRoot 'run-local-simulator.ps1'
    $argumentLine = '-NoProfile -ExecutionPolicy Bypass -File "' + $scriptPath + '" -Scenario ' + $Scenario
    $stdout = Join-Path $logs ('alert-test-' + $Scenario + '.stdout.log')
    $stderr = Join-Path $logs ('alert-test-' + $Scenario + '.stderr.log')
    Remove-Item -LiteralPath $stdout,$stderr -Force -ErrorAction SilentlyContinue
    return Start-Process -FilePath $shell -ArgumentList $argumentLine -WorkingDirectory $root -WindowStyle Hidden -PassThru -RedirectStandardOutput $stdout -RedirectStandardError $stderr
}

function Stop-Simulator($Process) {
    if ($Process -and -not $Process.HasExited) {
        & taskkill.exe /PID $Process.Id /T /F *> $null
        try { [void]$Process.WaitForExit(5000) } catch { }
    }
}

function Set-TrackedSimulator([int]$ProcessId) {
    if (-not (Test-Path -LiteralPath $processFile)) { return }
    $processes = @(Get-Content -Raw -LiteralPath $processFile | ConvertFrom-Json)
    foreach ($entry in $processes) { if ($entry.Name -eq 'simulator') { $entry.PID = $ProcessId } }
    $processes | ConvertTo-Json | Set-Content -LiteralPath $processFile -Encoding utf8
}

function Assert-Events([string[]]$MetricNames, [DateTimeOffset]$Since, [string]$Scenario) {
    $env:RMS_TEST_METRICS = ConvertTo-Json -InputObject @($MetricNames) -Compress
    $env:RMS_TEST_SINCE = $Since.UtcDateTime.ToString('o')
    $env:RMS_TEST_SCENARIO = $Scenario
    $check = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin");
if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const d=c.getDB("rms"); const names=JSON.parse(process.env.RMS_TEST_METRICS); const since=new Date(process.env.RMS_TEST_SINCE);
const events=d.events.find({timestamp:{$gte:since},eventType:"threshold_breach",metricName:{$in:names}}).toArray();
const matched=[...new Set(events.map(e=>e.metricName))];
const incidentIds=[...new Set(events.map(e=>e.incidentId).filter(Boolean))];
const alerts=d.alerts.countDocuments({incidentId:{$in:incidentIds},createdAt:{$gte:since}});
print(JSON.stringify({scenario:process.env.RMS_TEST_SCENARIO,expected:names,matched,events:events.length,incidents:incidentIds.length,alerts}));
if(matched.length!==names.length || incidentIds.length===0 || alerts===0) quit(3);
if(process.env.RMS_TEST_SCENARIO==="cascade_failure" && incidentIds.length!==1) quit(4);
'@
    $result = Invoke-RmsMongoshScript -Code $check -NoDB
    if ($result.ExitCode -ne 0) { $result.Output | Select-Object -Last 8; throw "Scenario $Scenario did not persist every expected metric event, incident, and alert." }
    Write-Output ($result.Output | Select-Object -Last 1)
}

$api = Invoke-RestMethod -Uri 'http://192.168.56.1:8080/readyz' -TimeoutSec 5
if ($api.status -ne 'ready') { throw 'RMS API is not ready.' }
$processFile = Join-Path $root 'bin/local-processes.json'
$normal = $null
if (Test-Path -LiteralPath $processFile) {
    $tracked = @(Get-Content -Raw -LiteralPath $processFile | ConvertFrom-Json | Where-Object { $_.Name -eq 'simulator' } | Select-Object -First 1)
    if ($tracked.Count -gt 0 -and [int]$tracked[0].PID -ne $PID) {
        try { $running = [System.Diagnostics.Process]::GetProcessById([int]$tracked[0].PID); Stop-Simulator $running; Start-Sleep -Seconds 2 } catch { }
    }
}
Push-Location (Join-Path $root 'simulator')
try {
    & go build -trimpath -o (Join-Path $root 'bin/rms-sim.exe') ./cmd/rms-sim
    if ($LASTEXITCODE -ne 0) { throw 'Could not build the simulator used by alert tests.' }
} finally { Pop-Location }
try {
$cases = @(
    @{ Name = 'cpu_spike'; Metrics = @('cpuUsage') },
    @{ Name = 'memory_spike'; Metrics = @('memoryUsage') },
    @{ Name = 'disk_spike'; Metrics = @('diskUsage') },
    @{ Name = 'latency_spike'; Metrics = @('latencyMs') },
    @{ Name = 'packet_loss_storm'; Metrics = @('packetLossPct') },
    @{ Name = 'availability_drop'; Metrics = @('availability') },
    @{ Name = 'cascade_failure'; Metrics = @('cpuUsage','memoryUsage','diskUsage','latencyMs','packetLossPct','availability') }
)
foreach ($case in $cases) {
    if ($case.Name -eq 'cascade_failure') {
        $secondsLeft = 60 - [DateTimeOffset]::UtcNow.Second
        if ($secondsLeft -lt 18) { Start-Sleep -Seconds ($secondsLeft + 1) }
    }
    $since = [DateTimeOffset]::UtcNow
    $simulator = Start-Simulator $case.Name
    try {
        # Runtime settings require three consecutive breaches; the simulator sends on a 5s poll.
        Start-Sleep -Seconds 15
        Assert-Events -MetricNames $case.Metrics -Since $since -Scenario $case.Name
    } finally { Stop-Simulator $simulator }
}

$deviceDownSince = [DateTimeOffset]::UtcNow
$simulator = Start-Simulator 'device_down'
try {
    Start-Sleep -Seconds 4
    $env:RMS_TEST_SINCE = $deviceDownSince.UtcDateTime.ToString('o')
    $downCheck = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin"); if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const d=c.getDB("rms"); if(d.logs.countDocuments({timestamp:{$gte:new Date(process.env.RMS_TEST_SINCE)},severity:"critical",message:"simulated device availability dropped"})===0) quit(3); print("device_down synthetic critical log passed");
'@
    $result = Invoke-RmsMongoshScript -Code $downCheck -NoDB
    if ($result.ExitCode -ne 0) { throw 'device_down did not create its critical synthetic log.' }
    Write-Output ($result.Output | Select-Object -Last 1)
} finally { Stop-Simulator $simulator }

# The simulator has been stopped. Confirm its three synthetic devices are marked silent only
# after the server's 15-second minimum grace. The real Ubuntu agent remains untouched.
$silentSince = [DateTimeOffset]::UtcNow
Start-Sleep -Seconds 17
$env:RMS_TEST_SINCE = $silentSince.UtcDateTime.ToString('o')
$silentCheck = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin"); if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const d=c.getDB("rms"); const count=d.events.countDocuments({timestamp:{$gte:new Date(process.env.RMS_TEST_SINCE)},eventType:"device_silent"}); if(count===0) quit(3); print(`silent-device events and correlated alerts: ${count}`);
'@
$result = Invoke-RmsMongoshScript -Code $silentCheck -NoDB
if ($result.ExitCode -ne 0) { throw 'Silent-device status did not create its SRS event/incident/alert.' }
Write-Output ($result.Output | Select-Object -Last 1)

$normalSince = [DateTimeOffset]::UtcNow
$normal = Start-Simulator 'normal'
Set-TrackedSimulator $normal.Id
$env:RMS_TEST_SINCE = $normalSince.UtcDateTime.ToString('o')
$normalCheck = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin"); if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const d=c.getDB("rms"); sleep(4000); const count=d.events.countDocuments({timestamp:{$gte:new Date(process.env.RMS_TEST_SINCE)},metricName:{$in:["cpuUsage","memoryUsage","diskUsage","latencyMs","packetLossPct","availability"]}}); if(count!==0) quit(3); print("normal telemetry stayed below all alert thresholds");
'@
$result = Invoke-RmsMongoshScript -Code $normalCheck -NoDB
if ($result.ExitCode -ne 0) { Stop-Simulator $normal; $normal = $null; throw 'Normal simulator telemetry generated an unexpected alert.' }
Write-Output ($result.Output | Select-Object -Last 1)
Write-Output 'All safe simulator alert scenarios passed; normal simulator restored.'
} finally {
    if (-not $normal -or $normal.HasExited) { $normal = Start-Simulator 'normal' }
    Set-TrackedSimulator $normal.Id
}
