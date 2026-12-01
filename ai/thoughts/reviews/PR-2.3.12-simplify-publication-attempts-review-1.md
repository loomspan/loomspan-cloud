# PR 2.3.12 Code Review — Cycle 1

## Scope and Repository State

- Reviewed the Full 5-Step Pipeline change against merge base `5397ee5db3d36e8826a85163b34e13e082ec4612`. At review start, `main`, `origin/main`, and the merge base matched, and the index was clear. The seven pre-existing roadmap, API, and phase edits and the new ticket supplied governing intent.
- Reconstructed the complete working diff and included the untracked migration 12, research, implementation plan, and testing plan. Traced REST and MCP entry points, application authorization and lifecycle, admission and commit resolution, Java exchange and authenticated observations, persistence, startup classification, restore, receipt and status reads, ZIP retention, browser rendering, and the Kubernetes fixture.

## Findings

No actionable findings remain after the fixes below.

## Findings Resolved in This Context

### [P1] Keep a first pending Publish in the replacement restore plan

- Location [Restore namespace selection](../../../platform/internal/cloudbackend/publication_recovery_store.go#L9) and [restore decision](../../../platform/internal/cloudbackend/publication_recovery.go#L127).
- A first Publish can receive Java's acknowledgement before the engine is replaced and commit its receipt and current pointer after replacement connects. The original restore plan enrolled only applications with a current pointer. The namespace would remain unserved on the replacement until another recovery pass or an explicit Manager action.
- The regression held an admitted, dispatch-marked first receipt open while the replacement restored a later namespace. After the first receipt committed, the initial implementation never restored its version. The retained plan now tracks active namespaces with a current pointer or pending attempt. If the first current pointer is still absent, recovery waits while either condition holds and sends only a durably confirmed ZIP and version. It preserves independent progress for the later namespace.

### [P2] Send the HTTP/1.1 busy response before draining an unused Publish body

- Location [REST publication result](../../../platform/internal/cloudbackend/publication_rest.go#L65).
- The busy check returned before body decoding in the handler, but Go's HTTP/1.1 server read the unread body while writing the response. An authorized caller that sent request headers before its body could wait for the ordinary route timeout instead of learning the active ID. The existing response-recorder test could not detect the server behavior.
- An authenticated loopback request supplied headers with the valid body's length and deferred the body until the reply. The initial implementation timed out. Busy HTTP/1.x responses with a body close the connection so Go sends the response without draining that body first.

### [P2] Update the deployed Phase 2 lifecycle and recovery evidence

- Location [Phase 2 lost Java reply case](../../../platform/deploy/k3s/phase1-acceptance/verify.py#L955), [offline log assertions](../../../platform/deploy/k3s/phase1-acceptance/verify.py#L1067), and [fixture README](../../../platform/deploy/k3s/phase1-acceptance/README.md#L74).
- The Phase 2 lifecycle mode still expected a same-JVM Restart with its Java reply withheld through the exchange deadline to succeed. That mode and its expected log outcome would fail against the documented receipt contract. The recovery README still advertised queues and late confirmation. Its after-marker case also depended on when asynchronous same-JVM restore sampled the original generation relative to release of the gate.
- The lifecycle mode now checks the 502 terminal receipt, the unchanged last confirmation, stable reads, and the corresponding outcome event. The after-marker boundary rejects the original gated write after classification and verifies the receipt stays unknown. The separate lost-reply boundary still holds a candidate after Java applied it and verifies durable-current restore on replacement. The README describes these cases.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One Manager slot per application across REST and MCP, permission and lifecycle before busy, no work on overlap, process owns disconnected attempts | Shared `RuntimeState` checks, fast lookup plus locked admission, and backend-owned `runAttempt` | `TestCloudMCPPublicationBusyIntegration` covers both directions, both operations, request cancellation, lower role, Deleting, independent applications, and single receipt/log/dispatch. The REST loopback case covers deferred bodies. | Implemented |
| Reviewed selection, staging and fresh validation, known outcomes, atomic Publish and acknowledged same-version Restart | Selection and retention remain under the application lock. Dispatch preserves existing preflight and marker order. `record` commits Publish outcome and pointer together. `confirmRestart` bounds authenticated same-JVM evidence. | Reviewed-pack, input, placement, PostgreSQL transaction, real Java, and Restart observation/deadline tests | Implemented |
| Terminal unknown immediately after a lost reply or after the bounded acknowledged-Restart confirmation, stable reads and browser status, no replay | Single terminal update; REST 502 and structured MCP error; status reads and browser label preserve the last confirmation | Definite/ambiguous transport and real outbound timing tests, Restart fake-time confirmation, MCP by-ID/latest, application lifecycle history, Vitest and browser fixture | Implemented |
| Startup closes either interrupted state; fresh Manager admission, durable-current restore, and release of retention and management holds | Startup classifies on the durable dispatch marker before publishing runtime state. Restore reserves under the same row lock as Manager admission and uses only the current successful origin. The outstanding predicate includes pending rows. | Child-process interruption, migration from legacy rows, restore/Manager races in both orders, first-Publish recovery regression, replacement restoration despite observed B, locked retained-ZIP removal, and Deleting guard | Implemented |
| Browser administration controls and Phase 4 deletion and trimming milestones | The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [Phase 3 API contract](../future/phase-3-api.md#packs-publication-and-settings) govern browser delivery. [Phase 4](../phases/go-backend-phase-4-diagnostics-and-deletion.md) owns the production Delete and pack-trimming entry points. | Browser status tests, seeded Deleting, outstanding predicate, and locked ZIP-retention integration | Implemented within the delivery milestones |

## Active Project Guardrails

- No project-specific design guardrails are recorded. Checked the platform's prompt and data fidelity rule against receipt diagnostics, application permission boundaries, and operations logging. Checked the single pre-release wire contract across Go, MCP, TypeScript and current fixtures.

## Open Questions and Assumptions

- The checked-in deployment uses one Go replica and Recreate. The restore claim remains process-local under that topology, and the Postgres slot remains the durable Manager admission predicate.

## Verification Results

- FAIL before restore fix — `go test ./internal/cloudbackend -run '^TestPublicationRecoveryIncludesFirstPendingPublish$' -count=1 -v` — replacement restored the sentinel and never restored the newly confirmed first publication.
- PASS after restore fix — `go test ./internal/cloudbackend -run '^TestPublicationRecoveryIncludesFirstPendingPublish$' -count=3 -v` — all three replacement passes restored the first publication in the original session.
- FAIL before HTTP/1.1 fix — `go test ./internal/cloudbackend -run '^TestPublicationRESTBusyBeforeReadingInput$' -count=1 -v` — the authenticated loopback read timed out before the busy response reached the client.
- PASS after HTTP/1.1 fix — `go test ./internal/cloudbackend -run '^TestPublicationRESTBusyBeforeReadingInput$' -count=3 -v` — the signed, headers-first request received all three busy responses without sending its body.
- PASS — `go test ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed|RetainedPack|ApplicationLifecycle|CloudMCP.*(Pack|Publish)|PostgresMigration|ApplicationOperationsLog' -count=1` — baseline focused suite passed before fixes using the disposable PostgreSQL and pinned Java fixtures.
- PASS — `go test ./... -count=1` — the full Go suite passed after the restore fix, with disposable PostgreSQL and the pinned Java artifact. The later HTTP/1.1 change also passed the targeted race suite below.
- PASS — `go test -race ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed' -count=1` — passed with cgo, MSYS2 GCC, disposable PostgreSQL, and pinned Java after the restore fix.
- PASS — `go test -race ./internal/cloudbackend -run 'TestPublicationRESTBusyBeforeReadingInput|TestCloudMCPPublicationBusyIntegration|TestPublicationRecoveryIncludesFirstPendingPublish' -count=3 -v` — all three concurrency regressions passed repeatedly on the final source.
- PASS — `go test ./internal/cloudbackend -run 'Test(PublishOutboundDeadline|PublishRealJavaIntegration|RestartRealJavaIntegration|PublicationRecoveryRealJava|StageRealJavaIntegration)$' -count=1 -v` — ran with the opt-in outbound deadline enabled. All five tests ran, including four pinned Java tests. The four-second lost reply returned in 4.056 seconds, and a silent Publish returned at the 30-second outbound deadline.
- PASS — `npm.cmd run typecheck` and `npm.cmd test` — all 642 Vitest tests passed.
- PASS — `npm.cmd run test:e2e -- e2e/cloud-applications.spec.ts` — the loopback Chromium case passed.
- PASS — `python -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"`, `python platform/deploy/k3s/phase1-acceptance/verify.py --help`, and `git diff --check`.
- FAIL on an intermediate fixture — `go run ./internal/buildtool verify` — the new wire test supplied a duplicate Bearer prefix. The test now sends the existing fixture's complete Authorization header. With correct authentication, the regression failed when the response fix was disabled and passed with it enabled.
- FAIL on the first rerun — `go run ./internal/buildtool verify` — Windows denied the existing offline pack-history fixture's temporary-directory rename. The final wire test passed in that run. The failing rename is unchanged and the earlier focused and full Go suites passed it.
- PASS — `go test ./internal/cloudbackend -run '^TestRetainedPackHistoryIntegration$' -count=5` — the complete pack-history test passed all five repetitions on the final source without edits to the rename fixture.
- PASS on final source — `go run ./internal/buildtool verify` — rerun completed with the disposable PostgreSQL fixture, pinned Framework inputs and cached npm dependencies. The pinned Java and real outbound deadline cases ran separately above. The installed npm launcher reported a Node version warning during package installation.

## Residual Risks and Optional Developer Checks

- The deployed `--phase-two-lifecycle` and `--publication-recovery` Kubernetes scenarios require a configured, explicitly authorized isolated environment. They were not run. The local PostgreSQL, loopback HTTP, and pinned Java suites cover the receipt and restore boundaries independently of the deployment.
- The roadmap permits an explicit retry to overlap delayed work Java already received after a lost reply.

## Disposition

- `fixes-applied`
