import fs from "node:fs";
import { expect, test, type APIRequestContext, type BrowserContext, type Page, type Response } from "@playwright/test";

type Fixture = {
  origin: string;
  issuer: string;
  controller: string;
  ownerToken: string;
  managerToken: string;
  application: string;
  sibling: string;
  failed: string;
  interrupted: string;
};

const descriptor = process.env.LOOMSPAN_BROWSER_DELETION_FIXTURE;

function readFixture(): Fixture {
  return JSON.parse(fs.readFileSync(descriptor!, "utf8"));
}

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

async function checkpoint(request: APIRequestContext, fixture: Fixture, name: string) {
  const response = await request.post(fixture.controller + "/" + name, { timeout: 40_000 });
  expect(response.status()).toBe(204);
}

function applicationURL(fixture: Fixture, id: string, page = "management") {
  return fixture.origin + "/applications/" + encodeURIComponent(id) + "/" + page;
}

function matches(response: Response, path: string, method = "GET") {
  return response.request().method() === method && new URL(response.url()).pathname === path;
}

const opener = (page: Page) => page.getByRole("button", { name: "Delete", exact: true });
const confirmation = (page: Page) => page.getByRole("alertdialog", { name: "Confirm application deletion" });
const lifecycle = (page: Page, state: string) => page.getByText(state, { exact: true }).and(page.locator("dd"));

async function sendConfirmedDelete(page: Page, path: string) {
  await opener(page).click();
  const received = page.waitForResponse((response) => matches(response, path, "DELETE"));
  await confirmation(page).getByRole("button", { name: "Delete application" }).click();
  return received;
}

test("signed deletion success with a held invocation", async ({ browser, context, page, request }) => {
  test.skip(!descriptor, "requires the signed PostgreSQL Go deletion fixture");
  test.setTimeout(75_000);
  const fixture = readFixture();
  const id = fixture.application;
  const resource = "/api/cloud/v1/applications/" + encodeURIComponent(id);
  const management = applicationURL(fixture, id);
  await signIn(context, fixture, fixture.ownerToken);
  const manager = await browser.newContext();
  try {
    await signIn(manager, fixture, fixture.managerToken);
    const managerPage = await manager.newPage();
    await managerPage.goto(management);
    await expect(lifecycle(managerPage, "Active")).toBeVisible();
    await expect(opener(managerPage)).toHaveCount(0);
    const diagnosticsRead = managerPage.waitForResponse((response) => matches(response, resource + "/diagnostics/executions"));
    await managerPage.getByRole("link", { name: "Active Executions" }).click();
    expect((await diagnosticsRead).status()).toBe(200);
    await expect(managerPage.getByRole("heading", { name: "Active Executions" })).toBeVisible();
    const quotaRead = managerPage.waitForResponse((response) => matches(response, resource + "/quotas"));
    await managerPage.getByRole("link", { name: "Quota" }).click();
    expect((await quotaRead).status()).toBe(200);
    await expect(managerPage.getByRole("row", { name: /^Manual uploads/ })).toBeVisible();
  } finally {
    await manager.close();
  }

  let deletes = 0;
  page.on("request", (sent) => {
    if (sent.method() === "DELETE" && new URL(sent.url()).pathname === resource) deletes += 1;
  });
  await page.goto(management);
  await opener(page).click();
  await expect(confirmation(page)).toContainText(`Permanently delete ${id} and its packs, traces and history?`);
  await expect(confirmation(page).getByRole("textbox")).toHaveCount(0);
  await expect(confirmation(page).getByRole("button", { name: "Cancel" })).toBeFocused();
  await confirmation(page).getByRole("button", { name: "Cancel" }).click();
  await expect(confirmation(page)).toHaveCount(0);
  expect(deletes).toBe(0);

  await checkpoint(request, fixture, "begin-upload");
  const busy = await sendConfirmedDelete(page, resource);
  expect(busy.status()).toBe(409);
  await expect(page.getByRole("alert")).toHaveText("Application management work is in progress. Retry deletion later.");
  await expect(lifecycle(page, "Active")).toBeVisible();
  expect(deletes).toBe(1);

  await checkpoint(request, fixture, "hold-invocation");
  const beforeConfirmation = deletes;
  const accepted = await sendConfirmedDelete(page, resource);
  expect(accepted.status()).toBe(202);
  expect(await accepted.json()).toEqual({ applicationId: id, namespace: id, state: "Deleting" });
  await expect(lifecycle(page, "Deleting")).toBeVisible();
  await checkpoint(request, fixture, "read-accepted");
  await page.reload();
  await expect(lifecycle(page, "Deleting")).toBeVisible();
  await expect(lifecycle(page, "Temporarily unavailable")).toBeVisible();
  await expect(page.getByRole("option", { name: id, exact: true })).toHaveCount(1);
  await expect(opener(page)).toHaveCount(0);
  expect(deletes - beforeConfirmation).toBe(1);

  await checkpoint(request, fixture, "finish");
  await page.reload();
  await expect(page.getByRole("alert")).toHaveText("Application not found.");
  await expect(page.getByRole("option", { name: id, exact: true })).toHaveCount(0);
  await expect(page.getByRole("option", { name: fixture.sibling, exact: true })).toHaveCount(1);
  expect(deletes - beforeConfirmation).toBe(1);
});

test("signed deletion failure and interruption reserve the application", async ({ context, page, request }) => {
  test.skip(!descriptor, "requires the signed PostgreSQL Go deletion fixture");
  test.setTimeout(75_000);
  const fixture = readFixture();
  await signIn(context, fixture, fixture.ownerToken);
  let deletes = 0;
  page.on("request", (sent) => {
    if (sent.method() === "DELETE") deletes += 1;
  });
  for (const [id, step] of [[fixture.failed, "fail-cleanup"], [fixture.interrupted, "interrupt-cleanup"]]) {
    await page.goto(applicationURL(fixture, id));
    await expect(lifecycle(page, "Active")).toBeVisible();
    await checkpoint(request, fixture, step);
    await page.reload();
    await expect(lifecycle(page, "Deleting")).toBeVisible();
    await expect(lifecycle(page, "Not yet published")).toBeVisible();
    await expect(page.getByRole("option", { name: id, exact: true })).toHaveCount(1);
    await expect(opener(page)).toHaveCount(0);
    await expect(page.getByRole("region", { name: "Staged pack" })).toHaveCount(0);
    await expect(page.getByRole("alert")).toHaveCount(0);
  }
  expect(deletes).toBe(0);
});
