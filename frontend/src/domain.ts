import type { Device } from "./api/client";

export type DeviceFilters = {
  query: string;
  status: string;
  type: string;
  source: string;
};

export function filterDevices(devices: Device[], filters: DeviceFilters) {
  const query = filters.query.trim().toLocaleLowerCase();
  return devices.filter((device) => {
    const matchesQuery = !query || [device.name, device.deviceId, device.hostname, ...(device.tags ?? [])]
      .some((value) => value?.toLocaleLowerCase().includes(query));
    return matchesQuery &&
      (!filters.status || device.status === filters.status) &&
      (!filters.type || device.deviceType === filters.type) &&
      (!filters.source || device.sourceType === filters.source);
  });
}

export function statusLabel(status?: string) {
  if (!status || status === "unknown") return "Unknown";
  return status[0].toUpperCase() + status.slice(1);
}

export function relativeTime(value?: string | null) {
  if (!value) return "Never";
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) return "Time unavailable";
  if (date.getUTCFullYear() <= 1) return "Never";
  const seconds = Math.max(0, Math.floor((Date.now() - date.getTime()) / 1000));
  if (seconds < 60) return `${seconds}s ago`;
  if (seconds < 3600) return `${Math.floor(seconds / 60)}m ago`;
  if (seconds < 86_400) return `${Math.floor(seconds / 3600)}h ago`;
  return `${Math.floor(seconds / 86_400)}d ago`;
}

export function totalFor(values: Record<string, number> | undefined, key: string) {
  return values?.[key] ?? 0;
}
