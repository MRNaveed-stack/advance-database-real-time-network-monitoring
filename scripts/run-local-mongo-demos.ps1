$ErrorActionPreference = 'Stop'
. (Join-Path $PSScriptRoot 'local-env.ps1')
Import-RmsLocalEnv
$root = (Resolve-Path (Join-Path $PSScriptRoot '..')).Path
Push-Location $root
try {
    $runner = @'
const c=new Mongo("mongodb://127.0.0.1:27017/admin");
if(!c.getDB("admin").auth(process.env.RMS_MONGO_ROOT_USER,process.env.RMS_MONGO_ROOT_PASSWORD)) quit(2);
db=c.getDB("rms_demo");
const demos=["00-fixtures","01-crud","02-query-operators","03-indexes","04-aggregation","05-geo-graph","06-transactions","07-change-stream"];
for (const demo of demos) { print("stage:"+demo); try { load("mongo/demos/"+demo+".js"); } catch(e) { print("failed:"+demo+":"+e); quit(5); } }
for (const demo of ["09-foundations","10-collection-management","08-reset-demo"]) {
  if (demo === "08-reset-demo") process.env.RMS_ALLOW_DEMO_RESET="1";
  print("stage:"+demo); try { load("mongo/demos/"+demo+".js"); } catch(e) { print("failed:"+demo+":"+e); quit(5); }
}
print("all MongoDB shell course demos passed");
'@
    $result = Invoke-RmsMongoshScript -Code $runner -NoDB
    $result.Output | Select-String -Pattern '^stage:|^aggregation:|^failed:|^all MongoDB shell course demos passed|MongoServerError|Exception:'
    if ($result.ExitCode -ne 0) { throw 'One or more MongoDB shell course demos failed.' }
} finally { Pop-Location }
