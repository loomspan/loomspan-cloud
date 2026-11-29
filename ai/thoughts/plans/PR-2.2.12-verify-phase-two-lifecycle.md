# Deployed publication lifecycle implementation plan

## Overview

- [PR 2.2.12](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md)
- [Codebase research](../research/PR-2.2.12-verify-phase-two-lifecycle.md)
- Finish Phase 2 with repeatable signed REST acceptance using the current Full Cloud binary, Traefik ingress, PostgreSQL, and the pinned Java engine. Build both supported binaries from the checkout and record the final results.

## Current State

- `platform/deploy/k3s/phase1-acceptance/verify.py` creates a disposable local node using cached images, validates provenance, and deploys the repository ingress and workload manifests. Its `mission_timeout_rollout` proves rollout budgets and publishes fresh generations after restart. Its `publication_recovery` verifies real interruptions, exact original exit for Restart, and missed exit for a candidate Publish. `walkthrough` verifies the original Cloud path and trace access after a replacement.
- `PublicClient.request` exposes status, decoded JSON or raw bytes, and elapsed time. The combined acceptance needs response headers and a client connection closed after confirmed admission but before consuming the response. `Fixture.route`, `snapshot`, `engine_log`, and scoped SQL/PID helpers provide independent runtime and database witnesses.
- `MilestoneExecutorConfiguration` already emits the exact slow-admission marker. `PublicationGenerationTest` prepares the real OpenAI connection and exercises an imported HTTP test executor using consumer generation configuration. `TestPublishCapturedInputsIntegration` loads the locked worked documents and binds the authored `executor-config.sales` key to the exact assigned Cloud namespace. Neither test exercises worked values through deployed replacement. [Research inventory](../research/PR-2.2.12-verify-phase-two-lifecycle.md#existing-tests-and-fixtures)

## Desired End State

One additional local acceptance mode exercises two private namespaces through timeout cutover, installation restart, worked variable capture, reviewed Publish, lost response lookup, request admission, audit and offline transfer. Final-checkout recovery tests demonstrate real interruption and original JVM exit for both candidate Publish and Restart. Exact clock and failed-restore proofs also come from focused native tests. Record commands, pinned provenance, outcomes and any deferred environment observations in the implementation handoff.

## Scope

### In scope

- Extend the existing PowerShell/Python disposable runner and test-only Java fixtures. Correct any in-scope defect demonstrated by the integrated tests. Rerun final-checkout native, Java, ingress and build verification.
- Record exact acceptance evidence and cross-ticket deferral disposition in `ai/thoughts/implementation/PR-2.2.12-verify-phase-two-lifecycle.md`.

### Out of scope

- Hosted CI/release, designated external installer/storage/cert-manager verification, real Supabase sign-in, and the post-Phase-4 manual walkthrough. Previous ledgers identify these prerequisites. There is no configured approved external cluster for this run.

## Active Project Guardrails

The design lens records none. Use the existing Cloud APIs and exact Framework pin. Reuse the fixture with the local Docker endpoint and generated signed-owner/TLS credentials. Keep fixture-only evidence in test classes. Use synthetic fixture values as observations and keep actual credentials out of artifacts and process output. Apply scoped Git and environment boundaries from the developer.

## Impact and Risk Analysis

- A fixture can pass against a stale wrapper/classes or an unintended ingress route. Verify pin, embedded starter and current test sources, then read the live priority-200 router at both capacity settings.
- A client start timestamp does not establish Java admission. Use an additional executor marker before mutating configuration. Tie timeout failures to matching Java and REST sessions, the retained ONERROR trace and the authenticated serving timeout.
- The durable current pointer, live Java version, latest acceptance and an older receipt can move independently. Observe all four at recovery boundaries. Prove automatic restore using the same version and history without allocating a new Manager request.
- Fixture readiness and Java engine observation have different timing. Wait for signed readiness and then an authenticated observation of the intended JVM/generation before invoking. Retry only observational requests and explicitly defined fixture setup operations. A mutation or invocation that might have reached its destination requires its own evidence.

## Implementation Approach

Add `-PhaseTwoLifecycle` and `--phase-two-lifecycle` to `verify.ps1` and `verify.py` alongside the existing mutually exclusive modes. Use the same fixture deployment, production routes and signed issuer. Keep recovery process interruption in `publication_recovery` and exact clocks in the native Go suites. The new combined lifecycle should exercise interactions absent from these suites without reproducing their entire matrix.

For worked variables, extend the existing milestone host with the test-only imported HTTP executor and add Java evidence for its built provider connection. A real externally hosted provider cannot establish a deterministic local test for the locked authored pack. The fixture can inspect the same prepared generation properties and real `ExecutionRuntime.connection("primary")` exercised by `PublicationGenerationTest`, then invoke the actual imported executor through signed ingress. An unrouted public fixture endpoint or production diagnostics expansion adds no evidence here.

## Phase 1 — Deployed timeout and signed lifecycle

### Changes

- [x] `platform/deploy/k3s/phase1-acceptance/verify.py` and `verify.ps1` — add the mode, initialize it with a 15s default and 60s maximum, and enable fixture publication instrumentation for this mode. Extend the single `PublicClient.request` result and update existing destructuring/indexing as needed to assert response headers. Add a bounded TLS request gate for closing the public response after actual Java entry and before receiving the request ID. Preserve ordinary HTTPS certificate and bearer checks. Reuse the existing one-exchange Java gate rather than adding a Cloud fault path.
- [x] In `phase_two_lifecycle`, create two signed applications and publish the echo pack on each on the same JVM. Verify distinct private namespaces and authenticated 15s/50s active durations, 90s live Invoke read/write budgets, failure of the inherited slow call and success of the overridden slow call. Use a fresh `MILESTONE_EXECUTOR_STARTED slow` count to prove admission of another 33s call before clearing the override. Read signed status with `override: null, effective: "15s", active: "50s"`. Restart that application and verify the same durable version with a different generation and 15s active. Check the original call returns successfully and a new slow call fails at 15s.
- [x] Exercise a rejected over-maximum edit with a valid 50s selection already saved. Verify status keeps 50s. Restart the installation using the existing mounted-config inspector and workload stop/deploy sequence at 15s default and 25s maximum. Read 55s live Invoke read/write budgets. Wait for automatic restore to reproduce the original version on a new JVM without issuing Stage, Publish or Restart. Status must pair the preserved 50s override and `aboveMaximum: true` with a 25s maximum, effective and active duration. Confirm the capped slow call fails around 25s, then save a lower override and clear it, distinguishing subsequent saved settings from the existing active duration.
- [x] In the same fixture, stage reviewed A and newer B. Verify the exact stale-selection warning allocates no receipt and B remains staged while confirming and publishing A. The signed status, latest-operation and by-ID reads must recover the accepted A from a deliberately closed public connection. Match version/receipt/current-staging selectors and original ZIP digest against independent evidence. Use the underlying publication gate to hold the response until the connection is closed, then release it and wait for durable success.
- [x] Prove requests-disabled admission with an actual admitted echo call using the marker. A new signed request receives the 503 reason and no `Retry-After`; Java has no corresponding invocation. Repeat the setting to prove a no-op and use ordinary signed Restart or other in-scope management during disabled admission. Re-enable and verify ordinary eligibility and success. Tie the disabled and enabled history to one effective event each.
- [x] Deliberately withhold a Java Restart reply after the replacement generation is installed, using the existing `publish after` gate. Leave the JVM running past the 30s exchange deadline, prove the new generation on that JVM, and verify the same-version signed Restart confirms under one original receipt and one Java dispatch. This establishes the same-JVM lost reply separately from the caller disconnect and JVM exit scenarios.

### Automated verification

- [x] From `platform/`, run `pwsh -NoProfile -File ./deploy/k3s/phase1-acceptance/verify.ps1 -EngineJar $engineJar -PhaseTwoLifecycle -OpenSsl C:/msys64/mingw64/bin/openssl.exe`. Require structured evidence for both timeout budgets and generations, the retained old admission, automatic same-version restore, signed lost response recovery, new-call rejection, and cleanup.

## Phase 2 — Worked values, history and deployed recovery

### Changes

- [x] `execution-engine/src/test/java/ai/loomspan/cloud/engine/fixture/MilestoneExecutorConfiguration.java` — add an opt-in `@SkillExecutor(namespace="milestone-host", name="http", config="targets")` in the existing test profile and publish matching host executor configuration in that mode. Read the target map from `SkillExecutorInvocation.consumerExecutorConfig()` and the path from `skillConfig()`. Verify regional header, nested region, accepted content type, configured fixture URL and authored path via a deterministic result. Add a test-only bounded gate if needed to hold one worked call after Java entry until the same-version Restart commits. Return its originally captured values after release.
- [x] In a test-only evidence class under the same `fixture/` path or in `MilestonePublicationEvidence`, use `SkillGenerationManager.namespaceSnapshots` and `active` after a successful engine Publish to witness the same active generation's non-null `ExecutionRuntime.connection("primary")`, OpenAI driver, region and expected synthetic key. Correlate this observation to the authenticated namespace, generation and publication version after Publish, Restart and restore. Keep this observation opt-in with the worked scenario. No upstream provider requests are needed, and no evidence claims an external call.
- [x] `verify.py` — build namespace ZIPs from `.framework-inputs/loomspan-variable-fixtures/worked/` using the existing Go test's single `executor-config.sales` key substitution to bind the assigned namespace. Qualify the skill's executor to the public test import, following the existing real Java generation test. Preserve all variable markers and all other authored bytes. Include the companion metadata expected by Stage. Read `expected.json` for the names and the six authored paths, adjust only the namespace path component, and assert signed missing-variable feedback against them before setting values. Save distinct values through signed REST and verify both provider and executor evidence. Replace a value in one namespace, Restart the same version, and demonstrate the old admitted call, new generation and untouched other namespace. Replace the JVM and verify both worked versions and both sets of values again. Use `TestPublicationRecoveryRealJava` for the isolated failed-restore-and-repair branch with two real JVMs.
- [x] With Java offline before its replacement, verify signed staged and published downloads by their exclusive selectors, body/headers and original bytes from both ZIPs, independent current markers and retained validation. Read the authorized operations log during the lifecycle. Assert committed push provenance, acceptance/outcome under matching IDs, one event per effective toggle, and exact variable fields including name and action. A second signed owner receives the ordinary inaccessible-app response. Match append order and ensure the engine-offline read remains available. Existing native tests cover injected append failure and timing-free negative cases.
- [x] In `publication_recovery`, extend the existing exact-container-exit branch with a candidate Publish as well as the existing same-version Restart. For each, gate the engine exchange and prove the dispatch marker's original container/JVM, then use the existing scoped kill and wait for genuine exit evidence. Record the original by-ID unconfirmed outcome and closure, latest acceptance, durable current and signed invocation of the restored version. Check holds stay released across Go restart. Preserve the separate missed-exit case with its holds intact. Reuse existing before-marker, after-marker, queued successor, later success and later failure scenarios. Record the transition evidence rather than conflating the original target and restored version.
- [x] `platform/deploy/k3s/phase1-acceptance/README.md` — document the new mode, its local scope, worked provider/executor evidence, imports and expected outputs. Update the old replacement note to link the new closeout evidence.

### Automated verification

- [x] Compile modified fixture classes in the offline pinned reactor and verify the adjacent `pinned-framework.json`. Run the new lifecycle, ordinary walkthrough, timeout rollout, and extended recovery modes with the same pinned wrapper and final sources.
- [x] Rerun `TestPublicationRecoveryRealJava`, `TestPublishCapturedInputsIntegration`, `TestReviewedPublicationIntegration`, signed status/admission, pack/history/log and queue tests against disposable PostgreSQL as applicable.

## Phase 3 — Final builds and evidence

### Changes

- [x] Build `platform/cmd/loomspan-cloud` and `platform/cmd/loomspan-console` using their canonical buildtool commands and confirm both version outputs match the verified direct Framework POM. Keep native toolchain and locked frontend dependencies exact. Run the configured broad Go suite with disposable PostgreSQL and the rebuilt wrapper, including targeted clock opt-ins. Validate pinned Java coverage and the relevant Chromium namespace case on final source.
- [x] `ai/thoughts/implementation/PR-2.2.12-verify-phase-two-lifecycle.md` — record actual commands, inputs, results and evidence for all six criteria. Link exact queue-clock assertions and results to PR 2.2.8. Record specific observed original receipt, latest operation, durable current and live Java version for each required interruption and ordering case. Distinguish hosted jobs and the unchanged designated-environment deferrals from local evidence.

### Automated verification

- [x] `go -C platform run ./internal/buildtool framework-inputs verify`, `go -C platform run ./internal/buildtool build-cloud`, `go -C platform run ./internal/buildtool build`, `./platform/build/loomspan-cloud.exe --version` and `./platform/build/loomspan-console.exe --version` succeed with the same pin.
- [x] `go -C platform test ./... -count=1`, focused Go `-race`, the opt-in real exchange clocks, the scoped pinned Maven suites and `npm --prefix platform/web run test:e2e -- namespace-publications.spec.ts` pass. Use the exact command and environment matrix in the testing plan.

### Optional developer checks

- [x] Carry forward the hosted CI/package jobs awaiting developer synchronization and dispatch, the prior Longhorn/cert-manager designated environment ledgers, and the scheduled post-Phase-4 manual acceptance. Report these as pending with their prerequisites and cite the prior handoffs.

## Test Strategy

Use local ingress for lifecycle interactions and real process/JVM boundaries. Reuse native signed Go integration for failure injection, authorization interleavings and exact timers. Use pinned Java cutover and generation suites to corroborate admitted versus in-transit behavior. The companion testing plan identifies exact assertions and commands.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Timeout and in-flight application Restart | Lifecycle echo at 15s/50s, marker, null override, same-version Restart | Live signed requests, authenticated generations and retained timeout traces |
| Reject edit and lower cap with installation restart | Existing mounted-policy inspector and route probe, automatic restore | Live 90s/55s budgets, original 50s preserved, new 25s active, correction/clear |
| Worked substitutions, review, loss, interruptions and failed restore | Namespace-bound corpus, opt-in generation/HTTP evidence, reviewed A/B, recovery mode | Deployed isolation before/after Restart and JVM replacement, both dispatch sides, failed restore and repair on pinned real Java |
| Lost caller receipt, admission, audit and transfer | Client disconnect at real Java gate and signed status/by-ID, operations and ZIP routes | Original receipt, durable state, result and matching audit, header and byte witnesses |
| Both profiles build | Canonical buildtool and versions against verified pin | Native Full Cloud and Console-only binaries, Go/Java/Chromium results |
| Timing and durable/live matrix | Existing native clocks and extended deployed recovery | Exact 30/45/60/90s assertions, both operations across confirmed exit, later success/failure and explicit distinct outcomes |

## Risks and Rollback/Recovery

The lifecycle and recovery scenarios manipulate only their uniquely identified fixture resources. Bounded waits, scoped kill helpers and cleanup keep reruns disposable. Verify the current phase and capture safe observations before retrying when a timing test fails. Resolve demonstrable product bugs in the failing path with a focused regression. Scope the handoff to verified observations.

## References

- [Phase 2 completion evidence](../phases/go-backend-phase-2-publication-lifecycle.md#completion-evidence)
- [Phase 2 REST contract](../future/phase-2-rest-api.md)
- [Application variable conformance](../future/application-variable-conformance.md)
- [Cross-phase verification](../future/go-backend-roadmap.md#verification-across-phases)
- [Restart timing handoff](../implementation/PR-2.2.8-restart-published-applications.md#verification)
- [Deployed recovery handoff](../implementation/PR-2.2.9-recover-intended-publications.md#deployed-recovery-evidence)
