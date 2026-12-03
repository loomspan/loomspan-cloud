import { ApplicationProblem, applicationJSON, applicationPath, applicationResponse, type CloudRequest } from "../cloud/applicationApi";
import { pairedBody, pairedError, BrowserAPIError, pairedJSON, pairedRequest, type SecurityState } from "./client";
import type {
  BrowserErrorDetails, SavedUploadBulkResult, SavedUploadConfirmation, SavedUploadEntry,
  SavedUploadInspection, SavedUploadPreview,
} from "./contracts";
import { createTraceAnalysisClient } from "./traceAnalysis";

const localBase = "/api/console/v1/uploads";
const ndjson = { "Content-Type": "application/x-ndjson" };

function postJSON(body: object, signal?: AbortSignal) {
  return { method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body), signal };
}

function saveQuery(confirmation: SavedUploadConfirmation) {
  if (!validUploadId(confirmation.uploadId)) throw new Error("The saved upload ID is invalid.");
  const query = new URLSearchParams({
    mode: "save",
    destination: confirmation.destination,
    uploadId: confirmation.uploadId,
    recordedNamespace: confirmation.recordedNamespace,
  });
  if (confirmation.overwrite) query.set("overwrite", "true");
  return query;
}

function importRequest(file: File, signal?: AbortSignal) {
  return { method: "POST", headers: ndjson, body: file, signal };
}

function localCollection(namespace: string) {
  return localBase + "/" + encodeURIComponent(namespace);
}

function cloudCollection(namespace: string) {
  return applicationPath(namespace, "uploads");
}

export function validUploadId(uploadId: unknown): uploadId is string {
  return typeof uploadId === "string" && uploadId.length === 64 && !/[^a-f0-9]/.test(uploadId);
}

function item(collection: (namespace: string) => string, namespace: string, uploadId: string) {
  if (!validUploadId(uploadId)) throw new Error("The saved upload ID is invalid.");
  return collection(namespace) + "/" + uploadId;
}

function scopedAnalysisBody({ traceId: _recordedId, ...body }: { traceId: string; [field: string]: unknown }) {
  return body;
}

type NullablePreview = Omit<SavedUploadPreview, "permittedDestinations"> & { permittedDestinations: string[] | null };
type UploadCollection = { uploads: SavedUploadEntry[] | null };

function normalizePreview(preview: NullablePreview): SavedUploadPreview {
  return { ...preview, permittedDestinations: preview.permittedDestinations ?? [] };
}

function reportAnalysisError<T>(request: Promise<T>, signal: AbortSignal, onError?: (error: unknown) => void) {
  return request.catch((error: unknown) => {
    if (!signal.aborted) onError?.(error);
    throw error;
  });
}

export function localSavedUploads(security: SecurityState, onAnalysisError?: (error: unknown) => void) {
  const read = <T>(path: string, body: object, signal?: AbortSignal) =>
    pairedRequest(path, postJSON(body, signal))
      .then((response) => pairedJSON<T>(response, signal));
  return {
    namespaces: (signal: AbortSignal) => read<{ namespaces: string[] | null }>(localBase + "/namespaces", {}, signal)
      .then(({ namespaces }) => namespaces ?? []),
    list: (namespace: string, signal: AbortSignal) => read<UploadCollection>(localCollection(namespace) + "/list", {}, signal)
      .then(({ uploads }) => uploads ?? []),
    preview: (namespace: string, file: File, signal: AbortSignal) =>
      pairedRequest(localCollection(namespace) + "/import?mode=preview", importRequest(file, signal), security)
        .then((response) => pairedJSON<NullablePreview>(response, signal)).then(normalizePreview),
    save: (confirmation: SavedUploadConfirmation, file: File, signal: AbortSignal) =>
      pairedRequest(localCollection(confirmation.destination) + "/import?" + saveQuery(confirmation), importRequest(file, signal), security)
        .then((response) => pairedJSON<SavedUploadInspection>(response, signal)),
    inspect: (namespace: string, uploadId: string, signal: AbortSignal) =>
      read<SavedUploadInspection>(item(localCollection, namespace, uploadId) + "/inspect", {}, signal),
    analysis: (namespace: string, uploadId: string, signal: AbortSignal) =>
      createTraceAnalysisClient((operation, body) => reportAnalysisError(
        read(item(localCollection, namespace, uploadId) + "/analysis/" + operation, scopedAnalysisBody(body), signal), signal, onAnalysisError), "SAVED_UPLOAD"),
    rawURL: (namespace: string, uploadId: string) => item(localCollection, namespace, uploadId) + "/raw",
    async remove(namespace: string, uploadId: string, signal: AbortSignal) {
      const response = await pairedRequest(item(localCollection, namespace, uploadId) + "/delete", postJSON({}, signal), security);
      if (!response.ok) await pairedJSON(response, signal);
    },
    async deleteAll(signal: AbortSignal): Promise<SavedUploadBulkResult> {
      const response = await pairedRequest(localBase + "/delete-all", postJSON({ confirmed: true }, signal), security);
      // A scan failure includes the authoritative progress in the ordinary error envelope.
      if (response.status === 503) {
        const result = await pairedBody<SavedUploadBulkResult>(response, signal);
        if (result.error && Number.isInteger(result.deletedCount) && Number.isInteger(result.failedCount)) return result;
        if (result.error) throw pairedError(result.error, response.status);
        throw new Error("Console returned invalid bulk removal results.");
      }
      return pairedJSON(response, signal);
    },
  };
}

export function cloudSavedUploads(request: CloudRequest, onAnalysisError?: (error: unknown) => void) {
  const path = (namespace: string, uploadId: string) => item(cloudCollection, namespace, uploadId);
  return {
    list: (namespace: string, signal: AbortSignal) => applicationJSON<UploadCollection>(request, cloudCollection(namespace), { signal })
      .then(({ uploads }) => uploads ?? []),
    preview: (namespace: string, file: File, signal: AbortSignal) =>
      applicationJSON<NullablePreview>(request, cloudCollection(namespace) + "?mode=preview", importRequest(file, signal)).then(normalizePreview),
    save: (confirmation: SavedUploadConfirmation, file: File, signal: AbortSignal) =>
      applicationJSON<SavedUploadInspection>(request, cloudCollection(confirmation.destination) + "?" + saveQuery(confirmation), importRequest(file, signal)),
    inspect: (namespace: string, uploadId: string, signal: AbortSignal) =>
      applicationJSON<SavedUploadInspection>(request, path(namespace, uploadId), { signal }),
    analysis: (namespace: string, uploadId: string, signal: AbortSignal) =>
      createTraceAnalysisClient((operation, body) => reportAnalysisError(
        applicationJSON(request, path(namespace, uploadId) + "/analysis/" + operation, postJSON(scopedAnalysisBody(body), signal)), signal, onAnalysisError), "SAVED_UPLOAD"),
    rawURL: (namespace: string, uploadId: string) => path(namespace, uploadId) + "/raw",
    async remove(namespace: string, uploadId: string, signal: AbortSignal) {
      await applicationResponse(request, path(namespace, uploadId), { method: "DELETE", signal });
    },
  };
}

type Quota = { currentUsageBytes: number; effectiveLimitBytes: number; excessBytes: number };

export function uploadProblem(error: unknown): { message: string; code?: string; details?: BrowserErrorDetails; quota?: Quota } {
  if (error instanceof BrowserAPIError) return error;
  const message = error instanceof Error ? error.message : "The saved upload operation could not be completed.";
  if (!(error instanceof ApplicationProblem) || !error.details || typeof error.details !== "object") return { message };
  const { code, details, currentUsageBytes, effectiveLimitBytes, excessBytes } = error.details as {
    code?: string; details?: BrowserErrorDetails;
  } & Partial<Quota>;
  const quota = code === "manual_upload_quota_exceeded" && typeof currentUsageBytes === "number" &&
    typeof effectiveLimitBytes === "number" && typeof excessBytes === "number"
    ? { currentUsageBytes, effectiveLimitBytes, excessBytes } : undefined;
  return { message, code, details, quota };
}
