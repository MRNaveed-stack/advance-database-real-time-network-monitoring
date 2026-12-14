# RMS — Real-Time Network Monitoring and Incident Management System

RMS collects measured telemetry, combines it with clearly marked simulated network data, detects threshold events, manages incidents, and presents results in a React dashboard.

## Current deployment

The current deployment is local on this Windows PC; it uses neither Docker nor AWS:

- Dashboard: [http://127.0.0.1:5173](http://127.0.0.1:5173)
- Go API: `http://192.168.56.1:8080` on the VirtualBox host-only adapter
- Authenticated MongoDB Community replica set `rs0`: `127.0.0.1:27017`
- Real agents: `windows-01` on Windows and `linux-01` on Ubuntu at `192.168.56.10`
- Normal synthetic simulator for the marked demo fleet
- Terraform/AWS source is retained and prepared, but **not deployed**

Read-only checks on 2026-12-14 found the dashboard at HTTP 200, API health `ok` and readiness `ready`, MongoDB listening on localhost, the Windows agent process running, and Ubuntu `rms-agent` active and enabled. Both real device records were `up` with heartbeat and metric ages under one second. Windows host-only IP `192.168.56.1` was verified on its VirtualBox adapter.

Kali and Wazuh are not used or managed by RMS. Ubuntu retains its NAT adapter for VM egress; the RMS API connection uses host-only networking. The Ubuntu agent's interface allowlist is currently unset, so its interface telemetry is not host-only scoped. See [docs/SRS_DEVIATIONS.md](docs/SRS_DEVIATIONS.md).

## Start and stop

Run from a repository-root PowerShell:

~~~powershell
& '.\scripts\start-local.ps1'
& '.\scripts\stop-local.ps1'
~~~

The dashboard opens at the URL above. Stop leaves MongoDB running as a Windows service. To stop MongoDB too, use elevated PowerShell:

~~~powershell
& '.\scripts\stop-local.ps1' -StopMongo
~~~

See [docs/RUNBOOK.md](docs/RUNBOOK.md) for setup, health checks, safe demos, and recovery. Do not display or share `.env.local`; it is git-ignored and holds local configuration.

## Implemented

Go API, Windows/Linux metric agents, Go simulator, MongoDB validation/time-series/indexing/TTL/aggregation/Change Streams, incident management, role-based dashboard auth, SSE, geospatial search, topology, cascade demo, and pages for Overview, Devices, Interfaces, Map, Incidents, Settings, Users, and Query Performance.

Synthetic devices, failures, topology edges, and bulk data are marked. Simulated attachments to real devices are demo links, not measured paths. Some Mongo demo and verification scripts write data; check the runbook before using them.

## Data and test snapshot

A read-only database count found 30 devices (28 simulated, two agent-managed), 32 topology links, 500,000 bulk-demo metrics, 26,317 isolated query-explain documents, and 203,625 logs. The Ubuntu log texts were not read; older records remain at the owner's request. Generated bulk log messages do not contain copied public-dataset lines.

The previous full local run passed backend/Mongo integration tests, agent and simulator Go tests, frontend unit tests, Mongo demos, synthetic alerts, app stop/start, and local Phase 7 checks. Tests were not rerun for this docs-only change. AWS deployment, HTTPS, cloud backups, and cloud restore are not verified because AWS has not been deployed.

## Repository map

- `agent/`: Windows/Linux Go agents and collectors
- `backend/`: Go API, detection, auth, MongoDB store, jobs, SSE
- `frontend/`: React/TypeScript dashboard
- `mongo/`: validators, initialization, indexes, demos
- `simulator/`: synthetic telemetry generator
- `infra/`: prepared AWS Terraform
- `docs/diagrams/`: Mermaid sources and SVG/PNG figures
- `docs/SRS_DEVIATIONS.md`: implementation differences and unverified requirements

The original SRS is unchanged: [docs/Real_Time_Network_Monitoring_RMS_Exact_Format.docx](docs/Real_Time_Network_Monitoring_RMS_Exact_Format.docx).