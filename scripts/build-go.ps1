param([string]$OutputDirectory = (Join-Path (Split-Path -Parent $PSScriptRoot) 'bin'))
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$go = 'C:\Program Files\Go\bin\go.exe'
if (-not (Test-Path -LiteralPath $go)) { $command = Get-Command go -ErrorAction Stop; $go = $command.Source }
New-Item -ItemType Directory -Path $OutputDirectory -Force | Out-Null
$oldOS = $env:GOOS; $oldArch = $env:GOARCH
try {
    $env:GOOS = 'linux'
    foreach ($arch in @('amd64', 'arm64')) {
        $env:GOARCH = $arch
        $target = Join-Path $OutputDirectory (Join-Path 'linux' $arch)
        New-Item -ItemType Directory -Path $target -Force | Out-Null
        foreach ($item in @(
            @{ Module='backend'; Package='./cmd/api'; Name='rms-api' },
            @{ Module='agent'; Package='./cmd/rms-agent'; Name='rms-agent' },
            @{ Module='simulator'; Package='./cmd/rms-sim'; Name='rms-sim' }
        )) {
            Push-Location (Join-Path $root $item.Module)
            try {
                & $go build -trimpath -ldflags '-s -w' -o (Join-Path $target $item.Name) $item.Package
                if ($LASTEXITCODE -ne 0) { throw "Go build failed for $($item.Name) ($arch)." }
            } finally { Pop-Location }
        }
    }
} finally {
    $env:GOOS = $oldOS; $env:GOARCH = $oldArch
}
Write-Output "Built API, agent, and simulator for linux/amd64 and linux/arm64 under $OutputDirectory (no secrets emitted)."
