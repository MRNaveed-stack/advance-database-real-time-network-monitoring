import { describe, expect, it } from "vitest";
import { filterDevices, relativeTime, statusLabel, totalFor } from "./domain";
import type { Device } from "./api/client";

const devices: Device[] = [
  { deviceId: "router-01", name: "Core router", deviceType: "router", sourceType: "simulated", status: "up", tags: ["edge"], schemaVersion: 1 },
  { deviceId: "linux-01", name: "Linux node", deviceType: "vm", sourceType: "vm", status: "down", tags: ["production"], schemaVersion: 1 },
];

describe("device filters", () => {
  it("matches names, ids, hostnames, and tags without case sensitivity", () => {
    expect(filterDevices(devices, { query: "EDGE", status: "", type: "", source: "" }).map((item) => item.deviceId))
      .toEqual(["router-01"]);
    expect(filterDevices(devices, { query: "LINUX-01", status: "", type: "", source: "" }).map((item) => item.deviceId))
      .toEqual(["linux-01"]);
  });

  it("combines status, type, and source filters", () => {
    expect(filterDevices(devices, { query: "", status: "up", type: "router", source: "simulated" }))
      .toHaveLength(1);
    expect(filterDevices(devices, { query: "", status: "up", type: "server", source: "simulated" }))
      .toHaveLength(0);
  });
});

describe("display helpers", () => {
  it("uses safe labels and zero defaults", () => {
    expect(statusLabel()).toBe("Unknown");
    expect(statusLabel("degraded")).toBe("Degraded");
    expect(totalFor(undefined, "critical")).toBe(0);
  });

  it("formats valid timestamps and rejects invalid timestamps", () => {
    expect(relativeTime(undefined)).toBe("Never");
    expect(relativeTime(null)).toBe("Never");
    expect(relativeTime("0001-01-01T00:00:00Z")).toBe("Never");
    expect(relativeTime("not-a-date")).toBe("Time unavailable");
    expect(relativeTime(new Date(Date.now() - 120_000).toISOString())).toBe("2m ago");
  });
});
