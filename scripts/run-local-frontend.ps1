$ErrorActionPreference = 'Stop'
Get-ChildItem Env:RMS_* -ErrorAction SilentlyContinue | ForEach-Object { Remove-Item ("Env:" + $_.Name) }
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location (Join-Path $root 'frontend')
try { & npm.cmd run dev } finally { Pop-Location }
