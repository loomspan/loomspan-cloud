# PR 2.2.12 Code Review — Cycle 3

## Scope and Repository State

Reviewed the Full 5-Step Pipeline candidate against `6a1c14758652d0256967dc9c0079b5f0c630466e`. The comparison included tracked and untracked ticket changes. There were no staged changes. The source changes are limited to the disposable ingress runner, its README and PowerShell entry point, and the two Java test fixtures. I traced the signed requests through the existing Cloud routes, the durable receipt and current-publication queries, the authenticated Java snapshot, the imported executor, and the fixture lifecycle.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code and independent evidence | Result |
| --- | --- | --- |
| Timeout cutover in two private namespaces | `lifecycle_timeout` reads a fresh Java admission marker before clearing the override. In disposable scope `loomspan-phase1-e798e6ee6e59`, the inherited call timed out in 15.307s. The admitted call completed in 33.122s after same-version Restart changed its generation, and the next call timed out in 15.107s. | Implemented |
| Reject an invalid edit and restore a saved override under a lower cap | The same scope observed live 90s and 55s ingress budgets, replacement workloads, and restoration of both original versions without new Manager receipts. The saved 50s override was retained, its active cap was 25s, and the slow call timed out in 25.246s. The signed settings check also exercised a valid lower override and a clear. | Implemented |
| Worked values, reviewed selection, reply loss, and failure isolation | `lifecycle_worked_values` checks all six authored marker occurrences, fresh matching provider samples from both namespaces, and actual executor results across cutover and restored serving. The real generation connection is constructed from the same effective properties used by the test evidence. `lifecycle_reviewed_publish` proved staged B remained staged after confirmed A. The lost Java response took 30.120s, preserving one independently fetched latest and by-ID Restart receipt and the original durable and live version. `TestPublicationRecoveryRealJava` used two real JVMs to verify a failed restore alongside success and subsequent repair. | Implemented |
| Lost caller response, disabled admission, audit and offline transfer | The fixture closed the caller after the Java gate was entered, recovered the accepted ID through signed status and matched it against latest and by-ID. New requests were denied without a Java dispatch during disabled admission. Both offline ZIP downloads matched bytes and SHA-256, and the signed audit returned 25 entries with two effective request toggles. A foreign owner received 404 on both downloads and the log. | Implemented |
| Build both profiles | The canonical native builds and both `--version` commands passed at `1.0.0-beta.10-SNAPSHOT`. The Console build ran 612 frontend tests and the Chromium namespace-publications case passed separately. The independent offline reactor rebuilt all six deployed fixture classes byte for byte and passed 33 Framework and 14 wrapper tests. | Implemented |
| Historical Publish and Restart timing and recovery | The focused native run exercised exact 30s, 45s, 60s and 90s conditions, including deadline eligibility and delayed durable progress. Disposable scope `loomspan-phase1-92d507d8d007` passed all eight boundaries. Its before-marker case correlated the failed original receipt, latest acceptance, retained SQL current version, fresh snapshot and signed Invoke. After-marker and late-confirmation cases distinguished the original receipt and active candidate from the newer acceptance and durable current. Exact JVM exit was proven for both Publish and Restart, and the missed-evidence case kept the unknown original separate from the restored version. | Implemented |

## Active Project Guardrails

The design lens records none. The fixture is opt-in and only uses a local Docker daemon, cached dependencies and loopback TLS ingress. Fixture credentials and provider inputs are synthetic. The production contract, routes, authorization and recorded data remain intact.

## Open Questions and Assumptions

None affecting the local closeout.

## Verification Results

All Go integration commands used an explicitly configured disposable PostgreSQL fixture and the pinned Java wrapper. The public-facing modes used the loopback-only disposable K3s node.

- PASS — `git -c core.safecrlf=false diff --check 6a1c147` and `git -c core.safecrlf=false diff --no-index --check -- NUL <untracked ticket file>` for each new ticket artifact. Python AST and PowerShell parser checks passed.
- PASS — `go -C platform run ./internal/buildtool framework-inputs verify` and `go -C platform run ./internal/buildtool framework-inputs version`. All 232 inputs verified. Independently checked wrapper, embedded starter and JSLT hashes, Framework pin and the deployed fixture class bytes.
- PASS — `mvn -o --batch-mode --no-transfer-progress '-Daether.offline.protocols=file' -s "$offline/settings.xml" "-Dmaven.repo.local=$offline/repository" -f "$reactor/pom.xml" -pl engine -am '-Dtest=InvocationCutoverTest,PublicationGenerationTest,PublicationControllerTest,MissionLifecycleTest,ObservabilityRestIntegrationTest,ConsoleRestFixtureCorpusTest' '-Dsurefire.failIfNoSpecifiedTests=false' verify`. All 47 selected Java tests passed in an independent offline reactor.
- PASS — `go -C platform test -p 2 ./internal/cloudbackend -run '^(Test(Publish|Restart)(Confirmation.*|QueueDeadline|PublicationQueue|PublicationIntegration|Observation)|TestPublication(DispatchPersistence|RequestIntegration|Recovery.*)|TestRestartRealJavaIntegration|TestPublishCapturedInputsIntegration|TestReviewedPublicationIntegration|TestPostgresExplicitValidation.*|TestRetainedPack.*|TestApplication(Lifecycle.*|RequestsAdmissionIntegration|OperationsLog.*))$' -count=1 -v` in 113.559s. `go -C platform test -p 2 ./... -count=1` passed with the Cloud backend package finishing in 161.634s.
- FAIL — `go -C platform test -p 2 -race ./internal/cloudbackend -run 'Test(PublicationRecovery|Restart|ApplicationLifecycle|ApplicationRequestsAdmission|ApplicationOperationsLog|RetainedPack|ReviewedPublication)' -count=1` reached an isolated database drop timeout after the placement assertion. PASS with `-parallel 1` in 81.054s, without source changes.
- FAIL — `go -C platform test -p 2 ./internal/cloudbackend -run '^Test(Invoke|Stage|Publish)OutboundDeadline$' -count=1 -v -timeout=9m` reached an isolated database drop timeout after the refused-connection assertion. PASS with `-parallel 1` and `-timeout=12m` in 448.226s, without source changes. Both timing flags were set. The Invoke unknown outcomes took about 75s, and the first original-identity refresh occurred 4.004s after a dropped reply and 29.999s after a silent Publish.
- PASS — `go -C platform run ./internal/buildtool build-cloud`, `go -C platform run ./internal/buildtool build`, `./platform/build/loomspan-cloud.exe --version`, `./platform/build/loomspan-console.exe --version`, and `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` with Go 1.26.5, Node 24.18.0 and npm 12.0.2.
- PASS — From `platform/`, `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -OpenSsl C:/msys64/mingw64/bin/openssl.exe` with `-PhaseTwoLifecycle`, `-PublicationRecovery`, and `-MissionTimeoutRollout`, followed by the ordinary mode without a selector. The rollout independently verified 90s, 120s and 55s live ingress budgets. Each emitted completion and cleanup. The ordinary mode accepted the 20,971,520-byte paced upload in 69.375s, observed the 75.073s lost response with one Java dispatch, and verified the finalized trace across both mounts and successful invocation after JVM replacement.

## Residual Risks and Optional Developer Checks

Hosted CI and platform packages require developer synchronization and dispatch. The previously designated Longhorn, cert-manager, and multi-node checks retain their environment prerequisites. Real sign-in and the manual walkthrough remain scheduled later in the roadmap. The [implementation handoff](../implementation/PR-2.2.12-verify-phase-two-lifecycle.md#previously-deferred-configured-environment-checks) records them.

## Disposition

`clean`. The review document is the only ticket artifact written in this context.
