param(
    [int]$DurationSeconds = 18,
    [string]$Target = 'vboxuser@192.168.56.10',
    [string]$KeyPath = (Join-Path $env:USERPROFILE '.ssh\rms_ubuntu_ed25519')
)

$ErrorActionPreference = 'Stop'
if ($DurationSeconds -lt 16 -or $DurationSeconds -gt 60) { throw 'DurationSeconds must be between 16 and 60 seconds.' }
if (-not (Test-Path -LiteralPath $KeyPath -PathType Leaf)) { throw 'The dedicated RMS SSH private key is missing.' }
$ssh = (Get-Command ssh -ErrorAction Stop).Source

# Schedule a failsafe start before stopping the agent. The regular path starts it
# after the selected duration and cancels the failsafe timer. sudo may prompt on
# the Ubuntu terminal; the password is never read or stored by this script.
$remote = 'set -eu; unit="rms-agent-restore-$(date +%s)"; sudo systemd-run --quiet --unit="$unit" --on-active=90s /bin/systemctl start rms-agent; sudo systemctl stop rms-agent; sleep ' + $DurationSeconds + '; sudo systemctl start rms-agent; sudo systemctl is-active --quiet rms-agent; sudo systemctl stop "$unit.timer" "$unit.service" || true; printf "Ubuntu RMS agent restored\n"'
Write-Output "Temporarily pausing telemetry from $Target for $DurationSeconds seconds to test the live silence alert. Enter the Ubuntu sudo password only at its SSH prompt."
& $ssh -tt -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $Target $remote
if ($LASTEXITCODE -ne 0) { throw 'The live silence alert test did not finish cleanly. A 90-second systemd failsafe is scheduled to restart rms-agent.' }
