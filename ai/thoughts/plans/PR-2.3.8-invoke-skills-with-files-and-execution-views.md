# File Invocation and Execution Views Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md`.
- Research `ai/thoughts/research/PR-2.3.8-invoke-skills-with-files-and-execution-views.md`.
- Deliver one authorized Invoke flow for signed REST and MCP users and target-app REST integrations, with the administrator's execution-view setting sampled at admission.
- **Developer decision** — Make the narrow optional view-mapping fix in the sibling Framework repository, commit it locally, and update the Cloud pin in this ticket.
- **Framework verification** — Local commit `982497f6868dc3a2b5e12346116fca16b028afc0` contains the catalog prerequisite `b2c2865658c174017aef09e012d49e3bbe963f9d`. The throwing-mapper regressions preserve the successful text or original skill error and the root session ID. The targeted Maven command `mvn --offline --batch-mode --no-transfer-progress '-Dtest=DefaultSkillTemplateTest,SkillExecutionViewMapperTest,LoomspanSessionRunnerTest,LoomspanSessionTest,LoomspanPublicSurfaceArchitectureTest' test` passed all 94 tests.

## Current State

`platform/internal/cloudbackend/invocation.go` owns application admission, publication and engine eligibility. `invocation_rest.go` currently reads and limits JSON and projects the engine disposition. `platform/internal/applicationclient/invocation.go` makes one authenticated JSON exchange. Java's `InvocationController` only consumes JSON, and `InvocationService` already selects the ordinary Framework overload with or without the observer. The application admission snapshot includes the saved default-false `ExecutionViewsEnabled`. Console-only MCP is a different profile and keeps its existing request limits and credential behavior.

The inspected tree includes pending PR 2.3.2 changes and planning artifacts for PRs 2.3.3–2.3.7. Recheck the committed Full Cloud MCP SDK composition, target-only integration admission and claim parser, public HTTP/ingress budgets, and Framework input pin before editing. Reuse the implemented symbols in place where they differ from their plans. Preserve unrelated work and the exact role snapshot. [Integration plan](PR-2.3.4-invoke-with-rotatable-integration-keys.md) · [MCP plan](PR-2.3.5-manage-publications-through-mcp.md) · [Catalog plan](PR-2.3.7-describe-the-serving-skill-catalog.md)

## Framework view-construction prerequisite

The engine contract explicitly covers a view built inside Framework and requires a mapping/finalization failure to leave the original result or error, status and available root session ID intact. In Framework commit `b2c2865658c174017aef09e012d49e3bbe963f9d`, `DefaultSkillTemplate.invokePrepared` calls `observer.accept(executionViewMapper.map(session))` before constructing the successful `SkillInvocationResult`. `SkillExecutionViewMapper.map` can throw before the observer receives anything, such as when a finalized journal is unavailable. `LoomspanSessionRunner` returns the success completion directly, so a completion exception replaces success. The skill failure path can also incorporate the view exception as suppressed diagnostic output. The only local descendant of that commit on Framework `HEAD` at planning time, `c176268192f20cf8ab9655c1003e842d854032ea`, removes completed PR artifacts and has the same behavior. [Engine metadata contract](../future/execution-engine-api.md#invocation-metadata) · [Framework template](https://github.com/loomspan/loomspan-framework/blob/b2c2865658c174017aef09e012d49e3bbe963f9d/src/main/java/ai/loomspan/internal/skillapi/DefaultSkillTemplate.java#L275-L308) · [Framework mapping](https://github.com/loomspan/loomspan-framework/blob/b2c2865658c174017aef09e012d49e3bbe963f9d/src/main/java/ai/loomspan/internal/skillapi/SkillExecutionViewMapper.java#L32-L46) · [Framework completion](https://github.com/loomspan/loomspan-framework/blob/b2c2865658c174017aef09e012d49e3bbe963f9d/src/main/java/ai/loomspan/internal/core/LoomspanSessionRunner.java#L353-L361)

The publicly supported `SkillTemplate` overloads provide result-only or a result with a callback. The tagged source has no public completed-view lookup independent of retention. The handoff API would change generation admission, which the V1 cutover explicitly leaves to ordinary Invoke, and its observer overload delegates to the very same completion. The wrapper can protect its own response-view serialization and emit null when it receives no view. Recovering successful text discarded inside Framework would require a second invocation, which could repeat side effects. The preferred prerequisite is a Framework-owned change that isolates optional view mapping/delivery from the original completion result, with deterministic coverage for a throwing mapper on success and failure. Keep ordinary skill/session finalization errors under their existing rules. Then adopt that catalog-containing descendant through the Cloud lock and pinned engine build, preserving the PR 2.3.7 catalog fixture. Confirm authorization and delivery of that prerequisite before finalizing this ticket. A local split of the Cloud work can build the independent phases, but the view-failure criterion stays open. [Public template API](https://github.com/loomspan/loomspan-framework/blob/b2c2865658c174017aef09e012d49e3bbe963f9d/src/main/java/ai/loomspan/api/SkillTemplate.java#L21-L34) · [Handoff implementation](https://github.com/loomspan/loomspan-framework/blob/b2c2865658c174017aef09e012d49e3bbe963f9d/src/main/java/ai/loomspan/internal/skillapi/DefaultSkillInvocationHandoff.java#L95-L107) · [V1 cutover](../future/java-execution-engine-roadmap.md#publication-and-cutover) · [Phase 3 evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)

## Desired End State

REST JSON and multipart and signed Full Cloud HTTP MCP invoke the same published skill under the same Cloud checks. Go measures the ordinary caller envelope before trusted metadata, and Java maps decoded file parts into the ordinary input before one namespace/local-name template call. Success retains the exact result string. Known failure retains the verbatim engine message, HTTP status, available validation issues and available canonical session ID. Unavailable, disabled, unpublished, Deleting and potentially dispatched response-loss cases preserve their contracted distinctions. An enabled view switch requests `always` and returns the available view or explicit null on a confirmed engine result, with available failure debug and diagnosis. The disabled projection omits those fields. [Phase 3 API](../future/phase-3-api.md#documentation-invoke-and-invocation-history) · [Response visibility](../future/go-backend-roadmap.md#invocation-response-visibility) · [Engine Invoke](../future/execution-engine-api.md#invoke-requests)

## Scope

### In scope

- REST JSON and multipart input, `invoke_skill(applicationId, skill, arguments, files?)` through the Full Cloud HTTP endpoint, and Manager GET/PUT and MCP tools for `executionViewsEnabled`.
- Shared structure validation, exact body and file accounting, trusted engine envelope, Java preparation, and shared caller-visible result and failure projection.
- Production public and internal timeout and body capacity, and acceptance evidence through authenticated HTTP clients, lightweight fixtures, and the packaged Java route.

### Out of scope

- The administration UI delivers the switch control. The V2 playground uses this same Caller operation. Integration credentials retain the target-application REST Invoke scope under the API-key contract. PR 2.3.9 implements history and Phase 4 owns diagnostic lookup. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) · [Integration keys](../future/go-backend-roadmap.md#application-api-keys)

## Active Project Guardrails

No active Design Lens entries are recorded. Preserve accepted domain content and diagnostically meaningful fields. The execution-view switch is the contract's explicit visibility control. Use the existing authenticated transport for engine calls and role checks through shared operations. [Platform agent notes](../../../platform/AGENTS.md)

## Impact and Risk Analysis

- Keep received JSON and multipart byte accounting separate from the engine envelope so ignored caller assertions still count and added trusted fields consume no public allowance. Record each uploaded part once, including zero-length files.
- A duplicate name, destination or missing part can route bytes to the wrong input. Reject these before Go dispatch and repeat internal envelope validation in Java. Shape-dependent conflicts stay in Java because the skill can change independently of Go.
- A file cap at the servlet or ingress can silently supersede the Go policy. Confirm the deployed connector admits 26 parts including metadata and properly handles accepted file/header widths. Keep pack ZIP validation within its independent adapter.
- Optional diagnostics must never alter the response disposition or force another call. The same saved setting snapshot controls the engine request and public projection even when a Manager toggles it during a call.
- File preparation observes skill shape once. The ordinary Framework admission chooses the executing generation. Avoid adding a generation lease, comparison, remap or retry.

## Implementation Approach

Own admission and projection in the shared operation, with delayed input conversion so malformed payloads cannot bypass access and lifecycle checks. Use a single common JSON/multipart decoder for received REST and generated MCP bodies. For outbound Java serialization, model files separately from their parsed metadata and generate internal part names. Preserve bytes and caller-supplied filename and content type with safe MIME header encoding. Use ordinary JSON for requests without actual files, including accepted metadata-only multipart. Keep transport disposition classification in the application client. Use one public envelope and project it through REST status/body or MCP structured content and tool-error indication.

## Phase 1 — Admit, measure, and validate the common request

### Changes

- [x] `platform/internal/cloudbackend/invocation.go` and new `invocation_input.go` — replace the delayed REST DTO callback with a delayed common body source and decoder. Carry media type and a reader, measure the byte stream through EOF with a 20,971,520+1 bounded read, and apply the shared count of 25 file parts during multipart parsing. Use a typed 413 rejection whose exact message identifies the applicable limit and says the skill did not start. Preserve 20,971,520 bytes and 25 files as inclusive allowances. Extra byte, syntax and whitespace measurements are independent of Content-Length. Read only after the signed/shared or target-only key admission and existing Deleting/disabled checks.
- [x] `invocation_input.go` — parse MIME with `mime.ParseMediaType` and multipart parts without raw content transfer transformations. Require one `form-data` part named `request` with `application/json`. Require valid UTF-8 JSON and ordinary object inputs. Include each binary part in the count, including empty data. Reject repeated/reserved/unused/unknown part names, references to `request`, two paths for one part, missing metadata, missing/ambiguous dispositions, malformed pointers and duplicate decoded paths. A pointer is relative to input, starts with `/`, and uses only `~0`/`~1` escapes. Root replacement is invalid because input is already supplied. Array index semantics and supplied-value conflicts depend on the declared shape and stay in Java. Keep exact user filename instead of a basename-derived or filesystem path. Validate its MIME representation and content type without changing the logical filename or file bytes.
- [x] `invocation_rest.go` — accept both content types, pass the received stream unchanged to the common path, and remove the REST-only byte check. Reuse the PR 2.3.4 target-only bearer admission and assertion parser against the top-level caller object in either envelope. Count the caller's original assertion bytes before parsing. Ignore the entire caller field for a signed user, even when it has an invalid assertion shape. Strip caller-supplied namespace, role or observer metadata from the trusted request via a separate outbound DTO.
- [x] `mcp.go` and new `mcp_invocation_tools.go` in `platform/internal/cloudbackend` — register `invoke_skill` with required `applicationId`, `skill` and object `arguments`, plus optional typed file objects requiring all four documented fields. Use raw JSON for arguments to avoid a float round trip. Defer standard base64 decoding until the admitted body callback. Generate multipart with per-call random boundary, stable ordered internal identifiers, JSON metadata and file headers, then pass those serialized bytes through the common decoder and measurement. Empty or omitted files use the canonical common JSON object. Invalid base64 is a tool error before engine work. Ensure the generated body, including closing boundary and headers, shares the same limit and error classification as received REST.
- [x] Preserve the parsed ordinary argument object and a bounded file representation with pointer, original filename, content type and byte length available to the admitted invocation for PR 2.3.9. Keep request arrival and interface available from the verified transport, and retain the authenticated integration ID/subject separately from the engine caller issuer. History belongs to PR 2.3.9. [History requirements](../tickets/PR-2.3.9-inspect-application-invocation-history.md)

### Automated verification

- [x] From `platform/`, `go test ./internal/cloudbackend -run '^(TestInvokeBodyLimit|TestInvokeFileStructure|TestCloudMCPInvokeFileLimitsIntegration|TestInvokeAssertionLimitsIntegration)$' -count=1 -v`. Use the configured disposable PostgreSQL fixture for the HTTP integration cases.

### Optional developer checks

None.

## Phase 2 — Send the trusted engine request and prepare repeatable Java resources

### Changes

- [x] `platform/internal/applicationclient/invocation.go` — extend the typed trusted request and encode one internal POST. With files, create a JSON `request` part carrying namespace, original local skill and ordinary input, derived caller and optional view mode, plus a mapping per file and corresponding binary part. Preserve bytes and MIME metadata, including Unicode filenames across the Go/Spring boundary. Validate/encode headers with MIME helpers and avoid manually unescaped header interpolation. Reuse the existing single-use HTTP/1.1 transport, no redirect or retry, installation-driven engine exchange budget and connection-handoff disposition classification. Verify abort of the public exchange supplies no Framework cancellation action.
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/InvocationController.java` and new `InvocationMultipartInput.java` — use the existing strict JSON reader for both the JSON body and multipart metadata. Parse `Part` values as an ordered collection so duplicate names remain detectable. Reject structurally invalid mappings or binary parts before the service, with the existing known application/json 400 envelope. Keep the observer choice visible for valid metadata on pre-session mapping failures. Use the exact namespace/local name with the public `SkillReloader.snapshot(namespace)` and `SkillCatalog.skill(localName)` for one descriptor lookup per nonempty upload set. A missing declaration cannot prepare attachments. The ordinary no-upload call does not need a descriptor lookup.
- [x] `InvocationMultipartInput.java` — decode pointers to a tree of destination tokens or an equivalent order-independent representation. Follow existing mutable Jackson-decoded maps/lists and declared object `properties` or schema-valued `additionalProperties`, and array `items` for missing parents. Honor nullable schema type arrays where the non-null type supplies the needed container. Traverse already supplied compatible containers, reject scalar or null parents, use map presence rather than null value and reject assignment to any supplied array index. Use canonical decimal array indexes, bounded integer conversion and ascending sibling processing so contiguous slots can append in any request order without holes. Reject duplicate leaves and leaf/parent conflicts. Use a fresh stream on each read through a Spring `ByteArrayResource` carrying the supplied filename and the parsed content type retained alongside the resource at the hop. Do not derive a disk path from the filename or conflate Framework's separate attachment media-type detection with the supplied header.
- [x] `InvocationService.java` and `InvocationExceptionResolver.java` — send the prepared map and trusted caller through the ordinary observer/non-observer overloads, retaining authentication restoration. Preserve the known failure response for invalid mapping and the admitted generation's ordinary outcome after a cutover between mapping and Framework admission. Keep the existing application/json failure shape on servlet parser errors. Convert the optional view to its response tree before envelope serialization and fall back to null on view-only conversion failure. Keep the ordinary response available. The upstream mapper exception requires the Framework prerequisite above.
- [x] `execution-engine/src/main/resources/application.properties` — remove the pack-specific shared servlet cap. Keep disk spooling. Set `spring.servlet.multipart.max-file-size=-1B` and `spring.servlet.multipart.max-request-size=-1B` to avoid independently counting Go-added internal metadata. For the authenticated engine listener, remove Tomcat's independent form-content and per-part-header size checks through `server.tomcat.max-http-form-post-size=-1B` and `server.tomcat.max-part-header-size=-1B`. The pinned Boot 4.2.0-RC2 metadata lists defaults of 2 MB and 512 B for those connector checks. Its default count cap of 50 admits the required 26 parts. Verify with the packaged connector, including metadata over 2 MB and the inclusive 25-upload case. The mutually authenticated Go-to-engine boundary still applies and Go owns public Invoke byte/file limits. `PublicationZipAdapter.java` continues independently to reject pack bodies over 1,000,000 bytes on both real publication routes.

### Automated verification

- [x] With the committed Framework lock and local sibling checkout, `pwsh -NoProfile -File execution-engine/build-pinned.ps1 -FrameworkSource ../loomspan-framework`, or an isolated offline reactor built from the exact lock with byte-identical embedded starter evidence if the normal script cannot resolve cached dependencies.
- [x] From `platform/`, set `LOOMSPAN_TEST_STAGE_ENGINE_JAR` to the exact pinned package and run `go test ./internal/cloudbackend -run '^TestInvoke(RealJava|MultipartRealJava)Integration$' -count=1 -v` with disposable PostgreSQL. Verify repeatable 1,000,001-byte transfer and both pack-limit rejections on the Java production routes.

### Optional developer checks

None.

## Phase 3 — Apply the shared response projection and production HTTP budgets

### Changes

- [x] `execution_views.go`, `backend.go` and readiness routing in `server.go` — add shared Manager-authorized GET/PUT for the persisted column. Reuse the application snapshot for GET and the namespace lock and Deleting write admission for PUT. Require the boolean via a presence-aware DTO. Wire the exact REST path and 204 mutation result, plus SDK `get_execution_views` and `set_execution_views`. Do not dispatch publication, restart or validation for this edit.
- [x] `invocation.go`, `invocation_rest.go`, `mcp_invocation_tools.go` and `applicationclient/invocation.go` — sample the already admitted `ExecutionViewsEnabled` once, including the application snapshot from key admission. Send `always` or omit the observer field. Retain available `executionView`, `debug` and `diagnosis` in the authenticated engine decode. Project one public envelope per confirmed success/error. Use raw JSON presence for the view so unprovided or explicit null becomes `executionView:null` when enabled, and omit all three diagnostic fields when disabled. Include available debug/diagnosis only for confirmed failures. Keep the existing completion classification and forward exact message/result strings and optional sessionId/issues in both modes, including empty but present issue arrays. Treat authenticated engine 503 as confirmed even if its body fails, with the existing default message when absent. For ordinary confirmed rejections, retain available status/modality and diagnostic fields under the same view switch. For unknown dispatch state, emit the existing 502 outcome and repeat-risk explanation. For proven-unsent dispatch or unavailable placement, emit 503 with the existing reason. MCP errors retain the same structured response fields and message text while using the existing SDK tool-error path. Transport-level auth and retryability behavior remains with the owning adapter.
- [x] `mcp.go`, `http_policy.go`, `platform/deploy/k3s/manifests/ingress.yaml`, `install.ps1` and `installer_test.go` — choose 32 MiB for Full Cloud encoded HTTP MCP. 20,971,521 bytes need at most 27,962,028 standard base64 bytes before framing, leaving over 5 MiB for ordinary encoding overhead. This is a separate encoded transport cap, with the shared decoded request deciding the 20 MiB and 25-file outcomes. Remove any earlier nested lower MCP gate and verify the SDK receives a one-byte-over decoded payload. Keep REST Invoke's public maximum-derived budget and use the larger of the 210s publication budget and the installed public Invoke budget on the shared MCP POST listener and ingress route. Bound the individual Invoke tool by the configured public Invoke deadline measured from request arrival when sharing a longer transport deadline. Place the timeout wrapper before SDK argument handling or retain the arrival in authorized request context and apply the remaining time on tool dispatch. Use the installation-derived engine budget on both paths and verify default, shorter and larger policy examples. Document Full Cloud deployment limits and exact UI delivery handoff.

### Automated verification

- [x] From `platform/`, `go test -p=1 ./internal/cloudbackend ./internal/applicationclient ./deploy/k3s -run 'Test.*(Invoke|ExecutionViews|Ingress|MissionTimeout)' -count=1 -v` passed with disposable PostgreSQL and the exact engine JAR. Final main-branch verification follows transfer and independent review.
- [ ] Independently verify no missing view, response loss, authorization denial, scope denial, or settings change results in an extra engine dispatch. Record the pinned Java, issue/session and real HTTP MCP matrix for PR 2.3.11 to reuse.

### Optional developer checks

None. Live companion and browser playground evidence is scheduled outside this ticket.

## Test Strategy

Use the local signed issuer with interface-specific audiences, actual Full Cloud routes and SDK client, disposable PostgreSQL, and one controlled authenticated engine. Gate the actual Java proof on the exact pinned JAR and use recording skills and production controller routes. Reuse deterministic clocks and dispatch barriers from existing tests for switch and timeout cases. The testing plan specifies exact payload lengths, direct Java failures, and observer absence. [Testing plan](PR-2.3.8-invoke-skills-with-files-and-execution-views-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Signed and integration JSON/multipart exact maximum includes ignored/asserted bytes | Only the common decoder bounds the received body before trusted metadata | `TestInvokeAssertionLimitsIntegration` makes oversized bytes differ by one subject byte |
| REST and actual MCP file parity, no-file forms, empty input, nested arrays | Common decoder, two adapters, one outbound DTO | `TestCloudMCPInvokeFilesIntegration` and `TestInvokeMultipartRealJavaIntegration` |
| Invalid base64, pointers, repeated/missing parts and destinations prevent dispatch | Shared structural validator | `TestInvokeFileStructure` and actual HTTP portions of `TestCloudMCPInvokeFilesIntegration` |
| Production Java repeatable resource over pack size, unchanged ZIP rejection | Trusted engine serializer, repeatable mapper, publication adapter | `TestInvokeMultipartRealJavaIntegration` and Java controller limits cases |
| Internal invalid envelope, scalar/null overwrite and gaps known before execution | Engine mapper, pre-session failure projection | `InvocationMultipartControllerTest` and packaged Go-to-Java checks with dispatch and execution counts |
| Exactly 25 files and 20 MiB, plus one for both interfaces | Shared measures and 32 MiB encoded MCP cap | `TestInvokeBodyLimit` and `TestCloudMCPInvokeFileLimitsIntegration` |
| Role setting and exact visibility in both modes, toggle in flight | Manager operations and admitted switch snapshot | `TestCloudInvokeExecutionViewsIntegration` |
| Signed Caller, disabled/unpublished, one unknown dispatch | Shared admission and existing transport classification | `TestInvokePlacementIntegration` and `TestCloudInvokeExecutionViewsIntegration` |
| Post-session errors, pre-session omission, unavailable view, 503 versus loss | Public projection, resolver, and Framework mapper prerequisite | `TestCloudInvokeExecutionViewsIntegration`, pinned Java view test and Framework-owned throwing-mapper regression |

## Risks and Rollback/Recovery

The saved setting already exists and defaults off. No schema migration is needed here. A source rollback should revert Go and Java together because the outbound protocol and wrapper evolve in lockstep. Keep cross-ticket gaps named in local closeout. Never retry an Invoke based on timeout or missing diagnostics.

## References

- [Ticket](../tickets/PR-2.3.8-invoke-skills-with-files-and-execution-views.md) · [Research](../research/PR-2.3.8-invoke-skills-with-files-and-execution-views.md)
- [Engine API](../future/execution-engine-api.md) · [Phase 1 REST](../future/phase-1-rest-api.md#invoke) · [Phase 3 REST and MCP](../future/phase-3-api.md#documentation-invoke-and-invocation-history) · [Phase 3 evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)
