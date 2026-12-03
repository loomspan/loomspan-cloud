import type { RetainedRun, RetainedRunCollection, RetainedRunInspection } from "../api/contracts";
import { createTraceAnalysisClient, type TraceAnalysisRequest } from "../api/traceAnalysis";
import { ApplicationProblem, applicationJSON, applicationPath, type CloudRequest } from "./applicationApi";

export function retainedSessionPath(collection: string, sessionId: string) {
  return collection + "/" + encodeURIComponent(sessionId);
}

export function retainedProblemCode(error: unknown) {
  const details = error instanceof ApplicationProblem ? error.details : undefined;
  return details && typeof details === "object" && "code" in details ? details.code : undefined;
}

export function retainedAccessDenied(error: unknown) {
  return error instanceof ApplicationProblem &&
    (error.status === 401 || error.status === 403 || (error.status === 404 && !retainedProblemCode(error)));
}

export function cloudRetainedRuns(request: CloudRequest, applicationId: string) {
  const collection = applicationPath(applicationId, "runs");
  const item = (sessionId: string) => retainedSessionPath(collection, sessionId);
  const matches = (run: RetainedRun) => run?.applicationId === applicationId && run?.source === "RETAINED_RUN";
  return {
    async list(signal: AbortSignal) {
      const result = await applicationJSON<RetainedRunCollection>(request, collection, { signal, cache: "no-store" });
      if (!Array.isArray(result.runs) || !result.runs.every(matches) || typeof result.loading !== "boolean") {
        throw new Error("Run history did not match the selected application.");
      }
      return result;
    },
    async inspect(sessionId: string, signal: AbortSignal) {
      const result = await applicationJSON<RetainedRunInspection>(request, item(sessionId), { signal, cache: "no-store" });
      if (!matches(result) || result.sessionId !== sessionId || result.summary?.source !== "RETAINED_RUN" ||
          result.summary.traceId !== result.traceId || result.summary.sessionId !== sessionId) {
        throw new Error("The trace did not match the selected run.");
      }
      return result;
    },
    analysis(sessionId: string, signal: AbortSignal, onError: (error: unknown) => void) {
      return createTraceAnalysisClient(<T>(operation: string, body: TraceAnalysisRequest) => applicationJSON<T>(request, item(sessionId) + "/analysis/" + operation, {
        signal, cache: "no-store", method: "POST", headers: { "Content-Type": "application/json" }, body: JSON.stringify(body),
      }).catch((error: unknown) => {
        if (!signal.aborted) onError(error);
        throw error;
      }), "RETAINED_RUN");
    },
    rawURL: (sessionId: string) => item(sessionId) + "/raw",
  };
}
