# Architecture

## Current deployment

Windows runs five RMS components: the API, MongoDB service, React dashboard, simulator, and Windows agent. The Ubuntu VirtualBox guest `linux-01` is the only monitored VM. The API binds to Windows' VirtualBox host-only address; MongoDB and the dashboard bind to loopback. The Ubuntu agent reaches the API over host-only networking.

![Current local RMS deployment](diagrams/deployment-local.png)

Editable source: [deployment-local.mmd](diagrams/deployment-local.mmd). Vector: [deployment-local.svg](diagrams/deployment-local.svg).

This local deployment is current. Terraform source and AWS deployment scripts are prepared but **not deployed**; there is no live AWS endpoint.

## Components and flow

1. Windows and Ubuntu agents register device identities, report interfaces, and send measured metric batches to the Go API.
2. The API validates payloads/tokens, persists metrics, evaluates thresholds, and stores events, incidents, and dashboard alert records.
3. MongoDB Change Streams feed the Go SSE hub. The browser uses REST and SSE.
4. The Go simulator sends synthetic measurements for simulated devices. Bulk import writes separately marked synthetic datasets to MongoDB.
5. Topology attachments to real devices are marked simulated, not discovered network paths. Cascade writes only to fixed marked demo devices.

API: `192.168.56.1:8080`. Dashboard: `127.0.0.1:5173`. MongoDB: `127.0.0.1:27017`. Windows Firewall has an enabled inbound TCP 8080 rule scoped to `192.168.56.0/24`. MongoDB does not listen on the host-only interface. The dashboard is local to this PC.

## Live verification snapshot (2026-12-14)

| Component | Read-only observation |
|---|---|
| Dashboard | HTTP 200 on `127.0.0.1:5173` |
| API | `/healthz` = `ok`; `/readyz` = `ready` on `192.168.56.1:8080` |
| MongoDB | Listening on localhost; authenticated query succeeded; set name `rs0` |
| Windows agent | Process running; latest heartbeat and metric under one second old |
| Ubuntu agent | SSH reachable at `192.168.56.10`; `rms-agent` active/enabled; heartbeat and metric under one second old |
| Devices | `linux-01` and `windows-01` both `up` |
| Database | 30 devices, 32 links, 500,000 bulk metrics, 26,317 query-demo metrics, 203,625 logs |

At the sample, Linux: CPU 4.5%, memory 51.3%, disk 29.8%, latency 19.3 ms, loss 0%, availability 100%. Windows: CPU 68.0%, memory 75%, disk 79.5%, latency 2.4 ms, loss 0%, availability 100%. These are point-in-time samples. Three older open threshold incidents remained (Linux CPU, Linux packet loss, Windows CPU); the latest values were below those thresholds. Incident records remain historical and are not automatically closed by ordinary threshold recovery.

## Interface and log boundaries

Windows is configured with interface CIDR `192.168.56.1/32`. Ubuntu has no log paths configured, so it is not currently sending new logs. Its `RMS_INTERFACE_CIDRS` allowlist is **unset**. The stored Ubuntu interface inventory includes `enp0s3` (`192.168.56.10`), `enp0s8` (the VM NAT address), and older loopback/NAT rows. Thus, Linux interface collection is not host-only scoped. The API path is host-only, but the collector may include NAT interface counters. This is a known requirement gap.

There are 3,359 older `linux-01` log documents. Their message contents were not read in this review, and they remain at the owner's request. Their presence does not mean current log collection is enabled. Bulk generated logs use synthetic templates, not copied source lines.

## MongoDB layout

Database `rms` uses `devices`, `interfaces`, time-series `metrics`, `logs`, `events`, `incidents`, `alerts`, `users`, `settings`, and `device_links`. Supporting collections hold hourly/daily rollups, capped `live_feed`, Change Stream resume state, archived incidents, and isolated bulk/query demo data. `services` and `metrics_overflow` are initialized but have no active service-check or overflow-routing runtime path.

`metrics` uses `timestamp` and `metadata` (`deviceId`, source type, metric group) with a 30-day TTL. `logs` has a 14-day TTL and text/device-time indexes. `live_feed` is capped at 5 MiB / 5,000 documents. Regular collections use validators from `mongo/schema/validators.json`. Go validates time-series metric documents because MongoDB does not support collection validators on time-series collections.

MongoDB does not enforce foreign keys. Incident timelines and optional recent-event summaries are embedded; event IDs, affected device IDs, and topology endpoints are references. See [docs/diagrams/README.md](diagrams/README.md).

![Core MongoDB ERD](diagrams/mongodb-core-erd.png)

![Supporting MongoDB ERD](diagrams/mongodb-operations-erd.png)

## Go relationships

Go has no classes. These class-style diagrams show structs, interfaces, processes, and services as boxes. They come from source files, not from a proposed design.

![Go API runtime](diagrams/go-runtime.png)

![Go telemetry domain](diagrams/go-domain.png)

![Go agent collectors and simulator](diagrams/go-collectors.png)

`backend/internal/store.Store` is implemented by `backend/internal/db.Mongo`, which also implements the pipeline runner. `backend/internal/httpapi.Server` depends on the store, evaluator, auth service, and SSE hub. `agent/internal/collect.Collector` is implemented by `SystemCollector`. Source paths and relationships are included in the diagrams.

## Security and runtime limits

MongoDB authentication and a single-member replica set permit local transactions and Change Streams, but do not test failover or replica lag. Dashboard roles are `admin`, `operator`, and `viewer`; password hashes are excluded from API JSON. API transport is HTTP on the isolated host-only network, not production TLS.

The missed-telemetry grace is the greater of three polling intervals and 15 seconds. At the one-second local polling interval, a three-second pause does not create a silence alert. The Ubuntu silence demo pauses only the agent service and automatically resumes it.

The prior full local tests/Phase 7 run passed; tests were not rerun for this docs-only update. All differences and unverified SRS requirements are in [docs/SRS_DEVIATIONS.md](SRS_DEVIATIONS.md).
