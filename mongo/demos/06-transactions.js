// ACID demonstration. Requires a replica set; this is not a standalone mongod demo.
const d = db.getSiblingDB("rms_demo");
const session = db.getMongo().startSession();
const tx = session.getDatabase("rms_demo");
const eventId = `tx-${UUID().toString()}`;
const incidentId = `tx-inc-${UUID().toString()}`;
try {
  session.startTransaction();
  tx.events.insertOne({ eventId, deviceId: "switch-01", timestamp: new Date(), eventType: "transaction_demo", metricName: "cpuUsage", observedValue: 99, threshold: 85, message: "Transaction demo event", source: "demo", severity: "high", incidentId, schemaVersion: 1 });
  tx.incidents.insertOne({ incidentId, title: "Transaction demo", description: "Created together with its event", severity: "high", status: "open", eventIds: [eventId], affectedDeviceIds: ["switch-01"], firstSeenAt: new Date(), lastSeenAt: new Date(), resolvedAt: null, correlationKey: incidentId, assignee: null, timeline: [], schemaVersion: 1 });
  tx.alerts.insertOne({ alertId: `alert-${incidentId}`, incidentId, channel: "dashboard", state: "queued", createdAt: new Date(), sentAt: null, acknowledgedAt: null, deliveryError: null, schemaVersion: 1 });
  session.commitTransaction();
  print("event, incident, and alert committed atomically");
} catch (error) {
  session.abortTransaction();
  throw error;
} finally {
  session.endSession();
}

