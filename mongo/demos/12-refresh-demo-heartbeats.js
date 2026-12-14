// One-time status repair for the six explicitly simulated demo fixtures.
// This is additive: it never deletes or changes real device data or existing metrics.
const d = db.getSiblingDB("rms");
const marker = "rms-demo-v1";
const mode = process.env.RMS_DEMO_MODE || "preview";
const apply = mode === "apply";
const now = new Date();
const devices = [
  { deviceId: "demo-router-01", status: "degraded", cpuUsage: 94, memoryUsage: 48, diskUsage: 42, latencyMs: 38, packetLossPct: 0, availability: 100 },
  { deviceId: "demo-switch-01", status: "degraded", cpuUsage: 41, memoryUsage: 56, diskUsage: 39, latencyMs: 420, packetLossPct: 0, availability: 100 },
  { deviceId: "demo-server-01", status: "down", cpuUsage: 22, memoryUsage: 43, diskUsage: 38, latencyMs: 33, packetLossPct: 0, availability: 0 },
  { deviceId: "demo-router-02", status: "degraded", cpuUsage: 39, memoryUsage: 47, diskUsage: 40, latencyMs: 45, packetLossPct: 14, availability: 100 },
  { deviceId: "demo-switch-02", status: "degraded", cpuUsage: 37, memoryUsage: 95, diskUsage: 44, latencyMs: 49, packetLossPct: 0, availability: 100 },
  { deviceId: "demo-server-02", status: "up", cpuUsage: 31, memoryUsage: 46, diskUsage: 76, latencyMs: 28, packetLossPct: 0, availability: 100 }
];
const ids = devices.map((item) => item.deviceId);
if (ids.includes("linux-01")) throw new Error("Demo heartbeat repair must never target the real Ubuntu device.");

const current = d.devices.find({ deviceId: { $in: ids }, demoSeed: marker, sourceType: "simulated" }).toArray();
const currentById = Object.fromEntries(current.map((item) => [item.deviceId, item]));
const metrics = d.metrics;
const metricSnapshots = devices.filter((item) => metrics.countDocuments({
  "metadata.deviceId": item.deviceId,
  "metadata.demoSeed": marker,
  "metadata.heartbeatKind": { $in: ["demo-seed-status-snapshot", "simulated-heartbeat"] }
}) === 0);
const plan = {
  mode,
  scope: "Six existing, demoSeed-marked simulated device IDs only",
  linux01Targeted: false,
  existingMarkedDevices: current.map((item) => ({ deviceId: item.deviceId, status: item.status, hasLastSeenAt: Boolean(item.lastSeenAt) })),
  missingOrUnmarkedDeviceIds: ids.filter((id) => !currentById[id]),
  updates: devices.filter((item) => currentById[item.deviceId]).map(({ deviceId, status }) => ({ deviceId, status, lastSeenAt: "current time" })),
  inserts: { metrics: metricSnapshots.length, perDeviceIds: metricSnapshots.map((item) => item.deviceId) },
  deletes: 0,
  incidentEventAlertChanges: 0
};
print(JSON.stringify(plan));
if (!apply) {
  print("Preview only: no MongoDB documents were changed.");
} else {
  if (current.length !== devices.length || plan.missingOrUnmarkedDeviceIds.length) {
    throw new Error("Expected all six existing marked demo devices; no refresh was applied.");
  }
  for (const item of devices) {
    d.devices.updateOne(
      { deviceId: item.deviceId, demoSeed: marker, sourceType: "simulated" },
      { $set: { status: item.status, lastSeenAt: now } }
    );
  }
  const snapshots = metricSnapshots.map((item) => {
    const { deviceId, status, ...values } = item;
    return {
      timestamp: now,
      metadata: { deviceId, sourceType: "simulated", metricGroup: "system", demoSeed: marker, heartbeatKind: "demo-seed-status-snapshot" },
      ...values,
      schemaVersion: 1
    };
  });
  if (snapshots.length) metrics.insertMany(snapshots, { ordered: true });
  print("Six marked demo device states refreshed. No real device, event, incident, alert, or existing metric was deleted.");
}
