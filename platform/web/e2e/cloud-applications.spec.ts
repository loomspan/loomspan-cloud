import { expect, test } from "./fixtures/consoleProcess";

test("keeps Cloud tabs independent and reconnects without replaying an interrupted upload", async ({
  context, page, consoleProcess,
}) => {
  const origin = consoleProcess.origin;
  const issuer = origin + "/fixture-auth";
  const cloud = "/api/cloud/v1";
  const applications = cloud + "/applications";
  const ownedPath = applications + "/owned";
  const sharedPath = applications + "/shared";
  const management = "/applications/owned/management";
  const documentation = "/applications/shared/documentation";
  const trustedToken = "browser-fixture-token";
  const original = Buffer.from("504b0506000000000000000000000000000000000000", "hex");
  const discovery = {
    applications: [
      { applicationId: "owned", namespace: "owned", role: "Owner", documentationUrl: origin + ownedPath + "/openapi.json" },
      { applicationId: "shared", namespace: "shared", role: "Caller", documentationUrl: origin + sharedPath + "/openapi.json" },
    ],
  };
  let currentStagedRevision: string | undefined;
  let lost = false;
  let installed = false;
  let failedPublicProbes = 0;
  let privateProbes = 0;
  let packReads = 0;
  const writes: string[] = [];

  await context.addInitScript(({ storageOrigin, issuerURL, accessToken }) => {
    if (window.location.origin !== storageOrigin) return;
    const key = "loomspan-cloud-session:" + issuerURL;
    if (!localStorage.getItem(key)) {
      localStorage.setItem(key, JSON.stringify({
        access_token: accessToken,
        token_type: "bearer",
        refresh_token: "fixture-refresh",
        expires_at: Math.floor(Date.now() / 1000) + 3600,
        expires_in: 3600,
        user: { id: "local-user", app_metadata: {}, user_metadata: {} },
      }));
    }
  }, { storageOrigin: origin, issuerURL: issuer, accessToken: trustedToken });

  await context.route((url) => url.origin !== origin, (route) => route.abort());
  await context.route(origin + "/readyz", async (route) => {
    privateProbes += 1;
    await route.fulfill({ status: 404 });
  });
  await context.route(origin + "/api/**", async (route) => {
    const request = route.request();
    const { pathname, search } = new URL(request.url());
    const firstTab = request.frame().page() === page;
    if (firstTab && lost && !installed && pathname === "/api/browser/profile") {
      failedPublicProbes += 1;
      await route.abort("internetdisconnected");
      return;
    }
    if (pathname === "/api/browser/profile") {
      await route.fulfill({ json: {
        profile: "cloud",
        issuer,
        publishableKey: "sb_publishable_test",
        companionNameUrl: origin + "/fixture-auth/name",
      } });
      return;
    }
    expect(request.headers().authorization).toBe("Bearer " + trustedToken);

    if (request.method() === "POST") {
      writes.push(pathname);
      expect(pathname).toBe(ownedPath + "/staging");
      expect(request.headers()["content-type"]).toBe("application/zip");
      expect(request.postDataBuffer()).toEqual(original);
      currentStagedRevision = "saved-after-lost-reply";
      lost = true;
      await route.abort("internetdisconnected");
      return;
    }

    if (pathname === cloud + "/browser/session") {
      await route.fulfill({ json: { email: "member@example.test" } });
    } else if (pathname === applications) {
      await route.fulfill({ json: discovery });
    } else if (pathname === ownedPath + "/status") {
      await route.fulfill({ json: {
        state: "Active",
        servingStatus: "serving",
        latestOperation: { operation: "publish", requestId: "request-B", targetVersion: "version-B", status: "outcome_unknown",
          message: "The publication may have been applied." },
        lastConfirmation: { operation: "publish", confirmedAt: "2026-11-30T00:30:00Z" }, restoreFailure: null,
      } });
    } else if (pathname === ownedPath + "/packs") {
      expect(search).toBe("?includeValidation=true");
      packReads += 1;
      await route.fulfill({ json: {
        staged: currentStagedRevision ? [{
          stagedRevisionId: currentStagedRevision, current: true, stagedBy: "member@example.test", stagedAt: "2026-11-30T00:40:00Z",
          validation: null,
        }] : [],
        published: [],
      } });
    } else if (pathname === ownedPath + "/openapi.json" || pathname === sharedPath + "/openapi.json") {
      await route.fulfill({ json: {
        openapi: "3.1.0", info: { description: "Catalog for " + (pathname === ownedPath + "/openapi.json" ? "owned" : "shared") },
        paths: { "/invoke": {} }, "x-loomspan-publication-version": "serving-v1",
      } });
    } else {
      throw new Error("Unexpected fixture request " + request.method() + " " + pathname);
    }
  });

  const second = await context.newPage();
  await Promise.all([page.goto(origin + "/"), second.goto(origin + "/applications")]);
  await page.getByRole("combobox", { name: /^Application\b/ }).selectOption("owned");
  await second.getByRole("combobox", { name: /^Application\b/ }).selectOption("shared");
  await expect(second).toHaveURL(origin + documentation);
  await expect(second.getByLabel("OpenAPI document")).toContainText("Catalog for shared");
  await expect(second.getByRole("link", { name: "Management" })).toHaveCount(0);

  await page.getByRole("link", { name: "Management" }).click();
  await expect(page).toHaveURL(origin + management);
  await expect(page.getByText("No pack staged.")).toBeVisible();
  await expect(page.getByText("Serving", { exact: true })).toBeVisible();
  await expect(page.getByText("Target version")).toBeVisible();
  await expect(page.getByText("version-B")).toBeVisible();
  await expect(page.getByText("Outcome unknown")).toBeVisible();
  await expect(page.getByText("The publication may have been applied.")).toBeVisible();

  const direct = await context.newPage();
  await direct.goto(origin + documentation);
  await expect(direct.getByLabel("OpenAPI document")).toContainText("Catalog for shared");
  await direct.close();
  await expect(page.getByRole("combobox", { name: /^Application\b/ })).toHaveValue("owned");

  await page.getByLabel("Pack ZIP").setInputFiles({ name: "skills.zip", mimeType: "application/zip", buffer: original });
  await page.getByRole("button", { name: "Upload ZIP" }).click();
  await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
  await expect(page.getByRole("button", { name: "Upload ZIP" })).toBeDisabled();
  await expect.poll(() => failedPublicProbes).toBeGreaterThan(0);
  const readsBeforeRecovery = packReads;
  installed = true;
  await expect(page.getByText("saved-after-lost-reply")).toBeVisible();
  await expect(page.getByText("Disconnected", { exact: true })).toHaveCount(0);
  await expect(page).toHaveURL(origin + management);
  await expect(page.getByRole("combobox", { name: /^Application\b/ })).toHaveValue("owned");
  expect(packReads).toBeGreaterThan(readsBeforeRecovery);
  expect(writes).toEqual([ownedPath + "/staging"]);
  expect(privateProbes).toBe(0);
  await expect(second).toHaveURL(origin + documentation);
  await expect(second.getByRole("combobox", { name: /^Application\b/ })).toHaveValue("shared");
});
