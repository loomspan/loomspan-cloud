import fs from "node:fs";
import { expect, test, type BrowserContext } from "@playwright/test";

type Fixture = {
  origin: string; issuer: string; controller: string; application: string; otherApplication: string;
  managerToken: string; callerToken: string; originalBytes: string; replacementBytes: string;
};

test.use({ timezoneId: "UTC" });

const descriptor = process.env.LOOMSPAN_BROWSER_QUOTAS_FIXTURE;
const engineAt = "2026-11-03T04:00:00.123456789Z";
const packAt = "2026-11-03T04:01:00.12345679Z";
const laterEngineAt = "2026-11-03T04:02:00.12345679Z";
const denied = "You do not have permission for this application operation.";

async function signIn(context: BrowserContext, fixture: Fixture, token: string) {
  await context.addInitScript(({ origin, issuer, token }) => {
    if (window.location.origin !== origin) return;
    const key = "loomspan-cloud-session:" + issuer;
    if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify({
      access_token: token, token_type: "bearer", refresh_token: "fixture-refresh",
      expires_at: Math.floor(Date.now() / 1000) + 300, expires_in: 300,
      user: { id: "fixture-user", app_metadata: {}, user_metadata: {} },
    }));
  }, { origin: fixture.origin, issuer: fixture.issuer, token });
}

test("reads quotas from Go through measurement, reload, restart and revocation", async ({ browser, context, page, request }) => {
  test.skip(!descriptor, "requires the signed PostgreSQL Go quota fixture");
  test.setTimeout(75_000);
  const fixture: Fixture = JSON.parse(fs.readFileSync(descriptor!, "utf8"));
  const application = fixture.origin + "/applications/" + fixture.application;
  const quotaLink = page.getByRole("link", { name: "Quota", exact: true });
  const table = page.getByRole("table");
  const manual = table.getByRole("row", { name: /^Manual uploads/ }).getByRole("cell");
  const engine = table.getByRole("row", { name: /^Retained engine traces/ }).getByRole("cell");
  const packs = table.getByRole("row", { name: /^Eligible pack history/ }).getByRole("cell");
  const awaiting = table.getByText("Awaiting first measurement", { exact: true });
  const refresh = page.getByRole("button", { name: "Refresh quotas" });
  const unavailable = "Application quotas are unavailable. Retry the request.";
  async function control(step: string) {
    const response = await request.post(fixture.controller + "/" + step);
    expect(response.status()).toBe(204);
  }
  async function readManual(used: string, limit: string) {
    await expect(manual.nth(0)).toHaveAttribute("title", `${used} bytes`);
    await expect(manual.nth(0)).toHaveText(used === "0" ? "0 MB" : / MB$/);
    await expect(manual.nth(1)).toHaveText(limit);
    await expect(manual.nth(2)).toHaveText("On refresh");
  }
  async function readObservations(engineUsed = "0 MB", measuredAt = engineAt) {
    await expect(engine.nth(0)).toHaveText(engineUsed);
    await expect(engine.locator("time")).toHaveAttribute("datetime", measuredAt);
    await expect(engine.nth(2)).toHaveText(measuredAt === engineAt ? "11/03/2026 04:00:00" : "11/03/2026 04:02:00");
    await expect(packs.nth(0)).toHaveText("9,007,199.25 GB");
    await expect(packs.nth(0)).toHaveAttribute("title", "9007199254740993 bytes");
    await expect(packs.locator("time")).toHaveAttribute("datetime", packAt);
    await expect(packs.nth(2)).toHaveText("11/03/2026 04:01:00");
  }
  await signIn(context, fixture, fixture.managerToken);
  await page.goto(application + "/documentation");
  await quotaLink.click();
  await expect(page.getByRole("heading", { name: "Quota" })).toBeVisible();
  await readManual("0", "100 MB");
  await expect(engine.nth(1)).toHaveText("100 MB");
  await expect(packs.nth(1)).toHaveText("100 MB");
  await expect(awaiting).toHaveCount(2);

  await control("save-and-report");
  await refresh.click();
  await readManual(fixture.originalBytes, "100 MB");
  await readObservations();
  await control("lower-limit");
  await refresh.click();
  await readManual(fixture.originalBytes, "0 MB");
  await expect(engine.nth(1)).toHaveText("9,223,372,036.85 GB");
  await expect(packs.nth(1)).toHaveText("<0.01 MB");
  await readObservations();

  await control("invalid");
  await refresh.click();
  await expect(page.getByRole("alert")).toHaveText(unavailable);
  await expect(page.getByText("Disconnected", { exact: true })).toHaveCount(0);
  await expect(table).toHaveCount(0);
  const other = await context.newPage();
  await other.goto(fixture.origin + "/applications/" + fixture.otherApplication + "/quotas");
  await expect(other.getByRole("row", { name: "Manual uploads 0 MB <0.01 MB On refresh" })).toBeVisible();
  await expect(other.getByText("Awaiting first measurement", { exact: true })).toHaveCount(2);
  await other.close();
  await control("correct");
  await page.getByRole("button", { name: "Retry", exact: true }).click();
  await readManual(fixture.originalBytes, "0 MB");
  await readObservations();

  await control("overwrite");
  await refresh.click();
  await readManual(fixture.replacementBytes, "0 MB");
  await control("restart");
  await page.reload();
  await readManual(fixture.replacementBytes, "0 MB");
  await expect(engine.nth(1)).toHaveText("9,223,372,036.85 GB");
  await expect(packs.nth(1)).toHaveText("<0.01 MB");
  await expect(awaiting).toHaveCount(2);
  await control("report-after-restart");
  await refresh.click();
  await readObservations("<0.01 MB", laterEngineAt);
  await control("delete-upload");
  await refresh.click();
  await readManual("0", "0 MB");
  await readObservations("<0.01 MB", laterEngineAt);

  await control("downgrade");
  await refresh.click();
  await expect(page.getByRole("alert")).toHaveText(denied);
  await expect(quotaLink).toHaveCount(0);
  await expect(table).toHaveCount(0);

  const caller = await browser.newContext();
  try {
    await signIn(caller, fixture, fixture.callerToken);
    const direct = await caller.newPage();
    const reads: string[] = [];
    direct.on("request", (request) => {
      if (new URL(request.url()).pathname.startsWith("/api/cloud/v1/") && request.url().endsWith("/quotas")) reads.push(request.url());
    });
    await direct.goto(application + "/quotas");
    await expect(direct.getByRole("alert")).toHaveText(denied);
    await expect(direct.getByRole("table")).toHaveCount(0);
    expect(reads).toEqual([]);
  } finally {
    await caller.close();
  }
});
