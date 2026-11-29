# PR 2.2.9 implementation and verification

## Durable receipt recovery

Go captures the last committed acceptance order before publishing runtime readiness. Per-namespace reconciliation closes earlier unmarked requests with failure status 503 and the original `Interrupted before dispatch` receipt. Earlier marked requests remain independently addressable and can confirm against fresh authenticated original-JVM evidence. Manager operations admitted after the cutoff retain the queue semantics established by PR 2.2.8. The cutoff and recovery work use PostgreSQL and do not require an online engine for readiness.

On reconnect, a committed dispatch marker identifies outstanding work even while asynchronous progress persistence leaves the receipt `pending`. After its live queue entry has left, matching original-JVM evidence can confirm the receipt directly. Exact original exit instead closes it atomically as historical `unconfirmed`. A still-queued pending receipt remains under its live dispatch worker because the marker can precede the engine send.

The pre-dispatch marker includes the original engine container ID and the authenticated JVM snapshot's timestamp when the watch and session can associate them. The watch retains the exact engine container's finish time from current or previous termination status, including the final DELETED event. The authenticated sample must precede the finish time on the engine node. Equal or missing times leave the receipt open, as does a stale Running status for a container that already stopped by the time its replacement answered. A fresh different JVM ID on the same Pod also proves original exit when the probe spans an unchanged, synchronized view of that sole Pod. This preserves separation when an address is reused during watch loss or two discovered Pods overlap. The exit transaction keeps the original `unconfirmed` receipt, sets its durable closure and releases its independent ZIP reference. Future Delete admission can reuse the `outstandingPublication` predicate. The closure diagnosis and signed by-ID shape follow the [original JVM exit rules](../future/go-backend-roadmap.md#original-jvm-exits-before-confirmation).

The missed-exit fixture initially exposed an empty HTTP 200 when an orderly Go shutdown canceled the handler after acceptance. That response predates recovery and violates the [accepted receipt contract](../future/phase-2-rest-api.md#publication-and-packs). The signed Publish and Restart regression reproduced it independently. If shutdown interrupts the caller wait after acceptance, Go now returns the original receipt's available outcome, including a 202 when it is still pending or unconfirmed. If shutdown interrupts the handler before queue admission, it returns a JSON 503 and creates no receipt. The missed-exit test uses a process kill and still verifies recovery when the caller has no receipt.

## Restore arbitration and diagnostics

Each authenticated Console session starts a pass over the active applications present at that boundary. Recoverable requests are observed before selecting the durable desired pack. Before taking the comparison snapshot, recovery loads the outstanding dispatch markers that snapshot can reconcile. Reading them in this order ensures a same-version Restart cannot be confirmed by a generation observation that predates its own dispatch marker. If confirmation advances current, recovery discards the superseded selection. The final claim verifies the same origin pointer and acceptance order under the namespace's admission gate and the PostgreSQL application row lock. The lock orders a concurrent late confirmation against the final claim and is released before engine I/O. The shared queue waits for an in-flight restore while permitting Manager acceptance.

Restore sends the original ZIP and version directly to Java using the destination application's saved settings and values. The attempt refreshes the target JVM after an acknowledgement or lost reply. A matching version preserves loaded settings and creates no receipt. The placement controller keeps the restore diagnostic keyed by namespace and version, clears it when the version is observed and discards it when current changes. Ordinary late confirmation records the original outcome without starting a corrective restore pass. The router continues to use durable existence and eligible observed namespace placement.

## Pinned local fixtures

The recompiled fixture and verified pinned wrapper are under `execution-engine/target/pr229-pinned/engine/target/`. Use the absolute path of `loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar` and keep the adjacent `test-classes` and `pinned-framework.json`. The offline reactor copied the Framework source snapshot previously verified against commit `f7644166cbd4495f5ff33171f8180bfd2e109424` in PR 2.2.8 and rebuilt with the existing file-only Maven cache in `execution-engine/target/pr215-offline-pin`. The Framework POM matched the lock, the embedded starter matched the new reactor starter and the embedded JSLT matched its verified SHA-256.

| Input | SHA-256 |
| --- | --- |
| Wrapper | `7058f258ff7c0dd54b5918369e32ad93bf6b5cab6a4039aeea42a968b37c64a1` |
| Reactor and embedded starter | `8d8e7c0537e6ded6eb585b01d662e231fed12550a642adb58f2e2284a54ded65` |
| Embedded JSLT | `d21ca4fa8e216d8be2f292b12d8ce50cee16a1419b9af5eeeb12025ed623f5b8` |

## Acceptance evidence

| Boundary | Executable witness |
| --- | --- |
| Before and after the durable marker | `TestPublicationRecoveryProcess` actually kills the existing marker child, then uses a fresh Go serving lifetime and signed by-ID request. The marked case independently verifies current-stage separation, the historical digest hold, durable closure and rejection of a later matching result. |
| Lost restore reply and continued recovery | `TestPublicationRecoveryRestore` drops the authenticated TLS engine response, exercises both matching and withheld snapshots and independently restores a second namespace. It verifies no repeated send before or on matching reconnect, an original candidate Publish closed by a distinct authenticated JVM on the same Pod, and unchanged latest ID, last confirmation and retained history. |
| Read A, accept B and recheck | `TestPublicationRecoveryRechecksConcurrentAcceptance` blocks the authenticated probe after recovery selected the prior intent. A signed manager Publish succeeds or fails while the probe is held. Resume checks the engine's version and exact direct-restore and Manager exchange counts. `TestPublicationRecoveryClaimRechecksConcurrentConfirmation` holds a late confirmation transaction open through the final claim and verifies that recovery discards the superseded selection after it commits. |
| Reconnect confirms an outstanding request before restore | `TestPublicationRecoveryReconcilesFreshRestoreObservation` exercises matching evidence on the newer comparison snapshot, a marked pending receipt whose progress is delayed, and exact JVM exit while still pending. It verifies that the still-queued pending receipt stays worker-owned and no stale restore exchange reaches Java. |
| Comparison snapshot predates a later Restart | `TestPublicationRecoverySnapshotCannotConfirmLaterRestart` commits a newer Restart's marker after the comparison sample was taken. The sampled generation differs from the one recorded by the later Restart, but its original receipt stays unconfirmed and recovery discards the stale selection. |
| Actual Java namespace isolation and repair | `TestPublicationRecoveryRealJava` uses two real JVMs and distinct saved values, trace policy and timeout. A missing value blocks one restore while the other namespace serves. A same-version signed Restart repairs the failed namespace and clears the diagnostic. The Deleting namespace stays unserved. |
| Exact Pod/container evidence | `TestPodWatchPropagatesExactEngineTermination` retains the DELETED payload and distinguishes the previous engine container from a sidecar, a current running ID, another Pod UID and an old container finishing before the authenticated sample. `TestEngineObservationWatchGapLeavesDifferentJVMUnattributed` verifies a probe across lost watch authority supplies no original exit evidence. |

## Verification

| Command | Result |
| --- | --- |
| `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryProcess$/queued_original_receipt' -count=1 -v` on the baseline | Expected red. A queued original request still read `pending`. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublicationRESTDuringShutdown$' -count=1 -v` before the shutdown fix | Expected red. Signed Publish and Restart returned empty HTTP 200 after acceptance. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublicationRESTDuringShutdown$' -count=5 -v` | Passed. Both operations return a 202 with the original pending receipt after process cancellation. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublicationREST(ShutdownBeforeAdmission\|DuringShutdown)$' -count=5 -v` | Passed. Canceling the process at request EOF before admission returns JSON 503 without creating a receipt. Canceling after acceptance returns the original receipt. |
| `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery\|PodWatch)' -count=1 -v` | Passed against disposable PostgreSQL and the rebuilt pinned Java wrapper. |
| `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryRestore$' -count=3 -v` | Passed the final expanded native lost-restore and original-candidate regression three times. |
| `go -C platform test ./internal/cloudbackend -run '^Test(RetainedPackHistoryIntegration\|PublishPlacement\|PublicationRecoveryRestore\|PublicationRecoveryRechecksConcurrentAcceptance)$' -count=2 -v` | Passed native placement, history and recovery checks twice. Existing history and placement fixtures now report their seeded live current version, so a reconnect correctly preserves the generation during those tests. |
| `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery\|PodWatch\|EngineObservation\|Restart)' -count=1` | Passed with disposable PostgreSQL. The separate real-Java test was enabled in the native and broad runs. |
| `go -C platform test ./... -count=1` | Passed with disposable PostgreSQL and the rebuilt pinned Java wrapper on the production code including the orderly-shutdown receipt fix. |
| `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify` | Passed all six pinned Java cases and packaged the exact starter. Recompiled the final changed test fixture with the same reactor and `test-compile`. |
| `go -C platform run ./internal/buildtool framework-inputs verify` | Passed all 232 inputs at the locked Framework commit. |
| `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe` from `platform/` | Regular walkthrough passed and cleaned up. The old engine returned 503 after removal. The replacement invoked the restored version with 200 and one Java call. The shared ONERROR trace SHA-256 stayed `c370e8f557a23e27f14233da2fa04d15549dcaccdd7eda710237eac73e3dc9e1`. |
| Same disposable command with `-PublicationRecovery` | All six deployed boundaries below passed. Fixture `loomspan-phase1-7c2ed4bf5825` cleaned up. This run exercised real process kills. The later orderly-shutdown response change has its own signed regression and full Go pass. |
| `git diff --check`, no-index whitespace checks for new files, `gofmt -l` on the changed Go files and Python AST parsing | Passed. |

## Deployed recovery evidence

The local K3s run recorded six distinct witnesses through the signed ingress. The fixture compared the committed marker with the exact Java gate, used actual Go and Java process termination, and checked the outcome via signed by-ID REST. Pending or unconfirmed operations remained distinct from the durably current version and the snapshot's actual serving version.

| Witness | Original receipt | Latest acceptance | Durable current | Framework served |
| --- | --- | --- | --- | --- |
| Kill Go during Validate, before marker | `PF3TIFIXA3PXZWDCANE57E4CMV` stopped with status `failed` and the exact interruption message | Same | `AR3CFABU72F4XJIKSRA72ET5HA` | `AR3CFABU72F4XJIKSRA72ET5HA` |
| Kill Go after marker, newer Publish succeeds and old later confirms without a second send | `Q7RUHZHDOG5M3XQN4GQE7AYB5E` became `succeeded` | `PW5B2JHPA7NECNQGZDSL7MSTYL` succeeded before the old hold could expire | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` | `DTQ6HTDEKRKYA323YK4OZVXIJS` |
| Kill Go after Java applied the original and while a successor was queued | `GUWDASABINC5QF4BFHP3OP2RTQ` succeeded on initial reconciliation | `O4ATGMM3QXX6BQMJK3AZKSMMKF` failed as interrupted before dispatch | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` after restore |
| Go restarts during an active hold, newer Publish fails, and older original confirms late | `OEYYDYF64O3VZWZKAZPSUMMXT2` succeeded when the original JVM later served it | `XYKI6CTKY3GPU62L5ZGYXTQ62V` failed with 422 during validation | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` | `FVY2SOX54JEMEYNNMMETYTYWSH` with no corrective Publish |
| Same Pod exact original container exit before Restart confirmation | `ZNZCH5L7RQSSW2SAOKCVLDCQV3` remained `unconfirmed` with durable exit after Go restarted again | Same | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` after one restore on JVM `b0ab3aee-9be7-41ac-afe7-83f54168b072` |
| Go misses all original exit evidence | `5GJ4CTDMLILRSEMKZJC4SRVVFP` remained open `unconfirmed` with no durable exit | Same | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` | `TX2GIKWNQZGTBU3PFQRCZ7Z6VM` after one restore on the replacement Pod |

The expanded review run passed all seven boundaries on the corrected source and cleaned up fixture `loomspan-phase1-7824e4a97855`. It added `replacementAfterNewerFailure` before accepting another Manager operation. The older request `LAKWIX23MHMXLWA6IZJKM5JQDA` stayed succeeded, the newer failed request `T57LEE2YCZTYY4UQFLSFA2LK62` stayed latest, and durable current `YFKHMIHUQR3PVVYZWVLYTHOVH4` served through signed Invoke after exactly one restore on JVM `d0740839-78d8-48a7-9d1d-45a8eabd2bf1`.

After adding marked pending receipt reconciliation, the same `-PublicationRecovery` command passed all seven boundaries and cleaned up fixture `loomspan-phase1-9eeb7cebccf7`. The full configured Go and focused recovery race suites also passed.

After ordering the comparison probe after its durable marker read, the same deployed command again passed all seven boundaries and cleaned up fixture `loomspan-phase1-b6e107cf0253`. The new native later-Restart regression and related ordering tests passed three repetitions. The full configured Go and focused race suites passed on the same source.

After adding the signed pre-admission shutdown case, the same command passed all seven deployed boundaries and cleaned up fixture `loomspan-phase1-3dd8be111726`. The full configured Go and focused race suites passed on that source.

## Handoff

PR 2.2.10 can project `placement.restoreDiagnostic(namespace, currentVersion)` beside the observed runtime state. PR 2.2.11 can consume durable acceptance and terminal outcome evidence from the existing receipt paths. The original JVM exit message remains distinct from an outstanding unconfirmed attempt. PR 2.2.12 can reuse the disposable recovery mode and its recorded boundaries alongside the independent exact queue clock results from PR 2.2.8. The fixture does not exercise a designated Longhorn and cert-manager installation.
