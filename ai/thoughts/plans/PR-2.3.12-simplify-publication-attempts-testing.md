# Publication Attempts Testing Plan

## Change Summary

Verify single-slot Publish and Restart through shared operations, REST, MCP, Postgres, engine exchange and existing browser status. The [ticket](../tickets/PR-2.3.12-simplify-publication-attempts.md), [research](../research/PR-2.3.12-simplify-publication-attempts.md) and [implementation plan](PR-2.3.12-simplify-publication-attempts.md) establish the scope. The design lens records no active project guardrails.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Authorization and concurrency | Busy result leaks a request ID or accepts a successor, or disconnect releases the first slot | Cross-interface authenticated overlap, blocked live engine and DB/log assertions |
| Receipt persistence and recovery | Late evidence rewrites a terminal row or interrupted work strands the slot or replays | Stored receipts across child process crash boundaries, later matching snapshots and replacement engine |
| Publication and Restart semantics | Input or validation behavior changes, current advances on a failure, or Restart accepts wrong JVM/generation | Existing reviewed/validation tests and targeted bounded confirmation cases |
| Retention and lifecycle | Unknown receipt holds an obsolete ZIP or blocks idle management, or Deleting loses its guard | Real pack deletion under the row lock, pending predicate and seeded lifecycle state |
| Public reads and rendered status | Latest, by-ID and browser conflate outcomes or overwrite last confirmed publication | REST/MCP read parity and browser workspace tests |

## Existing Coverage and Environment Constraints

`publication_test.go`, `restart_test.go` and `publication_rest_test.go` supply fake journal, exchange and snapshot seams for deterministic unit checks. `restart_integration_test.go`, `reviewed_packs_integration_test.go`, `publication_recovery_integration_test.go` and `mcp_pack_tools_integration_test.go` supply ready-made signed REST/MCP callers, namespace rows and controllable loopback engine handlers. `publication_dispatch_integration_test.go` supplies the subprocess cut at both sides of the durable marker. `applicationclient/publication_test.go` checks one-shot and disposition behavior with loopback HTTP. `CloudApplicationWorkspace.test.tsx` uses Vitest and mock responses, and `web/e2e/cloud-applications.spec.ts` adds a Playwright browser fixture.

Use the orchestrator-provisioned disposable PostgreSQL 17 loopback fixture. The four `LOOMSPAN_TEST_PG*` environment variables are required. Each Go test suite makes its own `loomspan_test_*` child database and cleans it up. Never point these commands at an application database. The fixture needs a role that can create isolated test databases, and `LOOMSPAN_TEST_PGPASSWORD_FILE` must be an absolute local credential-file path. Temporary Docker fixture metadata and credentials belong outside source and are cleaned up by the orchestrator. The pinned real Java tests additionally need `LOOMSPAN_TEST_STAGE_ENGINE_JAR` set to the verified local artifact under `execution-engine/target` and `JAVA_HOME` set to Java 21. `staging_java_integration_test.go` loads the nearby milestone fixture classes. The full repository verify command installs locked npm dependencies and requires pinned Framework inputs. It may need an environment with authorized package cache or registry access.

## Failing Test First

- Name `TestCloudMCPPublicationBusyIntegration` (rename/adapt `TestCloudMCPQueuedPublishIntegration`).
- Type Go HTTP/MCP/Postgres integration.
- Location `platform/internal/cloudbackend/mcp_pack_tools_integration_test.go`.
- Arrange/Act/Assert — prepare two available revisions, gate the first REST Publish inside the fake engine, obtain its durable pending ID, and issue MCP Restart or Publish under a bounded caller context while the gate stays closed. Require a structured busy tool error naming that ID and unchanged receipt/dispatch counts.
- Expected pre-fix failure — the second call creates a successor receipt and waits until the test's short deadline. The synchronous busy receipt contract requires a response before the gate is released.

## Tests to Add or Update

### 1. `TestCloudMCPPublicationBusyIntegration` and shared/REST busy regressions

- Type Actual signed loopback requests and Postgres, with focused in-memory process ownership tests.
- Location `platform/internal/cloudbackend/mcp_pack_tools_integration_test.go`, `publication_test.go`, `publication_rest_test.go` and `application_memberships_integration_test.go` if the shared permission regression fits its existing coverage.
- Proves both directions across REST and MCP with Publish and Restart as incumbents. While either is active, REST returns 409 and MCP a structured tool error with `code`, `requestId` and `message`. Capture the incumbent via a Manager read. Assert the later call consumes no acceptance-order row, target version, write, fresh validation or log event. Cancel the first HTTP caller while the engine gate holds and repeat the conflict. Publish a second application before releasing the gate. After release, verify the first durable result and a new explicit retry. Repeat the attempted overlap as a lower-permission Caller and in a seeded `Deleting` lifecycle before any busy ID can be disclosed.
- Boundary isolation — block on channels driven by validated engine or SQL events and use a short outer test deadline to detect a hang. Never wait for expiry of the previous 90-second queue timeout. Keep app fixtures and auth sessions distinct.

### 2. Reviewed Publish, ordinary outcomes and bounded Restart

- Type Store, shared operation and loopback HTTP tests.
- Location `platform/internal/cloudbackend/publication_integration_test.go`, `reviewed_packs_integration_test.go`, `publication_inputs_integration_test.go`, `staging_integration_test.go`, `restart_test.go`, `restart_integration_test.go` and `publication_deadline_test.go`.
- Proves existing reviewed revision plus current-staged confirmation, already-published no-op, explicit staging/validation and fresh validation before Publish, selected ZIP and variable/settings behavior, durable stable known rejection and unsent diagnostics, and atomic receipt/current confirmation. After a known failure, current remains prior and a succeeding attempt can publish. Update queue-order tests to expect immediate same-slot conflict.
- Restart requires existing durable origin, sends the same ZIP and target version with current variables/settings, and succeeds only with authenticated same-JVM evidence. Include previously absent namespace appearing, unchanged generation, wrong version and replacement instance. An acknowledged Restart with no timely proof returns unknown after the confirmation budget and rejects late proof. A lost Restart reply returns unknown without waiting for a confirmation probe. Exercise real 30-second behavior if covered by the existing opt-in deadline fixture and use a controlled shorter deadline for routine tests. Partial DB commit retry reuses the classified outcome and must not resend an engine write.

### 3. `TestPublicationRecoveryProcess`, restore races and terminal receipt reads

- Type Real child process interruption, Postgres migration and replacement loopback engine.
- Location `platform/internal/cloudbackend/publication_dispatch_integration_test.go`, `publication_recovery_integration_test.go`, `publication_recovery_java_integration_test.go`, `database_integration_test.go`, `application_status_integration_test.go`, `pack_history_integration_test.go` and `operations_log_integration_test.go`.
- Proves runtime startup closes prior pending rows before accepting a new operation. Interrupt before and after the dispatch marker, with A current. Verify failed/503 and `Interrupted before dispatch` without marker, unknown with diagnostic for marked work, both terminal, neither replayed. Cover migration from prior versions containing `unconfirmed` rows, including prior engine-exit-marked rows and persisted confirmations. The prior receipt ID and provenance remain readable and no prior `unconfirmed` row remains in the new contract. If historical multiple pending rows exist, each closes independently and the first fresh attempt can proceed.
- Exercise B installed by the original engine after a possible-dispatch lost reply. While its receipt stays unknown, observe B on the original JVM and check the durable current remains A. Replace the engine and confirm one restore of A's ZIP and version, with no restore receipt, no B replay and no later historic rewrite. If either a Manager or restore currently holds engine-write ownership, the other must wait or defer in the same namespace. Include a Manager accepted just before restore claims its stale selection and inspect the validated write trace for serialization. Keep other namespaces independent.
- Validate REST 502 terminal unknown initially, REST by-ID GET 200, latest/status reads and MCP reads with the same diagnostic and target. The original success stays the last confirmation. Operation log records the unknown outcome once for the accepted ID. Verify pending protects a staged revision selected after a subsequent staging change, unknown releases that protection, and an independently current staged or published digest stays protected. Exercise removal while holding the existing row lock and prove the same pending predicate becomes idle after the terminal write. The [Phase 4 plan](../phases/go-backend-phase-4-diagnostics-and-deletion.md) owns the production Delete and automatic trimming entry points.

### 4. Browser latest-operation status

- Type Vitest and local Playwright fixture.
- Location `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` and `platform/web/e2e/cloud-applications.spec.ts`.
- Proves latest outcome can display `Outcome unknown` with its diagnostic and request identity alongside the independently rendered serving status and previous confirmation. Include existing pending and failed display evidence to distinguish the states. Use intercepted application status and pack responses, never a configured service.

### 5. Kubernetes acceptance source parity

- Type Python fixture source verification plus local integration coverage at the same boundaries.
- Location `platform/deploy/k3s/phase1-acceptance/verify.py` (`publication_recovery`).
- Proves the maintained recovery scenario no longer asserts queued receipts, 202 mutation results or historical success promotion. Keep concrete before-marker, possible-dispatch, busy, restore and no-rewrite cases. Check syntax and argument parsing without invoking the scenario. The deployed observation remains optional.

## Safe Verification Commands

- From `platform` with the disposable fixture, red test `go test ./internal/cloudbackend -run '^TestCloudMCPPublicationBusyIntegration$' -count=1 -v`.
- From `platform` with the disposable fixture, focused `go test ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed|RetainedPack|ApplicationLifecycle|CloudMCP.*(Pack|Publish)|PostgresMigration|ApplicationOperationsLog' -count=1`.
- From `platform` with the disposable fixture and pinned engine artifact configured, `go test ./internal/cloudbackend -run 'Test(PublishRealJavaIntegration|RestartRealJavaIntegration|PublicationRecoveryRealJava|StageRealJavaIntegration)$' -count=1 -v`. Confirm these tests run rather than skip.
- From `platform` with the disposable fixture configured and `C:\msys64\mingw64\bin` on `PATH`, set `$env:CGO_ENABLED = '1'` and run `go test -race ./internal/cloudbackend ./internal/applicationclient -run 'Publication|Restart|Reviewed' -count=1`.
- From `platform` with the disposable fixture configured, full safe Go suite `go test ./... -count=1`. Enable pinned local Java fixtures after their prerequisites are verified and record any environment-gated tests separately.
- From `platform/web`, focused `npm.cmd test -- src/cloud/CloudApplicationWorkspace.test.tsx`, related `npm.cmd run typecheck` and `npm.cmd test`, and `npm.cmd run test:e2e -- e2e/cloud-applications.spec.ts` with the repository's local Playwright browser installed. Check focused Vitest and typecheck independently if Playwright binaries are unavailable.
- From `platform`, standard `go run ./internal/buildtool verify` with the repository's pinned input and package dependency prerequisites.
- From repository root, syntax and CLI checks `python -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` and `python platform/deploy/k3s/phase1-acceptance/verify.py --help`. Use `git diff --check` for whitespace and inspect the complete diff for stale Manager queue and receipt assumptions.

## Optional Developer Checks

- Run the deployed `--publication-recovery` case only against an explicitly authorized isolated Kubernetes acceptance fixture with its disposable data, required pinned artifact, binaries and context. Local automated coverage exercises the receipt and restore rules without that configured environment.

## Exit Criteria

- [x] The first cross-interface test fails against current queue behavior while the original call is held.
- [x] Focused Go and browser tests pass and the complete safe Go and frontend suites pass. Record exact commands, any blocked prerequisite and which capability its absence limits.
- [x] Show one durable ID during overlap, no additional work, cancellation ownership, permission denial and namespace independence.
- [x] Demonstrate atomic success, stable known failures, acknowledged Restart generation proof and deadline, and immediate terminal unknown after possible dispatch.
- [x] Demonstrate interrupted pending finalization before readiness, fresh Manager admission, replacement restore of A despite observed B and terminal release of the digest and management-write holds.
- [x] Check fixture command safety and keep live configured services outside routine verification. Report any optional observation as unrun if unavailable.
