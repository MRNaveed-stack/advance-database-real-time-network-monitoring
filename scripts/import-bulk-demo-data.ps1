param(
    [Parameter(Mandatory = $true)]
    [ValidateSet('Sample', 'Full')]
    [string]$Stage
)

$ErrorActionPreference = 'Stop'
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
$dataRoot = 'C:\rms-datasets'
$outputRoot = Join-Path $dataRoot 'processed\rms-bulk-v1'
$marker = 'rms-bulk-v1'
$topologyPath = Join-Path $outputRoot 'topology.json'
$mongoImportPath = Get-ChildItem 'C:\rms-backups\RMS-prechange-20261214-173824' -Filter mongoimport.exe -Recurse -File | Select-Object -First 1 -ExpandProperty FullName

if (-not $mongoImportPath) { throw 'MongoDB Database Tools mongoimport.exe was not found in the backup tools folder.' }
if ($Stage -eq 'Sample') {
    foreach ($port in @(5173, 8080)) {
        $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
        if ($listeners.Count -gt 0) { throw "Stop the local RMS app before replacing the reviewed sample (port $port is listening)." }
    }
} else {
    foreach ($port in @(5173, 8080)) {
        $listeners = @(Get-NetTCPConnection -State Listen -LocalPort $port -ErrorAction SilentlyContinue)
        if ($listeners.Count -eq 0) { throw "Start RMS and finish the sample dashboard review before Stage Full (port $port is not listening)." }
    }
}

. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$env:RMS_DATASET_ROOT = Join-Path $dataRoot 'sources'
$env:RMS_BULK_OUTPUT = $outputRoot
$builder = Join-Path $PSScriptRoot 'build-bulk-demo-dataset.mjs'
& node $builder $Stage.ToLowerInvariant()
if ($LASTEXITCODE -ne 0) { throw 'Bulk dataset generation failed; no database changes were made.' }
if (-not (Test-Path -LiteralPath $topologyPath)) { throw 'Generated topology file is missing; no database changes were made.' }
$env:RMS_BULK_TOPOLOGY_PATH = $topologyPath
$env:RMS_BULK_FIXTURE_SCRIPT = Join-Path $root 'mongo\demos\13-bulk-demo-fixtures.js'

function Invoke-BulkFixture([string]$Mode) {
    $env:RMS_BULK_FIXTURE_MODE = $Mode
    $code = 'const c=new Mongo(process.env.RMS_MONGODB_URI); db=c.getDB("rms"); load(process.env.RMS_BULK_FIXTURE_SCRIPT);'
    $result = Invoke-RmsMongoshScript -Code $code -NoDB
    foreach ($line in $result.Output) { Write-Output $line }
    if ($result.ExitCode -ne 0) { throw "MongoDB safe-fixture step '$Mode' failed. No secret-bearing output was retained." }
}

function Import-JsonLines([string]$Collection, [string]$FilePath) {
    if (-not (Test-Path -LiteralPath $FilePath -PathType Leaf)) { throw "Generated import file missing: $Collection." }
    $arguments = @(
        "--uri=$env:RMS_MONGODB_URI",
        '--db=rms',
        "--collection=$Collection",
        "--file=$FilePath",
        '--type=json',
        '--numInsertionWorkers=4',
        '--stopOnError'
    )
    $oldErrorAction = $ErrorActionPreference
    try {
        $ErrorActionPreference = 'Continue'
        $null = & $mongoImportPath @arguments 2>&1
        $exitCode = $LASTEXITCODE
    } finally { $ErrorActionPreference = $oldErrorAction }
    if ($exitCode -ne 0) { throw "mongoimport failed for $Collection. Import output was suppressed to protect connection credentials." }
    Write-Output "Imported $Collection from the generated synthetic dataset."
}

function Get-BulkCounts {
    $code = @'
const c=new Mongo(process.env.RMS_MONGODB_URI); const d=c.getDB("rms");
print(JSON.stringify({metrics:d.metrics_bulk_demo.countDocuments({"metadata.demoSeed":"rms-bulk-v1"}),queryCopy:d.metrics_query_demo.countDocuments({"metadata.demoSeed":"rms-bulk-v1"}),logs:d.logs.countDocuments({"fields.importId":"rms-bulk-v1"}),devices:d.devices.countDocuments({deviceId:/^bulk-sim-/,demoSeed:"rms-bulk-v1"})}));
'@
    $result = Invoke-RmsMongoshScript -Code $code -NoDB
    if ($result.ExitCode -ne 0) { throw 'Could not read the bulk-demo counts safely.' }
    $jsonLine = @($result.Output | Where-Object { $_ -match '^\{"metrics":' } | Select-Object -Last 1)
    if ($jsonLine.Count -ne 1) { throw 'Bulk-demo count output was not recognized.' }
    return ($jsonLine[0] | ConvertFrom-Json)
}

function Assert-GeneratedRows([string]$FileName, [long]$Expected) {
    $file = Join-Path $outputRoot $FileName
    if (-not (Test-Path -LiteralPath $file -PathType Leaf)) { throw "Generated file missing: $FileName" }
    $actual = (Get-Content -LiteralPath $file | Measure-Object).Count
    if ($actual -ne $Expected) { throw "Generated file row count mismatch for $FileName (expected $Expected, found $actual)." }
}

function Assert-RmsResponsive {
    try {
        $watch = [Diagnostics.Stopwatch]::StartNew()
        $ready = Invoke-RestMethod -Uri 'http://192.168.56.1:8080/readyz' -TimeoutSec 5
        $watch.Stop()
        if ($ready.status -ne 'ready' -or $watch.Elapsed.TotalSeconds -ge 5) { throw 'API readiness took too long or failed.' }
        $watch.Restart()
        $dashboard = Invoke-WebRequest -Uri 'http://127.0.0.1:5173/' -TimeoutSec 5 -UseBasicParsing
        $watch.Stop()
        if ($dashboard.StatusCode -ne 200 -or $watch.Elapsed.TotalSeconds -ge 5) { throw 'Dashboard request took too long or failed.' }
    } catch {
        throw 'RMS readiness or dashboard response failed during bulk import. Import stopped at the current collection; keep the partial data and inspect before retrying.'
    }
}

Write-Output "Stage $Stage writes only synthetic marker '$($marker)' records, two isolated metrics collections, and fixed bulk-sim fixtures."
Invoke-BulkFixture 'preflight'
$prefix = $Stage.ToLowerInvariant()
Assert-GeneratedRows ($prefix + '-metrics.jsonl') $(if ($Stage -eq 'Sample') { 1000 } else { 499000 })
Assert-GeneratedRows ($prefix + '-query-copy.jsonl') $(if ($Stage -eq 'Sample') { 53 } else { 26264 })
Assert-GeneratedRows ($prefix + '-logs.jsonl') $(if ($Stage -eq 'Sample') { 500 } else { 199500 })

if ($Stage -eq 'Sample') {
    Invoke-BulkFixture 'reset'
} else {
    Assert-RmsResponsive
    $before = Get-BulkCounts
    if ($before.metrics -ne 1000 -or $before.queryCopy -ne 53 -or $before.logs -ne 500 -or $before.devices -ne 19) {
        throw "Full stage requires the exact reviewed sample (1000 metrics, 53 query-copy docs, 500 logs, 19 devices); found $($before.metrics), $($before.queryCopy), $($before.logs), $($before.devices). No database changes were made. Reset and rerun Sample if the sample is partial or differs."
    }
    Write-Output 'Full stage will append the remaining 499,000 metrics, 26,264 query-copy metrics, and 199,500 logs. It does not reset or rewrite the reviewed sample.'
}

foreach ($item in @(
    @{ Collection = 'metrics_bulk_demo'; File = $prefix + '-metrics.jsonl' },
    @{ Collection = 'metrics_query_demo'; File = $prefix + '-query-copy.jsonl' },
    @{ Collection = 'logs'; File = $prefix + '-logs.jsonl' }
)) {
    Import-JsonLines $item.Collection (Join-Path $outputRoot $item.File)
    if ($Stage -eq 'Full') { Assert-RmsResponsive }
}
if ($Stage -eq 'Sample') { Invoke-BulkFixture 'seed' }

$checkCode = @'
const c=new Mongo(process.env.RMS_MONGODB_URI); const d=c.getDB("rms");
print(JSON.stringify({metrics:d.metrics_bulk_demo.countDocuments({"metadata.demoSeed":"rms-bulk-v1"}),queryCopy:d.metrics_query_demo.countDocuments({"metadata.demoSeed":"rms-bulk-v1"}),logs:d.logs.countDocuments({"fields.importId":"rms-bulk-v1"}),devices:d.devices.countDocuments({deviceId:/^bulk-sim-/,demoSeed:"rms-bulk-v1"}),interfaces:d.interfaces.countDocuments({deviceId:/^bulk-sim-/,demoSeed:"rms-bulk-v1"}),links:d.device_links.countDocuments({demoSeed:"rms-bulk-v1",isSimulated:true}),incidents:d.incidents.countDocuments({demoSeed:"rms-bulk-v1"})}));
'@
$countResult = Invoke-RmsMongoshScript -Code $checkCode -NoDB
foreach ($line in $countResult.Output) { Write-Output $line }
if ($countResult.ExitCode -ne 0) { throw 'Post-import count verification failed.' }
$countsLine = @($countResult.Output | Where-Object { $_ -match '^\{"metrics":' } | Select-Object -Last 1)
if ($countsLine.Count -ne 1) { throw 'Post-import counts could not be parsed.' }
$counts = $countsLine[0] | ConvertFrom-Json
if ($Stage -eq 'Sample') {
    if ($counts.metrics -ne 1000 -or $counts.queryCopy -ne 53 -or $counts.logs -ne 500 -or $counts.devices -ne 19) { throw 'Sample import did not produce its exact expected marked counts.' }
    Write-Output 'Sample import complete: 1,000 metrics, 53 query-copy documents, 500 logs, 19 simulated devices. Start RMS and inspect every dashboard page before running Stage Full.'
} else {
    if ($counts.metrics -ne 500000 -or $counts.queryCopy -ne 26317 -or $counts.logs -ne 200000 -or $counts.devices -ne 19) { throw 'Full import counts differ from 500,000 metrics, 26,317 query-copy documents, 200,000 logs, and 19 simulated devices. Stop and inspect before retrying.' }
    Write-Output 'Full import complete: 500,000 metrics, 26,317 query-copy documents, 200,000 logs, 19 simulated devices.'
}
