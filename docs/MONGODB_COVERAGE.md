# MongoDB course topic coverage

This table follows the supplied `MongoDB_Only_Course_Topics.pdf` bullet by bullet. Demos use the isolated `rms_demo` database. Production-only procedures run through SSM after MongoDB is deployed.

| Course topic | Implementation | Demo / verification |
|---|---|---|
| **1. NoSQL & MongoDB Foundations** | | |
| NoSQL types: document, key-value, column-family, graph | `docs/ARCHITECTURE.md` compares the document model with the graph use of `device_links`; other NoSQL types are contrasted conceptually. | `docs/ARCHITECTURE.md` |
| Relational databases vs. document databases | Device, event, and incident relationships are documented against normalized relational rows. | `docs/ARCHITECTURE.md`; `mongo/demos/09-foundations.js` |
| MongoDB server, mongosh, Compass, and Atlas | MongoDB runs on the private EC2 host; mongosh/Compass administration uses SSM forwarding; self-hosted Community is chosen instead of Atlas. | `docs/ARCHITECTURE.md`; `docs/RUNBOOK.md` |
| BSON vs. JSON; ObjectId, Date, Decimal128, other BSON types | BSON types are used for database IDs where appropriate, dates, geospatial coordinates, binary resume tokens, and Decimal128 if money is introduced. | `mongo/demos/09-foundations.js` |
| JSON syntax: objects, arrays, key/value pairs, nested data | Validators, device documents, GeoJSON, embedded incident timelines, and nested metric metadata use these shapes. | `mongo/schema/validators.json`; `mongo/demos/00-fixtures.js` |
| Documents, collections, and databases | `rms` is the app database; collections are described in `mongo/README.md`; `rms_demo` isolates course examples. | `mongo/demos/09-foundations.js` |
| Installing/configuring MongoDB locally or on Atlas | Local MongoDB is deliberately avoided; the production Community server is configured on EC2. | `docs/ARCHITECTURE.md`; Phase 6 cloud-init procedure |
| Connecting with mongosh and Compass | Access uses SSM Session Manager port forwarding and TLS; no public MongoDB listener. | `docs/RUNBOOK.md`; Phase 6 connection procedure |
| **2. Database & Collection Management** | | |
| Select a database with `use` | Shell examples select `rms_demo`; initialization targets `rms`. | `mongo/demos/09-foundations.js`; `mongo/README.md` |
| Current database and listing with `db` / `show dbs` | Shell context and `listDatabases` equivalent are shown. | `mongo/demos/09-foundations.js` |
| Implicit database creation on first insert | Demonstrated conceptually with the isolated demo database; fixture insert creates its collections as needed. | `mongo/demos/00-fixtures.js` |
| Default `test` database | The default namespace is described; demos use `rms_demo` instead to isolate writes. | `mongo/demos/09-foundations.js`; `mongo/demos/README.md` |
| Drop a database with `db.dropDatabase()` | Explicit reset is limited to `rms_demo` and requires `RMS_ALLOW_DEMO_RESET=1`. | `mongo/demos/08-reset-demo.js` |
| Create collections with `db.createCollection()` | Idempotent initializer creates standard, time-series, and capped collections. | `mongo/init/00-create-collections.js`; `mongo/demos/10-collection-management.js` |
| List collections with `show collections` | Collection names and `listCollections` are demonstrated. | `mongo/demos/10-collection-management.js` |
| Drop collections with `db.collection.drop()` | Destructive examples are restricted to demo data; reset is explicit and guarded. | `mongo/demos/08-reset-demo.js`; `mongo/demos/README.md` |
| Capped collections | `live_feed` is capped at 5 MB / 5,000 records. | `mongo/init/00-create-collections.js`; `mongo/demos/10-collection-management.js` |
| Collection and schema validation | Regular collections use JSON Schema with moderate/error policy; metrics validation is enforced in Go because MongoDB time-series collections do not support server validators. | `mongo/schema/validators.json`; `mongo/init/00-create-collections.js`; `docs/DECISIONS.md` |
| **3. CRUD Operations** | | |
| `insertOne()` and `insertMany()` | Seed data and telemetry batches use single and bulk inserts. | `mongo/demos/01-crud.js`; `mongo/demos/00-fixtures.js`; Phase 3 ingest API |
| `find()` and `findOne()` | Device, event, incident, and metric reads use filters and indexed fields. | `mongo/demos/01-crud.js`; `mongo/demos/02-query-operators.js` |
| `pretty()` | Shell output formatting is shown. | `mongo/demos/01-crud.js`; `mongo/demos/02-query-operators.js` |
| `updateOne()`, `updateMany()`, `replaceOne()` | CRUD demo uses all three on demo-only records. | `mongo/demos/01-crud.js` |
| `$set`, `$unset`, `$inc`, `$push`, `$pull`, `$addToSet`, `$pop`, `$rename`, `$currentDate` | Each update operator is shown in the isolated CRUD example. | `mongo/demos/01-crud.js` |
| `deleteOne()` and `deleteMany()` | Deletes are limited to demo records. | `mongo/demos/01-crud.js` |
| Upsert option | Device registration and settings use idempotent upserts. | `mongo/demos/01-crud.js`; `mongo/init/04-seed.js`; Phase 3 API |
| Bulk writes | Telemetry uses unordered bulk insert; course demo uses `bulkWrite()`. | Phase 3 ingestion; `mongo/demos/01-crud.js` |
| **4. Document Modeling & Schema Design** | | |
| Embedding vs. referencing | Incident timeline and recent-event subset are embedded; interfaces/events reference devices/incidents. | `mongo/schema/validators.json`; `docs/ARCHITECTURE.md` |
| 1:1, 1:few, 1:many, many:many | User/settings, interface/device, events/incident, and topology edges illustrate the relationship cardinalities. | `docs/ARCHITECTURE.md`; `mongo/demos/05-geo-graph.js` |
| Map ER diagrams to document models | Proposal entities map to named collections and embedded timeline fields. | `docs/ARCHITECTURE.md`; SRS mapping |
| Denormalization and trade-offs | `deviceName` is an Extended Reference on interfaces; incident recent events are a bounded subset. | `mongo/schema/validators.json`; `docs/ARCHITECTURE.md` |
| Bucket pattern | Time-series `metrics` buckets timestamped samples. | `mongo/init/00-create-collections.js`; `backend/internal/db/pipelines/rollup-hourly.json` |
| Subset pattern | Incident `recentEvents` is bounded to 20 entries while full events remain referenced. | `mongo/schema/validators.json` |
| Attribute pattern | Flexible metric measurements are optional fields; nested log fields support source-specific attributes. | `mongo/schema/validators.json` |
| Extended Reference pattern | Interfaces carry `deviceName` for list views. | `mongo/schema/validators.json` |
| Computed pattern | Hourly and daily metric summaries are materialized by `$merge`. | `backend/internal/db/pipelines/rollup-hourly.json`; `rollup-daily.json` |
| Outlier pattern | `metrics_overflow` holds exceptional high-volume device data. | `mongo/schema/validators.json`; Phase 3 ingest routing |
| Polymorphic pattern | Event documents share a base shape and vary by `eventType` / metric fields. | `mongo/schema/validators.json`; `mongo/demos/00-fixtures.js` |
| Archive pattern | Resolved incidents older than one year are copied to `incidents_archive`; incidents themselves have no TTL. | `backend/internal/db/pipelines/archive-resolved.json` |
| Schema Versioning pattern | Application documents require integer `schemaVersion`. | `mongo/schema/validators.json`; `mongo/init/04-seed.js` |
| 16 MB limit and working set | Unbounded metrics/events stay out of incident documents; embedded recent events are capped. | `docs/ARCHITECTURE.md` |
| Design schemas for read/write patterns | ESR metric index, per-device event/log indexes, and indexed incident filters follow query access paths. | `mongo/init/01-indexes.js`; Phase 3 `docs/API.md` |
| **5. Basic Querying** | | |
| `find()` with no arguments | Returns demo device documents. | `mongo/demos/02-query-operators.js` |
| Equality `{field: value}` | Device status/source equality filters. | `mongo/demos/02-query-operators.js` |
| Projection include/exclude fields | Device and log queries project response fields. | `mongo/demos/02-query-operators.js` |
| Dot notation | Queries nested GeoJSON and metric metadata. | `mongo/demos/02-query-operators.js` |
| Array fields and exact element matching | Tag membership and interface/event arrays are queried. | `mongo/demos/02-query-operators.js` |
| `$elemMatch` for multiple conditions | Incident timeline items are filtered by status and date type together. | `mongo/demos/02-query-operators.js` |
| `$size` array length | Filter devices by tag count. | `mongo/demos/02-query-operators.js` |
| Array index access with dot notation | Query the first GeoJSON coordinate and first tag. | `mongo/demos/02-query-operators.js` |
| **6. Comparison & Logical Operators** | | |
| `$eq` and `$ne` | Equality and non-up status filters. | `mongo/demos/02-query-operators.js` |
| `$gt`, `$gte`, `$lt`, `$lte` | Metric range filtering. | `mongo/demos/02-query-operators.js` |
| `$in` and `$nin` | Multi-status filtering; `$nin` included in operator reference. | `mongo/demos/02-query-operators.js`; API filters in Phase 3 |
| `$exists` | Optional fields and timestamps. | `mongo/demos/02-query-operators.js` |
| `$type` | BSON date checks. | `mongo/demos/02-query-operators.js` |
| `$all` | Match devices with all specified tags. | `mongo/demos/02-query-operators.js` |
| `$and`, `$or`, `$not`, `$nor` | Logical status/source combinations. | `mongo/demos/02-query-operators.js` |
| Nested logical combinations | Combined status and source predicates. | `mongo/demos/02-query-operators.js`; Phase 3 filters |
| `$regex` and regex literals | Case-insensitive device-name search. | `mongo/demos/02-query-operators.js` |
| `$text` search | Text index on log message and a full-text query. | `mongo/init/01-indexes.js`; `mongo/demos/02-query-operators.js` |
| GeoJSON `$near` and `$geoWithin` | Device points use a `2dsphere` index; the authenticated map query supports radius search and a GeoJSON polygon bounding box. | `mongo/init/01-indexes.js`; `backend/internal/db/resources.go`; `GET /devices/geo` |
| **7. Sorting, Pagination & Result Shaping** | | |
| `sort({field: 1/-1})` | Newest events and metrics first. | `mongo/demos/02-query-operators.js` |
| Multi-field sorting | CRUD demo sorts by count and ID. | `mongo/demos/01-crud.js` |
| `limit()` | Recent-event and top-N response limits. | `mongo/demos/02-query-operators.js`; pipeline JSON |
| `skip()` | Skip-based demo pagination. | `backend/internal/db/pipelines/top-noisy-devices.json` |
| Pagination with sort/skip/limit | Stable ordering plus bounded skip/limit pagination is implemented for device, incident, event, log, and user lists. | `backend/internal/db/`; Go HTTP handler tests |
| `countDocuments()` and `estimatedDocumentCount()` | Exact and estimated counts. | `mongo/demos/02-query-operators.js` |
| `distinct()` | Distinct device types. | `mongo/demos/02-query-operators.js` |
| **8. Indexing Fundamentals** | | |
| Purpose: query performance and working-set efficiency | ESR metric access and device/event list indexes. | `mongo/init/01-indexes.js`; `mongo/demos/03-indexes.js` |
| B-tree overview | Ordered single/compound indexes are discussed with examples. | `docs/MONGODB_COVERAGE.md`; `mongo/demos/03-indexes.js` |
| Single-field and compound indexes | Device IDs/status and device-time indexes. | `mongo/init/01-indexes.js` |
| Multikey indexes | Tags and affected-device arrays. | `mongo/init/01-indexes.js` |
| Unique, sparse, and partial indexes | Device/user IDs, sparse token hash, non-up and open-incident partial indexes. | `mongo/init/01-indexes.js` |
| TTL indexes | Metric time-series expiry and logs TTL. | `mongo/init/00-create-collections.js`; `mongo/init/01-indexes.js`; `mongo/init/05-apply-retention.js` |
| Text and wildcard indexes | Log message text index and wildcard on `fields.*`. | `mongo/init/01-indexes.js` |
| `createIndex()` | Idempotent index initialization. | `mongo/init/01-indexes.js`; `mongo/demos/03-indexes.js` |
| `getIndexes()` | Inspect installed indexes. | `mongo/demos/03-indexes.js` |
| `dropIndex()` | Drop a scratch demo index only. | `mongo/demos/03-indexes.js` |
| ESR field ordering | Equality device ID, descending timestamp sort, and range examples. | `mongo/init/01-indexes.js`; `mongo/demos/03-indexes.js` |
| Covered queries and index intersection | Covered device ID projection and multi-predicate explain; planner output is compared. | `mongo/demos/03-indexes.js` |
| `hint()` | Force a named index for plan comparison. | `mongo/demos/03-indexes.js` |
| `explain()` | `executionStats` for indexed and unindexed queries. | `mongo/demos/03-indexes.js` |
| `totalKeysExamined`, `totalDocsExamined`, `nReturned` | Admin query-performance endpoint returns these counters and execution time for indexed and natural-scan variants. | `backend/internal/db/resources.go`; `/admin/query-performance` |
| Index performance analysis | Named-index hints are compared against natural scans with explain executionStats; figures are measured from the connected database at request time. | `mongo/demos/03-indexes.js`; admin Query performance page |
| **9. Aggregation Pipeline Fundamentals** | | |
| Aggregation framework and pipeline concept | JSON pipeline files are reusable by the Go data layer. | `backend/internal/db/pipelines/`; `mongo/demos/04-aggregation.js` |
| `aggregate()` syntax | Shell runs the stored pipelines. | `mongo/demos/04-aggregation.js` |
| `$match` | Filter by device/status/time. | Pipeline JSON files |
| `$project` | Shape rollups and responses. | Pipeline JSON files |
| `$sort` | Order metrics, events, and summaries. | Pipeline JSON files |
| `$limit` and `$skip` | Top-N and pagination. | `top-noisy-devices.json` |
| `$count` | Dashboard totals and count output. | `dashboard-summary.json` |
| **10. Aggregation Pipeline Advanced Stages** | | |
| `$group` | Metric rollups, severity counts, and noisy devices. | `rollup-hourly.json`; `incident-event-join.json` |
| `$sum`, `$avg`, `$min`, `$max`, `$first`, `$last`, `$push`, `$addToSet` | Hourly rollups summarize raw samples; daily averages weight hourly values by sample count so uneven hours are not biased. | `rollup-hourly.json`; `rollup-daily.json` |
| `$unwind` | Expand incident event IDs for event joins. | `incident-event-join.json` |
| `$addFields` and `$set` | Build hour buckets, source labels, and archive metadata. | `rollup-hourly.json`; `archive-resolved.json` |
| `$lookup` | Latest incident per device and event/incident join. | `device-latest-incident.json`; `incident-event-join.json` |
| `$graphLookup` | Traverse topology dependencies for blast radius. | `blast-radius.json`; `mongo/demos/05-geo-graph.js` |
| `$facet` | Single dashboard summary returns health, incidents, events, and totals. | `dashboard-summary.json` |
| `$bucket` and `$bucketAuto` | Latency histograms. | `latency-buckets.json`; `latency-bucket-auto.json` |
| `$out` and `$merge` | Demo materialization and scheduled hourly/daily rollups. | `top-noisy-out.json`; `rollup-hourly.json`; `rollup-daily.json` |
| Multi-stage match/unwind/group/sort/project | Incident/event severity pipeline. | `incident-event-join.json` |
| SQL `GROUP BY` and `COUNT(*)` equivalents | Side-by-side SQL and Mongo syntax will be included in the viva notes below. | `docs/MONGODB_COVERAGE.md` |
| **11. Advanced MongoDB Topics** | | |
| Multi-document ACID transactions | Event, incident, and alert are created atomically. | `mongo/demos/06-transactions.js`; Phase 3 incident service |
| Replication and replica sets | Single-node `rs0` supports transactions and Change Streams. | `docs/ARCHITECTURE.md`; Phase 6 Mongo setup |
| Sharding and horizontal scaling | Sharding is documented only; proposed key is `{metadata.deviceId: "hashed", timestamp: 1}` for metrics. | `docs/ARCHITECTURE.md` |
| Change Streams | Resume token persists in `stream_state`; app SSE watches regular collections. | `mongo/demos/07-change-stream.js`; Phase 3 SSE |
| PyMongo and Node.js drivers | Read-only driver examples use env-provided SSM URI. | `mongo/demos/pymongo-readonly.py`; `mongo/demos/node-readonly.js` |
| Authentication, roles, authorization | Root, app, backup, and read-only roles/users are idempotently configured. | `mongo/init/02-bootstrap-root.js`; `mongo/init/03-roles-users.js` |
| `mongodump` / `mongorestore` | Nightly encrypted backup and isolated restore verification will be added with Mongo deployment scripts. | Phase 6 backup service; `docs/RUNBOOK.md` |
| Performance monitoring and profiler | `slowms: 100` and explain statistics are part of Mongo host configuration. | Phase 6 mongod config; `mongo/demos/03-indexes.js` |
| JSON Schema validation | Validators apply to regular collections; time-series metrics use app-side validation due MongoDB limitation. | `mongo/schema/validators.json`; `mongo/init/00-create-collections.js` |
| **12. MongoDB Application Development & Deployment** | | |
| Official drivers | Go uses the official MongoDB Go driver; Node/Python read-only course examples are included. | Phase 3 `backend/go.mod`; driver demo scripts |
| Data-access layer and CRUD | Go repository methods and authenticated CRUD endpoints cover devices, topology links, settings, and users; telemetry supports text search and time-series reads. | `backend/internal/db/`; `backend/internal/httpapi/`; OpenAPI contract |
| REST APIs backed by MongoDB | Go `chi` API maps validated requests to repository operations. | Phase 3 `backend/internal/http/`; API docs |
| Secure configuration and connection management | App reads database URI/passwords and TLS material from SSM at boot. | `infra/modules/secrets/`; Phase 6 user data |
| Deploying MongoDB-backed apps | Terraform provisions private Mongo host and app host; Caddy serves TLS. | `infra/modules/compute_mongo/`; `infra/modules/compute_app/` |
| Availability, backups, monitoring | Single-node trade-offs, S3 backups, SSM, profiler, and teardown are documented. | `docs/ARCHITECTURE.md`; `docs/RUNBOOK.md` |

### SQL comparison

| SQL | MongoDB aggregation |
|---|---|
| `SELECT deviceId, AVG(cpuUsage) FROM metrics WHERE timestamp >= ? GROUP BY deviceId` | `[{ $match: { timestamp: { $gte: from } } }, { $group: { _id: "$metadata.deviceId", cpuAvg: { $avg: "$cpuUsage" } } }, { $project: { deviceId: "$_id", cpuAvg: 1, _id: 0 } }]` |
| `SELECT severity, COUNT(*) FROM incidents WHERE status <> 'resolved' GROUP BY severity` | `[{ $match: { status: { $ne: "resolved" } } }, { $group: { _id: "$severity", count: { $sum: 1 } } }]` |
