$ErrorActionPreference = 'Stop'
$scriptPath = Join-Path $PSScriptRoot 'setup-local-mongo.ps1'
$diagnostic = Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'
Remove-Item -LiteralPath $diagnostic -Force -ErrorAction SilentlyContinue
$powershell = Join-Path $env:SystemRoot 'System32/WindowsPowerShell/v1.0/powershell.exe'
$arguments = '-NoProfile -ExecutionPolicy Bypass -File "' + $scriptPath + '"'
$process = Start-Process -FilePath $powershell -ArgumentList $arguments -Verb RunAs -WindowStyle Hidden -Wait -PassThru
if ($process.ExitCode -ne 0) {
    Write-Output 'Elevated MongoDB setup failed. Review the non-secret setup error below.'
    if (Test-Path -LiteralPath $diagnostic) { Get-Content -LiteralPath $diagnostic }
    exit $process.ExitCode
}
Remove-Item -LiteralPath $diagnostic -Force -ErrorAction SilentlyContinue
Write-Output 'Elevated MongoDB setup completed successfully.'
