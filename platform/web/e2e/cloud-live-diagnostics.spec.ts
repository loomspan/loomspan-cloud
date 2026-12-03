import fs from "node:fs";
import http, { type ServerResponse } from "node:http";
import { fileURLToPath } from "node:url";
import { test as consoleTest, expect } from "./fixtures/consoleProcess";

const stamp = "2026-07-25T11:59:59Z";
const token = "cloud-live-diagnostics-test";
const appRoute = "/api/cloud/v1/applications";
const activeRoute = (app: string) => "/applications/" + app + "/active-executions";
const rawExecution = fs.readFileSync(fileURLToPath(new URL("../../../.framework-inputs/loomspan-console-fixtures/application-rest/active-execution-detail.json", import.meta.url)), "utf8");

type Relay = { tab: string; app: string; afterCursor: string; response: ServerResponse };
type ViewerFixture = {
  origin: string;
  relays: Relay[];
  recent: string[];
  activeReads: string[];
  unexpected: string[];
  revoked: boolean;
  heldDetail?: ServerResponse;
  detailClosed: boolean;
};

function event(response: ServerResponse, name: string, data: unknown) {
  response.write("event: " + name + "\ndata: " + JSON.stringify(data) + "\n\n");
}

function activity(relay: Relay, cursor: string, summary: string) {
  event(relay.response, "loomspan.activity", {
    instanceId: relay.app + "-window", cursor, sessionId: "session-a1", traceId: "trace-session-a1",
    timestamp: stamp, kind: "FRAME_OPENED", summary, details: {},
  });
}

function execution(app: string, session: string) {
  return {
    ...JSON.parse(rawExecution.replaceAll("default", app).replaceAll("session-1", session).replaceAll("trace-1", "trace-" + session)),
    targetScopeId: app + "-window",
  };
}

function json(response: ServerResponse, body: unknown, status = 200) {
  response.writeHead(status, { "Content-Type": "application/json", "Cache-Control": "no-store" }).end(JSON.stringify(body));
}

const test = consoleTest.extend<{ fixture: ViewerFixture }>({
  fixture: async ({ consoleProcess, context }, use) => {
    const fixture: ViewerFixture = {
      origin: "", relays: [], recent: [], activeReads: [], unexpected: [], revoked: false, detailClosed: false,
    };
    const server = http.createServer(async (request, response) => {
      try {
        const url = new URL(request.url ?? "/", fixture.origin);
        if (url.pathname === "/api/browser/profile") {
          return json(response, { profile: "cloud", issuer: fixture.origin + "/fixture-auth", publishableKey: "sb_publishable_fixture", companionNameUrl: fixture.origin + "/fixture-auth/name" });
        }
        if (!url.pathname.startsWith("/api/")) {
          const upstream = await fetch(consoleProcess.origin + url.pathname + url.search);
          const headers = Object.fromEntries(upstream.headers);
          delete headers["content-length"];
          delete headers["content-encoding"];
          response.writeHead(upstream.status, headers).end(new Uint8Array(await upstream.arrayBuffer()));
          return;
        }
        if (!url.pathname.startsWith("/api/cloud/v1/") || request.headers.authorization !== "Bearer " + token) {
          fixture.unexpected.push(url.pathname);
          return json(response, { message: "Unauthorized test route." }, 401);
        }
        if (url.pathname === "/api/cloud/v1/browser/session") {
          return json(response, { email: "manager@example.test" });
        }
        if (url.pathname === appRoute) {
          const apps = [["sales", "Manager"], ["support", "Owner"], ["caller", "Caller"]];
          return json(response, { applications: apps.map(([applicationId, role]) => ({
            applicationId, namespace: applicationId, role, documentationUrl: fixture.origin + appRoute + "/" + applicationId + "/openapi.json",
          })) });
        }
        const [app, resource, operation, session] = url.pathname.slice(appRoute.length + 1).split("/");
        if (resource === "openapi.json") {
          return json(response, { openapi: "3.1.0", info: { description: "Document for " + app }, paths: {} });
        }
        if (resource !== "diagnostics") {
          fixture.unexpected.push(url.pathname);
          return json(response, { message: "Unexpected test route." }, 404);
        }
        if (app === "caller" || app === "sales" && fixture.revoked) {
          return json(response, { message: "You do not have permission for this application operation." }, 403);
        }
        if (operation === "executions") {
          if (session === "held") {
            fixture.heldDetail = response;
            response.on("close", () => { fixture.detailClosed = true; });
            return;
          }
          if (session) {
            return session.startsWith(app === "sales" ? "session-a" : "session-b")
              ? json(response, execution(app, session))
              : json(response, { code: "NOT_FOUND", message: "Active execution not found." }, 404);
          }
          const cursor = url.searchParams.get("cursor");
          fixture.activeReads.push(app + ":" + (cursor ?? ""));
          const sessionId = app === "sales" ? (cursor ? "session-a2" : "session-a1") : "session-b1";
          const more = app === "sales" && !cursor;
          return json(response, {
            targetScopeId: app + "-window", items: [execution(app, sessionId)], observedAt: stamp,
            hasMore: more, nextCursor: more ? "sales-next" : null, resumeCursor: "1",
          });
        }
        const continuity = { intervalId: app + "-window", instanceId: app + "-window", targetScopeId: app + "-window" };
        if (session === "stream" && request.method === "POST") {
          const body = await new Promise<string>((resolve, reject) => {
            const chunks: Buffer[] = [];
            request.on("data", (chunk: Buffer) => chunks.push(chunk));
            request.on("end", () => resolve(Buffer.concat(chunks).toString()));
            request.on("error", reject);
          });
          const { afterCursor } = JSON.parse(body);
          const tab = request.headers["x-loomspan-console-tab"];
          if (typeof tab !== "string" || request.headers["x-loomspan-console-csrf"]) {
            fixture.unexpected.push("incorrect Cloud tab security headers");
            return json(response, { message: "Invalid relay request." }, 400);
          }
          fixture.relays.push({ app, tab, afterCursor, response });
          response.writeHead(200, { "Content-Type": "text/event-stream", "Cache-Control": "no-store" });
          event(response, "console.connection", { connected: true });
          event(response, "console.continuity", continuity);
          return;
        }
        fixture.recent.push(app);
        return json(response, { items: [], coverage: {}, continuity, resumeCursor: "14", nextCursor: "", hasMore: false });
      } catch (error) {
        fixture.unexpected.push(String(error));
        response.destroy();
      }
    });
    await new Promise<void>((resolve) => server.listen(0, "127.0.0.1", resolve));
    const address = server.address();
    if (!address || typeof address === "string") throw new Error("Cloud fixture did not bind");
    fixture.origin = "http://127.0.0.1:" + address.port;
    await context.addInitScript(({ origin, token }) => {
      if (location.origin !== origin) return;
      const issuer = origin + "/fixture-auth";
      const key = "loomspan-cloud-session:" + issuer;
      if (!localStorage.getItem(key)) localStorage.setItem(key, JSON.stringify({
        access_token: token, token_type: "bearer", refresh_token: "fixture-refresh",
        expires_at: Math.floor(Date.now() / 1000) + 3600, expires_in: 3600,
        user: { id: "manager", app_metadata: {}, user_metadata: {} },
      }));
    }, { origin: fixture.origin, token });
    try {
      await use(fixture);
      expect(fixture.unexpected).toEqual([]);
    } finally {
      server.closeAllConnections();
      await new Promise<void>((resolve) => server.close(() => resolve()));
    }
  },
});

test("Cloud execution navigation, paging, authorization and stale detail", async ({ page, fixture }) => {
  await page.goto(fixture.origin + activeRoute("sales"));
  await expect(page.getByRole("link", { name: "session-a1" })).toBeVisible();
  await expect(page.getByText("session-b1")).toHaveCount(0);
  await page.getByRole("button", { name: "Load more" }).click();
  await expect(page.getByRole("link", { name: "session-a2" })).toBeVisible();
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(page.getByRole("link", { name: "session-a2" })).toHaveCount(0);
  await page.getByRole("link", { name: "session-a1" }).click();
  await expect(page.getByRole("heading", { name: "Active Execution Detail" })).toBeVisible();
  await expect(page.getByText("Snapshot diagnostics")).toBeVisible();

  await page.goto(fixture.origin + activeRoute("sales") + "/session-b1");
  await expect(page.getByRole("alert")).toHaveText("Active execution not found.");
  await expect(page.getByText("Snapshot diagnostics")).toHaveCount(0);
  await page.goto(fixture.origin + activeRoute("caller") + "/session-a1");
  await expect(page.getByRole("alert")).toContainText("permission");
  await expect(page.getByRole("link", { name: "Active Executions", exact: true })).toHaveCount(0);

  await page.goto(fixture.origin + activeRoute("sales") + "/held");
  await expect.poll(() => !!fixture.heldDetail).toBe(true);
  const sales = fixture.relays.at(-1)!;
  await page.getByRole("combobox", { name: "Application" }).selectOption("support");
  await page.getByRole("link", { name: "Active Executions", exact: true }).click();
  await expect(page.getByRole("link", { name: "session-b1" })).toBeVisible();
  await expect.poll(() => fixture.detailClosed).toBe(true);
  fixture.heldDetail?.end(JSON.stringify(execution("sales", "held")));
  await expect(page.getByText("session-a1")).toHaveCount(0);
  await expect.poll(() => fixture.relays.at(-1)?.app).toBe("support");
  expect(fixture.relays.at(-1)?.tab).toBe(sales.tab);

  fixture.revoked = true;
  await page.goto(fixture.origin + activeRoute("sales"));
  await expect(page.getByRole("alert")).toContainText("permission");
  await expect(page.getByText("session-a1")).toHaveCount(0);
});

test("Cloud tabs recover independently and retain an upstream gap", async ({ page, context, fixture }) => {
  await page.goto(fixture.origin + activeRoute("sales"));
  await expect.poll(() => fixture.relays.length).toBe(1);
  const second = await context.newPage();
  await second.goto(fixture.origin + activeRoute("sales"));
  await expect.poll(() => fixture.relays.length).toBe(2);
  const [slow, peer] = fixture.relays;
  expect(slow.tab).not.toBe(peer.tab);
  activity(slow, "10", "Before overflow");
  activity(peer, "10", "Before overflow");
  await expect(page.getByText("Before overflow")).toBeVisible();
  await expect(second.getByText("Before overflow")).toBeVisible();
  const reads = fixture.activeReads.length;
  event(slow.response, "console.replay_gap", { reason: "subscriber_overflow" });
  slow.response.end();
  await expect.poll(() => fixture.relays.length).toBe(3);
  await expect.poll(() => fixture.activeReads.length).toBeGreaterThan(reads);
  const revived = fixture.relays[2];
  expect(revived.tab).toBe(slow.tab);
  expect(revived.afterCursor).toBe("14");
  expect(fixture.recent).toEqual(["sales"]);
  expect(peer.response.destroyed).toBe(false);
  await expect(second.getByText("Before overflow")).toBeVisible();
  await expect(page.getByText("Before overflow")).toHaveCount(0);
  const gap = { afterCursor: "14", unavailableAt: stamp };
  for (const relay of [revived, peer]) {
    event(relay.response, "console.connection", { connected: false, reason: "upstream_unavailable", gap });
  }
  await expect(page.getByText("Live events temporarily unavailable.")).toBeVisible();
  await expect(second.getByText("Live events temporarily unavailable.")).toBeVisible();
  for (const relay of [revived, peer]) {
    event(relay.response, "console.connection", { connected: true, reason: "upstream_resumed", gap: { ...gap, resumedAt: "2026-07-25T12:00:05Z" } });
    activity(relay, "15", "After upstream recovery");
  }
  for (const tab of [page, second]) {
    await expect(tab.getByText("After upstream recovery")).toBeVisible();
    await expect(tab.getByText("Live events resumed.")).toBeVisible();
    await expect(tab.getByRole("listitem", { name: "Gap in live events" })).toBeVisible();
  }
  expect(fixture.relays).toHaveLength(3);
  expect(fixture.recent).toEqual(["sales"]);

  event(revived.response, "console.connection", { connected: false, reason: "application_access_unavailable" });
  revived.response.end();
  await expect(page.getByRole("alert")).toContainText("Could not verify access to the application.");
  await expect.poll(() => fixture.relays.length).toBe(4);
  const reopened = fixture.relays[3];
  expect(reopened.tab).toBe(slow.tab);
  expect(reopened.afterCursor).toBe("15");
  expect(peer.response.destroyed).toBe(false);
});
