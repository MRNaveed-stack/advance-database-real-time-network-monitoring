// Demo data only. Run this against a database named rms_demo, never production `rms`.
const demo = db.getSiblingDB("rms_demo");
if (demo.devices.countDocuments() > 0) {
  print("rms_demo fixtures already exist; no changes made");
} else {
  for (const name of ["devices", "events", "incidents", "logs", "alerts", "device_links", "metrics_rollup_1h", "metrics_rollup_1d", "stream_state", "metrics_overflow", "incidents_archive"]) {
    if (!demo.getCollectionNames().includes(name)) demo.createCollection(name);
  }
  if (!demo.getCollectionNames().includes("metrics")) {
    demo.createCollection("metrics", { timeseries: { timeField: "timestamp", metaField: "metadata", granularity: "seconds" } });
  }
  const now = new Date();
  const devices = [
    { deviceId: "router-01", name: "Core Router", deviceType: "router", sourceType: "simulated", status: "up", tags: ["core", "production"], location: { type: "Point", coordinates: [-71.0589, 42.3601] } },
    { deviceId: "switch-01", name: "Floor Switch", deviceType: "switch", sourceType: "simulated", status: "degraded", tags: ["edge", "floor-1"], location: { type: "Point", coordinates: [-71.0595, 42.3610] } },
    { deviceId: "server-01", name: "API Server", deviceType: "server", sourceType: "simulated", status: "up", tags: ["app", "production"], location: { type: "Point", coordinates: [-71.0600, 42.3598] } },
    { deviceId: "vm-linux-01", name: "Linux VM 01", deviceType: "vm", sourceType: "vm", status: "up", tags: ["linux", "agent"], location: { type: "Point", coordinates: [-71.0575, 42.3590] } },
    { deviceId: "vm-kali-01", name: "Kali Demo VM", deviceType: "vm", sourceType: "vm", status: "unknown", tags: ["linux", "demo"], location: { type: "Point", coordinates: [-71.0610, 42.3615] } }
  ].map((device) => ({ ...device, createdAt: now, lastSeenAt: now, schemaVersion: 1 }));
  demo.devices.insertMany(devices);
  demo.device_links.insertMany([
    { linkId: "router-01:switch-01:depends_on", from: "router-01", to: "switch-01", type: "depends_on", createdAt: now, schemaVersion: 1 },
    { linkId: "switch-01:server-01:depends_on", from: "switch-01", to: "server-01", type: "depends_on", createdAt: now, schemaVersion: 1 },
    { linkId: "switch-01:vm-linux-01:depends_on", from: "switch-01", to: "vm-linux-01", type: "depends_on", createdAt: now, schemaVersion: 1 },
    { linkId: "switch-01:vm-kali-01:depends_on", from: "switch-01", to: "vm-kali-01", type: "depends_on", createdAt: now, schemaVersion: 1 }
  ]);
  const events = [
    { eventId: "evt-cpu-01", deviceId: "switch-01", timestamp: new Date(now.getTime() - 60000), eventType: "threshold_breach", metricName: "cpuUsage", observedValue: 94, threshold: 85, message: "CPU threshold exceeded", source: "simulator", severity: "high", incidentId: "inc-network-01", schemaVersion: 1 },
    { eventId: "evt-loss-01", deviceId: "switch-01", timestamp: new Date(now.getTime() - 30000), eventType: "threshold_breach", metricName: "packetLossPct", observedValue: 8, threshold: 5, message: "Packet loss threshold exceeded", source: "simulator", severity: "critical", incidentId: "inc-network-01", schemaVersion: 1 },
    { eventId: "evt-silent-01", deviceId: "vm-kali-01", timestamp: new Date(now.getTime() - 120000), eventType: "device_silent", metricName: "availability", observedValue: 0, threshold: 99, message: "Device heartbeat missed", source: "agent", severity: "medium", incidentId: null, schemaVersion: 1 }
  ];
  demo.events.insertMany(events);
  demo.incidents.insertMany([
    { incidentId: "inc-network-01", title: "Switch degradation", description: "CPU and packet loss breaches", severity: "critical", status: "open", eventIds: ["evt-cpu-01", "evt-loss-01"], affectedDeviceIds: ["switch-01", "server-01"], firstSeenAt: new Date(now.getTime() - 60000), lastSeenAt: new Date(now.getTime() - 30000), resolvedAt: null, correlationKey: "switch-01:network", assignee: null, timeline: [{ status: "open", at: new Date(now.getTime() - 60000) }], recentEvents: [{ eventId: "evt-cpu-01" }], schemaVersion: 1 },
    { incidentId: "inc-resolved-old", title: "Old resolved incident", description: "Archive demo row", severity: "low", status: "resolved", eventIds: [], affectedDeviceIds: ["server-01"], firstSeenAt: new Date(now.getTime() - 500 * 86400000), lastSeenAt: new Date(now.getTime() - 400 * 86400000), resolvedAt: new Date(now.getTime() - 400 * 86400000), correlationKey: "server-01:archive-demo", assignee: "demo", timeline: [], schemaVersion: 1 }
  ]);
  demo.logs.insertMany([
    { timestamp: now, deviceId: "server-01", source: "app", severity: "error", message: "API health check failed", fields: { component: "gateway", requestId: "demo-001" }, schemaVersion: 1 },
    { timestamp: new Date(now.getTime() - 5000), deviceId: "vm-linux-01", source: "auth", severity: "info", message: "SSH login succeeded", fields: { user: "demo" }, schemaVersion: 1 }
  ]);
  const samples = [];
  for (let deviceIndex = 0; deviceIndex < devices.length; deviceIndex++) {
    for (let sample = 0; sample < 24; sample++) {
      const timestamp = new Date(now.getTime() - (24 - sample) * 5 * 60000);
      samples.push({
        timestamp,
        metadata: { deviceId: devices[deviceIndex].deviceId, sourceType: devices[deviceIndex].sourceType, metricGroup: "system" },
        cpuUsage: 20 + ((sample * 7 + deviceIndex * 13) % 75),
        memoryUsage: 30 + ((sample * 5 + deviceIndex * 9) % 65),
        latencyMs: 10 + ((sample * 17 + deviceIndex * 21) % 450),
        packetLossPct: (sample + deviceIndex) % 8,
        availability: 100,
        schemaVersion: 1
      });
    }
  }
  demo.metrics.insertMany(samples);
  demo.logs.createIndex({ message: "text" }, { name: "text_logs_message" });
  demo.devices.createIndex({ location: "2dsphere" }, { name: "geo_devices_location" });
  demo.devices.createIndex({ deviceId: 1 }, { name: "uq_devices_deviceId", unique: true });
  demo.device_links.createIndex({ from: 1 }, { name: "idx_device_links_from" });
  demo.events.createIndex({ deviceId: 1, timestamp: -1 }, { name: "idx_events_device_time" });
  print(`created ${devices.length} devices and ${samples.length} metric samples in rms_demo`);
}

demo.events.createIndex({ eventId: 1 }, { unique: true, name: "uq_demo_events_eventId" });
demo.incidents.createIndex({ incidentId: 1 }, { unique: true, name: "uq_demo_incidents_incidentId" });
demo.metrics_rollup_1h.createIndex({ deviceId: 1, timestamp: 1 }, { unique: true, name: "uq_demo_rollup_1h_device_time" });
demo.metrics_rollup_1d.createIndex({ deviceId: 1, timestamp: 1 }, { unique: true, name: "uq_demo_rollup_1d_device_time" });
demo.incidents_archive.createIndex({ incidentId: 1 }, { unique: true, name: "uq_demo_archive_incidentId" });
