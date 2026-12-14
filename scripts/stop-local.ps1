
param([switch]$StopMongo)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path

$scriptNames = @(
    'run-local-api.ps1',
    'run-local-frontend.ps1',
    'run-local-simulator.ps1',
    'run-local-windows-agent.ps1'
)

function Get-RmsProcesses {
    $all = Get-CimInstance Win32_Process |
        Where-Object { $_.Name -eq 'powershell.exe' -and $_.CommandLine }

    $matches = @()

    foreach ($process in $all) {
        foreach ($scriptName in $scriptNames) {
            $scriptPath = Join-Path $root "scripts\$scriptName"

            if ($process.CommandLine.IndexOf(
                $scriptPath,
                [StringComparison]::OrdinalIgnoreCase
            ) -ge 0) {
                $matches += $process
                break
            }
        }
    }

    return $matches
}

$targets = @(Get-RmsProcesses)

foreach ($process in $targets) {
    Write-Output "Stopping PID $($process.ProcessId)..."
    & taskkill.exe /PID $process.ProcessId /T /F

    if ($LASTEXITCODE -ne 0) {
        Write-Warning "Could not stop PID $($process.ProcessId)."
    }
}

Start-Sleep -Seconds 2

$remaining = @(Get-RmsProcesses)

if ($remaining.Count -gt 0) {
    $remaining | Select-Object ProcessId, CommandLine | Format-List
    throw 'RMS shutdown incomplete. Do not start another instance.'
}

$pidFile = Join-Path $root 'bin/local-processes.json'
if (Test-Path -LiteralPath $pidFile) {
    Remove-Item -LiteralPath $pidFile -Force
}

if ($StopMongo) {
    $principal = [Security.Principal.WindowsPrincipal][Security.Principal.WindowsIdentity]::GetCurrent()

    if (-not $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)) {
        throw 'Use an elevated PowerShell window with -StopMongo to stop MongoDB.'
    }

    Stop-Service -Name MongoDB -Force
    Write-Output 'RMS processes and MongoDB stopped.'
}
else {
    Write-Output 'All RMS processes stopped. MongoDB remains running.'
}
