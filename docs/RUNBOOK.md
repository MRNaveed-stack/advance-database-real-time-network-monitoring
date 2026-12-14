# Runbook

## Current local service

The current deployment is local. AWS/Terraform source is prepared but not deployed. Do not use cloud commands for this setup.

| Service | Address / state |
|---|---|
| Dashboard | `http://127.0.0.1:5173` |
| Go API | `192.168.56.1:8080` on VirtualBox host-only |
| MongoDB | `127.0.0.1:27017`; authenticated single-node `rs0`; Windows service |
| Ubuntu VM | `vboxuser@192.168.56.10`; NAT remains DHCP on `enp0s8` |
| Firewall | Inbound TCP 8080 scoped to `192.168.56.0/24` |

Local config is in `.env.local`, ignored by Git and ACL-limited by the setup script. Never display, paste, copy, or commit its contents. Check ignore status without printing it:

~~~powershell
git check-ignore -q .env.local
if ($LASTEXITCODE -ne 0) { throw '.env.local is not ignored' }
~~~

## Start and stop

From a normal PowerShell in the repository root:

~~~powershell
& '.\scripts\start-local.ps1'
~~~

The script checks the VirtualBox adapter and MongoDB service, checks authenticated Mongo readiness, builds the Go API, simulator, Windows agent and frontend, then launches the API, dashboard, normal simulator and Windows agent. It does not start or change any VirtualBox VM. Ubuntu sends telemetry while its VM and agent service are running.

Stop RMS processes:

~~~powershell
& '.\scripts\stop-local.ps1'
~~~

MongoDB remains running as a Windows service. To stop MongoDB too, use elevated PowerShell:

~~~powershell
& '.\scripts\stop-local.ps1' -StopMongo
~~~

Start the MongoDB service again from elevated PowerShell:

~~~powershell
Start-Service MongoDB
~~~

## Read-only checks

~~~powershell
Invoke-RestMethod http://192.168.56.1:8080/healthz
Invoke-RestMethod http://192.168.56.1:8080/readyz
Invoke-WebRequest http://127.0.0.1:5173 -UseBasicParsing
Test-NetConnection 192.168.56.10 -Port 22
~~~

The 2026-12-14 check found the API healthy and ready, dashboard HTTP 200, MongoDB authenticated and reachable on loopback, both agents reporting under-one-second heartbeat/metric ages, and Ubuntu `rms-agent` active/enabled. Use helpers in `scripts/local-env.ps1` for authenticated read-only mongosh calls; do not output environment values or connection strings.

Ubuntu's current `RMS_LOG_PATHS` is unset. Its `RMS_INTERFACE_CIDRS` is also unset, so interface reports are not restricted to the host-only adapter. Stored inventory has host-only, NAT and older loopback/NAT rows. This is a known requirement gap; no stored interface row was removed.

## Ubuntu agent operations

The service is `rms-agent` and is enabled at boot. Read-only service check:

~~~powershell
ssh vboxuser@192.168.56.10 'systemctl is-active rms-agent; systemctl is-enabled rms-agent'
~~~

Restart only that service if needed. Type the Ubuntu sudo password at the SSH terminal prompt; never put it in the command or chat:

~~~powershell
ssh -t vboxuser@192.168.56.10 'sudo systemctl restart rms-agent'
~~~

Ubuntu uses host-only `enp0s3` at `192.168.56.10/24` and NAT `enp0s8` on DHCP. The local API address is host-only, and no Wi-Fi address is used. No log paths are configured, so no new agent log upload is expected. There are 3,359 older Ubuntu log documents in MongoDB. Their text was not read in this review and they remain at the owner's request.

`scripts/install-ubuntu-local-rms.ps1` and `scripts/update-ubuntu-agent.ps1` modify the Ubuntu guest and can prompt for sudo. Use only when intentionally changing agent/network setup. Kali and Wazuh are not targets.

## Synthetic and live demos

The simulator alert test writes synthetic telemetry and incidents to MongoDB:

~~~powershell
& '.\scripts\test-local-alerts.ps1'
~~~

It covers metric thresholds, availability, synthetic cascade correlation, simulated device-down logs, simulator silence, and normal simulator data. It pauses/restores only the tracked simulator. It is **not read-only**.

The live Ubuntu silence demo temporarily pauses only `rms-agent`, schedules recovery, and writes an incident. Use it only when you intend a live test; see [docs/DEMO_GUIDE.md](DEMO_GUIDE.md).

The SRS does not specify a three-second silence timeout. Current code uses the greater of three poll intervals or 15 seconds. At the current one-second poll, three seconds alone is below the alert threshold. Real telemetry recovery resolves backend-generated silence incidents.

## MongoDB demos and verification

`scripts/run-local-mongo-demos.ps1` runs course examples and may create/materialize demo data. `scripts/verify-local.ps1` is not strictly read-only: rollup aggregation uses $merge and may update rollup documents. Do not use these as read-only health probes.

The prior local run passed backend/Mongo integration tests, agent and simulator Go tests, frontend unit tests, Mongo demos, synthetic alert checks, stop/start and Phase 7 checks. They were not rerun for this docs-only update. HTTPS/TLS, cloud backup/restore and AWS checks remain unverified because Terraform is not deployed.

## Troubleshooting

- If MongoDB is stopped, start its Windows service from an elevated PowerShell.
- If the API is not ready, inspect only RMS logs in `bin/local-logs/`. Never dump local settings or tokens.
- If the dashboard is unavailable, check for a listener on `127.0.0.1:5173`; stop old RMS processes before starting again.
- If Ubuntu SSH fails, verify the VirtualBox host-only adapter and guest address in the VM console. Keep NAT enabled. Do not alter Kali or Wazuh.
- A missing device timestamp should display `Never`. A recent heartbeat with an older open threshold incident means the stored incident is historical; compare the latest metric timestamp and incident timeline.