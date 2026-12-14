$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$deviceTokens = $env:RMS_DEVICE_TOKENS_JSON | ConvertFrom-Json
$ingestToken = $deviceTokens.'windows-01'
if (-not $ingestToken) { throw 'windows-01 ingest token is not configured.' }
Get-ChildItem Env:RMS_* | ForEach-Object { Remove-Item ("Env:" + $_.Name) }
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$env:RMS_API_URL = 'http://192.168.56.1:8080'
$env:RMS_INGEST_TOKEN = $ingestToken
$env:RMS_DEVICE_ID = 'windows-01'
$env:RMS_DEVICE_NAME = 'Windows Host'
$env:RMS_DEVICE_TYPE = 'server'
$env:RMS_POLL_INTERVAL = '1s'
$env:RMS_INTERFACE_CIDRS = '192.168.56.1/32'
$env:RMS_SPOOL_PATH = Join-Path $root 'bin/windows-agent-spool.jsonl'
$env:GOMAXPROCS = '2'
& (Join-Path $root 'bin/rms-agent.exe')
exit $LASTEXITCODE
