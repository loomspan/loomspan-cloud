# PR 2.2.9 Code Review — Cycle 2

## Scope and Repository State

Reviewed the complete PR 2.2.9 change against `aa91c664ee97a591e0aa830805b38eb38553f0df`, including unstaged production code, new migration and recovery files, native and Java fixtures, deployed acceptance runner, and pipeline artifacts. The index was empty on entry. The remaining changes belong to this ticket.

## Findings

### [P1] Reconcile newly observed publication evidence before reserving a restore

- Location `platform/internal/cloudbackend/publication_recovery.go:254`
- Scenario. Startup or Console reconnection first probes the original JVM while a possibly dispatched Publish still appears outstanding. Between that probe and the separate comparison probe, Java applies the candidate and serves its exact version.
- Impact. Treating the newer observation solely as drift allows recovery to replace the newest accepted and confirmable publication with the old durable pack. The original receipt remains unconfirmed and its holds stay open.
- Evidence. `TestPublicationRecoveryReconcilesFreshRestoreObservation` failed with one restore of the previous version and the newest receipt still `unconfirmed`. The ordered recovery contract requires reconciling outstanding work before restoring resulting intent. [Observe live engines](../future/go-backend-roadmap.md#observe-live-engines)
- Fix. Reuse the latest authenticated comparison snapshot as confirmation evidence for outstanding requests on that exact Pod and JVM. Commit the result before the final claim. The existing row-locked recheck discards the superseded selection if the confirmation advances current.

### [P2] Preserve the combined later-failure and JVM-replacement witness

- Location `platform/deploy/k3s/phase1-acceptance/verify.py:931`
- Scenario. The deployed run showed a late success and the latest failed request. Its following replacement happened only after accepting a new Restart, which changed the latest receipt.
- Impact. The deployed test could pass without demonstrating the ticket's combined boundary where the same failed receipt stays latest after restoration of the durable prior version.
- Evidence. The previous `oldHoldNewerFailure` and `originalContainerExit` events asserted different latest IDs around the replacement.
- Fix. Replace Java while the newer failed Publish is still latest. Check both original receipts, the durable current, the authenticated Java snapshot, one restore exchange, and signed Invoke before accepting another operation.

## Findings Resolved in This Context

Applied both changes and re-reviewed the recovery and test paths. The same-process late-confirmation worker still records only its original receipt. A superseded restore is discarded within the recovery pass before engine I/O.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Go restart drops old queue timers while preserving unsettled holds | Startup acceptance cutoff, per-namespace gate, and the durable outstanding predicate | Deployed `afterMarker` and `oldHoldNewerFailure`, plus native process and Restart queue cases | Implemented |
| One automatic Publish per namespace and session, with independent continuation after a lost reply | Recovery pass, exchange disposition, same-target refresh, and version-scoped diagnostic | `TestPublicationRecoveryRestore` covers confirmation and withheld observation, separate namespace, matching reconnect and unchanged receipts and history | Implemented |
| Real crashes around dispatch evidence and while queued preserve original IDs | Startup classification under the application lock and signed durable receipt route | Native process tests and deployed `beforeMarker`, `afterMarker` and `afterApplyWithQueuedSuccessor` | Implemented |
| Matching reconnect keeps the generation, and fresh acceptance or confirmation invalidates stale restore | Final queue and application-row arbitration and reconciliation of the comparison probe | `TestPublicationRecoveryRestore`, `TestPublicationRecoveryRechecksConcurrentAcceptance`, `TestPublicationRecoveryClaimRechecksConcurrentConfirmation`, and the new two-snapshot regression | Implemented |
| Exact JVM exit closes receipt and releases its hold; uncertain replacement preserves it | Stable watch authority, authenticated JVM identity and correlated exact-container finish time, and conditional closure | `TestPodWatchPropagatesExactEngineTermination`, `TestEngineObservationWatchGapLeavesDifferentJVMUnattributed`, native proof and deployed `originalContainerExit` and `missedExit` | Implemented |
| Restore isolates settings and failures, skips Deleting, and allows signed Restart to repair the namespace | Durable origin and effective settings, verified ZIP, private variables and per-namespace diagnostic | `TestPublicationRecoveryRealJava` | Implemented |
| Late A confirmation leaves newer failed B latest and restores durable P on a replacement JVM | Conditional current-pointer transaction and separate recovery pass | Deployed `oldHoldNewerFailure` and `replacementAfterNewerFailure` | Implemented |
| Graceful shutdown returns an addressable receipt when acceptance already committed | Existing Publish and Restart handlers return best known receipt outcome on cancellation | `TestPublicationRESTDuringShutdown` | Implemented |

## Active Project Guardrails

The design lens records no active guardrails. Manager authorization and namespace isolation remain in the established REST handlers and scoped storage queries. The recovery changes use existing scoped variable lookup, preserve authored diagnostics, and add no compatibility paths.

## Open Questions and Assumptions

The installer runs one Go replica with the Recreate strategy. Exact container proof compares authenticated Java observation and kubelet termination time on the engine node. Missing or equal times leave the original hold open.

## Verification Results

- PASS — `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration)' -count=1 -v` with native PostgreSQL and pinned Java on entry.
- FAIL before the fix — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryReconcilesFreshRestoreObservation$' -count=1 -v` reproduced the stale restore.
- PASS — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecovery(ReconcilesFreshRestoreObservation|RechecksConcurrentAcceptance|ClaimRechecksConcurrentConfirmation|Restore)$' -count=3 -v` against disposable PostgreSQL.
- PASS — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationRESTDuringShutdown)' -count=1` with disposable PostgreSQL and pinned Java.
- PASS — `go -C platform test ./... -count=1` with disposable PostgreSQL and pinned Java after the fix.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified all 232 locked inputs.
- PASS — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` from `platform/`. The entry source passed six boundaries and cleaned up. The final source passed seven boundaries including replacement after the newer failure, then cleaned up.
- PASS — Tracked and no-index untracked Git whitespace checks, `gofmt -l` on changed Go files, and Python AST parsing.

## Residual Risks and Optional Developer Checks

Observe exact container termination on a separately designated Longhorn and cert-manager installation. The disposable fixture proves the recovery behavior through its real local API, PostgreSQL, Java, ingress, and process boundaries.

## Disposition

`fixes-applied`. Fresh independent review is required.
