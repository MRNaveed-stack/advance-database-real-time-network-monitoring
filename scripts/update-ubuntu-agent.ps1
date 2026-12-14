param(
    [string]$Target = 'vboxuser@192.168.56.10',
    [string]$KeyPath = (Join-Path $env:USERPROFILE '.ssh\rms_ubuntu_ed25519')
)

$ErrorActionPreference = 'Stop'
if (-not (Test-Path -LiteralPath $KeyPath -PathType Leaf)) { throw 'The dedicated RMS SSH private key is missing.' }
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$binary = Join-Path $repoRoot 'bin/rms-agent-linux-amd64'
$ssh = (Get-Command ssh -ErrorAction Stop).Source
$scp = (Get-Command scp -ErrorAction Stop).Source
$oldGOOS, $oldGOARCH, $oldCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
    $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
    Push-Location (Join-Path $repoRoot 'agent')
    try {
        & go build -trimpath -ldflags '-s -w' -o $binary ./cmd/rms-agent
        if ($LASTEXITCODE -ne 0) { throw 'Ubuntu RMS agent build failed.' }
    } finally { Pop-Location }
} finally {
    $env:GOOS = $oldGOOS; $env:GOARCH = $oldGOARCH; $env:CGO_ENABLED = $oldCGO
}

& $scp -q -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $binary "${Target}:/tmp/rms-agent-next"
if ($LASTEXITCODE -ne 0) { throw 'Could not transfer the updated agent binary to Ubuntu.' }
$remote = 'set -eu; sudo systemctl stop rms-agent; sudo sed -i ''/^RMS_LOG_PATHS=/d'' /etc/rms-agent/runtime.env; sudo install -d -o root -g root -m 0755 /etc/systemd/system/rms-agent.service.d; echo ''[Service]'' | sudo tee /etc/systemd/system/rms-agent.service.d/10-rms-local-privacy.conf >/dev/null; echo ''Environment=RMS_LOG_PATHS='' | sudo tee -a /etc/systemd/system/rms-agent.service.d/10-rms-local-privacy.conf >/dev/null; echo ''Environment=RMS_INTERFACE_CIDRS=192.168.56.10/32'' | sudo tee -a /etc/systemd/system/rms-agent.service.d/10-rms-local-privacy.conf >/dev/null; sudo systemctl daemon-reload; sudo install -o root -g root -m 0755 /tmp/rms-agent-next /usr/local/bin/rms-agent; rm -f /tmp/rms-agent-next; sudo systemctl restart rms-agent; sudo systemctl is-active --quiet rms-agent; echo ''Ubuntu RMS agent updated; log collection opt-in and disabled; queued log batches retained locally; host-only interface scope active'''
Write-Output "Updating only the RMS agent service on $Target. This disables Linux log collection and limits interface metrics to 192.168.56.10. Enter the Ubuntu sudo password at the SSH prompt if requested."
& $ssh -tt -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $Target $remote
if ($LASTEXITCODE -ne 0) { throw 'Ubuntu RMS agent restart or health check failed.' }
