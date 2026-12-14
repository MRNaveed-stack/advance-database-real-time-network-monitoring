# RMS local demo guide

## Before the demo

Open [http://127.0.0.1:5173](http://127.0.0.1:5173) on the Windows PC. The API is `192.168.56.1:8080` on the VirtualBox host-only adapter; MongoDB is loopback-only at `127.0.0.1:27017`. Ubuntu `linux-01` is at `192.168.56.10`. The only real telemetry sources are Ubuntu and this Windows PC (`windows-01`). Other devices and links are simulated. Kali and Wazuh are untouched. Terraform/AWS is prepared but not deployed.

Start from a repository-root PowerShell:

~~~powershell
& '.\scripts\start-local.ps1'
~~~

Stop the application processes afterward:

~~~powershell
& '.\scripts\stop-local.ps1'
~~~

MongoDB stays running unless you use elevated PowerShell with `-StopMongo`. See [docs/RUNBOOK.md](RUNBOOK.md).

## Current verification snapshot

The read-only 2026-12-14 check found dashboard HTTP 200, API health `ok` and readiness `ready`, MongoDB authenticated on local `rs0`, Windows agent running, and Ubuntu agent active/enabled. Both live device records were `up`; heartbeat and metric ages were under one second.

The database had 30 devices (28 simulated, two live), 32 links, 500,000 bulk metrics, 26,317 query-explain documents, and 203,625 logs. Three older open threshold incidents remained for real devices even though the latest metric sample values were below thresholds. Present those as historical incident records, not current status.

## Data boundaries

Windows is configured to collect only its `192.168.56.1/32` interface scope. Ubuntu has no log paths configured, so it is not uploading new logs. However, Ubuntu `RMS_INTERFACE_CIDRS` is unset; its collector/interface inventory is not host-only restricted. The inventory contains the host-only NIC, NAT NIC and older loopback/NAT records. This is a known gap; see [SRS deviations](SRS_DEVIATIONS.md).

MongoDB retains 3,359 older `linux-01` log documents. Their messages were not read during this documentation check; they stay at the owner's request. The bulk synthetic logs are generated from generic templates, not copied public source lines. Dataset files stay outside the repository under `C:\rms-datasets`.

Demo topology edges and simulated failures are marked. Failures affect only marked demo devices, not real Linux or Windows readings. Local application and API paths use loopback/host-only IPs and do not depend on Wi-Fi.

## Dashboard pages

| Page | What it shows |
|---|---|
| **Overview** | Device status totals, incident severity totals, recent events, and live update status. |
| **Devices** | Search/filter and compare live agent records with marked simulated records. Missing timestamps display **Never**. |
| **Device detail** | Metric history, interfaces, logs, events, and incidents for one device. Historical log records may exist while new Ubuntu log collection is off. |
| **Interfaces** | Stored interface inventory and update times. Ubuntu's inventory currently includes NAT and older rows. |
| **Map** | Saved GeoJSON points, permitted location editing, and geospatial searches on an offline grid; no street tiles are fetched. |
| **Topology** | Stored links and downstream blast radius. Demo-network edges and real-device attachments are synthetic, not measured connections. |
| **Incidents** | Incidents filtered by status/severity and their timelines. |
| **Incident detail** | Selected incident's event references, affected devices, severity/status, and embedded timeline. |
| **Cascade demo** | Admin action creates synthetic telemetry for fixed demo router/switch/server records only. |
| **Settings** | Admin-only thresholds, poll rate, consecutive breach count, and retention policy. |
| **Users** | Admin-only account management with `admin`, `operator`, and `viewer` roles. |
| **Query performance** | Admin-only indexed versus natural scan `explain("executionStats")` over a separate synthetic dataset copy. |

## Ten-minute walkthrough

1. **0:00–1:00 — Overview.** Sign in and point out local deployment, fleet totals, incidents, and live-update state.
2. **1:00–2:00 — Devices.** Compare `linux-01` and `windows-01` with simulated devices. Check recent last-seen values and clarify that older open incidents are historical.
3. **2:00–3:00 — Device detail and Interfaces.** Show current metrics. Disclose Ubuntu's missing interface allowlist and retained NAT/older rows.
4. **3:00–4:00 — Map.** Show GeoJSON positions and a geospatial search. The map is an offline grid; generated locations are not measured physical coordinates.
5. **4:00–5:00 — Topology.** Show the synthetic network and blast radius. Identify links to real devices as synthetic attachments.
6. **5:00–6:00 — Incidents.** Filter by status/severity and open a historical incident timeline.
7. **6:00–7:00 — Cascade demo.** Trigger the synthetic cascade, then follow its events/incidents. It targets marked demo devices only.
8. **7:00–8:30 — Live Ubuntu alert.** In another PowerShell run `& '.\scripts\test-ubuntu-silence-alert.ps1'`. If prompted, type the Ubuntu sudo password at that terminal only. It pauses only `rms-agent` briefly and has a failsafe restart. Show the temporary silence incident and recovery.
9. **8:30–9:30 — Query performance.** Compare the index plan and natural scan on the isolated query collection. Timing depends on cache and PC load.
10. **9:30–10:00 — Wrap up.** Confirm Ubuntu is reporting after recovery and restate the local-only network boundary and Linux interface-scope gap.

## Safe alert tests

`scripts/test-local-alerts.ps1` writes synthetic test metrics and incidents in MongoDB; run it only when those changes are intended:

~~~powershell
& '.\scripts\test-local-alerts.ps1'
~~~

It covers CPU, memory, disk, latency, packet loss, availability, simulated cascade, a simulated device-down log, simulator silence, and normal simulator readings. It pauses/restores only the simulator. It does not stop the Ubuntu VM or touch Kali/Wazuh.

The SRS does not set a fixed three-second silence timeout. Current code waits for the longer of three poll intervals or 15 seconds. With one-second polling, a three-second gap alone does not trigger an alert. On resumed real telemetry, backend-generated silence incidents resolve. Marked simulated devices are excluded from the silence job.

The prior full dashboard walkthrough and app tests passed in the earlier local verification session. They were not rerun for this documentation-only update.