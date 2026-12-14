param([switch]$Approved)
$ErrorActionPreference = 'Stop'
if (-not $Approved) {
    throw 'Terraform apply requires explicit user approval. Review the plan, then rerun with -Approved only after approval.'
}
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. (Join-Path $PSScriptRoot 'load-env.ps1')
$confirm = Read-Host 'Type APPLY to apply the reviewed production plan'
if ($confirm -cne 'APPLY') { throw 'Apply cancelled.' }
$terraform = Get-Command terraform -ErrorAction Stop

# Create remote state infrastructure first; this script is guarded and is never run by planning.
$bootstrapChdir = "-chdir=" + (Join-Path $root 'infra/bootstrap')
& $terraform.Source $bootstrapChdir apply -input=false -auto-approve
if ($LASTEXITCODE -ne 0) { throw 'Terraform bootstrap apply failed.' }
& (Join-Path $PSScriptRoot 'infra-init.ps1') -UseRemoteState
$productionChdir = "-chdir=" + (Join-Path $root 'infra/envs/prod')
& $terraform.Source $productionChdir apply -input=false -auto-approve
if ($LASTEXITCODE -ne 0) { throw 'Terraform production apply failed.' }


