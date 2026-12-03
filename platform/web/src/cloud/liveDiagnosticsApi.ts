import { openActivityStream } from "../api/activityStream";
import { BrowserAPIError } from "../api/client";
import type { ActiveExecution, ActivePage, RecentActivityResponse } from "../api/contracts";
import type { ActivityTransport } from "../activity/ActivityProvider";
import { ApplicationProblem, applicationJSON, applicationPath, applicationResponse, type CloudRequest } from "./applicationApi";
import { CloudAuthProblem } from "./auth";

let diagnosticTab: string | undefined;

export function cloudLiveDiagnostics(request: CloudRequest, applicationId: string, onAccessLost: (error: BrowserAPIError) => void) {
  const path = applicationPath(applicationId, "diagnostics");
  const activity: ActivityTransport = {
    open: (callbacks, cursor) => openActivityStream({
      url: path + "/activity/stream",
      body: { afterCursor: cursor ?? "" },
      tabId: diagnosticTab ??= crypto.randomUUID(),
      request: (url, init) => applicationResponse(request, url, init).catch((error) => {
        throw diagnosticBrowserError(error);
      }),
    }, callbacks),
    recent: (cursor, signal) => diagnosticJSON<RecentActivityResponse>(request, appendCursor(path + "/activity", cursor), signal),
    onAccessLost,
  };
  return {
    activity,
    list: (cursor: string | undefined, signal: AbortSignal) => diagnosticJSON<ActivePage>(request, appendCursor(path + "/executions", cursor), signal),
    detail: (sessionId: string, signal: AbortSignal) => diagnosticJSON<ActiveExecution>(request, path + "/executions/" + encodeURIComponent(sessionId), signal),
  };
}

function appendCursor(path: string, cursor?: string) {
  return cursor ? path + "?" + new URLSearchParams({ cursor }) : path;
}

async function diagnosticJSON<T>(request: CloudRequest, path: string, signal?: AbortSignal) {
  try {
    return await applicationJSON<T>(request, path, { signal });
  } catch (error) {
    throw diagnosticBrowserError(error);
  }
}

export function diagnosticBrowserError(error: unknown): BrowserAPIError {
  if (error instanceof BrowserAPIError) return error;
  const status = error instanceof ApplicationProblem || error instanceof CloudAuthProblem ? error.status ?? 0 : 0;
  const message = error instanceof Error ? error.message : "Execution diagnostics could not be read.";
  const body = error instanceof ApplicationProblem ? error.details : undefined;
  switch (status) {
    case 400: return new BrowserAPIError("STALE_CURSOR", message, status);
    case 401:
    case 403: return new BrowserAPIError("TARGET_ACCESS_BLOCKED", message, status);
    case 404: return new BrowserAPIError(
      body && typeof body === "object" && "code" in body && body.code === "NOT_FOUND" ? "NOT_FOUND" : "TARGET_ACCESS_BLOCKED",
      message, status,
    );
    default: return new BrowserAPIError("CONSOLE_ERROR", message, status);
  }
}
