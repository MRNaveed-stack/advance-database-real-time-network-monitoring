import { useState, type FormEvent } from "react";
import { Link } from "react-router-dom";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, type DeviceLink } from "../api/client";

export default function TopologyScreen() {
  const client = useQueryClient();
  const devices = useQuery({ queryKey: ["devices", 0], queryFn: () => api.devices() });
  const links = useQuery({ queryKey: ["device-links"], queryFn: api.deviceLinks });
  const [selectedRoot, setSelectedRoot] = useState("");
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const [type, setType] = useState<DeviceLink["type"]>("depends_on");
  const root = selectedRoot || devices.data?.items[0]?.deviceId || "";
  const blast = useQuery({ queryKey: ["blast-radius", root], queryFn: () => api.blastRadius(root), enabled: Boolean(root) });
  const refreshLinks = async () => { await client.invalidateQueries({ queryKey: ["device-links"] }); await client.invalidateQueries({ queryKey: ["blast-radius"] }); };
  const create = useMutation({ mutationFn: () => api.createDeviceLink({ from, to, type }), onSuccess: refreshLinks });
  const update = useMutation({ mutationFn: ({ id, target }: { id: string; target: string }) => api.updateDeviceLink(id, { to: target }), onSuccess: refreshLinks });
  const remove = useMutation({ mutationFn: api.deleteDeviceLink, onSuccess: refreshLinks });
  const submit = (event: FormEvent) => { event.preventDefault(); if (from && to) create.mutate(); };

  return <>
    <div className="page-heading"><div><p className="eyebrow">DEPENDENCY GRAPH</p><h1>Topology</h1><p className="page-subtitle">Stored device links and downstream blast radius. Simulated links are demonstration data, not measured connections.</p></div><button className="button button-secondary" onClick={() => void refreshLinks()}>↻ Refresh</button></div>
    {(devices.isError || links.isError) && <div className="state-panel state-error"><strong>Could not load topology</strong><span>{String(devices.error || links.error)}</span></div>}
    <section className="panel topology-panel">
      <div className="topology-toolbar"><span>{devices.data?.total ?? 0} devices · {links.data?.total ?? 0} stored links</span><label>Blast radius from <select aria-label="Blast radius source device" value={root} onChange={(event) => setSelectedRoot(event.target.value)}>{devices.data?.items.map((device) => <option value={device.deviceId} key={device.deviceId}>{device.name}</option>)}</select></label></div>
      {root && <div className="panel-empty-small">{blast.isLoading ? "Calculating blast radius…" : blast.data ? `${blast.data.affectedDeviceIds.length} downstream affected devices` : "Blast radius is unavailable."}{blast.data?.affectedDeviceIds.map((id) => <Link className="tag tag-link" key={id} to={`/devices/${encodeURIComponent(id)}`}>{id}</Link>)}</div>}
      <div className="topology-canvas"><div className="topology-orbit orbit-topology-a" /><div className="topology-orbit orbit-topology-b" />
        {links.data?.items.length ? <div className="topology-list">{links.data.items.map((link) => <div className="event-row" key={link.linkId}><Link className="device-identity" to={`/devices/${encodeURIComponent(link.from)}`}><strong>{devices.data?.items.find((item) => item.deviceId === link.from)?.name || link.from}</strong></Link><span>— {link.type} →</span><select aria-label={`Target device for ${link.linkId}`} value={link.to} onChange={(event) => update.mutate({ id: link.linkId, target: event.target.value })}>{devices.data?.items.filter((device) => device.deviceId !== link.from).map((device) => <option key={device.deviceId} value={device.deviceId}>{device.name}</option>)}</select>{link.isSimulated && <span className="tag source-simulated" title={link.simulationSource || "Demonstration-only connection"}>SIMULATED LINK</span>}<button className="text-button" onClick={() => remove.mutate(link.linkId)}>Remove</button></div>)}</div> : <div className="topology-empty"><span className="topology-glyph">⌘</span><strong>No stored dependency links</strong><span>Links appear here after the simulator registers them or an operator creates one.</span></div>}
      </div>
    </section>
    <section className="panel"><div className="panel-heading"><div><h2>Add dependency</h2><p>Create a stored device link.</p></div></div><form className="filter-toolbar" onSubmit={submit}><select aria-label="Link source" value={from} onChange={(event) => setFrom(event.target.value)}><option value="">Select source device</option>{devices.data?.items.map((device) => <option key={device.deviceId} value={device.deviceId}>{device.name}</option>)}</select><select aria-label="Link type" value={type} onChange={(event) => setType(event.target.value as DeviceLink["type"])}>{["depends_on", "connects_to", "routes_to", "hosts"].map((value) => <option key={value}>{value}</option>)}</select><select aria-label="Link target" value={to} onChange={(event) => setTo(event.target.value)}><option value="">Select target device</option>{devices.data?.items.filter((device) => device.deviceId !== from).map((device) => <option key={device.deviceId} value={device.deviceId}>{device.name}</option>)}</select><button className="button button-primary" disabled={!from || !to || create.isPending}>Add link</button></form>{(create.error || update.error || remove.error) && <div className="form-error">{String(create.error || update.error || remove.error)}</div>}</section>
  </>;
}
