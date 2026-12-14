param(
    [string]$ReleaseId = (Get-Date -Format 'yyyyMMddHHmmss'),
    [switch]$SkipBuild,
    [switch]$SkipVerify
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
if ($ReleaseId -notmatch '^[A-Za-z0-9._-]{1,64}$') { throw 'ReleaseId may contain only letters, digits, dot, underscore, and dash.' }
. (Join-Path $PSScriptRoot 'load-env.ps1')
$terraform = Get-Command terraform -ErrorAction Stop
$aws = Get-Command aws -ErrorAction Stop
$prod = Join-Path $root 'infra/envs/prod'

if (-not $SkipBuild) {
    & (Join-Path $PSScriptRoot 'build.ps1') -ReleaseId $ReleaseId
    if ($LASTEXITCODE -ne 0) { throw 'Build or artifact upload failed.' }
}

$outputJson = & $terraform.Source "-chdir=$prod" output -json
if ($LASTEXITCODE -ne 0) { throw 'Terraform outputs are unavailable. Apply the reviewed plan before deployment.' }
$outputs = $outputJson | ConvertFrom-Json
$bucket = [string]$outputs.artifacts_bucket_name.value
$domain = [string]$outputs.dashboard_hostname.value
$dashboardUrl = [string]$outputs.dashboard_url.value
$instances = $outputs.instance_ids.value
if (-not $bucket -or -not $domain -or -not $instances.'mongo-01' -or -not $instances.'app-01') {
    throw 'Required deployment outputs are missing.'
}

function Invoke-SsmDeployment {
    param([string]$InstanceId, [string[]]$Commands, [string]$Role)
    $parameters = @{ commands = $Commands } | ConvertTo-Json -Compress
    $commandId = & $aws.Source ssm send-command --document-name AWS-RunShellScript --instance-ids $InstanceId --parameters $parameters --query Command.CommandId --output text
    if ($LASTEXITCODE -ne 0 -or -not $commandId) { throw "SSM deployment request failed for $Role." }
    for ($attempt = 0; $attempt -lt 60; $attempt++) {
        Start-Sleep -Seconds 5
        $status = & $aws.Source ssm get-command-invocation --command-id $commandId --instance-id $InstanceId --query Status --output text 2>$null
        if ($LASTEXITCODE -ne 0) { continue }
        if ($status -in @('Success', 'Failed', 'TimedOut', 'Cancelled', 'Cancelling')) { break }
    }
    if ($status -ne 'Success') { throw "SSM deployment did not succeed for $Role (status: $status). Remote output was withheld from this script." }
    Write-Output "Deployed $Role."
}

Invoke-SsmDeployment -InstanceId $instances.'mongo-01' -Role 'mongo-01' -Commands @("/usr/local/sbin/rms-deploy-mongo '$ReleaseId' '$bucket'")
Invoke-SsmDeployment -InstanceId $instances.'app-01' -Role 'app-01' -Commands @("/usr/local/sbin/rms-deploy-app '$ReleaseId' '$bucket' '$domain'")
foreach ($id in @('kali-01', 'linux-01', 'linux-02')) {
    Invoke-SsmDeployment -InstanceId $instances.$id -Role $id -Commands @("/usr/local/sbin/rms-deploy-agent '$ReleaseId' '$bucket' '$dashboardUrl'")
}
Invoke-SsmDeployment -InstanceId $instances.'sim-01' -Role 'sim-01' -Commands @("/usr/local/sbin/rms-deploy-simulator '$ReleaseId' '$bucket' '$dashboardUrl'")

if (-not $SkipVerify) {
    & (Join-Path $PSScriptRoot 'verify.ps1')
    if ($LASTEXITCODE -ne 0) { throw 'Post-deployment verification failed.' }
}
Write-Output "Deployment completed for release $ReleaseId."
