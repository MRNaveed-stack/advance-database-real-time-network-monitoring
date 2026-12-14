# Frontend

The RMS console is a React 18 and TypeScript single-page app. It uses React Router, TanStack Query, Recharts, Leaflet with OpenStreetMap tiles, Tailwind CSS, and an API client typed from `backend/openapi.yaml`.

## Run locally

```powershell
cd frontend
npm install
npm run dev
```

Vite serves the UI at `http://localhost:5173` and proxies `/api` to the Go API at `http://localhost:8080`. Sign-in is required. The access token is kept in memory and sent as a bearer token; it is not written to browser storage.

## Verify

```powershell
npm run api:types
npm run lint
npm run typecheck
npm run test:unit
npm run build
npm run test:e2e
npm audit
```

Playwright uses the installed Chrome channel. The smoke test mocks HTTP responses and verifies sign-in, dashboard loading, incident navigation, and an incident status/note update. Unit tests and Go handler tests use mocks. MongoDB integration tests remain deferred until the single-node replica set exists.

## Screens and API support

| Screen | Current behavior | API support |
|---|---|---|
| Sign-in | Authenticates and creates an in-memory session | `POST /auth/login` |
| Overview | Device counters, severity chart, recent events, live refresh over authenticated SSE | `GET /dashboard/summary`, `GET /dashboard/stream` |
| Device inventory | Search and client-side filters for the first 100 devices | `GET /devices?skip=&limit=`; admin create and operator/admin update use `POST /devices` and `PATCH /devices/{id}` |
| Device detail | Device record, selectable raw/hour/day metric history, interfaces, full-text log search, events, incidents, and saved coordinates | `GET /devices/{id}`, `/metrics?from=&to=&resolution=`, `/interfaces`, `/logs?q=`, `/events`, `/incidents` |
| Map | GeoJSON markers from near or bounding-box search; operators/admins can click to save a device location | `GET /devices/geo?near=&maxDistanceMeters=` or `?bbox=`; `PATCH /devices/{id}` |
| Topology | Create, list, retarget, and delete dependency links; inspect transitive downstream impact | `GET/POST /device-links`, `GET/PATCH/DELETE /device-links/{id}`, `GET /devices/{id}/blast-radius` (`$graphLookup`) |
| Incidents | Filtered incident list, detail, timeline, status changes, notes | `GET /incidents`, `GET /incidents/{incidentID}`, `PATCH /incidents/{incidentID}` |
| Settings | Admin controls for thresholds, polling interval, and metrics/log retention | Admin-only `GET/POST/PUT/DELETE /settings`; changes update detection, silent-device polling, and TTL policy |
| Users | Admin account listing, creation, role changes, enable/disable, and deletion | Admin-only `GET/POST /users` and `GET/PATCH/DELETE /users/{id}`; passwords are hashed and never returned |
| Query performance | Compares keys examined, documents examined, results, and execution time for indexed and natural scans | Admin-only `GET /admin/query-performance` runs `explain("executionStats")` for key device, metric, incident, and log queries |

The UI displays records returned by the API. Seed initialization supplies explicitly simulated devices, GeoJSON locations, topology links, interfaces, and metric samples. The simulator continues to register locations and links and send telemetry. Empty states appear when the database has no matching records.

## Build size

The latest Vite build emits separate application, chart, and map chunks. The total JavaScript and CSS transfer is measured with Vite's gzip report; map tiles are fetched from OpenStreetMap at runtime and are not part of the build bundle.
