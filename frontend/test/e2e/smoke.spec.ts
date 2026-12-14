import { expect, test } from "@playwright/test";

const incident = {
  incidentId: "inc-smoke-01",
  title: "Router CPU above threshold",
  description: "CPU usage remained above 85% for three consecutive samples.",
  severity: "high",
  status: "open",
  eventIds: ["evt-smoke-01"],
  affectedDeviceIds: ["router-01"],
  firstSeenAt: "2026-12-12T10:00:00Z",
  lastSeenAt: "2026-12-12T10:02:00Z",
  correlationKey: "router-01:cpuUsage",
  timeline: [{ status: "open", at: "2026-12-12T10:00:00Z", by: "RMS" }],
  schemaVersion: 1,
};

test("sign in, open the dashboard, and update an incident", async ({ page }) => {
  await page.route("**/api/v1/auth/login", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        accessToken: "smoke-test-token",
        tokenType: "Bearer",
        expiresIn: 900,
        user: { userId: "user-1", email: "ops@example.test", name: "Ops User", role: "admin", mustChangePassword: false },
      }),
    });
  });
  await page.route("**/api/v1/dashboard/summary", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({
        devicesByStatus: { up: 3, degraded: 1, down: 0, unknown: 0 },
        incidentsBySeverity: { critical: 0, high: 1, medium: 0, low: 0 },
        recentEvents: [],
        updatedAt: "2026-12-12T10:02:00Z",
      }),
    });
  });
  await page.route("**/api/v1/dashboard/stream", (route) => route.abort());
  await page.route("**/api/v1/incidents?*", async (route) => {
    await route.fulfill({
      status: 200,
      contentType: "application/json",
      body: JSON.stringify({ items: [incident], total: 1, skip: 0, limit: 100 }),
    });
  });
  await page.route("**/api/v1/incidents/inc-smoke-01", async (route) => {
    if (route.request().method() === "PATCH") {
      const body = route.request().postDataJSON() as { status?: string; note?: string };
      await route.fulfill({
        status: 200,
        contentType: "application/json",
        body: JSON.stringify({
          ...incident,
          status: body.status ?? incident.status,
          timeline: body.note
            ? [...incident.timeline, { status: body.status ?? incident.status, at: "2026-12-12T10:05:00Z", note: body.note, by: "ops@example.test" }]
            : incident.timeline,
        }),
      });
      return;
    }
    await route.fulfill({ status: 200, contentType: "application/json", body: JSON.stringify(incident) });
  });

  await page.goto("/login");
  await page.getByLabel("Work email").fill("ops@example.test");
  await page.getByLabel("Password").fill("test-only-password");
  await page.getByRole("button", { name: "Sign in" }).click();
  await expect(page).toHaveURL(/\/overview$/);
  await expect(page.getByRole("heading", { name: "Good morning" })).toBeVisible();
  await expect(page.getByText("Devices online")).toBeVisible();

  await page.getByRole("navigation", { name: "Main navigation" }).getByRole("link", { name: /Incidents/ }).click();
  await expect(page.getByRole("heading", { name: "Incidents" })).toBeVisible();
  await page.getByRole("link", { name: /Router CPU above threshold/ }).click();
  await expect(page.getByRole("heading", { name: "Router CPU above threshold" })).toBeVisible();
  await page.getByLabel("New status").selectOption("acknowledged");
  await page.getByLabel("Add a note").fill("Investigating from the browser smoke flow.");
  await page.getByRole("button", { name: "Save update" }).click();
  await expect(page.getByRole("status")).toHaveText("Incident updated.");
  await expect(page.getByText("Investigating from the browser smoke flow.")).toBeVisible();
});
