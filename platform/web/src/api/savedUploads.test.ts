import { afterEach, expect, test, vi } from "vitest";
import { BrowserDisconnected } from "../app/browserTransport";
import { uploadProblem, cloudSavedUploads, localSavedUploads } from "./savedUploads";

const signal = new AbortController().signal;
const file = new File(["{}\r\n"], "trace.ndjson", { type: "application/x-ndjson" });
const uploadId = "a".repeat(64);
const traceId = "trace + 1";
const facts = { destination: "destination / 2", uploadId, recordedNamespace: "recorded" };
const tabSecurity = { tabId: "tab", csrfToken: "csrf" };
const headers = { "Content-Type": "application/json" };

afterEach(() => vi.unstubAllGlobals());

test("binds paired upload operations to the explicit destination and preserves the file", async () => {
  const fetch = vi.fn()
    .mockResolvedValueOnce(Response.json({ namespaces: null }))
    .mockResolvedValueOnce(Response.json({ uploads: null }))
    .mockResolvedValueOnce(Response.json({ traceId, uploadId, recordedNamespace: "recorded", proposedDestination: "", permittedDestinations: null }))
    .mockResolvedValueOnce(Response.json({ source: "SAVED_UPLOAD" }))
    .mockResolvedValueOnce(Response.json({ source: "SAVED_UPLOAD" }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }))
    .mockResolvedValueOnce(Response.json({ error: { code: "LOCAL_STORAGE_UNAVAILABLE", message: "Scan incomplete." },
      deletedCount: 2, failedCount: 1 }, { status: 503 }));
  vi.stubGlobal("fetch", fetch);
  const local = localSavedUploads(tabSecurity);
  const scope = "/api/console/v1/uploads/destination%20%2F%202";
  expect(await local.namespaces(signal)).toEqual([]);
  expect(await local.list(facts.destination, signal)).toEqual([]);
  expect(await local.preview(facts.destination, file, signal)).toMatchObject({ permittedDestinations: [] });
  await local.save({ ...facts, overwrite: true }, file, signal);
  await local.analysis(facts.destination, uploadId, signal).getRawRecordRange(traceId, 8, "cursor", "SAVED_UPLOAD");
  expect(await local.remove(facts.destination, uploadId, signal)).toBeUndefined();
  expect(await local.deleteAll(signal)).toMatchObject({ deletedCount: 2, failedCount: 1, error: { message: "Scan incomplete." } });
  expect(local.rawURL(facts.destination, uploadId)).toBe(scope + "/" + uploadId + "/raw");

  const calls = fetch.mock.calls as [string, RequestInit][];
  expect(calls.map(([url]) => url)).toEqual([
    "/api/console/v1/uploads/namespaces", scope + "/list", scope + "/import?mode=preview",
    scope + "/import?mode=save&destination=destination+%2F+2&uploadId=" + uploadId + "&recordedNamespace=recorded&overwrite=true",
    scope + "/" + uploadId + "/analysis/raw-record-range", scope + "/" + uploadId + "/delete", "/api/console/v1/uploads/delete-all",
  ]);
  for (const [, request] of calls) expect(request).toMatchObject({ method: "POST", credentials: "same-origin", signal });
  for (const index of [2, 3, 5, 6]) expect(new Headers(calls[index][1].headers).get("X-loomspan-Console-CSRF")).toBe("csrf");
  for (const index of [0, 1, 4]) expect(new Headers(calls[index][1].headers).has("X-loomspan-Console-Tab")).toBe(false);
  expect(calls[2][1].body).toBe(file);
  expect(calls[3][1].body).toBe(file);
  expect(new Headers(calls[3][1].headers).get("Content-Type")).toBe("application/x-ndjson");
  expect(JSON.parse(calls[4][1].body as string)).toEqual({
    source: "SAVED_UPLOAD", continueCursor: "cursor", maxBytes: 65536, recordSequence: 8,
  });
  expect(JSON.parse(calls[6][1].body as string)).toEqual({ confirmed: true });
});

test("uses Cloud REST verbs with the workspace request and decodes top-level quota feedback", async () => {
  const request = vi.fn()
    .mockResolvedValueOnce(Response.json({ uploads: null }))
    .mockResolvedValueOnce(Response.json({ traceId, uploadId, proposedDestination: "", permittedDestinations: [] }))
    .mockResolvedValueOnce(Response.json({ code: "manual_upload_quota_exceeded", message: "Quota exceeded.",
      currentUsageBytes: 5, effectiveLimitBytes: 6, excessBytes: 8 }, { status: 409 }))
    .mockResolvedValueOnce(Response.json({ source: "SAVED_UPLOAD" }))
    .mockResolvedValueOnce(Response.json({ items: [], source: "SAVED_UPLOAD" }))
    .mockResolvedValueOnce(new Response(null, { status: 204 }));
  const client = cloudSavedUploads(request);
  const base = "/api/cloud/v1/applications/destination%20%2F%202/uploads";
  expect(await client.list(facts.destination, signal)).toEqual([]);
  expect(await client.preview(facts.destination, file, signal)).toMatchObject({ permittedDestinations: [] });
  const error = await client.save(facts, file, signal).catch((error) => error);
  expect(uploadProblem(error)).toMatchObject({
    code: "manual_upload_quota_exceeded", quota: { currentUsageBytes: 5, effectiveLimitBytes: 6, excessBytes: 8 },
  });
  await client.inspect(facts.destination, uploadId, signal);
  await client.analysis(facts.destination, uploadId, signal).getTraceRecords(traceId, "next", {}, "SAVED_UPLOAD");
  await client.remove(facts.destination, uploadId, signal);
  expect(request.mock.calls.map(([url, init]) => [url, init.method ?? "GET"])).toEqual([
    [base, "GET"], [base + "?mode=preview", "POST"],
    [base + "?mode=save&destination=destination+%2F+2&uploadId=" + uploadId + "&recordedNamespace=recorded", "POST"],
    [base + "/" + uploadId, "GET"], [base + "/" + uploadId + "/analysis/records", "POST"], [base + "/" + uploadId, "DELETE"],
  ]);
  expect(request.mock.calls[2][1].body).toBe(file);
  expect(request.mock.calls[2][1].headers).toEqual({ "Content-Type": "application/x-ndjson" });
  expect(JSON.parse(request.mock.calls[4][1].body)).toEqual({
    source: "SAVED_UPLOAD", cursor: "next", filter: {}, pageSize: 1000, representation: "LOGICAL",
  });
});

test.each([".", "..", "A".repeat(64), uploadId + "\n"])("rejects noncanonical saved item selector %j before transport", async (selector) => {
  const request = vi.fn();
  vi.stubGlobal("fetch", request);
  for (const client of [localSavedUploads(tabSecurity), cloudSavedUploads(request)]) {
    await expect(client.remove(facts.destination, selector, signal)).rejects.toThrow("The saved upload ID is invalid.");
    expect(() => client.rawURL(facts.destination, selector)).toThrow("The saved upload ID is invalid.");
  }
  expect(request).not.toHaveBeenCalled();
});

test.each(["local", "cloud"])("retains structured diagnostics and distinguishes gateway errors in %s", async (profile) => {
  const cases = [
    { code: "ARTIFACT_ALREADY_EXISTS", message: "Duplicate.", status: 409 },
    { code: "INCOMPATIBLE_ARTIFACT", message: "Incompatible version.", status: 409,
      details: { expectedCompatibilityVersion: "new", observedCompatibilityVersion: "old", rawDownloadAvailable: true } },
    { code: "LOCAL_STORAGE_UNAVAILABLE", message: "Upload quota unavailable.", status: 503 },
  ];
  const fetch = vi.fn();
  for (const { status, ...error } of cases) fetch.mockResolvedValueOnce(
    new Response(JSON.stringify(profile === "local" ? { error } : error), { status, headers }),
  );
  fetch.mockResolvedValueOnce(new Response("Gateway offline", { status: 503 }));
  vi.stubGlobal("fetch", fetch);
  const client = profile === "local" ? localSavedUploads(tabSecurity) : cloudSavedUploads(fetch);
  for (const { status: _status, ...expected } of cases) {
    const error = await client.inspect(facts.destination, uploadId, signal).catch((error) => error);
    expect(error).not.toBeInstanceOf(BrowserDisconnected);
    expect(uploadProblem(error)).toMatchObject(expected);
  }
  await expect(client.inspect(facts.destination, uploadId, signal)).rejects.toBeInstanceOf(BrowserDisconnected);
});
