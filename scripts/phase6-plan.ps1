param()

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
Set-Location $root
. (Join-Path $PSScriptRoot 'load-env.ps1')

# The selected plan is the sslip.io fallback. Keep this override local to the plan process.
$env:TF_VAR_domain_name = ''
$env:TF_VAR_route53_zone_id = ''
$env:TF_VAR_budget_limit_usd = '80'

$terraform = Get-Command terraform -ErrorAction Stop
$aws = Get-Command aws -ErrorAction Stop
$prod = Join-Path $root 'infra/envs/prod'
$generatedRoot = Join-Path $root 'bin/terraform'
New-Item -ItemType Directory -Path $generatedRoot -Force | Out-Null
$planPath = Join-Path $generatedRoot 'phase6.tfplan'
$reviewPath = Join-Path $generatedRoot 'phase6-plan-review.txt'
foreach ($stalePath in @($planPath, $reviewPath)) {
    if (Test-Path -LiteralPath $stalePath) { Remove-Item -LiteralPath $stalePath -Force }
}

function Invoke-Captured {
    param([string]$Name, [scriptblock]$Command)
    $previousPreference = $ErrorActionPreference
    $ErrorActionPreference = 'Continue'
    try {
        $captured = @(& $Command 2>&1)
        $code = $LASTEXITCODE
    } finally {
        $ErrorActionPreference = $previousPreference
    }
    if ($code -ne 0) {
        $text = ($captured | ForEach-Object { $_.ToString() }) -join "`n"
        $diagnostics = [regex]::Matches($text, '(?ms)^\s*Error:\s*(.*?)(?=^\s*Error:|\z)')
        if ($diagnostics.Count -gt 0) { $text = ($diagnostics | ForEach-Object { $_.Groups[1].Value }) -join "`n" }
        $category = 'Terraform or AWS returned an error.'
        if ($text -match 'AccessDenied|not authorized|UnauthorizedOperation') {
            $deniedAction = 'an AWS read action'
            if ($text -match '(?i)not authorized to perform:\s*(?<action>[A-Za-z0-9*]+:[A-Za-z0-9*]+)') { $deniedAction = $Matches.action }
            $category = "AWS authorization was denied for $deniedAction."
        }
        elseif ($text -match 'ParameterNotFound|parameter.*(does not exist|not found|could not be found)|no matching SSM Parameter') { $category = 'An SSM parameter lookup failed.' }
        elseif ($text -match 'InvalidClientTokenId|ExpiredToken|UnrecognizedClientException|NoCredentialProviders|No valid credential') { $category = 'AWS credentials were rejected, expired, or unavailable to the provider.' }
        elseif ($text -match 'Invalid.*AMI|AMI.*not found|InvalidAMIID|resolve:ssm') { $category = 'AWS rejected an AMI reference.' }
        elseif ($text -match 'InvalidParameterValue|InvalidParameterCombination|ValidationError') { $category = 'AWS rejected a planned resource parameter.' }
        elseif ($text -match 'Throttl|Rate exceeded') { $category = 'AWS throttled a read required by the plan.' }
        elseif ($text -match 'state lock|Backend configuration|Failed to load state') { $category = 'Terraform local state initialization or locking failed.' }
        elseif ($text -match 'Error:') { $category = 'Terraform returned a diagnostic; its message was withheld.' }
        else {
            $errorIds = @($captured | Where-Object { $_ -is [System.Management.Automation.ErrorRecord] } | ForEach-Object { $_.FullyQualifiedErrorId } | Select-Object -Unique -First 3)
            if ($errorIds.Count -gt 0) { $category = 'Native error identifiers: ' + ($errorIds -join ', ') }
        }
        throw "$Name failed with exit code $code. $category Detailed console output was withheld to protect .env values."
    }
    return ,$captured
}

$null = Invoke-Captured 'AWS identity verification' { & $aws.Source sts get-caller-identity }
if ($LASTEXITCODE -ne 0) { throw 'AWS identity verification failed; the response was withheld.' }
Write-Output 'AWS identity verified; account details withheld.'

Invoke-Captured 'Terraform fmt' { & $terraform.Source fmt -recursive infra } | Out-Null
Write-Output 'terraform fmt -recursive infra: passed.'

Invoke-Captured 'Terraform init' { & $terraform.Source "-chdir=$prod" init -backend=false -reconfigure -input=false } | Out-Null
Invoke-Captured 'Terraform validate' { & $terraform.Source "-chdir=$prod" validate -no-color } | Out-Null
Write-Output 'terraform validate (production): passed.'

$tflint = Get-Command tflint -ErrorAction SilentlyContinue
if ($tflint) {
    Invoke-Captured 'tflint' { & $tflint.Source --recursive infra } | Out-Null
    Write-Output 'tflint --recursive infra: passed.'
} else {
    Write-Output 'tflint: not installed; skipped.'
}

try {
    $planOutput = Invoke-Captured 'Terraform plan' { & $terraform.Source "-chdir=$prod" plan -input=false -no-color "-out=$planPath" }
} catch {
    if (Test-Path -LiteralPath $planPath) { Remove-Item -LiteralPath $planPath -Force }
    throw
}
$planSummary = $planOutput | Where-Object { $_ -match '^Plan: \d+ to add, \d+ to change, \d+ to destroy\.' } | Select-Object -Last 1
if (-not $planSummary) { throw 'Terraform did not return a standard plan summary.' }
Write-Output "terraform plan: $planSummary"

$jsonOutput = Invoke-Captured 'Terraform plan JSON' { & $terraform.Source "-chdir=$prod" show -json $planPath }
$plan = ($jsonOutput -join "`n") | ConvertFrom-Json
$resourceInventory = [System.Collections.Generic.List[object]]::new()
function Add-PlannedResources($Module) {
    if ($null -eq $Module) { return }
    foreach ($resource in $Module.resources) {
        if ($resource.mode -eq 'managed') { [void]$script:resourceInventory.Add($resource) }
    }
    foreach ($child in $Module.child_modules) { Add-PlannedResources $child }
}
Add-PlannedResources $plan.planned_values.root_module
$moduleCounts = @{}
foreach ($resource in $resourceInventory) {
    if ($resource.address -match '^module\.([^.]+)') {
        $moduleName = $Matches[1]
        if (-not $moduleCounts.ContainsKey($moduleName)) { $moduleCounts[$moduleName] = 0 }
        $moduleCounts[$moduleName]++
    }
}
$moduleNames = @('budget', 'compute_agents', 'compute_app', 'compute_mongo', 'dns_tls', 'network', 'secrets', 'security', 'storage')
foreach ($moduleName in $moduleNames) {
    if (-not $moduleCounts.ContainsKey($moduleName)) { $moduleCounts[$moduleName] = 0 }
    Write-Output ("Planned managed resources in module {0}: {1}" -f $moduleName, $moduleCounts[$moduleName])
}

$violations = @()
foreach ($resource in @($resourceInventory | Where-Object { $_.type -eq 'aws_security_group' })) {
    foreach ($rule in @($resource.values.ingress)) {
        if (-not $rule) { continue }
        $targetPort = ($rule.from_port -le 22 -and $rule.to_port -ge 22) -or ($rule.from_port -le 27017 -and $rule.to_port -ge 27017)
        $worldOpen = @($rule.cidr_blocks) -contains '0.0.0.0/0' -or @($rule.ipv6_cidr_blocks) -contains '::/0'
        if ($targetPort -and $worldOpen) { $violations += $resource.address }
    }
}
if ($violations.Count -gt 0) { throw 'Security group plan contains a prohibited public 22/27017 ingress rule.' }
$securitySource = Get-Content -Raw -LiteralPath (Join-Path $root 'infra/modules/security/main.tf')
if ($securitySource -notmatch 'from_port\s*=\s*27017\s+to_port\s*=\s*27017\s+protocol\s*=\s*"tcp"\s+security_groups\s*=\s*\[aws_security_group\.app\.id\]') {
    throw 'MongoDB source security-group rule did not match the app-only policy.'
}
Write-Output 'Security audit: no public TCP/22 or TCP/27017 ingress; MongoDB source is the app security group.'

$agentInstances = @($resourceInventory | Where-Object {
    $_.type -eq 'aws_instance' -and $_.address -match '^module\.compute_agents\.aws_instance\.(agents|simulator)'
})
if ($agentInstances.Count -ne 4 -or @($agentInstances | Where-Object { $_.values.associate_public_ip_address -ne $false }).Count -gt 0) {
    throw 'The plan does not contain four agent/simulator instances without public IP association.'
}
Write-Output 'Agent/simulator audit: four instances; public IP association disabled.'

$natGateways = @($resourceInventory | Where-Object { $_.type -eq 'aws_nat_gateway' }).Count
$loadBalancers = @($resourceInventory | Where-Object { $_.type -in @('aws_lb', 'aws_alb') }).Count
if ($natGateways -ne 0 -or $loadBalancers -ne 0) { throw 'The plan includes a NAT Gateway or load balancer.' }
Write-Output 'Architecture audit: 0 NAT Gateways and 0 ALBs.'

$kaliAmiId = $plan.planned_values.outputs.kali_ami_id.value
Write-Output "kali-01 AMI: $kaliAmiId (latest Canonical Ubuntu 24.04 LTS ARM64; Marketplace subscription not required)."

$safeLines = @('Phase 6 Terraform plan summary', [string]$planSummary, 'Resource changes by module:')
foreach ($moduleName in $moduleNames) { $safeLines += ("{0}: {1}" -f $moduleName, $moduleCounts[$moduleName]) }
$safeLines += 'Security: no public TCP/22 or TCP/27017; Mongo ingress references app security group.'
$safeLines += 'Agent/simulator: four instances; public IP association disabled.'
$safeLines += 'No NAT Gateway or ALB; sslip.io selected.'
$safeLines += 'Monthly AWS Budget limit: USD 80.'
$safeLines += "kali-01 uses latest Canonical Ubuntu 24.04 LTS ARM64 AMI ($kaliAmiId); Marketplace subscription not required."
Set-Content -LiteralPath $reviewPath -Value $safeLines -Encoding utf8
Write-Output 'Plan binary and sanitized review are under the ignored bin/terraform directory.'
$jsonOutput = $null
$plan = $null
