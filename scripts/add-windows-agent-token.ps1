$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$envFile = Join-Path $root '.env.local'
if (-not (Test-Path -LiteralPath $envFile -PathType Leaf)) { throw 'Missing .env.local. Run scripts/prepare-local-env.ps1 first.' }
& git -C $root check-ignore -q .env.local
if ($LASTEXITCODE -ne 0) { throw '.env.local is not git-ignored; refusing to write an ingest token.' }
$lines = [IO.File]::ReadAllLines($envFile)
$index = -1
for ($i = 0; $i -lt $lines.Length; $i++) {
    if ($lines[$i].StartsWith('RMS_DEVICE_TOKENS_JSON=')) { $index = $i; break }
}
if ($index -lt 0) { throw 'RMS_DEVICE_TOKENS_JSON is missing from .env.local.' }
$tokens = $lines[$index].Substring('RMS_DEVICE_TOKENS_JSON='.Length) | ConvertFrom-Json
if (-not $tokens.PSObject.Properties['windows-01']) {
    $bytes = [byte[]]::new(32)
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    $token = [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
    $tokens | Add-Member -NotePropertyName 'windows-01' -NotePropertyValue $token
    $lines[$index] = 'RMS_DEVICE_TOKENS_JSON=' + ($tokens | ConvertTo-Json -Compress)
    [IO.File]::WriteAllLines($envFile, $lines, [Text.UTF8Encoding]::new($false))
}
Write-Output 'windows-01 ingest token is configured in git-ignored .env.local.'
