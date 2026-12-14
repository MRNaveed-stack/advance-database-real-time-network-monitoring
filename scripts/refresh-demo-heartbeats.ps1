param([switch]$Apply)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location $repoRoot
try {
    $env:RMS_DEMO_MODE = if ($Apply) { 'apply' } else { 'preview' }
    $shell = @'
const c = new Mongo("mongodb://127.0.0.1:27017/admin");
if (!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER, process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
db = c.getDB("rms");
load("mongo/demos/12-refresh-demo-heartbeats.js");
'@
    $result = Invoke-RmsMongoshScript -Code $shell -NoDB
    $result.Output
    if ($result.ExitCode -ne 0) { throw 'Demo heartbeat refresh did not complete. Review the safe diagnostic output above.' }
}
finally {
    Pop-Location
    [Environment]::SetEnvironmentVariable('RMS_DEMO_MODE', $null, 'Process')
}
