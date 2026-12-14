param(
    [string]$InitialTarget = 'vboxuser@192.168.56.104',
    [string]$FinalTarget = 'vboxuser@192.168.56.10',
    [string]$KeyPath = (Join-Path $env:USERPROFILE '.ssh\rms_ubuntu_ed25519')
)

$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$tokens = $env:RMS_DEVICE_TOKENS_JSON | ConvertFrom-Json
$linuxToken = $tokens.'linux-01'
Get-ChildItem Env:RMS_* | ForEach-Object { Remove-Item ("Env:" + $_.Name) }
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$ssh = (Get-Command ssh -ErrorAction Stop).Source
$scp = (Get-Command scp -ErrorAction Stop).Source
if (-not (Test-Path -LiteralPath $KeyPath -PathType Leaf)) { throw 'The dedicated RMS SSH private key is missing.' }
$hostIP = Get-NetIPAddress -AddressFamily IPv4 -IPAddress '192.168.56.1' -ErrorAction Stop
$adapter = Get-NetAdapter -InterfaceIndex $hostIP.InterfaceIndex -ErrorAction Stop
if ($adapter.InterfaceDescription -notmatch 'VirtualBox Host-Only') { throw '192.168.56.1 is not on the VirtualBox host-only adapter.' }

$preflight = 'set -eu; test "$(uname -s)" = Linux; test "$(uname -m)" = x86_64; . /etc/os-release; test "$ID" = ubuntu; ip -4 -o addr show dev enp0s3; ip -4 -o addr show dev enp0s8'
$check = & $ssh -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath -o ConnectTimeout=5 $InitialTarget $preflight
if ($LASTEXITCODE -ne 0 -or ($check -join "`n") -notmatch 'enp0s8.*10\.0\.3\.') { throw 'Ubuntu/NAT preflight failed; the VM was not changed.' }

$agentBinary = Join-Path $root 'bin/rms-agent-linux-amd64'
$oldGOOS, $oldGOARCH, $oldCGO = $env:GOOS, $env:GOARCH, $env:CGO_ENABLED
try {
    $env:GOOS = 'linux'; $env:GOARCH = 'amd64'; $env:CGO_ENABLED = '0'
    Push-Location (Join-Path $root 'agent')
    try { & go build -trimpath -ldflags '-s -w' -o $agentBinary ./cmd/rms-agent; if ($LASTEXITCODE -ne 0) { throw 'Ubuntu RMS agent build failed.' } }
    finally { Pop-Location }
} finally {
    $env:GOOS = $oldGOOS; $env:GOARCH = $oldGOARCH; $env:CGO_ENABLED = $oldCGO
}

$tempEnv = Join-Path $env:TEMP ('rms-agent-runtime-' + [guid]::NewGuid().ToString('N') + '.env')
$remoteScript = Join-Path $PSScriptRoot 'ubuntu-install-local-rms.sh'
$unit = Join-Path $root 'agent/systemd/rms-agent.service'
try {
    $runtime = @(
        'RMS_DEVICE_ID=linux-01',
        'RMS_DEVICE_NAME=Ubuntu host-only VM',
        'RMS_DEVICE_TYPE=vm',
        'RMS_API_URL=http://192.168.56.1:8080',
        "RMS_INGEST_TOKEN=$linuxToken",
        'RMS_POLL_INTERVAL=1s',
        'RMS_SPOOL_PATH=/var/lib/rms-agent/spool.jsonl'
    )
    [IO.File]::WriteAllLines($tempEnv, $runtime, [Text.UTF8Encoding]::new($false))
    $acl = Get-Acl -LiteralPath $tempEnv
    $acl.SetAccessRuleProtection($true, $false)
    foreach ($existingRule in @($acl.Access)) { [void]$acl.RemoveAccessRuleSpecific($existingRule) }
    $sid = [Security.Principal.WindowsIdentity]::GetCurrent().User
    $acl.AddAccessRule([Security.AccessControl.FileSystemAccessRule]::new($sid, [Security.AccessControl.FileSystemRights]::FullControl, [Security.AccessControl.AccessControlType]::Allow))
    Set-Acl -LiteralPath $tempEnv -AclObject $acl

    $uploads = @(
        @{ Source = $agentBinary; Destination = 'rms-agent' },
        @{ Source = $unit; Destination = 'rms-agent.service' },
        @{ Source = $remoteScript; Destination = 'rms-install-local-rms.sh' },
        @{ Source = $tempEnv; Destination = 'rms-runtime.env' }
    )
    foreach ($upload in $uploads) {
        & $scp -q -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $upload.Source "${InitialTarget}:/tmp/$($upload.Destination)"
        if ($LASTEXITCODE -ne 0) { throw 'Could not transfer an RMS installer file to the Ubuntu VM.' }
    }
    $remote = 'chmod 600 /tmp/rms-runtime.env && sudo bash /tmp/rms-install-local-rms.sh'
    Write-Output 'Installing the RMS agent and scheduling only the enp0s3 host-only address change. Enter the Ubuntu sudo password at the SSH prompt; this script does not store it.'
    & $ssh -tt -o IdentitiesOnly=yes -i $KeyPath $InitialTarget $remote
    if ($LASTEXITCODE -ne 0) { throw 'Ubuntu installer did not complete. No changes were made to any other VM.' }

    $reconnected = $false
    for ($i = 0; $i -lt 45; $i++) {
        & $ssh -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath -o ConnectTimeout=2 $FinalTarget 'printf "host-only-ssh-ready\n"' *> $null
        if ($LASTEXITCODE -eq 0) { $reconnected = $true; break }
        Start-Sleep -Seconds 1
    }
    if (-not $reconnected) { throw 'The VM did not return on 192.168.56.10. Use the VirtualBox console to inspect netplan; enp0s8 NAT was left on DHCP.' }
    $verify = 'set -eu; printf "host-only="; ip -4 -o addr show dev enp0s3 | awk "{print \$4}"; printf "nat="; ip -4 -o addr show dev enp0s8 | awk "{print \$4}"; printf "agent-enabled="; systemctl is-enabled rms-agent; printf "agent-active="; systemctl is-active rms-agent; test ! -e /etc/apt/sources.list.d/cdrom.sources'
    & $ssh -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $FinalTarget $verify
    if ($LASTEXITCODE -ne 0) { throw 'Ubuntu network, agent service, or stale apt-source verification failed.' }
} finally {
    Remove-Item -LiteralPath $tempEnv -Force -ErrorAction SilentlyContinue
}
