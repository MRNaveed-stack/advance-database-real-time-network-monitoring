param(
    [string]$Target = 'vboxuser@192.168.56.104',
    [string]$KeyPath = (Join-Path $env:USERPROFILE '.ssh\rms_ubuntu_ed25519')
)

$ErrorActionPreference = 'Stop'
$publicKeyPath = "$KeyPath.pub"
if (-not (Test-Path -LiteralPath $publicKeyPath -PathType Leaf)) {
    throw "Public key not found at $publicKeyPath. Generate the dedicated RMS key first."
}

$publicKey = (Get-Content -Raw -LiteralPath $publicKeyPath).Trim()
if ($publicKey -notmatch '^ssh-ed25519 [A-Za-z0-9+/=]+ [A-Za-z0-9._-]+$') {
    throw 'The dedicated public key has an unexpected format.'
}

$ssh = (Get-Command ssh -ErrorAction Stop).Source
$remote = "umask 077 && mkdir -p ~/.ssh && touch ~/.ssh/authorized_keys && (grep -qxF '$publicKey' ~/.ssh/authorized_keys || printf '%s\n' '$publicKey' >> ~/.ssh/authorized_keys) && chmod 700 ~/.ssh && chmod 600 ~/.ssh/authorized_keys"
Write-Output "Connecting to $Target. Enter the Ubuntu account password at the SSH prompt; it is not stored by this script."
& $ssh -o StrictHostKeyChecking=accept-new -o PreferredAuthentications=password -o PubkeyAuthentication=no $Target $remote
if ($LASTEXITCODE -ne 0) {
    throw 'SSH key installation failed. The SSH client error was not copied or stored.'
}

& $ssh -o BatchMode=yes -o IdentitiesOnly=yes -i $KeyPath $Target 'printf "SSH key access ready\n"'
if ($LASTEXITCODE -ne 0) {
    throw 'The key was installed, but key-only SSH verification failed.'
}
