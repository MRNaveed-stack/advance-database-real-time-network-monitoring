param([switch]$UseRemoteState)
$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. (Join-Path $PSScriptRoot 'load-env.ps1')
$terraform = Get-Command terraform -ErrorAction Stop
$bootstrap = Join-Path $root 'infra/bootstrap'
$production = Join-Path $root 'infra/envs/prod'
$bootstrapChdir = "-chdir=$bootstrap"
$productionChdir = "-chdir=$production"

& $terraform.Source $bootstrapChdir init -backend=false -input=false
if ($LASTEXITCODE -ne 0) { throw 'Bootstrap Terraform init failed.' }

if ($UseRemoteState) {
    $bucket = (& $terraform.Source $bootstrapChdir output -raw state_bucket_name).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $bucket) { throw 'Bootstrap outputs are missing; apply bootstrap only after approval first.' }
    $lockTable = (& $terraform.Source $bootstrapChdir output -raw lock_table_name).Trim()
    if ($LASTEXITCODE -ne 0 -or -not $lockTable) { throw 'Bootstrap lock-table output is missing.' }
    $backendFile = Join-Path $production 'backend.tf'
    @"
terraform {
  backend "s3" {
    bucket         = "$bucket"
    key            = "rms/prod/terraform.tfstate"
    region         = "$env:AWS_DEFAULT_REGION"
    dynamodb_table = "$lockTable"
    encrypt        = true
  }
}
"@ | Set-Content -Encoding utf8 -LiteralPath $backendFile
    & $terraform.Source $productionChdir init -reconfigure -input=false
} elseif (Test-Path -LiteralPath (Join-Path $production 'backend.tf')) {
    & $terraform.Source $productionChdir init -reconfigure -input=false
} else {
    & $terraform.Source $productionChdir init -reconfigure -backend=false -input=false
}
if ($LASTEXITCODE -ne 0) { throw 'Production Terraform init failed.' }


