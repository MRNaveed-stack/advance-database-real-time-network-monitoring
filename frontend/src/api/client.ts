import type { components } from "./schema";

export type Device = components["schemas"]["Device"];
export type DevicePage = components["schemas"]["DevicePage"];
export type DashboardSummary = components["schemas"]["DashboardSummary"];
export type APIEvent = components["schemas"]["Event"];
export type Incident = components["schemas"]["Incident"];
export type IncidentPage = components["schemas"]["IncidentPage"];
export type IncidentUpdate = components["schemas"]["IncidentUpdate"];
export type LoginRequest = components["schemas"]["LoginRequest"];
export type LoginResponse = components["schemas"]["LoginResponse"];
export type User = components["schemas"]["User"];
export type Identity = components["schemas"]["Identity"];
export type MetricSeries = components["schemas"]["MetricSeries"];
export type DeviceInterface = components["schemas"]["DeviceInterface"];
export type LogPage = components["schemas"]["LogPage"];
export type DeviceLink = components["schemas"]["DeviceLink"];
export type BlastRadius = components["schemas"]["BlastRadius"];
export type Settings = components["schemas"]["Settings"];
export type SettingsInput = components["schemas"]["SettingsInput"];
export type UserPage = components["schemas"]["UserPage"];
export type UserCreate = components["schemas"]["UserCreate"];
export type UserUpdate = components["schemas"]["UserUpdate"];
export type QueryPlanComparison = components["schemas"]["QueryPlanComparison"];

let accessToken: string | null = null;

export function setAccessToken(token: string | null) {
  accessToken = token;
}

export class APIError extends Error {
  constructor(
    message: string,
    readonly status: number,
  ) {
    super(message);
    this.name = "APIError";
  }
}

async function request<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  headers.set("Accept", "application/json");
  if (init.body) headers.set("Content-Type", "application/json");
  if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`);

  let response: Response;
  try {
    response = await fetch(`/api/v1${path}`, { ...init, headers });
  } catch {
    throw new APIError("Could not reach the RMS API. Check the connection and try again.", 0);
  }

  if (response.status === 401) {
    window.dispatchEvent(new Event("rms:unauthorized"));
  }
  if (!response.ok) {
    let message = `Request failed (${response.status})`;
    try {
      const body = (await response.json()) as { error?: string };
      if (body.error) message = body.error;
    } catch {
      // Keep the status based message when the API response is not JSON.
    }
    throw new APIError(message, response.status);
  }
  if (response.status === 204) return undefined as T;
  return (await response.json()) as T;
}

export const api = {
  login: (body: LoginRequest) =>
    request<LoginResponse>("/auth/login", { method: "POST", body: JSON.stringify(body) }),
  me: () => request<Identity>("/auth/me"),
  dashboard: () => request<DashboardSummary>("/dashboard/summary"),
  devices: (skip = 0, limit = 100) =>
    request<DevicePage>(`/devices?skip=${skip}&limit=${limit}`),
  device: (id: string) => request<Device>(`/devices/${encodeURIComponent(id)}`),
  updateDevice: (id: string, body: Partial<Pick<Device, "name" | "hostname" | "tags" | "location" | "locationLabel">>) =>
    request<Device>(`/devices/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(body) }),
  deviceMetrics: (id: string, from: string, to: string, resolution = "auto") =>
    request<MetricSeries>(`/devices/${encodeURIComponent(id)}/metrics?${new URLSearchParams({ from, to, resolution })}`),
  deviceInterfaces: (id: string) => request<{ items: DeviceInterface[]; total: number }>(`/devices/${encodeURIComponent(id)}/interfaces`),
  deviceLogs: (id: string, q = "") => request<LogPage>(`/devices/${encodeURIComponent(id)}/logs?${new URLSearchParams({ q, limit: "20" })}`),
  deviceEvents: (id: string) => request<{ items: APIEvent[]; total: number }>(`/devices/${encodeURIComponent(id)}/events`),
  deviceIncidents: (id: string) => request<{ items: Incident[]; total: number }>(`/devices/${encodeURIComponent(id)}/incidents`),
  geoDevices: (bbox: [number, number, number, number]) => request<{ items: Device[]; mode: "near" | "within" }>(`/devices/geo?bbox=${bbox.join(",")}`),
  geoNearDevices: (longitude: number, latitude: number, maxDistanceMeters: number) => request<{ items: Device[]; mode: "near" | "within" }>(`/devices/geo?${new URLSearchParams({ near: `${longitude},${latitude}`, maxDistanceMeters: String(maxDistanceMeters) })}`),
  deviceLinks: () => request<{ items: DeviceLink[]; total: number }>("/device-links"),
  createDeviceLink: (body: Pick<DeviceLink, "from" | "to" | "type">) => request<DeviceLink>("/device-links", { method: "POST", body: JSON.stringify(body) }),
  updateDeviceLink: (id: string, body: Partial<Pick<DeviceLink, "to" | "type">>) => request<DeviceLink>(`/device-links/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteDeviceLink: (id: string) => request<void>(`/device-links/${encodeURIComponent(id)}`, { method: "DELETE" }),
  blastRadius: (id: string) => request<BlastRadius>(`/devices/${encodeURIComponent(id)}/blast-radius`),
  settings: () => request<Settings>("/settings"),
  createSettings: (body: SettingsInput) => request<Settings>("/settings", { method: "POST", body: JSON.stringify(body) }),
  updateSettings: (body: SettingsInput) => request<Settings>("/settings", { method: "PUT", body: JSON.stringify(body) }),
  deleteSettings: () => request<void>("/settings", { method: "DELETE" }),
  users: (skip = 0, limit = 100) => request<UserPage>(`/users?skip=${skip}&limit=${limit}`),
  createUser: (body: UserCreate) => request<User>("/users", { method: "POST", body: JSON.stringify(body) }),
  updateUser: (id: string, body: UserUpdate) => request<User>(`/users/${encodeURIComponent(id)}`, { method: "PATCH", body: JSON.stringify(body) }),
  deleteUser: (id: string) => request<void>(`/users/${encodeURIComponent(id)}`, { method: "DELETE" }),
  queryPerformance: () => request<{ items: QueryPlanComparison[]; updatedAt: string }>("/admin/query-performance"),
  cascadeFailureDemo: () => request<{ scenario: string; simulatedDeviceIds: string[]; metricsAccepted: number; eventsCreated: number }>("/demo/cascade-failure", { method: "POST" }),
  incidents: (skip = 0, limit = 100) =>
    request<IncidentPage>(`/incidents?skip=${skip}&limit=${limit}`),
  incident: (id: string) => request<Incident>(`/incidents/${encodeURIComponent(id)}`),
  updateIncident: (id: string, body: IncidentUpdate) =>
    request<Incident>(`/incidents/${encodeURIComponent(id)}`, {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
};

export async function readDashboardStream(
  signal: AbortSignal,
  onEvent: (event: APIEvent) => void,
) {
  const headers = new Headers({ Accept: "text/event-stream" });
  if (accessToken) headers.set("Authorization", `Bearer ${accessToken}`);
  const response = await fetch("/api/v1/dashboard/stream", { headers, signal });
  if (response.status === 401) window.dispatchEvent(new Event("rms:unauthorized"));
  if (!response.ok || !response.body) throw new APIError("Live updates are unavailable.", response.status);

  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let buffer = "";
  while (!signal.aborted) {
    const { value, done } = await reader.read();
    if (done) break;
    buffer += decoder.decode(value, { stream: true });
    let boundary = buffer.indexOf("\n\n");
    while (boundary >= 0) {
      const message = buffer.slice(0, boundary);
      buffer = buffer.slice(boundary + 2);
      const data = message.split("\n").find((line) => line.startsWith("data: "))?.slice(6);
      if (data) {
        try {
          onEvent(JSON.parse(data) as APIEvent);
        } catch {
          // Ignore malformed stream frames and keep the connection alive.
        }
      }
      boundary = buffer.indexOf("\n\n");
    }
  }
}
