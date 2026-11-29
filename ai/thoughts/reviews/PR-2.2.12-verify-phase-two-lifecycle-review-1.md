# PR 2.2.12 code review — cycle 1

## Scope and Repository State

Independently compared the staged, unstaged and untracked ticket scope against Cloud `6a1c14758652d0256967dc9c0079b5f0c630466e`. The entry change affected the PowerShell and Python acceptance runner, the runner README, two opt-in Java fixture classes, and four pipeline documents. The Framework pin remained `f7644166cbd4495f5ff33171f8180bfd2e109424`. The deployed tests built the current Linux Cloud binary and used the existing provenance-verified pinned Java wrapper. The working tree contained no unrelated tracked changes at review entry.

## Findings

### [P2] Require fresh provider evidence across namespace changes

The worked scenario at `platform/deploy/k3s/phase1-acceptance/verify.py:978` originally accepted the expected provider line if it appeared anywhere in the JVM log. After the first namespace restarted, the second namespace intentionally retained its generation ID and version. Its pre-Restart line could therefore satisfy the assertion even when the next sample for that unchanged identity showed a different provider region. The same historical-match predicate could also conceal a change to a first namespace when the second one published. The acceptance report could claim provider isolation without evidence following the publication that was under test.

I replayed the Python checker with a matching historical sample followed by a contradictory sample for that same namespace and generation. The original predicate passed. The current predicate rejects that sequence and a missing post-change sample, and accepts a fresh matching latest sample.

The harness now marks the provider log position before the second Publish and before Restart. It requires a new sample for both namespaces after each boundary and compares the latest one for the relevant namespace. Following JVM replacement, it waits for both restored generations and the combined provider samples before checking either namespace. The existing Java fixture emits one worked provider sample per loaded worked namespace on a successful Publish.

## Findings Resolved in This Context

The provider witness now establishes isolation after peer Publish, same-version Restart and replacement. The fix is limited to the acceptance runner and its implementation handoff. Executor requests continue to exercise the signed ingress path and exact captured configuration.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Two private namespaces, in-flight clear and Restart, old call completion and new timeout | `verify.py:818` checks the shared JVM and waits for the new Java admission marker before changing settings. The retained trace and Java session are paired with the responses. | Combined deployed run checked 15s and 33s outcomes and a new generation selected while the admitted call was still running. | Implemented |
| Rejected over-limit edit, installation restart and automatic cap | `verify.py:873` compares saved and active limits, request history and original durable versions before and after restarting both workloads. | Combined deployed run checked live 90s and 55s budgets, the retained 50s setting, and the automatically restored 25s generation. The standalone rollout covers the independent increase. | Implemented |
| Worked provider and executor isolation, reviewed selection, lost Restart and failed restore | `verify.py:918` uses distinct caller disconnect and Java reply barriers. `verify.py:978` qualifies the fixture executor, preserves six authored occurrences, checks both provider witnesses and invokes the real configured executor. | Combined deployed run exercises the selected A while B stays staged, the Java reply deadline, and worked capture. `TestPublicationRecoveryRealJava` verifies failed restore, independent progress and signed repair using two JVMs. | Implemented |
| Signed status/by-ID, disabled admission, audit and offline ZIP transfer | `verify.py:850`, `:918` and `:1058` check admission and durable receipts independently from serving, exact ZIP bytes and digest with both selectors, event ordering and isolation. | Combined deployed evidence and the native signed status, admission, log failure and retained-pack tests cover the outcome and negative paths. | Implemented |
| Final builds and pinned inputs | Both command entry points are built from the current checkout with the documented pinned toolchain. The deployed preflight checks the lock, cached image and manifest digests, Java provenance, and class fingerprints. | Native profile builds, matching product versions, 612 frontend tests, Chromium and the offline Java suites. | Implemented |
| Exact queue clock and deployed interruption and exit matrix | `verify.py:1159` uses actual Java gates and scoped worker stops. It separates original receipts, latest acceptance, durable current and authenticated serving. `verify.py:1376` runs the proven-exit case for each operation. | The synthetic Go acceptance tests demonstrate the exact 30-, 45-, 60- and 90-second boundaries. The exercised deployed matrix covers later success and failure, queued work, same-Pod proven exit and missed exit. | Implemented |
| Local test inputs and worked pack adaptation | The signed fixture uses the pinned corpus with only namespace rebinding and the executor reference qualification also used by Java's `PublicationGenerationTest`. It reads a locally built Java connection and invokes a local test executor. | Pinned Java and signed K3s evidence use fixture credentials and make no external provider request. | Safe deviation |

## Active Project Guardrails

None recorded in the design lens. The test fixture preserves the existing auth and process isolation boundaries. Provider fingerprints compare synthetic fixture inputs without logging API-key text. No production routes or runtime files changed.

## Open Questions and Assumptions

The worked fixture uses two private namespaces and one opted-in engine. During replacement, the first restore adds one provider sample and successful restoration of the other produces samples for both namespaces. The runner requires both restored identities and a combined sample before drawing conclusions about either namespace.

## Verification Results

- PASS — Replayed the actual Python checker from its AST with a historical matching sample, a fresh contradictory sample, a missing fresh sample, and a fresh matching latest sample. The comparison reproduced the entry behavior's false pass.
- PASS — Executed the final restore block from its AST with provider samples arriving one by one. Neither namespace was checked before the combined sample arrived.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(Test(Publish|Restart)(Confirmation.*|QueueDeadline|PublicationQueue|PublicationIntegration|Observation)|TestPublication(DispatchPersistence|RequestIntegration|Recovery.*)|TestRestartRealJavaIntegration|TestPublishCapturedInputsIntegration|TestReviewedPublicationIntegration|TestPostgresExplicitValidation.*|TestRetainedPack.*|TestApplication(Lifecycle.*|RequestsAdmissionIntegration|OperationsLog.*))$' -count=1` with disposable PostgreSQL and the pinned Java wrapper. The focused suite finished in 81.196s.
- PASS — `go -C platform test -p 2 ./... -count=1` with disposable PostgreSQL and the pinned Java wrapper. The Cloud backend package finished in 162.699s.
- PASS — `go -C platform run ./internal/buildtool build-cloud` and `go -C platform run ./internal/buildtool build` with the pinned offline cache. Both native binaries' `--version` output was `1.0.0-beta.10-SNAPSHOT`. The Console build ran 612 frontend tests.
- PASS — `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts`. Chromium passed.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest,PublicationControllerTest,MissionLifecycleTest,ObservabilityRestIntegrationTest,ConsoleRestFixtureCorpusTest' '-Dsurefire.failIfNoSpecifiedTests=false' test`. All 33 Framework and 14 wrapper tests passed. The copied Java fixture sources matched the current files.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PhaseTwoLifecycle -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. The exact final-source fixture `loomspan-phase1-f99c5adfdef2` completed and cleaned up. It verified fresh provider witnesses after peer Publish, after same-version Restart, and after both automatic restores on a replacement JVM. The lost Java reply returned the original successful receipt after 30.101s. The live route read and write budgets moved from 90s to 55s.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PublicationRecovery -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. All eight deployed interruption and recovery scenarios passed and fixture `loomspan-phase1-2ffe3b5261f7` cleaned up. Both original-container exit cases kept their original receipt unconfirmed while the expected durable version served after restoration.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -MissionTimeoutRollout -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Fixture `loomspan-phase1-b157b1032832` verified 90s, 120s and 55s live budgets and cleaned up.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Fixture `loomspan-phase1-9054737af9b7` verified both transfer modes at the byte boundary, the 69.329s paced upload, one Java dispatch across the 75.056s lost reply, retained trace bytes on both mounts, and signed Invoke with exactly one Java call after automatic restore. It completed and cleaned up.
- PASS — Python AST parse, PowerShell parser, `git -c core.safecrlf=false diff --check`, and whitespace checks for the untracked ticket artifacts.

## Residual Risks and Optional Developer Checks

The deployed acceptance fixture uses hostPath and locally issued certificates in one disposable K3s node. The designated Longhorn, cert-manager and multi-node observations, hosted CI and packaging, real sign-in and scheduled manual walkthrough retain the prerequisites listed in the [closeout handoff](../implementation/PR-2.2.12-verify-phase-two-lifecycle.md#previously-deferred-configured-environment-checks).

## Disposition

`fixes-applied`. A fresh independent review is required on the updated source.
