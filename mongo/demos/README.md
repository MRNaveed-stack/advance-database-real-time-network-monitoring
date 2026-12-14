# MongoDB initialization and demonstrations

All `mongosh` scripts here target `rms_demo` unless their filenames begin with an init number. Run demo fixtures only against `rms_demo`; reset is guarded by the database name and `RMS_ALLOW_DEMO_RESET=1`. Run operational `mongo/init/*.js` scripts against the secured `rms` database from the Mongo host or a trusted SSM session. Secrets are read only from process environment variables populated from SSM; none are arguments, source files, or output.

`00-fixtures.js` creates isolated sample devices, metrics, events, incidents, and topology. Run `01-crud.js`, `02-query-operators.js`, `03-indexes.js`, `04-aggregation.js`, `05-geo-graph.js`, `06-transactions.js`, and `07-change-stream.js` after fixtures. Transactions and Change Streams require the configured `rs0` replica set.

The Node.js and PyMongo examples are read-only and expect an authenticated connection URI in `RMS_MONGODB_URI` supplied by SSM at runtime. Never put a connection URI in a command line or repository file.
