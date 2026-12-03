# PR 2.4.7 Code Review — Cycle 1

## Scope and Repository State

Independent Full 5-Step Pipeline review against cumulative baseline `e358c57`. Reviewed the ticket, research, plans, governing contracts, tracked diff, and ticket-owned untracked files. The index and browser route state were traced through their callers and authorized adapters. The earlier untracked `platform/web/debug.log` was preserved without opening it. No changes were staged or committed.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P1] Reject a trace ID claimed by more than one root session

- Location — `platform/internal/cloudbackend/retained_runs.go:113`
- Scenario — The first published root resolves through MCP to a trace ID. Reconciliation discovers a second root claiming that ID and another eligible trace for the first root. The first root is now ambiguous on its own.
- Impact — The former reverse lookup discarded the first root from its candidates and returned the second root. A companion could open or download a different run using the trace ID it obtained from the first root.
- Evidence — The added assertion in `TestRetainedRunsInitialScan` failed with `retainedHit` on the original implementation. The plan requires a duplicate trace ID across eligible root sessions to stay ambiguous. [Selection design](../plans/PR-2.4.7-inspect-retained-runs.md#implementation-approach)
- Fix — Require a single claiming root and a single eligible trace within that root. Continue to report the existing loading or definite miss when either selection is ambiguous. The test also checks that a unique trace ID cannot open a root that has multiple eligible traces.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Same application and current Manager access in all interfaces, including after engine replacement | Shared authorization in `retained_run_operations.go:46`, signed REST and MCP adapters, browser Run History in `CloudRunHistoryRoute.tsx:14` | Signed PostgreSQL public-read test, pinned Java replacement with overlapping runs and execution views off, signed Chromium. The integrations exercise live cursors, wrong scope, Caller and revoked access | Implemented |
| Indexed hits during startup, pending and definitive misses, stale reads, and pruning | Retained session and trace lookups, confined original open in `retained_runs.go:566`, retained list and errors in the three adapters | Signed pending/hit/miss cases across all three interfaces, stale inspection and raw download, reconciliation and ambiguous reverse-index regression | Implemented |
| Unreadable inspection, original bytes for readable damage, structured source failure and isolated saved and retained ranges | Explicit retained cache revalidation in `artifact/import.go:133`, pre-header verified copy in `retained_runs_rest.go:163`, source and snapshot tokens in `traceanalysis/persistent_range.go:43` | Signed corruption and injected late read failure, actual download hashes, independent spool cleanup, range reconstruction and cross-source continuation rejection | Implemented |
| Shared Console analysis and protected access boundaries | Shared Explorer, persistent owner and selector binding, Console-only and saved-upload selectors remain profile-specific | Related Go suites, standard builds and selected Chromium regressions | Implemented |

## Active Project Guardrails

The design lens records no active project-specific entries. The platform instructions require exact evidence fidelity and coordinated contract changes. Both original transfer paths return byte-exact evidence and use fresh signed application permission. The selection, handle and continuation changes move together across Go, MCP and TypeScript and introduce no compatibility shims. [Platform instructions](../../../platform/AGENTS.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Open Questions and Assumptions

None. The duplicate selection rule follows the implementation plan and preserves the exact-run outcome.

## Verification Results

- PASS — `git diff --check e358c57` — No whitespace errors in the reviewed tracked changes.
- FAIL, then PASS — `go test -count=1 -v ./internal/cloudbackend -run '^TestRetainedRunsInitialScan$'` — The inserted regression reproduced a wrong retained hit before the selector fix and passed afterward.
- FAIL in sandbox, PASS on host — `go test -count=1 -v ./internal/cloudbackend ./internal/browserapi ./internal/traceanalysis ./internal/artifact ./internal/mcpadapter -run 'Test(Retained|PostgresRetainedRun)'` — Sandbox loopback PostgreSQL and workspace DACL access prevented fixture setup. The scoped host retry ran the signed retained test and both pinned Java processes.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run 'Test(PostgresRetainedRunPublicReads|PostgresSavedUploadRoutesIntegration|CloudMCPSavedUpload)'` — Actual signed REST and HTTP MCP retained and saved scenarios passed on the fixed code.
- PASS — `go test -p 1 -count=1 ./internal/evidence ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/mcpadapter ./internal/savedupload ./internal/traceresolution ./internal/console` — Related analysis, evidence, adapter and Console regression packages passed.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend ./internal/browserapi ./internal/traceanalysis ./internal/artifact ./internal/mcpadapter -run 'Test(Retained|PostgresRetainedRun)'` — Fixed code, with the real signed PostgreSQL and pinned Java fixtures and browser launching disabled.
- PASS — `go run ./internal/buildtool framework-inputs verify` — Verified 233 pinned input files. The ignored Framework target was checked, held for strict verification and restored.
- FAIL, then PASS — `go run ./internal/buildtool build-cloud` — The first run stopped at strict input validation because the pre-existing ignored Framework target was present. The checked temporary hold allowed the standard Cloud build and its full Go, frontend and asset verification to pass.
- PASS — `go run ./internal/buildtool build` — Standard Console executable, frontend, asset and Go verification passed with the guarded Framework hold.
- PASS — `go test ./...` — Invoked by both standard builds with `GOFLAGS=-p=1`. The complete Go suite passed with the configured disposable PostgreSQL and pinned Java fixtures.
- PASS — `go run ./internal/buildtool verify` — Standard frontend, assets and Go validation passed. Confirmed that the exact ignored Framework target was restored and its temporary hold was absent.
- PASS — `$env:LOOMSPAN_TEST_RETAINED_CHROMIUM = '1'; go test -count=1 -v ./internal/cloudbackend -run '^TestPostgresRetainedRunsRealJavaIntegration$'` — Before and after the selector fix, the pinned wrapper launched twice and the signed Chromium spec ran one passing test with zero skips against the replacement Go backend.
- PASS — `npm --prefix web run test:e2e -- --workers=1 cloud-saved-uploads.spec.ts local-saved-uploads.spec.ts portable-trace-import.spec.ts cloud-live-diagnostics.spec.ts record-context.spec.ts` — All 21 selected browser regressions passed.

## Residual Risks and Optional Developer Checks

PR 2.4.13 owns deletion cleanup and index invalidation before namespace reuse. PR 2.4.15 owns installed-volume cross-node locking, same-directory rename, and retained lookup after installed engine replacement. The external companion walkthrough remains with `loomspan-cloud-test-suite`. [Phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) · [Phase-close ticket](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Disposition

`fixes-applied`. Start a fresh independent review context for the updated implementation.
