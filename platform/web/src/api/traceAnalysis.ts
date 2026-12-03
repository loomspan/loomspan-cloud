import type { TraceSource, TraceAnalysisSummary, TraceFrame, TraceRecord, TraceAnalysisPage, TraceRange, TraceUsage, TraceAttempt, TraceRetry, TraceFailure, TraceFailureDiagnostic, TraceValidation, TraceGap, TraceUncertainty, TraceSearchPage, PlanSummary } from "./contracts";

type TraceFrameFilter = { frameIds?: string[]; parentFrameId?: string; frameType?: string; route?: string; skillName?: string; outcome?: string; attemptId?: string; retrySequenceId?: string; validationStatus?: string; failureId?: string };
type TraceRecordFilter = { types?: string[]; frameId?: string; route?: string; minSequence?: number; maxSequence?: number; minTimestampMillis?: number; maxTimestampMillis?: number; attemptId?: string; retrySequenceId?: string; validationStatus?: string; failureId?: string };

type TraceAnalysisRequest = { traceId: string; source: TraceSource; [field: string]: unknown };

export function createTraceAnalysisClient(request: <T>(operation: string, body: TraceAnalysisRequest) => Promise<T>) {
  function getTraceAnalysisSummary(traceId: string, source: TraceSource = "TARGET"): Promise<TraceAnalysisSummary> { return request("summary", { traceId, source }); }
  function getTraceFrames(traceId: string, cursor?: string, filter: TraceFrameFilter = {}, order = "CANONICAL", source: TraceSource = "TARGET", projection: "COMPACT" | "DETAILED" = "COMPACT", pageSize = 100): Promise<TraceAnalysisPage<TraceFrame>> { return request("frames", { traceId, source, pageSize, cursor: cursor ?? "", filter, order, projection }); }
  function getTraceRecords(traceId: string, cursor?: string, filter: TraceRecordFilter = {}, source: TraceSource = "TARGET"): Promise<TraceAnalysisPage<TraceRecord>> { return request("records", { traceId, source, pageSize: 1000, cursor: cursor ?? "", filter, representation: "LOGICAL" }); }
  function getTracePlans(traceId: string, cursor?: string, planId?: string, source: TraceSource = "TARGET"): Promise<TraceAnalysisPage<PlanSummary>> { return request("plans", { traceId, source, pageSize: 100, cursor: cursor ?? "", ...(planId ? { planId } : {}) }); }
  function getTraceUsage(traceId: string, source: TraceSource = "TARGET"): Promise<TraceUsage> { return request("usage", { traceId, source }); }
  function getContentRange(traceId: string, contentRef: string, cursor?: string, source: TraceSource = "TARGET"): Promise<TraceRange> { return request("content-range", { traceId, source, contentRef, maxBytes: 65536, continueCursor: cursor ?? "" }); }
  function getRawRecordRange(traceId: string, recordSequence: number, cursor?: string, source: TraceSource = "TARGET"): Promise<TraceRange> { return request("raw-record-range", { traceId, source, recordSequence, maxBytes: 65536, continueCursor: cursor ?? "" }); }
  function traceFactPage<T>(operation: string, traceId: string, cursor?: string, source: TraceSource = "TARGET"): Promise<TraceAnalysisPage<T>> { return request(operation, { traceId, source, pageSize: 100, cursor: cursor ?? "" }); }
  const getTraceAttempts = (traceId: string, cursor?: string, source: TraceSource = "TARGET") => traceFactPage<TraceAttempt>("attempts", traceId, cursor, source);
  const getTraceRetries = (traceId: string, cursor?: string) => traceFactPage<TraceRetry>("retries", traceId, cursor);
  async function getTraceFailures(traceId: string, cursor?: string, source: TraceSource = "TARGET"): Promise<TraceAnalysisPage<TraceFailure>> {
    const page = await traceFactPage<TraceFailure>("failures", traceId, cursor, source);
    for (const failure of page.items) {
      if ("kind" in failure && (failure.kind !== "planner_inability" || failure.classification !== "RECOVERABLE")) {
        throw new Error("Trace failure contained an invalid kind.");
      }
    }
    return page;
  }
  const getTraceFailureDiagnostic = (traceId: string, failureId: string, ordinal: number, source: TraceSource = "TARGET") => request<TraceFailureDiagnostic>("failure-diagnostic", { traceId, source, failureId, ordinal });
  const getTraceValidationLinks = (traceId: string, cursor?: string) => traceFactPage<TraceValidation>("validation-links", traceId, cursor);
  const getTraceGaps = (traceId: string, cursor?: string) => traceFactPage<TraceGap>("gaps", traceId, cursor);
  const getTraceUncertainties = (traceId: string, cursor?: string) => traceFactPage<TraceUncertainty>("uncertainties", traceId, cursor);
  function searchTraceEvidence(traceId: string, text: string, cursor?: string, source: TraceSource = "TARGET"): Promise<TraceSearchPage> { return request("search", { traceId, source, text, pageSize: 100, cursor: cursor ?? "" }); }
  return {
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
  };
}

export type TraceAnalysisClient = ReturnType<typeof createTraceAnalysisClient>;
