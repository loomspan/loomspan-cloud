import { createContext } from "react";
import type { TraceAnalysisClient } from "../api/traceAnalysis";

export const TraceAnalysisContext = createContext<Pick<TraceAnalysisClient,
  "getContentRange" | "getRawRecordRange" | "getTraceRecords" | "getTraceFailureDiagnostic"
> | undefined>(undefined);
