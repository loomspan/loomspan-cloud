# Publication Outcomes Implementation Plan

## Overview

- [Ticket](../tickets/PR-2.3.13-simplify-publication-outcomes.md) and [research](../research/PR-2.3.13-simplify-publication-outcomes.md)
- The developer selected the Full 5-Step Pipeline. The ticket and four modified roadmap and phase documents were already present at the start. Their changes describe the new behavior and should be preserved.
- Manager Publish and Restart resolve once from the authenticated Java exchange. Startup resolves interrupted pending attempts from one durable marker. A successful Restart keeps the current version and does not depend on observing a new generation.

## Current State

`publicationOperations` in `platform/internal/cloudbackend/publication.go` owns synchronous execution under backend lifetime. `dispatchPublish` returns both a partially translated outcome and a client wire result. `runAttempt` interprets the wire result again and polls Console after a Restart acknowledgement. Before dispatch, `recordDispatch` persists identities and an earlier generation observation, then the caller checks placement again. `postgresPublicationStore.record` already consumes the Cloud outcome and commits new Publish success and the current pointer together. `classifyInterrupted` in `publication_recovery_store.go` distinguishes pending attempts by their recorded pod UID. The observer keeps historical termination, pod and JVM maps whose exit predicate has only test callers in this checkout.

## Desired End State

An accepted receipt begins with `dispatch_possible=false`. Execution commits the marker before the outbound Publish exchange and normally rechecks live eligibility after the database write. Startup resolves an unmarked pending attempt to 503 `failed` with “Interrupted before dispatch” and a marked one to terminal `outcome_unknown`. Any definitive outcome that execution commits is final, including a known failure after a marker was written. Automatic restore can still publish the previous confirmed version on a new engine and independently verify what is serving. [Publication attempts](../future/go-backend-roadmap.md#publication-attempts)

Restart republishes the original ZIP and target version with saved variables and effective settings. Its authenticated 204 supplies the receipt confirmation time. Shared status can show that successful receipt with serving temporarily unavailable. REST and MCP already delegate publication mutations to `RuntimeState`. The browser reads the same status through REST, and administration controls follow their existing milestone. [Restart](../future/go-backend-roadmap.md#restarting-an-application) · [Engine integration](../future/execution-engine-api.md#integration-contracts) · [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Packs, publication and settings interfaces](../future/phase-3-api.md#packs-publication-and-settings)

## Scope

### In scope

- Migrate existing publication receipts, update dispatch and startup classification, simplify execution and revise affected tests and acceptance evidence.
- Remove historical observation state used solely for old receipt reconciliation. Keep current pod, container and authenticated session checks, independent serving refresh, catalog identity and restore observation.

### Out of scope

- Java client or engine wire changes, a new browser mutation surface, deletion implementation, and deployment changes. Existing application lifecycle admission and restore gating still enforce Active status. The deletion contract retains its authenticated drain and confirmed Kubernetes termination requirements. [Application permissions and deletion](../future/go-backend-roadmap.md#application-permissions) · [Namespace drain observation](../future/execution-engine-api.md#namespace-drain-observation)

## Active Project Guardrails

None recorded in the design lens. The repository and `platform/AGENTS.md` also govern implementation, including internal cutover without dual runtime readers and exact rejection diagnostic fidelity.

## Impact and Risk Analysis

- Old pending rows with pod evidence already carry the precise distinction needed for startup. Preserve that distinction through migration before dropping columns. Existing completed receipts, confirmation times, request IDs, current and staged pointers, and ZIP associations remain durable.
- Writing the marker can block while the selected engine shuts down or changes. Keep the final live target selection and comparison so the marker cannot cause a call to a denied or different engine. A marker followed by a known-unsent terminal failure is permitted. A crash before committing that failure intentionally leaves an unknown receipt.
- Keep the detached request lifetime, single active slot, and existing transaction and retry paths. Retrying a write cannot cause another exchange or reinterpret its response. A genuine backend shutdown before the terminal commit leaves the pending receipt for startup.
- Removing the only synchronous Restart observation must preserve timely serving snapshot updates, especially when an eligible Ready=False engine initially has no namespace. An independent best-effort refresh can observe serving after acknowledgement without holding the operation open or determining the receipt.

## Implementation Approach

`dispatchPublish` owns validation, the live target, the dispatch marker, and the one result translation. `runAttempt` passes one `publicationOutcome` to `persist`. That value contains status, failure details and confirmation time only. The successful path can schedule the existing best-effort serving refresh with live identity under the worker lifecycle, shared with Publish. Its result cannot participate in completion. Use the current PostgreSQL outcome transaction and add a forward migration for the receipt change. This maps persisted data before removing columns and leaves old migrations usable for their actual historical schema tests. No compatibility readers are needed. The contracts settle the product behavior.

## Phase 1 — Make 204 sufficient for the durable outcome

### Changes

- [x] Start with the deterministic acknowledged-Restart regression in `platform/internal/cloudbackend/restart_test.go` or `restart_integration_test.go` described in the testing plan.
- [x] In `platform/internal/cloudbackend/publication.go`, reduce the `exchange` test seam and `dispatchPublish` return to `publicationOutcome`. Get one outcome for missing pack, invalid pack, variable or validation failures, placement denial or marker write failure. Preserve pre-exchange error messages and keep Publish's second placement selection after validation.
- [x] Remove `publicationConfirmationWait`, `confirmRestart`, `matchesRestartObservation` and the pre-Restart `refresh` and generation calculation. Restart still checks saved required variables and uses the accepted current ZIP and effective settings. Keep post-marker eligibility and the existing identity/container comparison, including Restart refusing a changed authenticated session if it changed while the marker was committed.
- [x] Translate `PublishAcknowledged` to success with `ObservedAt`, `PublishRejected` to exact status and diagnostic, `PublishUnsent` to the existing 503 diagnostic, and `PublishAmbiguous` to terminal unknown with `publicationReplyLostMessage`. Use one switch and one Cloud outcome. Preserve independent best-effort serving refresh for acknowledged work using the live target identity, with no wait, loop, or generation predicate at the Manager boundary. Leave the `applicationclient` implementation intact.
- [x] In `platform/internal/cloudbackend/publication_store.go`, remove `publicationOutcome.dispatch` as well as `publicationDispatch` when its marker and observer consumers are replaced. Keep the record transaction and its current-pointer update for successful new Publish only. Adapt affected memory journal and exchange doubles in `publication_test.go` and `publication_rest_test.go`. Replace the obsolete Restart generation timing tests with acknowledgement and persistence coverage.

### Automated verification

- [x] From `platform`, `go test ./internal/applicationclient ./internal/cloudbackend -run 'Publication|PublishPlacement|Restart' -count=1` after the coordinated schema and doubles update. Require the no-observation success regression, exact rejection and known-unsent diagnostic, lost reply, and one exchange across persistence retry.

## Phase 2 — Backfill the marker and remove historical evidence

### Changes

- [x] Add `platform/internal/cloudbackend/migrations/00013_publication_dispatch_marker.sql`. Add `dispatch_possible boolean NOT NULL DEFAULT false`, backfill it on all old rows with non-null `pod_uid`, replace `cloud_publication_requests_dispatch_check` so succeeded and unknown rows require the marker, and drop `pod_uid`, `instance_id`, `engine_container_id`, `engine_container_observed_at`, `pre_restart_generation_id` and `pre_restart_namespace_absent`. PostgreSQL drops table checks involving dropped columns. Preserve all other status, failure, confirmation and relational constraints. Leave migrations 4, 5, 8 and 12 in place.
- [x] In `platform/internal/cloudbackend/publication_store.go`, reduce `publicationStore.recordDispatch` and the PostgreSQL implementation to `(ctx, intent)`. Set `dispatch_possible=true` for exactly one pending and unmarked receipt. Keep the bound timeout, the one-row result requirement, and the pre-send failure if the write errors. In `publication_recovery_store.go`, use `dispatch_possible` in all startup classification cases and keep terminal log behavior.
- [x] In `engine_observation.go` and `pod_watch.go`, remove `provesExit`, the historical terminated-container and JVM maps, `recordTermination`, `recordInstance`, historical previous-state payload and the extra deleted-pod callback data once unused. Keep `DELETED` handling of current pod selection, current container termination and live container replacement behavior, `EngineIdentity`, Console connection eligibility, `bindContainer`'s live association, current snapshot identity checks and restore/catalog behavior. Remove `EngineTarget.observedAt` if unused after receipt cleanup. Update watch/observation test helpers wherever the callback changes. Replace historical exit assertions with checks for current termination, watch gaps, disconnection and replacement publication eligibility where necessary.
- [x] Convert current-schema seeds and SQL assertions in `publication_dispatch_integration_test.go`, `publication_recovery_integration_test.go`, `publication_integration_test.go`, `restart_integration_test.go`, `promotion_integration_test.go` and affected helper callers. Keep former-column inputs only in migration tests explicitly constructing older schemas. In `database_integration_test.go`, update the embedded migration inventory. Verify both pending marker states and the original current pointer after upgrading deployed data.
- [x] In `platform/deploy/k3s/phase1-acceptance/verify.py`, query and assert `dispatch_possible` for both crash gating and durable Publish evidence. Keep real live Java observations and Kubernetes replacement checks for their lifecycle assertions. If the structured output still reports a JVM ID, derive it from the authenticated live snapshot. Remove receipt-based identity comparisons. Update any fixture documentation that references removed receipt evidence.

### Automated verification

- [x] From `platform`, run the PostgreSQL-backed focused command in the testing plan. It must exercise the deployed schema upgrade, the subprocess before/after marker crash, the held-marker placement race, the failed marker write, both wire operations and the receipt/current rollback and retry path.
- [x] Run `git diff --check` and the acceptance script syntax check from the testing plan. Inspect production SQL and acceptance fixtures for old column names outside the historical migrations and deliberate legacy-schema test input.

## Phase 3 — Verify shared status and adjacent lifecycle behavior

### Changes

- [x] In `restart_integration_test.go`, assert marker and exact target version with a fixture whose generation does not change before 204. Exercise acknowledgement then Console unavailability before durable receipt response, using an outcome write or observer seam to establish deterministic ordering. Confirm the same saved receipt through REST status alongside temporarily unavailable serving. Keep the shared prerequisites, no-extra-validation and same-version saved input checks.
- [x] In `mcp_pack_tools_integration_test.go`, confirm same-version Restart independently of a generation update and compare `get_application_status`, `get_latest_operation`, and by-ID MCP results with browser-facing REST data under offline serving. Retain the shared busy regression. In `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx`, extend the existing status rendering test with successful Restart plus unavailable serving. Use the existing UI and API fields.
- [x] Keep the Java-backed same-version cutover and setting/in-flight invocation behavior in `restart_java_integration_test.go`. If the Go-side view now catches up asynchronously, tests can await genuine serving state where they previously depended on a synchronous observation for that purpose.

### Automated verification

- [x] Run the focused UI test from `platform/web`, then the broad Go suite with the configured disposable PostgreSQL fixture from `platform`. Every Go package passed across the main checkout run and isolated build-tool rerun. The aggregate verifier remains environment-limited as recorded in the testing plan.

### Optional developer checks

- The explicitly configured disposable K3s acceptance run can observe Go process interruption and actual Java lifecycle end to end with the pinned JAR and cached fixture images. That run has its own environment prerequisites. Browser mutation controls are governed by the administration milestone.

## Test Strategy

Use synthetic authenticated engine responses for exact dispositions, instrumented PostgreSQL for migration and crash behavior, and existing REST/MCP and browser tests for shared read consistency. Keep genuine Java cutover and K3s durability coverage for configured local environments. See the [testing plan](PR-2.3.13-simplify-publication-outcomes-testing.md) for commands and evidence gates.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Startup terminalizes interrupted attempts solely by marker | `classifyInterrupted` and its startup gate | Subprocess crash before/after write, startup fixture, and late B observation while restore preserves A |
| Durable marker only with live safeguards | Forward migration, `recordDispatch`, clean current-schema fixtures, live checks in `engine_observation.go` and `pod_watch.go` | Migration backfill, database witness before bytes, target change while row locked, watch/restore/catalog suites |
| Execution interprets one outcome and current Publish commits atomically | Single client disposition switch and `postgresPublicationStore.record` | Known-unsent, rejection, ambiguity and acknowledgement cases, persistence retry, injected rollback of current update |
| Same-version Restart succeeds on 204 without requiring a new observation | Shared acknowledgement outcome and independent serving refresh | No-generation-change red/green, disconnect before result, saved inputs, loss stays unknown, existing Java cutover test |
| REST, MCP and browser agree while serving is independent | Shared `RuntimeState` and unchanged status fields | REST and MCP status comparisons, browser rendering, busy and staging regressions |

## Risks and Rollback/Recovery

Run the usual forward Goose migration before serving traffic and let startup classify pending rows. Old binaries depend on columns removed by version 13 and must run against the matching pre-upgrade schema if rollback is necessary. A database backup made before deployment provides that recovery path. Receipt-derived historical identities cannot be reconstructed from one boolean. No destructive recovery step is part of routine verification.

## References

- [Ticket](../tickets/PR-2.3.13-simplify-publication-outcomes.md) · [Research](../research/PR-2.3.13-simplify-publication-outcomes.md) · [Testing plan](PR-2.3.13-simplify-publication-outcomes-testing.md)
- [Publication execution](../../../platform/internal/cloudbackend/publication.go) · [Receipt store](../../../platform/internal/cloudbackend/publication_store.go) · [Startup classification](../../../platform/internal/cloudbackend/publication_recovery_store.go)
- [Live dispatch eligibility](../future/go-backend-roadmap.md#dispatch-eligibility-for-validate-and-publish) · [Application status](../future/go-backend-roadmap.md#application-status) · [Catalog identity](../future/go-backend-roadmap.md#namespace-skill-catalog)
