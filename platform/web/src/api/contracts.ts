export type BrowserErrorCode =
  | "INVALID_REQUEST"
  | "BROWSER_SECURITY_REJECTED"
  | "PAIRING_REJECTED"
  | "SESSION_REQUIRED"
  | "LIMIT_EXCEEDED"
  | "RATE_LIMITED"
  | "PAIRING_UNAVAILABLE"
  | "METHOD_NOT_ALLOWED"
  | "NOT_FOUND"
  | "INVALID_ARGUMENT"
  | "TARGET_AUTHENTICATION_REQUIRED"
  | "TARGET_ACCESS_BLOCKED"
  | "TARGET_UNAVAILABLE"
  | "INCOMPATIBLE_TARGET"
	| "INCOMPATIBLE_ARTIFACT"
  | "TARGET_CHANGED"
  | "INVALID_CURSOR"
  | "STALE_CURSOR"
  | "ARTIFACT_EXPIRED"
  | "ARTIFACT_IN_USE"
	| "ARTIFACT_ALREADY_EXISTS"
  | "INVALID_ARTIFACT"
  | "LIVE_MONITORING_UNAVAILABLE"
  | "LOCAL_STORAGE_UNAVAILABLE"
	| "CONFIRMATION_REQUIRED"
	| "MCP_STATE_CHANGED"
  | "CONSOLE_ERROR";

export type MCPState = "DISABLED" | "ENABLED" | "DISABLED_INVALID";

export type MCPSetup = {
  client: string;
  scope: string;
  guidance: string;
};

export type MCPStatus = {
  endpoint: string;
  state: MCPState;
  diagnostic?: string;
  setup: MCPSetup[];
};

export type MCPCredentialResponse = MCPStatus & { credential: string };

export type TargetStatus = {
  observedAt: string;
  targetScopeId?: string;
  targetSelection: "NONE" | "SELECTED";
  targetConnection: "NOT_APPLICABLE" | "UNKNOWN" | "REACHABLE" | "UNAVAILABLE";
  targetAuthentication:
    | "NOT_APPLICABLE"
    | "UNKNOWN"
    | "REQUIRED"
    | "ESTABLISHED"
    | "BLOCKED";
  javaGoCompatibility:
    | "NOT_APPLICABLE"
    | "NOT_CHECKED"
    | "COMPATIBLE"
    | "INCOMPATIBLE";
  runtimeIdentity: "NOT_APPLICABLE" | "NOT_ESTABLISHED" | "ESTABLISHED";
  instanceId?: string;
  liveMonitoring: "NOT_APPLICABLE" | "UNKNOWN" | "AVAILABLE" | "UNAVAILABLE";
};

export type TargetResponse = {
  address?: string;
  unencrypted: boolean;
  status: TargetStatus;
};

export type BrowserErrorDetails = {
  expectedCompatibilityVersion?: string;
  observedCompatibilityVersion?: string;
  currentTargetScopeId?: string;
  transportCategory?: string;
  limitName?: string;
  limitValue?: number;
  rawDownloadAvailable?: boolean;
};

export type ErrorEnvelope = {
  error: {
    code: BrowserErrorCode;
    message: string;
    targetScopeId?: string;
    details?: BrowserErrorDetails;
  };
};

export type BootstrapResponse = {
  processId: string;
  consoleVersion: string;
  workspacePath: string;
  tabId: string;
  csrfToken: string;
  target: TargetResponse;
  targetFormDefaults: {
    address: string;
    applicationKey: string;
  };
};

export type PairingLinkResponse = {
  pairingUrl: string;
};

export type InstanceStatus = {
  targetScopeId: string;
  instanceId: string;
  consoleCompatibilityVersion: string;
  observedAt: string;
  liveMonitoringAvailable: boolean;
  registeredSkillCount: number;
  activeExecutionCount: number;
  catalogedTraceCount: number;
  tracePersistencePolicy: string;
  completionGraceTtl: string;
  traceCatalogMetadataTtl: string;
  namespaces: NamespacePublication[];
};

export type NamespacePublication = {
  namespace: string;
  generationId: string;
  publicationVersion: string | null;
  tracePersistencePolicy: "NEVER" | "ONERROR" | "ALWAYS";
  missionTimeout: string;
  priorGenerationsDrained: boolean;
};

type SkillLocation =
  | { kind: "YAML"; declaration: "YAML"; sourcePath: string; executorName?: never; beanName?: never; method?: never }
  | { kind: "JAVA"; declaration: "YAML"; sourcePath: string; executorName: string; beanName: string; method: string }
  | { kind: "JAVA"; declaration: "SKILL_METHOD"; sourcePath?: never; executorName?: never; beanName: string; method: string };

export type SkillSummary = SkillLocation & { registeredName: string; namespace: string; localName: string; href?: string };
export type SkillDetail = { targetScopeId: string; registeredName: string; namespace: string; localName: string; outputSchema: string | null } & (
  | (Extract<SkillLocation, { declaration: "YAML" }> & { yaml: string })
  | (Extract<SkillLocation, { declaration: "SKILL_METHOD" }> & { yaml?: never })
);

export type FramePathEntry = {
  frameId: string;
  frameType: string;
  route: string;
};

export type ActiveBranch = {
  planId: string | null;
  taskId: string | null;
  stepNumber: number | null;
  parallelGroup: string | null;
  effectiveConcurrency: boolean | null;
  path: FramePathEntry[];
};

export type Usage = {
  skillInvocations: number;
  toolInvocations: number;
  linterRetries: number;
  modelCalls: number;
  providerAttempts: number;
  promptUnits: number;
  completionUnits: number;
  usageUnits: number;
  exactModelResponses: number;
  heuristicModelResponses: number;
  unavailableModelResponses: number;
};

export type ConfiguredLimits = {
  maxSkillInvocations: number;
  maxToolInvocations: number;
  maxLinterRetries: number;
  maxModelCalls: number;
  maxProviderAttempts: number;
  maxUsageUnits: number;
};

export type ActiveExecution = {
  targetScopeId: string;
  sessionId: string;
  traceId: string;
  lastCanonicalSequence: number;
  startedAt: string;
  updatedAt: string;
  elapsedMillis: number;
  entrySkill: string;
  generationId: string;
  entryNamespace: string;
  namespaceGenerationIds: Record<string, string>;
  status: string;
  phase: string;
  summary: string;
  activeBranches: ActiveBranch[];
  usage: Usage;
  configuredLimits: ConfiguredLimits;
};

export type Trace = {
  targetScopeId: string;
  traceId: string;
  sessionId: string;
  entrySkill: string;
  generationId: string;
  entryNamespace: string;
  namespaceGenerationIds: Record<string, string>;
  outcome: string;
  finalizedAt: string;
  sizeBytes: number;
  persistencePolicy: string;
  applicationTraceExpiresAt: string;
  localAvailable: boolean;
  artifactHandle?: string;
  applicationAvailability?: string;
};

export type TransientTraceSource = "TARGET" | "IMPORTED";
export type PersistentTraceSource = "SAVED_UPLOAD" | "RETAINED_RUN";
export type TraceSource = TransientTraceSource | PersistentTraceSource;
export type EvidenceEnvelope = { source: TraceSource; targetScopeId?: string };

export type RetainedRun = {
  applicationId: string;
  sessionId: string;
  traceId: string;
  source: "RETAINED_RUN";
  entrySkill: string;
  startedAt: string;
  elapsedMillis: number;
  outcome: string;
};

export type RetainedRunCollection = { runs: RetainedRun[]; loading: boolean };
export type RetainedRunInspection = RetainedRun & { summary: TraceAnalysisSummary };

export type SavedUploadEntry = {
  namespace: string;
  uploadId: string;
  traceId: string;
  sizeBytes: number;
  confirmedAt: string;
};

export type SavedUploadPreview = {
  uploadId: string;
  traceId: string;
  recordedNamespace: string;
  proposedDestination: string;
  permittedDestinations: string[];
};

export type SavedUploadConfirmation = Pick<SavedUploadPreview, "uploadId" | "recordedNamespace"> & {
  destination: string;
  overwrite?: boolean;
};

export type SavedUploadInspection = SavedUploadEntry & {
  source: "SAVED_UPLOAD";
  metadata: Omit<Trace, "targetScopeId" | "localAvailable" | "artifactHandle" | "applicationAvailability">;
};

export type SavedUploadBulkResult = { deletedCount: number; failedCount: number; error?: ErrorEnvelope["error"] };

export type AcquiredArtifact = {
	 source: TransientTraceSource;
	 targetScopeId?: string;
  artifactHandle: string;
  traceId: string;
  sessionId: string;
  outcome: string;
  finalizedAt: string;
  localBytes: number;
  acquiredAt: string;
  lastUsedAt: string;
  expiresAt: string;
  hasIdleExpiry: boolean;
};

export type StoredEntry = {
	 source: TransientTraceSource;
	 targetScopeId?: string;
  traceId: string;
  sessionId: string;
  outcome: string;
  persistencePolicy: string;
  finalizedAt: string;
  acquiredAt: string;
  lastUsedAt: string;
  expiresAt: string;
  hasIdleExpiry: boolean;
  localBytes: number;
  applicationTraceExpiresAt?: string;
  applicationAvailability?: string;
  localAvailable: boolean;
  activePin: boolean;
};

export type StorageSnapshot = {
  workspaceLabel: string;
  maxBytes: number;
  unlimited: boolean;
  idleTtl: string;
  neverExpire: boolean;
  chargedBytes: number;
  acquiredCount: number;
  entries: StoredEntry[];
};

export type Page<T> = {
  targetScopeId: string;
  items: T[];
  hasMore: boolean;
  nextCursor: string | null;
  observedAt: string;
};

export type TraceAnalysisSummary = EvidenceEnvelope & {
 entrySkill: string; generationId: string; entryNamespace: string; namespaceGenerationIds: Record<string,string>;
  traceId: string; sessionId: string; outcome: string;
  terminalFailureId: string | null; recordCount: number; frameCount: number;
  attemptCount: number; retryCount: number; validationCount: number;
  failureCount: number; payloadCount: number; gapCount: number;
  uncertaintyCount: number; rootFrameIds: string[];
  attributedUsage: TraceUsageValue; terminalUsage: TraceUsageValue;
  unattributedUsage: TraceUsageValue; unframedAttributedUsage: TraceUsageValue;
  usageComplete: boolean;
  configuredLimits: ConfiguredLimits | null;
};
export type TraceFrame = {
  frameId: string; parentFrameId: string | null; childFrameIds?: string[];
  frameType: string; route: string; openedTimestampMillis: number;
  closedTimestampMillis: number | null; inclusiveDurationMillis: number | null;
  selfDurationMillis: number | null; directUsage: TraceUsageValue;
  directUsageComplete: boolean; descendantUsage: TraceUsageValue;
  descendantUsageComplete: boolean; inclusiveUsage: TraceUsageValue;
  inclusiveUsageComplete: boolean;
  skillNames: string[]; outcome: string | null; attemptIds: string[];
  retrySequenceIds: string[]; validationStatuses: string[]; failureIds: string[];
  planId?: string | null; taskId?: string | null; stepNumber?: number | null;
  parallelGroup?: string | null; effectiveConcurrency?: boolean | null;
};
export type TraceRecord = {
 executingNamespace?: string; executingGenerationId?: string;
  sequence: number; type: string; failureId?: string; validationStatus?: string; frameId: string; parentFrameId: string;
  frameType: string; route: string; threadName: string; timestampMillis: number;
  representation: string; isChunk: boolean; isEnvelope: boolean;
  content?: TraceContentDescriptor; resultAssembly?: { skillName: string; owningMissionFrameId: string; planId?: string; modelContributionRequired: boolean; outputBindings: { destination: string; sourceKind: "input" | "child_result"; sourcePath: string; parentMissionFrameId: string; sourceTaskId?: string; sourceSkill?: string }[] }; resultForwarding?: { skillName: string; planId: string; linkedTaskId: string; capabilityName: string }; plan?: PlanReference; planUpdate?: PlanUpdate;
};
export type TraceContentDescriptor = { role: "DATA" | "RECONSTRUCTED" | "DIAGNOSTIC"; contentType: string; encoding: "UTF8" | "BINARY"; retainedBytes: number; available: boolean; complete: boolean; inlineEligibility: boolean; inlineOmission?: "PER_VALUE_LIMIT" | "AGGREGATE_LIMIT" | "UNAVAILABLE" | "INCOMPLETE"; contentRef?: string; inlineContent?: string };
export type PlanFieldChange = { taskId?: string; field: "status" | "note"; before: string | null; after: string | null };
export type PlanUpdate =
  | { previousSequence: number; availability: "AVAILABLE"; changes: PlanFieldChange[] }
  | { previousSequence: number; availability: "LIMIT_EXCEEDED" };

export type PlanReference = { planId: string; capabilityName: string };
export type PlanTask = {
  stepNumber: number; taskId: string; title: string; status: string;
  capabilityName: string | null; intent: string | null; dependsOn: string[];
  expectedOutputs: string[]; parallelGroup: string | null; note: string | null;
  assignedFrameId: string | null; effectiveConcurrency: boolean | null;
  failureIds: string[];
};
export type PlanExecutionUnit = {
  position: number; parallelGroup: string | null; taskIds: string[];
  effectiveConcurrency: boolean | null; observedOverlap: boolean | null;
};
export type PlanTransition = {
  sequence: number; kind: string; taskIds: string[]; parallelGroup: string | null;
  effectiveConcurrency: boolean | null; outcome: string;
};
export type PlanSummary = {
  planId: string; capabilityName: string; createdAt: string; status: string;
  creationSequence: number; traceRootFrameId: string; missionFrameId: string;
  planningFrameId: string; attemptId: string; retrySequenceId: string;
  tasks: PlanTask[]; executionUnits: PlanExecutionUnit[]; transitions: PlanTransition[];
};
export type TraceAnalysisPage<T> = EvidenceEnvelope & { items: T[]; hasMore: boolean; nextCursor: string | null };
export type TraceSearchCoverage = { query: string; caseSensitive: boolean; representation: "LOGICAL"; searchedFields: string[]; semanticContentCoverage: string; workComplete: boolean; limitations: { code: string; message: string }[] };
export type TraceSearchContentDescriptor = { contentId: string; contentRef: string };
export type TraceSearchPage = TraceAnalysisPage<TraceSearchResult> & { contentDescriptors: TraceSearchContentDescriptor[]; search: TraceSearchCoverage };
export type TraceRange = EvidenceEnvelope & { actualStart: number; actualEnd: number; totalLength: number; contentType: string; encoding: "TEXT" | "BASE64"; content: string; hasMore: boolean; nextCursor: string | null };
export type TraceAttemptDiagnosticDescriptor = { kind: string; contentType: string; text: string; truncated: boolean; captureLimitBytes: number };
export type TraceAttemptDiagnosticPayload = { diagnostics: TraceAttemptDiagnosticDescriptor[] };
export type TraceUsage = EvidenceEnvelope & { attributed: TraceUsageValue; unattributed: TraceUsageValue; unframedAttributed: TraceUsageValue; terminal: TraceUsageValue };
export type TraceUsageValue = { promptUnits: number; completionUnits: number; totalUnits: number };
export type TraceAttempt = { retrySequenceId: string; attemptId: string; attemptNumber: number;
  attemptReason: "INITIAL" | "SEMANTIC_RETRY" | "PROVIDER_RETRY"; providerAttemptNumber: number;
  outcome: "SUCCEEDED" | "FAILED" | "INCOMPLETE"; failureClassification?: string;
  failureCategory?: string; retryDecision?: string; retryDelayMillis: number;
  retryDelaySource?: string; httpStatus?: number; providerErrorType?: string;
  providerErrorCode?: string; contentRef?: string; usage: TraceUsageValue; usageComplete: boolean };
export type TraceRetry = { retrySequenceId: string; usage: TraceUsageValue; usageComplete: boolean };
export type TraceFailure = ({ classification: "RECOVERABLE"; kind?: "planner_inability" } | { classification: "TERMINAL"; kind?: never }) & { exceptionMessage: string | null; causedByFailureId?: string; failureId: string; terminal: boolean; sequence: number; timestampMillis: number;
  recordType: string; frameId: string; route: string; attemptId: string;
  retrySequenceId: string; validationStatus: string; exceptionType?: string; contextSummary?: string; diagnostics?: TraceDiagnosticDescriptor[];
  providerAttemptContentRef?: string };
export type TraceDiagnosticDescriptor = { ordinal: number; kind: string; contentType: string; truncated: boolean; captureLimitBytes: number; decodedBytes: number };
export type TraceFailureDiagnostic = EvidenceEnvelope & { failureId: string; descriptor: TraceDiagnosticDescriptor; text: string };
export type TraceValidation = { status: string; retrySequenceId: string; attemptId: string; attemptNumber: number };
export type TraceGap = { kind: string; frameId: string; attemptId: string };
export type TraceUncertainty = { kind: string; frameId: string };
export type TraceSearchResult = { sequence: number; recordType: string; frameId: string; matchOffset: number; matchLength: number; searchedField: string; contentId?: string };

export type ActivePage = Page<ActiveExecution> & {
  resumeCursor: string | null;
};

export type ActivityKind =
  | "TRACE_STARTED"
  | "FRAME_OPENED"
  | "FRAME_CLOSED"
  | "MODEL_REQUEST_SENT"
  | "MODEL_RESPONSE_RECEIVED"
  | "MODEL_ATTEMPT_FAILED"
  | "PLAN_CREATED"
  | "PLAN_UPDATED"
  | "PLAN_VALIDATION_FAILED"
  | "PLAN_RETRY_REQUESTED"
  | "TOOL_CALL_STARTED"
  | "TOOL_CALL_COMPLETED"
  | "TOOL_CALL_FAILED"
  | "RESULT_ASSEMBLED"
  | "RESULT_FORWARDED"
  | "STEP_STARTED"
  | "STEP_ACTION_REJECTED"
  | "STEP_COMPLETED"
  | "STEP_FAILED"
  | "ERROR_RECORDED"
  | "TRACE_COMPLETED"
  | "EXECUTION_OBSERVATION_ENDED";

export const ACTIVITY_KIND_LABELS: Record<ActivityKind, string> = {
  TRACE_STARTED: "Execution started",
  FRAME_OPENED: "Skill execution started",
  FRAME_CLOSED: "Skill execution completed",
  MODEL_REQUEST_SENT: "Model request sent",
  MODEL_RESPONSE_RECEIVED: "Model response received",
  MODEL_ATTEMPT_FAILED: "Provider attempt failed",
  PLAN_CREATED: "Plan created",
  PLAN_UPDATED: "Plan updated",
  PLAN_VALIDATION_FAILED: "Plan validation failed",
  PLAN_RETRY_REQUESTED: "Plan retry requested",
  TOOL_CALL_STARTED: "Tool call started",
  TOOL_CALL_COMPLETED: "Tool call completed",
  TOOL_CALL_FAILED: "Tool call failed",
  RESULT_FORWARDED: "Result forwarded",
 RESULT_ASSEMBLED: "Result assembled",
  STEP_STARTED: "Step started",
  STEP_ACTION_REJECTED: "Step action rejected",
  STEP_COMPLETED: "Step completed",
  STEP_FAILED: "Step failed",
  ERROR_RECORDED: "Execution error recorded",
  TRACE_COMPLETED: "Execution completed",
  EXECUTION_OBSERVATION_ENDED: "Execution observation ended",
};

export type ResetCause =
  | "target_scope_changed"
  | "instance_changed"
  | "upstream_stale_cursor"
  | "shutdown";

export type ResetFact = {
  cause: ResetCause;
  timestamp: string;
  cursor?: string;
};

export type Continuity = {
  intervalId: string;
  targetScopeId: string;
  instanceId: string;
  firstCursor?: string;
  lastCursor?: string;
  observedAt?: string;
  reset?: ResetFact;
  gaps?: UpstreamGap[];
};

export type UpstreamGap = {
  afterCursor: string;
  unavailableAt: string;
  resumedAt?: string;
};

export type ConnectionFact = {
  connected: boolean;
  reason?: string;
  at?: string;
  gap?: UpstreamGap;
};

export type Activity = {
  instanceId: string;
  cursor: string;
  sessionId: string;
  traceId: string;
  canonicalSequence?: number;
  timestamp: string;
  kind: ActivityKind;
  executionStatus?: string;
  frameId?: string;
  parentFrameId?: string;
  frameType?: string;
  route?: string;
  summary: string;
  details: Record<string, unknown>;
};

export type RecentActivityRequest = {
  cursor?: string;
  sessionId?: string;
  limit?: number;
};

export type ActivityCoverage = {
  globalEvictedThroughCursor?: string;
  sessionStartCursor?: string;
  sessionEvictedThroughCursor?: string;
  sessionRetainedCursorRange?: {
    firstCursor: string;
    lastCursor: string;
  };
};

export type RecentActivityResponse = {
  items: Activity[];
  hasMore: boolean;
  nextCursor: string;
  continuity?: Continuity;
  coverage: ActivityCoverage;
  resumeCursor?: string;
};
