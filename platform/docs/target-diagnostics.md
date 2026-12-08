# Observability HTTP diagnostics

Use when diagnosing a direct observability request or trace artifact transfer.
For ordinary AI investigation, use the version-matched Console skill and MCP tools.
These are same-version diagnostic contracts, not supported application Java APIs.
Enable the adapter with `loomspan.observability.enabled: true` and configure
`loomspan.observability.auth.api-key` before using these routes. It is servlet-only
and disabled by default. The target key is separate from the Console MCP key.

The API root is `/_loomspan/observability/v1/`. Every request must present
exactly one `X-loomspan-Api-Key` header. Authenticated responses use
`Cache-Control: no-store` and identify the current process with
`X-loomspan-Instance-Id`.

The current routes are `instance`, `skills`, `skills/{registeredName}`, `namespaces/{namespace}/catalog`,
`active-executions`, `active-executions/{sessionId}`, `activity`, `traces`,
`traces/{traceId}`, and `traces/{traceId}/artifact` beneath the API root. The
artifact route accepts only GET with no query, range, or conditional headers
and an absent, wildcard, or NDJSON-compatible `Accept` header:

```bash
curl -H "X-loomspan-Api-Key: $LOOMSPAN_OBSERVABILITY_API_KEY" \
  -H "Accept: application/x-ndjson" \
  -OJ "http://localhost:8081/_loomspan/observability/v1/traces/$TRACE_ID/artifact"
```

Active execution list/detail responses expose `activeBranches`, never a single
truncated path. Each branch is one current open leaf with a complete ordered
root-to-leaf `path` and nullable `planId`, `taskId`, `stepNumber`,
`parallelGroup`, and `effectiveConcurrency` assignment facts inherited from the
nearest assigned frame. Shared prefixes are identical, leaves are ordered by
their frame-open sequence, and an empty array means no frame is currently open.
These live and finalized-trace shapes are same-version diagnostic contracts,
not application APIs.

## Skill classification and declaration

`kind` identifies execution; `declaration` identifies authorship. Both are required.

| Form | kind | declaration | Locations |
| --- | --- | --- | --- |
| Model manifest | YAML | YAML | sourcePath |
| Executor manifest | JAVA | YAML | sourcePath, executorName, beanName, method |
| Annotated method | JAVA | SKILL_METHOD | beanName, method |

Details include unchanged `yaml` for every YAML declaration, including Java execution,
and nullable effective `outputSchema`. Java outputSchema is null. Summaries omit both
detail fields. Inapplicable locations are omitted. `executorName` is the resolved
qualified reference; its original spelling remains in YAML. Locations are diagnostic
text, never invocation aliases. Reference-only executors are absent from callable
catalogs; a same-name callable remains a single entry. No REST skill kind exists.

Evidence: `DefaultRegisteredSkillCatalogTest`, `RegisteredSkillEntryTest`,
`ExecutorGenerationExecutionTest`, `ConsoleRestFixtureCorpusTest`, and Console
`TestAllCallableFormsPreserveProvenanceAndRejectInvalidContracts`.

## Canonical identity and captured generations

The existing skills list/detail/count inspect all currently published namespace
metadata, including Private and role-restricted skills, under the existing
observation key. Catalog summaries and details expose the exact `namespace`,
`localName` and colon-qualified `registeredName`. Names and lookups use complete
`namespace:local-name` identities, such as `orders:lookup`; equal local names in
different namespaces remain distinct. Runtime
discovery is independently execution-permission filtered. `PUBLIC` permits
cross-namespace skill calls. Observation and configuration use independent access boundaries.

`GET /_loomspan/observability/v1/instance` returns the current process `instanceId`
and a required `namespaces` array, sorted by namespace. Every installed namespace,
including Private and empty namespaces, has one row with required `namespace`,
`generationId`, `publicationVersion`, `tracePersistencePolicy`, `missionTimeout`,
and `priorGenerationsDrained`. Policy is always
present and is `NEVER`, `ONERROR` or `ALWAYS`, including when the publication version
is null. It is the effective policy of that namespace's active runtime. The version
is the exact supplied string or JSON null when omitted. A supplied empty string is distinct from null. The array
is empty when every namespace has been removed.

`priorGenerationsDrained` is a JSON boolean for that namespace's listed
generation on the authenticated JVM. It becomes true once all work admitted
under every earlier generation has finished or been released and all of its
trace writes, renames and deferred removals have finished. It includes pending
admissions before active execution registration and physical child work. Once
true for that generation, earlier work cannot resume writing. Work in an
unrelated namespace is independent.

The host labels a complete documents-and-configuration publication at preparation
and defines its meaning across engines. Active ID, label and policy come from one
immutable generation and become visible together after successful publication. A
publication overlapping a snapshot produces the complete prior or replacement
generation's values within each row. Prepared or abandoned updates leave active
reads unchanged. Each replacement supplies its own
optional label. Restart requires host reinstallation and label supply and produces
new process/generation identities.

The top-level `tracePersistencePolicy` reports the active `default` namespace policy
and uses `ONERROR` when its generation or runtime is absent. Other namespaces do
not determine this top-level value.

Current reads work before any invocation and use the existing observation key.
Console MCP clients call `LOOMSPAN_get_instance` for the selected target. Operators
use the namespace table in Instance Overview, which includes Trace persistence
and displays a null version as “Not supplied”.
Fresh connections, refresh, reconnect and reopening read current state. Current
publication metadata is independent of captured invocation metadata.

Active and finalized trace metadata retain `entryNamespace` and the captured
`namespaceGenerationIds` map; `generationId` remains entry-scoped. These values
come from admission, rather than the current publication, and remain meaningful
after removal/recreation. Canonical trace records carry known executing-owner
facts as `executingNamespace`/`executingGenerationId` where applicable; operation
routes and unknown-skill diagnostics retain their established meanings. One
invocation remains one session, trace, sequence and completed observer flow.

Live Console connections and saved complete traces require exact equality with
Framework's `consoleCompatibilityVersion`, the release string derived from Maven
`${project.version}` through filtered `META-INF/loomspan-release.properties`.
Missing or unequal resolved release markers reject without inference. Matching
`development` markers permit normal complete validation but do not promise
compatibility between development builds. No alternate protocol counter, legacy
reader is provided.

A successful download is
`application/x-ndjson; charset=utf-8`, has the exact cataloged
`Content-Length`, and uses a standards-encoded attachment disposition whose
`filename`/`filename*` values represent
`loomspan-trace-<traceId>.ndjson`. Clients should use the decoded attachment
filename rather than comparing the serialized header text.
The process admits eight downloads independently from the 16 SSE subscriptions;
a ninth receives `429/LIMIT_EXCEEDED` without queuing. Transfers time out after
five minutes. A transfer admitted before expiration may finish, but new
requests for unknown, expired, deleted, or raced resources receive
`404/NOT_FOUND`.

The body is the exact finalized diagnostic file: Loomspan does not parse,
rewrite, normalize, redact, compress, or buffer it in full. Authenticated traces
may contain application business data and paths already recorded by canonical
diagnostics. Ordinary DTOs, lookup identifiers, response headers, and safe
download filenames never expose or derive from the internal artifact path.

## Complete namespace invocation catalog

`GET /_loomspan/observability/v1/namespaces/{namespace}/catalog` returns all
published invocation entry points from one captured active generation. Use the
existing Console key and a JSON-compatible `Accept` header. The route accepts no
query parameters. A malformed namespace receives `400/INVALID_REQUEST`, and a
valid namespace without an active generation receives `404/NOT_FOUND`.

The response contains `namespace`, `instanceId`, `generationId`,
`publicationVersion` and `entries`. `instanceId` matches the current JVM's
instance snapshot and `X-loomspan-Instance-Id` header. The publication label is
the exact supplied string or explicit JSON null. Entries are sorted by qualified
`name` and contain `name`, `description`, `inputSchema`, `outputSchema` and
`accessPolicy`. Schemas are JSON-text strings. An unavailable output schema is
explicit JSON null. An active empty generation returns HTTP 200, its real
identity and `entries: []`. The complete response has no pagination or truncation.

`accessPolicy.allOf` is a nonempty array of `{kind, roles}` clauses. Every clause
must pass. `UNRESTRICTED` passes, `DENIED` denies, and `ROLES` requires any listed
effective role. Each clause always contains a `roles` array. An explicitly empty
Java role policy remains `ROLES` with `[]`. Java and model-backed YAML entries
have one clause. Executor-backed YAML has its YAML clause followed by the
Java executor-registration clause. For example, YAML roles `[SALES, SUPPORT]`
and executor role `DATABASE_WRITE` require `(SALES OR SUPPORT) AND DATABASE_WRITE`.

Authenticated Console operators receive restricted and denied entries and
Private namespace metadata. Reference-only executors have no callable entry.
These declarative policies describe entry requirements. Actual invocation also
applies trusted caller authentication, host role prefix/hierarchy, namespace
visibility, dependency availability and applicable application advice. The
authorization guide explains evaluation and execution boundaries.
[Authorization guide](authorization.md)

All response metadata belongs to the same captured target generation, including
during publication cutover. Prepared updates leave serving reads unchanged.
A same-version restart produces a new instance and generation ID. Clients
comparing against a fresh instance observation should compare both identities.
This read performs no skill, executor or model invocation.

## Verification anchors

Namespace metadata and semantic agreement are exercised by
`NamespaceCatalogIntegrationTest`,
`SkillGenerationManagerTest#invocationCatalogRetainsCapturedMetadataAfterRetirement`,
`NamespaceObservationIntegrationTest`, `NamespacePublicationObservationIntegrationTest`,
`SkillGenerationManagerTest#namespaceSnapshotRetainsOneGenerationDuringPublication`,
`SkillGenerationManagerTest#defaultPolicyFallsBackWhenGenerationOrRuntimeIsAbsent`,
`ConsoleRestFixtureCorpusTest` and `ConsoleTraceFixtureCorpusTest`.
The preserved contracts are exercised by `ObservabilityArtifactIntegrationTest`,
`ObservabilityRestIntegrationTest`, and `ObservabilityHostSecurityIntegrationTest`.
Use matching source when diagnosing an exact protocol edge case. Live branch
interpretation is documented in the trace interpretation notes below.

## Model attempts and retries

Keep four levels distinct when reading a trace. A model interaction is the semantic request made by mission, planning, or step execution. The one selected tool-calling advisor may perform several model turns inside that interaction. A semantic retry repeats the semantic attempt after validation feedback. A provider retry repeats one unchanged model turn. Each actual downstream send is a physical attempt and consumes provider-attempt quota exactly once.

One physical attempt is one downstream provider call. Each attempt has an `attemptId`, a positive `attemptNumber`, a `retrySequenceId`, an `attemptReason` (`INITIAL`, `PROVIDER_RETRY`, or `SEMANTIC_RETRY`), and a provider-attempt number. An unchanged provider retry increments the provider number; a semantic correction resets it to one while the physical attempt number continues increasing.

Every thrown physical provider attempt records its own bounded Java stack at
the attempt boundary, even when a later attempt succeeds. A
`MODEL_ATTEMPT_FAILED` record is therefore a warning about that attempt, not a
canonical execution error. Call an attempt recovered only when a later
`MODEL_RESPONSE_RECEIVED` in the same retry sequence has no corresponding failure. The failure
record's diagnostic content uses the same ordinary trace-content access rules
as other recorded content; progressive loading is a readability and
response-budget mechanism, not a separate authorization boundary. Framework
and Console must not classify sensitivity or mask, redact, or sanitize prompts
or data.

Console's `retryCount` is `sum(max(0, attemptsInSequence - 1))`, equivalently
the count of validated attempts whose `attemptNumber > 1`. Ten independent
initial attempts therefore mean `attemptCount=10` and `retryCount=0`.
`directRetryCount` assigns each later attempt only to its explicitly recorded
frame, even when attempt 1 is in a different frame. `PLAN_RETRY_REQUESTED` is a
planning-validation record and never changes these model/provider retry counts.

Repeated capability use and unused visible capabilities are not defects by
themselves. A planning parent can explicitly declare generated-task minimums
and maximums through structured `allowed_skills`; see
planning-task-constraints.md in the matching Framework docs. A violation emits
`PLAN_VALIDATION_FAILED` with the exact child, configured/effective bounds,
actual count, stable issue code, and actionable message. The first violation
also emits `PLAN_RETRY_REQUESTED` and permits one corrective planning attempt.
An exhausted violation is terminal and produces no accepted `PLAN_CREATED`.
Constraint and evidence failures may produce separate structured validation
records while sharing the same single corrective attempt.

`DefaultPlanningService.java` (`src/main/java/ai/loomspan/internal/runtime/planning/DefaultPlanningService.java`)
owns deterministic planning retry and trace behavior. `PlanningServiceTest`,
`PlanTaskConstraintValidatorTest`, and `ExecutionTraceContractTest` protect
constraint/evidence retries, terminal rejection, and attempt linkage.

For an attempt that reaches the provider and returns, the trace records exactly one sent request followed by one received response with the same attempt identity. A known provider failure ends with `MODEL_ATTEMPT_FAILED`, including neutral classification, category, retry decision, delay, and bounded diagnostics; it is not reported as a missing-response gap. A wrapped provider read deadline remains a transient `TIMEOUT` fact, while caller cancellation remains cancellation rather than timeout. Validator mutation facts identify the exact attempt whose output caused a pass, retry, or exhaustion.

`MODEL_RESPONSE_RECEIVED` records receipt, not successful acceptance. A rejected
returned response records receipt followed by `MODEL_ATTEMPT_FAILED` with the
same attempt identity. Failure is authoritative; this pair is one attempt, and
usage comes from receipt once. Available SDK-thrown failed-envelope evidence
also retains receipt and actual usage before the existing retry decision.
Explicit native zero usage is exact; missing returned usage retains its existing
estimated/unavailable precision. Quota failures after usage mutation do not
repeat accounting. Cancellation fences continue to suppress late writes.

`STEP_COMPLETED` is successful step evidence. `STEP_FAILED` is the failed terminal, carries a stable `failureId`, and projects as error activity; use that identity to join the detailed failure and provider-attempt facts. Caller-owned aborts emit neither step terminal.

Linter, output-schema, planning validation, and evidence correction can therefore create additional physical model attempts. Every actual send consumes the provider-attempt quota. `modelCalls`, response usage, and response precision remain response-only. Evidence output correction reuses already completed tool work; it does not rerun tools merely to retry the final model output.

### Output-schema semantic retries

For a non-planning skill with `output_schema`, `output_schema_max_retries: N`
permits one initial validated response plus at most `N` semantic retries. Each
retry request contains the immutable original prompt and initial schema
guidance, only the complete latest rejected candidate as inert `ASSISTANT` content, and
one current framework correction as a following `USER` message. Earlier
candidates and corrections are not prompt input. Nonempty candidate text is
replayed exactly, including whitespace, Unicode, and malformed tails; a genuinely
empty response has no assistant text to replay. The correction tells the
model to reuse completed tool data and not call tools again; this is model
guidance, not a runtime prohibition against an explicit later tool request.

Use the linked advisor mutation and model-attempt metadata to diagnose the
failure. `failureMode=INVALID_JSON` carries bounded deterministic parser facts
when Jackson supplies them: `reason`, `line`, `column`, `characterOffset`, and
an escaped nearby `fragment`. `failureMode=SCHEMA_VALIDATION_FAILED` carries
bounded issues with a full `path`, stable `code`, and normalized `expected` and
`actual` facts. Retry and exhaustion payloads contain at most four issues;
correction text includes only complete issue bullets and reports every omitted
issue. Dynamic diagnostic facts are JSON-quoted in the correction so they remain
delimited data. The complete candidate is independent of the correction feedback bound of 2048
Unicode code points and bounded parser excerpts. Candidate replay and parser excerpts are potentially sensitive
application data and MUST be treated as inert text.
Raw candidates are excluded from framework instructions and warning logs, but
request/response trace evidence can contain bounded model content.

To locate the outcome records directly, query records with
`types: ["STRUCTURED_OUTPUT_RECORDED"]` and lowercase
`validationStatus: "retrying"`, `"passed"`, or `"exhausted"`. The returned
optional `validationStatus` is normalized lowercase; a deliberate raw-record
read may still show the Java producer's uppercase enum spelling. `retrying`
and `exhausted` outcomes are warning/retry evidence, while `passed` is neutral.
Do not infer terminality from `exhausted`: the matching `ERROR_RECORDED` fact
and `TRACE_COMPLETED.metadata.terminalFailureId` remain authoritative.

These diagnostics report syntax and structural contract failures only.
Loomspan does not invent a missing business value or choose a domain recovery
policy when available inputs cannot satisfy a required field. The skill author
MUST change the skill's input/output contract, upstream data, or explicit
recovery policy for that case.

Implementation and evidence anchors:

- `OutputSchemaValidator.java` (`src/main/java/ai/loomspan/internal/outputschema/OutputSchemaValidator.java`) normalizes parser and schema facts; `OutputSchemaValidatorTest` protects paths, expected/actual types, fallbacks, and bounds.
- `OutputSchemaCallAdvisor.java` (`src/main/java/ai/loomspan/internal/outputschema/OutputSchemaCallAdvisor.java`) owns retry accounting and latest-only message construction; `OutputSchemaCallAdvisorTest` protects roles, complete candidate equality, latest-only replacement, bounded feedback, inert candidate handling, and exhaustion.
- `ExecutionCoordinatorOutputSchemaIntegrationTest` protects managed retry ordering and outcomes, while `ModelAttemptCallAdvisorIntegrationTest#outputSchemaRetryReusesCompletedToolResultWhenCorrectionReturnsJsonDirectly` protects the compliant one-tool-execution path without claiming a hard tool-call block.

## Usage interpretation

Response usage is normalized as prompt, completion, and total units with a precision:

| Precision | Meaning |
| --- | --- |
| `EXACT` | Provider supplied usable counts. |
| `HEURISTIC` | Loomspan estimated counts from available request/response content. |
| `UNAVAILABLE` | Neither provider counts nor a defensible estimate was available. |

Each returned physical attempt carries its own trace attribution and is accounted once while execution remains writable. `UNAVAILABLE` is a property of an individual attempt. `Unattributed usage` is different: Console derives it component-wise when the terminal session snapshot exceeds the sum of attributed response facts. Java does not emit a separate unattributed counter.

For Spring-created executions, `TRACE_STARTED.configuredLimits` records the six
quota values in effect when the trace is created: skill invocations, tool
invocations, linter retries, model calls, provider attempts, and usage units. The snapshot is
immutable for that run. Standalone/internal trace construction may omit the
object; omission means limit comparison is unavailable. When present, all six
values are required non-negative integers.

Console compares only counters for which the finalized trace exposes matching
facts. A supported comparison displays the observed numerator, configured
denominator, and an arithmetic percentage with at most two decimal places. A
zero denominator has an undefined proportion, and an absent snapshot is
unavailable; neither produces a percentage. These comparisons are not monetary
cost, excess, correctness, importance, cause, or action recommendations.

## Step-action correction evidence

For an invalid planning step action, the existing correction attempt preserves the original task instructions and user input and adds the rejected assistant response and concrete failure diagnostic as quoted data. The complete latest original response is JSON-quoted in user evidence without a candidate-size cutoff, including Unicode, whitespace, fences, and the malformed tail. Earlier rejected candidates are replaced rather than accumulated; original task constraints and available completed-task results remain in the request. Parser failures include the bounded original parser reason, available coordinates in the parsed candidate, and a nearby fragment when its character offset is usable. Action-validation failures retain their own reason and are not labeled syntax errors.

The correction requests one complete valid JSON action in the same step context. A corrected tool call must pass normal assignment and argument validation before execution. A valid corrected inability declaration in the matching Framework docs fails the step without invoking a tool. The invalid-action allowance is one retry. Final output-schema, evidence, and linter correction retain their separate allowances. Complete replay does not guarantee live-model recovery, argument or citation fidelity, or sufficient provider context capacity. Existing provider-attempt quotas and provider/resource failures remain explicit; Loomspan does not retry with a shortened or summarized candidate when complete evidence cannot be sent. Read the model request/response evidence when diagnosing correction, rather than assuming the bounded rejection-record preview contains the complete rejected action.

Source and regression anchors: `StepLoopMissionExecutionEngine.parseStepAction` and its step loop, `StepActionCorrection`, `StepPromptBuilder`, `StepActionCorrectionTest`, `StepLoopMissionExecutionEngineTest`, and `StepPromptBuilderTest`. `OutputSchemaCallAdvisorTest` protects ordinary output-schema correction separately. `StepLoopMissionExecutionEngineTest#largeFinalSchemaRetriesReplaceCandidateAndRetainCompletedEvidence` protects replacement and completed evidence across final-schema retries. `StepLoopMissionExecutionEngineTest#completeStepCorrectionPropagatesContextLimitWithoutToolExecutionOrFallback` and `ModelAttemptCallAdvisorIntegrationTest#outputSchemaCorrectionPreservesFullCandidateWhenProviderRejectsContextLimit` protect explicit terminal context failures without lossy fallback, including exact provider wire text in the latter.

## Tool-call lifecycle

`TOOL_CALL_STARTED` is the authoritative pre-invocation fact. Loomspan writes
exactly one start after plan linkage and the `TOOL_INVOCATION` frame are
established and immediately before capability execution. The record owns the
event ID, capability name, arguments, optional note, and either a linked task ID
for planned execution or `metadata.unplanned: true` with no linked task for
unplanned execution. Unplanned means no unique ready plan task was linked; it
does not mean the invocation was invalid or failed.

`TOOL_CALL_COMPLETED` and `TOOL_CALL_FAILED` are the authoritative terminal tool
facts. A start without either terminal fact has an unknown outcome. Authors MUST
NOT infer success or failure from record adjacency, frame closure, or the mere
presence of a start.

Console live activity exposes a bounded tool-start summary without arguments.
In a finalized trace, **Tool input** deliberately retrieves the complete start
record and renders its arguments and linked task ID as inert text. Task purpose
belongs to the authoritative **Plans** view; Records does not parse raw plan
history to reconstruct a task title.

## Designated-child completion

`RESULT_FORWARDED` records a successful explicit `output_from` decision at the parent mission after all accepted work succeeds and before its mission frame closes. It identifies the parent `skillName`, `planId`, selected accepted `linkedTaskId`, and direct-child `capabilityName`. Use these authoritative coordinates rather than inferring forwarding from a missing model response or completion order. Live activity and the derived execution journal identify the same forwarding decision.

Live scalar details retain the existing 256-code-point preview bound; a long task ID may therefore be truncated, including to whitespace when its nonblank suffix lies beyond that bound. Use the canonical forwarding record for the complete exact identity. The canonical trace and returned result remain unchanged.

No parent final-synthesis step, `FINAL_RESPONSE`, model request/response, provider usage, or parent final-validation event is invented. Producing-child model/validation facts remain attributed to that child. The existing canonical tool result contains the returned text; provenance need not duplicate it. Failed or cancelled work produces no successful forwarding decision and no fallback synthesis.

Console skill detail exposes the generation's effective `outputSchema` metadata separately from unchanged original YAML. Null means unspecified. Inherited shape does not imply parent validation or inherited child evidence. Read output contracts in the matching Framework docs for declaration and ownership.

`StepLoopMissionExecutionEngineTest`, `ExecutionJournalProjectorTest`, `LiveActivityProjectorTest`, and the Java-written `ConsoleTraceFixtureCorpusTest`, `ConsoleRestFixtureCorpusTest` and `ConsoleSseFixtureCorpusTest` with Console readers protect the decision, identity and current-version boundary. Same-version portability and ordinary access restrictions continue to apply.

## Canonical chat attempt evidence

`MODEL_REQUEST_SENT` stores ordered `messages`. `MODEL_RESPONSE_RECEIVED` stores
ordered `generations`, with one assistant message per returned generation. A
missing response has an empty array, and a generation with missing output has a
null entry. Each message stores `messageType` and exact nullable `text`.
Assistant messages add ordered `toolCalls` with `id`, `name`, and `arguments`.
Tool messages add ordered `toolResponses` with `id`, `name`, and `content`.
Console's **Request** and **Response** views preserve message and generation
order, accompanying text, and the supplied call and response IDs, names, and
strings. Raw arguments are the string supplied by Spring AI before Loomspan
parses it. Preserve null, empty, and repeated IDs as recorded. Position groups
entries within a message and does not establish cross-record identity. The
response is captured before dispatch validation, so a rejected call is
inspectable in its returned generation even without text or a follow-up request.
When provider decoding fails before Spring AI produces a response, inspect the
provider-attempt failure.

These are Framework chat trace payloads. Executor packs use bounded diagnostic
records. The Java observer receives a derived journal.
`ExecutionTraceContractTest` and `SpringAiChatClientAssemblerIntegrationTest`
verify the chat payload and rejection evidence.

## Terminal outcome and failures

The final trace record carries one outcome: `SUCCEEDED`, `FAILED`, or `ABORTED`, plus the authoritative terminal session-usage snapshot. A failed or aborted completion has a `terminalFailureId` that links to the corresponding `ERROR_RECORDED` fact. Success has no terminal failure ID. Earlier nonterminal errors can coexist with a successful outcome.

A recovered provider failure remains an attempt fact and does not create an `ERROR_RECORDED` fact. Its attempt-local stack and available provider evidence remain available even after the execution succeeds, but it produces no terminal WARN. Chat attempts additionally retain Framework diagnostic guidance and available provider-error content. When a permanent or exhausted provider failure becomes terminal, the canonical error links to the final failed `attemptId` and `retrySequenceId`; Console validates that link and exposes the linked attempt content directly in terminal failure details. The error's own stack diagnostic may repeat the final attempt evidence, which is intentional at the two distinct observation boundaries. Console does not classify the provider failure itself.

If finalization itself cannot append a completion record, do not infer one. A missing completion means the artifact is incomplete, not implicitly failed or successful.

Each recorded Java throwable includes one `JAVA_STACK_TRACE` diagnostic attached
to the closest active frame that observed it. Propagation of the same effective throwable through recognized reflection/proxy,
worker-future or Spring AI callback wrappers reuses the failure ID. An application
wrapper has a distinct failure ID, even around an already-recorded recoverable
cause; optional `causedByFailureId` links to that earlier record. Provider-attempt
correlation is independent and does not merge these identities.

The payload records authoritative `classification` (`RECOVERABLE` or `TERMINAL`),
exact nullable `exceptionMessage`, and separate contextual `message`. Readers
MUST use classification instead of inferring it from exception names or eventual
mission success. Completion's `terminalFailureId` identifies the selected failure
independently; recoverable direct/step failures still terminate. Recoverability
does not prove model correction. Standard designated feedback follows failed
recording and uses ordinary cumulative budgets and the original parent deadline.
Console lists only bounded descriptors until the developer deliberately loads a
selected diagnostic. The stack is opaque recorded text, not a parsed stack model
or an inferred root cause.

Stack capture is limited to 1 MiB of valid UTF-8. When necessary Loomspan keeps
a larger head and a root-cause-oriented tail, inserts an omission marker, and
reports truncation separately. Provider response bodies are not available when
the current client integration loses them before Loomspan observes a response.

A canonical failure with `kind: "planner_inability"` has `RECOVERABLE`
classification. An accepted declaration records on the declaring model frame
in standard execution, or on the assigned-task or synthesis step frame in
explicit-step execution. The stack comes first, followed by
`PLANNER_INABILITY_SIGNAL` as `text/plain; charset=utf-8`.

- Standard signals contain the adapter call `id`, `name`, and raw `arguments`
  as JSON. An absent ID is null.
- Step signals contain the original response text, including whitespace, line
  endings, and any fences. The step and plan identify the declaration's context,
  including the Framework assignment when one exists.

Select the failure in Console from **Records** or its frame in **Timeline**.
The selected failure shows its originating frame, route, and recorded context.
A synthesis step can have an enclosing assignment. Use the failure's own
context to distinguish synthesis from that assignment. Load **Accepted planner
inability signal** to inspect, copy, or download the recorded text. The signal
captures up to 1 MiB of valid UTF-8 and reports its limit and truncation. A
truncated signal can be incomplete JSON. The exact reason remains in
`exceptionMessage`.

Use `kind` for failure meaning and `terminalFailureId` for completion linkage.
Java-thrown instances carry the same kind, retain their Java origin, and have a
stack diagnostic without an accepted signal. A child inability remains
inspectable after a successful root execution. For actual standard caller
feedback, open the caller's next model **Request** and inspect the recorded
tool-response entry. A malformed or mixed response that dispatch rejects is
available as model-response evidence and has no accepted signal diagnostic.

With MCP, filter `LOOMSPAN_query_trace_records` by `failureId`, follow the
failure's `frameId` in a detailed `LOOMSPAN_query_trace_frames` query, and read
the selected diagnostic or model `contentRef` using `LOOMSPAN_read_trace_content`.
These are diagnostic paths for the operator. Work may already have completed
before an inability, and the reason and feedback alone do not establish safe
replay or show that the parent has another authorized action.
`ExplicitJavaFailureHandlingIntegrationTest`, `StepLoopMissionExecutionEngineTest`,
and the shared Console fixtures cover the recorded behavior.

### Sensitivity and limitations

Exception messages, causes, suppressed exceptions, stack text, and tool
arguments are
application diagnostic content and may contain sensitive values. Loomspan does
not secret-scan or redact this content. Tool input is loaded only after an
explicit finalized-trace action and rendered as text; it is not promoted into
live activity. Access traces only through the trusted, authenticated
local-console boundary and do not treat serialized trace formats as durable or
cross-version application contracts.
