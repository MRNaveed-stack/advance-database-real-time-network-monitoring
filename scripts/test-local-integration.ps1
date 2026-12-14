$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location (Join-Path $root 'backend')
try {
    & go test ./... -count=1
    if ($LASTEXITCODE -ne 0) { throw 'Backend unit or MongoDB integration tests failed.' }
} finally { Pop-Location }
