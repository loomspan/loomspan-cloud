# PR 2.2.9 — Recover intended publications — Independent review 1

## Scope and Repository State

Reviewed the Cloud diff against `aa91c664ee97a591e0aa830805b38eb38553f0df`. Scope includes the unstaged Go, SQL, Kubernetes, Python, Java fixture and documentation changes, plus the untracked recovery sources, tests and handoff artifacts. The index had no staged changes. The Framework lock remains at `f7644166cbd4495f5ff33171f8180bfd2e109424`. No production environment or remote repository was accessed.

## Findings

### [P1] Protect the final restore reservation from a concurrent confirmation

At `platform/internal/cloudbackend/publication_recovery.go:348`, the final check originally used only the namespace admission gate. A late confirmation can advance durable current under the PostgreSQL application row lock after its attempt has left the queue. The old final check could read the preceding value while that transaction held the application lock, then settle or send the superseded selection. The native regression reproduced recovery settling the old selection before the confirmation transaction committed.

The final check now locks the same application row for the durable pointer and acceptance order read and queue reservation. It releases both the row lock and admission gate before contacting Java. The regression waits on the confirmation lock, then confirms that the changed origin invalidates the old selection.

### [P1] Require evidence that a stopped container was the original JVM's container

At `platform/internal/cloudbackend/engine_observation.go:98`, matching an ID from stale Kubernetes Running status was insufficient. A new Go process can start during a same-Pod container replacement, learn the previous container ID, and authenticate the replacement JVM before the status update arrives. The old container's subsequent termination report could incorrectly close a receipt issued to the new JVM and release its holds.

The durable marker now records the authenticated snapshot timestamp with the container ID. For termination to prove exit, the engine's authenticated sample must precede that container's reported finish time. These timestamps originate on the engine's node. Equal or missing times preserve the holds. The Pod watch regression checks an earlier valid observation, a later replacement observation, the ambiguous equal-time case, missing observation time and unrelated IDs. [Original JVM exit rules](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation)

### [P1] Bind new JVM observations to an uninterrupted synchronized Pod watch

At `platform/internal/cloudbackend/engine_observation.go:226`, the observer originally recorded any authenticated different JVM under the old Pod UID during an explicit watch gap. Connection to a reused Pod IP can reach a replacement Pod while the retained worker still identifies the original. A blocked-probe regression reproduced a false original exit across watch loss and relist.

New session bindings and changed-JVM exit evidence now require an unchanged, synchronized view of the sole discovered Pod. The regression covers both watch loss and a watched Pod overlap with the same address. A known original JVM can still confirm its own receipt. Background reconnection reauthenticates after watch recovery, and Pod UID changes still retire the old worker. [Pod and JVM identity](../future/execution-engine-api.md#pod-and-jvm-identity)

### [P2] Wait for authenticated engine validation in the deployed fixture

At `platform/deploy/k3s/phase1-acceptance/verify.py:721`, a disposable run reached Kubernetes workload readiness before Go had an eligible authenticated Java snapshot. Stage accepted the ZIP with unavailable validation. The fixture immediately attempted a Manager Publish and failed setup with 503, before any recovery boundary ran. The fixture now waits for completed validation of the exact original Stage bytes before starting Publish.

## Findings Resolved in This Context

All four findings were fixed in this cycle. The fixes preserve the scoped HTTP contracts and reuse the existing authenticated snapshot timestamp.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Executable evidence | Result |
| --- | --- | --- | --- |
| Close unsent receipts after Go exits and omit prior-process hold timers | `publication_recovery_store.go:35`, `publication_recovery.go:70`, and the live queue gate | Process-child marker coverage, signed by-ID checks, deployed before-marker, queued successor, after-marker and old-hold witnesses | Implemented |
| Confirm the original operation on its own JVM and preserve original IDs and holds on uncertainty | `publication.go:534`, `publication_recovery.go:95` and guarded receipt transitions | Native recovery and focused race checks, signed receipts and deployed loss-before-confirmation cases | Implemented |
| Close on original JVM exit and preserve holds when Go missed the evidence | `engine_observation.go:98`, `engine_observation.go:226`, `publication_recovery_store.go:87`, `publication_store.go:281` | Watch timing and UID regressions, durable closure and digest checks, deployed exact original exit and missed-exit witnesses | Implemented |
| Restore the durable current ZIP once per pass and handle lost restore replies | `publication_recovery.go:209` and `publication_recovery.go:300` | Native dropped response with matching and unavailable snapshots, exact exchange counts and diagnostic lifecycle | Implemented |
| Preserve existing generation settings on matching reconnect and recheck intent after newer work | `publication_recovery.go:209` and `publication_recovery.go:348` | Native reconnect, signed acceptance during a held probe, confirmation during final claim, and deployed later success and later rejection | Implemented |
| Recover namespaces independently, honor Deleting and allow repair through Restart | `publication_recovery_store.go:14` and `publication_recovery.go:279` | Real Java test with two destination settings, one failed restore, successful invocation on the other, repaired same-version Restart, and a skipped Deleting application | Implemented |
| Keep old confirmation separate from correction and leave history stable during automatic restore | `publication.go:553`, `publication_recovery.go:300` and the acceptance-ordered confirmation transaction | Native retained history, last confirmation and latest receipt checks, deployed older late confirmation with newer success or failure and later restored invocation | Implemented |
| Graceful stop returns the accepted receipt when available | `publication.go:114` and `publication_rest.go:90` | Signed Restart and Publish shutdown tests | Implemented |

## Active Project Guardrails

No active design-lens guardrails are recorded. Recovery uses the existing authenticated engine and Manager boundaries, resolves destination variable values only for the protected ZIP, and preserves Java diagnostics at the existing boundary. Review records contain fixture receipt and build identifiers, with no credential material.

## Open Questions and Assumptions

The deployed JVM and kubelet report engine-node wall time. Missing or equal termination and observation timestamps leave closure dependent on separate valid evidence. No product decision remains.

## Verification Results

- FAIL before fix — `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryClaimRechecksConcurrentConfirmation$' -count=1` — the restore settled while confirmation owned the application lock.
- FAIL before fix — `go -C platform test ./internal/cloudbackend -run '^TestEngineObservationWatchGapLeavesDifferentJVMUnattributed$' -count=1` — a different JVM was treated as the original Pod's replacement across watch loss.
- PASS — `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration|PublicationShutdown)' -count=1` — independent initial native review.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestEngineObservationWatchGapLeavesDifferentJVMUnattributed|TestEngineDispatchPausesDuringWatchLoss|TestEngineObservationReconnectAndRefresh|TestPublicationRecoveryClaimRechecksConcurrentConfirmation|TestPodWatchPropagatesExactEngineTermination)$' -count=3` — repeated ordering, identity and timing checks.
- PASS — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|EngineDispatch|Restart|PublicationRESTDuringShutdown)' -count=1` — final focused race run with the disposable PostgreSQL fixture.
- PASS — `go -C platform test ./... -count=1` — final full Go suite with disposable PostgreSQL and pinned real Java.
- FAIL on an intermediate run — `pwsh -NoProfile -File platform/deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` — fixture `loomspan-phase1-37612314d18f` attempted initial Publish before authenticated Go placement and cleaned up.
- PASS on the final source — the same deployed command completed all six recovery points in `loomspan-phase1-a9a0fa2adc61` and emitted cleanup. It verified the real dispatch marker, queued interruption, original-ID outcomes, preserved or released holds, and restored signed invocation. The fixture used Cloud binary SHA-256 `157e95245f58bd54b5d5d0c0a01e4dd5ff109ff388053f6d1db9a84af2501f0c`.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — all 232 locked inputs.
- PASS — `git diff --check aa91c66`, per-file `git diff --no-index --check -- /dev/null`, Go formatting and Python AST checks.

## Residual Risks and Optional Developer Checks

The designated Longhorn and cert-manager environment remains outside the disposable test boundary. An operator can observe the same Kubernetes container-termination evidence on that installation when authorized.

## Disposition

`fixes-applied`. A fresh independent review is required before commit.
