param([int]$TimeoutSeconds = 180)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
. (Join-Path $PSScriptRoot 'load-env.ps1')
$terraform = Get-Command terraform -ErrorAction Stop
$prod = Join-Path $root 'infra/envs/prod'
$url = (& $terraform.Source "-chdir=$prod" output -raw dashboard_url).Trim()
if ($LASTEXITCODE -ne 0 -or -not $url) { throw 'Dashboard URL is unavailable from Terraform state.' }
$uri = [Uri]$url

$addresses = [System.Net.Dns]::GetHostAddresses($uri.DnsSafeHost)
if (-not $addresses -or $addresses.Count -eq 0) { throw 'Dashboard DNS did not resolve.' }

$http = [System.Net.HttpWebRequest]::Create("http://$($uri.DnsSafeHost)/")
$http.Method = 'GET'
$http.AllowAutoRedirect = $false
$redirect = $null
try { $redirect = $http.GetResponse() }
catch [System.Net.WebException] { $redirect = $_.Exception.Response }
if (-not $redirect) { throw 'HTTP redirect check returned no response.' }
$statusCode = [int]$redirect.StatusCode
$location = [string]$redirect.Headers['Location']
$redirect.Close()
if ($statusCode -notin @(301, 302, 307, 308) -or -not $location.StartsWith('https://', [System.StringComparison]::OrdinalIgnoreCase)) {
    throw 'HTTP did not redirect to HTTPS.'
}

$deadline = (Get-Date).AddSeconds($TimeoutSeconds)
$ready = $false
while ((Get-Date) -lt $deadline) {
    try {
        $health = Invoke-RestMethod -Uri "$url/healthz" -Method Get -TimeoutSec 10
        $readiness = Invoke-RestMethod -Uri "$url/readyz" -Method Get -TimeoutSec 10
        if ($health.status -eq 'ok' -and $readiness.status -eq 'ready') { $ready = $true; break }
    } catch { Start-Sleep -Seconds 5 }
}
if (-not $ready) { throw 'HTTPS health/readiness did not become ready before timeout.' }
Write-Output "Verified DNS, HTTP-to-HTTPS redirect, TLS certificate validation, /healthz, and /readyz at $url."
