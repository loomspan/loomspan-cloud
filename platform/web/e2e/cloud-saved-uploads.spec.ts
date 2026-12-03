import fs from "node:fs";
import { createHash } from "node:crypto";
import { fileURLToPath } from "node:url";
import type { Page } from "@playwright/test";
import { expect, test as base } from "./fixtures/consoleProcess";

function analysisFixture(name: string) {
  const file = new URL("../../browser-fixtures/trace-analysis/" + name + ".json", import.meta.url);
  return JSON.parse(fs.readFileSync(fileURLToPath(file), "utf8"));
}

const summary = analysisFixture("summary");
const frames = analysisFixture("frames");
const records = analysisFixture("records");

const portableTrace = fileURLToPath(new URL(
  "../../../.framework-inputs/loomspan-console-fixtures/traces/single-attempt-success.ndjson", import.meta.url,
));
const original = fs.readFileSync(portableTrace);
const replacement = Buffer.from(original.toString().replaceAll("\n", "\r\n"));
const traceId = "trace-single-attempt-success";
const uploadID = (id: string) => createHash("sha256").update(id).digest("hex");
const originalUploadId = uploadID(traceId);
const version = JSON.parse(original.toString().split("\n", 1)[0]).metadata.consoleCompatibilityVersion as string;
const ndjson = "application/x-ndjson";
const basePath = "/api/cloud/v1/applications";
const managerDestination = "/applications/managed/trace-storage";
const ownerDestination = "/applications/warehouse/trace-storage";

type AppRole = "Owner" | "Manager" | "Caller";
type SaveFault = "quota" | "quota-unavailable" | "lost";
type CloudFixture = {
  origin: string;
  apps: Map<string, AppRole>;
  bytes: Map<string, Buffer>;
  saves: { namespace: string; query: Record<string, string>; bytes: Buffer }[];
  analysis: string[];
  reads: string[];
  lostProbeCount: number;
  offline: boolean;
  fault?: SaveFault;
  mismatch: boolean;
};

const test = base.extend<{ cloud: CloudFixture }>({
  cloud: async ({ context, page, consoleProcess }, use) => {
    const origin = consoleProcess.origin;
    const issuer = origin + "/fixture-auth";
    const trustedToken = "browser-saved-upload-fixture-token";
    const state: CloudFixture = {
      origin, offline: false, lostProbeCount: 0, mismatch: false,
      apps: new Map([["warehouse", "Owner"], ["managed", "Manager"], ["caller", "Caller"]]),
      bytes: new Map(), saves: [], analysis: [], reads: [],
    };
    await context.addInitScript(({ origin, issuer, token }) => {
      if (window.location.origin !== origin) return;
      Object.defineProperty(window, "showSaveFilePicker", { configurable: true, value: undefined });
      const key = "loomspan-cloud-session:" + issuer;
      if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify({
        access_token: token, token_type: "bearer", refresh_token: "fixture-refresh",
        expires_at: Math.floor(Date.now() / 1000) + 3600, expires_in: 3600,
        user: { id: "local-user", app_metadata: {}, user_metadata: {} },
      }));
    }, { origin, issuer, token: trustedToken });
    await context.route((url) => url.origin !== origin, (route) => route.abort());
    await context.route(origin + "/api/**", async (route) => {
      const request = route.request();
      const method = request.method();
      const url = new URL(request.url());
      if (url.pathname === "/api/browser/profile") {
        if (state.offline && request.frame().page() === page) {
          state.lostProbeCount++;
          await route.abort("internetdisconnected");
        } else {
          await route.fulfill({ json: { profile: "cloud", issuer, publishableKey: "sb_publishable_test", companionNameUrl: issuer + "/name" } });
        }
        return;
      }
      expect(request.headers().authorization).toBe("Bearer " + trustedToken);
      if (url.pathname === "/api/cloud/v1/browser/session") {
        await route.fulfill({ json: { email: "member@example.test" } });
        return;
      }
      if (url.pathname === basePath) {
        await route.fulfill({ json: { applications: [...state.apps].map(([namespace, role]) => ({
          applicationId: namespace, namespace, role, documentationUrl: origin + basePath + "/" + namespace + "/openapi.json",
        })) } });
        return;
      }
      const [namespace, resource, id, variant, operation] = url.pathname.slice(basePath.length + 1).split("/");
      if (resource === "openapi.json") {
        await route.fulfill({ json: { openapi: "3.1.0", paths: {}, info: { description: "Documentation for " + namespace } } });
        return;
      }
      expect(resource).toBe("uploads");
      const role = state.apps.get(namespace);
      if (role !== "Owner" && role !== "Manager") {
        await route.fulfill({ status: role ? 403 : 404, json: { message: role ? "Application access denied." : "Application not found." } });
        return;
      }
      const bytes = state.bytes.get(namespace);
      const storedTraceId: string = bytes ? JSON.parse(bytes.toString().split("\n", 1)[0]).traceId : traceId;
      const entry = { namespace, traceId: storedTraceId, uploadId: uploadID(storedTraceId),
        sizeBytes: bytes?.length ?? 0, confirmedAt: "2026-12-03T00:00:00Z" };
      const inspection = {
        ...entry, source: "SAVED_UPLOAD",
        metadata: { traceId: storedTraceId, entryNamespace: "default", entrySkill: "default:test-entry", outcome: "SUCCEEDED" },
      };
      if (!id && method === "POST") {
        expect(request.headers()["content-type"]).toBe(ndjson);
        const uploaded = request.postDataBuffer()!;
        const query = Object.fromEntries(url.searchParams);
        if (query.mode === "preview") {
          expect(query).toEqual({ mode: "preview" });
          if (uploaded.equals(Buffer.from("invalid trace\n"))) {
            await route.fulfill({ status: 422, json: { code: "INVALID_ARTIFACT", message: "The trace header is invalid." } });
            return;
          }
          await route.fulfill({ json: { traceId, uploadId: originalUploadId, recordedNamespace: "default", proposedDestination: namespace,
            permittedDestinations: [...state.apps].filter(([, role]) => role === "Owner" || role === "Manager").map(([name]) => name),
          } });
          return;
        }
        expect(query).toMatchObject({ mode: "save", destination: namespace, uploadId: originalUploadId, recordedNamespace: "default" });
        expect(query).not.toHaveProperty("traceId");
        expect(uploaded.equals(original) || uploaded.equals(replacement)).toBeTruthy();
        state.saves.push({ namespace, query, bytes: uploaded });
        if (state.fault === "quota" && (!bytes || query.overwrite === "true")) {
          await route.fulfill({ status: 409, json: { code: "manual_upload_quota_exceeded", message: "The manual upload quota would be exceeded.",
            currentUsageBytes: bytes?.length ?? 0, effectiveLimitBytes: original.length, excessBytes: 11 } });
          return;
        }
        if (state.fault === "quota-unavailable") {
          await route.fulfill({ status: 503, json: { code: "LOCAL_STORAGE_UNAVAILABLE", message: "The application's manual upload quota is unavailable." } });
          return;
        }
        if (bytes && query.overwrite !== "true") {
          await route.fulfill({ status: 409, json: { code: "ARTIFACT_ALREADY_EXISTS", message: "This trace already exists." } });
          return;
        }
        state.bytes.set(namespace, uploaded);
        if (state.fault === "lost") {
          state.offline = true;
          await route.abort("internetdisconnected");
        } else {
          await route.fulfill({ json: { ...inspection, sizeBytes: uploaded.length } });
        }
        return;
      }
      if (!id) {
        expect(method).toBe("GET");
        state.reads.push(namespace + "/list");
        await route.fulfill({ json: { uploads: bytes ? [entry] : null } });
        return;
      }
      if (!bytes) {
        await route.fulfill({ status: 404, json: { code: "NOT_FOUND", message: "Saved upload not found." } });
        return;
      }
      expect(id).toBe(entry.uploadId);
      if (variant === "raw") {
        expect(method).toBe("GET");
        expect(url.search).toBe("");
        await route.fulfill({ body: bytes, headers: { "Content-Type": ndjson, "Content-Disposition": 'attachment; filename="trace.ndjson"' } });
      } else if (variant === "analysis") {
        expect(method).toBe("POST");
        expect(request.postDataJSON()).toMatchObject({ source: "SAVED_UPLOAD" });
        expect(request.postDataJSON()).not.toHaveProperty("traceId");
        state.analysis.push(namespace + "/" + operation);
        const payload = operation === "summary" ? { ...summary, traceId: storedTraceId, entryNamespace: "default", outcome: "SUCCEEDED" }
          : operation === "frames" ? frames
          : operation === "records" ? records
          : { items: [], hasMore: false, nextCursor: null };
        await route.fulfill({ json: { ...payload, source: "SAVED_UPLOAD", targetScopeId: undefined } });
      } else if (method === "DELETE") {
        state.bytes.delete(namespace);
        await route.fulfill({ status: 204 });
      } else {
        expect(method).toBe("GET");
        state.reads.push(namespace + "/inspect");
        if (state.mismatch) {
          await route.fulfill({ status: 409, json: { code: "INCOMPATIBLE_ARTIFACT", message: "The trace is incompatible.",
            details: { expectedCompatibilityVersion: version, observedCompatibilityVersion: "9.9.9", rawDownloadAvailable: true },
          } });
        } else {
          await route.fulfill({ json: inspection });
        }
      }
    });
    await use(state);
  },
});

async function confirmDestination(page: Page, destination: string, bytes = original) {
  await page.getByLabel("Trace file to save").setInputFiles({ name: "trace.ndjson", mimeType: ndjson, buffer: bytes });
  await expect(page.getByLabel("Confirm saved upload")).toContainText("Recorded namespace default");
  await page.getByRole("combobox", { name: "Destination", exact: true }).selectOption(destination);
}

async function originalDownload(page: Page) {
  const pending = page.waitForEvent("download");
  await page.getByRole("button", { name: "Download original" }).click();
  return fs.readFileSync((await (await pending).path())!);
}

test("scopes Cloud import, navigation, overwrite, bytes and direct authorization to the selected application", async ({ page, context, cloud }) => {
  await page.goto(cloud.origin + "/applications");
  await page.getByRole("combobox", { name: /^Application/ }).selectOption("managed");
  await page.getByRole("link", { name: "Trace Storage" }).click();
  await expect(page).toHaveURL(cloud.origin + managerDestination);
  await expect(page.getByText("No saved uploads in managed.")).toBeVisible();
  await confirmDestination(page, "warehouse");
  expect(cloud.saves).toHaveLength(0);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page).toHaveURL(cloud.origin + ownerDestination);
  const row = page.getByRole("row", { name: new RegExp(traceId) });
  await expect(row).toContainText(String(original.length));
  expect(await originalDownload(page)).toEqual(original);
  expect(cloud.saves[0].bytes).toEqual(original);
  expect(cloud.bytes.has("managed")).toBe(false);

  await confirmDestination(page, "warehouse", replacement);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Overwrite the existing uploaded trace?" })).toBeVisible();
  await page.getByRole("button", { name: "Cancel", exact: true }).click();
  expect(cloud.saves).toHaveLength(2);
  await expect(row).toContainText(String(original.length));
  expect(await originalDownload(page)).toEqual(original);

  await confirmDestination(page, "warehouse", replacement);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("button", { name: "Overwrite", exact: true }).click();
  await expect(row).toContainText(String(replacement.length));
  expect(cloud.saves.at(-1)?.query.overwrite).toBe("true");
  expect(await originalDownload(page)).toEqual(replacement);
  await row.getByRole("link", { name: "Open" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
  await page.getByRole("tab", { name: "Records" }).click();
  await expect(page.getByRole("row", { name: /MODEL_RESPONSE_RECEIVED/ })).toBeVisible();
  expect(cloud.analysis).toContain("warehouse/records");
  await page.getByRole("link", { name: "Back to Trace Storage" }).click();

  const sibling = await context.newPage();
  await sibling.goto(cloud.origin + managerDestination);
  await expect(sibling.getByRole("combobox", { name: /^Application/ })).toHaveValue("managed");
  await expect(page.getByRole("combobox", { name: /^Application/ })).toHaveValue("warehouse");
  for (const [namespace, diagnostic] of [["caller", "Application access denied."], ["hidden", "Application not found."]]) {
    await sibling.goto(cloud.origin + "/applications/" + namespace + "/trace-storage/" + originalUploadId);
    await expect(sibling.getByRole("alert")).toContainText(diagnostic);
    await expect(sibling.getByRole("button", { name: "Download original" })).toHaveCount(0);
    await expect(sibling.getByRole("button", { name: "Delete" })).toHaveCount(0);
    await expect(sibling.getByRole("link", { name: "Trace Storage", exact: true })).toHaveCount(0);
    await expect(sibling.getByRole("heading", { name: "Trace explorer" })).toHaveCount(0);
  }

  await row.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  cloud.bytes.set("warehouse", original);
  await page.goto(cloud.origin + ownerDestination + "/" + originalUploadId);
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
  cloud.apps.set("warehouse", "Caller");
  await page.evaluate(() => dispatchEvent(new Event("online")));
  await expect(page.getByRole("alert")).toContainText("Application access denied.");
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Download original" })).toHaveCount(0);
});

test("presents parser and quota diagnostics and keeps mismatch raw and delete actions independent", async ({ page, cloud }) => {
  await page.goto(cloud.origin + ownerDestination);
  await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  await page.getByLabel("Trace file to save").setInputFiles({ name: "invalid.ndjson", mimeType: ndjson, buffer: Buffer.from("invalid trace\n") });
  await expect(page.getByRole("alert")).toContainText("The trace header is invalid.");
  cloud.fault = "quota";
  await confirmDestination(page, "warehouse");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Current usage 0 bytes. Effective limit " + original.length + " bytes. Excess 11 bytes.");
  await expect(page.getByRole("heading", { name: "Overwrite the existing uploaded trace?" })).toHaveCount(0);
  cloud.fault = "quota-unavailable";
  await confirmDestination(page, "warehouse");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("manual upload quota is unavailable");
  await expect(page.getByText("Disconnected", { exact: true })).toHaveCount(0);
  cloud.bytes.set("warehouse", original);
  cloud.fault = "quota";
  await page.reload();
  await expect(page.getByRole("row", { name: new RegExp(traceId) })).toContainText(String(original.length));
  await confirmDestination(page, "warehouse", replacement);
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await page.getByRole("button", { name: "Overwrite", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Current usage " + original.length + " bytes.");
  expect(await originalDownload(page)).toEqual(original);

  const mismatch = Buffer.from(original.toString().replace('"consoleCompatibilityVersion":"' + version + '"', '"consoleCompatibilityVersion":"9.9.9"'));
  cloud.bytes.set("warehouse", mismatch);
  cloud.mismatch = true;
  await page.goto(cloud.origin + ownerDestination + "/" + originalUploadId);
  await expect(page.getByRole("alert")).toContainText("Expected version " + version);
  await expect(page.getByRole("alert")).toContainText("Recorded version 9.9.9.");
  expect(await originalDownload(page)).toEqual(mismatch);
  await page.getByRole("button", { name: "Delete", exact: true }).click();
  await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
});

test("reconciles a lost Cloud save and reloads the current detail selection", async ({ page, context, cloud }) => {
  const sibling = await context.newPage();
  await sibling.goto(cloud.origin + managerDestination);
  await expect(sibling.getByText("No saved uploads in managed.")).toBeVisible();
  await page.goto(cloud.origin + ownerDestination);
  await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  cloud.fault = "lost";
  await confirmDestination(page, "warehouse");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
  await expect.poll(() => cloud.lostProbeCount).toBeGreaterThan(0);
  cloud.offline = false;
  await expect(page.getByRole("row", { name: new RegExp(traceId) })).toBeVisible();
  expect(cloud.saves).toHaveLength(1);
  await expect(sibling.getByRole("combobox", { name: /^Application/ })).toHaveValue("managed");

  await page.getByRole("link", { name: "Open", exact: true }).click();
  await page.getByRole("tab", { name: "Records" }).click();
  await expect(page.getByRole("row", { name: /MODEL_RESPONSE_RECEIVED/ })).toBeVisible();
  const before = cloud.analysis.filter((name) => name === "warehouse/records").length;
  const at = page.url();
  cloud.offline = true;
  await page.evaluate(() => dispatchEvent(new Event("online")));
  await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
  cloud.offline = false;
  await expect(page.getByRole("row", { name: /MODEL_RESPONSE_RECEIVED/ })).toBeVisible();
  expect(cloud.analysis.filter((name) => name === "warehouse/records")).toHaveLength(before + 1);
  expect(page.url()).toBe(at);
  expect(cloud.saves).toHaveLength(1);
});

test("reports a rejected alternate destination without closing the authorized collection", async ({ page, cloud }) => {
  cloud.bytes.set("managed", original);
  await page.goto(cloud.origin + managerDestination);
  const row = page.getByRole("row", { name: new RegExp(traceId) });
  await expect(row).toBeVisible();
  await confirmDestination(page, "warehouse", replacement);
  cloud.apps.set("warehouse", "Caller");
  await page.getByRole("button", { name: "Save", exact: true }).click();
  await expect(page.getByRole("alert")).toContainText("Application access denied.");
  await expect(row).toBeVisible();
  expect(await originalDownload(page)).toEqual(original);
  expect(cloud.bytes.has("warehouse")).toBe(false);
});

test("withholds the current collection when a download is denied after a focus refresh", async ({ page, cloud }) => {
  cloud.bytes.set("managed", original);
  await page.goto(cloud.origin + managerDestination);
  const row = page.getByRole("row", { name: new RegExp(traceId) });
  await expect(row).toBeVisible();
  let resumeDownload = () => {};
  const pendingDownload = new Promise<void>((resolve) => { resumeDownload = resolve; });
  await page.route("**/uploads/*/raw", async (route) => {
    await pendingDownload;
    await route.fallback();
  });
  const requested = page.waitForRequest("**/uploads/*/raw");
  try {
    await row.getByRole("button", { name: "Download original" }).click();
    await requested;
    const [discovery, uploads] = await Promise.all([
      page.waitForResponse(cloud.origin + basePath),
      page.waitForResponse(cloud.origin + basePath + "/managed/uploads"),
      page.evaluate(() => dispatchEvent(new Event("focus"))),
    ]);
    expect((await discovery.json()).applications).toContainEqual(expect.objectContaining({ applicationId: "managed", role: "Manager" }));
    expect((await uploads.json()).uploads).toHaveLength(1);
    cloud.apps.set("managed", "Caller");
  } finally {
    resumeDownload();
  }
  await expect(page.getByRole("alert")).toHaveText("Application access denied.");
  await expect(row).toHaveCount(0);
  await expect(page.getByRole("button", { name: "Import Trace File" })).toHaveCount(0);
});

test("uses the opaque ID for Cloud item actions when the recorded ID is a dot segment", async ({ page, cloud }) => {
  const ids = [".", ".."];
  const deletes: string[] = [];
  page.on("request", (request) => {
    if (request.method() === "DELETE") deletes.push(new URL(request.url()).pathname);
  });
  for (const id of ids) {
    const bytes = Buffer.from(original.toString().replaceAll(traceId, id));
    cloud.bytes.set("warehouse", bytes);
    await page.goto(cloud.origin + ownerDestination);
    const row = page.getByRole("row").filter({ has: page.getByRole("cell", { name: id, exact: true }) });
    await row.getByRole("link", { name: "Open", exact: true }).click();
    await expect(page).toHaveURL(cloud.origin + ownerDestination + "/" + uploadID(id));
    await page.getByRole("tab", { name: "Records" }).click();
    await expect(page.getByRole("row", { name: /MODEL_RESPONSE_RECEIVED/ })).toBeVisible();
    expect(await originalDownload(page)).toEqual(bytes);
    await page.getByRole("button", { name: "Delete", exact: true }).click();
    await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  }
  expect(deletes).toEqual(ids.map((id) => basePath + "/warehouse/uploads/" + uploadID(id)));
});
