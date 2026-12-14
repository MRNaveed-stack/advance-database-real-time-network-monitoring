# MongoDB module

Database name: `rms`. `schema/validators.json` contains MongoDB JSON Schema validators for regular collections and the application-side contract for the metrics time-series collection. `init/00-create-collections.js` is idempotent; subsequent scripts create indexes and roles/users, seed defaults, and apply configured TTLs.

The metric collection uses `timestamp`, `metadata: {deviceId, sourceType, metricGroup}`, `granularity: seconds`, and a default 30-day TTL. Log TTL defaults to 14 days. Only telemetry is expired; incidents and `incidents_archive` have no TTL. The `live_feed` collection is capped at 5 MB/5,000 documents.

Run initialization from a trusted Mongo host or SSM session. `02-bootstrap-root.js` is the one-time localhost-exception step on a fresh mongod. Then authenticate as `rmsRoot` and run `00-create-collections.js`, `01-indexes.js`, `03-roles-users.js`, `04-seed.js`, and `05-apply-retention.js`. Set the required `RMS_*` environment variables by reading SSM SecureStrings at runtime; scripts print variable names and operation results, never credential values.

For course demonstrations, switch to `rms_demo`, run `demos/00-fixtures.js`, then follow `demos/README.md`. Demo scripts never target the production database. They include CRUD, query operators, indexes/explain, aggregation, GeoJSON, graph traversal, ACID transactions, and Change Streams.
