$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location $root
try {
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
db.users.updateOne({email:process.env.RMS_ADMIN_EMAIL},{$set:{forcePasswordChange:false}});
db.settings.updateOne({settingKey:"global"},{$set:{pollingIntervalSeconds:1,updatedAt:new Date(),updatedBy:"local-setup"}});
print("local RMS MongoDB initialization complete");
'@
    $result = Invoke-RmsMongoshScript -Code $init -NoDB
    $result.Output
    if ($result.ExitCode -ne 0) { throw 'MongoDB initialization scripts failed.' }
} finally { Pop-Location }
