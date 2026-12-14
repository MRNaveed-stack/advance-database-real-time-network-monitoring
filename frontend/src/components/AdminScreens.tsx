import { useEffect, useState, type FormEvent } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { APIError, api, type SettingsInput } from "../api/client";
import { useAuth } from "../auth";

const fields = ["cpuUsage", "memoryUsage", "diskUsage", "latencyMs", "packetLossPct", "availability"] as const;
const emptyInput: SettingsInput = { thresholds: {}, pollingIntervalSeconds: 15, consecutiveBreaches: 3, retentionPolicy: { metricsDays: 30, logsDays: 14 } };

export function SettingsScreen() {
  const client = useQueryClient();
  const query = useQuery({ queryKey: ["settings"], queryFn: api.settings });
  const [values, setValues] = useState<SettingsInput>(emptyInput);
  useEffect(() => { if (query.data) setValues({ thresholds: query.data.thresholds, pollingIntervalSeconds: query.data.pollingIntervalSeconds, consecutiveBreaches: query.data.consecutiveBreaches, retentionPolicy: query.data.retentionPolicy }); }, [query.data]);
  const save = useMutation({ mutationFn: (input: SettingsInput) => query.data ? api.updateSettings(input) : api.createSettings(input), onSuccess: async () => { await client.invalidateQueries({ queryKey: ["settings"] }); } });
  const remove = useMutation({ mutationFn: api.deleteSettings, onSuccess: async () => { await client.invalidateQueries({ queryKey: ["settings"] }); } });
  const updateThreshold = (key: typeof fields[number], value: string) => setValues((old) => ({ ...old, thresholds: { ...old.thresholds, [key]: value === "" ? 0 : Number(value) } }));
  const submit = (event: FormEvent) => { event.preventDefault(); save.mutate(values); };
  const missing = query.error instanceof APIError && query.error.status === 404;
  return <>
    <div className="page-heading"><div><p className="eyebrow">ADMINISTRATION</p><h1>Settings</h1><p className="page-subtitle">Detection thresholds, polling interval, and retention policy.</p></div></div>
    {query.isLoading && <div className="panel-empty-small">Loading saved settings…</div>}{query.error && !missing && <div className="form-error">{query.error.message}</div>}
    <form className="panel" onSubmit={submit}><div className="panel-heading"><div><h2>Runtime configuration</h2><p>{query.data ? `Last updated by ${query.data.updatedBy}` : "No settings document exists yet."}</p></div></div>
      <div className="detail-lower-grid">{fields.map((key) => <label className="admin-field" key={key}>{key}<input type="number" min="0" step="any" required value={values.thresholds[key] ?? ""} onChange={(event) => updateThreshold(key, event.target.value)} /></label>)}</div>
      <div className="detail-lower-grid"><label className="admin-field">Polling interval seconds<input type="number" min="1" max="3600" value={values.pollingIntervalSeconds} onChange={(event) => setValues((old) => ({ ...old, pollingIntervalSeconds: Number(event.target.value) }))} /></label><label className="admin-field">Consecutive breaches<input type="number" min="1" max="20" value={values.consecutiveBreaches} onChange={(event) => setValues((old) => ({ ...old, consecutiveBreaches: Number(event.target.value) }))} /></label><label className="admin-field">Metrics retention days<input type="number" min="1" max="365" value={values.retentionPolicy.metricsDays} onChange={(event) => setValues((old) => ({ ...old, retentionPolicy: { ...old.retentionPolicy, metricsDays: Number(event.target.value) } }))} /></label><label className="admin-field">Logs retention days<input type="number" min="1" max="365" value={values.retentionPolicy.logsDays} onChange={(event) => setValues((old) => ({ ...old, retentionPolicy: { ...old.retentionPolicy, logsDays: Number(event.target.value) } }))} /></label></div>
      {(save.error || remove.error) && <div className="form-error">{String(save.error || remove.error)}</div>}{save.isSuccess && <div className="success-message">Settings saved and runtime thresholds updated.</div>}
      <div className="heading-actions"><button className="button button-primary" type="submit" disabled={save.isPending}>{query.data ? "Save settings" : "Create settings"}</button>{query.data && <button className="button button-secondary" type="button" disabled={remove.isPending} onClick={() => remove.mutate()}>Delete settings</button>}</div>
    </form>
  </>;
}

export function UsersScreen() {
  const client = useQueryClient();
  const { user: current } = useAuth();
  const query = useQuery({ queryKey: ["users"], queryFn: () => api.users() });
  const [name, setName] = useState(""); const [email, setEmail] = useState(""); const [password, setPassword] = useState(""); const [role, setRole] = useState<"admin" | "operator" | "viewer">("viewer");
  const refresh = async () => { await client.invalidateQueries({ queryKey: ["users"] }); };
  const create = useMutation({ mutationFn: () => api.createUser({ name, email, password, role }), onSuccess: async () => { setName(""); setEmail(""); setPassword(""); await refresh(); } });
  const update = useMutation({ mutationFn: ({ id, body }: { id: string; body: { role?: "admin" | "operator" | "viewer"; active?: boolean } }) => api.updateUser(id, body), onSuccess: refresh });
  const remove = useMutation({ mutationFn: api.deleteUser, onSuccess: refresh });
  const submit = (event: FormEvent) => { event.preventDefault(); create.mutate(); };
  return <>
    <div className="page-heading"><div><p className="eyebrow">ADMINISTRATION</p><h1>Users</h1><p className="page-subtitle">Create accounts, assign roles, suspend, and remove users.</p></div></div>
    {query.error && <div className="form-error">{query.error.message}</div>}
    <section className="panel table-panel"><div className="panel-heading"><div><h2>Workspace users</h2><p>{query.data?.total ?? 0} stored accounts</p></div></div>{query.data?.items.map((item) => <div className="event-row" key={item.userId}><div className="event-main"><strong>{item.name}</strong><span>{item.email} · {item.active === false ? "disabled" : "active"}</span></div><select aria-label={`Role for ${item.email}`} value={item.role} onChange={(event) => update.mutate({ id: item.userId, body: { role: event.target.value as "admin" | "operator" | "viewer" } })}><option value="admin">Admin</option><option value="operator">Operator</option><option value="viewer">Viewer</option></select><button className="text-button" disabled={item.userId === current?.userId} onClick={() => update.mutate({ id: item.userId, body: { active: item.active === false } })}>{item.active === false ? "Enable" : "Disable"}</button><button className="text-button" disabled={item.userId === current?.userId} onClick={() => remove.mutate(item.userId)}>Delete</button></div>)}{!query.data?.items.length && <div className="panel-empty-small">No users returned by the API.</div>}</section>
    <form className="panel" onSubmit={submit}><div className="panel-heading"><div><h2>Create user</h2><p>The new user must change this password after sign-in.</p></div></div><div className="filter-toolbar"><label className="admin-field">Name<input value={name} onChange={(event) => setName(event.target.value)} required /></label><label className="admin-field">Email<input type="email" value={email} onChange={(event) => setEmail(event.target.value)} required /></label><label className="admin-field">Temporary password<input type="password" minLength={12} maxLength={72} value={password} onChange={(event) => setPassword(event.target.value)} required /></label><label className="admin-field">Role<select value={role} onChange={(event) => setRole(event.target.value as typeof role)}><option value="viewer">Viewer</option><option value="operator">Operator</option><option value="admin">Admin</option></select></label><button className="button button-primary" disabled={create.isPending}>Create user</button></div>{create.error && <div className="form-error">{create.error.message}</div>}</form>
  </>;
}

export function QueryPerformanceScreen() {
  const query = useQuery({ queryKey: ["query-performance"], queryFn: api.queryPerformance });
  return <>
    <div className="page-heading"><div><p className="eyebrow">DATABASE INSIGHTS</p><h1>Query performance</h1><p className="page-subtitle">MongoDB executionStats with a named index and natural scan.</p></div><button className="button button-secondary" onClick={() => void query.refetch()}>↻ Refresh</button></div>
    {query.isLoading && <div className="panel-empty-small">Running explain executionStats…</div>}{query.error && <div className="form-error">{query.error.message}</div>}
    {query.data?.items.map((item) => <section className="panel table-panel" key={item.name}><div className="panel-heading"><div><h2>{item.name}</h2><p>{item.collection} · index {item.indexName}</p></div></div><div className="detail-lower-grid">{([["Indexed", item.withIndex], ["Natural scan", item.naturalScan]] as const).map(([label, stats]) => <div className="panel" key={label}><h3>{label}</h3><p>Keys examined: {stats.totalKeysExamined}</p><p>Documents examined: {stats.totalDocsExamined}</p><p>Returned: {stats.nReturned}</p><p>Execution time: {stats.executionTimeMillis} ms</p></div>)}</div></section>)}
    {query.data && <div className="table-footer">Measured {new Date(query.data.updatedAt).toLocaleString()}</div>}
  </>;
}
