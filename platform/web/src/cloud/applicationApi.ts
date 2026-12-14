import { CloudAuthProblem } from "./auth";
import { BrowserDisconnected, isGatewayFailure } from "../app/browserTransport";

export type ApplicationRole = "Owner" | "Manager" | "Caller";
export type DiscoveredApplication = {
  applicationId: string;
  namespace: string;
  role: ApplicationRole;
  documentationUrl: string;
};

export type ApplicationStatus = {
  state: "Active" | "Deleting";
  servingStatus: string;
  latestOperation: {
    operation: string;
    requestId: string;
    targetVersion: string;
    status: "pending" | "succeeded" | "failed" | "outcome_unknown";
    message?: string;
  } | null;
  lastConfirmation: { operation: string; confirmedAt: string } | null;
  restoreFailure: { message: string } | null;
};

type AcceptedApplicationDeletion = {
  applicationId: string;
  namespace: string;
  state: "Deleting";
};

type ValidationReport = {
  engineReport: { valid: boolean; issues: unknown[]; skills: unknown[] };
  cloudIssues: unknown[];
  missingVariables: { name: string; source: string; path: string }[];
};

export type CompletedValidation = ValidationReport & { status: "completed"; completedAt: string };
export type Validation = CompletedValidation | { status: "unavailable"; message: string };

export type StagedPack = {
  stagedRevisionId: string;
  current: boolean;
  stagedBy: string;
  stagedAt: string;
  validation: CompletedValidation | null;
};

export type StageFeedback = { stagedRevisionId: string; validation: Validation };
export type PackHistory = {
  staged: StagedPack[];
  published: { current: boolean; publicationVersion: string }[];
};
export type PublicationAction = { operation: "publish"; selectedRevisionId: string; currentStagedRevisionId?: string }
  | { operation: "restart" };
type Receipt = NonNullable<ApplicationStatus["latestOperation"]>;
export type PublicationResult = { kind: "receipt"; receipt: Receipt }
  | { kind: "stale"; current: string }
  | { kind: "rejected"; message: string; busyRequest?: string }
  | { kind: "unknown" };

function nonblank(value: unknown): value is string {
  return typeof value === "string" && value.trim() !== "";
}

function isReceipt(body: Record<string, unknown>, action: PublicationAction, status: number): body is Receipt {
  if (body.operation !== action.operation || !nonblank(body.requestId) || !nonblank(body.targetVersion)) return false;
  switch (body.status) {
    case "succeeded": return status === 200 && body.message === undefined &&
      nonblank(body.confirmedAt) && Number.isFinite(Date.parse(body.confirmedAt));
    case "failed": return status >= 400 && typeof body.message === "string";
    case "outcome_unknown": return status === 502 && nonblank(body.message);
    default: return false;
  }
}

export async function submitPublication(request: CloudRequest, id: string, action: PublicationAction,
  signal: AbortSignal): Promise<PublicationResult> {
  const { operation, ...selection } = action;
  const response = await sendApplicationRequest(request, applicationPath(id, operation), {
    method: "POST", signal,
    ...(operation === "publish" && { headers: { "Content-Type": "application/json" }, body: JSON.stringify(selection) }),
  });
  // HTTP failures can carry definitive receipts, including a durable 502 outcome_unknown.
  const raw = await responseText(response, signal);
  let parsed: unknown;
  try { parsed = JSON.parse(raw); } catch { /* A gateway can return plain text. */ }
  const body = parsed && typeof parsed === "object" ? parsed as Record<string, unknown> : {};
  const status = response.status;
  // An engine rejection can carry its original HTTP status (even 403) and an empty diagnostic.
  if (isReceipt(body, action, status)) return { kind: "receipt", receipt: body };
  if ([401, 403, 404].includes(status)) {
    throw new ApplicationProblem(nonblank(body.message) ? body.message : "Application access unavailable.", status);
  }
  if (isGatewayFailure(response)) throw new CloudDisconnected();
  if (status === 409 && body.code === "stale_selection" && action.operation === "publish" &&
    body.selectedRevisionId === action.selectedRevisionId && nonblank(body.currentStagedRevisionId)) {
    return { kind: "stale", current: body.currentStagedRevisionId };
  }
  if (nonblank(body.message) && ((status === 200 && operation === "publish" && body.code === "already_published") ||
      (status >= 400 && status < 500 && !body.status))) {
    return { kind: "rejected", message: body.message,
      busyRequest: body.code === "publication_in_progress" && nonblank(body.requestId) ? body.requestId : undefined };
  }
  return { kind: "unknown" };
}
export type InvocationDocument = {
  raw: string;
  paths: Record<string, unknown>;
  info: { description?: string };
  "x-loomspan-publication-version"?: string;
};

export type CloudRequest = (path: string, init?: RequestInit) => Promise<Response>;

export class ApplicationProblem extends Error {
  constructor(message: string, readonly status?: number, readonly details?: unknown) {
    super(message);
  }

  get accessDenied() { return this.status === 403 || this.status === 404; }
}

export class CloudDisconnected extends BrowserDisconnected {
  constructor() { super("The connection to Loomspan Cloud was lost."); }
}

export const applicationListPath = "/api/cloud/v1/applications";

export function createApplication(request: CloudRequest, slug: string, signal: AbortSignal) {
  return applicationJSON<{ applicationId: string; namespace: string; existing: boolean }>(request, applicationListPath, {
    method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ slug }), signal,
  });
}

function applicationResourcePath(applicationId: string) {
  return applicationListPath + "/" + encodeURIComponent(applicationId);
}

export function applicationPath(applicationId: string, resource: string) {
  return applicationResourcePath(applicationId) + "/" + resource;
}

export function deleteApplication(request: CloudRequest, applicationId: string, signal: AbortSignal) {
  return applicationJSON<AcceptedApplicationDeletion>(request, applicationResourcePath(applicationId), { method: "DELETE", signal });
}

export function browserApplicationPath(applicationId: string, page: "documentation" | "management" | "variables" | "history" | "trace-storage" | "active-executions" | "runs" | "quotas") {
  return "/applications/" + encodeURIComponent(applicationId) + "/" + page;
}

type MeasuredQuota = { effectiveLimitBytes: string } & (
  { usedBytes: null; measuredAt: null } | { usedBytes: string; measuredAt: string }
);

export type ApplicationQuotaView = {
  manualUploads: { usedBytes: string; effectiveLimitBytes: string };
  retainedEngineTraces: MeasuredQuota;
  eligiblePackHistory: MeasuredQuota;
};

export function getApplicationQuotas(request: CloudRequest, applicationId: string, signal: AbortSignal) {
  return applicationJSON<ApplicationQuotaView>(request, applicationPath(applicationId, "quotas"), { signal });
}

export type InvocationRecord = {
  at: string;
  skill: string;
  arguments: Record<string, unknown>;
  files: { path: string; filename: string; contentType: string; byteCount: number }[];
  routingDecision: string;
  interface: string;
  email?: string;
  integrationId?: string;
  endUserId?: string;
};

export type OperationRecord = {
  at: string;
  actor: string;
  action: string;
  requestId?: string;
  event?: string;
  status?: string;
  stagedRevisionId?: string;
  targetVersion?: string;
  name?: string;
  email?: string;
  integrationId?: string;
  keyId?: string;
  previousRole?: ApplicationRole | null;
  newRole?: ApplicationRole | null;
};

export type HistoryPage = { entries: (InvocationRecord | OperationRecord)[]; nextCursor: string | null };

export function documentationPath(applicationId: string, discovered?: DiscoveredApplication) {
  const expected = applicationPath(applicationId, "openapi.json");
  if (!discovered) return expected;

  let url: URL;
  try {
    url = new URL(discovered.documentationUrl);
  } catch {
    throw new ApplicationProblem("This application returned an invalid documentation URL.");
  }
  if (url.origin !== location.origin || url.pathname !== expected || url.username || url.password || url.hash || url.search ||
      url.href !== location.origin + expected) {
    throw new ApplicationProblem("This application returned an invalid documentation URL.");
  }
  return url.pathname;
}

async function sendApplicationRequest(request: CloudRequest, path: string, init?: RequestInit) {
  try {
    return await request(path, init);
  } catch (error) {
    if (init?.signal?.aborted || error instanceof CloudAuthProblem) throw error;
    throw new CloudDisconnected();
  }
}

export async function applicationResponse(request: CloudRequest, path: string, init?: RequestInit) {
  const response = await sendApplicationRequest(request, path, init);
  if (isGatewayFailure(response)) throw new CloudDisconnected();
  if (response.ok) return response;

  const body = await responseText(response, init?.signal);
  let details: unknown;
  try { details = JSON.parse(body); } catch { /* Some HTTP errors do not return JSON. */ }
  const message = details && typeof details === "object" && "message" in details && typeof details.message === "string"
    ? details.message : "Loomspan Cloud could not complete the request.";
  throw new ApplicationProblem(message, response.status, details);
}

export async function applicationJSON<T>(request: CloudRequest, path: string, init?: RequestInit): Promise<T> {
  const response = await applicationResponse(request, path, init);
  return JSON.parse(await responseText(response, init?.signal)) as T;
}

async function responseText(response: Response, signal?: AbortSignal | null) {
  try {
    return await response.text();
  } catch (error) {
    if (signal?.aborted) throw error;
    throw new CloudDisconnected();
  }
}

export async function readInvocationDocument(
  request: CloudRequest, id: string, discovered: DiscoveredApplication | undefined, signal: AbortSignal,
): Promise<InvocationDocument> {
  const response = await applicationResponse(request, documentationPath(id, discovered), { signal });
  const raw = await responseText(response, signal);
  const document = JSON.parse(raw) as Omit<InvocationDocument, "raw">;
  if (!document || !document.info || !document.paths || typeof document.paths !== "object" || Array.isArray(document.paths)) {
    throw new ApplicationProblem("Loomspan Cloud returned an invalid invocation document.");
  }
  return { ...document, raw };
}
