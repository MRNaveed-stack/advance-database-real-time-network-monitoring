# How RMS works: platform and MongoDB guide

This guide follows the running code and MongoDB schema. It explains how telemetry moves through the application, what each collection stores, and which MongoDB features the application actually uses. It separates application behavior from course-only examples and from planned AWS infrastructure.

## Current deployment and scope

The active deployment is local:

| Component | Current role |
|---|---|
| Windows PC | Runs the Go API, React/Vite dashboard, authenticated MongoDB Community service, Windows agent, and normal simulator. |
| Ubuntu VM `linux-01` | Runs the Linux agent and sends measured telemetry over the VirtualBox host-only network. |
| Windows device `windows-01` | The Windows agent reports measured host metrics and interface metadata. It does not read personal files, browser data, or personal logs. |
| Go simulator | Sends generated measurements for devices marked simulated. Simulated records and failures are tagged so they can be distinguished from agent data. |
| MongoDB | Stores device state, telemetry, events, incidents, settings, user records, and topology. It listens on Windows localhost and runs as a one-member replica set named `rs0`. |
| AWS/Terraform | Terraform and deployment code remain in the repository, but AWS is not deployed or used by this local setup. |

The API is at `http://192.168.56.1:8080`; the dashboard is at `http://127.0.0.1:5173`; MongoDB is at `127.0.0.1:27017`. The host-only API address lets Ubuntu reach the API while the database stays local to Windows. The SRS originally proposed a Kali VirtualBox source; the current operator-selected scope is Ubuntu `linux-01` plus this Windows PC. See [SRS deviations](SRS_DEVIATIONS.md).

At the time of writing, a read-only query found 30 device documents, 29 with valid saved GeoJSON points. Counts can change as devices or demo data change. Older Ubuntu log documents remain in MongoDB at the owner's request; their contents were not inspected. Current Ubuntu log paths are disabled, and the Windows agent does not collect logs. Ubuntu's interface CIDR allowlist is not configured, so its reported interface inventory may include NAT interfaces as well as the host-only interface; this is a known gap.

The Map page uses saved device points and OpenStreetMap street tiles. Tile requests require Internet access and reveal the viewed map area to OpenStreetMap. There is no automatic reverse geocoder: browser geolocation supplies coordinates, and a place/address label is user-entered. Follow the [OpenStreetMap tile policy](https://operations.osmfoundation.org/policies/tiles/); its public tile service is best-effort and does not permit bulk prefetching or offline tile downloads.

## End-to-end platform flow

```mermaid
flowchart LR
  WinAgent[Windows agent<br/>windows-01] -->|register, metrics| API[Go API<br/>192.168.56.1:8080]
  UbuntuAgent[Ubuntu agent<br/>linux-01] -->|register, metrics| API
  Simulator[Go simulator<br/>marked synthetic fleet] -->|synthetic batches| API
  Browser[React dashboard<br/>127.0.0.1:5173] <-->|REST and SSE| API
  API <-->|authenticated reads and writes| Mongo[(MongoDB Community<br/>rms / rs0)]
  Mongo -. Change Streams .-> API
  Browser -->|visible map tiles| OSM[OpenStreetMap tile service]
```

### 1. Register a device

An agent or the simulator registers a stable `deviceId`, device metadata, and any interfaces it measured. The registration token is checked against a hash stored on the matching device document; the raw token is not stored in MongoDB. `backend/internal/db/mongo.go` uses an upsert for the device and each interface: a first registration creates it, while a later registration updates current fields without changing the original `createdAt`.

Interfaces are separate documents because one device can have multiple network adapters, and their state can change independently. Each interface has its own `interfaceId` and a `deviceId` reference. A copied `deviceName` is an extended reference used to render interface lists without first looking up the device name.

### 2. Receive and validate metrics

The agent or simulator posts a batch to the Go API. The API checks the token, device identity, timestamp, and metric ranges before calling the Mongo repository. A missing measurement stays missing; the API does not invent a value for a metric the source did not provide.

The repository writes each sample to the `metrics` time-series collection. Its `timestamp` is the time field and its `metadata` contains stable grouping information such as `deviceId`, `sourceType`, and `metricGroup`. Marked simulator data also carries a simulation marker. This keeps high-volume samples out of the slower-changing device document.

The detector compares incoming measurements with configurable settings. When a breach persists for the configured number of samples, it creates an event and correlates it with an active incident. A dashboard alert record is created with the incident. Email and webhook delivery workers are not part of the current application.

### 3. Commit operational state and event records

MongoDB time-series writes cannot participate in multi-document transactions. RMS therefore writes metric samples first. It then uses a replica-set transaction for the device heartbeat/status update and the related event, incident, alert, and silence-recovery writes. If that transaction fails, the already-written metric sample can remain without its related incident update; this is the boundary chosen to comply with MongoDB's time-series transaction restriction.

After a successful transaction, the API appends recent event summaries to `live_feed`. MongoDB also excludes capped collections from multi-document transactions, so `live_feed` is a recent-activity mirror, not the durable event record.

### 4. Detect a device that stops reporting

The background silent-device checker reads the polling interval from `settings`. Its timeout is the greater of three poll intervals or 15 seconds. The SRS does not specify a three-second timeout. At one-second local polling, a three-second gap alone does not trigger an alert. A device that remains silent past the calculated timeout is marked down and a backend `device_silent` event is correlated into an incident. When telemetry resumes, the API resolves only a linked backend-generated silence incident; it does not automatically close unrelated threshold incidents.

### 5. Read data for the dashboard

The React app gets devices, metrics, interfaces, logs, events, incidents, and settings through authenticated REST endpoints. Metric history uses raw samples for short ranges and materialized hourly or daily rollups for longer ranges. The Overview endpoint uses a `$facet` pipeline to calculate device health, incident counts, recent events, and total devices in one aggregation request.

For live updates, the API watches `events`, `incidents`, and `devices` with MongoDB Change Streams. It persists each stream's resume token in `stream_state`; after a restart, it asks MongoDB to resume from the last saved token. The API fans changes out to browser clients with Server-Sent Events (SSE). The dashboard uses REST for initial data and SSE for ongoing updates.

The map reads saved GeoJSON points from the devices API. Its nearby-search mode calls the API's `$near` query. The API also implements a bounding-box `$geoWithin` endpoint, although the current map UI exposes all-saved-points and nearby search. Leaflet converts stored GeoJSON `[longitude, latitude]` into Leaflet `[latitude, longitude]` at render time and filters invalid points. The map uses online OpenStreetMap tiles; the stored coordinates and user-entered location label stay in RMS.

## MongoDB collections and data relationships

The active application database is `rms`. MongoDB does not enforce relational foreign keys; Go code and indexes maintain the application's stable IDs and relationships.

| Collection | What it stores | Modeling choice and use |
|---|---|---|
| `devices` | Device identity, type, source, current status, `lastSeenAt`, tags, GeoJSON location, and a hash of its ingestion token. | One document per device. `deviceId` is the stable application ID. Never expose the token hash in API responses. |
| `interfaces` | One measured interface per document, including name, state, IP, and update time. | Referenced to `devices` by `deviceId`; `deviceName` is copied for common list displays. |
| `metrics` | Timestamped CPU, memory, disk, bandwidth, latency, packet-loss, and availability measurements. | Time-series collection; references its device through `metadata.deviceId`. Optional measurements are omitted. |
| `logs` | Timestamp, device, source, severity, message, and structured fields. | Separate documents with text and device/time indexes. 14-day TTL is configured. Current real agents do not send new logs. |
| `events` | A threshold or availability event, including `eventType`, metric, severity, timestamp, and optional `incidentId`. | One event per occurrence. `deviceId` and `incidentId` reference other documents. Event kinds share a common base document with optional fields. |
| `incidents` | Correlated event IDs, affected device IDs, status, severity, assignee, dates, and correlation key. | `eventIds` and `affectedDeviceIds` are references. A short status `timeline` and bounded `recentEvents` subset are embedded for the incident page. Incidents have no TTL. |
| `alerts` | A dashboard-channel delivery record linked by `incidentId`. | Separate lifecycle record; no active email or webhook sender exists. |
| `device_links` | Directed topology edges from one device ID to another. | Separate edge documents allow traversal with `$graphLookup` and independent link updates. |
| `users` | Application identity, email, role, password hash, and account state. | Passwords are bcrypt hashes. API output omits the hash. Application roles are `admin`, `operator`, and `viewer`. |
| `settings` | Thresholds, polling interval, breach count, and retention days. | A single global settings document is read by the detector and background jobs. Updating retention also updates MongoDB TTL settings. |
| `metrics_rollup_1h`, `metrics_rollup_1d` | Materialized metric summaries by device and hour/day. | Computed data, written with `$merge`; unique device/time keys make reruns replace the same bucket. |
| `live_feed` | A short recent activity mirror. | Capped at 5 MiB or 5,000 documents, whichever limit is reached first. It can rotate old feed rows; `events` remains durable. |
| `stream_state` | Resume tokens and update times for Change Streams. | One document per watched collection, upserted by `streamName`. |
| `metrics_bulk_demo` | Marked synthetic bulk metric records. | Separate time-series collection so public-data demonstrations do not mix with live telemetry. |
| `metrics_query_demo` | An isolated copy used for index-versus-natural-scan explain comparisons. | Separate ordinary collection with its own benchmark index; the query demo does not benchmark or rewrite live metrics. |
| `incidents_archive` | Resolved incidents older than one year. | A scheduled pipeline merges eligible incidents here; source incidents are not deleted by TTL. |

`services` and `metrics_overflow` are initialized and indexed, but the current runtime has no service-check worker and does not route high-volume devices into the overflow collection.

## MongoDB concepts used by the application

### Documents, collections, BSON, and validation

MongoDB stores BSON documents, which are JSON-like records with typed values such as dates, numbers, arrays, and nested objects. `devices`, `events`, and `incidents` use stable string IDs such as `deviceId` and `incidentId`; timestamp fields are BSON dates. Nested `metadata`, `location`, and `fields` are embedded documents.

`mongo/schema/validators.json` defines JSON Schema validators for regular collections. They require key fields and restrict values such as incident state, severity, and role. `schemaVersion` labels the application document shape. MongoDB does not support normal collection validators on its time-series collections, so Go validates metric batches before writing them. The initializer applies validators with `validationAction: "error"` and moderate validation level.

### Time-series storage and the bucket idea

`mongo/init/00-create-collections.js` creates `metrics` with `timestamp` as its time field and `metadata` as its meta field, at seconds granularity. MongoDB groups measurements with similar metadata and nearby timestamps into internal storage buckets. RMS does not manually create a growing array of metrics inside each device document.

Metrics retention defaults to 30 days and is applied to the time-series collection from `settings`. `metrics_bulk_demo` uses the same time-series layout and retention for the synthetic bulk demonstration. Do not confuse this MongoDB internal time-series bucketing with the separate hourly/daily rollup documents.

### Embedding versus referencing

Embedding is useful when a small related value is normally read with its parent. An incident embeds its short timeline and a bounded recent-event subset. The full events remain in `events`, so the incident document does not grow without limit.

Referencing is better for independent or high-volume records. Metrics, logs, interfaces, events, and topology edges refer to devices by ID. Incidents refer to events and affected devices by ID. MongoDB will not check those references like a relational foreign key; the API and its validation rules preserve their meaning.

### CRUD, upserts, and bulk writes

RMS uses MongoDB create/read/update operations throughout the repository. Device and interface registration uses `updateOne` with `upsert: true` and `$setOnInsert`: repeated registration refreshes current data without creating duplicates or resetting the original creation date. Unique indexes back those stable keys.

Metric and log batches use `insertMany`, reducing per-document request overhead. The 500,000-record bulk dataset importer writes to isolated, explicitly marked demo collections. Reset scripts target those marked demo collections and must not be used as a general-purpose cleanup tool.

### Indexes and the queries they support

Indexes are created in `mongo/init/01-indexes.js`. They improve lookup/sort speed and help MongoDB avoid scanning unrelated documents. Important patterns include:

| Index type | RMS example | Purpose |
|---|---|---|
| Unique | `devices.deviceId`, `events.eventId`, `users.email`, link identity | Enforce stable IDs and prevent duplicate logical records. |
| Compound | `metrics.metadata.deviceId + timestamp`, `logs.deviceId + timestamp`, `incidents.status + severity + lastSeenAt` | Match common filter and time-sort patterns. The metric index follows Equality-Sort-Range access patterns. |
| Partial | Non-up devices and active incidents by `correlationKey` | Index only records used by that query, such as statuses that need attention. |
| Sparse | Device ingestion-token hash | Omit documents that do not have the optional field. |
| Multikey | Device `tags` and incident `affectedDeviceIds` | Index array values for membership/filter searches. |
| Text | `logs.message` | Support `$text` search in device logs. |
| Wildcard | `logs.fields.$**` | Support queries on flexible nested log fields. |
| Geospatial | `devices.location` as `2dsphere` | Support GeoJSON `$near` and `$geoWithin` device searches. |
| TTL | `logs.timestamp`; time-series metrics expiry | Ask MongoDB to remove telemetry after the configured retention period. |

### Geospatial data

A saved point is GeoJSON, for example `{ type: "Point", coordinates: [longitude, latitude] }`. GeoJSON requires longitude first. The `2dsphere` index lets MongoDB calculate nearby points or points within a polygon. The API validates coordinate ranges. The React map then reverses the pair only for Leaflet's `[latitude, longitude]` display convention; it does not rewrite stored coordinates.

The current UI defaults to all devices with valid saved points and fits the viewport to those points. Nearby search calls the API's `$near` query. The backend retains a `$geoWithin` bounding-box endpoint, but there is no bounding-box form in the current Map page. The street basemap uses the public OpenStreetMap tile endpoint, so only the basemap requires Internet access; there is no Google tile URL or API key.

### Aggregation pipelines and computed data

Aggregation pipelines pass documents through stages that filter, join, group, sort, and reshape them. RMS keeps the main pipelines as JSON under `backend/internal/db/pipelines/` and executes them through `backend/internal/db/pipeline.go`.

- `dashboard-summary.json` uses `$facet` so one request can produce device-health counts, incident counts, recent events, and a device total.
- `rollup-hourly.json` combines regular and synthetic bulk metrics with `$unionWith`, truncates timestamps to the hour with `$dateTrunc`, groups samples with `$avg`/`$min`/`$max`, and writes results into `metrics_rollup_1h` with `$merge`.
- `rollup-daily.json` reads the hourly summaries and calculates sample-weighted averages before merging into `metrics_rollup_1d`. Weighting avoids treating a thin hour as equal to a full hour.
- `device-latest-incident.json` and `incident-event-join.json` use `$lookup` to join referenced documents for reads and reports.
- The topology blast-radius query uses `$graphLookup` to follow directed `device_links` edges.
- `archive-resolved.json` uses `$match` and `$merge` for resolved incidents older than a year. The application schedules this pipeline daily.

The scheduler runs the hourly rollup every five minutes, the daily rollup hourly, and the archive daily. These pipelines are writes: `verify-local.ps1` can materialize/update rollup documents and is not a strictly read-only probe.

### Transactions and replica sets

Transactions make related writes succeed or fail together. MongoDB transactions require a replica set, so local MongoDB runs a one-member `rs0` replica set even though it is a single server. In `SaveMetrics`, time-series samples are inserted before the transaction. The transaction then updates the device heartbeat and writes related events, incidents, and dashboard alert records. The capped `live_feed` mirror is appended after commit. This preserves atomicity for supported collections while respecting MongoDB's time-series/capped collection transaction restrictions.

A one-member replica set enables transactions and Change Streams, but it does not provide high availability. There is no second node to fail over to, and replication lag/failover behavior has not been tested.

### Change Streams and SSE

MongoDB Change Streams report inserts/updates on watched collections. The Go API watches `events`, `incidents`, and `devices` and publishes changes through an in-memory SSE hub. It stores each stream's resume token in `stream_state`; after a restart the watcher can continue after that saved position. The browser receives changes through `/api/v1/dashboard/stream` and uses REST endpoints for normal reads and edits.

The resume token is a BSON value stored in MongoDB, not an application-generated event ID. A stream notification carries a document update; clients still use the REST API as the regular source for page data.

### TTL retention, capped history, and archives

TTL is appropriate for expendable telemetry, not long-lived incident history. Metrics default to 30 days; logs default to 14 days. TTL cleanup is asynchronous, so the expiry time is a retention target, not an exact deletion instant. Incidents have no TTL. Resolved incidents older than one year are copied/merged to `incidents_archive` by a scheduled pipeline; the archive is a separate collection.

`live_feed` is capped by bytes and document count. When full, MongoDB automatically reuses space by replacing old feed records. This makes it a bounded dashboard convenience, not an audit log.

### Explain and query performance

`explain("executionStats")` reports the chosen plan, keys/documents examined, returned rows, and elapsed time. The Query Performance screen calls `GET /api/v1/admin/query-performance`; the backend compares named-index and natural-scan plans. Its metric-history comparison uses the separate `metrics_query_demo` data and the index `idx_query_demo_device_time`, so the demonstration does not drop an index or rewrite live `metrics`.

The number of milliseconds depends on cache state and machine load. `totalDocsExamined`, `totalKeysExamined`, and `nReturned` are more repeatable indicators of the amount of work than a single timing sample.

### MongoDB users versus application roles

There are two independent authorization layers:

1. MongoDB users/roles control what a database connection can do. `mongo/init/03-roles-users.js` configures a least-privilege `rmsApp` read/write role with Change Stream permission, plus separate backup and read-only roles. The root account is for administration.
2. RMS users/roles control what a signed-in dashboard user can do. User documents contain a bcrypt password hash and an app role; the API issues short-lived JWT access tokens and enforces `admin`, `operator`, and `viewer` actions.

A dashboard role is not a MongoDB role, and the browser does not connect directly to MongoDB. API secrets and device tokens stay in ignored local configuration or process memory; do not copy them into documentation or shell output.

## Commands to inspect or demonstrate the concepts

Run these snippets in an already authenticated `mongosh` session connected to database `rms`:

~~~javascript
// Collections and the time-series definition
show collections
db.getCollectionInfos({ name: "metrics" })

// See indexes used by device, time-series, and log queries
db.devices.getIndexes()
db.metrics.getIndexes()
db.logs.getIndexes()

// Inspect one clearly marked simulated metric record
db.metrics.findOne(
  { "metadata.deviceId": "demo-router-01", "metadata.demoSeed": "rms-demo-v1" },
  { _id: 0, timestamp: 1, metadata: 1, cpuUsage: 1 }
)

// Compare a named index with a natural scan on the isolated explain copy
db.metrics_query_demo.find({ "metadata.deviceId": "bulk-sim-01" })
  .sort({ timestamp: -1 }).limit(100)
  .hint("idx_query_demo_device_time").explain("executionStats")
db.metrics_query_demo.find({ "metadata.deviceId": "bulk-sim-01" })
  .sort({ timestamp: -1 }).limit(100)
  .hint({ $natural: 1 }).explain("executionStats")
~~~

`& '.\scripts\run-local-mongo-demos.ps1'` runs the course demonstrations in their isolated demo database, but it can create or update demo records. `& '.\scripts\verify-local.ps1'` checks local services and runs aggregation jobs that can update rollups. Review [RUNBOOK.md](RUNBOOK.md) before running scripts; neither command should be described as strictly read-only.

## Course and SRS limits

The following are not features of the active app or are not verified:

- Sharding, a multi-member production replica set, failover, and replication lag testing.
- MongoDB Atlas; this installation uses local MongoDB Community.
- A service-check worker for the initialized `services` collection.
- Runtime routing of outlier devices into `metrics_overflow`.
- Email/webhook alert delivery; RMS currently stores dashboard alert records only.
- MongoDB server profiling, production TLS, production backup/restore, and cloud deployment. Terraform is prepared but not deployed.
- Capacity guarantees from the 500,000-record synthetic bulk demonstration. No full production-scale or formal 16 MiB document-limit benchmark has been run.
- Decimal128, which is unnecessary because RMS has no money-valued fields.
- Vector search or vector embeddings. The SRS does not require them, and RMS does not use them.
- Current Ubuntu log collection. Historical Ubuntu log documents remain, but the agent's log paths are unset and their contents were not inspected.
- Host-only-only Ubuntu interface collection. Its interface CIDR allowlist is unset, so NAT interfaces may appear.

The public-data bulk demo is deliberately marked synthetic and kept separate from live telemetry. The NAB artificial series shapes generated metrics; LogHub source lines are only counted for severity classes and raw lines are not stored; Internet Topology Zoo topology is mapped to simulated device IDs. Downloads and generated files live under `C:\rms-datasets`, outside Git. See the [SRS deviations](SRS_DEVIATIONS.md) for the complete requirements comparison.
