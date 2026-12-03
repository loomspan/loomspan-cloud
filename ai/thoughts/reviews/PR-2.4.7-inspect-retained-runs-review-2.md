# PR 2.4.7 Code Review — Cycle 2

## Scope and Repository State

- Full pipeline review against `e358c57`. Reviewed the staged, unstaged and ticket-related untracked inventory across REST, HTTP MCP, the application browser, filesystem identity, artifact ownership and caching, raw transfer, workspace lifecycle, and their fixtures.
- Used the ticket, research, implementation and testing plans, and the governing [Full Cloud interface](../future/roadmap.md#internal-apis-and-external-interfaces), [application permissions](../future/go-backend-roadmap.md#application-permissions), [retained history](../future/go-backend-roadmap.md#look-up-retained-traces), and [phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff) contracts.
- The existing untracked `platform/web/debug.log` was excluded and left unread. Prior review artifacts were excluded. No staging or commit took place.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Find the exact root session with execution views off and inspect and download it after replacement. Require current Manager access. | `retained_run_operations.go` applies the shared application permission and lifecycle check before index access. `retained_runs_rest.go` selects by root session. `mcp_saved_uploads.go` resolves the root session to a retained trace selector in the current application. `CloudRunHistoryRoute.tsx` uses the selected application and exact route, then mounts the shared Explorer. | `TestPostgresRetainedRunsRealJavaIntegration` proved distinct concurrent caller IDs and byte hashes before replacement and public availability while the replacement engine connection was still gated. Its signed Chromium run exercised the same replacement backend. `TestPostgresRetainedRunPublicReads` exercised signed Manager and Owner access, Caller, other app, Deleting state, and revocation against acquired list, analysis, content and raw continuations. | Implemented |
| Surface hit, loading and definitive miss. Reject a stale file on open and raw transfer and remove its index entry after scanning. | `retained_runs.go` publishes incremental entries with application-local selectors and reopens only the confined indexed identity. `retained_run_operations.go` distinguishes lookup and original failures. REST and HTTP MCP expose these states through their respective envelopes. | The gated PostgreSQL and Chromium scenarios proved partial scan, immediate hit, pending miss, definitive miss, stale open/download, and prune. The focused Go suite covered directory and file substitution, case aliases, ambiguous reverse selectors and scanner reconciliation. | Implemented |
| Return the exact unreadable error on parse or source-read failure, preserving readable original bytes and isolation between retained and saved sources. | `artifact/import.go` revalidates the original for explicit opens and invalidates an affected warm bundle. `retained_runs_rest.go` prepares each private attachment before committing the response. `traceanalysis/persistent_range.go` binds original range continuations to the source, scoped identity and current snapshot. | The signed test exercised late read errors, a warm bundle, same-metadata corruption, parser-independent raw bytes, independent spools and cancellation, and reconstructed retained and saved originals sharing one trace ID. File and artifact unit tests covered identity, failure cleanup, source scoping and storage failure. The signed Chromium test checked the exact unreadable text and downloaded damaged original bytes. | Implemented |
| Preserve shared Console diagnostics, saved uploads and portable import. | `ServePersistentAnalysis`, the shared original attachment writer and the persistent Explorer preserve their source-specific callers. | Signed saved REST/MCP, related Go suites and the selected browser regression group covered both profiles. | Implemented |

## Active Project Guardrails

- The design lens records none. The platform's content-fidelity rule is enforced by copying and assembling the original bytes unchanged, with current source and access checks. The pinned Java test compared bytes without rewriting the compatibility marker.
- The application capability is available through REST, HTTP MCP and the browser with the same application admission check. The development-stage source changes update in-repository callers directly and preserve the release compatibility version.

## Open Questions and Assumptions

- This cycle used the existing verified builds and bundled browser assets corresponding to the reviewed production tree. No implementation files changed during this review.

## Verification Results

- PASS — `git diff --check e358c57`.
- PASS — Framework lock and fixture attestation comparison. Framework `982497f6868dc3a2b5e12346116fca16b028afc0`, version `1.0.0-beta.10-SNAPSHOT`, wrapper SHA-256 `73835da1b78331a6952742e8b44ea51ad017c73c0a4d65b16b623585cb779e6d`, adjacent Milestone classes present, and Java 21. Node `24.18.0` and npm `12.0.2` were used for browser verification.
- PASS — `go test -count=1 -v ./internal/cloudbackend -run '^TestPostgresRetainedRunsRealJavaIntegration$'` with disposable PostgreSQL, the pinned Java wrapper, and `LOOMSPAN_TEST_RETAINED_CHROMIUM=1`. The child Playwright run passed one signed test against the real replacement backend.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend ./internal/browserapi ./internal/traceanalysis ./internal/artifact ./internal/mcpadapter -run 'Test(Retained|PostgresRetainedRun|PostgresSavedUploadRoutesIntegration|CloudMCPSavedUpload)'` with disposable PostgreSQL and pinned Java, without the Chromium gate. This pattern exercised the signed retained and saved tests, index, original, artifact, range, and MCP schemas. Browser API had no names matching this pattern and was exercised by the related suite.
- PASS — `go test -p 1 -count=1 ./internal/evidence ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/mcpadapter ./internal/savedupload ./internal/traceresolution ./internal/console`. All seven test-bearing packages passed. Evidence compiled and has no test files.
- PASS — `npm --prefix web run test:e2e -- --workers=1 cloud-saved-uploads.spec.ts local-saved-uploads.spec.ts portable-trace-import.spec.ts cloud-live-diagnostics.spec.ts record-context.spec.ts`. All 21 selected Chromium tests passed.
- NOT RUN — `go run ./internal/buildtool build-cloud`, `go run ./internal/buildtool build`, `go run ./internal/buildtool verify`, `go run ./internal/buildtool framework-inputs verify`, and `go test ./...` were not repeated in this context. The already verified executables and embedded assets matched the reviewed production tree, and this cycle performed fresh signed local, scoped Go, and browser verification. The ignored Framework build directory was left in place.
- The local integration, race, related Go and Playwright invocations used narrowly scoped host execution for Windows loopback, workspace permissions and Chromium operations.

## Residual Risks and Optional Developer Checks

- Installed cross-node locking, same-directory rename and retained lookup after pod replacement on the encrypted shared volume belong to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). Real scheduled cleanup and deletion/recreation remain with [PR 2.4.9](../tickets/PR-2.4.9-run-retention-passes.md) and [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md).

## Disposition

- `clean`
