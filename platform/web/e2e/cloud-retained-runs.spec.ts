import { createHash } from "node:crypto";
import fs from "node:fs";
import { expect, test, type BrowserContext, type Page } from "@playwright/test";

type Fixture = {
  origin: string; issuer: string; controller: string; application: string; otherApplication: string;
  first: string; second: string; firstTrace: string; secondTrace: string;
  managerToken: string; callerToken: string; firstHash: string; secondHash: string; damagedHash: string;
};

const path = process.env.LOOMSPAN_BROWSER_RETAINED_FIXTURE;

async function signIn(context: BrowserContext, fixture: Fixture, token: string) {
  await context.addInitScript(({ origin, issuer, token }) => {
    if (window.location.origin !== origin) return;
    Object.defineProperty(window, "showSaveFilePicker", { configurable: true, value: undefined });
    const key = "loomspan-cloud-session:" + issuer;
    if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify({
      access_token: token, token_type: "bearer", refresh_token: "fixture-refresh",
      expires_at: Math.floor(Date.now() / 1000) + 300, expires_in: 300,
      user: { id: "fixture-user", app_metadata: {}, user_metadata: {} },
    }));
  }, { origin: fixture.origin, issuer: fixture.issuer, token });
}

async function expectDownload(page: Page, hash: string) {
  const download = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download original" }).click();
  const result = await download;
  const file = await result.path();
  expect(result.suggestedFilename()).toBe("trace.ndjson");
  expect(file).not.toBeNull();
  expect(createHash("sha256").update(fs.readFileSync(file!)).digest("hex")).toBe(hash);
}

test("opens real Java runs with signed access during and after replacement", async ({ browser, context, page, request }) => {
  test.skip(!path, "requires the signed Java and PostgreSQL Go fixture");
  test.setTimeout(75_000);
  const fixture: Fixture = JSON.parse(fs.readFileSync(path!, "utf8"));
  const application = fixture.origin + "/applications/" + fixture.application;
  const collection = application + "/runs";
  const item = (id: string) => collection + "/" + id;
  const api = fixture.origin + "/api/cloud/v1/applications/" + fixture.application + "/runs";
  const missing = "No retained trace found for this session.";
  const loading = "Run history is still loading. Try again shortly.";
  const stale = "This trace is no longer available.";
  const unreadable = "This trace could not be read.";
  async function control(action: string) {
    const response = await request.post(fixture.controller + "/" + action);
    expect(response.status()).toBe(204);
  }
  const openByID = async (id: string) => {
    await page.getByRole("textbox", { name: "Root session ID" }).fill(id);
    await page.getByRole("button", { name: "Open run" }).click();
  };

  await signIn(context, fixture, fixture.managerToken);
  await page.goto(application + "/documentation");
  await page.getByRole("link", { name: "Run History", exact: true }).click();
  await expect(page.getByRole("status").getByText(loading)).toBeVisible();
  await expect(page.getByRole("link", { name: fixture.first })).toBeVisible();
  await expect(page.getByRole("link", { name: fixture.second })).toHaveCount(0);
  await page.getByRole("link", { name: fixture.first }).click();
  await expect(page.getByText(fixture.firstTrace, { exact: true })).toBeVisible();
  await expect(page.getByRole("tab", { name: "Timeline" })).toBeVisible();
  const copiedLink = page.url();
  await expectDownload(page, fixture.firstHash);
  await page.getByRole("tab", { name: "Records" }).click();
  await expect(page.getByText("TRACE_COMPLETED", { exact: false }).first()).toBeVisible();

  await page.getByRole("link", { name: "Back to Run History" }).click();
  const pendingLookup = page.waitForResponse((response) => response.url() === api + "/" + fixture.second);
  await openByID(fixture.second);
  expect((await pendingLookup).status()).toBe(503);
  await expect(page.getByRole("heading", { name: "Retained run" })).toBeVisible();
  await expect(page.getByText(loading, { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Retry" })).toBeVisible();
  await control("resume");
  await page.getByRole("button", { name: "Retry" }).click();
  await expect(page.getByText(fixture.secondTrace, { exact: true })).toBeVisible();
  await expectDownload(page, fixture.secondHash);
  await page.getByRole("link", { name: "Back to Run History" }).click();
  await openByID("00000000-0000-4000-8000-000000000123");
  await expect(page.getByRole("alert").getByText(missing)).toBeVisible();

  await page.goto(copiedLink);
  await expect(page.getByText(fixture.firstTrace, { exact: true })).toBeVisible();
  await control("arm-read-failure");
  await page.getByRole("button", { name: "Download original" }).click();
  await expect(page.getByRole("alert").getByText(unreadable)).toBeVisible();
  await control("disarm-read-failure");
  await control("damage-first");
  await page.reload();
  await expect(page.getByText(unreadable, { exact: true })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toHaveCount(0);
  await expectDownload(page, fixture.damagedHash);
  await control("restore-first");

  await page.getByRole("link", { name: "Back to Run History" }).click();
  await expect(page.getByRole("link", { name: fixture.second })).toBeVisible();
  await control("remove-second");
  await page.getByRole("link", { name: fixture.second }).click();
  await expect(page.getByText(stale, { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Download original" }).click();
  await expect(page.getByText(stale, { exact: true })).toHaveCount(2);
  await control("prune-second");
  await page.getByRole("link", { name: "Back to Run History" }).click();
  await expect(page.getByRole("link", { name: fixture.first })).toBeVisible();
  await expect(page.getByRole("link", { name: fixture.second })).toHaveCount(0);
  await control("restore-second");

  // Hold a real selected request and switch to another run while it awaits
  // delivery. All responses still come from the signed loopback backend.
  let releaseRequest!: () => void;
  const held = new Promise<void>((resolve) => { releaseRequest = resolve; });
  let markRequested!: () => void;
  const requested = new Promise<void>((resolve) => { markRequested = resolve; });
  await page.route(api + "/" + fixture.first, async (route) => {
    markRequested();
    await held;
    await route.continue().catch(() => {});
  }, { times: 1 });
  await openByID(fixture.first);
  await requested;
  await page.getByRole("link", { name: "Back to Run History" }).click();
  await openByID(fixture.second);
  releaseRequest();
  await expect(page.getByText(fixture.secondTrace, { exact: true })).toBeVisible();
  await expect(page.getByText(fixture.firstTrace, { exact: true })).toHaveCount(0);

  await page.getByRole("link", { name: "Trace Storage", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Saved uploads" })).toBeVisible();
  await expect(page.getByText(fixture.firstTrace, { exact: true })).toHaveCount(0);
  await page.goto(fixture.origin + "/applications/" + fixture.otherApplication + "/runs/" + fixture.first);
  await expect(page.getByText(missing, { exact: true })).toBeVisible();

  const caller = await browser.newContext();
  try {
    await signIn(caller, fixture, fixture.callerToken);
    const denied = await caller.newPage();
    await denied.goto(item(fixture.first));
    await expect(denied.getByRole("alert")).toContainText("You do not have permission");
    await expect(denied.getByRole("link", { name: "Run History", exact: true })).toHaveCount(0);
  } finally {
    await caller.close();
  }

  await page.goto(copiedLink);
  await expect(page.getByRole("tab", { name: "Timeline" })).toBeVisible();
  await control("revoke");
  await page.getByRole("button", { name: "Download original" }).click();
  await expect(page.getByRole("alert")).toContainText("Application not found.");
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toHaveCount(0);
  // Exercise the signed browser transport directly after revocation as well.
  const denied = await page.evaluate(async ({ api, session, token }) => {
    const headers = { Authorization: "Bearer " + token, "Content-Type": "application/json" };
    const urls = ["/" + session, "/" + session + "/analysis/records", "/" + session + "/raw"];
    return Promise.all(urls.map(async (suffix) => {
      const init = suffix.endsWith("/records") ? { method: "POST", body: "invalid JSON" } : {};
      return (await fetch(api + suffix, { ...init, headers })).status;
    }));
  }, { api, session: fixture.first, token: fixture.managerToken });
  expect(denied).toEqual([404, 404, 404]);
});
