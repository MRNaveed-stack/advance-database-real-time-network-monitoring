// Read-only Node.js driver example. Provide RMS_MONGODB_URI from SSM in the remote shell.
const { MongoClient } = require("mongodb");
const uri = process.env.RMS_MONGODB_URI;
if (!uri) throw new Error("Missing environment variable: RMS_MONGODB_URI");
(async () => {
  const client = new MongoClient(uri, { appName: "rms-course-demo", serverSelectionTimeoutMS: 5000 });
  try {
    await client.connect();
    const db = client.db("rms");
    const rows = await db.collection("devices").find({}, { projection: { _id: 0, deviceId: 1, status: 1 } }).limit(10).toArray();
    process.stdout.write(JSON.stringify(rows, null, 2) + "\n");
  } finally {
    await client.close();
  }
})().catch((error) => { process.stderr.write(`${error.name}: ${error.message}\n`); process.exitCode = 1; });
