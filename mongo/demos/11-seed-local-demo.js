// Isolated, explicitly simulated RMS demo fixtures. Run through
// scripts/seed-demo-data.ps1 so the shell authenticates without exposing credentials.
const d = db.getSiblingDB("rms");
const marker = "rms-demo-v1";
const mode = process.env.RMS_DEMO_MODE || "preview";
const apply = mode === "apply";
const now = new Date();
const ids = [
  "demo-router-01", "demo-switch-01", "demo-server-01",
  "demo-router-02", "demo-switch-02", "demo-server-02"
];
if (ids.includes("linux-01")) throw new Error("Demo seed must never target the real Ubuntu device.");

const demoProfiles = {
  "demo-router-01": { status: "degraded", metrics: { cpuUsage: 94 } },
  "demo-switch-01": { status: "degraded", metrics: { latencyMs: 420 } },
  "demo-server-01": { status: "down", metrics: { availability: 0 } },
  "demo-router-02": { status: "degraded", metrics: { packetLossPct: 14 } },
  "demo-switch-02": { status: "degraded", metrics: { memoryUsage: 95 } },
  "demo-server-02": { status: "up", metrics: { diskUsage: 76 } }
};

const devices = [
  { deviceId: "demo-router-01", name: "Demo Core Router", deviceType: "router", hostname: "demo-router-01", ipAddress: "192.0.2.1", coords: [72.8777, 19.0760], tags: ["simulated", "demo", "core"] },
  { deviceId: "demo-switch-01", name: "Demo Floor Switch", deviceType: "switch", hostname: "demo-switch-01", ipAddress: "192.0.2.2", coords: [72.8810, 19.0780], tags: ["simulated", "demo", "edge"] },
  { deviceId: "demo-server-01", name: "Demo Application Server", deviceType: "server", hostname: "demo-server-01", ipAddress: "192.0.2.10", coords: [72.8740, 19.0735], tags: ["simulated", "demo", "app"] },
  { deviceId: "demo-router-02", name: "Demo Backup Router", deviceType: "router", hostname: "demo-router-02", ipAddress: "198.51.100.1", coords: [73.8567, 18.5204], tags: ["simulated", "demo", "backup"] },
  { deviceId: "demo-switch-02", name: "Demo Backup Switch", deviceType: "switch", hostname: "demo-switch-02", ipAddress: "198.51.100.2", coords: [73.8590, 18.5220], tags: ["simulated", "demo", "edge"] },
  { deviceId: "demo-server-02", name: "Demo Reporting Server", deviceType: "server", hostname: "demo-server-02", ipAddress: "198.51.100.10", coords: [73.8530, 18.5180], tags: ["simulated", "demo", "reporting"] }
].map((item) => {
  const { coords, ...fields } = item;
  return { ...fields, sourceType: "simulated", location: { type: "Point", coordinates: coords }, status: demoProfiles[fields.deviceId].status, createdAt: now, lastSeenAt: now, demoSeed: marker, schemaVersion: 1 };
});

const links = [
  ["demo-router-01", "demo-switch-01", "depends_on"],
  ["demo-switch-01", "demo-server-01", "depends_on"],
  ["demo-router-02", "demo-switch-02", "depends_on"],
  ["demo-switch-02", "demo-server-02", "depends_on"],
  ["demo-router-01", "demo-router-02", "connects_to"],
  ["demo-server-02", "demo-server-01", "backs_up"]
].map(([from, to, type]) => ({ linkId: `${from}:${to}:${type}`, from, to, type, createdAt: now, demoSeed: marker, schemaVersion: 1 }));

const interfaces = devices.flatMap((device, index) => [
  { interfaceId: `${device.deviceId}-eth0`, deviceId: device.deviceId, deviceName: device.name, name: "eth0", macAddress: `02:52:4d:53:00:${(index * 2 + 1).toString(16).padStart(2, "0")}`, ipAddress: device.ipAddress, state: "up", speed: 1000, updatedAt: now, demoSeed: marker, schemaVersion: 1 },
  { interfaceId: `${device.deviceId}-eth1`, deviceId: device.deviceId, deviceName: device.name, name: "eth1", macAddress: `02:52:4d:53:00:${(index * 2 + 2).toString(16).padStart(2, "0")}`, ipAddress: index < 3 ? `192.0.2.${20 + index}` : `198.51.100.${20 + index}`, state: "up", speed: 1000, updatedAt: now, demoSeed: marker, schemaVersion: 1 }
]);

const metrics = devices.flatMap((device, deviceIndex) => Array.from({ length: 24 }, (_, sample) => {
  const latest = sample === 23;
  return {
    timestamp: new Date(now.getTime() - (23 - sample) * 5 * 60 * 1000),
    metadata: {
      deviceId: device.deviceId, sourceType: "simulated", metricGroup: "system", demoSeed: marker,
      ...(latest ? { heartbeatKind: "demo-seed-status-snapshot" } : {})
    },
    cpuUsage: 22 + ((sample * 7 + deviceIndex * 11) % 43),
    memoryUsage: 34 + ((sample * 3 + deviceIndex * 9) % 40),
    diskUsage: 28 + ((sample * 2 + deviceIndex * 7) % 36),
    bandwidthIn: 85000 + sample * 5100 + deviceIndex * 9000,
    bandwidthOut: 54000 + sample * 4200 + deviceIndex * 7000,
    latencyMs: 12 + ((sample * 11 + deviceIndex * 13) % 75),
    packetLossPct: (sample + deviceIndex) % 2,
    availability: 100,
    ...(latest ? demoProfiles[device.deviceId].metrics : {}),
    schemaVersion: 1
  };
}));

const eventSpecs = [
  ["evt-demo-router-cpu", "demo-router-01", "cpuUsage", 94, 85, "high", "demo-inc-open", "Simulated core router CPU threshold breach"],
  ["evt-demo-switch-latency", "demo-switch-01", "latencyMs", 420, 250, "high", "demo-inc-ack", "Simulated switch latency threshold breach"],
  ["evt-demo-server-availability", "demo-server-01", "availability", 0, 99, "critical", "demo-inc-investigating", "Simulated application server is unavailable"],
  ["evt-demo-backup-disk", "demo-server-02", "diskUsage", 96, 90, "medium", "demo-inc-resolved", "Simulated reporting server disk threshold breach"],
  ["evt-demo-backup-loss", "demo-router-02", "packetLossPct", 14, 5, "high", "demo-inc-open", "Simulated backup path packet loss threshold breach"],
  ["evt-demo-switch-memory", "demo-switch-02", "memoryUsage", 95, 90, "medium", "demo-inc-ack", "Simulated backup switch memory threshold breach"]
];
const events = eventSpecs.map(([eventId, deviceId, metricName, observedValue, threshold, severity, incidentId, message], index) => ({
  eventId, deviceId, timestamp: new Date(now.getTime() - (eventSpecs.length - index) * 60000), eventType: "threshold_breach", metricName, observedValue, threshold, severity, incidentId, message, source: "demo", demoSeed: marker, schemaVersion: 1
}));

const incidents = [
  { incidentId: "demo-inc-open", title: "Demo core path performance", description: "Simulated core router and backup packet loss need triage.", severity: "high", status: "open", eventIds: ["evt-demo-router-cpu", "evt-demo-backup-loss"], affectedDeviceIds: ["demo-router-01", "demo-router-02"], correlationKey: "demo:core-performance", timeline: [{ status: "open", at: now }], assignee: null },
  { incidentId: "demo-inc-ack", title: "Demo switch resource pressure", description: "Simulated switch latency and memory events acknowledged by an operator.", severity: "high", status: "acknowledged", eventIds: ["evt-demo-switch-latency", "evt-demo-switch-memory"], affectedDeviceIds: ["demo-switch-01", "demo-switch-02"], correlationKey: "demo:switch-pressure", timeline: [{ status: "open", at: now }, { status: "acknowledged", at: now, by: "demo-operator" }], assignee: "demo-operator" },
  { incidentId: "demo-inc-investigating", title: "Demo application availability loss", description: "Simulated server availability breach is under investigation.", severity: "critical", status: "investigating", eventIds: ["evt-demo-server-availability"], affectedDeviceIds: ["demo-server-01"], correlationKey: "demo:app-availability", timeline: [{ status: "open", at: now }, { status: "investigating", at: now, by: "demo-operator" }], assignee: "demo-operator" },
  { incidentId: "demo-inc-resolved", title: "Demo reporting storage pressure", description: "Simulated reporting server disk issue has been resolved.", severity: "medium", status: "resolved", eventIds: ["evt-demo-backup-disk"], affectedDeviceIds: ["demo-server-02"], correlationKey: "demo:reporting-disk", timeline: [{ status: "open", at: now }, { status: "resolved", at: now, by: "demo-admin" }], assignee: "demo-admin", resolvedAt: now }
].map((item) => ({ ...item, firstSeenAt: now, lastSeenAt: now, demoSeed: marker, schemaVersion: 1 }));

const alerts = events.map((event, index) => ({
  alertId: `alert-${event.eventId}`, incidentId: event.incidentId, channel: "dashboard",
  state: index < 2 ? "acknowledged" : index === 3 ? "resolved" : "queued",
  createdAt: event.timestamp, demoSeed: marker, schemaVersion: 1
}));
const logs = devices.flatMap((device, index) => [
  { timestamp: new Date(now.getTime() - 10 * 60000), deviceId: device.deviceId, source: "syslog", severity: "info", message: "Simulated device heartbeat received", fields: { sourceType: "simulated", demoSeed: marker }, demoSeed: marker, schemaVersion: 1 },
  { timestamp: new Date(now.getTime() - 2 * 60000), deviceId: device.deviceId, source: "app", severity: index === 2 ? "warning" : "info", message: index === 2 ? "Simulated application health check degraded" : "Simulated interface counters sampled", fields: { sourceType: "simulated", demoSeed: marker }, demoSeed: marker, schemaVersion: 1 }
]);
const users = [
  { userId: "demo-admin", name: "Demo Administrator", email: "demo-admin@rms.local", role: "admin", envName: "RMS_DEMO_ADMIN_PASSWORD_HASH" },
  { userId: "demo-operator", name: "Demo Operator", email: "demo-operator@rms.local", role: "operator", envName: "RMS_DEMO_OPERATOR_PASSWORD_HASH" },
  { userId: "demo-viewer", name: "Demo Viewer", email: "demo-viewer@rms.local", role: "viewer", envName: "RMS_DEMO_VIEWER_PASSWORD_HASH" }
];
if (apply && users.some((user) => !process.env[user.envName])) {
  throw new Error("A demo role password hash is missing; no demo data was written.");
}

const collections = {
  devices: ["deviceId", devices],
  interfaces: ["interfaceId", interfaces],
  device_links: ["linkId", links],
  events: ["eventId", events],
  incidents: ["incidentId", incidents],
  alerts: ["alertId", alerts]
};
const conflicts = [];
for (const [name, [key, rows]] of Object.entries(collections)) {
  for (const row of rows) {
    const collision = d.getCollection(name).findOne({ [key]: row[key], demoSeed: { $ne: marker } });
    if (collision) conflicts.push(`${name}:${row[key]}`);
  }
}
for (const user of users) {
  const collision = d.users.findOne({ email: user.email, demoSeed: { $ne: marker } });
  if (collision) conflicts.push(`users:${user.email}`);
}

const existingSimDevice = d.devices.findOne({ deviceId: "router-01", sourceType: "simulated" });
const simTokenHash = existingSimDevice && existingSimDevice.ingestTokenHash;
if (apply && !simTokenHash) throw new Error("A simulated device registration is unavailable; no demo data was written.");
const metricsFilter = { "metadata.demoSeed": marker, "metadata.deviceId": { $in: ids } };
const plan = {
  mode,
  simulatedDeviceIds: ids,
  upsertCounts: { devices: devices.length, interfaces: interfaces.length, device_links: links.length, metrics: metrics.length, logs: logs.length, events: events.length, incidents: incidents.length, alerts: alerts.length, users: users.length },
  existingMarkedCounts: {
    devices: d.devices.countDocuments({ demoSeed: marker, deviceId: { $in: ids } }),
    interfaces: d.interfaces.countDocuments({ demoSeed: marker, deviceId: { $in: ids } }),
    device_links: d.device_links.countDocuments({ demoSeed: marker, from: { $in: ids }, to: { $in: ids } }),
    metrics: d.metrics.countDocuments(metricsFilter),
    logs: d.logs.countDocuments({ demoSeed: marker, deviceId: { $in: ids } }),
    events: d.events.countDocuments({ demoSeed: marker, deviceId: { $in: ids } }),
    incidents: d.incidents.countDocuments({ demoSeed: marker, affectedDeviceIds: { $in: ids }, $nor: [{ affectedDeviceIds: "linux-01" }] }),
    alerts: d.alerts.countDocuments({ demoSeed: marker, incidentId: { $in: incidents.map((item) => item.incidentId) } }),
    users: d.users.countDocuments({ demoSeed: marker, email: { $in: users.map((item) => item.email) } })
  },
  conflicts
};
print(JSON.stringify(plan));
if (!apply) {
  print("Preview only: no MongoDB documents were changed.");
} else {
  if (conflicts.length) throw new Error("Refusing to overwrite unmarked records with reserved demo IDs.");
  for (const [name, [key, rows]] of Object.entries(collections)) {
    for (const row of rows) d.getCollection(name).updateOne({ [key]: row[key], demoSeed: marker }, { $set: row }, { upsert: true });
  }

  // Time-series measurements cannot be upserted; rebuild only this exact marker/device slice.
  d.metrics.deleteMany(metricsFilter);
  d.metrics.insertMany(metrics, { ordered: true });
  for (const row of logs) d.logs.updateOne({ deviceId: row.deviceId, timestamp: row.timestamp, message: row.message, demoSeed: marker }, { $set: row }, { upsert: true });

  const incidentIDs = incidents.map((item) => item.incidentId);
  const eventByID = Object.fromEntries(events.map((item) => [item.eventId, item]));
  for (const incident of incidents) {
    const related = incident.eventIds.map((id) => eventByID[id]);
    incident.recentEvents = related;
    d.incidents.updateOne({ incidentId: incident.incidentId, demoSeed: marker }, { $set: incident }, { upsert: true });
  }
  for (const alert of alerts) d.alerts.updateOne({ alertId: alert.alertId, demoSeed: marker }, { $set: alert }, { upsert: true });

  for (const row of links) d.device_links.updateOne({ linkId: row.linkId, demoSeed: marker }, { $set: row }, { upsert: true });
  for (const row of interfaces) d.interfaces.updateOne({ interfaceId: row.interfaceId, demoSeed: marker }, { $set: row }, { upsert: true });
  for (const row of devices) {
    row.ingestTokenHash = simTokenHash;
    d.devices.updateOne({ deviceId: row.deviceId, demoSeed: marker }, { $set: row }, { upsert: true });
  }

  for (const user of users) {
    d.users.updateOne({ userId: user.userId, demoSeed: marker }, { $set: {
      userId: user.userId, name: user.name, email: user.email, role: user.role,
      passwordHash: process.env[user.envName], active: true, createdAt: now,
      lastLoginAt: null, forcePasswordChange: false, demoSeed: marker, schemaVersion: 1
    } }, { upsert: true });
  }
  print("Isolated simulated demo data seeded. Existing real device records were not targeted.");
}
