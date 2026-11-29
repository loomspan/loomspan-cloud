# PR 2.2.9 Code Review — Cycle 4

## Scope and Repository State

Reviewed the staged, unstaged, and untracked PR 2.2.9 work against Cloud baseline `aa91c66`. Traced startup, admission, queue dispatch, authenticated observations, database receipt transitions, ZIP protection, the restore lifecycle, and the disposable Java and K3s fixtures. The Framework inputs remain pinned to `f7644166cbd4495f5ff33171f8180bfd2e109424`. The public shape and generation rules come from the [Phase 2 REST contract](../future/phase-2-rest-api.md#publication-and-packs), [original JVM exit rules](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation), and [ordered recovery rules](../future/go-backend-roadmap.md#observe-live-engines).

## Findings

### [P1] Require the Restore comparison snapshot to follow each reconciled dispatch marker

- Location: `platform/internal/cloudbackend/publication_recovery.go:256`.
- Scenario: The recovery probe samples generation G0 for the current version P. Before recovery reads outstanding receipts, a Manager Restart captures generation G1 for P, dispatches, and loses its reply. The new receipt appears in the outstanding query. G0 differs from G1, although the observation predates that Restart.
- Impact: Recovery can mark the later Restart succeeded with no evidence of its replacement generation. The final restore claim checks acceptance order after the receipt update, so the claim protects the restore exchange but cannot undo the false success.
- Evidence: `TestPublicationRecoverySnapshotCannotConfirmLaterRestart` reproduced a durable succeeded receipt from the earlier generation sample.
- Fix: Load eligible durable dispatch markers before taking the comparison snapshot. Reuse the sample for those marked receipts, then keep the existing acceptance-order check before claiming restore.

## Findings Resolved in This Context

Recovery now pairs the comparison probe with the prior durable marker read. The regression verifies that the late Restart retains its original unconfirmed receipt and the older restore selection is discarded. Re-review found no remaining actionable findings.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Restart Go during the old hold or after dispatch marking and allow the next acceptance to dispatch | `startup.go` captures the order cutoff, `publication.go` opens an empty live queue, and `publication_recovery_store.go` distinguishes unmarked and marked rows | `TestPublicationRecoveryProcess` and the deployed `afterMarker` and `oldHoldNewerFailure` cases | Implemented |
| Restore once per session, reconcile a lost reply, and continue on another namespace | `publication_recovery.go` removes settled work from the session pass and requests an authenticated observation after an ambiguous restore | `TestPublicationRecoveryRestore` compares exchange counts, diagnostics, and persisted history | Implemented |
| Classify real interruption before or after the marker, while queued, and after Java applies | `classifyInterrupted` closes prior unmarked receipts with status 503 and the public by-ID handler preserves the original receipt shape | `TestPublicationRecoveryProcess` and the deployed `beforeMarker`, `afterMarker`, and `afterApplyWithQueuedSuccessor` cases | Implemented |
| Keep a matching generation through saved edits, recheck Manager acceptance and late confirmation, and preserve newest-acceptance ordering | `publication_recovery.go` compares the fresh observation and checks durable intent and order under the application lock before reserving | `TestPublicationRecoveryRechecksConcurrentAcceptance`, `TestPublicationRecoveryClaimRechecksConcurrentConfirmation`, `TestPublicationRecoveryReconcilesFreshRestoreObservation`, and the new later-Restart regression | Implemented |
| Require exact exit evidence and preserve an uncertain original across replacement | `engine_observation.go` scopes exit evidence by watched Pod and authenticated JVM or exact container observations. `closeExitedPublication` applies the durable closure and shares the protection predicate | Pod and watcher tests, native restore tests, and the deployed `originalContainerExit` and `missedExit` cases | Implemented |
| Restore isolated settings and values, skip Deleting, and allow Manager repair | Recovery resolves destination settings and values from the durable current ZIP and excludes Deleting applications | `TestPublicationRecoveryRealJava` checks two JVMs, distinct namespace settings, one failed restore, and repair by Restart | Implemented |
| Confirm late A without a corrective Publish, then restore durable P on JVM replacement while newer B remains failed and latest | `publication.go` records live confirmations without creating recovery passes. The replacement session uses the durable current origin | Mixed operation tests and deployed `oldHoldNewerFailure` and `replacementAfterNewerFailure` | Implemented |

## Active Project Guardrails

- The design lens has no active entries. Recovery uses existing Manager authorization, destination-scoped variable reads and original Java rejection diagnostics. The fixture operates only against its own local disposable K3s node and uses a test-scoped Java filter.

## Open Questions and Assumptions

- Kubernetes container completion and the authenticated Java observation share the engine node clock under the current deployment contract. Missing or equal times supply insufficient proof and retain the request hold.

## Verification Results

- FAIL before the fix — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoverySnapshotCannotConfirmLaterRestart$' -count=1 -v` — the old snapshot marked a later Restart succeeded.
- PASS — `go -C platform test ./internal/cloudbackend -run 'TestPublicationRecovery(SnapshotCannotConfirmLaterRestart|ReconcilesFreshRestoreObservation|RechecksConcurrentAcceptance|ClaimRechecksConcurrentConfirmation)$' -count=3 -v` — native PostgreSQL reproduced all four orderings on each repetition and the corrected behavior passed.
- PASS on entry — `go -C platform test ./... -count=1` with disposable PostgreSQL and pinned Java.
- PASS on entry — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationRESTDuringShutdown)' -count=1`.
- PASS on the fixed source — `go -C platform test ./... -count=1` and `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationRESTDuringShutdown)' -count=1` with disposable PostgreSQL and pinned Java.
- PASS on entry — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` from `platform/`. Fixture `loomspan-phase1-71154cf6d55f` reported all seven recovery boundaries and cleaned up.
- PASS on the fixed source — the same deployed command reported all seven boundaries and cleaned up fixture `loomspan-phase1-b6e107cf0253`. The before-marker, after-marker, queued successor, later failure, replacement after later failure, exact container exit, and missed exit witnesses all completed.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — all 232 inputs match the pin.
- PASS — `git diff --check aa91c66`, `git diff --no-index --check -- /dev/null <path>` for each new ticket file, `gofmt -l` over affected Go files, and `python -I -c "import ast,pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"`.

## Residual Risks and Optional Developer Checks

- A designated Longhorn and cert-manager installation could observe the exact-container termination path. The disposable fixture supplies the required local deployed recovery evidence.

## Disposition

- `fixes-applied`. A fresh Step 5 context reviews the updated ordering and final evidence.
