import { useState } from "react";
import { Link, useParams } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import { api } from "../api/client";
import { relativeTime, statusLabel } from "../domain";

const ranges = { "1h": 60 * 60_000, "24h": 24 * 60 * 60_000, "7d": 7 * 24 * 60 * 60_000, "30d": 30 * 24 * 60 * 60_000 };

export default function DeviceDetailScreen() {
  const { deviceId = "" } = useParams();
  const [range, setRange] = useState<keyof typeof ranges>("24h");
  const [logSearch, setLogSearch] = useState("");
  const device = useQuery({ queryKey: ["device", deviceId], queryFn: () => api.device(deviceId), enabled: Boolean(deviceId) });
  const metrics = useQuery({ queryKey: ["device-metrics", deviceId, range], queryFn: () => { const to = new Date(); return api.deviceMetrics(deviceId, new Date(to.getTime() - ranges[range]).toISOString(), to.toISOString()); }, enabled: Boolean(deviceId) });
  const interfaces = useQuery({ queryKey: ["device-interfaces", deviceId], queryFn: () => api.deviceInterfaces(deviceId), enabled: Boolean(deviceId) });
  const logs = useQuery({ queryKey: ["device-logs", deviceId, logSearch], queryFn: () => api.deviceLogs(deviceId, logSearch), enabled: Boolean(deviceId) });
  const events = useQuery({ queryKey: ["device-events", deviceId], queryFn: () => api.deviceEvents(deviceId), enabled: Boolean(deviceId) });
  const incidents = useQuery({ queryKey: ["device-incidents", deviceId], queryFn: () => api.deviceIncidents(deviceId), enabled: Boolean(deviceId) });
  const points = metrics.data?.items ?? [];
  const cpuPoints = points.flatMap((point, index) => point.cpuUsage == null ? [] : [`${points.length < 2 ? 0 : index * 800 / (points.length - 1)},${150 - point.cpuUsage * 1.3}`]);

  return <>
    <div className="back-link"><Link to="/devices">← Back to devices</Link></div>
    {device.isLoading && <div className="state-panel"><span className="spinner" /><strong>Loading device</strong></div>}
    {device.error && <div className="state-panel state-error"><strong>Could not load device</strong><span>{device.error.message}</span><Link className="button button-secondary" to="/devices">Return to devices</Link></div>}
    {device.data && <>
      <div className="page-heading"><div><p className="eyebrow">DEVICE DETAIL</p><h1>{device.data.name}</h1><p className="page-subtitle">{device.data.deviceId}{device.data.hostname ? ` · ${device.data.hostname}` : ""}</p></div><span className={`status-badge status-${device.data.status}`}><span className="status-badge-dot" />{statusLabel(device.data.status)}</span></div>
      <section className="detail-summary-grid">
        <article className="panel detail-summary-card"><span className="detail-summary-label">Last heartbeat</span><strong className="detail-summary-value">{relativeTime(device.data.lastSeenAt)}</strong></article>
        <article className="panel detail-summary-card"><span className="detail-summary-label">Device type</span><strong className="detail-summary-value">{device.data.deviceType}</strong><small>Source: {device.data.sourceType}</small></article>
        <article className="panel detail-summary-card"><span className="detail-summary-label">Tags</span><div className="tag-list">{device.data.tags?.length ? device.data.tags.map((tag) => <span className="tag" key={tag}>{tag}</span>) : <span>None</span>}</div></article>
      </section>
      <section className="panel metrics-detail-panel">
        <div className="panel-heading"><div><h2>Performance metrics</h2><p>Raw telemetry and time-series rollups</p></div><div className="range-tabs" role="group" aria-label="Metric time range">{(Object.keys(ranges) as (keyof typeof ranges)[]).map((value) => <button key={value} className={range === value ? "range-active" : ""} onClick={() => setRange(value)}>{value}</button>)}</div></div>
        {metrics.isLoading && <div className="panel-empty-small">Loading stored metrics…</div>}{metrics.error && <div className="form-error">{metrics.error.message}</div>}
        {metrics.data && (points.length ? <><div className="chart-wrap"><svg viewBox="0 0 800 170" role="img" aria-label="Stored CPU usage history"><path d="M0 20H800M0 85H800M0 150H800" stroke="currentColor" opacity=".12" /><polyline points={cpuPoints.join(" ")} fill="none" stroke="#7c95ff" strokeWidth="3" strokeLinejoin="round" strokeLinecap="round" /></svg></div><div className="detail-lower-grid">{(["cpuUsage", "memoryUsage", "diskUsage", "latencyMs", "packetLossPct", "availability"] as const).map((key) => { const value = [...points].reverse().find((item) => item[key] != null)?.[key]; return <div className="panel detail-summary-card" key={key}><span className="detail-summary-label">{key}</span><strong className="detail-summary-value">{value == null ? "—" : `${value}${key === "latencyMs" ? " ms" : "%"}`}</strong></div>; })}</div><div className="table-footer">{points.length} stored samples · {metrics.data.resolution} resolution</div></> : <div className="panel-empty-small">No stored metric samples in this time range.</div>)}
      </section>
      <section className="detail-lower-grid">
        <article className="panel"><div className="panel-heading"><div><h2>Interfaces</h2><p>Stored network interface inventory</p></div></div>{interfaces.data?.items.length ? interfaces.data.items.map((item) => <div className="event-row" key={item.interfaceId}><span className="health-key health-key-up" /><div className="event-main"><strong>{item.name}</strong><span>{item.ipAddress || "No IP address"} · {item.state}</span></div><span>{item.speed ? `${item.speed} Mbps` : "—"}</span></div>) : <div className="panel-empty-small">No stored interfaces.</div>}</article>
        <article className="panel"><div className="panel-heading"><div><h2>Recent logs</h2><p>MongoDB text search in stored logs</p></div></div><label className="search-field"><span aria-hidden="true">⌕</span><input aria-label="Search device logs" placeholder="Search log messages" value={logSearch} onChange={(event) => setLogSearch(event.target.value)} /></label>{logs.data?.items.length ? logs.data.items.map((item, index) => <div className="event-row" key={`${item.timestamp}-${index}`}><span className="event-severity event-severity-medium" /><div className="event-main"><strong>{item.message}</strong><span>{item.severity} · {item.source}</span></div><time>{relativeTime(item.timestamp)}</time></div>) : <div className="panel-empty-small">No matching stored logs.</div>}</article>
      </section>
      <section className="detail-lower-grid"><article className="panel"><div className="panel-heading"><div><h2>Events and incidents</h2><p>{events.data?.total ?? 0} stored events</p></div></div><div className="tag-list">{incidents.data?.items.map((item) => <Link className="tag tag-link" key={item.incidentId} to={`/incidents/${encodeURIComponent(item.incidentId)}`}>{item.title}</Link>)}</div>{!incidents.data?.items.length && <div className="panel-empty-small">No linked incidents.</div>}</article><article className="panel"><div className="panel-heading"><div><h2>GeoJSON location</h2><p>Saved device coordinates</p></div></div><div className="panel-empty-small">{device.data.location ? `${device.data.location.coordinates[1]}, ${device.data.location.coordinates[0]}` : "No location has been stored for this device."}</div></article></section>
    </>}
  </>;
}
