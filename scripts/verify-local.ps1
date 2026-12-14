$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path

$hostOnly = Get-NetIPAddress -AddressFamily IPv4 -IPAddress '192.168.56.1' -ErrorAction Stop
$adapter = Get-NetAdapter -InterfaceIndex $hostOnly.InterfaceIndex -ErrorAction Stop
if ($adapter.InterfaceDescription -notmatch 'VirtualBox Host-Only') { throw '192.168.56.1 is not on the VirtualBox host-only adapter.' }

$health = Invoke-RestMethod -Uri 'http://192.168.56.1:8080/healthz' -TimeoutSec 5
$ready = Invoke-RestMethod -Uri 'http://192.168.56.1:8080/readyz' -TimeoutSec 5
$dashboard = Invoke-WebRequest -Uri 'http://127.0.0.1:5173/' -TimeoutSec 5 -UseBasicParsing
if ($health.status -notin @('ok', 'healthy') -or $ready.status -ne 'ready' -or $dashboard.StatusCode -ne 200) {
    throw 'The API or dashboard local health checks failed.'
}

$listeners = @(Get-NetTCPConnection -State Listen -LocalPort 8080,5173,27017)
if (@($listeners | Where-Object { $_.LocalPort -eq 8080 -and $_.LocalAddress -eq '192.168.56.1' }).Count -ne 1) { throw 'The API is not listening only on the host-only address.' }
if (@($listeners | Where-Object { $_.LocalPort -eq 5173 -and $_.LocalAddress -eq '127.0.0.1' }).Count -ne 1) { throw 'The dashboard is not listening on localhost.' }
if (@($listeners | Where-Object { $_.LocalPort -eq 27017 -and $_.LocalAddress -eq '127.0.0.1' }).Count -ne 1) { throw 'MongoDB is not listening on localhost.' }

$firewallName = 'RMS local API from VirtualBox host-only network'
$rule = Get-NetFirewallRule -DisplayName $firewallName -ErrorAction Stop
$port = $rule | Get-NetFirewallPortFilter
$address = $rule | Get-NetFirewallAddressFilter
if ($rule.Enabled -ne 'True' -or $rule.Direction -ne 'Inbound' -or $rule.Action -ne 'Allow' -or
    $port.Protocol -ne 'TCP' -or $port.LocalPort -notcontains '8080' -or
    $address.LocalAddress -notcontains '192.168.56.1' -or
    $address.RemoteAddress -notcontains '192.168.56.0/255.255.255.0') {
    throw 'The API firewall rule is broader than the host-only subnet.'
}

$mongoCode = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin");
if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const d=c.getDB("rms");
const hello=c.getDB("admin").runCommand({hello:1});
const metrics=d.getCollectionInfos({name:"metrics"})[0].options;
const logsTTL=d.logs.getIndexes().find(i=>i.expireAfterSeconds!==undefined);
function pipeline(name){return JSON.parse(fs.readFileSync("backend/internal/db/pipelines/"+name+".json","utf8").replace(/^\uFEFF/,""));}
d.metrics.aggregate(pipeline("rollup-hourly")).toArray();
d.metrics_rollup_1h.aggregate(pipeline("rollup-daily")).toArray();
const rollups={hourly:d.metrics_rollup_1h.countDocuments(),daily:d.metrics_rollup_1d.countDocuments()};
const streams=d.stream_state.find({streamName:{$in:["events","incidents","devices"]}}).toArray().map(s=>s.streamName);
if(hello.setName!=="rs0"||!hello.isWritablePrimary||Number(metrics.expireAfterSeconds)!==2592000||!logsTTL||Number(logsTTL.expireAfterSeconds)!==1209600||rollups.hourly===0||rollups.daily===0) quit(3);
print(JSON.stringify({replicaSet:hello.setName,primary:hello.isWritablePrimary,metricsRetentionSeconds:Number(metrics.expireAfterSeconds),logsRetentionSeconds:Number(logsTTL.expireAfterSeconds),rollups,changeStreamCollections:streams}));
'@
$mongoResult = Invoke-RmsMongoshScript -Code $mongoCode -NoDB
if ($mongoResult.ExitCode -ne 0) { $mongoResult.Output | Select-Object -Last 8; throw 'MongoDB replica-set, retention, rollup, or authenticated-readiness verification failed.' }

Write-Output 'Local Phase 7 checks passed: health/readiness, dashboard, host-only listeners/firewall, authenticated rs0, TTL retention, and rollups.'
$mongoResult.Output | Select-Object -Last 1
