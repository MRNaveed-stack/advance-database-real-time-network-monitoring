// Change Streams require replica-set mode. The resume token is stored in rms_demo.
const d = db.getSiblingDB("rms_demo");
const state = d.stream_state.findOne({ streamName: "events" });
const options = state ? { resumeAfter: state.resumeToken } : {};
const stream = d.events.watch([], options);
const eventId = `stream-${UUID().toString()}`;
d.events.insertOne({ eventId, deviceId: "router-01", timestamp: new Date(), eventType: "change_stream_demo", message: "Change stream demonstration", source: "demo", severity: "low", incidentId: null, schemaVersion: 1 });
const change = stream.tryNext();
if (!change) {
  stream.close();
  throw new Error("No change was observed; check replica-set mode and stream permissions");
}
d.stream_state.updateOne(
  { streamName: "events" },
  { $set: { resumeToken: change._id, updatedAt: new Date(), schemaVersion: 1 } },
  { upsert: true }
);
stream.close();
printjson({ operationType: change.operationType, resumeTokenPersisted: true });

