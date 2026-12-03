import type {
  BootstrapResponse,
  BrowserErrorCode,
  ErrorEnvelope,
  PairingLinkResponse,
  TargetResponse,
  BrowserErrorDetails,
  InstanceStatus,
  SkillSummary,
  SkillDetail,
  ActiveExecution,
  ActivePage,
  Trace,
  Page,
  Activity,
  ActivityKind,
  RecentActivityResponse,
  RecentActivityRequest,
  ConnectionFact,
  Continuity,
  AcquiredArtifact,
  StorageSnapshot,
	TransientTraceSource,
	MCPStatus,
	MCPCredentialResponse,
} from "./contracts";
import { createTraceAnalysisClient } from "./traceAnalysis";
import { openActivityStream as openStream } from "./activityStream";
import { BrowserDisconnected, isGatewayFailure } from "../app/browserTransport";

export class BrowserAPIError extends Error {
  constructor(
    readonly code: BrowserErrorCode,
    message: string,
    readonly status: number,
    readonly targetScopeId?: string,
    readonly details?: BrowserErrorDetails,
  ) {
    super(message);
  }
}

export type SecurityState = {
  tabId: string;
  csrfToken: string;
};

export async function pairedRequest(path: string, init: Omit<RequestInit, "headers"> & { headers?: Record<string, string> }, security?: SecurityState) {
  const headers: Record<string, string> = { ...init.headers };
  if (security) {
    headers["X-loomspan-Console-Tab"] = security.tabId;
    headers["X-loomspan-Console-CSRF"] = security.csrfToken;
  }
  let response: Response;
  try {
    response = await fetch(path, { ...init, headers, credentials: "same-origin", cache: "no-store", redirect: "error" });
  } catch (error) {
    if (init.signal?.aborted) throw error;
    throw new BrowserDisconnected();
  }
  if (isGatewayFailure(response)) throw new BrowserDisconnected();
  return response;
}

export async function pairedBody<T>(response: Response, signal?: AbortSignal): Promise<T> {
  let body: string;
  try {
    body = await response.text();
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new BrowserDisconnected();
  }
  return JSON.parse(body) as T;
}

export async function pairedJSON<T>(response: Response, signal?: AbortSignal): Promise<T> {
  const parsed = await pairedBody<T | ErrorEnvelope>(response, signal);
  if (!response.ok) throw pairedError((parsed as ErrorEnvelope).error, response.status);
  return parsed as T;
}

export function pairedError(error: ErrorEnvelope["error"], status: number) {
  return new BrowserAPIError(error.code, error.message, status, error.targetScopeId, error.details);
}

async function post<T>(
  path: string,
  body: object,
  security?: SecurityState,
  keepalive = false,
  signal?: AbortSignal,
): Promise<T> {
  const response = await pairedRequest(path, {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify(body),
    keepalive,
    signal,
  }, security);
  return pairedJSON<T>(response, signal);
}

export async function exchangePairing(secret: string): Promise<void> {
  await post<{ paired: boolean }>("/api/console/v1/pairing/exchange", { secret });
}

export function requestManualPairing(): Promise<{ challengePrinted: boolean }> {
  return post("/api/console/v1/pairing/challenge", {});
}

export function bootstrap(tabId?: string, signal?: AbortSignal): Promise<BootstrapResponse> {
  return post("/api/console/v1/bootstrap", tabId ? { tabId } : {}, undefined, false, signal);
}

export function createPairingLink(security: SecurityState): Promise<PairingLinkResponse> {
  return post("/api/console/v1/pairing/link", {}, security);
}

export function releaseTab(security: SecurityState): Promise<{ released: boolean }> {
  return post("/api/console/v1/tabs/release", {}, security, true);
}

export function heartbeatTab(security: SecurityState): Promise<{ active: boolean }> {
  return post("/api/console/v1/tabs/heartbeat", {}, security);
}

export function targetStatus(): Promise<TargetResponse> {
  return post("/api/console/v1/target/status", {});
}

export function connectTarget(
  targetAddress: string,
  applicationKey: string,
  security: SecurityState,
): Promise<TargetResponse> {
  return post("/api/console/v1/target/connect", { targetAddress, applicationKey }, security);
}

export function supplyTargetCredential(
  applicationKey: string,
  security: SecurityState,
): Promise<TargetResponse> {
  return post("/api/console/v1/target/credential", { applicationKey }, security);
}

export function recheckTarget(security: SecurityState): Promise<TargetResponse> {
  return post("/api/console/v1/target/recheck", {}, security);
}

export function getMCPStatus(): Promise<MCPStatus> {
  return post("/api/console/v1/mcp/status", {});
}

export function enableMCP(security: SecurityState): Promise<MCPCredentialResponse> {
  return post("/api/console/v1/mcp/enable", {}, security);
}

export function revealMCP(security: SecurityState): Promise<MCPCredentialResponse> {
  return post("/api/console/v1/mcp/reveal", {}, security);
}

export function regenerateMCP(security: SecurityState): Promise<MCPCredentialResponse> {
  return post("/api/console/v1/mcp/regenerate", { confirmation: "REGENERATE" }, security);
}

export function disableMCP(security: SecurityState): Promise<MCPStatus> {
  return post("/api/console/v1/mcp/disable", { confirmation: "DISABLE" }, security);
}

export function removeInvalidMCP(security: SecurityState): Promise<MCPStatus> {
  return post("/api/console/v1/mcp/remove-invalid", { confirmation: "REMOVE_INVALID" }, security);
}

export function getObservabilityInstance(): Promise<InstanceStatus> {
  return post("/api/console/v1/observability/instance", {});
}

export function listSkills(
  cursor?: string,
  pageSize?: number,
): Promise<Page<SkillSummary>> {
  return post("/api/console/v1/skills/list", { cursor: cursor ?? "", pageSize: pageSize ?? 0 });
}

export function getSkillDetail(registeredName: string): Promise<SkillDetail> {
  return post("/api/console/v1/skills/detail", { registeredName });
}

export function listActiveExecutions(
  cursor?: string,
  pageSize?: number,
): Promise<ActivePage> {
  return post("/api/console/v1/active-executions/list", { cursor: cursor ?? "", pageSize: pageSize ?? 0 });
}

export function getActiveExecutionDetail(sessionId: string): Promise<ActiveExecution> {
  return post("/api/console/v1/active-executions/detail", { sessionId });
}

export function listTraces(
  cursor?: string,
  pageSize?: number,
): Promise<Page<Trace>> {
  return post("/api/console/v1/traces/list", { cursor: cursor ?? "", pageSize: pageSize ?? 0 });
}

export function getTraceDetail(traceId: string): Promise<Trace> {
  return post("/api/console/v1/traces/detail", { traceId });
}

export function acquireArtifact(
  traceId: string,
  security: SecurityState,
): Promise<AcquiredArtifact> {
  return post("/api/console/v1/artifacts/acquire", { traceId }, security);
}

export function getStorageSnapshot(security: SecurityState): Promise<StorageSnapshot> {
  return post("/api/console/v1/artifacts/storage", {}, security);
}

export function removeArtifact(
	traceId: string,
	source: TransientTraceSource,
  security: SecurityState,
): Promise<{ removed: boolean }> {
	return post("/api/console/v1/artifacts/remove", { traceId, source }, security);
}

export async function importTraceFile(file: File, security: SecurityState): Promise<AcquiredArtifact> {
	const response = await fetch("/api/console/v1/artifacts/import", {
		method: "POST", credentials: "same-origin", cache: "no-store", redirect: "error",
		headers: {
			"Content-Type": "application/x-ndjson",
			"X-loomspan-Console-Tab": security.tabId,
			"X-loomspan-Console-CSRF": security.csrfToken,
		},
		body: file,
	});
	const parsed = await response.json() as AcquiredArtifact | ErrorEnvelope;
	if (!response.ok) {
		const error = (parsed as ErrorEnvelope).error;
		throw new BrowserAPIError(error.code, error.message, response.status, error.targetScopeId, error.details);
	}
	return parsed as AcquiredArtifact;
}

export function clearExpiredArtifacts(
  security: SecurityState,
): Promise<{ cleared: boolean }> {
  return post("/api/console/v1/artifacts/clear-expired", {}, security);
}

export function clearAllUnusedArtifacts(
  security: SecurityState,
): Promise<{ cleared: boolean }> {
  return post("/api/console/v1/artifacts/clear-all-unused", {}, security);
}

export function rawArtifactDownloadURL(traceId: string): string {
  return `/api/console/v1/artifacts/${encodeURIComponent(traceId)}/raw`;
}

export const {
  getTraceAnalysisSummary,
  getTraceFrames,
  getTraceRecords,
  getTracePlans,
  getTraceUsage,
  getContentRange,
  getRawRecordRange,
  getTraceAttempts,
  getTraceRetries,
  getTraceFailures,
  getTraceFailureDiagnostic,
  getTraceValidationLinks,
  getTraceGaps,
  getTraceUncertainties,
  searchTraceEvidence,
} = createTraceAnalysisClient((operation, body) => {
  if (body.source !== "TARGET" && body.source !== "IMPORTED") {
    return Promise.reject(new Error("Select a Console trace for this operation."));
  }
  return post(`/api/console/v1/traces/analysis/${operation}`, body);
});

export function fetchRecentActivities(
  request?: RecentActivityRequest,
  security?: SecurityState,
): Promise<RecentActivityResponse> {
  return post("/api/console/v1/activity/recent", {
    cursor: request?.cursor ?? "",
    sessionId: request?.sessionId ?? "",
    limit: request?.limit ?? 0,
  }, security);
}

export type ActivityStreamCallbacks = {
  onActivity: (activity: Activity) => void;
  onConnection?: (fact: ConnectionFact) => void;
  onContinuity?: (continuity: Continuity) => void;
  onReplayGap?: (reason: string) => void;
  onBaselineRefreshed?: (observedAt?: string) => void;
  onError?: (error: Error) => void;
  onClose?: () => void;
};

export function openActivityStream(
  callbacks: ActivityStreamCallbacks,
  security: SecurityState,
  afterCursor?: string,
): () => void {
  return openStream(
    {
      url: "/api/console/v1/activity/stream",
      body: { afterCursor: afterCursor ?? "" },
      tabId: security.tabId,
      csrfToken: security.csrfToken,
    },
    callbacks,
  );
}
