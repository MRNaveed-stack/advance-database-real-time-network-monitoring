# RMS API

API version: `v1`. The OpenAPI contract is [backend/openapi.yaml](../backend/openapi.yaml).

## Authentication and transport

- User routes require `Authorization: Bearer <JWT>` from `POST /api/v1/auth/login`. Tokens are HS256 and expire after 15 minutes. Passwords are verified against bcrypt hashes; neither hashes nor passwords are returned.
- Device registration and telemetry routes require `X-Device-Token` over HTTPS. The API allow-lists each token for one device ID and compares token digests in constant time. MongoDB stores only SHA-256 token hashes.
- JSON bodies are size-limited and reject unknown fields. Metrics and logs accept batches of 1–500 records. Login is limited to 10 requests/minute/IP and device routes to 120 requests/minute/IP.
- Database operations use request contexts with bounded timeouts. API responses do not include database errors.

## Endpoints

| Method | Route | Access | Purpose |
|---|---|---|---|
| GET | `/healthz` | Public | Process liveness |
| GET | `/readyz` | Public | MongoDB connectivity and writable replica-set primary |
| POST | `/api/v1/auth/login` | Public, rate-limited | Issue short-lived JWT |
| GET | `/api/v1/auth/me` | User JWT | Current identity and role |
| POST | `/api/v1/auth/change-password` | User JWT | Verify the current password, update its bcrypt hash, and clear forced-change state |
| POST | `/api/v1/devices/register` | Device token | Register or refresh device heartbeat |
| POST | `/api/v1/ingest/metrics` | Device token | Validate measurements, evaluate thresholds, persist metrics/events/incidents/alerts transactionally |
| POST | `/api/v1/ingest/logs` | Device token | Persist bounded log batches |
| GET | `/api/v1/devices?skip=&limit=` | User JWT | Paginated device list (`limit` defaults to 25, maximum 100) |
| GET | `/api/v1/incidents?skip=&limit=` | User JWT | Paginated incidents, newest activity first |
| GET | `/api/v1/incidents/{incidentID}` | User JWT | Incident detail |
| PATCH | `/api/v1/incidents/{incidentID}` | Admin/operator JWT | Change status/assignee or append a timeline note |
| GET | `/api/v1/dashboard/summary` | User JWT | Device and active-incident counts with recent events |
| GET | `/api/v1/dashboard/stream` | User JWT | Server-Sent Events, resumed from persisted MongoDB Change Stream token |

The Go API, agent, and simulator read runtime settings from process environment on AWS. The API receives `RMS_DEVICE_TOKENS_JSON`, a JSON object mapping device IDs to token values, from SSM. VM tokens are restricted to their matching VM IDs; the simulator token can register only `router-01`, `switch-01`, and `server-01` (or the explicit `RMS_SIMULATED_DEVICE_IDS` allow-list). It is not stored in the developer's `.env` and is never logged.

MongoDB integration tests are deferred until the `rs0` replica set exists. Backend handler, detection, authentication, agent collection, retry, and spool behavior are covered with fakes or local HTTP test servers.
