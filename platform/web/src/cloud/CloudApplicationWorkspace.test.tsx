import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { RouterProvider } from "react-router";
import { afterEach, expect, test, vi } from "vitest";
import { formatDateTime } from "../activity/activityPresentation";
import { cloudMemoryRouter } from "../app/routes";
import { consoleOnlyModules } from "../app/modules";
import { cloudAuthClient, type CloudProfile } from "./auth";
import { CloudSessionProvider } from "./CloudSessionProvider";

const profile: CloudProfile = {
  profile: "cloud",
  issuer: "https://issuer.example.test/auth/v1",
  publishableKey: "sb_publishable_fixture",
  companionNameUrl: "https://issuer.example.test/rest/v1/rpc/loomspan_pending_companion_name",
};
const clients: ReturnType<typeof cloudAuthClient>[] = [];
const app = (namespace: string, role: string, url = location.origin + appPath(namespace, "/openapi.json")) =>
  ({ applicationId: namespace, namespace, role, documentationUrl: url });
const appPath = (namespace: string, suffix: string) => `/api/cloud/v1/applications/${namespace}${suffix}`;
const ordinarySession = () => ({
  access_token: "ordinary-session", token_type: "bearer", refresh_token: "ordinary-refresh",
  expires_in: 3600, expires_at: Math.floor(Date.now() / 1000) + 3600,
  user: { id: "issuer-user", email: "not-verified@example.test", app_metadata: {}, user_metadata: {} },
});

afterEach(async () => {
  cleanup();
  await Promise.all(clients.splice(0).map((client) => client.dispose()));
  localStorage.clear();
  vi.unstubAllGlobals();
});

type FixtureHandler = (url: string, init?: RequestInit) => Response | Promise<Response> | undefined;
function mount(path: string, handler: FixtureHandler, signedIn = true) {
  if (signedIn) localStorage.setItem(`loomspan-cloud-session:${profile.issuer}`, JSON.stringify(ordinarySession()));
  const requests = vi.fn(async (url: string, init?: RequestInit) => {
    if (url.startsWith("/api/cloud/v1/")) {
      expect(new Headers(init?.headers).get("Authorization")).toBe("Bearer ordinary-session");
      expect(init?.redirect).toBe("error");
    }
    const custom = handler(url, init);
    if (custom) return await custom;
    if (url === "/api/cloud/v1/browser/session") return Response.json({ email: "member@example.test" });
    if (url === "/api/browser/profile") return Response.json(profile);
    throw new Error(`Unexpected fixture request: ${url}`);
  });
  vi.stubGlobal("fetch", requests);
  const client = cloudAuthClient(profile);
  clients.push(client);
  const router = cloudMemoryRouter(path);
  render(<CloudSessionProvider client={client} profile={profile}><RouterProvider router={router} /></CloudSessionProvider>);
  return { router, requests };
}

test("the save picker returning focus keeps the same run download alive", async () => {
  const path = appPath("shared", "/runs/session");
  const raw = new TextEncoder().encode('{"traceId":"trace"}\n');
  const write = vi.fn();
  const createWritable = vi.fn(async () => new WritableStream({ write }));
  let choose!: (file: { createWritable: typeof createWritable }) => void;
  const picker = new Promise<{ createWritable: typeof createWritable }>((resolve) => { choose = resolve; });
  vi.stubGlobal("showSaveFilePicker", () => picker);
  const { requests } = mount("/applications/shared/runs/session", (url) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (url === path) return Response.json({ code: "trace_unreadable", message: "Analysis unavailable" }, { status: 422 });
    if (url === path + "/raw") return new Response(raw);
  });
  fireEvent.click(await screen.findByRole("button", { name: "Download original" }));
  fireEvent(window, new Event("focus"));
  await waitFor(() => expect(readCount(requests, path)).toBe(2));
  await act(async () => choose({ createWritable }));
  await waitFor(() => expect(write).toHaveBeenCalledTimes(1));
  expect(write.mock.calls[0]?.[0]).toEqual(raw);
  expect(readCount(requests, path + "/raw")).toBe(1);
});

const publishedDoc = { openapi: "3.1.0", info: { description: "<img src=x onerror=alert(1)>" },
  paths: { "/invoke": {} }, "x-loomspan-publication-version": "published-v1" };

function documentedSkill(name: string, input: unknown, policy = [{ kind: "UNRESTRICTED", roles: [] as string[] }]) {
  return {
    type: "object", required: ["skill", "input"], description: "<img src=x onerror=alert(1)>",
    properties: { skill: { type: "string", const: name }, input },
    "x-loomspan-access-policy": { allOf: policy },
  };
}

test("summarizes published skills, preserves original bytes and drops the document on application changes", async () => {
  const upload = { description: "Send one JSON request part and up to 25 binary file parts. The complete multipart body limit is 20,971,520 bytes.",
    properties: { request: { properties: { files: { type: "array", items: { type: "object",
      required: ["path", "part"], properties: { path: { type: "string", description: "JSON Pointer relative to input." },
        part: { type: "string" } } } } } } } };
  const post = {
    requestBody: { content: {
      "application/json": { schema: { oneOf: [
        documentedSkill("sample", { type: "object", additionalProperties: true }),
        { ...documentedSkill("complex", { type: "object", required: ["user"], properties: {
          user: { type: "object", required: ["name"], properties: {
            name: { type: "string", description: "Customer name" },
            items: { type: "array", items: { type: "object", properties: { quantity: { type: "integer" } } } },
          } },
        } }, [{ kind: "ROLES", roles: ["editor", "writer"] }, { kind: "ROLES", roles: ["staff"] }]),
          "x-loomspan-output-schema": { type: "boolean", description: "Is complete" } },
        documentedSkill("unknown", { $ref: "https://example.test/external" }, [{ kind: "DENIED", roles: [] }]),
        documentedSkill("incomplete", { type: "object", required: ["missing"] }, []),
        documentedSkill("lookup", { type: "object", properties: {
          groups: { type: "object", additionalProperties: { type: ["null", "array"], items: {
            type: "object", properties: { label: { type: "string" } }, required: ["label"],
          } } },
        } }, [{ kind: "ROLES", roles: [] }]),
      ] } },
      "multipart/form-data": { schema: upload },
    } },
    responses: { "200": { description: "The result.", content: { "application/json": { schema: {
      type: "object", required: ["result"], properties: { result: { type: "string" } },
    } } } }, default: { description: "Failure details." } },
  };
  const raw = "  " + JSON.stringify({ ...publishedDoc, paths: { "/shared/invoke": { post } }, "x-new": "untouched" }, null, 3) + "\n";
  const { requests } = mount("/applications/shared/documentation", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Caller"), app("other", "Owner")] });
    if (url === appPath("shared", "/openapi.json")) return new Response(raw);
    if (url === appPath("other", "/openapi.json")) return Response.json({ ...publishedDoc, paths: {}, "x-loomspan-publication-version": "v2" });
  });
  const [sample, complex, unknown, incomplete, lookup] = (await screen.findAllByRole("article")).map((element) => within(element));
  expect(sample.getByText("sample")).toBeVisible();
  expect(sample.getByText(/Open object/)).toBeVisible();
  expect(sample.getByText(/Unrestricted/)).toBeVisible();
  expect(sample.getByText(publishedDoc.info.description)).toBeVisible();
  expect(document.querySelector('img[src="x"]')).toBeNull();
  expect(complex.getByText("user").parentElement).toHaveTextContent(/Required object.*name Required string.*Customer name.*items Optional array.*Array item object.*quantity Optional integer/);
  expect(complex.getByText("Is complete")).toBeVisible();
  expect(complex.getByText(/All conditions/)).toBeVisible();
  for (const role of ["staff", "editor", "writer"]) expect(complex.getByText(role)).toBeVisible();
  expect(JSON.parse(complex.getByLabelText("JSON request").textContent!)).toEqual({ skill: "complex", input: { user: { name: "example" } } });
  expect(unknown.getByText(/Denied/)).toBeVisible();
  expect(lookup.getByText("groups").parentElement).toHaveTextContent(/Additional property value null or array.*Array item object.*label Required string/);
  expect(lookup.getByText(/No skill roles are listed/)).toBeVisible();
  for (const skill of [unknown, incomplete]) {
    expect(skill.getByText(/No reliable example/)).toBeVisible();
    expect(skill.queryByText("Copy request")).toBeNull();
  }
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { userAgent: navigator.userAgent, platform: navigator.platform, clipboard: { writeText } });
  fireEvent.click(sample.getByText("Copy request"));
  await sample.findByText("Copied.");
  expect(JSON.parse(writeText.mock.calls[0][0])).toEqual({ skill: "sample", input: {} });
  fireEvent.click(screen.getByText("API Reference"));
  for (const text of ["POST /shared/invoke", "caller.subject", "caller.roles", "request.files", upload.description,
    "JSON Pointer relative to input.", "The result.", "Failure details."]) expect(screen.getByText(text)).toBeVisible();
  fireEvent.click(screen.getByText("Raw OpenAPI"));
  expect(screen.getByLabelText("OpenAPI document").textContent).toBe(raw);
  fireEvent.click(screen.getByText("Copy OpenAPI"));
  await screen.findByText("Copied.");
  expect(writeText).toHaveBeenLastCalledWith(raw);
  fireEvent.change(screen.getByLabelText("Application"), { target: { value: "other" } });
  await screen.findByText("No callable skills");
  expect(screen.getByText("v2")).toBeVisible();
  fireEvent.click(screen.getByText("Raw OpenAPI"));
  expect(screen.getByLabelText("OpenAPI document")).not.toHaveTextContent("untouched");
  expect(requests.mock.calls.every(([url, init]) => !url.includes("invoke") && !url.startsWith("https://") &&
    (!init?.method || init.method === "GET"))).toBe(true);
});

test("opens Caller application documentation through the Cloud profile", async () => {
  const { requests } = mount("/applications", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("owned", "Owner"), app("shared", "Caller")] });
    if (url === appPath("shared", "/openapi.json")) return Response.json(publishedDoc);
  });
  await screen.findByRole("option", { name: "shared" });
  fireEvent.change(screen.getByLabelText("Application"), { target: { value: "shared" } });
  await screen.findByRole("heading", { name: "Invocation documentation" });
  expect(await screen.findByText(/published-v1/, { selector: "dd" })).toBeVisible();
  expect(screen.getByLabelText("Application")).toHaveValue("shared");
  expect(screen.queryByRole("link", { name: "Management" })).not.toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "Invoke" })).not.toBeInTheDocument();
  expect(Array.from(document.querySelectorAll("main img"))).toEqual([screen.getByRole("img", { name: "Loomspan" })]);
  expect(requests.mock.calls.filter(([url]) => url === appPath("shared", "/openapi.json"))).toHaveLength(1);
});

const currentStatus = (status: string, state: "Active" | "Deleting" = "Active") => ({
  state, servingStatus: status, latestOperation: null, lastConfirmation: null, restoreFailure: null,
});
const confirmedAt = "2026-11-30T12:34:00Z";

test.each([false, true])("creates or opens an application and refreshes the picker (existing: %s)", async (existing) => {
  const owned = app("u42-sales", "Owner");
  let available = existing;
  const { router, requests } = mount("/applications", (url, init) => {
    if (url === "/api/cloud/v1/applications") {
      if (init?.method === "POST") {
        available = true;
        return Response.json({ ...owned, existing }, { status: existing ? 200 : 201 });
      }
      return Response.json({ applications: available ? [owned] : [] });
    }
    if (url === appPath(owned.namespace, "/status")) return Response.json(currentStatus("Unpublished"));
    if (url === appPath(owned.namespace, "/packs?includeValidation=true")) return Response.json({ staged: [] });
  });
  if (existing) await screen.findByRole("option", { name: owned.namespace });
  else {
    await screen.findByRole("heading", { name: "Welcome to Loomspan Cloud" });
    expect(screen.queryByRole("combobox")).not.toBeInTheDocument();
  }
  const create = () => fireEvent.click(screen.getByRole("button", { name: "Create application" }));
  create();
  fireEvent.change(screen.getByLabelText("Application slug"), { target: { value: "sales" } });
  create();
  await waitFor(() => expect(screen.getByLabelText("Application")).toHaveValue(owned.namespace));
  expect(router.state.location.pathname).toBe("/applications/u42-sales/management");
  expect(screen.queryByRole("button", { name: "Create application" })).not.toBeInTheDocument();
  expect(!!screen.queryByText(/Opened the existing application/)).toBe(existing);
  const writes = requests.mock.calls.filter(([, init]) => init?.method === "POST");
  expect(writes).toHaveLength(1);
  expect(writes[0][1]?.body).toBe(JSON.stringify({ slug: "sales" }));
  fireEvent.click(screen.getByRole("link", { name: "Applications" }));
  expect(await screen.findByRole("button", { name: "Create application" })).toBeVisible();
  expect(screen.getByLabelText("Application")).toHaveValue("");
});

test("keeps the slug after a rejected creation and allows cancellation", async () => {
  mount("/applications", (url, init) => {
    if (url === "/api/cloud/v1/applications") return init?.method === "POST"
      ? Response.json({ message: "Application is deleting and its slug is reserved." }, { status: 409 })
      : Response.json({ applications: [] });
  });
  await screen.findByText("Welcome to Loomspan Cloud");
  fireEvent.click(screen.getByRole("button", { name: "Create application" }));
  fireEvent.change(screen.getByLabelText("Application slug"), { target: { value: "sales" } });
  fireEvent.click(screen.getByRole("button", { name: "Create application" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("slug is reserved");
  expect(screen.getByLabelText("Application slug")).toHaveValue("sales");
  fireEvent.click(screen.getByRole("button", { name: "Cancel" }));
  expect(screen.getByText("Welcome to Loomspan Cloud")).toBeVisible();
});

function readCount(requests: ReturnType<typeof mount>["requests"], url: string) {
  return requests.mock.calls.filter(([path, init]) => path === url && (!init?.method || init.method === "GET")).length;
}

const quotaMeasuredAt = "2026-11-03T04:00:00.123456789Z";
const quotaPackAt = "2026-11-03T04:01:00.12345679Z";
const quotaUnavailable = "Application quotas are unavailable. Retry the request.";
const quotaDenied = "You do not have permission for this application operation.";

function quotaResponse(used: string, observed = false) {
  return Response.json({
    manualUploads: { usedBytes: used, effectiveLimitBytes: "100000000" },
    retainedEngineTraces: { effectiveLimitBytes: "9223372036854775807",
      usedBytes: observed ? "0" : null, measuredAt: observed ? quotaMeasuredAt : null },
    eligiblePackHistory: { effectiveLimitBytes: "0",
      usedBytes: observed ? "9007199254740993" : null, measuredAt: observed ? quotaPackAt : null },
  });
}

test.each(["Manager", "Owner"])("opens and refreshes formatted quota rows for a %s", async (role) => {
  let load = () => Promise.resolve(quotaResponse("123456"));
  const { requests } = mount("/applications/shared/quotas", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", role)] });
    if (url === appPath("shared", "/quotas")) return load();
  });
  expect(await screen.findByRole("link", { name: "Quota" })).toHaveAttribute("href", "/applications/shared/quotas");
  await screen.findByRole("table");
  expect(screen.getAllByText("Awaiting first measurement")).toHaveLength(2);
  expect(screen.getByRole("columnheader", { name: "Usage" })).toBeVisible();
  expect(screen.getByRole("columnheader", { name: "Effective limit" })).toBeVisible();
  expect(screen.getByRole("row", { name: "Manual uploads 0.12 MB 100 MB On refresh" })).toBeVisible();
  let finish!: (response: Response) => void;
  load = () => new Promise((resolve) => { finish = resolve; });
  fireEvent.click(screen.getByRole("button", { name: "Refresh quotas" }));
  expect(screen.queryByRole("table")).not.toBeInTheDocument();
  expect(screen.getByText("Loading quotas…")).toBeVisible();
  await act(async () => finish(quotaResponse("654321", true)));
  expect(screen.getByText("9,007,199.25 GB")).toHaveAttribute("title", "9007199254740993 bytes");
  expect(screen.getByText("9,223,372,036.85 GB")).toHaveAttribute("title", "9223372036854775807 bytes");
  expect(screen.getByText(formatDateTime(quotaMeasuredAt))).toHaveAttribute("dateTime", quotaMeasuredAt);
  expect(screen.getByText(formatDateTime(quotaPackAt))).toHaveAttribute("dateTime", quotaPackAt);
  expect(screen.getByRole("row", { name: /Retained engine traces 0 MB/ })).toBeVisible();
  load = () => Promise.resolve(Response.json({ message: quotaUnavailable }, { status: 503 }));
  fireEvent.click(screen.getByRole("button", { name: "Refresh quotas" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(quotaUnavailable);
  expect(screen.queryByRole("table")).not.toBeInTheDocument();
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  load = () => Promise.resolve(quotaResponse("789123"));
  fireEvent.click(screen.getByRole("button", { name: "Retry" }));
  expect(await screen.findByText("0.79 MB")).toBeVisible();
  expect(readCount(requests, appPath("shared", "/quotas"))).toBe(4);
});

test.each([["Caller", quotaDenied], [null, "Application not found."]])(
  "denies direct quota requests with %s discovery access", async (role, message) => {
    const { requests } = mount("/applications/shared/quotas", (url) => {
      if (url === "/api/cloud/v1/applications") return Response.json({ applications: role ? [app("shared", role)] : [] });
    });
    expect(await screen.findByRole("alert")).toHaveTextContent(message!);
    expect(screen.queryByRole("link", { name: "Quota" })).not.toBeInTheDocument();
    expect(readCount(requests, appPath("shared", "/quotas"))).toBe(0);
    expect(consoleOnlyModules.flatMap((module) => module.routes).some((route) => route.path?.includes("quotas"))).toBe(false);
  },
);

test("discards delayed quota results when selection or access changes", async () => {
  const pending: { signal: AbortSignal | null | undefined; finish(response: Response): void }[] = [];
  let role = "Owner";
  let holdSecond = false;
  vi.useFakeTimers();
  try {
    const { router, requests } = mount("/applications/first/quotas", (url, init) => {
      if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("first", "Manager"), app("second", role)] });
      if (url === appPath("second", "/quotas") && !holdSecond) return quotaResponse("20202");
      if (url === appPath("first", "/quotas") || url === appPath("second", "/quotas")) {
        return new Promise((finish) => { pending.push({ signal: init?.signal, finish }); });
      }
    });
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(pending).toHaveLength(1);
    await act(() => router.navigate("/applications/second/quotas"));
    expect(screen.getByText("0.02 MB")).toBeVisible();
    expect(pending[0]?.signal?.aborted).toBe(true);
    await act(async () => pending[0]?.finish(quotaResponse("10101")));
    expect(screen.queryByText("0.01 MB")).not.toBeInTheDocument();
    holdSecond = true;
    fireEvent.click(screen.getByRole("button", { name: "Refresh quotas" }));
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(pending).toHaveLength(2);
    role = "Caller";
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    expect(screen.getByRole("alert")).toHaveTextContent(quotaDenied);
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(pending[1]?.signal?.aborted).toBe(true);
    await act(async () => pending[1]?.finish(quotaResponse("30303")));
    expect(screen.queryByText("0.03 MB")).not.toBeInTheDocument();
    expect(readCount(requests, appPath("second", "/quotas"))).toBe(2);
    role = "Manager";
    holdSecond = false;
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    expect(screen.getByText("0.02 MB")).toBeVisible();
    expect(readCount(requests, appPath("second", "/quotas"))).toBe(3);
  } finally {
    vi.useRealTimers();
  }
});

test("reissues the selected quota read when the Cloud connection recovers", async () => {
  let connected = true;
  let used = "1";
  const { requests } = mount("/applications/shared/quotas", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (!connected) throw new TypeError("Network disconnected");
    if (url === appPath("shared", "/quotas")) return quotaResponse(used);
  });
  await screen.findByText("<0.01 MB");
  connected = false;
  fireEvent.click(screen.getByRole("button", { name: "Refresh quotas" }));
  await screen.findByText("Disconnected");
  expect(screen.queryByRole("table")).not.toBeInTheDocument();
  connected = true;
  used = "1000000000";
  window.dispatchEvent(new Event("online"));
  expect(await screen.findByText("1 GB")).toBeVisible();
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  expect(readCount(requests, appPath("shared", "/quotas"))).toBe(3);
});

test.each(["invocations", "operations"] as const)("searches %s and refreshes only the visible first page", async (tab) => {
  const historyRoute = appPath("shared", tab === "invocations" ? "/invocation-history" : "/operations-log");
  const filters = tab === "invocations" ? "?skill=invoice&interface=MCP" : "?action=publish&status=succeeded";
  const pageOne = historyRoute + filters;
  const pageTwo = pageOne + "&cursor=older";
  const at = "2026-11-30T12:34:56.007123456Z";
  const record = (label: string) => tab === "invocations" ? {
    skill: label, at, email: "caller@example.test", arguments: {}, files: [], interface: "MCP", routingDecision: "Engine selected",
  } : { action: label, at, actor: "actor@example.test", requestId: "operation", status: "succeeded" };
  let response: "first" | "new" | "unavailable" | "denied" = "first";
  const { requests } = mount("/applications/shared/history", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (url === pageOne) {
      if (response === "unavailable") return Response.json({ message: "History temporarily unavailable." }, { status: 503 });
      if (response === "denied") return Response.json({ message: "History access revoked." }, { status: 403 });
      return Response.json({ entries: [record(response + "-record")], nextCursor: "older" });
    }
    if (url === pageTwo) return Response.json({ entries: [record("older-record")], nextCursor: null });
    if (url === historyRoute || url === appPath("shared", "/invocation-history")) {
      return Response.json({ entries: [], nextCursor: null });
    }
  });
  expect(await screen.findByRole("link", { name: "History" })).toBeVisible();
  if (tab === "operations") fireEvent.click(screen.getByRole("tab", { name: "Operations" }));
  await screen.findByText("No matching history entries.");
  if (tab === "invocations") {
    fireEvent.change(screen.getByLabelText("Skill"), { target: { value: "invoice" } });
    fireEvent.change(screen.getByLabelText("Interface"), { target: { value: "MCP" } });
  } else {
    fireEvent.change(screen.getByLabelText("Action"), { target: { value: "publish" } });
    fireEvent.change(screen.getByLabelText("Outcome status"), { target: { value: "succeeded" } });
  }
  fireEvent.click(screen.getByRole("button", { name: "Apply filters" }));
  await screen.findByText("first-record");
  expect(screen.getByText(`${formatDateTime(at)}.007`, { selector: "time" })).toHaveAttribute("datetime", at);
  expect(screen.getByText("Details").nextElementSibling?.textContent).toBe(JSON.stringify(record("first-record"), null, 2));
  const auto = screen.getByLabelText("Auto-refresh");
  expect(auto).not.toBeChecked();
  const visibility = vi.spyOn(document, "hidden", "get").mockReturnValue(false);
  vi.useFakeTimers();
  const advance = (time: number) => act(() => vi.advanceTimersByTimeAsync(time));
  try {
    await advance(5_000);
    expect(readCount(requests, pageOne)).toBe(1);
    fireEvent.click(auto);
    const details = () => screen.getByText("Details").closest("details");
    fireEvent.click(screen.getByText("Details"));
    expect(details()).toHaveAttribute("open");
    response = "new";
    await advance(4_999);
    expect(screen.getByText("first-record")).toBeVisible();
    await advance(1);
    expect(screen.getByText("new-record")).toBeVisible();
    expect(details()).not.toHaveAttribute("open");
    fireEvent.click(screen.getByRole("button", { name: "Next" }));
    await advance(0);
    expect(screen.getByText("older-record")).toBeVisible();
    await advance(5_000);
    expect(readCount(requests, pageOne)).toBe(2);
    expect(readCount(requests, pageTwo)).toBe(1);
    fireEvent.click(screen.getByRole("button", { name: "Previous" }));
    await advance(0);
    expect(screen.getByText("new-record")).toBeVisible();
    expect(readCount(requests, pageOne)).toBe(3);
    visibility.mockReturnValue(true);
    document.dispatchEvent(new Event("visibilitychange"));
    await advance(5_000);
    expect(readCount(requests, pageOne)).toBe(3);
    visibility.mockReturnValue(false);
    document.dispatchEvent(new Event("visibilitychange"));
    response = "unavailable";
    fireEvent.click(screen.getByText("Details"));
    await advance(5_000);
    expect(screen.getByRole("alert")).toHaveTextContent("Auto-refresh failed. History temporarily unavailable.");
    expect(details()).toHaveAttribute("open");
    expect(screen.getByText("new-record")).toBeVisible();
    response = "denied";
    await advance(5_000);
    expect(screen.getByRole("alert")).toHaveTextContent("History access revoked.");
    expect(screen.queryByText("new-record")).not.toBeInTheDocument();
    expect(screen.queryByRole("button", { name: "Next" })).not.toBeInTheDocument();
    const deniedReads = readCount(requests, pageOne);
    await advance(5_000);
    expect(readCount(requests, pageOne)).toBe(deniedReads);
  } finally {
    vi.useRealTimers();
    visibility.mockRestore();
  }
});

test("ignores a history response after switching applications and clears records on discovery downgrade", async () => {
  let completeFirst: (response: Response) => void = () => {};
  let firstSignal: AbortSignal | null | undefined;
  let role = "Owner";
  let discoveryUnavailable = false;
  const entry = (skill: string) => ({ skill, at: confirmedAt, email: "owner@example.test", arguments: {}, files: [] });
  vi.useFakeTimers();
  try {
    const { router } = mount("/applications/first/history", (url, init) => {
      if (url === "/api/cloud/v1/applications") {
        return discoveryUnavailable
          ? Response.json({ message: "Applications temporarily unavailable." }, { status: 503 })
          : Response.json({ applications: [app("first", "Manager"), app("second", role)] });
      }
      if (url === appPath("first", "/invocation-history")) {
        firstSignal = init?.signal;
        return new Promise((resolve) => { completeFirst = resolve; });
      }
      if (url === appPath("second", "/invocation-history")) return Response.json({ entries: [entry("second-result")], nextCursor: null });
    });
    await act(() => vi.advanceTimersByTimeAsync(0));
    expect(firstSignal).toBeDefined();
    await act(() => router.navigate("/applications/second/history"));
    expect(screen.getByText("second-result")).toBeVisible();
    expect(firstSignal?.aborted).toBe(true);
    await act(async () => completeFirst(Response.json({ entries: [entry("old-result")], nextCursor: "old" })));
    expect(screen.queryByText("old-result")).not.toBeInTheDocument();
    discoveryUnavailable = true;
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    expect(screen.getByText("second-result")).toBeVisible();
    expect(screen.getByRole("alert")).toHaveTextContent("Applications temporarily unavailable.");
    discoveryUnavailable = false;
    role = "Caller";
    await act(() => vi.advanceTimersByTimeAsync(15_000));
    expect(screen.getByText("Manager access is required to view application history.")).toBeVisible();
    expect(screen.queryByText("second-result")).not.toBeInTheDocument();
    expect(screen.queryByRole("link", { name: "History" })).not.toBeInTheDocument();
  } finally {
    vi.useRealTimers();
  }
});

test("preserves signed-out direct link through verified sign-in and isolates consent", async () => {
  const { router, requests } = mount("/applications/shared/documentation", (url) => {
    if (url === profile.issuer + "/otp") return Response.json({});
    if (url === profile.issuer + "/verify") return Response.json(ordinarySession());
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Caller")] });
    if (url === appPath("shared", "/openapi.json")) return Response.json(publishedDoc);
  }, false);
  await screen.findByRole("heading", { name: "Sign in to Loomspan Cloud" });
  expect(readCount(requests, "/api/cloud/v1/applications")).toBe(0);
  fireEvent.change(screen.getByLabelText("Email"), { target: { value: "member@example.test" } });
  fireEvent.click(screen.getByRole("button", { name: "Send code" }));
  fireEvent.change(await screen.findByLabelText("Email code"), { target: { value: "012345" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  await screen.findByRole("button", { name: "Skills", pressed: true });
  expect(router.state.location.pathname).toBe("/applications/shared/documentation");
  expect(screen.getByLabelText("Application")).toHaveValue("shared");
  const applicationReads = readCount(requests, "/api/cloud/v1/applications");
  await act(() => router.navigate("/oauth/consent"));
  await screen.findByText(/this connection request is invalid/i);
  expect(screen.queryByLabelText("Application")).not.toBeInTheDocument();
  expect(readCount(requests, "/api/cloud/v1/applications")).toBe(applicationReads);
});

test("uses empty documents and discards old catalog bytes after unavailability or removal", async () => {
  let result: "empty" | "published" | "unavailable" | "missing" = "empty";
  const description = "This application has no published skills yet.";
  const unpublishedDoc = { openapi: "3.1.0", paths: {}, info: { description } };
  const unavailable = "Invocation documentation is unavailable. Retry the request.";
  const { router, requests } = mount("/applications/shared/documentation", (url) => {
    if (url === "/api/cloud/v1/applications") {
      return Response.json({ applications: result === "missing" ? [] : [app("shared", "Caller")] });
    }
    if (url === appPath("shared", "/openapi.json")) {
      if (result === "missing") return Response.json({ message: "Application not found." }, { status: 404 });
      if (result === "unavailable") return Response.json({ message: unavailable }, { status: 503 });
      return Response.json(result === "empty" ? unpublishedDoc : publishedDoc);
    }
  });
  await screen.findByText("No published skills");
  expect(screen.getByText(description)).toBeVisible();
  fireEvent.click(screen.getByRole("button", { name: "Raw OpenAPI" }));
  expect(JSON.parse(screen.getByLabelText("OpenAPI document").textContent!)).toEqual(unpublishedDoc);
  result = "published";
  fireEvent.click(screen.getByRole("button", { name: "Refresh documentation" }));
  await screen.findByText("published-v1", { selector: "dd" });
  expect(JSON.parse(screen.getByLabelText("OpenAPI document").textContent!)).toEqual(publishedDoc);
  result = "unavailable";
  fireEvent.click(screen.getByRole("button", { name: "Refresh documentation" }));
  await screen.findByText(unavailable);
  expect(screen.queryByLabelText("OpenAPI document")).not.toBeInTheDocument();
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  result = "missing";
  fireEvent.click(screen.getByRole("button", { name: "Retry documentation" }));
  await screen.findByText("Application not found.");
  await screen.findByText("No applications available.");
  expect(router.state.location.pathname).toBe("/applications/shared/documentation");
  expect(readCount(requests, appPath("shared", "/openapi.json"))).toBeGreaterThanOrEqual(4);
});

test.each([
  ["foreign origin", "https://foreign.example.test/api/cloud/v1/applications/shared/openapi.json"],
  ["different application", location.origin + appPath("owned", "/openapi.json")],
  ["unexpected query", location.origin + appPath("shared", "/openapi.json?copy=1")],
])("refuses a discovered docs URL with %s", async (_case, url) => {
  const { requests } = mount("/applications/shared/documentation", (path) => {
    if (path === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Caller", url)] });
  });
  await screen.findByText("This application returned an invalid documentation URL.");
  expect(requests.mock.calls.some(([path]) => path.includes("openapi.json"))).toBe(false);
});

test("uses Manager admission for direct routes and responds to engine loss, downgrade and removal", async () => {
  let role: "Manager" | "Caller" | null = "Manager";
  let serving = "serving";
  let operationStatus = "pending";
  const restartConfirmedAt = "2026-11-28T12:01:00Z";
  const { router, requests } = mount("/applications/shared/management", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: role ? [app("shared", role)] : [] });
    if (url === appPath("shared", "/status")) {
      if (!role) return Response.json({ message: "Application not found." }, { status: 404 });
      if (role === "Caller") return Response.json({ message: "Manager access is required." }, { status: 403 });
      const restarted = operationStatus === "succeeded";
      const operation = restarted ? "restart" : "publish";
      return Response.json({
        ...currentStatus(serving),
        latestOperation: { operation, requestId: restarted ? "request-R" : "request-B",
          targetVersion: restarted ? "version-A" : "version-B", status: operationStatus,
          confirmedAt: restarted ? restartConfirmedAt : undefined,
          message: operationStatus === "outcome_unknown" ? "The publication may have been applied." : undefined },
        lastConfirmation: { operation, confirmedAt: restarted ? restartConfirmedAt : confirmedAt },
      });
    }
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("shared", "/openapi.json")) return Response.json(publishedDoc);
  });
  expect(await screen.findByText("Serving")).toBeVisible();
  expect(screen.getByText("version-B")).toBeVisible();
  expect(screen.getByText("Target version")).toBeVisible();
  expect(screen.getByText("Pending")).toBeVisible();
  expect(screen.getByText(confirmedAt)).toBeVisible();
  expect(screen.queryByText(/active version/i)).not.toBeInTheDocument();
  serving = "temporarily_unavailable";
  operationStatus = "outcome_unknown";
  fireEvent.click(screen.getByRole("button", { name: "Refresh application" }));
  await screen.findByText("Temporarily unavailable");
  expect(screen.getByText("Outcome unknown")).toBeVisible();
  expect(screen.getByText("The publication may have been applied.")).toBeVisible();
  expect(screen.getByText(confirmedAt)).toBeVisible();
  expect(screen.getByText("request-B")).toBeVisible();
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  operationStatus = "failed";
  fireEvent.click(screen.getByRole("button", { name: "Refresh application" }));
  expect(await screen.findByText("Failed")).toBeVisible();
  operationStatus = "succeeded";
  fireEvent.click(screen.getByRole("button", { name: "Refresh application" }));
  expect(await screen.findByText("Succeeded")).toBeVisible();
  expect(screen.getAllByText("restart")).toHaveLength(2);
  expect(screen.getByText("version-A")).toBeVisible();
  expect(screen.getByText(restartConfirmedAt)).toBeVisible();
  expect(screen.getByText("Temporarily unavailable")).toBeVisible();
  role = "Caller";
  fireEvent.click(screen.getByRole("button", { name: "Refresh application" }));
  await screen.findByText("Manager access is required.");
  await waitFor(() => expect(screen.queryByRole("link", { name: "Management" })).not.toBeInTheDocument());
  expect(screen.queryByLabelText("Pack ZIP")).not.toBeInTheDocument();
  expect(screen.queryByText("request-B")).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole("link", { name: "Documentation" }));
  await screen.findByRole("button", { name: "Skills", pressed: true });
  expect(screen.getByLabelText("Application")).toHaveValue("shared");
  await act(() => router.navigate("/applications/shared/management"));
  await screen.findByText("Manager access is required.");
  role = null;
  fireEvent.click(screen.getByRole("button", { name: "Retry status" }));
  await screen.findByText("Application not found.");
  expect(readCount(requests, appPath("shared", "/status"))).toBeGreaterThanOrEqual(4);
});

function report(valid: boolean, date: string, message?: string) {
  return {
    status: "completed", completedAt: date,
    engineReport: { valid, issues: message ? [{ message }] : [], skills: [] },
    cloudIssues: [], missingVariables: [],
  };
}

const staged = (id: string, validation = report(true, confirmedAt)) =>
  ({ stagedRevisionId: id, current: true, stagedBy: "member@example.test", stagedAt: confirmedAt, validation });

function clickButton(name: string) {
  fireEvent.click(screen.getByRole("button", { name }));
}

function fillField(label: string, value: string) {
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
}

const confirmation = { operation: "publish", confirmedAt };
const receipt = (operation: string, status = "succeeded", targetVersion = "version-1") =>
  ({ operation, status, targetVersion, requestId: "our-request", confirmedAt: status === "succeeded" ? confirmedAt : undefined });

test.each(["Owner", "Manager"])("%s publishes the reviewed first pack and enables restart after confirmation", async (role) => {
  let uploaded = false;
  let publish: ((response: Response) => void) | undefined;
  let confirm!: (response: Response) => void;
  const { requests } = mount("/applications/shared/management", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", role)] });
    if (url.endsWith("/status")) return publish ? new Promise<Response>((resolve) => { confirm = resolve; })
      : Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: uploaded ? [staged("A")] : [] });
    if (url.endsWith("/staging")) {
      uploaded = true;
      return Response.json(staged("A"));
    }
    if (url.endsWith("/publish")) return new Promise((resolve) => { publish = resolve; });
  });
  await screen.findByText("No pack staged.");
  fireEvent.change(screen.getByLabelText("Pack ZIP"), { target: { files: [new File(["bytes"], "pack.zip")] } });
  clickButton("Upload ZIP");
  await screen.findByText(/Validation passed/);
  const button = screen.getByRole("button", { name: "Publish" });
  const restart = () => screen.getByRole("button", { name: "Restart" });
  await waitFor(() => expect(button).toBeEnabled());
  expect(restart()).toBeDisabled();
  fireEvent.click(button);
  fireEvent.click(button);
  expect(button).toBeDisabled();
  const writes = requests.mock.calls.filter(([url]) => url.endsWith("/publish"));
  expect(writes).toHaveLength(1);
  expect(writes[0][1]).toMatchObject({ method: "POST", body: JSON.stringify({ selectedRevisionId: "A" }) });
  expect(new Headers(writes[0][1]?.headers).get("Content-Type")).toBe("application/json");
  await act(async () => publish!(Response.json(receipt("publish"))));
  expect(screen.getByText(/Publish succeeded/)).toBeVisible();
  expect(restart()).toBeDisabled();
  await act(async () => confirm(Response.json({ ...currentStatus("temporarily_unavailable"), lastConfirmation: confirmation })));
  expect(restart()).toBeEnabled();
  expect(screen.getByText("Temporarily unavailable")).toBeVisible();
});

const publishedStatus = { ...currentStatus("serving"), lastConfirmation: confirmation };
const publishedPack = { publicationVersion: "version-1", current: true };

test("retains the reviewed revision through Variables, revalidates it and requires fresh consent for newer work", async () => {
  let saved = false;
  let current = "review-A";
  const missing = { ...staged("review-A"), validation: {
    ...report(true, confirmedAt), missingVariables: [{ name: "app.region" }],
  } };
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({
      staged: saved ? [staged(current), { ...missing, current: false }] : [missing],
    });
    if (url.endsWith("/variables")) {
      if (init?.method === "PUT") {
        saved = true;
        current = "stage-B";
        return new Response(null, { status: 204 });
      }
      return Response.json({ variables: saved ? [{ name: "app.region", configured: true }] : [] });
    }
    if (url.endsWith("/validate")) return Response.json(staged("review-A", report(true, "2026-12-01T00:00:00Z")));
    if (url.endsWith("/publish")) return Response.json(receipt("publish"));
  });
  fireEvent.click(await screen.findByRole("link", { name: "Configure variables" }));
  fireEvent.click(await screen.findByRole("button", { name: "Set value" }));
  fillField("New value", "west");
  clickButton("Save variable");
  await screen.findByText("Variable saved.");
  fireEvent.click(screen.getByRole("link", { name: "Management" }));
  await screen.findByText("stage-B");
  expect(screen.getByText("review-A")).toBeVisible();
  expect(screen.getByText(/Missing at validation/)).toHaveTextContent("app.region");
  clickButton("Rerun validation");
  await screen.findByText("2026-12-01T00:00:00Z");
  clickButton("Publish");
  clickButton("Publish older revision");
  await screen.findByText(/Publish succeeded/);
  expect(requests.mock.calls.filter(([, init]) => init?.method === "POST").map(([, init]) => JSON.parse(String(init?.body))))
    .toEqual([{ stagedRevisionId: "review-A" }, { selectedRevisionId: "review-A", currentStagedRevisionId: "stage-B" }]);
});

test("opens the revision shown in Variables without submitting validation or publication", async () => {
  let revision = "review-A";
  const { requests } = mount("/applications/shared/management", (url) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/variables")) return Response.json({ variables: [] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [{
      ...staged(revision), validation: { ...report(true, confirmedAt), missingVariables: [{ name: "app.region" }] },
    }] });
  });
  fireEvent.click(await screen.findByRole("link", { name: "Configure variables" }));
  await screen.findByText("review-A");
  revision = "stage-B";
  clickButton("Refresh");
  await screen.findByText("stage-B");
  fireEvent.click(screen.getByRole("link", { name: "review this revision in Management" }));
  expect(await screen.findByText("stage-B", { selector: "dd" })).toBeVisible();
  expect(screen.queryByText("review-A")).not.toBeInTheDocument();
  expect(requests.mock.calls.some(([, init]) => init?.method && init.method !== "GET")).toBe(false);
});

test("requires fresh confirmation after a stale selection and preserves newer staged revisions", async () => {
  let current = "A";
  const posts: unknown[] = [];
  mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Owner")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({
      staged: current === "A" ? [staged("A")] : [staged(current), { ...staged("A"), current: false }],
    });
    if (url.endsWith("/publish")) {
      posts.push(JSON.parse(String(init?.body)));
      if (current === "C") return Response.json(receipt("publish"));
      current = current === "A" ? "B" : "C";
      return Response.json({ code: "stale_selection", selectedRevisionId: "A", currentStagedRevisionId: current }, { status: 409 });
    }
  });
  await screen.findByText("A");
  clickButton("Publish");
  expect(await screen.findByRole("alertdialog")).toHaveTextContent(/revision A.*revision B/);
  clickButton("Cancel");
  expect(screen.getByRole("button", { name: "Publish" })).toHaveFocus();
  clickButton("Publish");
  fireEvent.keyDown(screen.getByRole("alertdialog"), { key: "Escape" });
  expect(screen.queryByRole("alertdialog")).toBeNull();
  clickButton("Publish");
  clickButton("Refresh application");
  await waitFor(() => expect(screen.getByRole("button", { name: "Publish" })).toBeEnabled());
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(posts).toEqual([{ selectedRevisionId: "A" }]);
  clickButton("Publish");
  clickButton("Publish older revision");
  expect(await screen.findByRole("alertdialog")).toHaveTextContent(/revision A.*revision C/);
  expect(posts).toHaveLength(2);
  clickButton("Publish older revision");
  await screen.findByText(/Publish succeeded/);
  expect(posts.slice(1)).toEqual(["B", "C"].map((id) => ({ selectedRevisionId: "A", currentStagedRevisionId: id })));
  expect(screen.getByText("C")).toBeVisible();
  await waitFor(() => expect(screen.getByRole("button", { name: "Review current revision" })).toBeEnabled());
  clickButton("Review current revision");
  expect(screen.queryByText("A")).toBeNull();
  expect(screen.getByText("C")).toBeVisible();
});

test("separates failed candidate and pending operation from confirmed pack and restarts without a body", async () => {
  let latest = receipt("publish", "pending", "version-2");
  const posts: RequestInit[] = [];
  mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Owner")] });
    if (url.endsWith("/status")) return Response.json({ ...publishedStatus, latestOperation: latest });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [staged("B")], published: [publishedPack] });
    if (init?.method === "POST") {
      posts.push(init);
      if (url.endsWith("/publish")) {
        latest = receipt("publish", "failed", "version-2");
        return Response.json({ ...latest, message: "Variable app.region requires a value." }, { status: 422 });
      }
      return Response.json(receipt("restart"));
    }
  });
  await screen.findByText("B");
  expect(screen.getByRole("button", { name: "Restart" })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
  latest = receipt("publish");
  clickButton("Refresh application");
  await waitFor(() => expect(screen.getByRole("button", { name: "Publish" })).toBeEnabled());
  clickButton("Publish");
  expect(await screen.findByRole("alert")).toHaveTextContent(/Publish failed.*version-2.*app.region/);
  expect(screen.getByText("Serving")).toBeVisible();
  expect(await screen.findByText("version-1", { selector: "code" })).toBeVisible();
  await waitFor(() => expect(screen.getByRole("button", { name: "Restart" })).toBeEnabled());
  clickButton("Restart");
  await screen.findByText(/Restart succeeded.*version-1/);
  expect(posts).toHaveLength(2);
  expect(posts[1].body).toBeUndefined();
  expect(screen.getByText("B")).toBeVisible();
});

test.each(["Publish", "Restart"])("%s keeps uncertain responses separate from unrelated success across reconnects", async (action) => {
  const operation = action.toLowerCase();
  const cases = ["receipt", "malformed", "wrong operation", "unconfirmed", "server", "broken", "502", "503", "network"];
  let attempts = 0;
  let offline = false;
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/profile") && offline) throw new TypeError("Disconnected");
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/status")) return Response.json({
      ...publishedStatus, latestOperation: { ...receipt("publish"), requestId: "another-request" },
    });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [staged("B")] });
    if (init?.method !== "POST") return;
    const failure = cases[attempts++];
    switch (failure) {
      case "receipt": return Response.json({ ...receipt(operation, "outcome_unknown"), message: "Reply lost." }, { status: 502 });
      case "malformed": return new Response("{");
      case "wrong operation": return Response.json(receipt(operation === "publish" ? "restart" : "publish"));
      case "unconfirmed": return Response.json({ ...receipt(operation), confirmedAt: null });
      case "server": return Response.json({ message: "Unable to confirm" }, { status: 503 });
    }
    offline = true;
    if (failure === "broken") return new Response(new ReadableStream({ start(controller) { controller.error(new Error("Lost")); } }));
    if (failure === "network") throw new TypeError("Disconnected");
    return new Response("Bad gateway", { status: Number(failure) });
  });
  await screen.findByText("B");
  for (const [index, failure] of cases.entries()) {
    const button = screen.getByRole("button", { name: action });
    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);
    fireEvent.click(button);
    await screen.findByText(new RegExp(action + " outcome unknown"));
    if (["broken", "502", "503", "network"].includes(failure)) {
      await screen.findByText("Disconnected");
      offline = false;
      window.dispatchEvent(new Event("online"));
    }
    await waitFor(() => expect(button).toBeEnabled());
    expect(screen.queryByText("Disconnected")).toBeNull();
    expect(screen.getByRole("alert")).toHaveTextContent(action + " outcome unknown");
    expect(screen.getByRole("alert").textContent?.includes("our-request")).toBe(failure === "receipt");
    expect(screen.getByText("another-request")).toBeVisible();
    expect(attempts).toBe(index + 1);
  }
  expect(readCount(requests, appPath("shared", "/status"))).toBeGreaterThanOrEqual(cases.length + 1);
});

test.each([
  ["Publish", "already_published", "Already published."],
  ["Publish", "no_staged_revision", "Stage a pack first."],
  ["Publish", undefined, "Re-upload the selected ZIP."],
  ["Restart", "publication_in_progress", "In progress."],
  ["Restart", "not_yet_published", "Publish a pack first."],
] as const)("displays %s admission response %s without claiming success", async (action, code, message) => {
  mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/status")) return Response.json(publishedStatus);
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [staged("A")] });
    if (init?.method === "POST") return Response.json({ code, message, requestId: "busy-request" },
      { status: code === "already_published" ? 200 : 409 });
  });
  await screen.findByText("A");
  clickButton(action);
  const notice = await screen.findByRole("alert");
  expect(notice).toHaveTextContent(message);
  expect(notice).toHaveTextContent("did not start");
  if (code === "publication_in_progress") expect(notice).toHaveTextContent("busy-request");
});

test("keeps the review and uncertain submission when application discovery is temporarily unavailable", async () => {
  let submitted = false;
  let unavailable = false;
  const { requests } = mount("/applications/shared/management", (url) => {
    if (url.endsWith("/applications")) return unavailable
      ? Response.json({ message: "Discovery unavailable." }, { status: 503 })
      : Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({
      staged: submitted ? [staged("B"), { ...staged("A"), current: false }] : [staged("A")],
    });
    if (url.endsWith("/publish")) {
      submitted = true;
      unavailable = true;
      return Response.json({ message: "Cloud stopped." }, { status: 503 });
    }
  });
  await screen.findByText("A");
  clickButton("Publish");
  await screen.findByText("Discovery unavailable.");
  unavailable = false;
  clickButton("Retry applications");
  await waitFor(() => expect(screen.queryByText("Discovery unavailable.")).toBeNull());
  await screen.findByText("B");
  expect(screen.getByText(/Publish outcome unknown/)).toBeVisible();
  clickButton("Publish");
  expect(screen.getByRole("alertdialog")).toHaveTextContent(/revision A.*revision B/);
  expect(requests.mock.calls.filter(([url]) => url.endsWith("/publish"))).toHaveLength(1);
});

test.each([["403", "Management identity required"], ["422", ""]])(
  "preserves an engine rejection receipt with HTTP %s", async (status, message) => {
    mount("/applications/shared/management", (url) => {
      if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
      if (url.endsWith("/status")) return Response.json(publishedStatus);
      if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [staged("A")] });
      if (url.endsWith("/restart")) return Response.json({ ...receipt("restart", "failed"), message }, { status: Number(status) });
    });
    await screen.findByText("A");
    clickButton("Restart");
    expect(await screen.findByText(/Restart failed.*our-request.*version-1/)).toBeVisible();
    if (message) expect(screen.getByText(message)).toBeVisible();
    expect(screen.getByText("A")).toBeVisible();
  });

test.each([403, 404])("removes publication controls on write denial %s", async (status) => {
  let denied = false;
  mount("/applications/shared/management", (url, init) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Manager")] });
    if (init?.method === "POST") denied = true;
    if (denied && url.includes("/shared/")) return Response.json({ message: "Access lost" }, { status });
    if (url.endsWith("/status")) return Response.json(publishedStatus);
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [staged("A")] });
  });
  await screen.findByText("A");
  clickButton("Publish");
  await screen.findByText("Access lost");
  expect(screen.queryByText("A")).toBeNull();
  expect(screen.queryByRole("button", { name: /Publish|Restart/ })).toBeNull();
});

test("blocks publishing on pack read failure or removal and discards late restart on scope change", async () => {
  let packs = () => Response.json({ staged: [staged("A")] });
  let finish!: (response: Response) => void;
  const { router, requests } = mount("/applications/shared/management", (url) => {
    if (url.endsWith("/applications")) return Response.json({ applications: [app("shared", "Owner"), app("other", "Manager")] });
    if (url.endsWith("/status")) return Response.json(publishedStatus);
    if (url.endsWith("/packs?includeValidation=true")) return packs();
    if (url.endsWith("/restart")) return new Promise((resolve) => { finish = resolve; });
  });
  await screen.findByText("A");
  packs = () => Response.json({ message: "Pack read failed" }, { status: 503 });
  clickButton("Refresh application");
  await screen.findByText("Pack read failed");
  expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
  packs = () => Response.json({ staged: [staged("B")] });
  clickButton("Refresh application");
  await screen.findByText(/reviewed ZIP is unavailable/);
  expect(screen.getByRole("button", { name: "Publish" })).toBeDisabled();
  clickButton("Restart");
  await screen.findByRole("button", { name: "Restarting…" });
  await act(() => router.navigate("/applications/other/management"));
  await screen.findByText("B");
  expect(requests.mock.calls.find(([url]) => url.endsWith("/restart"))?.[1]?.signal?.aborted).toBe(true);
  await act(async () => finish(Response.json(receipt("restart"))));
  expect(screen.queryByText(/our-request/)).toBeNull();
  expect(screen.queryByText("A")).toBeNull();
});

test("manages write-only variables before publication and isolates edits by application and session", async () => {
  const name = "App+Region & #1";
  const names = new Set<string>();
  const path = appPath("first", "/variables");
  const { router, requests } = mount("/applications/first/variables", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("first", "Owner"), app("other", "Manager")] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("other", "/variables")) return Response.json({ variables: [{ name, configured: true }] });
    if (url === path && init?.method === "PUT") {
      names.add(JSON.parse(String(init.body)).name);
      return new Response(null, { status: 204 });
    }
    if (url.startsWith(path + "?") && init?.method === "DELETE") {
      names.delete(new URL(url, location.origin).searchParams.get("name")!);
      return new Response(null, { status: 204 });
    }
    if (url === path) return Response.json({ variables: Array.from(names, (name) => ({ name, configured: true })) });
    if (url.startsWith(profile.issuer + "/logout")) return new Response(null, { status: 204 });
    if (url === profile.issuer + "/otp") return Response.json({});
    if (url === profile.issuer + "/verify") return Response.json(ordinarySession());
  });
  await screen.findByText("No variables configured.");
  expect(screen.getByRole("link", { name: "Variables" })).toHaveAttribute("href", "/applications/first/variables");
  clickButton("Add variable");
  fillField("Variable name (case-sensitive)", name);
  fillField("New value", "initial");
  clickButton("Save variable");
  await screen.findByText(name);
  clickButton("Replace");
  expect(screen.getByLabelText("New value")).toHaveValue("");
  fillField("New value", "discard");
  clickButton("Cancel");
  clickButton("Replace");
  expect(screen.getByLabelText("New value")).toHaveValue("");
  const value = "  {\n  \"sample\": \"literal\" \n}\n ";
  fillField("New value", value);
  clickButton("Save variable");
  await screen.findByText("Variable saved.");
  await screen.findByRole("button", { name: "Replace" });
  expect(screen.queryByLabelText("New value")).not.toBeInTheDocument();
  expect(document.body.textContent).not.toContain("literal");
  expect(JSON.stringify(localStorage)).not.toContain("literal");
  clickButton("Remove");
  expect(screen.getByRole("alertdialog")).toHaveTextContent("Remove " + name + " from first?");
  clickButton("Cancel");
  expect(requests.mock.calls.some(([, init]) => init?.method === "DELETE")).toBe(false);
  clickButton("Remove");
  clickButton("Remove variable");
  await screen.findByText("No variables configured.");
  clickButton("Add variable");
  fillField("New value", "first-only");
  await act(() => router.navigate("/applications/other/variables"));
  await screen.findByText(name);
  clickButton("Replace");
  expect(screen.getByLabelText("New value")).toHaveValue("");
  fillField("New value", "other-only");
  const writes = requests.mock.calls.filter(([, init]) => init?.method && init.method !== "GET");
  expect(writes.map(([url, init]) => [url, init?.method, init?.body])).toEqual([
    [path, "PUT", JSON.stringify({ name, value: "initial" })],
    [path, "PUT", JSON.stringify({ name, value })],
    [path + "?name=App%2BRegion+%26+%231", "DELETE", undefined],
  ]);
  clickButton("Sign out");
  await screen.findByLabelText("Email");
  fillField("Email", "member@example.test");
  clickButton("Send code");
  await screen.findByLabelText("Email code");
  fillField("Email code", "012345");
  clickButton("Sign in");
  await screen.findByText(name);
  clickButton("Replace");
  expect(screen.getByLabelText("New value")).toHaveValue("");
});

test("preserves internal line breaks in names when adding a variable", async () => {
  const path = appPath("shared", "/variables");
  let savedName: string | undefined;
  mount("/applications/shared/variables", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === path && init?.method === "PUT") {
      savedName = JSON.parse(String(init.body)).name;
      return new Response(null, { status: 204 });
    }
    if (url === path) return Response.json({ variables: [{ name: "AppRegion", configured: true }] });
  });
  await screen.findByText("AppRegion");
  clickButton("Add variable");
  fillField("Variable name (case-sensitive)", "App\nRegion");
  fillField("New value", "example");
  clickButton("Save variable");
  await screen.findByText("Variable saved.");
  expect(savedName).toBe("App\nRegion");
});

test("a Manager can fill a missing name without changing the staged report or publishing", async () => {
  const pack = staged("revision-a");
  const validation = { ...pack.validation, missingVariables: [{ name: "Region" }, { name: "Region" }] };
  const variables = [{ name: "region", configured: true }];
  const { requests } = mount("/applications/shared/variables", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [{ ...pack, validation }] });
    if (url === appPath("shared", "/variables")) {
      if (init?.method !== "PUT") return Response.json({ variables });
      variables.push({ name: JSON.parse(String(init.body)).name, configured: true });
      return new Response(null, { status: 204 });
    }
  });
  await screen.findByText("revision-a");
  expect(screen.getByText("region")).toBeVisible();
  clickButton("Set value");
  fillField("New value", "example");
  clickButton("Save variable");
  await screen.findByText("Configured now");
  expect(screen.getAllByText("Region")).toHaveLength(2);
  expect(screen.getByText(formatDateTime(confirmedAt), { selector: "time" })).toHaveAttribute("dateTime", confirmedAt);
  expect(screen.getByRole("heading", { name: "Configured variables" })).toBeVisible();
  expect(screen.getByRole("heading", { name: "Missing variables in the staged revision" })).toBeVisible();
  expect(screen.getByRole("link", { name: "review this revision in Management" })).toHaveAttribute("href", "/applications/shared/management");
  expect(screen.queryByText(/Validation passed/)).not.toBeInTheDocument();
  expect(screen.getByText(/next successful publication or restart/)).toBeVisible();
  expect(requests.mock.calls.filter(([, init]) => init?.method && init.method !== "GET")).toHaveLength(1);
});

test("refuses Caller variable deep links without loading names", async () => {
  const { requests } = mount("/applications/shared/variables", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Caller")] });
  });
  await screen.findByText("Manager access is required to manage variables.");
  expect(screen.queryByRole("link", { name: "Variables" })).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: "Add variable" })).not.toBeInTheDocument();
  expect(requests.mock.calls.some(([url]) => url.includes("/variables"))).toBe(false);
});

test("does not echo rejected edits and refreshes after a lost write without repeating it", async () => {
  let connected = true;
  let writes = 0;
  const path = appPath("shared", "/variables");
  const { requests } = mount("/applications/shared/variables", (url, init) => {
    if (url === "/api/browser/profile" && !connected) throw new TypeError("Offline");
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === path) {
      if (init?.method !== "PUT") return Response.json({ variables: writes === 2 ? [{ name: "New", configured: true }] : [] });
      if (++writes === 1) return Response.json({ message: "rejected input: sample-text" }, { status: 400 });
      connected = false;
      throw new TypeError("Lost reply");
    }
  });
  await screen.findByText("No variables configured.");
  function submit() {
    clickButton("Add variable");
    fillField("Variable name (case-sensitive)", "New");
    fillField("New value", "sample-text");
    clickButton("Save variable");
  }
  submit();
  expect(await screen.findByRole("alert")).toHaveTextContent("Could not change");
  expect(document.body.textContent).not.toContain("sample-text");
  submit();
  await screen.findByText("Disconnected");
  expect(screen.getByRole("alert")).toHaveTextContent("Could not confirm");
  connected = true;
  window.dispatchEvent(new Event("online"));
  await screen.findByText("New");
  expect(readCount(requests, path)).toBe(2);
  expect(writes).toBe(2);
  expect(screen.queryByLabelText("New value")).not.toBeInTheDocument();
});

test("clears variable names and edits when a write detects a permission change", async () => {
  let role = "Manager";
  mount("/applications/shared/variables", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", role)] });
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("shared", "/variables")) {
      if (init?.method !== "PUT") return Response.json({ variables: [{ name: "region", configured: true }] });
      role = "Caller";
      return Response.json({ message: quotaDenied }, { status: 403 });
    }
  });
  await screen.findByText("region");
  clickButton("Replace");
  fillField("New value", "pending edit");
  clickButton("Save variable");
  await screen.findByText("Manager access is required to manage variables.");
  expect(screen.queryByText("region")).not.toBeInTheDocument();
  expect(screen.queryByLabelText("New value")).not.toBeInTheDocument();
  expect(screen.queryByRole("link", { name: "Variables" })).not.toBeInTheDocument();
});

function openDeleteConfirmation() {
  fireEvent.click(screen.getByRole("button", { name: /^Delete$/ }));
  return within(screen.getByRole("alertdialog", { name: "Confirm application deletion" }));
}

function deletionReceipt() {
  return Response.json({ applicationId: "shared", namespace: "shared", state: "Deleting" }, { status: 202 });
}

test("confirms the selected application's deletion once even if pack reads fail", async () => {
  let resolveDelete!: (response: Response) => void;
  let resolveStaleStatus!: (response: Response) => void;
  let resolveStatus!: (response: Response) => void;
  let readMode: "initial" | "stale" | "reconciled" = "initial";
  const held = new Promise<Response>((resolve) => { resolveDelete = resolve; });
  const stale = new Promise<Response>((resolve) => { resolveStaleStatus = resolve; });
  const reconciled = new Promise<Response>((resolve) => { resolveStatus = resolve; });
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === appPath("shared", "/status")) {
      if (readMode === "stale") return stale;
      if (readMode === "reconciled") return reconciled;
      return Response.json(currentStatus("serving"));
    }
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ message: "Pack storage unavailable." }, { status: 503 });
    if (url === appPath("shared", "") && init?.method === "DELETE") return held;
  });
  await screen.findByText("Pack storage unavailable.");
  const deletes = () => requests.mock.calls.filter(([, init]) => init?.method === "DELETE");
  const cancel = openDeleteConfirmation().getByRole("button", { name: "Cancel" });
  expect(cancel).toHaveFocus();
  expect(screen.getByText("Permanently delete shared and its packs, traces and history?")).toBeVisible();
  expect(screen.queryByRole("textbox")).not.toBeInTheDocument();
  fireEvent.click(cancel);
  expect(screen.getByRole("button", { name: /^Delete$/ })).toHaveFocus();
  fireEvent.keyDown(openDeleteConfirmation().getByRole("button", { name: "Cancel" }), { key: "Escape" });
  expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  expect(deletes()).toHaveLength(0);
  const confirm = openDeleteConfirmation().getByRole("button", { name: "Delete application" });
  fireEvent.click(confirm);
  fireEvent.click(confirm);
  expect(deletes()).toHaveLength(1);
  expect(deletes()[0]?.[0]).toBe(appPath("shared", ""));
  readMode = "stale";
  window.dispatchEvent(new Event("online"));
  await waitFor(() => expect(readCount(requests, appPath("shared", "/status"))).toBeGreaterThan(1));
  const readingBeforeAdmission = requests.mock.calls.filter(([url]) => url === appPath("shared", "/status")).at(-1)?.[1]?.signal;
  readMode = "reconciled";
  await act(async () => resolveDelete(deletionReceipt()));
  expect(await screen.findByText("Deleting", { selector: "dd" })).toBeVisible();
  expect(readingBeforeAdmission?.aborted).toBe(true);
  await act(async () => resolveStaleStatus(Response.json(currentStatus("serving"))));
  expect(screen.getByText("Deleting", { selector: "dd" })).toBeVisible();
  expect(screen.queryByText("Serving", { selector: "dd" })).not.toBeInTheDocument();
  expect(screen.queryByLabelText("Pack ZIP")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /^Delete$/ })).not.toBeInTheDocument();
  await act(async () => resolveStatus(Response.json(currentStatus("not_yet_published"))));
  expect(await screen.findByText("Active", { selector: "dd" })).toBeVisible();
  expect(screen.getByRole("button", { name: /^Delete$/ })).toBeEnabled();
  expect(deletes()).toHaveLength(1);
});

test.each(["Deleting", "Active"] as const)("reconciles a lost deletion result as %s without replaying it", async (result) => {
  let connected = true;
  let state: "Active" | "Deleting" = "Active";
  let deletes = 0;
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url === "/api/browser/profile" && !connected) throw new TypeError("Network disconnected");
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === appPath("shared", "/status")) return Response.json(currentStatus("requests_disabled", state));
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("shared", "") && init?.method === "DELETE") {
      deletes += 1;
      if (deletes === 2) return deletionReceipt();
      state = result;
      connected = false;
      throw new TypeError("Response lost");
    }
  });
  await screen.findByText("No pack staged.");
  fireEvent.click(openDeleteConfirmation().getByRole("button", { name: "Delete application" }));
  await screen.findByText("Disconnected");
  expect(screen.getByText("The deletion result could not be confirmed. Check application status after reconnecting.")).toBeVisible();
  connected = true;
  window.dispatchEvent(new Event("online"));
  await waitFor(() => expect(readCount(requests, appPath("shared", "/status"))).toBeGreaterThan(1));
  expect(await screen.findByText(result, { selector: "dd" })).toBeVisible();
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  expect(deletes).toBe(1);
  if (result === "Deleting") {
    expect(screen.queryByRole("button", { name: /^Delete$/ })).not.toBeInTheDocument();
    expect(screen.queryByRole("region", { name: "Staged pack" })).not.toBeInTheDocument();
  } else {
    state = "Deleting";
    fireEvent.click(openDeleteConfirmation().getByRole("button", { name: "Delete application" }));
    expect(await screen.findByText("Deleting", { selector: "dd" })).toBeVisible();
    expect(deletes).toBe(2);
  }
});

test("refreshes uncertain deletion admission before enabling application writes", async () => {
  const message = "Could not confirm application deletion. Retry the request.";
  let resolveStatus!: (response: Response) => void;
  const reconciled = new Promise<Response>((resolve) => { resolveStatus = resolve; });
  let deletes = 0;
  const statusPath = appPath("shared", "/status");
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === statusPath) return deletes ? reconciled : Response.json(currentStatus("serving"));
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [staged("old-pack")] });
    if (url === appPath("shared", "") && init?.method === "DELETE") {
      deletes += 1;
      return Response.json({ message }, { status: 503 });
    }
  });
  await screen.findByText("old-pack");
  fireEvent.click(openDeleteConfirmation().getByRole("button", { name: "Delete application" }));
  expect(await screen.findByRole("alert")).toHaveTextContent(message);
  expect(screen.getByRole("button", { name: /^Delete$/ })).toBeDisabled();
  expect(screen.getByRole("button", { name: "Rerun validation" })).toBeDisabled();
  await waitFor(() => expect(readCount(requests, statusPath)).toBe(2));
  await act(async () => resolveStatus(Response.json(currentStatus("not_yet_published", "Deleting"))));
  expect(await screen.findByText("Deleting", { selector: "dd" })).toBeVisible();
  expect(screen.queryByRole("button", { name: /^Delete$/ })).not.toBeInTheDocument();
  expect(deletes).toBe(1);
});

test("does not restore a deletion hint after a fresh status read finds the application absent", async () => {
  let status = 200;
  mount("/applications/shared/management", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === appPath("shared", "/status")) {
      if (status === 404) return Response.json({ message: "Application not found." }, { status });
      if (status === 503) return Response.json({ message: "Status unavailable." }, { status });
      return Response.json(currentStatus("serving"));
    }
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("shared", "") && init?.method === "DELETE") {
      status = 404;
      return deletionReceipt();
    }
  });
  await screen.findByText("No pack staged.");
  fireEvent.click(openDeleteConfirmation().getByRole("button", { name: "Delete application" }));
  expect(await screen.findByRole("alert")).toHaveTextContent("Application not found.");
  expect(screen.queryByText("Deleting", { selector: "dd" })).not.toBeInTheDocument();
  status = 503;
  fireEvent.click(screen.getByRole("button", { name: "Retry status" }));
  expect(await screen.findByText("Status unavailable.")).toBeVisible();
  expect(screen.queryByText("Deleting", { selector: "dd" })).not.toBeInTheDocument();
});

test("dismisses the owner confirmation when its application scope changes", async () => {
  const { router, requests } = mount("/applications/shared/management", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner"), app("other", "Manager")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("not_yet_published"));
    if (url.endsWith("/packs?includeValidation=true")) return Response.json({ staged: [] });
  });
  await screen.findByText("No pack staged.");
  openDeleteConfirmation();
  await act(() => router.navigate("/applications/other/management"));
  await screen.findByText("No pack staged.");
  expect(screen.queryByRole("alertdialog")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /^Delete$/ })).not.toBeInTheDocument();
  expect(requests.mock.calls.some(([, init]) => init?.method === "DELETE")).toBe(false);
});

test("shows the ordinary Delete permission response and clears management data", async () => {
  let allowed = true;
  const denied = () => Response.json({ message: quotaDenied }, { status: 403 });
  mount("/applications/shared/management", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === appPath("shared", "/status")) return allowed ? Response.json(currentStatus("serving")) : denied();
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [staged("old-pack")] });
    if (url === appPath("shared", "") && init?.method === "DELETE") {
      allowed = false;
      return denied();
    }
  });
  await screen.findByText("old-pack");
  fireEvent.click(openDeleteConfirmation().getByRole("button", { name: "Delete application" }));
  expect(await within(screen.getByRole("region", { name: "Application management" })).findByRole("alert")).toHaveTextContent(quotaDenied);
  expect(screen.queryByText("old-pack")).not.toBeInTheDocument();
  expect(screen.queryByRole("button", { name: /^Delete$/ })).not.toBeInTheDocument();
});

test("keeps a prior creation's packs and upload result out of a recreated application", async () => {
  let state: "Active" | "Deleting" = "Active";
  let recreated = false;
  let resolveNewPacks!: (response: Response) => void;
  let resolveOldUpload!: (response: Response) => void;
  const oldUpload = new Promise<Response>((resolve) => { resolveOldUpload = resolve; });
  const newPacks = new Promise<Response>((resolve) => { resolveNewPacks = resolve; });
  const { requests } = mount("/applications/shared/management", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Owner")] });
    if (url === appPath("shared", "/status")) return Response.json(currentStatus("not_yet_published", state));
    if (url === appPath("shared", "/packs?includeValidation=true")) {
      return recreated ? newPacks : Response.json({ staged: [staged("old-pack")] });
    }
    if (url === appPath("shared", "/staging")) return oldUpload;
  });
  await screen.findByText("old-pack");
  fireEvent.change(screen.getByLabelText("Pack ZIP"), { target: { files: [new File(["old data"], "pack.zip")] } });
  fireEvent.click(screen.getByRole("button", { name: "Upload ZIP" }));
  expect(await screen.findByRole("button", { name: "Uploading…" })).toBeDisabled();
  const uploadSignal = requests.mock.calls.find(([url]) => url === appPath("shared", "/staging"))?.[1]?.signal;
  state = "Deleting";
  window.dispatchEvent(new Event("online"));
  await screen.findByText("Deleting", { selector: "dd" });
  expect(uploadSignal?.aborted).toBe(true);

  recreated = true;
  state = "Active";
  window.dispatchEvent(new Event("online"));
  await screen.findByText("Active", { selector: "dd" });
  expect(screen.queryByText("old-pack")).not.toBeInTheDocument();
  await act(async () => resolveOldUpload(Response.json({ stagedRevisionId: "old-result", validation: report(true, confirmedAt) })));
  expect(screen.queryByText("old-result")).not.toBeInTheDocument();
  await act(async () => resolveNewPacks(Response.json({ staged: [staged("new-pack")] })));
  expect(await screen.findByText("new-pack")).toBeVisible();
});

test("stages the original file and validates its revision after another client stages a new one", async () => {
  const file = new File(["fixture bytes"], "skills.zip", { type: "application/zip" });
  const invalidAt = "2026-11-30T12:38:00Z";
  let current = "";
  let manager = true;
  let validationAttempts = 0;
  let uploads = 0;
  const { requests } = mount("/applications/shared/management", (url, init) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", manager ? "Manager" : "Caller")] });
    if (url === appPath("shared", "/status")) return manager ? Response.json(currentStatus("not_yet_published"))
      : Response.json({ message: "Manager access is required." }, { status: 403 });
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({
      staged: current ? [staged(current), { ...staged("revision-A"), current: false }] : [],
    });
    if (url === appPath("shared", "/staging")) {
      uploads += 1;
      expect(init?.body).toBe(file);
      expect(new Headers(init?.headers).get("Content-Type")).toBe("application/zip");
      if (uploads === 2) return Response.json({ message: "Archive rejected.", reason: "invalid", source: "skills.zip" }, { status: 400 });
      current = "revision-B";
      return Response.json({ stagedRevisionId: "revision-A", validation: report(true, confirmedAt) });
    }
    if (url === appPath("shared", "/validate")) {
      expect(JSON.parse(String(init?.body))).toEqual({ stagedRevisionId: "revision-A" });
      expect(new Headers(init?.headers).get("Content-Type")).toBe("application/json");
      validationAttempts += 1;
      return Response.json({
        stagedRevisionId: "revision-A",
        validation: validationAttempts === 1 ? report(false, invalidAt, "Invalid staged skill") :
          { status: "unavailable", message: "Validation unavailable. Saved report is unchanged." },
      });
    }
  });
  await screen.findByText("No pack staged.");
  const upload = () => {
    fireEvent.change(screen.getByLabelText("Pack ZIP"), { target: { files: [file] } });
    fireEvent.click(screen.getByRole("button", { name: "Upload ZIP" }));
  };
  upload();
  await screen.findByText("revision-A");
  expect(screen.getByText("Not yet published")).toBeVisible();
  expect(await screen.findByText("revision-B")).toBeVisible();
  const validate = async () => {
    const button = screen.getByRole("button", { name: "Rerun validation" });
    await waitFor(() => expect(button).toBeEnabled());
    fireEvent.click(button);
  };
  await validate();
  await screen.findByText(/Validation failed/);
  expect(screen.getByText(invalidAt)).toBeVisible();
  expect(screen.getByText(/Invalid staged skill/, { selector: "pre" })).toBeInTheDocument();
  await validate();
  await screen.findByText("Validation unavailable. Saved report is unchanged.");
  expect(screen.getByText(invalidAt)).toBeVisible();
  expect(screen.getByText(/Validation failed/)).toBeVisible();
  upload();
  await screen.findByText("Archive rejected.");
  expect(screen.getByText("revision-A")).toBeVisible();
  expect(requests.mock.calls.filter(([, init]) => init?.method === "POST").map(([url]) => url)).toEqual([
    appPath("shared", "/staging"), appPath("shared", "/validate"), appPath("shared", "/validate"), appPath("shared", "/staging"),
  ]);
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  manager = false;
  fireEvent.click(screen.getByRole("button", { name: "Refresh application" }));
  await screen.findByText("Manager access is required.");
  await waitFor(() => expect(screen.queryByRole("link", { name: "Management" })).not.toBeInTheDocument());
  expect(screen.queryByText("revision-A")).not.toBeInTheDocument();
  manager = true;
  fireEvent.click(screen.getByRole("button", { name: "Retry status" }));
  await screen.findByText("revision-B");
  expect(screen.queryByText("revision-A")).not.toBeInTheDocument();
});

test("ignores the response of a write to the previous scope", async () => {
  let finish!: (response: Response) => void;
  const held = new Promise<Response>((resolve) => { finish = resolve; });
  const { router, requests } = mount("/applications/first/management", (url) => {
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("first", "Owner"), app("second", "Manager")] });
    if (url.endsWith("/status")) return Response.json(currentStatus("serving"));
    if (url === appPath("first", "/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("second", "/packs?includeValidation=true")) return Response.json({ staged: [staged("second-revision")] });
    if (url === appPath("first", "/staging")) return held;
  });
  await screen.findByText("No pack staged.");
  fireEvent.change(screen.getByLabelText("Pack ZIP"), { target: { files: [new File(["bytes"], "skills.zip")] } });
  fireEvent.click(screen.getByRole("button", { name: "Upload ZIP" }));
  expect(await screen.findByRole("button", { name: "Uploading…" })).toBeDisabled();
  const uploadCall = requests.mock.calls.find(([url]) => url === appPath("first", "/staging"));
  expect(uploadCall).toBeDefined();
  await act(() => router.navigate("/applications/second/management"));
  await screen.findByText("second-revision");
  expect(uploadCall?.[1]?.signal?.aborted).toBe(true);
  await act(async () => finish(Response.json({ stagedRevisionId: "old-first-result", validation: report(true, confirmedAt) })));
  expect(screen.queryByText("old-first-result")).not.toBeInTheDocument();
  expect(screen.getByText("second-revision")).toBeVisible();
});

test.each(["network error", "gateway 503"])("reloads after a lost upload without replaying the write (%s)", async (failure) => {
  let connected = true;
  let submissions = 0;
  let finishOldProbe!: (response: Response) => void;
  let profileProbes = 0;
  const oldProbe = new Promise<Response>((resolve) => { finishOldProbe = resolve; });
  const { requests } = mount("/applications/shared/management", (url) => {
    if (url === "/api/browser/profile") {
      profileProbes += 1;
      if (profileProbes === 1) return oldProbe;
      if (!connected) throw new TypeError("Network disconnected");
    }
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Manager")] });
    if (url === appPath("shared", "/status")) return Response.json(currentStatus("not_yet_published"));
    if (url === appPath("shared", "/packs?includeValidation=true")) return Response.json({ staged: [] });
    if (url === appPath("shared", "/staging")) {
      submissions += 1;
      connected = false;
      if (failure === "gateway 503") return new Response("Service Unavailable", { status: 503 });
      throw new TypeError("Upload interrupted");
    }
  });
  await screen.findByText("No pack staged.");
  fireEvent.change(screen.getByLabelText("Pack ZIP"), { target: { files: [new File(["bytes"], "skills.zip")] } });
  fireEvent.click(screen.getByRole("button", { name: "Upload ZIP" }));
  await screen.findByText("Disconnected");
  await screen.findByRole("button", { name: "Upload ZIP" });
  expect(screen.getByRole("button", { name: "Upload ZIP" })).toBeDisabled();
  await act(async () => finishOldProbe(Response.json(profile)));
  await waitFor(() => expect(profileProbes).toBe(2));
  expect(screen.getByText("Disconnected")).toBeVisible();
  expect(readCount(requests, appPath("shared", "/packs?includeValidation=true"))).toBe(1);
  connected = true;
  window.dispatchEvent(new Event("online"));
  await waitFor(() => expect(readCount(requests, appPath("shared", "/packs?includeValidation=true"))).toBe(2));
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
  expect(screen.getByText("No pack staged.")).toBeVisible();
  expect(submissions).toBe(1);
});

test("recognizes a gateway 503 on the profile probe and waits through Go startup", async () => {
  let gatewayMode: "ready" | "gateway" | "startup" = "ready";
  const { requests } = mount("/applications/shared/documentation", (url) => {
    if (url === "/api/browser/profile") {
      if (gatewayMode === "gateway") return new Response("Service Unavailable", { status: 503 });
      if (gatewayMode === "startup") return Response.json({ message: "Cloud is starting. Retry the request." }, { status: 503 });
    }
    if (url === "/api/cloud/v1/applications") return Response.json({ applications: [app("shared", "Caller")] });
    if (url === appPath("shared", "/openapi.json")) return Response.json(publishedDoc);
  });
  await screen.findByRole("button", { name: "Skills", pressed: true });
  gatewayMode = "gateway";
  window.dispatchEvent(new Event("online"));
  await screen.findByText("Disconnected");
  gatewayMode = "startup";
  const profileReads = readCount(requests, "/api/browser/profile");
  window.dispatchEvent(new Event("online"));
  await waitFor(() => expect(readCount(requests, "/api/browser/profile")).toBeGreaterThan(profileReads));
  expect(screen.getByText("Disconnected")).toBeVisible();
  expect(readCount(requests, appPath("shared", "/openapi.json"))).toBe(1);
  gatewayMode = "ready";
  window.dispatchEvent(new Event("online"));
  await waitFor(() => expect(readCount(requests, appPath("shared", "/openapi.json"))).toBe(2));
  expect(screen.queryByText("Disconnected")).not.toBeInTheDocument();
});
