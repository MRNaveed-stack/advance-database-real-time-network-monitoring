// Idempotently create the required query, uniqueness, TTL, and geospatial indexes.
const d = db.getSiblingDB("rms");

// Backfill stable API ids on links created by the earlier from/to/type schema.
d.device_links.updateMany(
  { linkId: { $exists: false } },
  [{ $set: { linkId: { $concat: ["$from", ":", "$to", ":", "$type"] }, createdAt: { $ifNull: ["$createdAt", new Date()] }, schemaVersion: { $ifNull: ["$schemaVersion", 1] } } }]
);

const indexes = [
  ["devices", { deviceId: 1 }, { unique: true, name: "uq_devices_deviceId" }],
  ["devices", { sourceType: 1, status: 1 }, { name: "idx_devices_source_status" }],
  ["devices", { location: "2dsphere" }, { name: "geo_devices_location" }],
  ["devices", { tags: 1 }, { name: "idx_devices_tags" }],
  ["devices", { status: 1 }, { name: "idx_devices_non_up", partialFilterExpression: { status: { $in: ["down", "degraded", "unknown"] } } }],
  ["devices", { ingestTokenHash: 1 }, { name: "sparse_devices_token_hash", sparse: true }],
  ["interfaces", { interfaceId: 1 }, { unique: true, name: "uq_interfaces_interfaceId" }],
  ["interfaces", { deviceId: 1, name: 1 }, { name: "idx_interfaces_device_name" }],
  ["metrics", { "metadata.deviceId": 1, timestamp: -1 }, { name: "esr_metrics_device_time" }],
  ["metrics_bulk_demo", { "metadata.deviceId": 1, timestamp: -1 }, { name: "idx_bulk_metrics_device_time" }],
  ["metrics_query_demo", { "metadata.deviceId": 1, timestamp: -1 }, { name: "idx_query_demo_device_time" }],
  ["logs", { timestamp: 1 }, { name: "ttl_logs_timestamp", expireAfterSeconds: 14 * 24 * 60 * 60 }],
  ["logs", { message: "text" }, { name: "text_logs_message" }],
  ["logs", { "fields.$**": 1 }, { name: "wildcard_logs_fields" }],
  ["logs", { deviceId: 1, timestamp: -1 }, { name: "idx_logs_device_time" }],
  ["events", { deviceId: 1, timestamp: -1 }, { name: "idx_events_device_time" }],
  ["events", { severity: 1, timestamp: -1 }, { name: "idx_events_severity_time" }],
  ["events", { incidentId: 1 }, { name: "partial_events_incident", partialFilterExpression: { incidentId: { $exists: true } } }],
  ["events", { eventId: 1 }, { unique: true, name: "uq_events_eventId" }],
  ["incidents", { status: 1, severity: -1, lastSeenAt: -1 }, { name: "idx_incidents_status_severity_seen" }],
  ["incidents", { correlationKey: 1 }, { unique: true, name: "uq_incidents_open_correlation", partialFilterExpression: { status: { $in: ["open", "acknowledged", "investigating"] } } }],
  ["incidents", { affectedDeviceIds: 1 }, { name: "multi_incidents_affected_devices" }],
  ["incidents", { incidentId: 1 }, { unique: true, name: "uq_incidents_incidentId" }],
  ["alerts", { incidentId: 1, createdAt: -1 }, { name: "idx_alerts_incident_created" }],
  ["services", { serviceId: 1 }, { unique: true, name: "uq_services_serviceId" }],
  ["services", { deviceId: 1, currentState: 1 }, { name: "idx_services_device_state" }],
  ["users", { email: 1 }, { unique: true, name: "uq_users_email" }],
  ["settings", { settingKey: 1 }, { unique: true, name: "uq_settings_key" }],
  ["metrics_rollup_1h", { deviceId: 1, timestamp: -1 }, { unique: true, name: "uq_rollup_1h_device_time" }],
  ["metrics_rollup_1d", { deviceId: 1, timestamp: -1 }, { unique: true, name: "uq_rollup_1d_device_time" }],
  ["live_feed", { timestamp: -1 }, { name: "idx_live_feed_time" }],
  ["device_links", { from: 1, to: 1, type: 1 }, { unique: true, name: "uq_device_links_edge" }],
  ["device_links", { linkId: 1 }, { unique: true, name: "uq_device_links_linkId" }],
  ["stream_state", { streamName: 1 }, { unique: true, name: "uq_stream_state_name" }],
  ["metrics_overflow", { "metadata.deviceId": 1, timestamp: -1 }, { name: "idx_metrics_overflow_device_time" }],
  ["incidents_archive", { incidentId: 1 }, { unique: true, name: "uq_incidents_archive_id" }],
  ["incidents_archive", { archivedAt: -1 }, { name: "idx_incidents_archive_date" }]
];

for (const [collection, key, options] of indexes) {
  d.getCollection(collection).createIndex(key, options);
}
print(`ensured ${indexes.length} indexes`);
