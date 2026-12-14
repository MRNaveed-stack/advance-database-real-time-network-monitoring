param()

# Dot-source this script to load project settings into the current PowerShell session.
$envFile = Join-Path (Split-Path -Parent $PSScriptRoot) '.env'
if (-not (Test-Path -LiteralPath $envFile -PathType Leaf)) {
    throw 'Missing .env. Copy .env.example to .env and fill required variable names; do not share the file.'
}

$values = @{}
foreach ($line in Get-Content -LiteralPath $envFile) {
    if ($line -match '^\s*(?:#|$)') { continue }
    if ($line -match '^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=(.*)$') {
        $name = $Matches[1]
        $value = $Matches[2].Trim()
        if ($value.Length -ge 2 -and (($value.StartsWith('"') -and $value.EndsWith('"')) -or ($value.StartsWith("'") -and $value.EndsWith("'")))) {
            $value = $value.Substring(1, $value.Length - 2)
        }
        $values[$name] = $value
    }
}

$credentialAliases = @{
    AWS_ACCESS_KEY_ID = @('AWS_ACCESS_KEY_ID', 'ACCESS_KEY_ID')
    AWS_SECRET_ACCESS_KEY = @('AWS_SECRET_ACCESS_KEY', 'SECRET_ACCESS_KEY')
}
foreach ($target in $credentialAliases.Keys) {
    foreach ($candidate in $credentialAliases[$target]) {
        if ($values.ContainsKey($candidate) -and -not [string]::IsNullOrWhiteSpace($values[$candidate])) {
            $values[$target] = $values[$candidate]
            break
        }
    }
}

$required = @('AWS_ACCESS_KEY_ID', 'AWS_SECRET_ACCESS_KEY')
$missing = @($required | Where-Object { -not $values.ContainsKey($_) -or [string]::IsNullOrWhiteSpace($values[$_]) })
if ($missing.Count -gt 0) {
    throw ('Missing required .env variable names: ' + ($missing -join ', '))
}

foreach ($name in $values.Keys) {
    Set-Item -Path ("Env:" + $name) -Value $values[$name]
}
if (-not $env:AWS_DEFAULT_REGION) { $env:AWS_DEFAULT_REGION = 'ap-south-1' }
if (-not $env:PROJECT_NAME) { $env:PROJECT_NAME = 'rms' }
if (-not $env:ENVIRONMENT) { $env:ENVIRONMENT = 'prod' }
$env:TF_VAR_aws_region = $env:AWS_DEFAULT_REGION
$env:TF_VAR_project_name = $env:PROJECT_NAME
$env:TF_VAR_environment = $env:ENVIRONMENT
if ($env:ADMIN_EMAIL) { $env:TF_VAR_admin_email = $env:ADMIN_EMAIL }
if ($env:DOMAIN_NAME) { $env:TF_VAR_domain_name = $env:DOMAIN_NAME }
if ($env:ROUTE53_ZONE_ID) { $env:TF_VAR_route53_zone_id = $env:ROUTE53_ZONE_ID }
if ($env:ALLOWED_ADMIN_CIDR) { $env:TF_VAR_allowed_admin_cidr = $env:ALLOWED_ADMIN_CIDR }

$toolDirectories = @(
    'C:\Program Files\Go\bin',
    'C:\Program Files\nodejs',
    (Join-Path $env:LOCALAPPDATA 'Programs\Amazon\AWSCLIV2'),
    (Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Packages\Hashicorp.Terraform_Microsoft.Winget.Source_8wekyb3d8bbwe')
)
foreach ($directory in $toolDirectories) {
    if ((Test-Path -LiteralPath $directory) -and (($env:Path -split ';') -notcontains $directory)) {
        $env:Path = $env:Path + ';' + $directory
    }
}
Write-Output 'Project environment loaded (values withheld).'

# Add the Windows-installed Go and Node folders to the current PowerShell session, if needed.
$toolDirectories = @(
    'C:\Program Files\Go\bin',
    'C:\Program Files\nodejs',
    (Join-Path $env:LOCALAPPDATA 'Programs\Amazon\AWSCLIV2'),
    (Join-Path $env:LOCALAPPDATA 'Microsoft\WinGet\Packages\Hashicorp.Terraform_Microsoft.Winget.Source_8wekyb3d8bbwe')
)
foreach ($directory in $toolDirectories) {
    if ((Test-Path -LiteralPath $directory) -and (($env:Path -split ';') -notcontains $directory)) {
        $env:Path = $env:Path + ';' + $directory
    }
}
