import { lazy, Suspense, useEffect, useMemo, useState, type FormEvent } from "react";
import { Link, useNavigate, useParams } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useAuth } from "./auth";
import { api, readDashboardStream, type DashboardSummary, type Device, type Incident, type IncidentUpdate } from "./api/client";
import { filterDevices, relativeTime, statusLabel, totalFor } from "./domain";
import DeviceDetailScreen from "./components/DeviceDetailScreen";
import TopologyScreen from "./components/TopologyScreen";
import { QueryPerformanceScreen, SettingsScreen, UsersScreen } from "./components/AdminScreens";

const IncidentChart = lazy(() => import("./components/IncidentChart"));

function PageHeading({
  eyebrow,
  title,
  subtitle,
  action,
}: {
  eyebrow: string;
  title: string;
  subtitle: string;
  action?: React.ReactNode;
}) {
  return <div className="page-heading"><div><p className="eyebrow">{eyebrow}</p><h1>{title}</h1><p className="page-subtitle">{subtitle}</p></div>{action && <div className="heading-actions">{action}</div>}</div>;
}

function QueryState({ loading, error, onRetry }: { loading: boolean; error: unknown; onRetry: () => void }) {
  if (loading) return <div className="state-panel"><span className="spinner" /><strong>Loading data</strong><span>Connecting to the RMS API…</span></div>;
  if (error) return <div className="state-panel state-error"><span className="state-icon">!</span><strong>We couldn’t load this view</strong><span>{error instanceof Error ? error.message : "The API request failed."}</span><button className="button button-secondary" onClick={onRetry}>Try again</button></div>;
  return null;
}

function DataNotice({ children }: { children: React.ReactNode }) {
  return <div className="data-notice"><span className="notice-icon">i</span><span>{children}</span></div>;
}

function StatusBadge({ status }: { status?: string }) {
  return <span className={`status-badge status-${status || "unknown"}`}><span className="status-badge-dot" />{statusLabel(status)}</span>;
}

function SeverityBadge({ severity }: { severity: string }) {
  return <span className={`severity-badge severity-${severity.toLowerCase()}`}><span />{severity}</span>;
}

function MetricCard({ label, value, caption, tone, icon }: { label: string; value: number | string; caption: string; tone: string; icon: string }) {
  return <article className="metric-card"><div className={`metric-icon metric-icon-${tone}`}>{icon}</div><div className="metric-label">{label}</div><div className="metric-value">{value}</div><div className="metric-caption">{caption}</div><div className={`metric-accent metric-accent-${tone}`} /></article>;
}

function dashboardEvents(summary?: DashboardSummary) {
  return summary?.recentEvents ?? [];
}

export function DashboardPage() {
  const queryClient = useQueryClient();
  const [streamState, setStreamState] = useState<"connecting" | "connected" | "offline">("connecting");
  const summaryQuery = useQuery({ queryKey: ["dashboard"], queryFn: api.dashboard });
  const summary = summaryQuery.data;
  const events = dashboardEvents(summary);
  const chartData = useMemo(() => Object.entries(summary?.incidentsBySeverity ?? { critical: 0, high: 0, medium: 0, low: 0 })
    .map(([name, count]) => ({ name: name[0].toUpperCase() + name.slice(1), incidents: count })), [summary?.incidentsBySeverity]);

  useEffect(() => {
    const controller = new AbortController();
    setStreamState("connecting");
    void readDashboardStream(controller.signal, () => {
      setStreamState("connected");
      void queryClient.invalidateQueries({ queryKey: ["dashboard"] });
      void queryClient.invalidateQueries({ queryKey: ["incidents"] });
      void queryClient.invalidateQueries({ queryKey: ["devices"] });
    }).then(() => setStreamState("offline")).catch(() => {
      if (!controller.signal.aborted) setStreamState("offline");
    });
    return () => controller.abort();
  }, [queryClient]);

  return <>
    <PageHeading eyebrow="NETWORK OVERVIEW" title="Good morning" subtitle="Here’s what’s happening across your monitored infrastructure." action={<><span className={`stream-indicator stream-${streamState}`}><span />{streamState === "connected" ? "Live updates" : streamState === "connecting" ? "Connecting" : "Live updates offline"}</span><button className="button button-secondary" onClick={() => void summaryQuery.refetch()}><span className="refresh-icon">↻</span> Refresh</button></>} />
    <QueryState loading={summaryQuery.isLoading} error={summaryQuery.error} onRetry={() => void summaryQuery.refetch()} />
    {summary && <>
      <section className="metric-grid" aria-label="Fleet health summary">
        <MetricCard label="Devices online" value={totalFor(summary.devicesByStatus, "up")} caption={`${totalFor(summary.devicesByStatus, "degraded")} degraded · ${totalFor(summary.devicesByStatus, "down")} down`} tone="green" icon="⌁" />
        <MetricCard label="Needs attention" value={totalFor(summary.devicesByStatus, "degraded") + totalFor(summary.devicesByStatus, "down")} caption="Degraded or offline devices" tone="amber" icon="◉" />
        <MetricCard label="Open incidents" value={Object.values(summary.incidentsBySeverity ?? {}).reduce((sum, value) => sum + value, 0)} caption={`${totalFor(summary.incidentsBySeverity, "critical")} critical · ${totalFor(summary.incidentsBySeverity, "high")} high`} tone="red" icon="⚑" />
        <MetricCard label="Fleet coverage" value={`${Object.values(summary.devicesByStatus ?? {}).reduce((sum, value) => sum + value, 0)} devices`} caption="Reporting to this workspace" tone="blue" icon="▦" />
      </section>
      <section className="dashboard-grid">
        <article className="panel panel-chart">
          <div className="panel-heading"><div><h2>Incidents by severity</h2><p>Active incidents across your fleet</p></div><span className="panel-menu" aria-hidden="true">···</span></div>
          <div className="chart-wrap"><Suspense fallback={<div className="chart-loading"><span className="spinner" />Loading chart…</div>}><IncidentChart data={chartData} /></Suspense></div>
          <div className="chart-legend"><span><i className="legend-dot legend-blue" />Incidents</span><Link to="/incidents">View incidents <span aria-hidden="true">→</span></Link></div>
        </article>
        <article className="panel health-panel">
          <div className="panel-heading"><div><h2>Device health</h2><p>Current status distribution</p></div><span className="panel-menu" aria-hidden="true">···</span></div>
          <div className="health-total"><strong>{Object.values(summary.devicesByStatus ?? {}).reduce((sum, value) => sum + value, 0)}</strong><span>total devices</span></div>
          <div className="health-bars">
            {(["up", "degraded", "down", "unknown"] as const).map((status) => {
              const total = Object.values(summary.devicesByStatus ?? {}).reduce((sum, value) => sum + value, 0);
              const value = totalFor(summary.devicesByStatus, status);
              return <div className="health-row" key={status}><div><span className={`health-key health-key-${status}`} />{statusLabel(status)}<strong>{value}</strong></div><div className="health-track"><span className={`health-fill health-fill-${status}`} style={{ width: `${total ? (value / total) * 100 : 0}%` }} /></div></div>;
            })}
          </div>
          <Link className="panel-link" to="/devices">Browse devices <span aria-hidden="true">→</span></Link>
        </article>
      </section>
      <section className="panel event-panel">
        <div className="panel-heading"><div><div className="heading-inline"><h2>Recent events</h2><span className="event-count">{events.length}</span></div><p>Latest activity from monitored devices</p></div><button className="text-button" onClick={() => void summaryQuery.refetch()}>Refresh feed <span aria-hidden="true">↻</span></button></div>
        {events.length === 0 ? <div className="inline-empty"><span className="empty-symbol">⌁</span><span><strong>No recent events</strong><small>Events will appear here as devices report telemetry.</small></span></div> : <div className="event-list">{events.slice(0, 8).map((event) => <div className="event-row" key={event.eventId}><div className={`event-severity event-severity-${event.severity.toLowerCase()}`} /><div className="event-main"><strong>{event.message}</strong><span>{event.deviceId} <i /> {event.eventType}</span></div><SeverityBadge severity={event.severity} /><time>{relativeTime(event.timestamp)}</time>{event.incidentId && <Link className="event-link" to={`/incidents/${encodeURIComponent(event.incidentId)}`} aria-label="Open related incident">↗</Link>}</div>)}</div>}
        <div className="event-footer"><span>Updated {relativeTime(summary.updatedAt)}</span><span className={`stream-indicator stream-${streamState}`}><span />{streamState === "connected" ? "Streaming" : "Reconnecting"}</span></div>
      </section>
    </>}
  </>;
}

export function DevicesPage() {
  const devicesQuery = useQuery({ queryKey: ["devices", 0], queryFn: () => api.devices() });
  const [query, setQuery] = useState("");
  const [status, setStatus] = useState("");
  const [type, setType] = useState("");
  const [source, setSource] = useState("");
  const devices = useMemo(() => filterDevices(devicesQuery.data?.items ?? [], { query, status, type, source }), [devicesQuery.data?.items, query, status, type, source]);

  return <>
    <PageHeading eyebrow="INVENTORY" title="Devices" subtitle="Search and filter the devices reporting into your workspace." action={<button className="button button-secondary" onClick={() => void devicesQuery.refetch()}><span className="refresh-icon">↻</span> Refresh</button>} />
    <div className="inventory-summary"><span><strong>{devicesQuery.data?.total ?? "—"}</strong> devices registered</span><span><i className="status-dot status-dot-up" />{devices.filter((device) => device.status === "up").length} online in this view</span></div>
    <div className="filter-toolbar">
      <label className="search-field"><span aria-hidden="true">⌕</span><input aria-label="Search devices" placeholder="Search name, ID, hostname, or tag" value={query} onChange={(event) => setQuery(event.target.value)} /></label>
      <label className="select-wrap"><span className="sr-only">Filter by status</span><select aria-label="Filter by status" value={status} onChange={(event) => setStatus(event.target.value)}><option value="">All statuses</option><option value="up">Up</option><option value="degraded">Degraded</option><option value="down">Down</option><option value="unknown">Unknown</option></select></label>
      <label className="select-wrap"><span className="sr-only">Filter by type</span><select aria-label="Filter by type" value={type} onChange={(event) => setType(event.target.value)}><option value="">All types</option><option value="router">Router</option><option value="switch">Switch</option><option value="server">Server</option><option value="vm">VM</option></select></label>
      <label className="select-wrap"><span className="sr-only">Filter by source</span><select aria-label="Filter by source" value={source} onChange={(event) => setSource(event.target.value)}><option value="">All sources</option><option value="vm">Agent</option><option value="simulated">Simulator</option></select></label>
    </div>
    <QueryState loading={devicesQuery.isLoading} error={devicesQuery.error} onRetry={() => void devicesQuery.refetch()} />
    {devicesQuery.data && <section className="panel table-panel">
      <div className="table-heading"><span>DEVICE <small>{devices.length}</small></span><span>TYPE</span><span>STATUS</span><span>SOURCE</span><span>LAST SEEN</span><span /></div>
      {devices.length === 0 ? <div className="table-empty"><span className="empty-symbol">▦</span><strong>{devicesQuery.data.items.length ? "No devices match these filters" : "No devices yet"}</strong><span>Devices appear here after the agent or simulator registers.</span>{(query || status || type || source) && <button className="text-button" onClick={() => { setQuery(""); setStatus(""); setType(""); setSource(""); }}>Clear filters</button>}</div> : devices.map((device) => <DeviceRow key={device.deviceId} device={device} />)}
      <div className="table-footer"><span>Showing {devices.length} of {devicesQuery.data.total}</span><span>Sorted by device name</span></div>
    </section>}
  </>;
}

function DeviceRow({ device }: { device: Device }) {
  return <Link className="device-row" to={`/devices/${encodeURIComponent(device.deviceId)}`}><div className="device-identity"><span className={`device-icon device-icon-${device.deviceType || "vm"}`}>{device.deviceType === "router" ? "⌘" : device.deviceType === "switch" ? "⇄" : "▣"}</span><span><strong>{device.name}</strong><small>{device.deviceId}{device.hostname ? ` · ${device.hostname}` : ""}</small></span></div><span className="device-type-cell">{device.deviceType || "—"}</span><span><StatusBadge status={device.status} /></span><span><span className={`source-pill source-${device.sourceType}`}>{device.sourceType === "simulated" ? "◈ Simulator" : "▣ Agent"}</span></span><span className="last-seen">{relativeTime(device.lastSeenAt)}</span><span className="row-arrow" aria-hidden="true">↗</span></Link>;
}

export function InterfacesPage() {
  const [queryText, setQueryText] = useState("");
  const inventory = useQuery({
    queryKey: ["interfaces-inventory"],
    queryFn: async () => {
      const devices = await api.devices();
      const rows = await Promise.all(devices.items.map(async (device) => {
        const result = await api.deviceInterfaces(device.deviceId);
        return result.items.map((item) => ({ ...item, deviceName: device.name, sourceType: device.sourceType }));
      }));
      return { items: rows.flat(), deviceCount: devices.total };
    },
  });
  const rows = (inventory.data?.items ?? []).filter((item) => `${item.deviceName} ${item.deviceId} ${item.name} ${item.ipAddress ?? ""}`.toLowerCase().includes(queryText.toLowerCase()));
  const upCount = rows.filter((item) => item.state === "up").length;
  return <>
    <PageHeading eyebrow="NETWORK INVENTORY" title="Interfaces" subtitle="Measured network interface details reported by each device agent." action={<button className="button button-secondary" onClick={() => void inventory.refetch()}>↻ Refresh</button>} />
    <QueryState loading={inventory.isLoading} error={inventory.error} onRetry={() => void inventory.refetch()} />
    {inventory.data && <>
      <section className="inventory-summary"><span><strong>{inventory.data.items.length}</strong> stored interfaces</span><span><strong>{upCount}</strong> up in this view</span><span><strong>{inventory.data.deviceCount}</strong> registered devices</span></section>
      <div className="filter-toolbar"><label className="search-field"><span aria-hidden="true">⌕</span><input type="search" placeholder="Search interface, address, or device" value={queryText} onChange={(event) => setQueryText(event.target.value)} /></label></div>
      {rows.length ? <section className="panel interface-list"><div className="table-heading interface-table-heading"><span>INTERFACE</span><span>DEVICE</span><span>ADDRESS</span><span>STATE</span><span>UPDATED</span></div>{rows.map((item) => <div className="event-row interface-row" key={item.interfaceId}><span className={`health-key ${item.state === "up" ? "health-key-up" : "health-key-down"}`} /><div className="event-main"><strong>{item.name}</strong><span>{item.macAddress || "MAC not reported"}</span></div><Link to={`/devices/${encodeURIComponent(item.deviceId)}`} className="device-identity"><strong>{item.deviceName}</strong><span>{item.deviceId} · {item.sourceType === "simulated" ? "SIMULATED" : "LIVE VM"}</span></Link><span>{item.ipAddress || "No IP address"}{item.speed ? ` · ${item.speed} Mbps` : ""}</span><span className={`status-badge status-${item.state === "up" ? "up" : "down"}`}>{item.state}</span><time>{new Date(item.updatedAt).toLocaleString()}</time></div>)}</section> : <div className="panel table-empty"><span className="empty-symbol">⌁</span><strong>{queryText ? "No interfaces match this search" : "No interfaces have been reported"}</strong><span>Simulated interfaces appear after the demo seed. The Ubuntu agent reports measured interfaces at its next registration.</span></div>}
    </>}
  </>;
}

export function CascadeDemoPage() {
  const { user } = useAuth();
  const client = useQueryClient();
  const run = useMutation({
    mutationFn: api.cascadeFailureDemo,
    onSuccess: async () => {
      await Promise.all([
        client.invalidateQueries({ queryKey: ["dashboard"] }),
        client.invalidateQueries({ queryKey: ["incidents"] }),
        client.invalidateQueries({ queryKey: ["devices"] }),
      ]);
    },
  });
  if (user?.role !== "admin") return <div className="state-panel state-error"><strong>Administrator access required</strong><Link className="button button-secondary" to="/overview">Return to overview</Link></div>;
  return <>
    <PageHeading eyebrow="SIMULATED SCENARIO" title="Cascade failure demo" subtitle="Generate threshold events across the isolated demo router, switch, and server." />
    <section className="panel feature-page cascade-demo-panel">
      <span className="feature-icon">⌘</span><h2>Safe, simulated failure</h2>
      <p>This writes synthetic metric samples and correlated alerts only for <code>demo-router-01</code>, <code>demo-switch-01</code>, and <code>demo-server-01</code>. It never targets the live Ubuntu device.</p>
      <button className="button button-primary" disabled={run.isPending} onClick={() => run.mutate()}>{run.isPending ? "Running scenario…" : "Run cascade failure"}</button>
      {run.error && <div className="form-error" role="alert">{run.error.message}</div>}
      {run.data && <div className="success-message" role="status">Accepted {run.data.metricsAccepted} synthetic samples and created {run.data.eventsCreated} events across {run.data.simulatedDeviceIds.length} demo devices. <Link to="/incidents">View incidents →</Link></div>}
      <div className="feature-route"><span>Scenario path</span><code>demo router → demo switch → demo server</code></div>
    </section>
  </>;
}

export function DeviceDetailPage() { return <DeviceDetailScreen />; }

export function TopologyPage() { return <TopologyScreen />; }

const incidentStatuses: Incident["status"][] = ["open", "acknowledged", "investigating", "resolved"];

export function IncidentsPage() {
  const query = useQuery({ queryKey: ["incidents", 0], queryFn: () => api.incidents() });
  const [status, setStatus] = useState("");
  const [severity, setSeverity] = useState("");
  const incidents = useMemo(() => (query.data?.items ?? []).filter((item) => (!status || item.status === status) && (!severity || item.severity === severity)), [query.data?.items, status, severity]);
  return <>
    <PageHeading eyebrow="RESPONSE CENTER" title="Incidents" subtitle="Triage, track, and resolve issues affecting your services." action={<button className="button button-secondary" onClick={() => void query.refetch()}><span className="refresh-icon">↻</span> Refresh</button>} />
    <div className="incident-toolbar"><div className="incident-count-label"><strong>{query.data?.total ?? "—"}</strong> total incidents</div><div className="filter-group"><label className="select-wrap"><span className="sr-only">Filter by incident status</span><select aria-label="Filter by incident status" value={status} onChange={(event) => setStatus(event.target.value)}><option value="">All statuses</option>{incidentStatuses.map((value) => <option key={value} value={value}>{statusLabel(value)}</option>)}</select></label><label className="select-wrap"><span className="sr-only">Filter by incident severity</span><select aria-label="Filter by incident severity" value={severity} onChange={(event) => setSeverity(event.target.value)}><option value="">All severities</option>{["critical", "high", "medium", "low"].map((value) => <option key={value} value={value}>{statusLabel(value)}</option>)}</select></label></div></div>
    <QueryState loading={query.isLoading} error={query.error} onRetry={() => void query.refetch()} />
    {query.data && (incidents.length ? <section className="incident-list">{incidents.map((incident) => <IncidentCard incident={incident} key={incident.incidentId} />)}</section> : <div className="panel table-empty incident-empty"><span className="empty-symbol">◉</span><strong>{query.data.items.length ? "No incidents match these filters" : "You’re all clear"}</strong><span>{query.data.items.length ? "Try adjusting the selected filters." : "New correlated incidents will appear here when the system detects a threshold breach."}</span>{(status || severity) && <button className="text-button" onClick={() => { setStatus(""); setSeverity(""); }}>Clear filters</button>}</div>)}
    {query.data && <div className="pagination-note">Showing {incidents.length} of {query.data.total} incidents <span>Newest activity first</span></div>}
  </>;
}

function IncidentCard({ incident }: { incident: Incident }) {
  return <Link className="incident-card" to={`/incidents/${encodeURIComponent(incident.incidentId)}`}>
    <div className={`incident-card-bar incident-bar-${incident.severity.toLowerCase()}`} />
    <div className="incident-card-main"><div className="incident-title-line"><SeverityBadge severity={incident.severity} /><span className="incident-id">{incident.incidentId}</span></div><h2>{incident.title}</h2><p>{incident.description}</p><div className="incident-card-meta"><span>◫ {incident.affectedDeviceIds.length} affected {incident.affectedDeviceIds.length === 1 ? "device" : "devices"}</span><span>◷ Updated {relativeTime(incident.lastSeenAt)}</span></div></div>
    <div className="incident-card-side"><span className={`incident-status incident-status-${incident.status}`}>{statusLabel(incident.status)}</span><span className="incident-chevron">↗</span></div>
  </Link>;
}

export function IncidentDetailPage() {
  const { incidentId = "" } = useParams();
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const { user } = useAuth();
  const canUpdate = user?.role === "admin" || user?.role === "operator";
  const [status, setStatus] = useState<IncidentUpdate["status"] | "">("");
  const [note, setNote] = useState("");
  const query = useQuery({ queryKey: ["incident", incidentId], queryFn: () => api.incident(incidentId) });
  const mutation = useMutation({
    mutationFn: (body: IncidentUpdate) => api.updateIncident(incidentId, body),
    onSuccess: async (updated) => {
      setNote("");
      setStatus("");
      queryClient.setQueryData(["incident", incidentId], updated);
      await queryClient.invalidateQueries({ queryKey: ["incidents"] });
      await queryClient.invalidateQueries({ queryKey: ["dashboard"] });
    },
  });
  const incident = query.data;
  const submitUpdate = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault();
    if (!status && !note.trim()) return;
    mutation.mutate({ ...(status ? { status } : {}), ...(note.trim() ? { note: note.trim() } : {}) });
  };

  return <>
    <div className="back-link"><button onClick={() => navigate(-1)}>← Back to incidents</button></div>
    <QueryState loading={query.isLoading} error={query.error} onRetry={() => void query.refetch()} />
    {incident && <>
      <PageHeading eyebrow={`INCIDENT · ${incident.incidentId}`} title={incident.title} subtitle={incident.description} action={<SeverityBadge severity={incident.severity} />} />
      <div className="incident-detail-grid">
        <div className="incident-detail-main">
          <section className="panel incident-info-panel"><div className="panel-heading"><div><h2>Incident overview</h2><p>Correlation and affected scope</p></div><span className={`incident-status incident-status-${incident.status}`}>{statusLabel(incident.status)}</span></div><div className="incident-facts"><div><small>FIRST SEEN</small><strong>{new Date(incident.firstSeenAt).toLocaleString()}</strong></div><div><small>LAST ACTIVITY</small><strong>{new Date(incident.lastSeenAt).toLocaleString()}</strong></div><div><small>AFFECTED DEVICES</small><strong>{incident.affectedDeviceIds.length}</strong></div><div><small>RELATED EVENTS</small><strong>{incident.eventIds.length}</strong></div></div><div className="affected-devices"><h3>Affected devices</h3><div className="tag-list">{incident.affectedDeviceIds.length ? incident.affectedDeviceIds.map((deviceId) => <Link className="tag tag-link" key={deviceId} to={`/devices/${encodeURIComponent(deviceId)}`}>{deviceId} ↗</Link>) : <span className="muted">No device references recorded.</span>}</div></div></section>
          <section className="panel timeline-panel"><div className="panel-heading"><div><h2>Activity timeline</h2><p>Status changes and operator notes</p></div></div>{incident.timeline.length ? <div className="timeline">{[...incident.timeline].reverse().map((item, index) => <div className="timeline-item" key={`${item.at}-${index}`}><span className={`timeline-marker ${item.status === "resolved" ? "timeline-marker-green" : ""}`} /><div><div className="timeline-title"><strong>{item.note ? "Operator note" : `Status changed to ${statusLabel(item.status)}`}</strong><time>{new Date(item.at).toLocaleString()}</time></div>{item.note && <p>{item.note}</p>}<small>{item.by || "RMS"}{item.note ? ` · ${statusLabel(item.status)}` : ""}</small></div></div>)}</div> : <div className="panel-empty-small">No timeline entries have been recorded.</div>}</section>
          <DataNotice>Event payload details and incident event linking are not exposed by the current API; this view shows event IDs and the incident’s status timeline.</DataNotice>
        </div>
        <aside className="panel update-panel"><div className="panel-heading"><div><h2>Update incident</h2><p>Record a status change or note</p></div></div><form onSubmit={submitUpdate} className="update-form"><label htmlFor="incident-status">New status</label><select id="incident-status" value={status} disabled={!canUpdate} onChange={(event) => setStatus(event.target.value as IncidentUpdate["status"] | "")}><option value="">Keep current status</option>{incidentStatuses.map((value) => <option key={value} value={value}>{statusLabel(value)}</option>)}</select><label htmlFor="incident-note">Add a note</label><textarea id="incident-note" rows={5} maxLength={1000} disabled={!canUpdate} placeholder="Add context for the next responder…" value={note} onChange={(event) => setNote(event.target.value)} /><small className="character-count">{note.length}/1000 characters</small>{mutation.error && <div className="form-error" role="alert">{mutation.error.message}</div>}{mutation.isSuccess && <div className="success-message" role="status">Incident updated.</div>}<button className="button button-primary button-wide" type="submit" disabled={!canUpdate || mutation.isPending || (!status && !note.trim())}>{mutation.isPending ? "Saving…" : "Save update"}</button></form><div className="role-hint">{canUpdate ? "Updates are recorded in the incident timeline." : "Your current role has read-only incident access."}</div></aside>
      </div>
    </>}
  </>;
}

export function FeaturePage({ feature }: { feature: "settings" | "users" | "query-performance" | "not-found" }) {
  const { user } = useAuth();
  if (feature === "settings") return user?.role === "admin" ? <SettingsScreen /> : <div className="state-panel state-error"><strong>Administrator access required</strong><Link className="button button-secondary" to="/overview">Return to overview</Link></div>;
  if (feature === "users") return user?.role === "admin" ? <UsersScreen /> : <div className="state-panel state-error"><strong>Administrator access required</strong><Link className="button button-secondary" to="/overview">Return to overview</Link></div>;
  if (feature === "query-performance") return user?.role === "admin" ? <QueryPerformanceScreen /> : <div className="state-panel state-error"><strong>Administrator access required</strong><Link className="button button-secondary" to="/overview">Return to overview</Link></div>;
  return <><PageHeading eyebrow="RMS CONSOLE" title="Page not found" subtitle="This page is not part of the current workspace." /><section className="feature-page panel"><span className="feature-icon">?</span><h2>We couldn’t find that page</h2><p>Choose a destination from the navigation to continue.</p><Link className="button button-primary" to="/overview">Go to overview</Link></section></>;
}
