$ErrorActionPreference = 'Stop'
$repo = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$envFile = Join-Path $repo '.env.local'

if (-not (Test-Path $envFile)) {
    & git -C $repo check-ignore -q .env.local
    if ($LASTEXITCODE -ne 0) { throw '.env.local is not git-ignored; refusing to write local secrets.' }
} else {
    throw '.env.local already exists; refusing to overwrite it.'
}

function New-Token {
    $bytes = [byte[]]::new(32)
    $rng = [System.Security.Cryptography.RandomNumberGenerator]::Create()

    try {
        $rng.GetBytes($bytes)
    }
    finally {
        $rng.Dispose()
    }

    return [Convert]::ToBase64String($bytes).TrimEnd('=').Replace('+', '-').Replace('/', '_')
}

$email = Read-Host 'Dashboard admin email' 
if ([string]::IsNullOrWhiteSpace($email)) { $email = 'admin@rms.local' }
if ($email -notmatch '^[^\s@]+@[^\s@]+\.[^\s@]+$') { throw 'Enter a valid dashboard email address.' }
$passwordSecure = Read-Host 'Choose dashboard password (12+ characters; hidden input)' -AsSecureString
$passwordBstr = [IntPtr]::Zero
$passwordPlain = $null
$tempGo = Join-Path $env:TEMP ('rms-bcrypt-' + [guid]::NewGuid().ToString('N') + '.go')
$adminHash = $null
try {
    $passwordBstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($passwordSecure)
    $passwordPlain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($passwordBstr)
    $passwordBytes = [Text.Encoding]::UTF8.GetByteCount($passwordPlain)
    if ($passwordBytes -lt 12 -or $passwordBytes -gt 72) { throw 'Dashboard password must be 12 to 72 UTF-8 bytes.' }
    $goSource = @'
package main
import (
  "bufio"
  "fmt"
  "os"
  "strings"
  "golang.org/x/crypto/bcrypt"
)
func main() {
  p, err := bufio.NewReader(os.Stdin).ReadString('\n')
  if err != nil && len(p) == 0 { os.Exit(2) }
  p = strings.TrimRight(p, "\r\n")
  h, err := bcrypt.GenerateFromPassword([]byte(p), bcrypt.DefaultCost)
  if err != nil { os.Exit(3) }
  _, _ = fmt.Fprintln(os.Stdout, string(h))
}
'@
    [IO.File]::WriteAllText($tempGo, $goSource, [Text.UTF8Encoding]::new($false))
    $start = [Diagnostics.ProcessStartInfo]::new()
    $start.FileName = (Get-Command go -ErrorAction Stop).Source
    $start.Arguments = 'run ' + ('"' + $tempGo + '"')
    $start.WorkingDirectory = Join-Path $repo 'backend'
    $start.UseShellExecute = $false
    $start.RedirectStandardInput = $true
    $start.RedirectStandardOutput = $true
    $start.RedirectStandardError = $true
    $proc = [Diagnostics.Process]::new()
    $proc.StartInfo = $start
    [void]$proc.Start()
    $proc.StandardInput.WriteLine($passwordPlain)
    $proc.StandardInput.Close()
    $adminHash = $proc.StandardOutput.ReadToEnd().Trim()
    $null = $proc.StandardError.ReadToEnd()
    $proc.WaitForExit()
    if ($proc.ExitCode -ne 0 -or $adminHash -notmatch '^\$2[aby]\$') { throw 'Could not hash dashboard password.' }
} finally {
    if ($passwordBstr -ne [IntPtr]::Zero) { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($passwordBstr) }
    $passwordPlain = $null
    $passwordSecure = $null
    Remove-Item -LiteralPath $tempGo -Force -ErrorAction SilentlyContinue
}

$rootPassword = New-Token
$appPassword = New-Token
$backupPassword = New-Token
$readPassword = New-Token
$deviceTokens = @{
    'kali-01' = New-Token
    'linux-01' = New-Token
    'linux-02' = New-Token
    'sim-01' = New-Token
    'windows-01' = New-Token
}
$deviceTokensJson = $deviceTokens | ConvertTo-Json -Compress
$mongoUri = "mongodb://rmsApp:$appPassword@127.0.0.1:27017/rms?authSource=rms&replicaSet=rs0"
$values = @(
    "RMS_MONGO_ROOT_USER=rmsRoot",
    "RMS_MONGO_ROOT_PASSWORD=$rootPassword",
    "RMS_MONGO_APP_PASSWORD=$appPassword",
    "RMS_MONGO_BACKUP_PASSWORD=$backupPassword",
    "RMS_MONGO_READONLY_PASSWORD=$readPassword",
    "RMS_MONGODB_URI=$mongoUri",
    'RMS_MONGODB_DATABASE=rms',
    'RMS_LISTEN_ADDR=192.168.56.1:8080',
    'RMS_ALLOWED_ORIGIN=',
    'RMS_POLLING_INTERVAL=1s',
    'RMS_CONSECUTIVE_BREACHES=3',
    ('RMS_SIMULATED_DEVICE_IDS=router-01,switch-01,server-01,' + ((1..19 | ForEach-Object { 'bulk-sim-{0:D2}' -f $_ }) -join ',')),
    "RMS_DEVICE_TOKENS_JSON=$deviceTokensJson",
    "RMS_JWT_SECRET=$(New-Token)$(New-Token)",
    "RMS_ADMIN_EMAIL=$email",
    "RMS_ADMIN_PASSWORD_HASH=$adminHash",
    'RMS_ADMIN_NAME=RMS Local Administrator'
)
[IO.File]::WriteAllLines($envFile, $values, [Text.UTF8Encoding]::new($false))

$acl = Get-Acl -LiteralPath $envFile
$acl.SetAccessRuleProtection($true, $false)
foreach ($existingRule in @($acl.Access)) { [void]$acl.RemoveAccessRuleSpecific($existingRule) }
foreach ($sidText in @([Security.Principal.WindowsIdentity]::GetCurrent().User.Value, 'S-1-5-18')) {
    $sid = [Security.Principal.SecurityIdentifier]::new($sidText)
    $rule = [Security.AccessControl.FileSystemAccessRule]::new($sid, [Security.AccessControl.FileSystemRights]::FullControl, [Security.AccessControl.AccessControlType]::Allow)
    $acl.AddAccessRule($rule)
}
Set-Acl -LiteralPath $envFile -AclObject $acl
Write-Output "Created ignored, user-only local configuration for dashboard account $email. Password is stored only as a bcrypt hash."
