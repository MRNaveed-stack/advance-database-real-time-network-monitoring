// Run after 00-fixtures.js. All output collections belong only to rms_demo.
const d = db.getSiblingDB("rms_demo");
function pipeline(name) {
  return JSON.parse(fs.readFileSync(`backend/internal/db/pipelines/${name}.json`, "utf8").replace(/^\uFEFF/, ""));
}

print("aggregation:dashboard-summary"); printjson(d.devices.aggregate(pipeline("dashboard-summary")).toArray());
print("aggregation:top-noisy-devices"); printjson(d.events.aggregate(pipeline("top-noisy-devices")).toArray());
print("aggregation:latency-buckets"); printjson(d.metrics.aggregate(pipeline("latency-buckets")).toArray());
print("aggregation:latency-bucket-auto"); printjson(d.metrics.aggregate(pipeline("latency-bucket-auto")).toArray());
print("aggregation:device-latest-incident"); printjson(d.devices.aggregate(pipeline("device-latest-incident")).toArray());
print("aggregation:blast-radius"); printjson(d.device_links.aggregate(pipeline("blast-radius")).toArray());
print("aggregation:incident-event-join"); printjson(d.incidents.aggregate(pipeline("incident-event-join")).toArray());
d.metrics.aggregate(pipeline("rollup-hourly"));
d.metrics_rollup_1h.aggregate(pipeline("rollup-daily"));
d.incidents.aggregate(pipeline("archive-resolved"));
d.events.aggregate(pipeline("top-noisy-out"));
printjson({
  hourlyRollups: d.metrics_rollup_1h.countDocuments(),
  dailyRollups: d.metrics_rollup_1d.countDocuments(),
  archivedIncidents: d.incidents_archive.countDocuments(),
  noisySnapshot: d.demo_noisy_snapshot.find().toArray()
});
