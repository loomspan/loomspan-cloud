# PR 2.2.12 Code Review — Cycle 2

## Scope and Repository State

Reviewed the ticket-scoped diff against `6a1c147`, including tracked changes and the new research, plan, testing, and implementation artifacts. The runtime-facing changes are confined to the disposable Python and PowerShell runner and two opt-in Java test classes. Traced their connections to the signed REST client, production publication and recovery operations, locked Framework inputs, and live ingress. This context changed the runner and implementation handoff.

## Findings

### [P2] Observe latest acceptance and durable current after the lost Java reply

- Location `platform/deploy/k3s/phase1-acceptance/verify.py:972`
- The same-JVM Restart witness checked the by-ID receipt and live generation, then emitted the expected latest operation and durable version without reading either after the lost reply.
- A regression updating the receipt and Java while leaving a wrong durable pointer or latest selection could pass the witness and be reported as verified.
- The runner now reads the signed latest-operation route and queries the durable current pointer before emitting the outcome. Scope `loomspan-phase1-4cb3c989731c` observed the original succeeded receipt as latest, the unchanged durable and serving version, and a 30.086s response.

### [P2] Verify the live generation after the pre-dispatch restart

- Location `platform/deploy/k3s/phase1-acceptance/verify.py:1295`
- The pre-dispatch interruption asserted the terminal failure and emitted the pre-crash version as the post-recovery live version.
- The evidence could report correct serving even when the application was unavailable after the crash. The previous Invoke ran before Go stopped.
- The runner now verifies that the failed receipt is the latest and the current pointer still selects the prior version, observes that version through authenticated Java, and performs a signed Invoke before emitting the result. All eight boundaries passed in `loomspan-phase1-4b0fd579723d`.

## Findings Resolved in This Context

Closed both findings with the scoped assertions above. Added their exact observed results to the implementation handoff. Reviewed the complete diff again after the fixes and found no remaining actionable issue.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Independent verification | Result |
| --- | --- | --- | --- |
| Inheritance, override, and admission cutover | `lifecycle_timeout` waits for the additional Java slow marker and checks saved and active policy around a same-version Restart. | Real ingress returned a 15.207s inherited failure, two 33s results including the admitted call, and a 15.115s post-Restart failure. | Implemented |
| Rejected edit and lower maximum | `lifecycle_timeout` verifies live priority-200 route budgets, same-version automatic restore, unchanged Manager receipts, and subsequent edits. | The combined run observed the 90s and 55s read/write pairs, preserved 50s saved, and timed out at 25.228s on the restored generation. The standalone rollout also verified 120s on increase. | Implemented |
| Worked values, reviewed Publish, reply loss, and failed restore | The worked mode binds exact fixture input, compares fresh provider observations for both current generations, and invokes the real imported executor. Recovery uses scoped process and exchange controls. | The combined run verified both sets of provider and executor settings after peer Publish, same-version Restart, and JVM replacement. Native `TestPublicationRecoveryRealJava` verified one failed restore and repair alongside one successful restore. | Implemented |
| Lost receipt, admission, audit and offline transfer | `PublicClient.request` closes the signed caller after Java reaches the gate. `lifecycle_offline_history` checks retained bytes, exact fields, and another signed owner. | Combined ingress recovered the lost caller ID, verified disabled admission and both offline selectors, and read 25 audit entries with two effective toggles. | Implemented |
| Both final builds | Canonical buildtool and verified Framework input lock. | Both native binaries built and returned `1.0.0-beta.10-SNAPSHOT`. Typecheck, 612 frontend tests, and the Chromium namespace publication test passed. | Implemented |
| Exact queue clocks and deployed recovery | Existing Go queue and confirmation tests cover the 30s, 45s, 60s, and 90s boundaries. The recovery mode queries the original and latest receipts, durable current, and Java after real disruptions. | Focused Go and real exchange clocks passed. All eight deployed recovery cases passed, including both proven original exits, missed exit, and later success and failure. | Implemented |

## Active Project Guardrails

The design lens has no additional guardrails. The modes retain the authenticated Framework pin, use synthetic fixture data and test-only Java classes, and limit deployment and shutdown commands to their disposable local scopes. No remote synchronization or publication occurred.

## Open Questions and Assumptions

None for local closeout. The worked provider evidence observes locally constructed runtime configuration and makes no request to a hosted provider.

## Verification Results

- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` verified 232 locked files at `f7644166cbd4495f5ff33171f8180bfd2e109424`. Compared the current fixture Java sources byte for byte with the offline reactor and verified the wrapper SHA-256 against its provenance.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest,PublicationControllerTest,MissionLifecycleTest,ObservabilityRestIntegrationTest,ConsoleRestFixtureCorpusTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. All 33 Framework and 14 wrapper cases passed.
- PASS — `go -C platform test -p 2 ./... -count=1` with disposable PostgreSQL and pinned Java. The Cloud backend package completed in 219.689s.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(Test(Publish|Restart)(Confirmation.*|QueueDeadline|PublicationQueue|PublicationIntegration|Observation)|TestPublicationRecoveryRealJava)$' -count=1` in 25.841s and `go -C platform test -race ./internal/cloudbackend -run 'Test(PublicationRecovery|Restart|ApplicationLifecycle|ApplicationRequestsAdmission|ApplicationOperationsLog|RetainedPack|ReviewedPublication)' -count=1` in 85.585s.
- PASS — `go -C platform test ./internal/cloudbackend -run '^Test(Invoke|Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` with both real-clock opt-ins in 166.380s. Invoke expired at 75.01s in both cases. Stage completed with 11.01s headers and expired at 30.02s for silent and partial replies. Separate slow Validate and Publish exchanges passed.
- PASS — `go -C platform run ./internal/buildtool build-cloud`, `go -C platform run ./internal/buildtool build`, both binary version commands, and `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts`.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PhaseTwoLifecycle -OpenSsl C:/msys64/mingw64/bin/openssl.exe` passed on the entry and corrected sources. Corrected scope `loomspan-phase1-4cb3c989731c` emitted completion and cleanup.
- PASS — The same fixture command with `-PublicationRecovery`, with `-MissionTimeoutRollout`, and with no mode selector. Scopes `loomspan-phase1-4b0fd579723d`, `loomspan-phase1-831eb3268a18`, and `loomspan-phase1-05ceb98f08c7` each emitted completion and cleanup. The ordinary run verified the 69.354s upload, the deliberate lost Invoke reply, retained trace integrity and signed 200 with one replacement Java call.
- PASS — `git diff --check`, new-file whitespace, Python AST and runner help, and PowerShell syntax.

## Residual Risks and Optional Developer Checks

Hosted CI and release packaging require developer synchronization and workflow dispatch. The designated Longhorn, multi-node, and cert-manager observations require the separately approved infrastructure recorded in the handoff. Real sign-in and the manual multi-phase walkthrough retain their roadmap prerequisites.

## Disposition

`fixes-applied`. The additional receipt and live-state checks passed in the final scoped runs. Run a fresh independent review before committing.
