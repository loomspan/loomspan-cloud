# PR 2.4.2 Code Review — Cycle 2

## Scope and Repository State

Reviewed the cumulative working tree against `ee70150` in the Full 5-Step Pipeline. The review covered tracked and untracked code and tests, the application discovery and artifact changes, Cloud startup and deployment, and the ticket, research, implementation plan, and testing plan. The index was empty. This cycle reviewed the change independently before editing.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Log the underlying Cloud saved-upload storage error

- Location `platform/internal/cloudbackend/saved_uploads_rest.go:143`.
- Scenario An authorized Manager or Owner requests a saved-upload list while its storage root is unavailable. The shared store wraps the filesystem error in `LOCAL_STORAGE_UNAVAILABLE`, and the Cloud REST writer maps it to 503.
- Impact Operators receive no underlying filesystem diagnostic to distinguish missing storage from an unsafe path or another read error.
- Evidence The signed `TestSavedUploadStorageFailureLogsCause` reproduced a 503 with an empty server log on a missing temporary root. The [Cloud API read-failure contract](../future/go-backend-roadmap.md#go-backend-components) requires the backend to log the underlying error.
- Fix Log the underlying saved-upload storage error at the Cloud adapter. The regression checks that the response stays 503 and the filesystem path stays in the server log.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Signed Cloud role matrix, destination confirmation, Deleting admission, and selected-copy isolation | `cloudbackend/saved_uploads.go` checks current application permissions and admits Save before storage. The shared workflow validates recorded facts and the store addresses the confirmed namespace. | `TestPostgresSavedUploadRoutesIntegration`, `TestSavedUploadRouteAdmission` | Implemented |
| Incompatible copies remain listed, downloadable, and removable. Detailed queries use the selected original. | `savedupload/reads.go` opens the confined original. `artifact.ResolveSaved` derives the bundle from the open snapshot and analysis cursors carry the owner and handle. | `TestPostgresSavedUploadRoutesIntegration`, `TestSavedUploadAnalysisSelection`, `TestSavedUploadAnalysisSurvivesFirstRequestCancellation`, `TestSavedUploadAnalysisCapacityPreservesOriginal` | Implemented |
| Save-time quota, rejected file preservation, neutral or decreasing relief, concurrent overshoot, invalid override isolation and recovery | `cloudbackend.checkManualUploadQuota` loads the current reload snapshot and uses committed usage and the observed replacement size. The store publishes only after admission. | `TestSavedUploadQuotaReloadAndReplacement`, `TestSavedUploadConcurrentQuotaAdmission`, `TestSavedUploadConcurrentSaves` | Implemented |
| Paired local authority, independent target discovery, offline reads after restart, and bulk deletion with retry | `console.Run` composes local operations with the persistent profile storage. `console/saved_uploads.go` checks a fresh target probe before import. `Store.DeleteAll` uses the confined individual removal primitive. | `TestConsoleSavedUploadsOfflineAndAcrossTargets`, `TestLocalSavedUploadRoutes`, `TestSavedUploadImportLimits`, `TestSavedUploadDeleteAllContinues`, `TestSavedUploadDeleteAllReportsCollectionScanFailure` | Implemented |
| Bounded trace streaming and recoverable disposable analysis workspace | `browserapi.StreamSavedRaw` writes a bounded attachment and closes on cancellation. Cloud startup and the installed manifest provide the workspace for derived bundles. | `TestSavedUploadRawStreamStopsAfterCommit`, `TestSavedUploadAnalysisWorkspaceRecoversAfterRestart`, `TestInstallerContract` | Implemented |
| Shared authorization across interface delivery | Authorized Go operations provide the current REST and loopback paths. The companion and UI work are assigned to [PR 2.4.3](../tickets/PR-2.4.3-transfer-traces-through-mcp.md) and [PR 2.4.4](../tickets/PR-2.4.4-manage-uploads-in-console.md). | Signed and paired adapter matrices establish the shared operation boundaries for the named [interface handoff](../future/roadmap.md#internal-apis-and-external-interfaces). | Implemented in ticket scope |

## Active Project Guardrails

The design lens records no active guardrails. `platform/AGENTS.md` requires recorded-data fidelity and a single current contract during development. Original-byte fixtures, version diagnostics, and source-isolated analysis establish fidelity. The diff retains the established storage layout and compatibility version.

## Open Questions and Assumptions

None. The Cloud tests used the authorized disposable loopback PostgreSQL fixture. The focused race output confirmed that the signed PostgreSQL cases and the Console-only restart ran.

## Verification Results

- PASS — `go test -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudconfig ./internal/cloudbackend -count=1` — related suites passed before the diagnostic fix with the PostgreSQL fixture enabled.
- PASS — `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` — tests the generated manifests with the installer stub.
- PASS — `go test -race -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload|^TestSavedUploadConcurrentSaves$' -v -count=1` — saved-upload tests passed before the diagnostic fix, including real signed routes, local restart, and both concurrency scenarios.
- FAIL — `go test ./internal/cloudbackend -run '^TestSavedUploadStorageFailureLogsCause$' -count=1` — the pre-fix route returned 503 and omitted the filesystem error from logs.
- PASS — `go test -race -p 1 ./internal/cloudbackend -run 'SavedUpload' -v -count=1` — the new regression and the signed PostgreSQL, quota, concurrency and workspace cases passed after the fix.
- PASS — `gofmt -l` on tracked and untracked changed Go files and `git diff --check` — no formatting or whitespace findings.
- NOT RUN — `go test -p 1 ./...` — this review used the related, installer, and focused race suites. The independent pass did not retest unchanged packages outside those selections.
- NOT RUN — `go run ./internal/buildtool verify` — the backend-only review leaves the locked frontend rebuild and integrated artifact check with PR 2.4.15.

## Residual Risks and Optional Developer Checks

Mounted encrypted-volume replacement, installed ingress streaming, and the installed pod analysis workspace remain phase-close checks. Real owner Delete overlap and cleanup remain with PRs 2.4.11 and 2.4.13. The related Go suite used local fixtures and did not enable the optional Java engine JAR, configured issuer OAuth, or real-time deadline fixtures. [Phase verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Disposition

`fixes-applied`. A fresh independent review is required.
