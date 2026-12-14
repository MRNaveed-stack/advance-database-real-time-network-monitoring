function Import-RmsLocalEnv {
    $repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
    $file = Join-Path $repoRoot '.env.local'
    if (-not (Test-Path -LiteralPath $file)) { throw 'Missing .env.local. Run scripts/prepare-local-env.ps1 first.' }
    & git -C $repoRoot check-ignore -q .env.local
    if ($LASTEXITCODE -ne 0) { throw '.env.local is not ignored by Git; refusing to load it.' }
    foreach ($line in [IO.File]::ReadAllLines($file)) {
        if ([string]::IsNullOrWhiteSpace($line) -or $line.StartsWith('#')) { continue }
        $separator = $line.IndexOf('=')
        if ($separator -lt 1) { throw 'Invalid .env.local entry.' }
        $name = $line.Substring(0, $separator)
        $value = $line.Substring($separator + 1)
        if ($name -notmatch '^RMS_[A-Z0-9_]+$') { throw 'Unexpected variable name in .env.local.' }
        [Environment]::SetEnvironmentVariable($name, $value, 'Process')
    }
}

function Get-RmsMongoshPath {
    $command = Get-Command mongosh -ErrorAction SilentlyContinue
    if ($command) { return $command.Source }
    $candidates = @(
        (Join-Path $env:LOCALAPPDATA 'Programs/mongosh/mongosh.exe'),
        (Join-Path $env:ProgramFiles 'MongoDB/mongosh/mongosh.exe'),
        (Join-Path $env:ProgramFiles 'MongoDB/Server/8.0/bin/mongosh.exe')
    )
    foreach ($candidate in $candidates) { if (Test-Path -LiteralPath $candidate -PathType Leaf) { return $candidate } }
    throw 'mongosh.exe is not installed. Run scripts/install-local-prerequisites.ps1 as Administrator.'
}

function Invoke-RmsMongoshScript {
    param([Parameter(Mandatory)][string]$Code, [switch]$NoDB)
    $mongosh = Get-RmsMongoshPath
    $scriptPath = Join-Path $env:TEMP ('rms-shell-' + [guid]::NewGuid().ToString('N') + '.js')
    [IO.File]::WriteAllText($scriptPath, $Code, [Text.UTF8Encoding]::new($false))
    try {
        $arguments = @('--quiet')
        if ($NoDB) { $arguments += '--nodb' }
        $arguments += @('--file', $scriptPath)
        $oldErrorAction = $ErrorActionPreference
        try {
            $ErrorActionPreference = 'Continue'
            $output = @(& $mongosh @arguments 2>&1)
            $exitCode = $LASTEXITCODE
        } finally { $ErrorActionPreference = $oldErrorAction }
        $safeOutput = @($output | ForEach-Object {
            $line = [string]$_
            if ($line -match '(?i)password|secret|token|mongodb://|RMS_MONGO_') { '[redacted MongoDB shell output]' } else { $line }
        })
        return [pscustomobject]@{ ExitCode = $exitCode; Output = $safeOutput }
    } finally {
        Remove-Item -LiteralPath $scriptPath -Force -ErrorAction SilentlyContinue
    }
}
