#Requires -RunAsAdministrator
$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$stageName = 'MongoDB local setup'
$repoRoot = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location $repoRoot
try {

$service = Get-Service -Name MongoDB -ErrorAction Stop
$mongosh = Get-RmsMongoshPath
$serviceDetails = Get-CimInstance Win32_Service -Filter "Name='MongoDB'"
if ($serviceDetails.PathName -notmatch '--config\s+"([^"]+\.cfg)"') { throw 'Could not determine MongoDB service configuration path.' }
$configPath = $Matches[1]
$configText = [IO.File]::ReadAllText($configPath)
if ($configText -notmatch '(?m)^net:\s*$') { throw 'MongoDB configuration has no net section; refusing an unsafe rewrite.' }
if ($service.Status -eq 'Running') { Stop-Service -Name MongoDB -Force }

Copy-Item -LiteralPath $configPath -Destination ($configPath + '.rms-backup') -Force

$secretDirectory = Join-Path $env:ProgramData 'RMS'
$keyFile = Join-Path $secretDirectory 'mongodb-keyfile'
New-Item -ItemType Directory -Path $secretDirectory -Force | Out-Null
if (-not (Test-Path -LiteralPath $keyFile)) {
    $keyBytes = [byte[]]::new(512)
    $generator = [System.Security.Cryptography.RandomNumberGenerator]::Create()
    try { $generator.GetBytes($keyBytes) } finally { $generator.Dispose() }
    $keyText = [Convert]::ToBase64String($keyBytes)
    [IO.File]::WriteAllText($keyFile, $keyText, [Text.UTF8Encoding]::new($false))
    $keyText = $null
    $keyBytes = $null
}
$null = & icacls.exe $secretDirectory /inheritance:r /grant:r '*S-1-5-18:(OI)(CI)F' '*S-1-5-32-544:(OI)(CI)F' '*S-1-5-20:(OI)(CI)RX'
if ($LASTEXITCODE -ne 0) { throw 'Could not restrict access to the MongoDB key directory.' }
$null = & icacls.exe $keyFile /inheritance:r /grant:r '*S-1-5-18:F' '*S-1-5-32-544:F' '*S-1-5-20:R'
if ($LASTEXITCODE -ne 0) { throw 'Could not restrict access to the MongoDB key file.' }

$configBase = [regex]::Replace($configText, '(?m)^([ \t]+bindIp:\s*).+$', '$1"127.0.0.1"')
$configBase = [regex]::Replace($configBase, '(?ms)^security:\r?\n(?:[ \t]+[^\r\n]*\r?\n)*', '')
$configBase = [regex]::Replace($configBase, '(?ms)^replication:\r?\n(?:[ \t]+[^\r\n]*\r?\n)*', '')
$bootstrapConfig = $configBase.TrimEnd() + [Environment]::NewLine
[IO.File]::WriteAllText($configPath, $bootstrapConfig, [Text.UTF8Encoding]::new($false))
Start-Service -Name MongoDB
$deadline = (Get-Date).AddSeconds(45)
do {
    Start-Sleep -Milliseconds 500
    $tcpReady = Test-NetConnection -ComputerName 127.0.0.1 -Port 27017 -InformationLevel Quiet -WarningAction SilentlyContinue
    if ((Get-Service -Name MongoDB).Status -ne 'Running') { throw 'MongoDB service failed during localhost-only account bootstrap.' }
} until ($tcpReady -or (Get-Date) -gt $deadline)
if (-not $tcpReady) { throw 'MongoDB did not listen on localhost:27017 for account bootstrap.' }
$rootBootstrap = @'
const a=db.getSiblingDB("admin");
const user=process.env.RMS_MONGO_ROOT_USER;
const password=process.env.RMS_MONGO_ROOT_PASSWORD;
print("root bootstrap environment available="+Boolean(user && password));
if(!user || !password) quit(2);
const existing=a.getUser(user);
print("configured local root account exists="+Boolean(existing));
if(existing) a.updateUser(user,{pwd:password,roles:[{role:"root",db:"admin"}]});
else a.createUser({user,pwd:password,roles:[{role:"root",db:"admin"}]});
print("local MongoDB root account ready");
'@
$stageName = 'local root account bootstrap'
$bootstrapResult = Invoke-RmsMongoshScript -Code $rootBootstrap
if ($bootstrapResult.ExitCode -ne 0) {
    [IO.File]::WriteAllLines((Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'), @('stage: ' + $stageName) + $bootstrapResult.Output, [Text.UTF8Encoding]::new($false))
    throw 'Could not ensure the local MongoDB root account.'
}
Stop-Service -Name MongoDB -Force
$configText = $configBase

$configText = [regex]::Replace($configText, '(?m)^([ \t]+bindIp:\s*).+$', '$1"127.0.0.1"')
$configText = [regex]::Replace($configText, '(?ms)^security:\r?\n(?:[ \t]+[^\r\n]*\r?\n)*', '')
$configText = [regex]::Replace($configText, '(?ms)^replication:\r?\n(?:[ \t]+[^\r\n]*\r?\n)*', '')
$yamlKeyFile = $keyFile.Replace('\', '\\')
$configText = $configText.TrimEnd() + "`r`nsecurity:`r`n  authorization: enabled`r`n  keyFile: `"$yamlKeyFile`"`r`nreplication:`r`n  replSetName: rs0`r`n"
[IO.File]::WriteAllText($configPath, $configText, [Text.UTF8Encoding]::new($false))
Start-Service -Name MongoDB
$deadline = (Get-Date).AddSeconds(45)
do {
    Start-Sleep -Milliseconds 500
    $tcpReady = Test-NetConnection -ComputerName 127.0.0.1 -Port 27017 -InformationLevel Quiet -WarningAction SilentlyContinue
    if ((Get-Service -Name MongoDB).Status -ne 'Running') { throw 'MongoDB service failed to start with authentication enabled.' }
} until ($tcpReady -or (Get-Date) -gt $deadline)
if (-not $tcpReady) { throw 'MongoDB did not listen on localhost:27017.' }

$env:RMS_MONGO_ROOT_USER = 'rmsRoot'
$authProbe = 'const c=new Mongo("mongodb://127.0.0.1:27017/admin"); const r=c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER, process.env.RMS_MONGO_ROOT_PASSWORD); if(!r) quit(2); print("authenticated")'
$stageName = 'local MongoDB root authentication'
$authResult = Invoke-RmsMongoshScript -Code $authProbe -NoDB
if ($authResult.ExitCode -ne 0) {
    [IO.File]::WriteAllLines((Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'), @('stage: ' + $stageName) + $authResult.Output, [Text.UTF8Encoding]::new($false))
    throw 'Local MongoDB root authentication failed.'
}
$authResult.Output

$adminSetup = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin");
if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
const a=c.getDB("admin");
const h=a.runCommand({hello:1});
if(!h.setName) {
  const r=a.runCommand({replSetInitiate:{_id:"rs0",members:[{_id:0,host:"127.0.0.1:27017"}]}});
  if(!r.ok && r.codeName!=="AlreadyInitialized") { printjson(r); quit(3); }
}
let ready=false;
for(let i=0;i<60;i++) { const x=a.runCommand({hello:1}); if(x.isWritablePrimary && x.setName==="rs0") { ready=true; break; } sleep(500); }
if(!ready) quit(4);
print("authenticated replica set ready");
'@
$stageName = 'MongoDB replica-set initiation'
$adminResult = Invoke-RmsMongoshScript -Code $adminSetup -NoDB
if ($adminResult.ExitCode -ne 0) {
    [IO.File]::WriteAllLines((Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'), @('stage: ' + $stageName) + $adminResult.Output, [Text.UTF8Encoding]::new($false))
    throw 'MongoDB replica set did not become primary.'
}
$adminResult.Output

$init = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin");
if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
db=c.getDB("rms");
load("mongo/init/00-create-collections.js");
load("mongo/init/01-indexes.js");
load("mongo/init/02-bootstrap-root.js");
load("mongo/init/03-roles-users.js");
load("mongo/init/04-seed.js");
load("mongo/init/05-apply-retention.js");
db.getCollection("users").updateOne({email:process.env.RMS_ADMIN_EMAIL},{$set:{forcePasswordChange:false}});
db.settings.updateOne({settingKey:"global"},{$set:{pollingIntervalSeconds:1,updatedAt:new Date(),updatedBy:"local-setup"}});
print("local RMS MongoDB initialization complete");
'@
$stageName = 'MongoDB init scripts'
$initResult = Invoke-RmsMongoshScript -Code $init -NoDB
if ($initResult.ExitCode -ne 0) {
    [IO.File]::WriteAllLines((Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'), @('stage: ' + $stageName) + $initResult.Output, [Text.UTF8Encoding]::new($false))
    throw 'MongoDB initialization scripts failed.'
}
$initResult.Output

$serverCfg = [IO.File]::ReadAllText($configPath)
if ($serverCfg -notmatch '(?ms)^net:\r?\n(?:[ \t]+[^\r\n]*\r?\n)*[ \t]+bindIp:\s*"?127\.0\.0\.1"?') { throw 'MongoDB is not configured for localhost-only access.' }
Write-Output 'MongoDB rs0 is authenticated, initialized, and bound to localhost only.'
} catch {
    $message = [string]$_.Exception.Message
    foreach ($variable in @('RMS_MONGODB_URI','RMS_MONGO_ROOT_PASSWORD','RMS_MONGO_APP_PASSWORD','RMS_MONGO_BACKUP_PASSWORD','RMS_MONGO_READONLY_PASSWORD','RMS_JWT_SECRET','RMS_DEVICE_TOKENS_JSON','RMS_ADMIN_PASSWORD_HASH')) {
        $secretValue = [Environment]::GetEnvironmentVariable($variable, 'Process')
        if ($secretValue) { $message = $message.Replace($secretValue, '[redacted]') }
    }
    if ($message -match '(?i)password|secret|token|mongodb://|RMS_MONGO_') { $message = '[redacted diagnostic]' }
    $diagnostic = 'Mongo setup failed during ' + $stageName + ' (line ' + $_.InvocationInfo.ScriptLineNumber + ', ' + $_.Exception.GetType().FullName + '): ' + $message
    [IO.File]::AppendAllText((Join-Path $env:TEMP 'rms-local-mongo-setup-diagnostic.txt'), $diagnostic + [Environment]::NewLine, [Text.UTF8Encoding]::new($false))
    throw
} finally {
    Pop-Location
}
