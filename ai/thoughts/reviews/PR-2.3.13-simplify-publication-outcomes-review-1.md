# PR 2.3.13 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree on `main` against its merge base with `origin/main`, `b50518731e856d0a8c33b393130b4d2577e2eb42`. The stage was empty. The review covered the tracked Go execution, store, watcher, tests and deployment fixture changes, the browser status test, and the untracked migration and pipeline artifacts. The pre-existing ticket and four roadmap and phase edits define the approved behavior. The review preserved them.

Traced REST and MCP authorization and admission through the shared operation, the single authenticated Java exchange, the PostgreSQL outcome transaction, and the status reads consumed by the browser. Also traced startup order, pending receipt classification, the Kubernetes watch, catalog session and generation checks, and restore coordination. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Publication attempts](../future/go-backend-roadmap.md#publication-attempts) · [Restart](../future/go-backend-roadmap.md#restarting-an-application)

## Findings

No actionable findings.

The dispatch write affects one pending, previously unmarked receipt, and the live target check runs after the write. A blocked or denied write cannot result in an engine call. A crash after the write deliberately leaves the outcome unknown even if no bytes were sent. The forward migration preserves every legacy row with a recorded pod as marked and replaces the terminal-status check in the same migration. Recovery updates only pending receipts. [Execution](../../../platform/internal/cloudbackend/publication.go#L153) · [Dispatch write](../../../platform/internal/cloudbackend/publication_store.go#L393) · [Migration](../../../platform/internal/cloudbackend/migrations/00013_publication_dispatch_marker.sql) · [Startup classification](../../../platform/internal/cloudbackend/publication_recovery_store.go#L37)

Execution maps the authenticated status to one final outcome and retries only its durable write. A successful Publish advances the current pointer in the same transaction. Restart uses the admitted publication's saved ZIP and version, and the acknowledgement timestamp reaches the receipt without consulting the asynchronous serving refresh. Access checks and the per-application slot remain on the shared path. [Shared operations](../../../platform/internal/cloudbackend/application_operations.go#L95) · [Execution](../../../platform/internal/cloudbackend/publication.go#L169) · [Outcome transaction](../../../platform/internal/cloudbackend/publication_store.go#L411)

The pod watcher still revokes a worker for current container termination or replacement, and the observer continues to verify authenticated JVM identity. Catalog reads retain the session, watch epoch and generation checks. Restore still selects the last confirmed Publish, reserves against live Manager work, and checks Console for the version it restored. The deletion contract requires separately authenticated drain or confirmed process termination. The existing lifecycle checks and Active-only restore selection remain in place. [Engine observation](../../../platform/internal/cloudbackend/engine_observation.go#L293) · [Catalog checks](../../../platform/internal/cloudbackend/engine_catalog.go) · [Restore reservation](../../../platform/internal/cloudbackend/publication_recovery.go#L247) · [Deletion contract](../future/go-backend-roadmap.md#application-permissions)

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Startup resolves interrupted receipts using the marker, including before any bytes | `classifyInterrupted`, called during runtime initialization | `TestPublicationDispatchPersistence` kills a subprocess at both write boundaries without an engine exchange. `TestPublicationRecoveryProcess` checks actual startup, and `TestPublicationRecoveryRestoresCurrentAfterLostReply` checks that observing B does not revise B's receipt or change the restore source from A. | Implemented |
| Keep one durable marker and retain live eligibility, catalog, restore and lifecycle protections | Migration 13, `recordDispatch`, `engineObserver.updatePods`, catalog checks and Active-only restore selection | Migration inventory and historical upgrade, independent SQL witness on engine request arrival, denied marker and row-lock races, current-container termination, catalog and Java-backed restore tests | Implemented |
| Execution decides once and publishes the new version atomically | `dispatchPublish`, `persist` and `postgresPublicationStore.record` | Authenticated wire disposition and Manager outcome tests cover acknowledgement, rejection, known-unsent and ambiguity. Persistence retry preserves the decision and an injected current-pointer failure rolls back both writes. | Implemented |
| Same-version Restart commits success on 204, independent of Console | `acceptRestart`, single acknowledgement branch and independent serving refresh | Unchanged-generation and Ready=False fixtures, acknowledged outcome held during real Console session cancellation, exact saved input checks, lost reply, and pinned Java cutover | Implemented |
| REST, MCP and browser agree, and shared operation behavior is preserved | `RuntimeState`, shared receipt reads and `ApplicationStatus` | REST and MCP result parity under unavailable serving, browser success with unavailable serving, shared busy admission, staged and reviewed pack regressions | Implemented |

The acceptance script queries the marker and uses separate current Kubernetes and authenticated Console observations for its replacement assertions. The browser continues to use the shared REST status. Browser management controls follow the administration milestone. [Engine integration](../future/execution-engine-api.md#integration-contracts) · [Phase 3 interface delivery](../future/phase-3-api.md#packs-publication-and-settings)

## Active Project Guardrails

The design lens has no active project-specific guardrails. The code uses the new schema directly after migration. An explicit legacy-schema test constructs predecessor data and verifies the upgrade. The rejection diagnostic flows from the existing authenticated wire result to the receipt without transformation. No changes crossed the Manager authorization or engine transport trust boundary. [Design lens](../design-lens.md) · [Platform agent notes](../../../platform/AGENTS.md)

## Open Questions and Assumptions

None.

## Verification Results

Independent tests used a new disposable PostgreSQL 17 container on an ephemeral loopback port with the pinned Java JAR. The Go engine and Console fixtures used loopback only. Commands are shown relative to `platform`, `platform/web` for npm, or the repository root for the file checks.

- PASS — `go test ./internal/applicationclient ./internal/cloudbackend -run 'Test(EnginePublishWire|Publication|PublishPlacement|Restart|PostgresMigrationIntegration|CloudMCP.*(Publication|Publish)|ApplicationLifecycleStatusIntegration|Engine(Dispatch|Observation|Catalog)|PodWatch)' -count=1 -v`. The required PostgreSQL cases ran, as did `TestPublicationRecoveryRealJava` and `TestRestartRealJavaIntegration`.
- PASS — `npm test`. All 642 tests across 52 files passed.
- PASS — `npm run typecheck`.
- PASS — `python -c "from pathlib import Path; import ast; ast.parse(Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"`.
- PASS — `git diff --check`.
- FAIL — `go test ./... -count=1` in the working checkout with the same PostgreSQL and Java settings. All packages except `internal/buildtool` passed, including the complete Cloud backend suite. `TestPackageModeRejectsVersionMismatchBeforeBuilding` stopped at a pre-existing extra `.framework-inputs/target` directory before reaching its version assertion.

## Residual Risks and Optional Developer Checks

- The working checkout's Framework input directory affects the aggregate buildtool command. Independent PostgreSQL and pinned Java runs establish the required publication lifecycle behavior.
- The configured disposable K3s acceptance profile remains an optional check of the assembled deployment. The updated Python fixture passed syntax validation in this review. [Acceptance prerequisites](../../../platform/deploy/k3s/phase1-acceptance/README.md#prerequisites)

## Disposition

`clean`. Every ticket criterion has executable evidence. This review made no implementation changes.
