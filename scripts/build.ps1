param(
    [string]$ReleaseId = (Get-Date -Format 'yyyyMMddHHmmss'),
    [switch]$SkipUpload
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
if ($ReleaseId -notmatch '^[A-Za-z0-9._-]{1,64}$') { throw 'ReleaseId may contain only letters, digits, dot, underscore, and dash.' }
. (Join-Path $PSScriptRoot 'load-env.ps1')

$stage = Join-Path $root (Join-Path 'bin/releases' $ReleaseId)
$goOutput = Join-Path $root (Join-Path 'bin/go-build' $ReleaseId)
$generatedRoot = [System.IO.Path]::GetFullPath((Join-Path $root 'bin')) + [System.IO.Path]::DirectorySeparatorChar
function Remove-GeneratedDirectory([string]$Path) {
    $resolved = [System.IO.Path]::GetFullPath($Path)
    if (-not $resolved.StartsWith($generatedRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
        throw 'Refusing to remove a path outside the generated bin directory.'
    }
    if (Test-Path -LiteralPath $resolved) { Remove-Item -LiteralPath $resolved -Recurse -Force }
}
Remove-GeneratedDirectory $stage
Remove-GeneratedDirectory $goOutput
New-Item -ItemType Directory -Path $stage -Force | Out-Null

& (Join-Path $PSScriptRoot 'build-go.ps1') -OutputDirectory $goOutput
if ($LASTEXITCODE -ne 0) { throw 'Cross-compilation failed.' }

foreach ($arch in @('amd64', 'arm64')) {
    foreach ($item in @(
        @{ Source = "backend/$($arch)/rms-api"; Target = "api/linux/$arch/rms-api" },
        @{ Source = "agent/$($arch)/rms-agent"; Target = "agent/linux/$arch/rms-agent" },
        @{ Source = "simulator/$($arch)/rms-sim"; Target = "simulator/linux/$arch/rms-sim" }
    )) {
        $source = Join-Path (Join-Path $goOutput 'linux') (Join-Path $arch (Split-Path -Leaf $item.Source))
        $target = Join-Path $stage $item.Target
        New-Item -ItemType Directory -Path (Split-Path -Parent $target) -Force | Out-Null
        Copy-Item -LiteralPath $source -Destination $target
    }
}

$checksumLines = foreach ($arch in @('amd64', 'arm64')) {
    foreach ($binary in @(
        "api/linux/$arch/rms-api",
        "agent/linux/$arch/rms-agent",
        "simulator/linux/$arch/rms-sim"
    )) {
        $path = Join-Path $stage ($binary -replace '/', [System.IO.Path]::DirectorySeparatorChar)
        $hash = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant()
        "$hash  $binary"
    }
}
if (@($checksumLines).Count -ne 6) { throw 'The SHA-256 manifest must contain all six API, agent, and simulator binaries.' }
Set-Content -LiteralPath (Join-Path $stage 'SHA256SUMS') -Value $checksumLines -Encoding ascii
foreach ($line in $checksumLines) {
    if ($line -notmatch '^([0-9a-f]{64})  (.+)$') { throw 'A generated checksum manifest entry is invalid.' }
    $path = Join-Path $stage ($Matches[2] -replace '/', [System.IO.Path]::DirectorySeparatorChar)
    $actualHash = (Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash.ToLowerInvariant()
    if ($actualHash -ne $Matches[1]) { throw 'A generated Go binary checksum did not verify.' }
}

$frontendStage = Join-Path $stage 'frontend'
New-Item -ItemType Directory -Path $frontendStage -Force | Out-Null
Push-Location (Join-Path $root 'frontend')
try {
    & npm run build
    if ($LASTEXITCODE -ne 0) { throw 'Frontend build failed.' }
} finally { Pop-Location }
Copy-Item -Path (Join-Path $root 'frontend/dist/*') -Destination $frontendStage -Recurse -Force

$mongoBundle = Join-Path $root (Join-Path 'bin/mongo-package' $ReleaseId)
Remove-GeneratedDirectory $mongoBundle
$mongoDirectory = Join-Path $mongoBundle 'mongo'
New-Item -ItemType Directory -Path (Join-Path $mongoDirectory 'init') -Force | Out-Null
New-Item -ItemType Directory -Path (Join-Path $mongoDirectory 'schema') -Force | Out-Null
Copy-Item -Path (Join-Path $root 'mongo/init/*') -Destination (Join-Path $mongoDirectory 'init') -Recurse -Force
Copy-Item -Path (Join-Path $root 'mongo/schema/*') -Destination (Join-Path $mongoDirectory 'schema') -Recurse -Force
$mongoZip = Join-Path $stage 'mongo/mongo-init.zip'
New-Item -ItemType Directory -Path (Split-Path -Parent $mongoZip) -Force | Out-Null
Compress-Archive -Path (Join-Path $mongoBundle 'mongo') -DestinationPath $mongoZip -Force

if (-not $SkipUpload) {
    $terraform = Get-Command terraform -ErrorAction Stop
    $prod = Join-Path $root 'infra/envs/prod'
    $bucket = (& $terraform.Source "-chdir=$prod" output -raw artifacts_bucket_name 2>$null).Trim()
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($bucket)) {
        throw 'Artifacts bucket output is unavailable. Create infrastructure only after reviewing and approving the Terraform plan.'
    }
    $aws = Get-Command aws -ErrorAction Stop
    & $aws.Source s3 sync $stage "s3://$bucket/releases/$ReleaseId" --delete --only-show-errors
    if ($LASTEXITCODE -ne 0) { throw 'Artifact upload failed.' }
    Write-Output "Built and uploaded release $ReleaseId (Go binaries, SHA-256 manifest, frontend, and Mongo init bundle)."
} else {
    Write-Output "Built local release $ReleaseId with verified SHA-256 manifest (upload skipped)."
}
