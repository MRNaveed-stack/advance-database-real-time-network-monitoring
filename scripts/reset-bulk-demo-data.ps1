$ErrorActionPreference = 'Stop'
foreach ($port in @(5173, 8080)) {
    $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
    if ($listeners.Count -gt 0) { throw "Stop the local RMS app before resetting bulk data (port $port is listening)." }
}
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$topologyPath = 'C:\rms-datasets\processed\rms-bulk-v1\topology.json'
if (-not (Test-Path -LiteralPath $topologyPath -PathType Leaf)) { throw 'Generated topology.json is missing; reset preflight cannot validate simulated links.' }
$env:RMS_BULK_TOPOLOGY_PATH = $topologyPath
$env:RMS_BULK_FIXTURE_PATH = Join-Path $root 'mongo\demos\13-bulk-demo-fixtures.js'
$env:RMS_BULK_FIXTURE_MODE = 'reset'
$code = 'const c=new Mongo(process.env.RMS_MONGODB_URI); db=c.getDB("rms"); load(process.env.RMS_BULK_FIXTURE_PATH);'
. (Join-Path $PSScriptRoot 'local-env.ps1')
$result = Invoke-RmsMongoshScript -Code $code -NoDB
foreach ($line in $result.Output) { Write-Output $line }
if ($result.ExitCode -ne 0) { throw 'Bulk-only reset was refused or failed; inspect the non-secret mongosh result above.' }
Write-Output 'Bulk-only reset complete. The live metrics collection and real device data were retained.'
