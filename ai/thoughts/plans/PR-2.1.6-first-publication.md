# First Publication Implementation Plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.1.6-first-publication.md`
- Research: `ai/thoughts/research/PR-2.1.6-first-publication.md`
- Outcome: A Manager can publish the selected current staged ZIP and use its durable request ID to track the outcome, including after a caller timeout or a newer accepted Publish.
- Baseline: `b5e6dd3`, following PR 2.1.2 through PR 2.1.5. The full pipeline uses an orchestrator-owned local commit after clean review.

## Current State

`Backend.New` serves Create and Stage. `lockOwnedApplication` already serializes Stage against changes to the application, `lookupStagedRevision` supplies its immutable digest, and `packStore.read` checks the exact retained path, bounded file size and hash. `Application.CurrentPublication` is a nullable version string. No production code assigns it and no durable request currently links a version to its staged revision. Stage stores validation advice and shares its own process-owned attempt by revision.

`Backend.publicationTarget` is the existing selector for new Validate and Install calls. `Backend.RefreshEngine` supplies fenced authenticated refreshes for the original Pod UID and JVM. `applicationclient.Client.Validate` already owns the Stage/Publish multipart shape and per-exchange deadline. Java already installs the candidate and returns 204 or a UTF-8 text rejection. Go has no Install client and no publication coordinator.

`http_policy.go` and `deploy/k3s/manifests/ingress.yaml` already specify the 210-second Publish route. Existing installer tests inspect rendered assets. The prior disposable K3s Pod run bypassed ingress.

## Desired End State

The Publish POST checks current Manager access and lifecycle. On a current selection it checks for a matching durably published revision, checks the retained ZIP, and commits a new request before any placement or fresh validation. Known outcomes carry the request ID and version, and the authorized GET reads their durable state by both IDs. A 202 at either caller boundary leaves the accepted operation running. A successful outcome records the request's confirmation time and advances the pointer only when its acceptance is still latest. Each accepted request can dispatch Install at most once.

The first real success traces the original ZIP through Stage, authenticated Go-to-Java Install, PostgreSQL and a fresh namespace snapshot. Later requests proceed in acceptance order for the same application. Independent late confirmation remains possible on the original Pod/JVM after the initial caller wait and dispatch hold expire. All acceptance criteria map to code and tests below.

## Scope

### In scope

- Phase 1 Publish POST and request GET, shared publication primitives, PostgreSQL migration, same-process ordering and confirmation, authenticated Install, and a reusable current confirmed publication lookup for PR 2.1.7.
- Controlled Go timing, explicit loopback PostgreSQL and pinned Java verification, plus a real long REST Publish through the production Go listener and rendered route in disposable K3s/Traefik.

### Out of scope

- Invocation routing, historical-selection confirmation, saved variables, mutable runtime settings, Restart, reconciliation after backend or JVM replacement, restoration, history/download and trimming workflows, and the filesystem application operations log.
- Designated external-cluster work in earlier readiness and engine observation ledgers.

## Active Project Guardrails

None recorded in the Design Lens. Follow `AGENTS.md`, `loomspan-console/AGENTS.md`, the Go backend roadmap, the Phase 1 REST API, and the execution-engine API. Preserve authorized diagnostics, including the verbatim Java Install rejection status and message. The developer approved the 32 MiB inclusive budget for encoded missing occurrence diagnostics and the separate 16 MiB inclusive raw Validate response budget in PR 2.1.5. Reuse both rules at their existing boundaries.

## Impact and Risk Analysis

- Admission and confirmation both change durable state. An application row lock must serialize the latest-acceptance decision, and in-process queue registration must follow the commit order. HTTP cancellation after acceptance must leave the worker and its receipt intact.
- No-ops compare revision IDs via durable intent. A matching or missing namespace in a new Java process cannot alter a no-op, and a digest alone cannot identify a staged revision.
- Response loss is ambiguous once the authenticated connection may have transmitted the Install. HTTP transport retries, redirects and incomplete diagnostic bodies are material at this boundary. Two success paths must converge on the same idempotent durable write.
- Queue delay, independent Validate and Install budgets, caller confirmation wait and later hold can all overlap. Wall-clock sleeps alone cannot prove equality at 90 seconds. Successful ingress acceptance needs the production match, controller and listener, plus the actual accepted Publish response.

## Implementation Approach

### Durable admission, identity and protection

Add one publication-request journal. A row contains namespace, opaque request ID and target version, operation, a durable increasing acceptance order, actor, staged revision ID, digest, acceptance time, dispatch identity when known, status, original failure status/diagnostic when known, and confirmation time. Use the row’s state to distinguish an outstanding ZIP protection (`pending` or `unconfirmed`) from a terminal failure. A succeeded row remains a confirmed publication and its staged-revision/digest link supports lookup and future history. Protection of a current publication is independent of outstanding requests. Keep failure provenance on its row after its protection ends.

Allocate IDs and order under the same application row lock that Stage uses. Use an identity/sequence value assigned during the serialized insert, scoped by namespace for latest comparisons. Gaps are immaterial. Use same-namespace constraints for revision and target lookup, unique request/version keys, and checks for state and terminal fields. The existing schema has no production writer of `current_publication`. Preserve existing applications, staged rows and advice when applying the new migration. Add a same-namespace foreign key from `current_publication` to the journaled target version. Application code sets it with a successful journal transition in the same transaction. Replace fixture-only synthetic versions with seeded confirmed records while retaining the existing assertions. Expose a query for the current confirmed version and its exact revision/digest. Match the stage selection using a small metadata query without decoding stored validation advice.

After the authenticated handler checks Manager and lifecycle, repeat the relevant checks in the acceptance transaction. Check no stage, stale selection, then already published, then the selected ZIP. A missing retained ZIP yields re-upload before allocation. Reuse confined file lookup and verification. Distinguish storage/access errors from a missing file. Commit the accepted row before engine work. Under an application-scoped acceptance gate, commit and register each successful admission before the next local acceptance can register. Keep global synchronous lock scope limited to obtaining/releasing application state. A request canceled before admission can stop. After starting admission, bound the transaction with process lifetime and a SQL deadline so a disconnected caller cannot strand a successful commit between acceptance and queueing. Resolve an indeterminate commit with a fresh transaction that locks the same application row and looks up the allocated ID before proceeding for that namespace. Never dispatch an unverified admission or allocate a second request to resolve the first.

### Queue, attempt and terminal writes

Use the backend lifetime for queued work, network dispatch and late confirmation. Keep FIFO work per namespace and independent application queues. Publish occupies its turn through preparation, fresh validation and Install. Eligibility ends the queue wait so the caller can await the ordinary attempt outcome through validation and dispatch. An ambiguous Install holds the next dispatch until a fresh authenticated snapshot confirms the installation or 60 seconds have elapsed since confirmation started. Success delivery separately waits for the confirmation transaction to commit. Continue monitoring expired holds independently. Store the time of first queue entry and a single queue deadline on each caller's attempt. Resolve timer and eligibility transitions under the queue mutex or in a single scheduler state machine. Both the timer path and dispatch path must apply the same eligibility rule, including a scheduled hold ending exactly at the deadline. Record when eligibility became available so a late-scheduled waiter cannot flip a past decision. A 202 Pending does not dequeue the request or allow a second install. Accepted request state stays pending during ordinary work before ambiguity. Attempt the durable unconfirmed write as the ambiguous reply path starts. If the write is still retrying at the 30-second deadline, return 202 Unconfirmed and keep retrying in the background while GET shows the last committed state.

Freeze the accepted revision and effective settings and use an explicit empty Phase 1 values map. Read the same protected immutable ZIP at the head of the queue, inspect it with `publicationpack.Inspect`, and reuse `effectivePublicationSettings` and `validatePack`. Use the current selector for a new Validate, accept only a complete valid report, and reject every missing/blank occurrence with its authored source and path. For invalid candidates, include relevant engine issues in a durable human-readable diagnostic. Use a second selector decision for Install. Keep the selected Install identity for confirmation, even if Validate and Install had different eligible identities. Distinguish observed shutdown from other placement failures. Rows whose preparation, validation or Install fails terminally release their outstanding ZIP protection.

Record terminal outcomes with bounded, retryable writes while the process is alive. Retain an observed result in memory until its transaction commits. Retry database work with the same request ID and stable first observed confirmation time, and leave the engine alone. For success, lock the application row independently of the original actor or current lifecycle, mark the original row successful, and check for any newer accepted request in the namespace before updating the current pointer. Both pending and terminal newer operations count. A retried unconfirmed write or a repeated confirmation cannot regress a succeeded row or replace its first confirmation time. Publish responses follow the committed result. If persistence is unavailable, keep retrying within the process lifetime and leave the last durable state queryable when the database is available. A caller-specific timeout is never evidence of an installation failure.

### Install and confirmation

Extend `applicationclient` with an Install client result distinguishing acknowledged 204, complete authenticated rejection, provably unsent failure, and possibly dispatched without a definitive reply. Reuse publication multipart, TLS roots, management credentials, direct IP/DNS SNI and fresh 30-second request context. Use a single-use HTTP/1.1 Install connection with a non-replayable body, no redirect following or application retry. Keep Validate's transport behavior. Use HTTP tracing only for a conservative pre-write distinction, such as failure before handoff of the fresh authenticated connection, with the result of any attempted/partial write treated as possibly sent. Prove zero accepted engine requests for DNS-independent connection/TLS failures and count wire requests under failures after handoff.

Treat 204 as definitive. For a complete documented non-success response, read its UTF-8 text through EOF within the same deadline and return the original status and message, including whitespace and line breaks. Do not add a Validate-style body cap to Install, which has its own verbatim wire contract. Store diagnostics losslessly, including UTF-8 controls PostgreSQL text cannot represent, using a lossless SQL representation such as `bytea`. Treat an incomplete or noncontract response after possible transmission as ambiguous and withhold partial diagnostics.

Capture confirmation start at detection of reply loss, or at the outbound deadline for silence. Commit the unconfirmed transition and launch the first authenticated refresh immediately, without making the timer await the refresh or a SQL write. Count refresh/gate time in both the 30-second caller wait and 60-second hold. Continue with a cancellable, bounded nonbusy refresh cadence using the same Pod/JVM. Require exact namespace and version from a fresh authenticated response. Do not consume the last disconnected snapshot or send the request to another Pod/JVM. A 204 also requests an immediate refresh for routing, independently of successful outcome delivery. Expired holds and follow-up observation cannot cause corrective installs.

## Phase 1 — Journal, admission and REST

### Changes

- [x] `loomspan-console/internal/cloudbackend/migrations/00004_publication_requests.sql` and `publication_store.go` — add the journal schema, transaction functions for admission and terminal transitions, GET by namespace/ID, and the current confirmed publication query. Reuse/move the shared row lock and split staged lookup metadata from advisory decoding in `staging.go` as necessary.
- [x] `loomspan-console/internal/cloudbackend/publication_rest.go`, `backend.go`, and `server.go` — register exact Publish and GET routes, handle JSON and current Manager access, use the existing error/lifecycle response conventions, and include the new routes in the starting-state JSON handling before readiness. GET is read-only and does not reject a Manager solely because the app is deleting.
- [x] `loomspan-console/internal/cloudbackend/publication_integration_test.go` and `publication_rest_test.go` — prove admission versus denial, lifecycle/state/no-op precedence, current pointer and receipt scope, migration from staged data and protection transitions.

### Automated verification

- [x] `go test ./internal/cloudbackend -run '^(TestPublishREST|TestPublicationRequestIntegration)$' -count=1 -v` from `loomspan-console/` with the explicit loopback PostgreSQL fixture for the integration test. Assert admitted rows and exact response shapes. Assert no IDs, durable changes or engine calls for early returns.

### Optional developer checks

None.

## Phase 2 — Transport, ordering and confirmation

### Changes

- [x] `loomspan-console/internal/applicationclient/publication.go` and `client.go` — implement Install multipart and result classification. Reuse current limits for Validate. Cover actual direct mTLS request and response behavior in `publication_test.go`.
- [x] `loomspan-console/internal/cloudbackend/publication.go`, `startup.go`, `server.go` and `validation.go` — wire the coordinator after startup migration, preserve it on reload, cancel/join workers before DB close, share existing validation and observation entry points, and implement controlled queue and refresh timers.
- [x] `loomspan-console/internal/cloudbackend/publication_test.go` and `publication_deadline_test.go` — control predecessor transitions and document boundary times, cover original identity and no retry, and run opt-in real outbound deadlines with the existing Stage deadline fixture conventions.

### Automated verification

- [x] `go test ./internal/applicationclient ./internal/cloudbackend -count=1` and `go test -race ./internal/applicationclient ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` from `loomspan-console/`. Verify ordering, exact-deadline decisions, cancellation and termination under concurrent callers.
- [x] With the opt-in local deadline fixture, run `go test ./internal/cloudbackend -run '^TestPublishOutboundDeadline$' -count=1 -v -timeout=12m`. Record actual independent timeout and slow-header results.

### Optional developer checks

None.

## Phase 3 — End-to-end verification and handoff

### Changes

- [x] `loomspan-console/internal/cloudbackend/publication_java_integration_test.go` — reuse `launchStageJava`, `stageSQLBackend`, the signed REST issuer, and the reference-free pack. Prove Stage, fresh Validate and one real Java Install followed by GET and exact fresh observation.
- [x] Use the existing `loomspan-console/deploy/k3s/manifests/ingress.yaml`, identity/Service definitions and production image in a disposable local node with a real compatible Traefik/CRD pair. Use the actual Cloud POST and a controlled authenticated engine peer to hold a predecessor and complete B after more than 90 seconds. The accompanying testing plan gives fixture requirements and evidence. No production manifest change is needed unless actual verification demonstrates an issue with the required path.
- [x] `ai/thoughts/implementation/PR-2.1.6-first-publication.md` — record commands and outcomes, including the real Java pack, exact ingress path, and receiving PR 2.1.7/Phase 2 interfaces. Carry the inherited external ledgers open.

### Automated verification

- [x] `go test ./internal/cloudbackend -run '^TestPublishRealJavaIntegration$' -count=1 -v`, `go test ./...`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool build-cloud`, and `git diff --check`. Record the explicit fixture variables and actual test cases run.
- [x] Run the HTTPS fixture procedure in the testing plan. Assert the real route and access log, HTTP 200 and durable receipt match, elapsed time greater than 90 and less than 210 seconds, and exactly one Install for the reported target.

### Optional developer checks

The [PR 2.1.2 readiness ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and [PR 2.1.3 observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) retain their designated environment prerequisites. The disposable ingress fixture fulfills this ticket's ingress check only.

## Test Strategy

Use deterministic clock-driven coordinator cases for concurrency and timing rules, local wire tests for transport and identity, explicit disposable PostgreSQL for transaction/REST checks, pinned Java for the actual Install, and real HTTPS ingress for the long-running POST. The [testing plan](PR-2.1.6-first-publication-testing.md) gives test entry points and safe commands for each layer.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| 90-second pending behind several predecessors, durable GET and eventual ordered single dispatch | Coordinator enqueue timestamp, expiry decision and continuation | `TestPublishQueueDeadline`, `TestPublicationRequestIntegration` |
| Eligibility before and exactly at 90 seconds, success after 90 through ingress, and own unconfirmed expiry | Common eligibility transition, existing 210-second routes and per-attempt confirmation | `TestPublishQueueDeadline`, disposable HTTPS fixture |
| Independent 30-second Validate/Install, Validate timeout, Install 204 at 25 seconds | Fresh exchange contexts and shared outbound timeout | `TestPublishOutboundDeadline` |
| Unsent failure, lost reply at 4 and silence at 30, immediate refresh, 30/60 boundaries and one dispatch | Install result classification and confirmation start/deadline ownership | `TestInstallPublicationWire`, `TestPublishOutboundDeadline`, `TestPublishConfirmation` |
| Deleting precedence and missing stage | Publish handler and locked store admission | `TestPublishREST`, `TestPublicationRequestIntegration` |
| Already published, stale selection after newer Stage, and still no-op after replacement JVM | Ordered staging/current lookup on durable state | `TestPublicationRequestIntegration`, `TestPublishRealJavaIntegration` |
| Real Install, original ZIP and matching fresh observation | Client multipart, successful store transition and routing refresh | `TestPublishRealJavaIntegration` |
| Disconnected, terminating or two visible UIDs after acceptance, no calls on overlap, and second placement check | Existing placement and recorded failure diagnostics | `TestPublishPlacement` |
| Invalid, missing values and unavailable validation after acceptance, plus denied or missing ZIP before it | Shared inspection, fresh Validate and scoped admission | `TestPublishREST`, `TestPublicationRequestIntegration` |
| Same request late success with no newer request, commit before success | Confirmation transition and pointer update | `TestPublishConfirmation`, `TestPublicationRequestIntegration` |
| GET observes A before and after late confirmation with a newer pending acceptance | Confirmation of original ID and durable scoped GET | `TestPublishConfirmation`, `TestPublicationRequestIntegration` |
| Failed request reason, foreign ID/missing ID parity and nonmember denial | Manager gate plus scoped read | `TestPublicationRequestIntegration` |
| Release on A confirmation at 45 or at 60, then preserve B after late A | Same-process hold and newer-acceptance condition | `TestPublishConfirmation`, `TestPublicationRequestIntegration` |
| B fails after release, A confirms late, P remains current and no corrective install | Status-independent latest order and immutable dispatch identity | `TestPublishConfirmation`, `TestPublicationRequestIntegration` |

## Risks and Rollback/Recovery

Retain the additive journal and staged files if the binary must be rolled back. Earlier binaries cannot process or expose these requests. Leave ambiguous records with their last durable state for a later recovery implementation. Phase 1 does not replay a previously dispatched Install. Any schema or data rollback must preserve accepted requests and their byte references. A controller or served CRD that cannot run the rendered route is a missing acceptance result, even if a direct request or generic ingress succeeds.

## References

- [Ticket](../tickets/PR-2.1.6-first-publication.md), [research](../research/PR-2.1.6-first-publication.md), [Phase 1 REST](../future/phase-1-rest-api.md#publish-and-request-lookup), [Go ordering and confirmation](../future/go-backend-roadmap.md#unconfirmed-publications), [ZIP protection](../future/go-backend-roadmap.md#pack-history), [engine wire contract](../future/execution-engine-api.md#internal-api-requests).
- [Stage handoff](../implementation/PR-2.1.5-stage-and-validate.md), [public deployment assets](../../../loomspan-console/deploy/k3s/README.md), [next Invoke ticket](../tickets/PR-2.1.7-invoke-first-skill.md), [Phase 2](../phases/go-backend-phase-2-publication-lifecycle.md).
