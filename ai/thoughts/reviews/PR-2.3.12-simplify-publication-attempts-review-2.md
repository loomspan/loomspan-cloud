# PR 2.3.12 Code Review — Cycle 2

## Scope and Repository State

Reviewed the full ticket-scoped change against `5397ee5db3d36e8826a85163b34e13e082ec4612`, the common tip of `main` and `origin/main`. The index was empty. The scope included 30 tracked platform files, the untracked migration `00012_publication_attempts.sql`, and the ticket's research and plans. The seven pre-existing contract and phase edits and the untracked ticket supplied governing intent. This cycle used the developer-selected Full 5-Step Pipeline.

Traced both mutation endpoints and the MCP tools through Manager and lifecycle checks, the fast busy lookup, the application-row-locked admission, the durable dispatch marker, engine exchange, outcome commit, and receipt reads. Reviewed shutdown, caller cancellation, reconnect and restore ownership, retained ZIP protection, operation logs, browser outcomes, and the disposable Kubernetes fixture. The one-replica `Recreate` backend deployment supports the process-local restore claim. Postgres serializes Manager admissions and retains interruption evidence.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| One slot across Publish and Restart, with authorized immediate conflict, no extra work, disconnect ownership, and namespace independence | `application_operations.go:95`, `publication_store.go:160`, `publication_store.go:196`, `publication.go:63`, `publication_rest.go:65`, `mcp_pack_tools.go:121` | `TestCloudMCPPublicationBusyIntegration` checks both directions between REST and MCP, the incumbent ID, caller denial, Deleting, cancellation, one acceptance, and another application's Publish. `TestPublicationRESTBusyBeforeReadingInput` holds a real HTTP/1 upload body open. | Implemented |
| Reviewed Publish, staging and validation, known failures, and atomic current publication | `publication_store.go:196`, `publication.go:112`, `publication_store.go:427`. The same Postgres transaction updates the pending receipt and current Publish pointer. A retry reads an already committed terminal receipt. | Reviewed and retained-pack integration checks, `TestPublishCapturedInputsIntegration`, `TestPublicationRequestIntegration`, `TestPublicationRetriesOnlyOutcomePersistence`, and `TestPublishOutboundDeadline`. The atomicity test forces the current-pointer update to fail and verifies the receipt stays pending. | Implemented |
| Restart requires a confirmed origin, reuses its ZIP and version, and needs bounded same-JVM evidence after acknowledgment | `publication_store.go:211`, `publication.go:148`, `publication.go:265`, and `publication.go:282` | `TestRestartPublicationIntegration`, `TestRestartConfirmation`, `TestRestartObservation`, and `TestRestartRealJavaIntegration`. The virtual clock exercises evidence within the deadline, at the deadline, and after it. | Implemented |
| Terminal unknown on possible dispatch or elapsed Restart proof, with durable results across interfaces and no later rewrite | `publication.go:92`, `publication.go:282`, `publication_store.go:50`, `publication_store.go:427`, `mcp_pack_tools.go:121`, `ApplicationManagementPage.tsx:161` | `TestPublicationLostReplyEndsImmediately`, `TestApplicationLifecycleHistoryIntegration`, `TestCloudMCPPublicationBusyIntegration`, and `TestRetainedPackUnknownOutcomeIntegration`, plus the browser workspace and Playwright fixtures. The real exchange test also verifies a socket close yields 502 immediately. | Implemented |
| Startup closes interrupted receipts, preserves upgraded receipt identity, and restores durable A after possible B | `migrations/00012_publication_attempts.sql`, `startup.go:150`, `publication_recovery_store.go:37`, `publication_recovery.go:127`, `publication_recovery.go:247` | `TestPublicationDispatchPersistence`, `TestPublicationRecoveryProcess`, `TestPostgresMigrationIntegration`, `TestPublicationRequestIntegration`, `TestPublicationRecoveryIncludesFirstPendingPublish`, `TestPublicationRecoveryRestoresCurrentAfterLostReply`, and both restore claim recheck tests. The replacement test observes B on the original JVM and records only A being restored. | Implemented |
| Release terminal attempt's protective holds while preserving current ZIP and Delete lifecycle rules | `publication_store.go:36`, `publication_store.go:297`, and the Deleting checks in `application_operations.go:21` and `staging.go:62` | Real fixture ZIP removal through the locked predicate in `TestPublicationRequestIntegration` and lifecycle denial in the cross-interface test. Phase 4 supplies production Delete and trimming entry points. | Implemented |

## Active Project Guardrails

- The design lens records no active guardrails. The root `AGENTS.md` requires shared behavior under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces). The same operations serve REST and MCP, and the browser consumes the shared status. Controls remain scheduled by the [Phase 3 administration interface contract](../future/phase-3-api.md#packs-publication-and-settings).
- `platform/AGENTS.md` permits this pre-release wire change and requires diagnostic fidelity and explicit access boundaries. The change preserves known engine rejection diagnostics, gates receipt reads and busy identity disclosure, and uses one current status vocabulary across Go and TypeScript. The migration converts earlier stored data to the new vocabulary.

## Open Questions and Assumptions

- No product decision is open. The implementation relies on the repository's single Full Cloud backend replica and follows the contract's ordering limit for delayed Java work after a lost reply.

## Verification Results

- FAIL, then PASS on retry — `go test ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed|RetainedPack|ApplicationLifecycle|CloudMCP.*(Pack|Publish)|PostgresMigration|ApplicationOperationsLog' -count=1` — the initial run hit Windows `Access is denied` at the existing pack-root rename assertion. The full focused rerun passed.
- PASS — `go test ./internal/cloudbackend -run '^TestRetainedPackHistoryIntegration$' -count=5 -v` — all five isolated reruns passed, including the mount rename. The fixture had disconnected placement well before the rename, and the pack-read paths close their handles before returning. Review found no ticket-scoped path holding the pack root at the assertion.
- PASS — `go test -race ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed' -count=1` — used `CGO_ENABLED=1` and the MSYS2 compiler.
- PASS — `go test ./... -count=1` — complete platform suite with local PostgreSQL and the pinned Java fixture.
- PASS — `go run ./internal/buildtool verify` — verified locked npm install, typecheck, frontend coverage, asset generation, and Go tests. The installed Windows npm launcher reported a Node version warning. Direct reruns below used the pinned Node version.
- PASS — `go test ./internal/cloudbackend -run '^Test(PublishRealJavaIntegration|RestartRealJavaIntegration|PublicationRecoveryRealJava|StageRealJavaIntegration)$' -count=1 -v` — all four tests ran with the pinned Java engine.
- PASS — `go test ./internal/cloudbackend -run '^TestPublishOutboundDeadline$' -count=1 -v` with `LOOMSPAN_TEST_STAGE_DEADLINE=1` — exercised pre-send refusal, mid-exchange reply loss, and the 30-second exchange limits.
- PASS — `npm.cmd test -- src/cloud/CloudApplicationWorkspace.test.tsx` — 12 tests.
- PASS — `npm.cmd run typecheck` and `npm.cmd test` — all 642 tests passed.
- PASS — `node 'C:/Program Files/nodejs/node_modules/npm/bin/npm-cli.js' run typecheck` and `node 'C:/Program Files/nodejs/node_modules/npm/bin/npm-cli.js' test` — repeated both checks with Node 24.18.0 and npm 12.0.2 after finding that the installed npm launcher selects its own Node 24.22.1.
- PASS — `npm.cmd run test:e2e -- e2e/cloud-applications.spec.ts` and `node 'C:/Program Files/nodejs/node_modules/npm/bin/npm-cli.js' run test:e2e -- e2e/cloud-applications.spec.ts` — one Chromium fixture using the local Console binary built after the browser change, repeated with the pinned Node version.
- PASS — `python -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` and `python platform/deploy/k3s/phase1-acceptance/verify.py --help`.
- PASS — `git diff --check`.

## Residual Risks and Optional Developer Checks

- The deployed `--publication-recovery` and `--phase-two-lifecycle` modes were not run. Both require an explicitly authorized disposable K3s environment. The local tests exercised the receipt, commit, crash, and replacement-engine boundaries, while syntax and help checks covered safe entry to the maintained script.
- An ambiguous Java exchange can leave work running on the old engine as a subsequent Manager attempt starts. The contract explicitly allows this ordering. A replacement engine uses durable current intent.

## Disposition

- `clean`
