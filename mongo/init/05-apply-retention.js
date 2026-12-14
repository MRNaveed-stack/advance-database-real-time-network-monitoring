// Update metrics time-series TTL from the global settings document (MongoDB 7+).
const d = db.getSiblingDB("rms");
const settings = d.settings.findOne({ settingKey: "global" });
if (!settings || !settings.retentionPolicy || !Number.isInteger(settings.retentionPolicy.metricsDays)) {
  throw new Error("Missing integer settings.retentionPolicy.metricsDays");
}
const seconds = settings.retentionPolicy.metricsDays * 24 * 60 * 60;
const result = d.runCommand({ collMod: "metrics", expireAfterSeconds: seconds });
if (!result.ok) throw new Error(`Unable to update metrics retention: ${result.errmsg}`);
const bulkResult = d.runCommand({ collMod: "metrics_bulk_demo", expireAfterSeconds: seconds });
if (!bulkResult.ok) throw new Error(`Unable to update simulated metrics retention: ${bulkResult.errmsg}`);
if (!Number.isInteger(settings.retentionPolicy.logsDays)) {
  throw new Error("Missing integer settings.retentionPolicy.logsDays");
}
const logSeconds = settings.retentionPolicy.logsDays * 24 * 60 * 60;
const logResult = d.runCommand({ collMod: "logs", index: { keyPattern: { timestamp: 1 }, expireAfterSeconds: logSeconds } });
if (!logResult.ok) throw new Error(`Unable to update logs TTL: ${logResult.errmsg}`);
print(`updated metrics retention to ${settings.retentionPolicy.metricsDays} days and logs retention to ${settings.retentionPolicy.logsDays} days`);
