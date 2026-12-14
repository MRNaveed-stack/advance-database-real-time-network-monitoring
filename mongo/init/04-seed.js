// Seed idempotent operational defaults. Admin password hashing is handled by the Go API.
const d = db.getSiblingDB("rms");
const now = new Date();
const defaults = {
  settingKey: "global",
  thresholds: {
    cpuUsage: 85,
    memoryUsage: 90,
    diskUsage: 90,
    latencyMs: 250,
    packetLossPct: 5,
    availability: 99
  },
  pollingIntervalSeconds: 15,
  consecutiveBreaches: 3,
  retentionPolicy: { metricsDays: 30, logsDays: 14 },
  updatedAt: now,
  updatedBy: "system",
  schemaVersion: 1
};
d.settings.updateOne({ settingKey: defaults.settingKey }, { $setOnInsert: defaults }, { upsert: true });

// Clearly synthetic demo inventory: the simulator refreshes these records and adds live metrics.
const simulatedDevices = [
  { deviceId: "router-01", name: "Core Router", deviceType: "router", sourceType: "simulated", hostname: "router-01", tags: ["core", "production"], location: { type: "Point", coordinates: [72.8777, 19.0760] } },
  { deviceId: "switch-01", name: "Floor Switch", deviceType: "switch", sourceType: "simulated", hostname: "switch-01", tags: ["edge", "floor-1"], location: { type: "Point", coordinates: [72.8810, 19.0780] } },
  { deviceId: "server-01", name: "API Server", deviceType: "server", sourceType: "simulated", hostname: "server-01", tags: ["app", "production"], location: { type: "Point", coordinates: [72.8740, 19.0735] } }
];
for (const device of simulatedDevices) {
	d.devices.updateOne({ deviceId: device.deviceId, location: { $exists: false } }, { $set: { location: device.location } });
  d.devices.updateOne({ deviceId: device.deviceId }, { $setOnInsert: { ...device, status: "unknown", createdAt: now, schemaVersion: 1 } }, { upsert: true });
}

const topology = [
  { from: "router-01", to: "switch-01", type: "depends_on" },
  { from: "switch-01", to: "server-01", type: "depends_on" }
];
for (const link of topology) {
  const linkId = `${link.from}:${link.to}:${link.type}`;
  d.device_links.updateOne({ from: link.from, to: link.to, type: link.type }, { $setOnInsert: { ...link, linkId, createdAt: now, schemaVersion: 1 } }, { upsert: true });
}

for (const [deviceIndex, device] of simulatedDevices.entries()) {
  if (d.metrics.countDocuments({ "metadata.deviceId": device.deviceId }) > 0) continue;
  const samples = [];
  for (let sample = 0; sample < 24; sample++) {
    const timestamp = new Date(now.getTime() - (23 - sample) * 5 * 60 * 1000);
    samples.push({
      timestamp,
      metadata: { deviceId: device.deviceId, sourceType: "simulated", metricGroup: "system" },
      cpuUsage: 24 + ((sample * 7 + deviceIndex * 11) % 50),
      memoryUsage: 38 + ((sample * 3 + deviceIndex * 9) % 38),
      diskUsage: 31 + ((sample * 2 + deviceIndex * 7) % 32),
      bandwidthIn: 120000 + sample * 8400 + deviceIndex * 16000,
      bandwidthOut: 96000 + sample * 6200 + deviceIndex * 12000,
      latencyMs: 14 + ((sample * 11 + deviceIndex * 13) % 95),
      packetLossPct: (sample + deviceIndex) % 3,
      availability: 100,
      schemaVersion: 1
    });
  }
  d.metrics.insertMany(samples, { ordered: false });
}

for (const device of simulatedDevices) {
  d.interfaces.updateOne(
    { interfaceId: `${device.deviceId}-eth0` },
    { $setOnInsert: { interfaceId: `${device.deviceId}-eth0`, deviceId: device.deviceId, deviceName: device.name, name: "eth0", state: "up", speed: 1000000000, updatedAt: now, schemaVersion: 1 } },
    { upsert: true }
  );
}

for (const device of simulatedDevices) {
  if (d.logs.countDocuments({ deviceId: device.deviceId }) > 0) continue;
  d.logs.insertOne({
    timestamp: now,
    deviceId: device.deviceId,
    source: "app",
    severity: "info",
    message: "simulator registered and telemetry seed loaded",
    fields: { sourceType: "simulated", sample: true },
    schemaVersion: 1
  });
}

const adminEmail = process.env.RMS_ADMIN_EMAIL;
const passwordHash = process.env.RMS_ADMIN_PASSWORD_HASH;
if (adminEmail && passwordHash) {
  d.users.updateOne(
    { email: adminEmail },
    { $setOnInsert: {
      userId: "admin-initial",
      name: process.env.RMS_ADMIN_NAME || "RMS Administrator",
      email: adminEmail,
      passwordHash,
      role: "admin",
      createdAt: now,
      lastLoginAt: null,
      forcePasswordChange: true,
      schemaVersion: 1
    } },
    { upsert: true }
  );
} else if (adminEmail || passwordHash) {
  throw new Error("Set both RMS_ADMIN_EMAIL and RMS_ADMIN_PASSWORD_HASH, or neither");
}
print("seeded settings and explicitly simulated starter inventory, locations, links, interfaces, and metrics");
