# Restart published applications implementation plan

## Overview

- [Ticket](../tickets/PR-2.2.8-restart-published-applications.md)
- [Research](../research/PR-2.2.8-restart-published-applications.md)
- A Manager can Restart the durably current pack at its original publication version. Cloud supplies fresh application inputs, Java replaces the private generation, and Cloud confirms the generation change on the original JVM under the accepted request ID.

## Current State

Cloud starts at local commit `cf2cb70`. The Postgres `acceptRestart` method in `platform/internal/cloudbackend/publication_store.go` already resolves the successful originating Publish and protects its exact ZIP and revision under the application row lock. `recordDispatch` and migration `00005_publication_operation_identity.sql` already support a prior generation or explicit observed absence. The confirmation transaction guards current by acceptance order and the history query includes only successful originating Publishes.

`publicationOperations` in `platform/internal/cloudbackend/publication.go` owns admission, the per-namespace queue, and the process timers. It accepts and dispatches Publish only. The confirmer checks namespace and version for ambiguous Publish replies. A successful new Publish has a definitive receipt and an independent routing refresh. `Backend.RefreshEngine` in `engine_observation.go` authenticates the snapshot and ties it to a Pod UID and JVM identity. It can refresh an existing operation independently of the sole eligible target check for new dispatch.

`publication_rest.go`, `backend.go`, and `server.go` serve Publish and by-ID lookup. `http_policy.go` and the installer ingress manifest apply 210 seconds to exact POST Publish. The pinned Java `PublicationService` supports publishing another generation at the same version. Framework selects a generation at Java admission. [Restarting an application](../future/go-backend-roadmap.md#restarting-an-application) · [Publication and cutover](../future/java-execution-engine-roadmap.md#publication-and-cutover)

## Desired End State

- Signed Manager `POST /restart` accepts an empty body. An application without durable current returns 409 and `not_yet_published`; the response contains no request ID. A staged ZIP alone cannot become Restart's input. The originating Publish's version, revision and ZIP remain fixed once the transaction accepts the Restart. [Phase 2 REST contract](../future/phase-2-rest-api.md#publication-and-packs)
- A Restart reads the referenced variables once from the destination application, checks all missing occurrences, and sends the original ZIP, same version and captured settings through a single engine Publish. The engine prepares directly. Other namespaces and already admitted work retain their generations.
- Durable dispatch evidence comes from a fresh authenticated pre-dispatch observation of the eligible target. A lost response or 204 starts the current 30-second caller window and at most 60-second successor hold at the outbound observation time. Only a matching authenticated same-JVM snapshot can succeed the receipt. New Publish retains definitive 204 behavior.
- Publish and Restart share acceptance order, a 90-second caller queue deadline, and the durable outcome and by-ID lookup. Older success can update its own receipt and last confirmation without changing durable current after a newer acceptance. Pack history preserves the originating Publish's provenance. [Unconfirmed publications](../future/go-backend-roadmap.md#unconfirmed-publications)

## Scope

### In scope

- Manager Restart route, startup response, shared operation and 210-second public budgets in Go and Traefik.
- Ordered dispatch, explicit pre-Restart generation evidence, immediate post-dispatch confirmation, and application isolation during Java cutover.
- Exact clock, signed-owner/native SQL, authenticated engine and pinned Java verification.

### Later tickets

- PR 2.2.9 owns interrupted Go process reconciliation, confirmed original JVM exit, retention-hold release on exit, and automatic restore. Persist the evidence and make the same matcher usable by that pass.
- PR 2.2.10 owns the latest-operation and status REST projections. PR 2.2.12 owns deployed loss/replacement and cleanup evidence, including the slow-call timeout edit across a signed namespace Restart.

## Active Project Guardrails

The [design lens](../design-lens.md) records none. Repository and platform instructions govern fidelity, authorization, and in-place development changes. Preserve Java rejection diagnostics through the current response and storage paths. Missing-variable diagnostics use authored paths and names.

## Impact and Risk Analysis

- Re-resolving current at dispatch would allow a queued Restart to target the wrong ZIP. Reuse only the accepted intent for target and pack provenance. Reuse the existing settings capture at acceptance and the per-attempt variable read before dispatch.
- A cached generation, missing observation misread as absence, or another JVM can confirm an unexecuted Restart. Gate dispatch on an eligible authenticated session and record an explicit observation before sending. A new session after the probe can invalidate the selected pre-dispatch evidence even when Pod UID and JVM ID match.
- Refresh and persistence may take longer than the caller or hold deadline. Keep the clocks tied to the exchange timestamp and release successors on qualifying observation before durable success completes. A rejected or provably unsent exchange is terminal. One dispatch per acceptance prevents repeating an ambiguous state change.
- Publish and Restart must acquire the same namespace gate before SQL and insert the accepted intent while still holding it. Use the existing first-enqueue timestamp. Keep clients able to poll the original attempt after caller disconnect or 202.

## Implementation Approach

Expose the operation already backed by Postgres and extend the existing publication worker. The operation's receipt selects its preparation and confirmation rules. Persist each Restart's pre-dispatch observation and pass the same value to the process confirmer. Keep clock and SQL transitions shared with Publish. The observer remains the authority for authenticated session identity, and the engine remains the authority for the generation selected by an invocation.

## Phase 1 — Expose Restart and share acceptance

### Changes

- [x] In `platform/internal/cloudbackend/publication_rest.go`, add the Restart path and handler. Reuse `authorizeManager`, Deleting rejection, and the shared receipt and selection mapping from Publish. Reject nonempty input with 400 after access and state checks. Checking one byte handles lengthless and chunked bodies within the existing public deadline. Accept an empty request without requiring a content type. Use an operation-appropriate admission-unavailable message. A historical row remains readable through `publicationRequest`.
- [x] Register the POST in `platform/internal/cloudbackend/backend.go` and in `servingHandler`'s recognized startup paths in `server.go` so unready Restart returns the JSON 503 envelope.
- [x] In `platform/internal/cloudbackend/publication_store.go`, expose `acceptRestart` through `publicationStore`. In `publication.go`, route both shared operations through `submit` and `await`. Select `accept` or `acceptRestart` under the existing namespace gate. Preserve caller cancellation before entry and process ownership of accepted work. Carry the full accepted intent to the same worker. Existing `acceptRestart`, transaction order, origin lookup, version identity, and protection already implement the store contract.
- [x] In `platform/internal/cloudbackend/http_policy.go`, share the 210-second budget for exact POST `publish` and `restart`. Change the priority-300 regex in `platform/deploy/k3s/manifests/ingress.yaml` to match either operation. Update `http_policy_test.go`, `platform/deploy/k3s/installer_test.go`, and the HTTP budget documentation in `platform/deploy/k3s/README.md`. Specific Invoke and generic routing retain their current behavior.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend ./deploy/k3s -run 'Test(RestartREST|PublishREST|HTTPResponseBudgets|Installer)' -count=1` verifies authorization, input shape, startup JSON, receipt mapping and the shared route budget.

### Optional developer checks

None.

## Phase 2 — Dispatch one engine Publish and confirm the replacement generation

### Changes

- [x] In `platform/internal/cloudbackend/publication.go`, share accepted pack reading, exact digest verification, authored inspection and the one value resolution. Publish keeps fresh Validate and its current report plus placement checks. Restart checks missing or blank values against the captured map using `missingVariables` from `validation.go`, reports authored occurrences as 422, then proceeds directly to engine Publish. Artifact errors and invalid variables leave the previously active generation available. Extract the occurrence rendering from `publicationValidationMessage` if needed to share it without attaching a fictitious engine validation report to Restart.
- [x] Once inputs are ready, get the current eligible target. For Restart call the identity-bound `refresh` on that target. Distinguish a successful snapshot with no matching namespace from a failed or unavailable observation. A present row must supply an actual generation, including when its active version differs from the targeted version. Verify the selected session is still current and eligible after the probe and after persisting the existing `publicationDispatch` marker. In `engine_observation.go`, use the private observer session identity on `EngineTarget` for the Restart comparison. The client factory can return the same client in fixtures, so client pointer equality alone cannot prove the same session. The final check also requires the original Pod/JVM identity. A change or failed SQL marker yields terminal 503 and zero engine Publish calls. Preserve the Publish re-selection behavior around Validate.
- [x] Carry the persisted `publicationDispatch` value in `publicationOutcome` in `publication_store.go` and pass it to `hold` and `confirm` in `publication.go`. Update exchange seams and affected tests. Store outcomes use the existing marker and confirmation transaction. Keep a pure shared matcher accepting the operation, namespace, target version, original dispatch evidence and authenticated instance. Bind `RefreshEngine` to the original Pod UID and JVM ID and require that JVM's instance, exact namespace and target version. Restart also requires either the recorded absence or a nonempty generation differing from the recorded original. A missing pre-Restart marker cannot confirm. Reuse this predicate in PR 2.2.9 from durable evidence.
- [x] In `execute`, send both operations' ambiguous replies and acknowledged Restart to the existing `hold` using `exchange.ObservedAt`. Start immediate refresh and durable unconfirmed progress independently. Definitive Publish success uses its existing result path. Known Java rejection preserves status and message. Known unsent yields terminal 503, while post-handoff interruption retains the ordinary lost-reply handling and marker for later recovery. The request timeout, hold expiry, and retry interval keep their existing values.
- [x] Reuse the same-process late confirmation worker and transactional advancement. A matching observation releases an eligible successor even if durable outcome persistence is still blocked. Distinct Restart attempts each keep their own baseline even if a later observation satisfies both. A late match alone performs no engine Publish or corrective dispatch.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run 'Test(PublishQueueDeadline|PublishConfirmation|RestartConfirmation|RestartPublicationQueue|RestartPublicationIntegration|RestartPlacement|PublicationRequestIntegration|RetainedPackLateConfirmationIntegration)' -count=1` proves exact 30/45/60/90-second behavior and the signed native dispatch and outcome rules with disposable Postgres enabled.
- [x] Run the focused concurrency suite with the repository's Windows race prerequisites and `-race`. Check the first queue entry and same-engine reconnect without sleeping through minute-scale durations.

### Optional developer checks

None.

## Phase 3 — Verify signed cutover against pinned Java

### Changes

- [x] Add `TestRestartRealJavaIntegration` to `platform/internal/cloudbackend/restart_java_integration_test.go` using the existing signed owner, Postgres, mTLS engine and invocation helpers. In two private namespaces publish a synthetic variable-bearing echo skill with distinct saved values and stable ZIPs. For the first namespace wait for a fresh admission marker on the existing 33-second slow fixture, save its replacement value and settings, and issue signed Restart. Check unchanged version, changed observed generation, current originating ZIP and history, one extra engine Publish and zero extra Validate. Check a new call, the admitted old call, and a call in the second namespace. Use distinct synthetic values and the existing Java fixture log solely for admission synchronization.
- [x] Emit the slow entry marker in `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/MilestoneExecutorConfiguration.java` immediately before the existing delay. Keep it in the fixture profile. PR 2.2.12 can reuse this marker without changing the executor's timing. Rebuild the pinned reactor's adjacent test classes from current wrapper sources and verify JAR provenance.
- [x] Extend `execution-engine/src/test/java/ai/loomspan/cloud/engine/InvocationCutoverTest.java` with a same-version case using the same archive and a variable-selected child result. Keep its admitted and in-transit barriers and assert original and replacement inputs. Run `PublicationGenerationTest` for the locked worked fixture's provider and executor results, namespace isolation, and rejected preparation.

### Automated verification

- [x] `go -C platform test ./internal/cloudbackend -run '^Test(RestartRealJavaIntegration|PublishRealJavaIntegration|InvokeRealJavaIntegration)$' -count=1 -v -timeout=5m` with the rebuilt pinned Java and disposable PostgreSQL.
- [x] Execute `InvocationCutoverTest` and `PublicationGenerationTest` through the pinned offline Maven reactor. Follow the [PR 2.2.4 handoff](../implementation/PR-2.2.4-select-mission-timeouts.md) and keep the Framework pin unchanged.
- [x] `go -C platform test ./... -count=1` with both fixtures, then `git diff --check` and whitespace checks on the new files.

### Optional developer checks

None. The deployed lifecycle cases are required by PR 2.2.12.

## Test Strategy

Use fake time for exact deadlines and channel barriers for ordering. Use signed REST, real Postgres and an authenticated scripted TLS engine for durable acceptance and dispatch evidence. Use the pinned Java fixture for actual generation and invocation semantics. Record facts separately for original receipt, latest acceptance, durable current, and live observation. Use the tests and evidence table in the companion testing plan to hand exact results to PR 2.2.9 and PR 2.2.12.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Restart 204, older snapshot, 30s response, 45s release or 60s hold expiry | `execute`, `hold`, `awaitConfirmation`, shared matcher | `TestRestartConfirmation` with exact synthetic clock and blocked refresh |
| First-publication prerequisite, edited settings, reject, lost reply and generation guards | Restart REST and `acceptRestart`, validated marker, direct exchange | `TestRestartREST`, `TestRestartPublicationIntegration`, `TestRestartPlacement` |
| Publish then Restart fixes target P while B confirms | Shared `submit`, stored intent and current-advancement SQL | `TestRestartPublicationIntegration/publish_then_restart` with real row state and exact ZIP |
| Restart then Publish, same-version across attempts and late ordering | Shared queue and per-attempt evidence | `TestRestartPublicationQueue`, native mixed operation scenarios |
| In-flight and other namespace values, pack provenance and selectors | Same-version Publish using accepted origin and captured settings | `TestRestartRealJavaIntegration`, `PublicationGenerationTest`, retained history checks |
| Inherited late Publish release, successors succeeding and failing, no corrective exchange | Unchanged Publish exchange classification and shared `confirm`/transaction | Existing `TestPublishConfirmation`, `TestPublicationRequestIntegration`, `TestRetainedPackLateConfirmationIntegration`, and the native routing witness with durable P |
| Multiple predecessors at 90s, eligibility exactly on boundary, late reply starts its own clock | `await`, `publicationRelease`, original `enqueuedAt` | `TestPublishQueueDeadline` and mixed `TestRestartPublicationQueue` |
| Two lost same-version Restart replies and admitted/in-transit cutover | Per-attempt markers, shared matcher and Framework admission | `TestRestartConfirmation` overlapping attempt case and same-version `InvocationCutoverTest` |

## Risks and Rollback/Recovery

Restart uses the existing schema and immutable ZIP references. A stopped worker leaves either an admitted receipt without a marker or a possibly dispatched receipt with the original authenticated identity and generation evidence. PR 2.2.9 consumes these states. Keep the producer and ingress protections aligned when changing the public route. Revert the Cloud and adjacent fixture changes together if the ticket must be rolled back before deployment.

## References

- [Phase 2 publication lifecycle](../phases/go-backend-phase-2-publication-lifecycle.md)
- [Restart wire receipt](../future/phase-2-rest-api.md#publication-and-packs) and [Publish timing](../future/phase-1-rest-api.md#publish-and-request-lookup)
- [Authenticated engine identity](../future/execution-engine-api.md#pod-and-jvm-identity)
- [Startup recovery ticket](../tickets/PR-2.2.9-recover-intended-publications.md) and [deployed lifecycle closeout](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
