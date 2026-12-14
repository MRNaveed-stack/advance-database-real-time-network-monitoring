param([string]$Scenario = 'normal')
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$tokens = $env:RMS_DEVICE_TOKENS_JSON | ConvertFrom-Json
$simToken = $tokens.'sim-01'
Get-ChildItem Env:RMS_* | ForEach-Object { Remove-Item ("Env:" + $_.Name) }
$env:RMS_API_URL = 'http://192.168.56.1:8080'
$env:RMS_INGEST_TOKEN = $simToken
$env:RMS_POLL_INTERVAL = '5s'
$env:RMS_METRIC_INTERVAL = if ($Scenario -eq 'normal') { '60s' } else { '1s' }
$env:RMS_SCENARIO = $Scenario
$env:GOMAXPROCS = '2'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
& (Join-Path $root 'bin/rms-sim.exe')
exit $LASTEXITCODE
