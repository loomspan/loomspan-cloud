# PR 2.2.9 Code Review — Cycle 6

## Scope and Repository State

Reviewed the staged, unstaged, and new ticket files against `aa91c664ee97a591e0aa830805b38eb38553f0df` on local `main`. The comparison covers migration 00008, the receipt store and authorized HTTP paths, startup and reconnect orchestration, Pod/JVM evidence, and the native and disposable deployment tests. The index was empty. Earlier review documents were outside the review inputs. This cycle made no implementation changes.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Reconcile prior receipts before new dispatch, with no inherited process timer | `startup.go:113` takes a durable acceptance cutoff before publishing runtime readiness. `publicationOperations.run` in `publication.go:298` gates the live queue on the per-namespace startup pass. `publication_recovery_store.go:35` distinguishes unmarked from marked earlier work under the application row lock. | `TestPublicationRecoveryProcess` checks the unchanged signed receipt and ZIP hold around a killed Go child. The deployed marker and active-hold scenarios send a successor before the former hold expires. | Implemented |
| Attempt a direct restore once per eligible Console session and continue after uncertainty | `publication_recovery.go:158` plans active namespaces from the authenticated session. `publication_recovery.go:337` uses the original ZIP and version, then checks the matching version on the same target. Automatic restore never enters the Manager acceptance path. | `TestPublicationRecoveryRestore` covers applied-but-lost replies with and without confirmation, preserves receipt and pack history, recovers a second namespace, and clears a diagnostic on a matching reconnect with zero resend. | Implemented |
| Preserve original IDs and classify actual process interruptions | `publication_recovery_store.go:35` records a failed 503 outcome on provably unsent requests. `publication_rest.go:122` reads this outcome within the authorized namespace and returns the original receipt as HTTP 200. | Native process interruption and deployed before-marker, after-marker, and after-apply-with-queued-successor cases verify the durable outcomes and signed invocation. Signed shutdown tests check both accepted and unaccepted responses. | Implemented |
| Keep a matching generation and recheck Manager acceptance or late confirmation | `publication_recovery.go:234` reads dispatch markers before the comparison probe. `publication_recovery.go:385` verifies current and acceptance order under the application lock and queue admission gate before releasing both for the engine call. | The concurrent acceptance, concurrent confirmation, fresh comparison, and later Restart regressions verify no stale restore and no false success from a sample predating a recorded Restart. | Implemented |
| Require exact original JVM exit and preserve an uncertain original | `engine_observation.go:99` requires a known same-Pod JVM change or a time-ordered exact container termination. Watch gaps and address overlap prevent attributing a different JVM to the original Pod. `publication_recovery_store.go:87` commits exit without confirming success, and `publication_store.go:273` excludes closed receipts from digest protection. | Watch and observer tests verify positive and negative evidence. Native and deployed recovery cover known exit, missed exit, later Go restart, protected ZIPs, and original by-ID status. | Implemented |
| Restore namespaces independently and skip Deleting | `publication_recovery_store.go:115` selects an active application's durable origin and saved runtime settings. `publication_recovery.go:312` reads referenced destination variables and verifies the retained pack. | `TestPublicationRecoveryRealJava` verifies separate variables, timeout and trace settings, one failed restore alongside a serving namespace, signed Restart repair, and no restore for Deleting. | Implemented |
| Preserve latest acceptance and current after an older late success | The ordinary `publication.go:562` confirmation path records only the original outcome. `publication_store.go:397` advances current only for the newest accepted operation. Restore runs separately from the queue's late confirmation worker. | The deployed later-failure case and the subsequent replacement show the older success, newer failed latest receipt, durable version and signed invocation of restored intent. | Implemented |

## Active Project Guardrails

The Design Lens records no active guardrails. Manager routes retain signed authorization and namespace scoping. The implementation uses the shared retained ZIP and application setting paths. Diagnostics preserve definitive Java messages and do not print variable values or fixture credentials.

## Open Questions and Assumptions

None.

## Verification Results

Configured native commands used the disposable PostgreSQL connection variables and the pinned Java wrapper from the implementation handoff. The race command used the repository's Windows GCC setup. Deployed commands ran from `platform/` and used the adjacent pinned milestone fixture classes.

- PASS — `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration|PublicationREST.*Shutdown)' -count=1` — 95.987s.
- PASS — `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart|PublicationREST.*Shutdown)' -count=1` — 106.372s.
- PASS on rerun — `go -C platform test ./... -count=1` — all packages passed with no source changes. The first concurrent run failed only when `TestPublishPlacement` could not drop its isolated fixture database.
- PASS on isolated rerun — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe` — fixture `loomspan-phase1-cfae3de7815c` completed all seven deployed scenarios and cleaned up. The first concurrent run saw a plain Traefik 502 during signed Invoke just after the Go replacement in the confirmation-hold scenario. That boundary passed on the unchanged source in the isolated rerun.
- PASS — `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe` — fixture `loomspan-phase1-b4e495c3e13b` completed and cleaned up. The trace retained SHA-256 `7fc7a7904e80ad730443ef94a18fb9c6bfb117b2a95858c626984a10a1dfd48c` after replacing Java. Invoke returned 503 while offline and 200 against the restored version, with one call to the replacement JVM.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` — all 232 inputs matched the locked Framework commit. Both K3s preflights also verified the pinned wrapper, starter, and fixture classes.
- PASS — `git -c core.safecrlf=false diff --check aa91c66`, no-index whitespace checks for new ticket files, `gofmt -l` on changed Go files, and Python AST parsing for `verify.py`.

## Residual Risks and Optional Developer Checks

The deployed evidence uses the disposable K3s cluster. Exact container termination on a designated Longhorn and cert-manager installation remains an optional observation. The first database cleanup failure and gateway response did not recur on the unchanged source after reducing test concurrency.

## Disposition

`clean`
