param([switch]$Apply)
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$backendRoot = Join-Path $repoRoot 'backend'
$hashNames = @('RMS_DEMO_ADMIN_PASSWORD_HASH', 'RMS_DEMO_OPERATOR_PASSWORD_HASH', 'RMS_DEMO_VIEWER_PASSWORD_HASH')
$hashNames | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null, 'Process') }

function Get-DemoPasswordHash([string]$Label) {
    $secure = Read-Host "Set a 12+ character password for $Label (hidden input)" -AsSecureString
    $bstr = [IntPtr]::Zero
    $plain = $null
    try {
        $bstr = [Runtime.InteropServices.Marshal]::SecureStringToBSTR($secure)
        $plain = [Runtime.InteropServices.Marshal]::PtrToStringBSTR($bstr)
        $length = [Text.Encoding]::UTF8.GetByteCount($plain)
        if ($length -lt 12 -or $length -gt 72) { throw 'Password must be 12 to 72 UTF-8 bytes.' }
        $start = [Diagnostics.ProcessStartInfo]::new()
        $start.FileName = (Get-Command go -ErrorAction Stop).Source
        $start.Arguments = 'run ./cmd/hash-password'
        $start.WorkingDirectory = $backendRoot
        $start.UseShellExecute = $false
        $start.RedirectStandardInput = $true
        $start.RedirectStandardOutput = $true
        $start.RedirectStandardError = $true
        $process = [Diagnostics.Process]::new()
        $process.StartInfo = $start
        [void]$process.Start()
        $process.StandardInput.WriteLine($plain)
        $process.StandardInput.Close()
        $hash = $process.StandardOutput.ReadToEnd().Trim()
        $null = $process.StandardError.ReadToEnd()
        $process.WaitForExit()
        if ($process.ExitCode -ne 0 -or $hash -notmatch '^\$2[aby]\$') { throw 'Could not securely hash the demo user password.' }
        return $hash
    }
    finally {
        if ($bstr -ne [IntPtr]::Zero) { [Runtime.InteropServices.Marshal]::ZeroFreeBSTR($bstr) }
        $plain = $null
        $secure = $null
    }
}

Push-Location $repoRoot
try {
    if ($Apply) {
        $env:RMS_DEMO_ADMIN_PASSWORD_HASH = Get-DemoPasswordHash 'demo-admin@rms.local'
        $env:RMS_DEMO_OPERATOR_PASSWORD_HASH = Get-DemoPasswordHash 'demo-operator@rms.local'
        $env:RMS_DEMO_VIEWER_PASSWORD_HASH = Get-DemoPasswordHash 'demo-viewer@rms.local'
        $env:RMS_DEMO_MODE = 'apply'
    } else {
        $env:RMS_DEMO_MODE = 'preview'
    }
    $shell = @'
const c = new Mongo("mongodb://127.0.0.1:27017/admin");
if (!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER, process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
db = c.getDB("rms");
load("mongo/demos/11-seed-local-demo.js");
'@
    $result = Invoke-RmsMongoshScript -Code $shell -NoDB
    $result.Output
    if ($result.ExitCode -ne 0) { throw 'Demo data seed did not complete. Review the safe diagnostic output above.' }
}
finally {
    Pop-Location
    $hashNames | ForEach-Object { [Environment]::SetEnvironmentVariable($_, $null, 'Process') }
    [Environment]::SetEnvironmentVariable('RMS_DEMO_MODE', $null, 'Process')
}
