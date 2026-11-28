# Stage a pack and validate its revision Implementation Plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.1.5-stage-and-validate.md`
- Research `ai/thoughts/research/PR-2.1.5-stage-and-validate.md`
- Outcome A Manager uploads an original ZIP for the assigned application namespace and receives a durable staged revision with completed or unavailable validation feedback.

## Current State

`Backend.New` registers only Create. `verifyRESTCaller`, `writeApplicationError` and `ApplicationOperations.RequireApplication` already implement the bearer and application boundaries. `RuntimeState` publishes the opened PostgreSQL database, verifier and application operations after embedded Goose migrations. The shared volume mounts the pack directory at `cloudconfig.PackRoot`. The application tracks `current_publication` and has no staging pointer. `Backend.PlacementTarget` uses the synchronized observation of one authenticated nonterminating Pod and JVM. The existing application client has shorter limits for Console traffic. Java already owns the authenticated Validate controller, multipart adapter and Framework report. The materialized Framework variable corpus is pinned with the Console fixtures. Baseline is `5559135`.

## Desired End State

Stage accepts an authorized raw ZIP, checks all authored contents and preserves the exact bytes in namespace-scoped immutable storage. Each new staging revision automatically runs advisory validation. An identical current ZIP keeps its revision, actor and timestamp, applies saved or shared validation, and can retry after an unavailable attempt or process restart. The REST response identifies the staged revision whose feedback it carries. Rejected requests preserve the previous staging data. A published revision continues to serve during Stage and validation.

## Scope

### In scope

- Stage REST, pack inspection and discovery, digest storage, revision and completed-report persistence, and authenticated Java Validate.
- Shared inspection, selected revision, row-lock, settings, and outbound deadline boundaries for Publish. A portable reference-free sample and repeatable Stage procedure for phase close.

### Out of scope

- Publish and Install operations, retry endpoints, saved application variable management, MCP, history and downloads, promotion, trimming, and deployment changes. The existing ingress's general route has an unrestricted write timeout, and the Go listener has no Stage response timeout that would cut off the call. The 30-second contract governs each outbound HTTP exchange.
- The earlier live readiness, storage, ingress, installer and engine ledgers. Preserve their deferred status and prerequisites.

## Active Project Guardrails

None recorded in the design lens. Use the ticket and linked roadmap contracts, preserve authored data and diagnostics under `loomspan-console/AGENTS.md`, and keep the Java and Go wire contracts in lockstep. Exercise local disposable resources with explicitly scoped fixture settings.

## Impact and Risk Analysis

- Untrusted ZIP parsing can consume resources or disagree with the Java reader about path and directory structure. Inspect before any storage, enforce actual expanded byte accounting including companions, and keep readers aligned for supported archive forms. Use the opaque ZIP as the source of truth and never extract a companion file to the host.
- Concurrent Stage, a lifecycle transition, or future trimming can reorder protected references. Recheck the owner and lifecycle state under the row lock, and apply digest comparison and pointer changes there. A slow Validate must release the row lock before dispatch. Use immutable revision identity for feedback and include the app namespace in lookups.
- The filesystem and PostgreSQL have separate commit boundaries. Make a complete file durable before SQL points at it and leave a finished unreferenced file safe to reuse when commit outcome is ambiguous. A timeout, lost reply, interrupted body, or report save failure can leave a staged revision with no completed report. A subsequent identical upload can recover without replacing that revision.
- Go's observation client policy would misclassify slow but completed reports. Separate the publication HTTP exchange from the Console observation limits and preserve mTLS, Pod IP, DNS SNI, and redirect policy. Maintain the exact documented report content and use the input and deadline bounds. The engine contract sets no separate report byte ceiling.

## Implementation Approach

`stageApplication` authenticates and obtains the authorized application before it reads ZIP bytes. The shared Stage operation takes the authorized application and actor, inspects and hashes the ZIP, calls the locked store, and returns a typed revision and feedback. A reusable `validatePack` performs Cloud occurrence checks and authenticated Java requests on the selected input and runtime settings. Stage alone layers saved feedback and in-process coalescing around it. Publish will call the shared validator afresh and scope selection and ZIP protection to its own acceptance transaction.

Use one process-owned attempt per `(namespace, revisionID)` as supported by the single Go replica. An arriving request attaches after it identifies the accepted revision. A caller may stop waiting without canceling other waiters' work. A shared attempt keeps its initial result for attached waiters, even when an unavailable result allows a later retry. Backend shutdown cancels unresolved attempts and drains workers before closing SQL. Persist a completed report and its checked-at timestamp together before releasing its result. A subsequent claim rechecks saved feedback so a concurrent completion cannot cause a duplicate engine dispatch. In this contract a completed invalid report is reusable.

Use stable Phase 1 diagnostics where the contract leaves representation open. Ordinary pack failures include a message and the authored source or path when applicable, with both ZIP paths for collisions. Variable discovery failures use `reason` and ordered `locations` entries carrying `source` and `path`, plus the message. Use the first ordered failure reason for the top-level reason and carry the locations associated with that failure in authored order, consistent with the Framework discovery corpus. Completely rejected discovery results carry no staging metadata. Report `status: unavailable` with the staged and explicit-Publish guidance, adding shutdown and no-dispatch wording when the same placement decision observes a terminating Pod. An unexpected database or pack write failure before an accepted revision is a retryable JSON 503. Retain the completion timestamp in storage for later history use, since the Phase 1 Stage success shape does not request it.

## Phase 1: Inspect original ZIPs and discover authored references

### Changes

- [x] `loomspan-console/internal/publicationpack/pack.go` and `zip.go` define `Inspect(namespace, bytes)`, V1 constants, the exact-byte digest, structured preflight errors and typed ordered discovery. Enforce 1,000,000 ZIP bytes and 1,000 actual entries inclusive. Count actual file bytes across execution and companion entries up to 10,000,000 inclusive, checking decompression, size and CRC through EOF. Count directory entries and verify directory bodies are empty. Reject unsupported/encrypted or malformed entries, local and central header disagreement, invalid encoding, unsafe or ambiguous components, nonregular types and duplicate or case-colliding paths. Include implicit-directory spelling and file/ancestor collisions. Accept explicit directory entries or implied directories and one exact root. Use UTF-8 when explicitly flagged and CP437 otherwise. Verify single-disk ZIP64 and ZIP comments compatible with the Java reader. Preserve the submitted archive regardless of parsing helpers.
- [x] `loomspan-console/internal/publicationpack/layout.go` validates one root `SKILL.md` with matching name, Agent Skills frontmatter and a nonblank instructions body. Use the linked specification for frontmatter constraints. Validate the exact `loomspan/execution.yaml` and allowed lowercase `loomspan/skills/` subtree. Reject extra files or directories under the execution subtree and reserved administrative keys even when their sections are empty. Check every executor owner selector against the assigned namespace. Read actual skill declaration names, enforce `skillidentity` grammar and uniqueness and cite the authored pack-relative file for a qualified length over 64. Keep Java responsible for Framework semantics, references and composed settings.
- [x] `loomspan-console/internal/publicationpack/variables.go` uses authored YAML nodes for structural checks and discovery, with only one document parsed per file. Apply the pinned Framework's Core scalar typing, non-specific tags, logical expansion check and recursion rejection. Use actual root keys for selectors, preserve authored entry order and walk keys before values. Each alias use contributes its own authored location. Use Java-compatible whitespace and path formatting. Traverse execution first and skill documents in ZIP order, consistent with the existing Java reader and the earlier local Go milestone. Reuse the discovery entry point for corpus `documents` supplied in listed order and for the next ticket's selected ZIP. Phase 1's empty value map makes every discovered occurrence missing.

### Automated verification

- [x] `go run ./internal/buildtool framework-inputs verify` then `go test ./internal/publicationpack -count=1` from `loomspan-console/`. All three inclusive boundaries, authored rejection diagnostics and every full corpus case pass.

### Optional developer checks

None.

## Phase 2: Store and serve the Stage revision

### Changes

- [x] `loomspan-console/internal/cloudbackend/migrations/00003_staged_revisions.sql` records `cloud_staged_revisions` with scoped `(namespace, revision_id)` identity, original digest, format version 1, actor, staging time, and nullable matched completed-report/timestamp fields. Add a nullable `current_staged_revision` on `cloud_applications` with a same-application reference. Keep historical revision rows needed to complete an older attempt. A report save addresses the scoped revision, independent of which is current. Store JSON feedback in a representation that preserves all legitimate JSON string contents.
- [x] `loomspan-console/internal/cloudbackend/staging.go` implements locked acceptance and selected/current revision lookup. Share a `SELECT ... FOR UPDATE OF a` application-row helper that can run inside a caller's transaction. Check current owner and `Deleting` under that lock, compare exact digest to the current revision, durably ensure the immutable file exists, insert only when the new digest differs from current, and commit the pointer update atomically. A re-upload after a different digest gets a fresh revision ID even when its verified content-addressed file is reused. Keep the original actor/time and completed report for identical current bytes. Scope durable report reads and writes by namespace and revision ID. Keep current publication independent.
- [x] `loomspan-console/internal/cloudbackend/pack_store.go` owns reads and writes beneath `cloudconfig.PackRoot`. Use canonical validated namespace and computed hex SHA-256, confinement to the mounted root, and regular file checks. Create a private temporary file in the destination directory, write and sync it before atomic rename, and ensure file/directory durability as supported by the deployed filesystem. Verify retained bytes before reuse, preserve reusable file timestamp and scope cleanup to the temporary file. No archive member path becomes a filesystem path. If file publication succeeds and SQL cannot confirm commit, the content-addressed file is safe for later reuse or trimming under the shared row lock.
- [x] `loomspan-console/internal/cloudbackend/staging_rest.go`, `backend.go` and `startup.go` wire the route, pack runtime and shared operation. Reuse REST bearer and Manager authorization before reading body or creating pack paths. A deleting application returns JSON 409 with `reason: "Deleting"`. `application/zip` raw bodies use `http.MaxBytesReader` so exact-size known-length and streamed bodies pass and oversized bodies return 413. Invalid body media type or pack returns 400. Readiness and auth failures use the existing status conventions. Successful staging returns `stagedRevisionId` with validation feedback. Update the old route inventory expectation.

### Automated verification

- [x] `go test ./internal/cloudbackend -run '^TestStage' -count=1` exercises authenticated listener outcomes and protected transitions. With the disposable PostgreSQL fixture, `go test ./internal/cloudbackend -run '^TestPostgresStagingIntegration$' -count=1 -v` applies prior and new migrations, tests the actual row lock, and verifies exact bytes, metadata, and current pointer.

### Optional developer checks

None.

## Phase 3: Validate using the admitted engine and persist its feedback

### Changes

- [x] `loomspan-console/internal/applicationclient/publication.go` introduces `PublicationDeadline = 30 * time.Second`, typed publication settings, the two-part multipart builder, and `Validate`. Give the POST an operation transport sharing the client's Pod destination, installation-only roots, management mTLS identity, no-proxy and no-redirect policy. The existing client's shorter connect, TLS, header and GET request limits must not shorten this exchange. Use one fresh context timer from before transport connection through report EOF. The Java management URI SAN is the POST authentication while the Console key remains on observation. Classify non-200, malformed and incomplete reports as unavailable. Require the documented report fields and complete JSON through EOF, including zero-length arrays. Preserve issue data and distinguish `valid:false` from a protocol error.
- [x] `loomspan-console/internal/cloudbackend/engine_observation.go` makes the same synchronized placement check available to validation with an ineligibility reason. Count terminating and replacement Pods in the selector and return no client while both are visible. Check at the point of admission immediately before sending. Retain admitted work's lifetime separately from observation connection churn.
- [x] `loomspan-console/internal/cloudbackend/validation.go` builds effective runtime settings using `60s`, depth `32`, attachment size `20971520B`, quotas `64/128/32/64/192/200000`, and the saved trace persistence selection (application default `ONERROR`). Invoke Java even with missing variables. Return `engineReport`, `cloudIssues` and every ordered `missingVariables` occurrence only when complete. Keep collection fields as arrays. With successful Cloud preflight and no further Cloud findings, `cloudIssues` is empty. Provide reusable fresh validation for Publish, with no Stage-specific cache in it.
- [x] `loomspan-console/internal/cloudbackend/staging.go` and `server.go` connect the per-revision shared attempt to server lifetime. A result that arrives after another revision is staged still writes and responds with the original ID. Save a validated response with its timestamp under a bounded SQL context separate from the outbound deadline, then release waiters. Shutdown clears in-process sharing while preserving committed revision metadata and durable completed reports. There is no Install transport call in this ticket.
- [x] `loomspan-console/internal/cloudbackend/testdata/staging/` supplies an authored, namespace-parameterized one-skill sample and companion instructions. Reuse the test-only Java `MilestoneExecutorConfiguration` for deterministic reference-free `echo` behavior with no external provider. Document how to generate the exact archive, call Stage with the existing test issuer token, and capture the response and expected digest. Pass this to PR 2.1.6 and PR 2.1.7 with the fixture host dependency explicit.

### Automated verification

- [x] `go test ./internal/applicationclient ./internal/cloudbackend -count=1` covers report protocol and deterministic placement/concurrency. `go test ./internal/cloudbackend -run '^TestStageOutboundDeadline$' -count=1 -v` proves delayed headers and both timeout modes with production timing. With the disposable database and pinned wrapper fixture, `go test ./internal/cloudbackend -run '^TestStageRealJavaIntegration$' -count=1 -v` verifies actual Java results through authorized REST and native staging persistence.

### Optional developer checks

None for this ticket. Earlier live ledgers carry their own open checks.

## Test Strategy

Use unit/corpus tests for archive and YAML semantics, controlled loopback peers for response timing and observation transitions, native PostgreSQL for row locking and durable revision behavior, and the real pinned Java engine over local mTLS for complete REST acceptance. Run the commands and fixtures in the [testing plan](PR-2.1.5-stage-and-validate-testing.md). Use repository-wide Go and buildtool verification once the focused checks pass.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Shared 30 seconds, delayed headers, silent and stalled body | `applicationclient.PublicationDeadline` and publication transport | `TestStageOutboundDeadline` |
| Seeded Deleting app | Authorized early guard and locked recheck | `TestStageAdmission` and `TestPostgresStagingIntegration` |
| Real Java, exact ZIP, result bound to original revision | REST, packed-byte store, scoped report save | `TestStageRealJavaIntegration` and `TestPostgresStagingIntegration` |
| Three inclusive boundaries, layout/path and offline 64/65, rejection and denied access | `publicationpack.Inspect`, REST cap and Manager gate | `TestPackLimits`, `TestPackLayout`, `TestStageAdmission` |
| Identical upload, one attempt and shared timeout/retry, saved invalid report | Durable digest comparison, per-revision attempt, report save/read | `TestPostgresStagingIntegration` and `TestStageOutboundDeadline` |
| Offline and terminating upload then retry on same revision | Actual observer eligibility and unavailable response | `TestStagePlacement`, `TestPostgresStagingIntegration` |
| Restart between staging and completed report | Process-independent revision row and file, new attempt on recover | `TestPostgresStagingIntegration` |
| All materialized variable fixtures and collision successful discovery | Authored discovery entry point | `TestVariableFixtureCorpus` |
| Blank marker 400 and unchanged prior revision, then valid missing reference | Structured preflight and complete result | `TestPostgresStagingIntegration` and `TestStageRealJavaIntegration` |
| Repeated missing occurrences alongside independent Java issue | Shared validation result | `TestStageRealJavaIntegration` |

## Risks and Rollback/Recovery

If an upload fails preflight, the staged pointer and feedback still refer to its predecessor. Files are finalized before installing SQL references to avoid partially stored current packs. On uncertainty after a database commit, identical retries learn the actual current revision from SQL. If an old attempt finishes after supersession, only its revision gets its report. Go restart may replay an unsaved advisory Validate, as required. Keep the migration additive and preserve evidence when diagnosing migration failure or rolling the service back. Earlier tickets' live readiness and deployment checks remain in their ledgers.

## References

- [Ticket](../tickets/PR-2.1.5-stage-and-validate.md), [research](../research/PR-2.1.5-stage-and-validate.md), [Phase 1](../phases/go-backend-phase-1-first-application.md)
- [Roadmap](../future/go-backend-roadmap.md#staging-revisions-and-validation), [REST](../future/phase-1-rest-api.md#create-and-stage), [pack format](../future/publication-package-format.md), [variable conformance](../future/application-variable-conformance.md), [engine API](../future/execution-engine-api.md#validate-and-publish-responses), [Agent Skills specification](https://agentskills.io/specification)
- [Console build inputs](../implementation/PR-2.1.1-console-home.md), [readiness](../implementation/PR-2.1.2-backend-readiness.md), [engine observation](../implementation/PR-2.1.3-engine-observation.md), [owner applications](../implementation/PR-2.1.4-owner-applications.md)
