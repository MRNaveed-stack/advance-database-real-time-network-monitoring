// Run from the repository root with mongosh. This script is safe to repeat.
const validators = JSON.parse(fs.readFileSync("mongo/schema/validators.json", "utf8").replace(/^\uFEFF/, ""));
const existing = new Set(db.getCollectionNames());
const daySeconds = 24 * 60 * 60;

const definitions = {
  devices: { validator: validators.devices },
  interfaces: { validator: validators.interfaces },
  metrics: {
    timeseries: { timeField: "timestamp", metaField: "metadata", granularity: "seconds" },
    expireAfterSeconds: 30 * daySeconds
  },
  metrics_bulk_demo: {
    timeseries: { timeField: "timestamp", metaField: "metadata", granularity: "seconds" },
    expireAfterSeconds: 30 * daySeconds
  },
  metrics_query_demo: {},
  logs: { validator: validators.logs },
  events: { validator: validators.events },
  incidents: { validator: validators.incidents },
  alerts: { validator: validators.alerts },
  services: { validator: validators.services },
  users: { validator: validators.users },
  settings: { validator: validators.settings },
  metrics_rollup_1h: { validator: validators.metrics_rollup_1h },
  metrics_rollup_1d: { validator: validators.metrics_rollup_1d },
  live_feed: { capped: true, size: 5 * 1024 * 1024, max: 5000, validator: validators.live_feed },
  device_links: { validator: validators.device_links },
  stream_state: { validator: validators.stream_state },
  metrics_overflow: { validator: validators.metrics_overflow },
  incidents_archive: { validator: validators.incidents_archive }
};

for (const [name, definition] of Object.entries(definitions)) {
  if (!existing.has(name)) {
    const options = {};
    if (definition.validator) {
      options.validator = definition.validator;
      options.validationLevel = "moderate";
      options.validationAction = "error";
    }
    if (definition.timeseries) {
      options.timeseries = definition.timeseries;
      options.expireAfterSeconds = definition.expireAfterSeconds;
    }
    if (definition.capped) {
      options.capped = true;
      options.size = definition.size;
      options.max = definition.max;
    }
    db.createCollection(name, options);
    print(`created ${name}`);
  } else if (definition.validator && !definition.timeseries) {
    if (definition.capped) {
      const info = db.getCollectionInfos({ name })[0];
      if (!info.options.capped) throw new Error(`${name} exists but is not capped; migrate it explicitly`);
    }
    db.runCommand({
      collMod: name,
      validator: definition.validator,
      validationLevel: "moderate",
      validationAction: "error"
    });
    print(`updated validator ${name}`);
  } else if (definition.timeseries) {
    // MongoDB time-series collections do not support collection schema validators.
    // The matching JSON Schema is applied by the Go ingestion layer.
    print(`verified time-series collection ${name}; enforce its JSON Schema in the ingestion layer`);
  } else if (definition.capped) {
    const info = db.getCollectionInfos({ name })[0];
    if (!info.options.capped) throw new Error(`${name} exists but is not capped; migrate it explicitly`);
    print(`verified capped collection ${name}`);
  }
}
