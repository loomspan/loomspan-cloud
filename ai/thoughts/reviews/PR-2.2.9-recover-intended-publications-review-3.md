# PR 2.2.9 Code Review — Cycle 3

## Scope and Repository State

Compared the current worktree with clean Cloud baseline `aa91c66`. The index was empty. Scope includes the tracked recovery, observation, queue, shutdown and deployed fixture changes, and the untracked migration, recovery implementation, tests, test-only Java filter and pipeline artifacts. The engine wrapper used in this review is pinned to Framework `f7644166cbd4495f5ff33171f8180bfd2e109424`. No external deployment was used.

## Findings

### [P1] Reconcile marked pending receipts after the live hold

- Location: [Outstanding request query](../../../platform/internal/cloudbackend/publication_recovery_store.go#L60) and [receipt reconciliation](../../../platform/internal/cloudbackend/publication_recovery.go#L137).
- Scenario: A lost engine reply starts an in-memory hold and an asynchronous write of `unconfirmed`. The hold can expire while that SQL write is delayed. The live queue then releases the marked request, whose durable status can still be `pending`. A new Console session can encounter its applied generation at that boundary.
- Impact: Reconnect ignored the marked pending request and could send a restore for the prior current version over the newly observed generation without confirming the original request.
- Evidence: The native PostgreSQL regression left the candidate marked pending without a live queue entry. Authenticated observation showed the candidate. The original receipt stayed `pending` and the engine received one prior-version restore.
- Fix: Query outstanding rows with durable dispatch markers. Leave a pending row under its live queue worker until that entry leaves because its marker can precede the actual send. Reconcile a released row directly against original-JVM evidence. Exact exit closes it atomically as historical `unconfirmed`.

## Findings Resolved in This Context

The marked pending, ordinary unconfirmed and marked pending with proven exit cases passed three repetitions. The test also proves that recovery preserves the pending state while the original dispatch remains in the live queue. A fresh review is required because this context changed production code and test coverage.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Reconcile before new dispatch after Go restart, preserve original ID, timer ownership and ZIP hold | Startup cutoff and queue gate in `startup.go`, `publication.go` and `publication_recovery.go` | Native process/marker tests and deployed before-marker, after-marker and old-hold cases | Implemented |
| Close queued work with the exact failed by-ID response | `classifyInterrupted` stores status 503 and diagnostic on the original row | `TestPublicationRecoveryProcess` and deployed queued successor | Implemented |
| Confirm or diagnose one direct restore per session and continue other namespaces | `restore`, `claim`, and version-scoped diagnostic in `publication_recovery.go` | `TestPublicationRecoveryRestore` proves matching and withheld snapshots, reconnect and unchanged history | Implemented |
| Recheck intent around Manager admission and late confirmation | Fresh comparison reconciliation and final PostgreSQL application-row reservation | Native concurrent acceptance, claim, and marked pending comparison cases | Implemented |
| Trust only exact original exit and keep uncertain protections | Pod watch epoch, authenticated JVM and timed container evidence, and durable exit guard | Watch gap/overlap regressions and deployed same-Pod exit and missed-exit cases | Implemented |
| Isolate restoration and repair across namespaces and skip Deleting | Recovery namespace selection and destination-specific variables and settings | `TestPublicationRecoveryRealJava` against pinned Java | Implemented |
| Keep receipt success, latest acceptance, current and actual routing distinct | Existing acceptance-order update and recovery per Console session | Deployed later success and newer failure cases, with signed Invoke after replacement | Implemented |

## Active Project Guardrails

None recorded in the design lens. The repository boundaries hold. Fault controls remain in compiled test classes and the disposable fixture. Only authenticated observation influences confirmation and ordinary Manager authorization continues to guard REST.

## Open Questions and Assumptions

The duration between a committed marker and engine send remains uncertain after process exit. The review relies on the live queue while that process still owns the dispatch. Exact container proof uses the authenticated engine clock on the same node as kubelet. Missing or equal timestamps leave the original receipt open.

## Verification Results

- FAIL before the fix — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryReconcilesFreshRestoreObservation$/pending$' -count=1 -v` reproduced a stale restore while the marked receipt stayed pending.
- PASS — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryReconcilesFreshRestoreObservation$' -count=3` with disposable PostgreSQL, after the fix.
- PASS on entry — `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration)' -count=1`.
- PASS after the fix — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationRESTDuringShutdown)' -count=1` with disposable PostgreSQL and pinned Java.
- PASS after the fix — `go -C platform test ./... -count=1` with disposable PostgreSQL and pinned Java.
- PASS on entry and after the fix — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` from `platform/`. Both isolated K3s runs passed all seven boundaries and cleaned up. The final-source fixture was `loomspan-phase1-9eeb7cebccf7`.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` checked all 232 files. Tracked and new-file whitespace, Go formatting and Python syntax checks passed.

## Residual Risks and Optional Developer Checks

Exact kubelet termination on a designated Longhorn and cert-manager installation remains an optional environment observation. Phase 2 closeout owns the integrated lifecycle walkthrough.

## Disposition

`fixes-applied`. Launch a new independent review before committing.
