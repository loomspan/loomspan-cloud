import fs from "node:fs";
import { expect, test, type BrowserContext } from "@playwright/test";

type CloudFixture = { origin: string; issuer: string };
type ConsentFixture = CloudFixture & { ownerToken: string; handle: string; companion: string; callback: string };
type RunFixture = CloudFixture & {
  application: string; privateApplication: string; version: string; selectedRoot: string; selectedTrace: string;
  viewRoot: string; callerToken: string; managerToken: string;
};

const path = process.env.LOOMSPAN_BROWSER_PHASE_FOUR_FIXTURE;

async function signIn(context: BrowserContext, fixture: CloudFixture, token: string) {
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

test("approves the named local MCP companion", async ({ context, page }) => {
  test.skip(!path, "requires the local signed Go fixture");
  const fixture: ConsentFixture = JSON.parse(fs.readFileSync(path!, "utf8"));
  await signIn(context, fixture, fixture.ownerToken);
  const issuerOrigin = new URL(fixture.issuer).origin;
  const pendingName = issuerOrigin + "/rest/v1/rpc/loomspan_pending_companion_name";
  const authorization = fixture.issuer + "/oauth/authorizations/" + fixture.handle;
  const issuerPaths = [pendingName, authorization, authorization + "/consent"];
  const requests: string[] = [];
  await context.route((url) => url.origin === issuerOrigin, async (route) => {
    const request = route.request();
    const headers = {
      "access-control-allow-origin": fixture.origin,
      "access-control-allow-methods": "GET, POST, OPTIONS",
      "access-control-allow-headers": "apikey, authorization, content-type, x-client-info, x-supabase-api-version",
    };
    const endpoint = issuerPaths.indexOf(request.url());
    expect(endpoint).toBeGreaterThanOrEqual(0);
    if (request.method() === "OPTIONS") {
      await route.fulfill({ status: 204, headers });
      return;
    }
    requests.push(new URL(request.url()).pathname);
    const signedOwner = request.headers().authorization === "Bearer " + fixture.ownerToken;
    if (endpoint === 0) {
      expect(request.method()).toBe("POST");
      expect(request.headers().authorization === undefined).toBe(true);
      expect(request.headers().apikey === "sb_publishable_fixture").toBe(true);
      expect(request.postDataJSON()).toEqual({ requested_authorization_id: fixture.handle });
      await route.fulfill({ headers, json: [{ client_name: fixture.companion }] });
    } else if (endpoint === 1) {
      expect(request.method()).toBe("GET");
      expect(signedOwner).toBe(true);
      await route.fulfill({ headers, json: { authorization_id: fixture.handle, client: { name: fixture.companion } } });
    } else {
      expect(request.method()).toBe("POST");
      expect(signedOwner).toBe(true);
      expect(request.postDataJSON()).toEqual({ action: "approve" });
      await route.fulfill({ headers, json: { redirect_url: fixture.callback } });
    }
  });
  await page.goto(fixture.origin + "/oauth/consent?authorization_id=" + fixture.handle);
  await expect(page.getByText(/Signed in as /)).toBeVisible();
  await expect(page.getByRole("heading", { name: "Connect " + fixture.companion })).toBeVisible();
  expect(requests).toEqual([new URL(pendingName).pathname]);
  const actualCallback = page.waitForResponse((response) => response.url() === fixture.callback);
  await page.getByRole("button", { name: "Connect " + fixture.companion }).click();
  expect((await actualCallback).status()).toBe(204);
  expect(requests).toEqual([pendingName, ...issuerPaths].map((url) => new URL(url).pathname));
});

test("opens the signed Caller and Manager workspace", async ({ browser, context, page }) => {
  test.skip(!path, "requires the local signed Go fixture");
  const fixture: RunFixture = JSON.parse(fs.readFileSync(path!, "utf8"));
  const workspace = fixture.origin + "/applications";
  const application = workspace + "/" + fixture.application;
  await signIn(context, fixture, fixture.callerToken);
  await page.goto(workspace);
  const picker = page.getByRole("combobox", { name: /^Application\b/ });
  await picker.selectOption(fixture.application);
  await expect(picker.locator("option")).toHaveText(["Select an application", fixture.application]);
  await expect(picker.locator(`option[value="${fixture.privateApplication}"]`)).toHaveCount(0);
  await expect(page).toHaveURL(application + "/documentation");
  await expect(page.getByRole("heading", { name: "echo", exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Raw OpenAPI" }).click();
  const doc = page.getByLabel("OpenAPI document");
  await expect(doc).toContainText(fixture.version);
  await expect(doc).toContainText('"echo"');
  for (const name of ["Management", "Active Executions", "Run History", "Trace Storage", "Quota"]) {
    await expect(page.getByRole("link", { name, exact: true })).toHaveCount(0);
  }
  for (const suffix of ["/runs/" + fixture.viewRoot, "/active-executions"]) {
    await page.goto(application + suffix);
    await expect(page.getByRole("alert")).toContainText("You do not have permission");
  }

  const manager = await browser.newContext();
  try {
    await signIn(manager, fixture, fixture.managerToken);
    const runs = await manager.newPage();
    await runs.goto(application + "/documentation");
    await expect(runs.getByRole("heading", { name: "echo", exact: true })).toBeVisible();
    await expect(runs.getByText(fixture.version, { exact: true })).toBeVisible();
    await runs.getByRole("link", { name: "Run History", exact: true }).click();
    await runs.getByRole("textbox", { name: "Root session ID" }).fill(fixture.selectedRoot);
    await runs.getByRole("button", { name: "Open run" }).click();
    await expect(runs).toHaveURL(application + "/runs/" + fixture.selectedRoot);
    await expect(runs.getByText(fixture.selectedTrace, { exact: true })).toBeVisible();
    await expect(runs.getByRole("tab", { name: "Timeline" })).toBeVisible();
    await runs.getByRole("tab", { name: "Records" }).click();
    await expect(runs.getByText("TRACE_COMPLETED", { exact: false }).first()).toBeVisible();
  } finally {
    await manager.close();
  }
});
