// Safe, repeatable fixtures for the public-data bulk demonstration.
// All writes and deletions are restricted to the fixed bulk-sim-* IDs and rms-bulk-v1 marker.
const d = db.getSiblingDB("rms");
const marker = "rms-bulk-v1";
const source = "Internet Topology Zoo Cogentco GML (CC BY 4.0)";
const ids = Array.from({ length: 19 }, (_, index) => "bulk-sim-" + String(index + 1).padStart(2, "0"));
const statuses = ["up", "degraded", "up", "up", "degraded", "up", "up", "degraded", "up", "up", "degraded", "up", "up", "up", "degraded", "up", "up", "down", "up"];
const names = ["Airtel Edge Router", "Metro Aggregation Switch", "Regional Compute Server", "Campus Core Router", "Backhaul Switch", "Telemetry Worker", "Transit Router", "Service Edge Switch", "Batch Processing Server", "Access Router", "Distribution Switch", "Storage Server", "Backup Router", "Campus Access Switch", "Reporting Server", "Transit Edge Router", "Lab Aggregation Switch", "Simulation Worker", "Failover Router"];
const types = ["router", "switch", "server"];
const now = new Date();
const topologyPath = process.env.RMS_BULK_TOPOLOGY_PATH;
if (!topologyPath) throw new Error("RMS_BULK_TOPOLOGY_PATH is required.");
const topology = JSON.parse(fs.readFileSync(topologyPath, "utf8"));
if (topology.source !== "Internet Topology Zoo Cogentco GML" || topology.links.length < 18) throw new Error("The topology file is not the expected connected Cogentco sample.");
const links = topology.links.map((item) => ({ ...item, simulationSource: source }));
links.push(
  { from: "linux-01", to: "bulk-sim-01", type: "connects_to", simulationSource: "synthetic demo attachment (not measured)" },
  { from: "windows-01", to: "bulk-sim-06", type: "connects_to", simulationSource: "synthetic demo attachment (not measured)" }
);

function assertSafeTargets() {
  const unsafeDevices = d.devices.find({ deviceId: { $in: ids }, demoSeed: { $ne: marker } }, { _id: 0, deviceId: 1 }).limit(1).toArray();
  if (unsafeDevices.length) throw new Error("Refusing bulk operation: a fixed bulk-sim ID exists without the expected simulation marker.");
  const unsafeInterfaces = d.interfaces.find({ deviceId: { $in: ids }, interfaceId: { $regex: "^bulk-sim-" }, demoSeed: { $ne: marker } }).limit(1).toArray();
  if (unsafeInterfaces.length) throw new Error("Refusing bulk operation: a bulk interface ID exists without the expected simulation marker.");
  const unsafeLinks = d.device_links.find({ linkId: { $in: links.map((item) => item.from + ":" + item.to + ":" + item.type) }, demoSeed: { $ne: marker } }).limit(1).toArray();
  if (unsafeLinks.length) throw new Error("Refusing bulk operation: a generated link ID exists without the expected simulation marker.");
  const eventIds = Array.from({ length: 7 }, (_, index) => "evt-rms-bulk-v1-" + String(index + 1).padStart(2, "0"));
  const incidentIds = Array.from({ length: 7 }, (_, index) => "inc-rms-bulk-v1-" + String(index + 1).padStart(2, "0"));
  if (d.events.countDocuments({ eventId: { $in: eventIds }, demoSeed: { $ne: marker } }) > 0) throw new Error("Refusing bulk operation: a generated event ID is already in use.");
  if (d.incidents.countDocuments({ incidentId: { $in: incidentIds }, demoSeed: { $ne: marker } }) > 0) throw new Error("Refusing bulk operation: a generated incident ID is already in use.");
  if (d.alerts.countDocuments({ alertId: { $in: eventIds.map((id) => "alert-" + id) }, demoSeed: { $ne: marker } }) > 0) throw new Error("Refusing bulk operation: a generated alert ID is already in use.");
  for (const name of ["metrics_bulk_demo", "metrics_query_demo"]) {
    if (!d.getCollectionNames().includes(name)) continue;
    if (d.getCollection(name).countDocuments({ $or: [{ "metadata.demoSeed": { $ne: marker } }, { "metadata.deviceId": { $nin: ids } }] }) > 0) {
      throw new Error("Refusing bulk operation: " + name + " contains documents outside the marked simulated dataset.");
    }
  }
}

function resetBulk() {
  assertSafeTargets();
  const info = d.getCollectionInfos({ name: "metrics_bulk_demo" })[0];
  if (info && !d.metrics_bulk_demo.drop()) throw new Error("Unable to drop the isolated metrics_bulk_demo collection.");
  const queryInfo = d.getCollectionInfos({ name: "metrics_query_demo" })[0];
  if (queryInfo && !d.metrics_query_demo.drop()) throw new Error("Unable to drop the isolated metrics_query_demo copy.");
  d.logs.deleteMany({ deviceId: { $in: ids }, "fields.importId": marker });
  d.interfaces.deleteMany({ deviceId: { $in: ids }, demoSeed: marker });
  d.events.deleteMany({ deviceId: { $in: ids }, demoSeed: marker });
  d.incidents.deleteMany({ affectedDeviceIds: { $in: ids }, demoSeed: marker });
  d.alerts.deleteMany({ demoSeed: marker, incidentId: { $regex: "^inc-rms-bulk-v1-" } });
  d.device_links.deleteMany({ isSimulated: true, simulationSource: { $in: [source, "synthetic demo attachment (not measured)"] }, demoSeed: marker });
  d.devices.deleteMany({ deviceId: { $in: ids }, demoSeed: marker, sourceType: "simulated" });
  d.createCollection("metrics_bulk_demo", { timeseries: { timeField: "timestamp", metaField: "metadata", granularity: "seconds" }, expireAfterSeconds: 30 * 24 * 60 * 60 });
  d.createCollection("metrics_query_demo");
  d.metrics_bulk_demo.createIndex({ "metadata.deviceId": 1, timestamp: -1 }, { name: "idx_bulk_metrics_device_time" });
  d.metrics_query_demo.createIndex({ "metadata.deviceId": 1, timestamp: -1 }, { name: "idx_query_demo_device_time" });
  return { reset: true, deletedOnlyMarker: marker, retained: ["metrics", "linux-01", "windows-01", "Kali/Wazuh VMs"] };
}

function seedFixtures() {
  assertSafeTargets();
  for (let index = 0; index < ids.length; index += 1) {
    const deviceId = ids[index];
    const number = index + 1;
    const device = {
      deviceId,
      name: names[index],
      deviceType: types[index % types.length],
      sourceType: "simulated",
      hostname: deviceId,
      status: statuses[index],
      lastSeenAt: now,
      location: { type: "Point", coordinates: [72.8777 + (index % 7) * 0.018, 19.076 + Math.floor(index / 7) * 0.018] },
      tags: ["simulated", "bulk-demo", "synthetic", "internet-topology-zoo"],
      demoSeed: marker,
      synthetic: true,
      schemaVersion: 1
    };
    d.devices.updateOne({ deviceId }, { $set: device, $setOnInsert: { createdAt: now } }, { upsert: true });
    for (let port = 0; port < 2; port += 1) {
      const interfaceId = deviceId + "-bulk-eth" + port;
      d.interfaces.updateOne({ interfaceId }, { $set: {
        interfaceId, deviceId, deviceName: names[index], name: "eth" + port,
        macAddress: "02:00:5e:10:" + String(number).padStart(2, "0") + ":" + String(port).padStart(2, "0"),
        ipAddress: "192.0.2." + String(number * 2 + port), state: statuses[index] === "down" ? "down" : "up",
        speed: port === 0 ? 1000000000 : 100000000, updatedAt: now, demoSeed: marker, synthetic: true, schemaVersion: 1
      } }, { upsert: true });
    }
  }

  for (const item of links) {
    const linkId = item.from + ":" + item.to + ":" + item.type;
    d.device_links.updateOne({ from: item.from, to: item.to, type: item.type }, { $setOnInsert: {
      linkId, from: item.from, to: item.to, type: item.type, isSimulated: true,
      simulationSource: item.simulationSource, demoSeed: marker, createdAt: now, schemaVersion: 1
    } }, { upsert: true });
  }

  const eventSpecs = [
    [2, "cpuUsage", 94, 85, "high", "open", "CPU remains above the synthetic threshold"],
    [5, "latencyMs", 420, 250, "high", "acknowledged", "Synthetic path latency is elevated"],
    [8, "packetLossPct", 14, 5, "high", "investigating", "Synthetic packet loss exceeds threshold"],
    [11, "memoryUsage", 95, 90, "high", "open", "Synthetic switch memory pressure"],
    [15, "diskUsage", 96, 90, "medium", "open", "Synthetic reporting disk is nearly full"],
    [18, "availability", 0, 99, "critical", "open", "Synthetic worker is marked unavailable"],
    [19, "diskUsage", 76, 90, "low", "resolved", "Synthetic historical disk warning was resolved"]
  ];
  for (let index = 0; index < eventSpecs.length; index += 1) {
    const [number, metricName, observedValue, threshold, severity, status, message] = eventSpecs[index];
    const suffix = String(index + 1).padStart(2, "0");
    const eventId = "evt-rms-bulk-v1-" + suffix;
    const incidentId = "inc-rms-bulk-v1-" + suffix;
    const deviceId = ids[number - 1];
    const event = { eventId, deviceId, timestamp: now, eventType: "threshold_breach", metricName, observedValue, threshold, message, source: "simulated", severity, incidentId, demoSeed: marker, synthetic: true, schemaVersion: 1 };
    d.events.updateOne({ eventId }, { $set: event }, { upsert: true });
    const timeline = [{ status: "open", at: now }];
    if (status !== "open") timeline.push({ status, at: now, by: "simulated-demo" });
    const incident = {
      incidentId, title: "Synthetic " + metricName + " threshold breach", description: message,
      severity, status, eventIds: [eventId], affectedDeviceIds: [deviceId], firstSeenAt: now, lastSeenAt: now,
      correlationKey: "bulk-rms-v1-" + deviceId + "-" + metricName, timeline,
      assignee: null, demoSeed: marker, synthetic: true, schemaVersion: 1
    };
    if (status === "resolved") incident.resolvedAt = now;
    d.incidents.updateOne({ incidentId }, { $set: incident }, { upsert: true });
    d.alerts.updateOne({ alertId: "alert-" + eventId }, { $set: {
      alertId: "alert-" + eventId, incidentId, channel: "dashboard",
      state: status === "resolved" ? "resolved" : status === "acknowledged" ? "acknowledged" : "queued",
      createdAt: now, demoSeed: marker, synthetic: true, schemaVersion: 1
    } }, { upsert: true });
  }
  return { seeded: true, simulatedDevices: ids.length, interfaces: ids.length * 2, simulatedLinks: links.length, incidents: eventSpecs.length, marker };
}

const mode = process.env.RMS_BULK_FIXTURE_MODE || "preflight";
if (mode === "preflight") {
  assertSafeTargets();
  print(JSON.stringify({ preflight: "safe", simulatedDeviceIds: ids, expectedMetrics: 500000, expectedLogs: 200000, changes: ["metrics_bulk_demo", "metrics_query_demo", "marked bulk-sim fixtures only"] }));
} else if (mode === "reset") {
  print(JSON.stringify(resetBulk()));
} else if (mode === "seed") {
  print(JSON.stringify(seedFixtures()));
} else {
  throw new Error("Unsupported RMS_BULK_FIXTURE_MODE.");
}
