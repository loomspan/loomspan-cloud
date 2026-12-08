import fs from "node:fs";
import http from "node:http";
import path from "node:path";
import { createHash } from "node:crypto";
import { spawn } from "node:child_process";
import { once } from "node:events";
import { fileURLToPath } from "node:url";
import type { Locator, Page, TestInfo } from "@playwright/test";
import { expect, test, type ConsoleProcess } from "./fixtures/consoleProcess";

const portableTrace = fileURLToPath(new URL(
  "../../../.framework-inputs/loomspan-console-fixtures/traces/single-attempt-success.ndjson", import.meta.url,
));
const traceId = "trace-single-attempt-success";
const original = fs.readFileSync(portableTrace);
const version = JSON.parse(original.toString().split("\n", 1)[0]).metadata.consoleCompatibilityVersion as string;
const replacement = Buffer.from(original.toString().replaceAll("\n", "\r\n"));
const uploads = "/api/console/v1/uploads";

function fixtureFile(testInfo: TestInfo, name: string, bytes: Buffer) {
  const source = testInfo.outputPath(name);
  fs.mkdirSync(path.dirname(source), { recursive: true });
  fs.writeFileSync(source, bytes);
  return source;
}

async function target(number: number, namespaces = ["default", "warehouse"]) {
  const key = "SAVED_UPLOAD_FIXTURE_APPLICATION_KEY_NUMBER_" + number;
  const instanceId = "11111111-1111-4111-8111-11111111111" + number;
  const requests: { method?: string; path: string; authenticated: boolean }[] = [];
  const server = http.createServer((request, response) => {
    const pathname = new URL(request.url ?? "/", "http://127.0.0.1").pathname;
    const authenticated = request.headers["x-loomspan-api-key"] === key;
    requests.push({ method: request.method, path: pathname, authenticated });
    if (!authenticated) {
      response.writeHead(401, { "Content-Type": "application/json" }).end(JSON.stringify({
        status: 401, code: "LOOMSPAN_API_KEY_REJECTED", message: "Loomspan API key was rejected.",
      }));
      return;
    }
    if (request.method !== "GET" || pathname !== "/_loomspan/observability/v1/instance") {
      response.writeHead(404).end();
      return;
    }
    response.writeHead(200, { "Content-Type": "application/json", "X-loomspan-Instance-Id": instanceId }).end(JSON.stringify({
      instanceId, consoleCompatibilityVersion: version, observedAt: "2026-12-03T00:00:00Z", liveMonitoringAvailable: false,
      registeredSkillCount: 0, activeExecutionCount: 0, catalogedTraceCount: 0,
      tracePersistencePolicy: "PERSISTENT", completionGraceTtl: "PT2M", traceCatalogMetadataTtl: "PT168H",
      namespaces: namespaces.map((namespace) => ({ namespace, generationId: "generation", publicationVersion: null,
        tracePersistencePolicy: "ALWAYS", missionTimeout: "5s", priorGenerationsDrained: true })),
    }));
  });
  await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
  const address = server.address();
  if (!address || typeof address === "string") throw new Error("Target fixture did not bind.");
  let closed: Promise<void> | undefined;
  return {
    key, origin: "http://127.0.0.1:" + address.port, instanceId, requests,
    close: () => closed ??= new Promise<void>((resolve, reject) => {
      server.close((error) => error ? reject(error) : resolve());
    }),
  };
}

async function pair(page: Page, fixture: ConsoleProcess) {
  await page.goto(fixture.pairingUrl);
  await expect(page.getByRole("navigation", { name: "Console" })).toBeVisible();
}

async function connect(page: Page, fixture: ConsoleProcess, application: Awaited<ReturnType<typeof target>>, replace = false) {
  await page.goto(fixture.origin + "/target");
  if (replace) await page.getByRole("button", { name: "Change target" }).click();
  await page.getByLabel("Target address").fill(application.origin);
  await page.getByLabel("Application key").fill(application.key);
  await page.getByRole("button", { name: replace ? "Replace target" : "Connect", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Instance Overview" })).toBeVisible();
  await expect.poll(() => application.requests).toContainEqual({
    method: "GET", path: "/_loomspan/observability/v1/instance", authenticated: true,
  });
  await expect(page.getByLabel("Current target and live context")).toContainText(application.instanceId);
  await expect(page.getByRole("region", { name: "Installed namespaces table" })).toBeVisible();
  await page.getByRole("link", { name: "Trace Storage" }).click();
}

async function preview(page: Page, source: string, destination: string) {
  const picker = page.getByLabel("Trace file to save");
  await expect(page.getByRole("button", { name: "Import Trace File" })).toBeEnabled();
  await picker.setInputFiles(source);
  await expect(page.getByRole("heading", { name: "Confirm destination" })).toBeVisible();
  await expect(page.getByLabel("Confirm saved upload")).toContainText("Recorded namespace default");
  await page.getByRole("combobox", { name: "Destination", exact: true }).selectOption(destination);
}

function row(page: Page, id = traceId) {
  return page.getByRole("table", { name: "Saved uploads" }).getByRole("row")
    .filter({ has: page.getByRole("cell", { name: id, exact: true }) });
}

async function downloaded(page: Page, scope: Page | Locator = page) {
  const download = page.waitForEvent("download");
  await scope.getByRole("link", { name: "Download original", exact: true }).click();
  return fs.readFileSync((await (await download).path())!);
}

function storedPath(fixture: ConsoleProcess, namespace: string, id: string) {
  return path.join(fixture.profileDirectory, "manual-uploads", "ns-" + namespace, uploadID(id) + ".ndjson");
}

const uploadID = (id: string) => createHash("sha256").update(id).digest("hex");

test.use({ trace: "off", screenshot: "off", video: "off" });

test("opens a local file, then saves it only after destination confirmation", async ({ page, context, browser, consoleProcess }, testInfo) => {
  const source = fixtureFile(testInfo, "original.ndjson", original);
  const newer = fixtureFile(testInfo, "replacement.ndjson", replacement);
  const first = await target(1);
  const second = await target(2);
  try {
    await pair(page, consoleProcess);
    await page.goto(consoleProcess.origin + "/trace-storage");
    await page.getByLabel("Trace files", { exact: true }).setInputFiles(source);
    await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
    const empty = await page.evaluate(async (url) => (await fetch(url, {
      method: "POST", headers: { "Content-Type": "application/json" }, body: "{}",
    })).json(), uploads + "/namespaces");
    expect(empty.namespaces ?? []).toEqual([]);
    await connect(page, consoleProcess, first);
    await expect(page.getByText("No saved uploads in default.")).toBeVisible();
    const writes: URL[] = [];
    page.on("request", (request) => {
      const url = new URL(request.url());
      if (url.pathname.startsWith(uploads) && url.searchParams.get("mode") === "save") writes.push(url);
    });
    await preview(page, source, "warehouse");
    expect(writes).toHaveLength(0);
    await expect(page.getByText("No saved uploads in default.")).toBeVisible();
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(row(page)).toContainText(String(original.length));
    await expect(page).toHaveURL(/namespace=warehouse$/);
    expect(writes[0].pathname).toBe(uploads + "/warehouse/import");
    expect(Object.fromEntries(writes[0].searchParams)).toEqual({ mode: "save", destination: "warehouse", uploadId: uploadID(traceId), recordedNamespace: "default" });

    await preview(page, newer, "warehouse");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Overwrite the existing uploaded trace?" })).toBeVisible();
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    expect(writes).toHaveLength(2);
    expect(await downloaded(page)).toEqual(original);
    await expect(row(page)).toContainText(String(original.length));

    await preview(page, newer, "warehouse");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await page.getByRole("button", { name: "Overwrite", exact: true }).click();
    await expect(row(page)).toContainText(String(replacement.length));
    expect(writes.at(-1)?.searchParams.get("overwrite")).toBe("true");
    expect(await downloaded(page)).toEqual(replacement);

    const sibling = await context.newPage();
    await sibling.goto(consoleProcess.origin + "/trace-storage?namespace=default");
    await expect(sibling.getByLabel("Saved upload namespace")).toHaveValue("default");
    await expect(page.getByLabel("Saved upload namespace")).toHaveValue("warehouse");
    await expect(page.getByRole("link", { name: "Management" })).toHaveCount(0);
    await sibling.goto(consoleProcess.origin + "/applications/warehouse/trace-storage");
    await expect(sibling.getByRole("heading", { name: "This Console route does not exist" })).toBeVisible();

    const unpaired = await browser.newPage();
    await unpaired.goto(consoleProcess.origin + "/trace-storage/warehouse/" + uploadID(traceId));
    await expect(unpaired.getByRole("heading", { name: "Pair this browser" })).toBeVisible();
    await expect(unpaired.getByRole("heading", { name: "Saved upload" })).toHaveCount(0);
    await unpaired.close();

    await first.close();
    await consoleProcess.restart();
    await pair(page, consoleProcess);
    await page.goto(consoleProcess.origin + "/trace-storage");
    await expect(page.getByLabel("Saved upload namespace")).toHaveValue("warehouse");
    await row(page).getByRole("link", { name: "Open", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
    await expect(page.getByText("Recorded namespace")).toBeVisible();
    await page.getByRole("tab", { name: "Records" }).click();
    await expect(page.getByRole("row", { name: /MODEL_REQUEST_SENT/ })).toBeVisible();
    expect(await downloaded(page)).toEqual(replacement);
    await page.getByRole("link", { name: "Back to Trace Storage" }).click();
    await expect(page).toHaveURL(/namespace=warehouse$/);

    await connect(page, consoleProcess, second);
    await page.getByLabel("Saved upload namespace").selectOption("warehouse");
    await expect(row(page)).toContainText(String(replacement.length));
    await preview(page, source, "warehouse");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Overwrite the existing uploaded trace?" })).toBeVisible();
    await page.getByRole("button", { name: "Cancel", exact: true }).click();
    expect(fs.readFileSync(source)).toEqual(original);
    expect(fs.readFileSync(newer)).toEqual(replacement);
  } finally {
    await first.close();
    await second.close();
  }
});

test("rejects a confirmed save when the target goes offline and keeps the saved copy available", async ({ page, consoleProcess }, testInfo) => {
  const application = await target(1);
  const source = fixtureFile(testInfo, "original.ndjson", original);
  const newer = fixtureFile(testInfo, "replacement.ndjson", replacement);
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    await preview(page, source, "warehouse");
    const save = page.getByRole("button", { name: "Save", exact: true });
    await save.click();
    await expect(row(page)).toContainText(String(original.length));
    await preview(page, newer, "warehouse");

    // Lose the target after the user confirms, before the Console handles the real request.
    const confirmedSave = (url: URL) => url.pathname === uploads + "/warehouse/import" && url.searchParams.get("mode") === "save";
    await page.route(confirmedSave, async (route) => {
      await application.close();
      await route.continue();
    }, { times: 1 });
    const [response] = await Promise.all([page.waitForResponse((response) => confirmedSave(new URL(response.url()))), save.click()]);
    expect(response.status()).toBe(503);
    expect(await response.json()).toMatchObject({ error: { code: "TARGET_UNAVAILABLE" } });
    await expect(page.getByText("Disconnected", { exact: true })).toHaveCount(0);
    expect(await downloaded(page)).toEqual(original);
    await row(page).getByRole("button", { name: "Delete", exact: true }).click();
    await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  } finally {
    await application.close();
  }
});

async function bulk(page: Page, confirm: boolean) {
  await page.getByRole("button", { name: "Delete all locally saved uploads", exact: true }).click();
  await expect(page.getByText("Delete all locally saved uploads across every namespace?", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: confirm ? "Delete all" : "Cancel", exact: true }).click();
}

async function windowsDeleteLock(filename: string) {
  const child = spawn("powershell.exe", ["-NoProfile", "-NonInteractive", "-Command",
    "$file = [IO.File]::Open($env:LOOMSPAN_TEST_UPLOAD_LOCK_PATH, 'Open', 'Read', 'ReadWrite');" +
    " if (!$file) { exit 1 }; try { [Console]::WriteLine('ready'); [Console]::ReadLine() | Out-Null } finally { $file.Dispose() }",
  ], { env: { ...process.env, LOOMSPAN_TEST_UPLOAD_LOCK_PATH: filename }, stdio: ["pipe", "pipe", "pipe"], windowsHide: true });
  const closed = once(child, "close");
  try {
    await Promise.race([
      once(child.stdout, "data").then(([data]) => {
        if (String(data).trim() !== "ready") throw new Error("Deletion lock did not become ready.");
      }),
      closed.then(() => { throw new Error("Deletion lock process exited before it was ready."); }),
    ]);
  } catch (error) {
    child.kill();
    await closed.catch(() => {});
    throw error;
  }
  return async () => {
    child.stdin.end("\n");
    await closed;
  };
}

for (const failure of [false, true]) {
  test(failure ? "reports a failed middle deletion and retries the survivor" : "cancels then deletes all saved copies offline", async ({ page, consoleProcess }, testInfo) => {
    const application = await target(1, ["default", "warehouse"]);
    const fixtureInputs = (failure ? ["default", "warehouse", "warehouse"] : ["default", "warehouse"]).map((namespace, index) => {
      const id = traceId + "-bulk-" + index;
      const bytes = Buffer.from(original.toString().replaceAll(traceId, id));
      return { namespace, id, bytes, source: fixtureFile(testInfo, id + ".ndjson", bytes) };
    });
    const count = fixtureInputs.length;
    try {
      await pair(page, consoleProcess);
      await connect(page, consoleProcess, application);
      for (const entry of fixtureInputs) {
        await preview(page, entry.source, entry.namespace);
        await page.getByRole("button", { name: "Save", exact: true }).click();
        await expect(row(page, entry.id)).toBeVisible();
      }
      await page.getByLabel("Trace files", { exact: true }).setInputFiles(portableTrace);
      await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
      await application.close();
      await page.goto(consoleProcess.origin + "/trace-storage?namespace=warehouse");
      let requests = 0;
      page.on("request", (request) => { if (request.url().endsWith("/uploads/delete-all")) requests++; });
      await bulk(page, false);
      expect(requests).toBe(0);
      for (const entry of fixtureInputs) expect(fs.readFileSync(storedPath(consoleProcess, entry.namespace, entry.id))).toEqual(entry.bytes);

      const ordered = fixtureInputs.map((entry) => ({ ...entry, stored: storedPath(consoleProcess, entry.namespace, entry.id) }))
        .sort((a, b) => a.stored < b.stored ? -1 : 1);
      const survivor = ordered[1];
      let release: (() => Promise<void>) | undefined;
      if (failure && process.platform === "win32") {
        release = await windowsDeleteLock(survivor.stored);
      } else if (failure) {
        const removed = ordered.filter((entry) => entry !== survivor);
        await page.route("**/uploads/delete-all", async (route) => {
          // Portable browser coverage of a partial scan error, backed by the Go removal fault test.
          for (const entry of removed) fs.unlinkSync(entry.stored);
          await route.fulfill({ status: 503, json: {
            deletedCount: 2, failedCount: 1, error: { code: "LOCAL_STORAGE_UNAVAILABLE", message: "Scan incomplete." },
          } });
        }, { times: 1 });
      }
      try {
        await bulk(page, true);
        await expect(page.getByText("Deleted " + (failure ? 2 : count) + ". Failed " + Number(failure) + ".")).toBeVisible();
        expect(requests).toBe(1);
        for (const entry of ordered) {
          const remains = failure && entry === survivor;
          expect(fs.existsSync(entry.stored)).toBe(remains);
          if (!remains) await expect(row(page, entry.id)).toHaveCount(0);
        }
        if (failure) {
          await expect(row(page, survivor.id)).toBeVisible();
          expect(await downloaded(page, row(page, survivor.id))).toEqual(survivor.bytes);
        }
      } finally {
        await release?.();
      }
      if (failure) {
        await bulk(page, true);
        await expect(page.getByText("Deleted 1. Failed 0.")).toBeVisible();
        expect(requests).toBe(2);
      }
      await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
      await expect(page.getByText(traceId, { exact: true })).toBeVisible();
      for (const entry of fixtureInputs) expect(fs.readFileSync(entry.source)).toEqual(entry.bytes);
      expect(fs.readFileSync(portableTrace)).toEqual(original);
    } finally {
      await application.close();
    }
  });
}

test("keeps the original actions available for a stored version mismatch", async ({ page, consoleProcess }, testInfo) => {
  const application = await target(1);
  const source = fixtureFile(testInfo, "same-version.ndjson", original);
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    await preview(page, source, "warehouse");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(row(page)).toBeVisible();
    await application.close();
    await consoleProcess.stop();
    const mismatch = Buffer.from(original.toString().replace('"consoleCompatibilityVersion":"' + version + '"', '"consoleCompatibilityVersion":"9.9.9"'));
    fs.writeFileSync(storedPath(consoleProcess, "warehouse", traceId), mismatch);
    await consoleProcess.restart();
    await pair(page, consoleProcess);
    await page.goto(consoleProcess.origin + "/trace-storage?namespace=warehouse");
    await expect(row(page)).toContainText(String(mismatch.length));
    await row(page).getByRole("link", { name: "Open", exact: true }).click();
    await expect(page.getByRole("alert")).toContainText("Recorded version 9.9.9.");
    await expect(page.getByRole("alert")).toContainText("Expected version " + version);
    expect(await downloaded(page)).toEqual(mismatch);
    await page.getByRole("button", { name: "Delete", exact: true }).click();
    await expect(page.getByText("No saved uploads in warehouse.")).toBeVisible();
  } finally {
    await application.close();
  }
});

test("opens the exact saved trace when its ID contains a literal percent escape", async ({ page, consoleProcess }, testInfo) => {
  const application = await target(1);
  const ids = ["saved/trace", "saved%2Ftrace"];
  const bytesFor = (id: string) => Buffer.from(original.toString().replaceAll(traceId, id));
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    for (const [index, id] of ids.entries()) {
      const file = fixtureFile(testInfo, "opaque-" + index + ".ndjson", bytesFor(id));
      await preview(page, file, "default");
      await page.getByRole("button", { name: "Save", exact: true }).click();
      await expect(row(page, id)).toBeVisible();
    }
    const id = ids[1];
    await row(page, id).getByRole("link", { name: "Open", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
    expect(await downloaded(page)).toEqual(bytesFor(id));
    await page.reload();
    await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
    await page.getByRole("button", { name: "Delete", exact: true }).click();
    await expect(row(page, id)).toHaveCount(0);
    await expect(row(page, ids[0])).toBeVisible();
    expect(await downloaded(page, row(page, ids[0]))).toEqual(bytesFor(ids[0]));
  } finally {
    await application.close();
  }
});

test("saves and opens a trace with a recorded ID larger than the request limits", async ({ page, consoleProcess }, testInfo) => {
  const application = await target(1);
  const id = "<".repeat(8193);
  const bytes = Buffer.from(original.toString().replaceAll(traceId, id));
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    await preview(page, fixtureFile(testInfo, "long-id.ndjson", bytes), "default");
    const save = page.waitForResponse((response) => response.url().includes("/import?mode=save"));
    await page.getByRole("button", { name: "Save", exact: true }).click();
    expect((await save).status()).toBe(200);
    const summary = page.waitForResponse((response) => response.url().endsWith("/uploads/default/" + uploadID(id) + "/analysis/summary"));
    await page.getByRole("table", { name: "Saved uploads" }).getByRole("link", { name: "Open", exact: true }).click();
    expect((await summary).status()).toBe(200);
    await page.getByRole("tab", { name: "Records" }).click();
    await expect(page.getByRole("row", { name: /MODEL_REQUEST_SENT/ })).toBeVisible();
  } finally {
    await application.close();
  }
});

test("uses the opaque ID to open, download and delete a trace with a dot-only recorded ID", async ({ page, consoleProcess }, testInfo) => {
  const application = await target(1);
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    for (const [index, id] of [".", ".."].entries()) {
      const bytes = Buffer.from(original.toString().replaceAll(traceId, id));
      await preview(page, fixtureFile(testInfo, "dot-id-" + index + ".ndjson", bytes), "default");
      await page.getByRole("button", { name: "Save", exact: true }).click();
      const selected = row(page, id);
      await expect(selected).toBeVisible();
      expect(fs.readFileSync(storedPath(consoleProcess, "default", id))).toEqual(bytes);
      await selected.getByRole("link", { name: "Open", exact: true }).click();
      await expect(page).toHaveURL(consoleProcess.origin + "/trace-storage/default/" + uploadID(id));
      await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible();
      expect(await downloaded(page)).toEqual(bytes);
      await page.getByRole("button", { name: "Delete", exact: true }).click();
      await expect(page.getByText("No saved uploads in default.")).toBeVisible();
      expect(fs.existsSync(storedPath(consoleProcess, "default", id))).toBe(false);
    }
  } finally {
    await application.close();
  }
});

test("keeps Trace Storage open when a pending target connection completes", async ({ page, consoleProcess }) => {
  const application = await target(1);
  let allowConnect!: () => void;
  const pending = new Promise<void>((resolve) => { allowConnect = resolve; });
  try {
    await pair(page, consoleProcess);
    await page.goto(consoleProcess.origin + "/target");
    await page.route("**/api/console/v1/target/connect", async (route) => {
      await pending;
      await route.continue();
    });
    await page.getByLabel("Target address").fill(application.origin);
    await page.getByLabel("Application key").fill(application.key);
    const connecting = page.waitForRequest("**/api/console/v1/target/connect");
    await page.getByRole("button", { name: "Connect", exact: true }).click();
    await connecting;
    await page.getByRole("link", { name: "Trace Storage" }).click();
    await expect(page.getByRole("heading", { name: "Saved uploads" })).toBeVisible();

    allowConnect();
    await expect(page.getByLabel("Current target and live context")).toContainText(application.instanceId);
    await expect(page).toHaveURL(consoleProcess.origin + "/trace-storage?namespace=default");
    await expect(page.getByText("No saved uploads in default.")).toBeVisible();
  } finally {
    allowConnect();
    await application.close();
  }
});

test("keeps the initial saved namespace when the target changes during a browser disconnect", async ({ page, context, consoleProcess }) => {
  const first = await target(1, ["default"]);
  const second = await target(2, ["warehouse"]);
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, first);
    const picker = page.getByLabel("Saved upload namespace");
    await expect(picker).toHaveValue("default");

    let disconnected = true;
    await page.route("**/api/browser/profile", (route) => disconnected ? route.abort("internetdisconnected") : route.continue());
    await page.evaluate(() => dispatchEvent(new Event("online")));
    await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();

    const sibling = await context.newPage();
    await connect(sibling, consoleProcess, second, true);
    await expect(sibling.getByLabel("Saved upload namespace")).toHaveValue("warehouse");
    disconnected = false;

    await expect(picker).toHaveValue("default");
    await expect(page.getByText("No saved uploads in default.")).toBeVisible();
    await expect(page.getByRole("button", { name: "Import Trace File" })).toBeEnabled();
    await expect(sibling.getByLabel("Saved upload namespace")).toHaveValue("warehouse");
  } finally {
    await first.close();
    await second.close();
  }
});

test("reconciles a saved upload after a lost reply without replaying the write", async ({ page, context, consoleProcess }, testInfo) => {
  const application = await target(1);
  const source = fixtureFile(testInfo, "recovered.ndjson", original);
  try {
    await pair(page, consoleProcess);
    await connect(page, consoleProcess, application);
    await page.getByLabel("Saved upload namespace").selectOption("warehouse");
    const sibling = await context.newPage();
    await sibling.goto(consoleProcess.origin + "/trace-storage?namespace=default");
    await expect(sibling.getByLabel("Saved upload namespace")).toHaveValue("default");
    let offline = false;
    let write = 0;
    let detailReads = 0;
    let lostProbes = 0;
    let recoveryBootstraps = 0;
    await page.route("**/api/console/v1/bootstrap", async (route) => {
      recoveryBootstraps++;
      if (recoveryBootstraps === 1) {
        const bootstrapped = await route.fetch();
        expect(bootstrapped.ok()).toBeTruthy();
        await bootstrapped.dispose();
        await route.abort("internetdisconnected");
      } else await route.continue();
    });
    await page.route("**/api/browser/profile", async (route) => {
      if (offline) { lostProbes++; await route.abort("internetdisconnected"); }
      else await route.continue();
    });
    await page.route("**/uploads/**", async (route) => {
      const url = new URL(route.request().url());
      if (url.searchParams.get("mode") === "save") {
        write++;
        const committed = await route.fetch();
        expect(committed.ok()).toBeTruthy();
        await committed.dispose();
        offline = true;
        await route.abort("internetdisconnected");
      } else {
        if (url.pathname.endsWith("/inspect")) detailReads++;
        await route.continue();
      }
    });
    await preview(page, source, "warehouse");
    await page.getByRole("button", { name: "Save", exact: true }).click();
    await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
    await expect.poll(() => lostProbes).toBeGreaterThan(0);
    offline = false;
    await expect(row(page)).toBeVisible();
    expect(recoveryBootstraps).toBeGreaterThanOrEqual(2);
    expect(write).toBe(1);
    await expect(sibling.getByLabel("Saved upload namespace")).toHaveValue("default");

    await row(page).getByRole("link", { name: "Open", exact: true }).click();
    await page.getByRole("tab", { name: "Records" }).click();
    await expect(page.getByRole("row", { name: /MODEL_REQUEST_SENT/ })).toBeVisible();
    const before = detailReads;
    const at = page.url();
    offline = true;
    await page.evaluate(() => dispatchEvent(new Event("online")));
    await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
    offline = false;
    await expect(page.getByRole("row", { name: /MODEL_REQUEST_SENT/ })).toBeVisible();
    expect(detailReads).toBeGreaterThan(before);
    expect(page.url()).toBe(at);
    expect(write).toBe(1);

    // An unavailable browser session restores the ordinary pairing barrier after the profile recovers.
    await page.route("**/api/console/v1/bootstrap", (route) => route.fulfill({ status: 401,
      json: { error: { code: "SESSION_REQUIRED", message: "Pairing is required." } },
    }));
    offline = true;
    await page.evaluate(() => dispatchEvent(new Event("online")));
    await expect(page.getByText("Disconnected", { exact: true })).toBeVisible();
    offline = false;
    await expect(page.getByRole("heading", { name: "Pair this browser" })).toBeVisible();
    await expect(page.getByRole("heading", { name: "Saved upload" })).toHaveCount(0);
    await expect(page).toHaveURL(at);
    expect(write).toBe(1);
  } finally {
    await application.close();
  }
});
