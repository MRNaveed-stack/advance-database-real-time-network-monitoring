import { expect, test } from "@playwright/test";

const device = { deviceId: "router-01", name: "Core Router", deviceType: "router", sourceType: "simulated", status: "up", schemaVersion: 1, tags: ["core"] };
const settings = { settingKey: "global", thresholds: { cpuUsage: 85, memoryUsage: 90, diskUsage: 90, latencyMs: 250, packetLossPct: 5, availability: 99 }, pollingIntervalSeconds: 15, consecutiveBreaches: 3, retentionPolicy: { metricsDays: 30, logsDays: 14 }, updatedAt: "2026-12-12T10:00:00Z", updatedBy: "admin@example.test", schemaVersion: 1 };

test("topology and admin screens render API-backed data", async ({ page }) => {
  let links = [{ linkId: "router-01:switch-01:depends_on", from: "router-01", to: "switch-01", type: "depends_on", createdAt: "2026-12-12T10:00:00Z", schemaVersion: 1 }];
  await page.route("**/api/v1/**", async (route) => {
    const url = new URL(route.request().url());
    const method = route.request().method();
    const json = (body: unknown, status = 200) => route.fulfill({ status, contentType: "application/json", body: JSON.stringify(body) });
    if (url.pathname.endsWith("/auth/login")) return json({ accessToken: "resource-test-token", tokenType: "Bearer", expiresIn: 900, user: { userId: "admin-1", email: "admin@example.test", name: "Admin", role: "admin", mustChangePassword: false } });
    if (url.pathname.endsWith("/devices") && method === "GET") return json({ items: [device, { ...device, deviceId: "switch-01", name: "Floor Switch", deviceType: "switch" }, { ...device, deviceId: "server-01", name: "API Server", deviceType: "server" }], total: 3, skip: 0, limit: 100 });
    if (url.pathname.endsWith("/device-links") && method === "GET") return json({ items: links, total: links.length });
    if (url.pathname.endsWith("/device-links") && method === "POST") { const body = route.request().postDataJSON() as { from: string; to: string; type: string }; links = [...links, { ...body, linkId: `${body.from}:${body.to}:${body.type}`, createdAt: "2026-12-12T10:00:00Z", schemaVersion: 1 }]; return json(links.at(-1), 201); }
    if (url.pathname.endsWith("/blast-radius")) return json({ deviceId: "router-01", affectedDeviceIds: ["switch-01", "server-01"], links, });
    if (url.pathname.endsWith("/settings") && method === "GET") return json(settings);
    if (url.pathname.endsWith("/settings") && method === "PUT") return json({ ...settings, ...route.request().postDataJSON() });
    if (url.pathname.endsWith("/users") && method === "GET") return json({ items: [{ userId: "operator-1", name: "Network Operator", email: "operator@example.test", role: "operator", active: true, mustChangePassword: false }], total: 1, skip: 0, limit: 100 });
    if (url.pathname.endsWith("/admin/query-performance")) return json({ updatedAt: "2026-12-12T10:00:00Z", items: [{ name: "device log history", collection: "logs", indexName: "idx_logs_device_time", withIndex: { totalKeysExamined: 4, totalDocsExamined: 3, nReturned: 3, executionTimeMillis: 1 }, naturalScan: { totalKeysExamined: 0, totalDocsExamined: 300, nReturned: 3, executionTimeMillis: 4 } }] });
    return json({ error: `No test fixture for ${method} ${url.pathname}` }, 404);
  });

  await page.goto("/login");
  await page.getByLabel("Work email").fill("admin@example.test");
  await page.getByLabel("Password").fill("test-only-password");
  await page.getByRole("button", { name: "Sign in" }).click();

  await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: "Topology" }).click();
  await expect(page.getByText("2 downstream affected devices")).toBeVisible();
  await expect(page.locator(".topology-list").getByText(/depends_on/)).toBeVisible();
  await page.getByRole("navigation", { name: "Administration" }).getByRole("link", { name: "Settings" }).click();
  await expect(page.getByLabel("Polling interval seconds")).toHaveValue("15");
  await page.getByLabel("Polling interval seconds").fill("20");
  await page.getByRole("button", { name: "Save settings" }).click();
  await expect(page.getByText("Settings saved and runtime thresholds updated.")).toBeVisible();
  await page.getByRole("navigation", { name: "Administration" }).getByRole("link", { name: "Users" }).click();
  await expect(page.getByText("Network Operator")).toBeVisible();
  await page.getByRole("navigation", { name: "Administration" }).getByRole("link", { name: "Query performance" }).click();
  await expect(page.getByText("Documents examined: 3", { exact: true })).toBeVisible();
  await expect(page.getByText("Documents examined: 300", { exact: true })).toBeVisible();
});
