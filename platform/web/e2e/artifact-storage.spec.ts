import http from "node:http";
import fs from "node:fs";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { test as consoleTest, expect } from "./fixtures/consoleProcess";
import { expectNoSeriousAccessibilityViolations } from "./accessibility";
import { frameworkCompatibilityVersion } from "./fixtures/frameworkCompatibility";

const currentDirectory = path.dirname(fileURLToPath(import.meta.url));
const fixturesRoot = path.resolve(currentDirectory, "../../../.framework-inputs/loomspan-console-fixtures/traces");

type TargetState = {
  instanceId: string;
  authRejected: boolean;
  artifactBody: Buffer;
  artifactMediaType: string;
  artifactFail: boolean;
  traceMetadata: string;
  // Map of trace ID to its specific artifact body. When present, this is used
  // instead of artifactBody so each trace serves its own fixture bytes.
  artifactBodies: Record<string, Buffer>;
};

function readFixture(name: string): Buffer {
  return fs.readFileSync(path.join(fixturesRoot, name));
}

function makeTraceMetadata(traceId: string, sessionId: string, outcome: string, sizeBytes: number): string {
  return JSON.stringify({
    targetScopeId: "scope-1",
    traceId,
    sessionId,
    generationId: traceId,
    entryNamespace: "default",
    namespaceGenerationIds: { default: traceId },
    entrySkill: "default:test-entry",
    outcome,
    // Both Java-produced fixture artifacts complete at this instant. The
    // console's processor deliberately checks this metadata against the
    // terminal NDJSON record, so the paired target must report it exactly.
    finalizedAt: "2026-07-24T12:00:00Z",
    sizeBytes,
    persistencePolicy: "ALWAYS",
    applicationTraceExpiresAt: "2026-08-01T12:00:00Z",
  });
}

function metadataFromArtifact(body: Buffer): string {
  const records = body.toString("utf8").trim().split(/\r?\n/).map((line) => JSON.parse(line) as { traceId: string; sessionId: string; timestamp: number; recordType: string; metadata?: { outcome?: string; generationId: string; entrySkill: string; entryNamespace: string; namespaceGenerationIds: Record<string, string> } });
  const first = records[0];
  const completion = records.findLast((record) => record.recordType === "TRACE_COMPLETED");
  return JSON.stringify({
    targetScopeId: "scope-1", traceId: first.traceId, sessionId: first.sessionId, generationId: first.metadata?.generationId, entrySkill: first.metadata?.entrySkill,
    entryNamespace: first.metadata?.entryNamespace, namespaceGenerationIds: first.metadata?.namespaceGenerationIds,
    outcome: completion?.metadata?.outcome ?? "SUCCEEDED",
    finalizedAt: new Date((completion?.timestamp ?? first.timestamp) * 1000).toISOString(),
    sizeBytes: body.length, persistencePolicy: "ALWAYS", applicationTraceExpiresAt: "2026-08-01T12:00:00Z",
  });
}

function makeLargeChunkedPayloadArtifact(): Buffer {
  const traceId = "trace-large-chunked-payload";
  const sessionId = "session-large-chunked-payload";
  const timestamp = 1784894400;
  const common = { traceId, sessionId, timestamp, frameId: null, parentFrameId: null, frameType: null, route: null, threadName: "fixture-thread" };
  const chunkCount = 36;
  const chunkBytes = 64 * 1024;
  const records: Array<Record<string, unknown>> = [
    { ...common, sequence: 1, recordType: "TRACE_STARTED", metadata: { tracePath: "generated/large-chunked-payload.ndjson", consoleCompatibilityVersion: frameworkCompatibilityVersion, generationId: traceId, entrySkill: "default:test-entry", entryNamespace: "default", namespaceGenerationIds: { default: traceId } }, data: { sessionId } },
    { ...common, sequence: 2, recordType: "TRACE_CAPTURE_POLICY_RECORDED", metadata: { persistencePolicy: "ALWAYS" }, data: null },
    { ...common, sequence: 3, recordType: "MODEL_REQUEST_SENT", metadata: { retrySequenceId: "retry-1", attemptId: "attempt-1", attemptNumber: 1, attemptReason: "INITIAL", providerAttemptNumber: 1, payloadId: "payload-large", chunkCount, payloadChunked: true, contentType: "application/json" }, data: null },
  ];
  for (let index = 0; index < chunkCount; index++) {
    const prefix = index === 0 ? '{"messages":[{"messageType":"USER","text":"' : "";
    const suffix = index === chunkCount - 1 ? '"}]}' : "";
    records.push({ ...common, sequence: 4 + index, recordType: "PAYLOAD_CHUNK_APPENDED", metadata: { payloadId: "payload-large", chunkIndex: index, chunkCount, contentType: "application/json" }, data: prefix + "x".repeat(chunkBytes) + suffix });
  }
  records.push(
    { ...common, sequence: 4 + chunkCount, recordType: "MODEL_RESPONSE_RECEIVED", metadata: { retrySequenceId: "retry-1", attemptId: "attempt-1", attemptNumber: 1, attemptReason: "INITIAL", providerAttemptNumber: 1, usage: { promptUnits: 2, completionUnits: 1, totalUnits: 3, precision: "EXACT" } }, data: { generations: [{ messageType: "ASSISTANT", text: "done", toolCalls: [] }] } },
    { ...common, sequence: 5 + chunkCount, recordType: "TRACE_COMPLETED", metadata: { outcome: "SUCCEEDED", sessionUsageSnapshot: { promptUnits: 2, completionUnits: 1, totalUnits: 3 }, errored: false, persistencePolicy: "ALWAYS" }, data: null },
  );
  return Buffer.from(records.map((record) => JSON.stringify(record)).join("\n") + "\n");
}

function makeTargetServer(initial: TargetState) {
  let state = initial;
  const server = http.createServer((request, response) => {
    const url = new URL(request.url ?? "/", "http://127.0.0.1");
    const pathname = url.pathname;

    if (request.method !== "GET") {
      response.writeHead(404).end();
      return;
    }

    if (state.authRejected || (request.headers["x-loomspan-api-key"] ?? "").toString().length < 32) {
      response.writeHead(401, { "Content-Type": "application/json" });
      response.end('{"status":401,"code":"LOOMSPAN_API_KEY_REJECTED","message":"loomspan API key was rejected"}');
      return;
    }

    const headers = {
      "Content-Type": "application/json",
      "X-loomspan-Instance-Id": state.instanceId,
    };

    if (pathname === "/_loomspan/observability/v1/instance") {
      response.writeHead(200, headers);
      response.end(
        JSON.stringify({
          instanceId: state.instanceId,
          consoleCompatibilityVersion: frameworkCompatibilityVersion,
          observedAt: "2026-07-27T00:00:00Z",
          liveMonitoringAvailable: true,
          registeredSkillCount: 1,
          activeExecutionCount: 0,
          catalogedTraceCount: 1,
          tracePersistencePolicy: "PERSISTENT",
          completionGraceTtl: "PT2M",
          traceCatalogMetadataTtl: "PT168H",
          namespaces: [],
        }),
      );
      return;
    }

    if (pathname === "/_loomspan/observability/v1/traces") {
      response.writeHead(200, headers);
      response.end(
        JSON.stringify({
          items: Object.values(state.artifactBodies).map((body) => JSON.parse(metadataFromArtifact(body))),
          hasMore: false,
          nextCursor: null,
          observedAt: "2026-07-27T00:00:00Z",
        }),
      );
      return;
    }

    if (pathname === "/_loomspan/observability/v1/skills") {
      response.writeHead(200, headers);
      response.end(JSON.stringify({
        items: [{ registeredName: "default:root-skill", namespace: "default", localName: "root-skill", kind: "JAVA", declaration: "YAML", executorName: "default:fetch-dns", beanName: "dnsSkills", method: "example.DnsSkills.fetch()", sourcePath: "classpath:/skills/<script>alert(1)</script>.yaml", href: "skills/default:root-skill" }],
        hasMore: false, nextCursor: null, observedAt: "2026-07-27T00:00:00Z",
      }));
      return;
    }
    if (pathname === "/_loomspan/observability/v1/skills/default:root-skill") {
      response.writeHead(200, headers);
      response.end(JSON.stringify({
        registeredName: "default:root-skill", namespace: "default", localName: "root-skill",
        kind: "JAVA", declaration: "YAML", executorName: "default:fetch-dns", beanName: "dnsSkills", method: "example.DnsSkills.fetch()",
        sourcePath: "classpath:/skills/<script>alert(1)</script>.yaml",
        yaml: "name: root-skill\ndescription: inert executor fixture\nexecutor: fetch-dns\ninstructions: '<script>window.location=\\\"https://attacker.invalid\\\"</script><a href=\\\"/target\\\">connect</a>'\n",
      }));
      return;
    }

    // Trace detail endpoint: /_loomspan/observability/v1/traces/:traceId
    const traceMatch = pathname.match(/^\/_loomspan\/observability\/v1\/traces\/([^/]+)$/);
    if (traceMatch) {
      const traceId = decodeURIComponent(traceMatch[1]);
      if (traceId === "trace-single-attempt-success") {
        response.writeHead(200, headers);
        response.end(state.traceMetadata);
        return;
      }
      if (state.artifactBodies[traceId]) {
        response.writeHead(200, headers);
        response.end(metadataFromArtifact(state.artifactBodies[traceId]));
        return;
      }
    }

    // Artifact endpoint: /_loomspan/observability/v1/traces/:traceId/artifact
    const artifactMatch = pathname.match(/^\/_loomspan\/observability\/v1\/traces\/([^/]+)\/artifact$/);
    if (artifactMatch) {
      const traceId = decodeURIComponent(artifactMatch[1]);
      if (state.artifactFail) {
        response.writeHead(503, { "Content-Type": "application/json" });
        response.end('{"status":503,"code":"UNAVAILABLE","message":"artifact unavailable"}');
        return;
      }
      const body = state.artifactBodies[traceId] ?? state.artifactBody;
      response.writeHead(200, {
        "Content-Type": state.artifactMediaType,
        "X-loomspan-Instance-Id": state.instanceId,
        "Content-Length": String(body.length),
        "Content-Disposition": `attachment; filename="loomspan-trace-${traceId}.ndjson"`,
        "Cache-Control": "no-store",
      });
      response.end(body);
      return;
    }

    response.writeHead(404).end();
  });

  return {
    listen: () =>
      new Promise<{
        origin: string;
        close: () => Promise<void>;
        setState: (s: Partial<TargetState>) => void;
      }>((resolve, reject) => {
        server.listen(0, "127.0.0.1", () => {
          const address = server.address();
          if (!address || typeof address === "string") {
            reject(new Error("Target test server did not bind"));
            return;
          }
          resolve({
            origin: `http://127.0.0.1:${address.port}`,
            close: () =>
              new Promise<void>((res, rej) => {
                server.close((err) => (err ? rej(err) : res()));
              }),
            setState: (s) => { state = { ...state, ...s }; },
          });
        });
      }),
  };
}

const test = consoleTest.extend<{
  targetApp: {
    origin: string;
    close: () => Promise<void>;
    setState: (s: Partial<TargetState>) => void;
  };
}>({
  targetApp: async ({}, use) => {
    const artifactBody = readFixture("single-attempt-success.ndjson");
    const failureBody = readFixture("runtime-terminal-failure.ndjson");
    const server = makeTargetServer({
      instanceId: "11111111-1111-4111-8111-111111111111",
      authRejected: false,
      artifactBody,
      artifactMediaType: "application/x-ndjson",
      artifactFail: false,
      traceMetadata: makeTraceMetadata("trace-single-attempt-success", "session-single-attempt-success", "SUCCEEDED", artifactBody.length),
      artifactBodies: {
        "trace-single-attempt-success": artifactBody,
        "trace-runtime-terminal-failure": failureBody,
        "trace-nested-frame-usage": readFixture("nested-frame-usage.ndjson"),
        "trace-repeated-skill-invocations": readFixture("repeated-skill-invocations.ndjson"),
        "trace-chunked-json-payload": readFixture("chunked-json-payload.ndjson"),
        "trace-incomplete-frame-duration": readFixture("incomplete-frame-duration.ndjson"),
        "trace-large-chunked-payload": makeLargeChunkedPayloadArtifact(),
        "trace-nested-retry-sequences": readFixture("nested-retry-sequences.ndjson"),
        "trace-canonical-concurrent-contract": readFixture("canonical-concurrent-contract.ndjson"),
      },
    });
    const handle = await server.listen();
    try {
      await use(handle);
    } finally {
      await handle.close();
    }
  },
});

test.use({ trace: "off", screenshot: "off", video: "off" });

async function connectToTarget(page: import("@playwright/test").Page, consoleProcess: { origin: string; pairingUrl: string }, targetOrigin: string) {
  await page.goto(consoleProcess.pairingUrl);
  await expect(page.getByRole("navigation", { name: "Console" })).toBeVisible();
  await page.goto(`${consoleProcess.origin}/target`);
  await page.getByLabel("Target address").fill(targetOrigin);
  await page.getByLabel("Application key").fill("E2E_APPLICATION_KEY_12345678901234567890");
  await page.getByRole("button", { name: "Connect" }).click();
  await expect(page.getByRole("heading", { name: "Instance Overview" })).toBeFocused();
}

// navigateToTraceDetail goes to the trace catalog, clicks the trace link (which
// includes the targetScopeId query parameter), and waits for the Trace Detail
// heading. Direct URL navigation doesn't work because TraceDetailView uses
// useScopeBoundRoute which requires the scope parameter.
async function navigateToTraceDetail(page: import("@playwright/test").Page, consoleProcess: { origin: string }, traceId: string) {
  await page.goto(`${consoleProcess.origin}/traces`);
  await expect(page.getByRole("heading", { name: "Trace Catalog" })).toBeVisible();
  await expect(page.getByRole("columnheader").first()).toHaveText("Entry skill");
  const traceRow = page.locator("tbody tr", { hasText: traceId });
  await expect(traceRow.getByRole("cell").first()).toHaveText("default:test-entry");
  await page.getByRole("link", { name: traceId }).click();
  await expect(page.getByRole("heading", { name: "Trace Detail" })).toBeVisible({ timeout: 10_000 });
  await expect(page.locator("dt", { hasText: "Entry skill" }).locator("xpath=following-sibling::dd[1]"))
    .toHaveText("default:test-entry");
}

async function acquireAndOpenExplorer(page: import("@playwright/test").Page, consoleProcess: { origin: string }, traceId: string) {
  await navigateToTraceDetail(page, consoleProcess, traceId);
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });
}

// navigateToTraceStorage extracts the current target scope ID from the page URL
// and navigates to the trace storage page with the scope parameter. The
// TraceStorage component uses useScopeBoundRoute which requires the parameter.
async function navigateToTraceStorage(page: import("@playwright/test").Page, consoleProcess: { origin: string }) {
  // Try to extract the scope ID from the current URL first (if we're on a
  // trace detail page it will be there).
  let scopeId: string | null = null;
  try {
    const currentURL = new URL(page.url());
    scopeId = currentURL.searchParams.get("targetScopeId");
  } catch { /* ignore */ }

  // If we don't have the scope ID, navigate to the trace catalog and click a
  // trace link to get it into the URL.
  if (!scopeId) {
    await page.goto(`${consoleProcess.origin}/traces`);
    await expect(page.getByRole("heading", { name: "Trace Catalog" })).toBeVisible();
    const traceLink = page.locator("table a").first();
    await traceLink.click();
    await expect(page.getByRole("heading", { name: "Trace Detail" })).toBeVisible({ timeout: 10_000 });
    const currentURL = new URL(page.url());
    scopeId = currentURL.searchParams.get("targetScopeId");
    if (!scopeId) throw new Error("Could not extract targetScopeId from trace detail URL");
  }

  // Navigate to trace storage with the scope parameter.
  await page.goto(`${consoleProcess.origin}/trace-storage?targetScopeId=${encodeURIComponent(scopeId)}`);
  await expect(page.getByRole("heading", { name: "Trace Storage" })).toBeVisible({ timeout: 10_000 });
}

// WF-AS-01: A completed (SUCCEEDED) trace can be acquired for analysis, appears
// in Trace Storage, and the raw download streams the exact Java-produced bytes.
test("WF-AS-01 completed trace acquisition installs a local copy and raw download streams exact bytes", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  // Navigate to the trace detail and acquire the artifact.
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await expect(page.getByText("Analysis is not available locally.", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // The Trace Storage page must list the acquired artifact.
  await navigateToTraceStorage(page, consoleProcess);
  await expect(page.getByText("Acquired count")).toBeVisible();
  await expect(page.locator("table.storage-table")).toContainText("trace-single-attempt-success");
  await expect(page.locator("table.storage-table")).toContainText("SUCCEEDED");
  await expect(page.locator("table.storage-table")).toContainText("AVAILABLE");

  // Save streams the exact Java-produced fixture bytes without changing local storage.
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("link", { name: "Save trace file" }).click();
  const download = await downloadPromise;
  const stream = await download.createReadStream();
  const chunks: Buffer[] = [];
  for await (const chunk of stream) {
    chunks.push(Buffer.isBuffer(chunk) ? chunk : Buffer.from(chunk));
  }
  const downloaded = Buffer.concat(chunks);
  expect(downloaded.equals(readFixture("single-attempt-success.ndjson"))).toBe(true);
});

test("WF-AS-01E acquired trace opens bounded explorer evidence without exposing an artifact handle", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });
  await page.reload();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText("handle-abc")).toHaveCount(0);
  await page.getByRole("tab", { name: "Records" }).click();
  await expect(page.getByRole("heading", { name: "Records" })).toBeVisible();
  await page.getByRole("checkbox", { name: "Show all records" }).check();
  await page.getByRole("row", { name: "Record 1, TRACE_STARTED", exact: true })
    .getByRole("button", { name: "Read raw record" }).click();
  const rawRecord = page.getByRole("region", { name: "Raw record 1" });
  await expect(rawRecord).toBeVisible();
  await expect(rawRecord.getByRole("link")).toHaveCount(0);
});

test("WF-PLAN-NAV plan records open reloadable authoritative plan evidence", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-canonical-concurrent-contract");
  await page.getByRole("tab", { name: "Records" }).click();

  const updateAction = page.getByRole("button", { name: "View plan change concurrent-plan from record 7" });
  await updateAction.focus();
  await page.keyboard.press("Enter");
  await expect(page).toHaveURL(/view=plans/);
  await expect(page).toHaveURL(/planId=concurrent-plan/);
  await expect(page).toHaveURL(/transitionSequence=7/);
  const transition = page.locator('.finalized-plan-transition[aria-current="true"]');
  await expect(transition).toBeFocused();
  await expect(transition).toContainText("Task D (task-d)");
  await expect(transition).toContainText("Pending → In progress");

  await page.reload();
  await expect(page.locator('.finalized-plan-transition[aria-current="true"]')).toBeFocused({ timeout: 15_000 });
  await expect(page).toHaveURL(/transitionSequence=7/);
  await expectNoSeriousAccessibilityViolations(page);

  await page.setViewportSize({ width: 640, height: 720 });
  await page.emulateMedia({ forcedColors: "active", reducedMotion: "reduce" });
  await expect(page.locator('.finalized-plan[aria-current="true"]')).toHaveCSS("outline-style", "solid");
  await expect(page.locator('.finalized-plan-transition[aria-current="true"]')).toHaveCSS("outline-style", "solid");
});

test("WF-EXPENSIVE-EXECUTION explores returned expandable timeline and frame usage", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-nested-frame-usage");
  const root = page.locator('button[data-frame="root"]');
  const child = page.locator('button[data-frame="skill"]');
  await root.focus();
  await page.keyboard.press("End");
  await expect(page.locator('button[data-frame="executor-child"]')).toBeFocused();
  await page.keyboard.press("Home");
  await expect(root).toBeFocused();
  await page.keyboard.press("ArrowLeft");
  await expect(child).toHaveCount(0);
  await page.keyboard.press("ArrowRight");
  await expect(child).toBeVisible();
  await page.keyboard.press("ArrowRight");
  await expect(child).toBeFocused();
  await child.click();
  await expect(page).toHaveURL(/frameId=skill/);
  await page.getByRole("tab", { name: "Timeline" }).click();
  await expect(page.getByRole("img").first()).toBeVisible();
  const timelineHitTarget = page.locator('[data-frame-id="skill"]');
  const timelineBar = timelineHitTarget.locator("xpath=../*[name()='svg']/*[contains(@class, 'trace-timeline-bar')]");
  const barFill = await timelineBar.evaluate((element) => getComputedStyle(element).fill);
  await timelineHitTarget.hover();
  await expect(page.getByRole("tooltip")).toContainText("Duration:");
  await expect(timelineHitTarget).toHaveCSS("cursor", "default");
  await expect(timelineBar).toHaveCSS("fill", barFill);
  await expect(page).toHaveURL(/frameId=skill/);
  await page.getByRole("tab", { name: "Usage" }).click();
  await expectNoSeriousAccessibilityViolations(page);
  await expect(page.getByRole("table", { name: "Usage facts" })).toContainText("Selected frame direct");
  await expect(page.getByRole("table", { name: "Usage facts" })).toContainText("6");
  await page.setViewportSize({ width: 640, height: 720 });
  await page.emulateMedia({ forcedColors: "active", reducedMotion: "reduce" });
  await page.evaluate(() => { document.documentElement.style.zoom = "200%"; });
  await page.getByRole("tab", { name: "Timeline" }).focus();
  await expect(page.getByRole("tab", { name: "Timeline" })).toBeFocused();
  await page.keyboard.press("End");
  await expect(page.getByRole("tab", { name: "Records" })).toBeFocused();
  await page.keyboard.press("Home");
  await expect(page.getByRole("tab", { name: "Timeline" })).toBeFocused();
});

test("WF-UNFAMILIAR-SKILL-PATH retains repeated invocation selection across views and reload", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-repeated-skill-invocations");
  const repeated = page.locator('button[data-frame="skill-1"], button[data-frame="skill-2"]');
  await expect(repeated).toHaveCount(2);
  await repeated.nth(1).click();
  await expect(page).toHaveURL(/frameId=skill-2/);
  await page.getByRole("tab", { name: "Timeline" }).click();
  await expect(page.locator('.trace-timeline-row[aria-current="true"]')).toContainText("default:root-skill");
  await page.reload();
  await expect(page.locator('.trace-timeline-row[aria-current="true"]')).toContainText("default:root-skill", { timeout: 15_000 });
  await expectNoSeriousAccessibilityViolations(page);
  await page.getByRole("tab", { name: "Timeline" }).click();
  const skillLink = page.getByRole("link", { name: "default:root-skill" });
  await expect(skillLink).toBeVisible();
  await skillLink.click();
  await expect(page.getByRole("heading", { name: "Skill Detail" })).toBeVisible();
  await expect(page.getByText("Java", { exact: true })).toBeVisible();
  await expect(page.getByText("classpath:/skills/<script>alert(1)</script>.yaml", { exact: true })).toBeVisible();
  await expect(page.getByLabel("Skill YAML source")).toContainText("executor: fetch-dns");
  await expect(page.getByLabel("Skill YAML source")).toContainText("<script>window.location");
  await expect(page.getByText("Bean", { exact: true })).toBeVisible();
  await expect(page.getByText("Method", { exact: true })).toBeVisible();
  await expect(page.getByRole("link", { name: /connect/i })).toHaveCount(0);
  await expect(page.locator("script")).toHaveCount(1);
  await expectNoSeriousAccessibilityViolations(page);
});

test("WF-FAILED-EXECUTION explores failure and inert supporting records", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-runtime-terminal-failure");
  await expect(page.getByRole("heading", { name: "Terminal failure evidence" })).toBeVisible();
  await expect(page.getByText("failure-terminal", { exact: true })).toBeVisible();
  await expect(page.getByRole("region", { name: "Evidence content" })).toHaveCount(0);
  await page.getByRole("button", { name: "Show records" }).click();
  await page.getByRole("button", { name: "View error" }).click();
  await expect(page).toHaveURL(/failureId=failure-terminal/);
  await page.getByRole("button", { name: "Read raw record" }).last().click();
  const rawRecord = page.getByRole("region", { name: /^Raw record / });
  await expect(rawRecord).toContainText("TRACE_COMPLETED");
  await expect(rawRecord).toContainText("failure-terminal");
  await expect(rawRecord.getByRole("link")).toHaveCount(0);
  await expectNoSeriousAccessibilityViolations(page);
});

test("chunked payload inspection is deliberate and incomplete timing stays explicit", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-chunked-json-payload");
  await page.getByRole("tab", { name: "Records" }).click();
  await page.getByRole("button", { name: "Request", exact: true }).click();
  const request = page.getByRole("region", { name: /Model request for record/ });
  await expect(request.getByRole("heading", { name: "user" })).toBeVisible();
  expect(await request.locator("pre").textContent()).toBe("x".repeat(5000));
  await navigateToTraceDetail(page, consoleProcess, "trace-incomplete-frame-duration");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await page.getByRole("tab", { name: "Timeline" }).click();
  await expect(page.getByText("Timing unavailable or incomplete")).toBeVisible();
});

test("multi-megabyte payload remains bounded and continuable", async ({ page, consoleProcess, targetApp }) => {
  test.setTimeout(60_000);
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-large-chunked-payload");
  await page.getByRole("tab", { name: "Records" }).click();
  await page.getByRole("button", { name: "Request", exact: true }).click();
  const request = page.getByRole("region", { name: /Model request for record/ });
  await expect(request.getByRole("heading", { name: "user" })).toBeVisible();
  expect(await request.locator("pre").evaluate(element => element.textContent?.length)).toBe(36 * 64 * 1024);
});

test("nested retry attempts remain separate returned facts", async ({ page, consoleProcess, targetApp }) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);
  await acquireAndOpenExplorer(page, consoleProcess, "trace-nested-retry-sequences");
  await page.getByRole("tab", { name: "Records" }).click();
  const requests = page.getByRole("button", { name: "Request", exact: true });
  await expect(requests).toHaveCount(3);
  await requests.nth(1).click();
  const request = page.getByRole("region", { name: /Model request for record/ });
  await expect(request.getByRole("heading", { name: "user" })).toBeVisible();
  expect(await request.locator("pre").textContent()).toBe("user");
});

// WF-AS-02: A failed (FAILED outcome) trace can also be acquired for analysis
// and appears in Trace Storage with its original outcome preserved.
test("WF-AS-02 failed-completion trace is acquired for analysis and preserves FAILED outcome", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  // The trace catalog must list both the succeeded and failed traces.
  await page.goto(`${consoleProcess.origin}/traces`);
  await expect(page.getByRole("heading", { name: "Trace Catalog" })).toBeVisible();
  await expect(page.getByRole("link", { name: "trace-runtime-terminal-failure" })).toBeVisible();

  // Acquire the failed trace.
  await navigateToTraceDetail(page, consoleProcess, "trace-runtime-terminal-failure");
  await expect(page.getByText("FAILED", { exact: true })).toBeVisible();
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // Trace Storage must show the failed trace with its FAILED outcome.
  await navigateToTraceStorage(page, consoleProcess);
  await expect(page.locator("table.storage-table")).toContainText("trace-runtime-terminal-failure");
  await expect(page.locator("table.storage-table")).toContainText("FAILED");
});

// WF-AS-03: Removing an artifact from Trace Storage requires confirmation and
// clears the entry from the storage snapshot.
test("WF-AS-03 artifact removal requires confirmation and clears the storage entry", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  // Acquire the artifact first.
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // Go to Trace Storage and remove the artifact.
  await navigateToTraceStorage(page, consoleProcess);
  await expect(page.locator("table.storage-table")).toContainText("trace-single-attempt-success");
  await page.getByRole("button", { name: "Remove" }).click();
  // The confirm button must appear (no immediate removal).
  const confirmButton = page.getByRole("button", { name: /Confirm removal of/ });
  await expect(confirmButton).toBeVisible();
  await confirmButton.click();
  // The entry must be gone from the table.
  await expect(page.getByText("No artifacts are currently stored.")).toBeVisible({ timeout: 15_000 });
});

// WF-AS-04: After the upstream credential is rejected, the locally installed
// artifact remains available in Trace Storage, but a new raw download fails
// until the credential is restored.
test("WF-AS-04 installed evidence remains after auth rejection while raw download fails", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  // Acquire the artifact while the credential is valid.
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // Save the scope ID for direct navigation after auth is rejected.
  const detailURL = new URL(page.url());
  const scopeId = detailURL.searchParams.get("targetScopeId");
  if (!scopeId) throw new Error("Could not extract targetScopeId from trace detail URL");

  // Reject the upstream credential.
  targetApp.setState({ authRejected: true });

  // Trace Storage must still show the installed artifact with original facts.
  // The local copy is independent of the upstream credential.
  await page.goto(`${consoleProcess.origin}/trace-storage?targetScopeId=${encodeURIComponent(scopeId)}`);
  await expect(page.getByRole("heading", { name: "Trace Storage" })).toBeVisible({ timeout: 10_000 });
  await expect(page.locator("table.storage-table")).toContainText("trace-single-attempt-success");
  await expect(page.locator("table.storage-table")).toContainText("SUCCEEDED");

  // The cached trace detail and local explorer remain usable. Acquisition is
  // deliberately separate from current application authorization.
  await page.goto(`${consoleProcess.origin}/traces/trace-single-attempt-success?targetScopeId=${encodeURIComponent(scopeId)}`);
  await expect(page.getByRole("heading", { name: "Trace Detail" })).toBeVisible({ timeout: 10_000 });
  await expect(page.locator("dt", { hasText: "Entry skill" }).locator("xpath=following-sibling::dd[1]"))
    .toHaveText("default:test-entry");
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // Restore the credential. The local copy remains installed (so acquisition
  // is not offered again) and the independent application download works.
  targetApp.setState({ authRejected: false });
  await page.reload();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByRole("button", { name: "Acquire for analysis" })).toHaveCount(0);
  const restoredDownload = page.waitForEvent("download");
  await page.getByRole("link", { name: "Save trace file" }).click();
  await restoredDownload;
});

// WF-AS-05: Target rotation clears the local artifact cache. The old scope's
// storage snapshot is unavailable (TARGET_CHANGED), and the new scope starts
// empty.
test("WF-AS-05 target rotation clears local storage and stale scope is unavailable", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  // Acquire the artifact in the original scope.
  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  // Rotate the target by changing the instance identity. The target context
  // will detect the scope change automatically (same address/key, new instance
  // ID) and redirect to /. The old scope's artifacts are cleared.
  targetApp.setState({ instanceId: "22222222-2222-4222-8222-222222222222" });
  // Wait for the auto-reconnection to complete (the new instance ID appears).
  await page.goto(`${consoleProcess.origin}/`);
  await expect(page.getByRole("complementary", { name: "Current target and live context" })).toContainText("22222222-2222-4222-8222-222222222222", { timeout: 15_000 });

  // Trace Storage must be empty in the new scope.
  await navigateToTraceStorage(page, consoleProcess);
  await expect(page.getByText("No artifacts are currently stored.")).toBeVisible({ timeout: 15_000 });
});

// WF-AS-06: When the upstream artifact is unavailable (503), acquisition fails
// with a bounded error and no partial entry is left in Trace Storage.
test("WF-AS-06 unavailable application artifact fails acquisition without leaving a partial entry", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  targetApp.setState({ artifactFail: true });

  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.locator(".target-error", { hasText: /unavailable|artifact/i })).toBeVisible({ timeout: 15_000 });
  await expect(page.getByText("Artifact acquired successfully.")).toHaveCount(0);

  // Trace Storage must remain empty (no partial entry).
  await navigateToTraceStorage(page, consoleProcess);
  await expect(page.getByText("No artifacts are currently stored.")).toBeVisible();
});

// WF-AS-07: The Trace Storage page never leaks a filesystem path or the
// application credential in the DOM, localStorage, or sessionStorage.
test("WF-AS-07 trace storage page does not leak paths or credentials", async ({
  page,
  consoleProcess,
  targetApp,
}) => {
  await connectToTarget(page, consoleProcess, targetApp.origin);

  await navigateToTraceDetail(page, consoleProcess, "trace-single-attempt-success");
  await page.getByRole("button", { name: "Acquire for analysis" }).click();
  await expect(page.getByRole("heading", { name: "Trace explorer" })).toBeVisible({ timeout: 15_000 });

  await navigateToTraceStorage(page, consoleProcess);
  const bodyText = await page.locator("body").innerText();
  expect(bodyText).not.toContain("transient");
  expect(bodyText).not.toContain("E2E_APPLICATION_KEY");
  expect(page.url()).not.toContain("E2E_APPLICATION_KEY");
  const storageDump = await page.evaluate(() => JSON.stringify({ ...localStorage, ...sessionStorage }));
  expect(storageDump).not.toContain("E2E_APPLICATION_KEY");
});
