# Publication recovery testing plan

## Change Summary

Verify that fresh Go startup and Console reconnection reconcile the original requests and restore only durable current intent. Prove the original ID, latest acceptance, durable pointer, and Framework's serving generation independently.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| PostgreSQL receipt lifecycle | New work is closed as orphaned or a closed receipt reopens | Original and new rows across a real process exit, startup cutoff, concurrent conditional transitions and exact signed by-ID JSON |
| Watch and authenticated snapshots | Replacement, stale, or wrong-container evidence releases protected data | Pod/stream tests including deletion payload, previous termination ID, connection loss and watch loss |
| Dispatch order | Restore can send stale A after B is accepted, or a dead process's queue timer delays B | Deterministic ordering barriers, native receipt/current assertions and same-JVM request counts |
| Automatic restore | Duplicate attempts, receipt mutation, wrong destination settings or cross-namespace failure | Lost-reply and two-namespace integrations plus disposable deployed invocation |
| Phase closeout | A mock witness is presented as deployed evidence | Explicit witness type, request IDs and timestamps in the fixture output and handoff |

## Existing Coverage and Environment Constraints

- `publication_dispatch_integration_test.go` already kills a Go child on either side of the durable marker. `publication_test.go`, `restart_test.go` and `restart_integration_test.go` cover exact live-process deadlines, authenticated mixed operations and the acceptance/current distinction. Extend these or reuse their seams instead of creating parallel clocks.
- Native tests use the documented disposable loopback PostgreSQL environment and isolated schemas. Use a validated absolute `LOOMSPAN_TEST_STAGE_ENGINE_JAR` for Java. The PR 2.2.8 handoff identifies the offline `pr228-pinned` wrapper and compiled classes. Rebuild fixture-only Java edits against the same Framework lock before the deployed run and verify JAR/starter provenance with the existing preflight.
- The deployed harness creates its own labeled disposable Docker/K3s node, ingress, PostgreSQL and Java engine. Use its cached images and verified Traefik CRDs and RBAC. Kubernetes requests must use the fixture's `Fixture.kube`, which executes solely inside that node. PostgreSQL interruption and inspection use the fixture database. Keep all fault controls absent from production images and disabled during the normal fixture walkthrough.

## Failing Test First

- **Name** `TestPublicationRecoveryProcess/queued_original_receipt`
- **Type and location** Native PostgreSQL plus signed Go REST in `platform/internal/cloudbackend/publication_recovery_integration_test.go`.
- **Arrange and act** Create P and a queued Publish or Restart behind an unresolved predecessor. Assert the accepted target and ID exist and the queued row has a null dispatch identity. Kill the original Go fixture process or use the existing killed child to create the pre-marker crash witness. Start another Go instance with the same SQL schema and pack root, then poll the signed by-ID route.
- **Expected baseline failure** The existing server still reports the original row as pending because startup never visits it. After the fix by-ID returns HTTP 200 with the unchanged ID, operation, target version, status `failed` and `Interrupted before dispatch`. Assert stored failure status 503 and released protection separately.

## Tests to Add or Update

### 1. `TestPublicationRecoveryStore` and `TestPublicationRecoveryProcess`

- Locations `platform/internal/cloudbackend/publication_recovery_integration_test.go`, `publication_dispatch_integration_test.go` and `database_integration_test.go`.
- Prove migration keeps prior successful/current rows. Assert real process death at the pre-marker barrier, after committed dispatch evidence before reply, while a successor is queued and after Java applies before Go commits success. Reopen SQL and sign fresh REST reads with the same authorized issuer. Keep two independent witnesses for the last boundary: authentication shows the candidate live and PostgreSQL still shows the receipt awaiting confirmation before the process is killed.
- Verify marked pending and unconfirmed receipts retain original identity and ZIP/Delete holds when evidence is missing. Verify a previous request's 60-second hold and outbound call timer are absent after Go restarts. Keep the original JVM initially unmatched, send newly accepted B before A's former deadline and confirm the engine saw A only once.
- Exercise overlapping startup reconciliation and a newly accepted markerless receipt. It must not be labeled interrupted. A transient database failure before completing the startup unit must prevent dispatch until a successful retry, while ordinary ready management reads remain available.
- Assert a namespace/digest hold outcome independently from the current staged and current publication references. Supersede staging or use a historical digest when required to isolate the request's hold. A closed Restart can still share bytes protected by its originating current publication.

### 2. Original JVM proof and continuation

- Locations `platform/internal/cloudbackend/pod_watch_test.go`, `engine_observation_test.go` and `publication_recovery_integration_test.go`.
- Exercise watch MODIFIED and DELETED with namespaced matching Pod UID and termination for the exact named engine container. Include `lastState.terminated.containerID` when the current container is already running. Validate wrong container name/ID, absent Pod, a deletion timestamp, Console disconnect, and another Pod with reused name/IP independently fail to prove exit. Validate a fresh authenticated different instance on the same UID can prove exit and that an unverified or stale-session probe cannot.
- Drop Publish B's reply with P current. Verify confirmed original exit yields durable closure and restores P on its replacement. Repeat for Restart with a fresh same-Pod JVM. Reopen the Go runtime again and verify original unconfirmed message, no holds and no late transition even with a supplied matching test snapshot. A separate missed-exit case sees only a replacement Pod and retains original holds. Show direct reconnect to the original JVM can still confirm when no exact exit was observed.
- Race the exact closure update with matching confirmation. Verify a single valid durable transition, no closure on an already succeeded receipt, and no advancing current on the losing operation.

### 3. `TestPublicationRecoveryRestore` and ordering regressions

- Locations `platform/internal/cloudbackend/publication_recovery_integration_test.go`, `restart_integration_test.go` and `invocation_integration_test.go`.
- Record outbound call method/count, original ZIP/hash, namespace/version, and effective settings using authenticated TLS stubs. Begin with two private namespaces and a third Deleting. Drop the restore reply after applying one namespace and supply a fresh same-target matching snapshot. Verify one direct Publish, zero Validate, unchanged current/receipt/last confirmation/history and eligible invocation. Withhold matching observation on a separate run, verify `Restore could not be confirmed`, no repeated exchange within the session, and recovery of the other namespace. Reconnect with a matching observation and verify the diagnostic clears and no resend occurs.
- Verify a reconnect to a matching generation with saved edits keeps its previous settings and generation ID. Pause recovery after loading P, accept B through signed REST, and then release preparation. For B success, discard the stale plan and do not overwrite B. For B failure, reobserve durable P and restore it only if the current live snapshot requires restoration. In both cases an older receipt may confirm late and update its own result without changing the newest acceptance or current. A dedicated case sends live Invoke to late A after newer B failed and proves that confirmation alone sends no corrective Publish. A later JVM replacement restores P and Invoke runs P.
- Use the existing real Java executor fixtures for destination isolation. Seed different referenced values, timeout overrides and trace policy. Remove a value needed by one original ZIP, replace the JVM and verify the other namespace serves with its own settings. Correct the missing value and Restart the failed namespace, then confirm its original version serves with saved settings and the diagnostic clears. Deleting receives zero restore calls. Preserve the existing older/newer invocation routing cutover tests.

### 4. Deployed recovery and replacement trace

- Locations `platform/deploy/k3s/phase1-acceptance/verify.py`, `verify.ps1`, `README.md` and test fixtures under `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/`. Add an explicit `-PublicationRecovery` fixture mode and a function reusable by Phase 2 closeout. Preserve the regular walkthrough and change its replacement branch to expect the observed restored namespace and successful signed invocation of the durable version. Update Traefik response status accounting with every intentional poll distinguished from the asserted sequence.
- Use the real Cloud and pinned engine container entrypoints, signed ingress, production SQL and authenticated observation. Drive delays/drop with explicit fixture-only latches in the existing test configuration and wait for concrete event evidence. Verify outbound reply loss at the Java boundary, and Go interruption by actual process kill in the isolated Pod. For the pre-marker deployed witness, gate Java Validate after acceptance and assert the row has no dispatch identity before killing Go. For the marked witness, gate the Java Publish handler before applying or delay its response after applying and assert the marker is committed before killing. Include an accepted queued successor with no marker and poll its exact receipt after Go restarts. Native process tests additionally step directly across the dispatch write.
- Exercise both later confirmation and later rejection/newer failure. Check actual Java namespace version from authenticated evidence and verify subsequent signed Invoke result. For a confirmed-exit witness, let the watch see Kubernetes report the exact original container terminated or start a distinct authenticated JVM on the same Pod UID. Read the durable exit column before asserting release of holds and repeat after a replacement Go process. Use a separate missed-exit witness by halting the observer across the entire replacement and confirming no exact evidence is available at startup. Prove the new engine restores durable intent with no resend of the original request.
- Emit bounded records for crash/replacement mode, original request ID and dispatch evidence, acceptance status of the latest operation, durable version, and actual served version. Compare history before and after restore. Avoid publishing the fixture tokens, injected values, or credentials in output. Reuse the output and exact commands in the handoff to PR 2.2.12. It owns final integrated status, audit and settings coverage after the two intervening tickets.

## Safe Verification Commands

Run the focused Go commands from the Cloud workspace. Use the disposable loopback PostgreSQL environment for integration and the verified current wrapper where required.

- Focused red/green `go -C platform test ./internal/cloudbackend -run '^TestPublicationRecoveryProcess$/queued_original_receipt' -count=1 -v`
- Related `go -C platform test ./internal/cloudbackend -run 'Test(PublicationRecovery|PublicationDispatch|PodWatch|EngineObservation|Restart|InvokePlacement|PostgresMigrationIntegration)' -count=1 -v`
- Focused race `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|PodWatch|EngineObservation|Restart)' -count=1`. Use the existing Windows GCC setup if necessary.
- Broad `go -C platform test ./... -count=1` with PostgreSQL and pinned Java enabled.
- Disposable deployed from `platform/` after rebuilding current fixture classes `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Also run the regular invocation without the mode flag to cover the changed replacement branch.
- `git diff --check`, Go formatting and no-index or staged whitespace checks for new files. Verify pinned Framework inputs and record offline Maven fixture build commands in the handoff where used.

## Optional Developer Checks

Observe the same Kubernetes exact-container termination evidence on a designated Longhorn and cert-manager installation when independently authorized. The disposable local acceptance boundary supplies required lifecycle evidence.

## Exit Criteria

- [x] The red test demonstrates that baseline Go leaves a provably unsent queued request pending; after the fix the exact signed receipt and released hold are verified.
- [x] The focused native and race suites prove each required classification, evidence source, dispatch-order boundary, one-attempt restore, and failure isolation.
- [x] Real local K3s proves dropped reply, Go interruption, original JVM replacement and successful restored invocation. No Java or Go fixture observation is presented as deployed unless exercised through that runner.
- [x] The updated regular walkthrough preserves Phase 1 trace verification and proves post-replacement routing. Both fixture modes clean up their own resources.
- [x] The configured full Go suite and whitespace checks pass. The implementation handoff links exact evidence and identifies any integrated checks owned by the closeout.
