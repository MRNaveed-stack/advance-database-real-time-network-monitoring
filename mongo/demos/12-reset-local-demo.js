// Delete only documents owned by rms-demo-v1 and the fixed demo ID allowlist.
// The live_feed collection is capped and is deliberately left intact.
const d = db.getSiblingDB("rms");
const marker = "rms-demo-v1";
const mode = process.env.RMS_DEMO_MODE || "preview";
const apply = mode === "apply";
const ids = [
  "demo-router-01", "demo-switch-01", "demo-server-01",
  "demo-router-02", "demo-switch-02", "demo-server-02"
];
if (ids.includes("linux-01")) throw new Error("Reset allowlist must never include the real Ubuntu device.");

const deviceFilter = { demoSeed: marker, deviceId: { $in: ids } };
const interfaceFilter = { demoSeed: marker, deviceId: { $in: ids } };
const linkFilter = { demoSeed: marker, from: { $in: ids }, to: { $in: ids } };
const metricFilter = { "metadata.demoSeed": marker, "metadata.deviceId": { $in: ids } };
const logFilter = { demoSeed: marker, deviceId: { $in: ids } };
const eventFilter = { demoSeed: marker, deviceId: { $in: ids } };
const incidentFilter = { demoSeed: marker, affectedDeviceIds: { $in: ids }, $nor: [{ affectedDeviceIds: "linux-01" }] };
const incidentIDs = d.incidents.find(incidentFilter, { incidentId: 1, _id: 0 }).toArray().map((item) => item.incidentId);
const alertFilter = { demoSeed: marker, incidentId: { $in: incidentIDs } };
const userFilter = { demoSeed: marker, email: { $in: ["demo-admin@rms.local", "demo-operator@rms.local", "demo-viewer@rms.local"] } };
const rollupFilter = { deviceId: { $in: ids } };

const collections = [
  ["devices", deviceFilter], ["interfaces", interfaceFilter], ["device_links", linkFilter],
  ["metrics", metricFilter], ["metrics_rollup_1h", rollupFilter], ["metrics_rollup_1d", rollupFilter],
  ["logs", logFilter], ["events", eventFilter], ["incidents", incidentFilter],
  ["alerts", alertFilter], ["users", userFilter]
];
const counts = Object.fromEntries(collections.map(([name, filter]) => [name, d.getCollection(name).countDocuments(filter)]));
print(JSON.stringify({ mode, simulatedDeviceIds: ids, incidentIds: incidentIDs, documentsToDelete: counts, totalDocumentsToDelete: Object.values(counts).reduce((sum, value) => sum + value, 0), preserved: ["all linux-01 records", "all non-demo records", "settings", "users without the demo marker", "the capped live_feed stream"] }));
if (!apply) {
  print("Preview only: no MongoDB documents were changed.");
} else {
  // The time-series delete is first. If this server version rejects it, no other collection is touched.
  d.metrics.deleteMany(metricFilter);
  for (const [name, filter] of collections) {
    if (name === "metrics") continue;
    d.getCollection(name).deleteMany(filter);
  }
  print("Marked simulated demo data reset. Real Ubuntu records and the live event stream were preserved.");
}
