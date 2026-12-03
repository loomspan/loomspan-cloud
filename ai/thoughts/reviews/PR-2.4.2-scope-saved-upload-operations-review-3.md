# PR 2.4.2 Code Review — Cycle 3

## Scope and Repository State

Reviewed the current ticket change against clean baseline `ee70150`, including the tracked diff and new Go source and tests. The index contained no ticket edits. Reviewed the ticket, research, implementation plan, testing plan, Phase 4 handoff and governing contracts. Traced both production listeners through admission, transport, processing, original-file storage, analysis, and cleanup. Reviewed the rendered deployment changes and their fixture.

## Findings

No actionable findings.

## Findings Resolved in This Context

None. This cycle changed only this review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Signed Cloud route family, destination selection and confirmation, writable state, and isolated original bytes | The routes in `cloudbackend/backend.go` verify the signed user and use current Manager or Owner authority over the named app. `saved_uploads.go` checks write eligibility before processing Save. `savedupload/workflow.go` selects a permitted proposal and checks the resubmitted facts. `savedupload/reads.go` keeps listing, raw, and deletion independent of compatibility. | `TestPostgresSavedUploadRoutesIntegration` exercises actual signed roles, membership changes, Deleting, proposed destinations, duplicates, diagnostics, exact bytes, and deletion isolation. `TestSavedUploadRouteAdmission` checks failure responses before a body read and Cloud trace-import limits. | Implemented |
| Live quota, byte breakdown, safe relief, invalid-override isolation, and concurrent overshoot | `checkManualUploadQuota` reads the current reloadable snapshot inside the store’s admission callback. Committed usage and the observed replacement determine an increasing save. Rejection leaves the original untouched. The store has one duplicate observation and a confined atomic rename. | `TestSavedUploadQuotaReloadAndReplacement` reloads limits while the request body is paused and compares committed bytes and metadata after rejection. `TestSavedUploadConcurrentQuotaAdmission` holds both successful decisions before publication. `TestSavedUploadConcurrentSaves` covers the last-successful-rename rule. | Implemented |
| Console-only target admission, shared local namespaces, offline restart, and confirmed bulk deletion | `console.Run` connects the persistent store independently of the transient workspace. `console/saved_uploads.go` probes the current target only when discovering permitted destinations. `browserapi/saved_uploads.go` applies local pairing and CSRF, and `savedupload/reads.go` uses the same confined removal for item and bulk. | `TestConsoleSavedUploadsOfflineAndAcrossTargets` uses the production listener twice over the same profile, changes targets, checks an instance change and disconnected Save, and exercises offline reads and deletion. `TestLocalSavedUploadRoutes`, `TestSavedUploadDeleteAllContinues`, and `TestSavedUploadDeleteAllReportsCollectionScanFailure` verify partial counts and retry. | Implemented |
| Streamed originals and source-qualified detailed analysis | `StreamSavedRaw` owns the file and bounds copying. `ResolveAnalysis` opens the authorized current original before consulting the artifact service. `ResolveSaved` qualifies reuse by destination and snapshot identity. Existing Console query handlers bind continuations to that selection. | Signed and paired HTTP detail queries, `TestSavedUploadRawStreamStopsAfterCommit`, `TestSavedUploadAnalysisSelection`, `TestSavedUploadAnalysisCapacityPreservesOriginal`, and `TestSavedUploadAnalysisSurvivesFirstRequestCancellation`. | Implemented |
| Full Cloud cache startup and restart | `openSavedAnalysis` uses the protected workspace with bounded artifact storage. `backend.yaml` supplies a separate writable volume under the read-only root. Basic inspection and original-file operations run independently of the derived cache. | `TestInstallerContract`, `TestSavedUploadAnalysisWorkspaceRecoversAfterRestart`, and the signed cache-unavailable and original-read cases. | Implemented |
| Delivery across Full Cloud interfaces | The shared authorization and storage operations support the explicit sequence in the ticket. PR 2.4.3 owns the MCP adapters and PR 2.4.4 owns the browser workflows. Local bulk deletion is an installation-scoped Console action under the opening contract. | This cycle exercises REST and the paired browser API. The phase handoff assigns the MCP and browser acceptance scenarios to the corresponding downstream tickets. | Implemented for this ticket |

## Active Project Guardrails

- The design lens contains no active project-specific guardrails.
- `platform/AGENTS.md` requires original trace fidelity and the current development contract. Saved files retain their exact bytes and processor diagnostics through the authorized operations. The change keeps the current compatibility version and uses the approved interface handoffs. [Trace import and profile contract](../future/roadmap.md#opening-a-trace-file) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

## Open Questions and Assumptions

- The ticket applies the Deleting gate to Save. The plan follows the Phase 2 distinction between reads and new management writes by permitting authorized diagnostics and saved-copy removal while the row and file still exist. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 REST API](../future/phase-2-rest-api.md) · [Saved-upload permissions](../future/go-backend-roadmap.md#uploaded-trace-permissions)
- The durable storage contract places the originals on encrypted Longhorn. Detailed Cloud analysis uses the plan’s separate pod-local disk workspace for disposable working copies and indexes. The installer fixture verifies the declared mount and bound. Encryption of Kubernetes node storage remains an installation detail. [Durable traces contract](../future/roadmap.md#durable-execution-traces)

## Verification Results

Go commands ran in `platform/`. PostgreSQL checks used the configured disposable loopback fixture.

- FAIL in restricted sandbox — `go test -p 1 ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run SavedUpload -v -count=1` — Windows confined rename returned `The handle is invalid`, the workspace protection checks returned `path DACL is not protected`, and the signed database fixture was unreachable.
- FAIL in restricted sandbox, PASS with local filesystem access — `go test os -run '^TestRootRenameFrom$/^plain_path$' -count=1` — reproduced `renameat target destination: The handle is invalid` in Go’s standard library.
- PASS — `go test -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudconfig ./internal/cloudbackend -v -count=1` — rerun with local fixture access. The signed PostgreSQL route and quota cases executed.
- PASS — `go test -race -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload' -v -count=1` — captured test and package outcomes with MSYS2 GCC, CGO and local fixture access. Includes the paired production restart, signed REST, shared acquisition cancellation, and concurrent stores. The filter selected no standalone `traceanalysis` tests. The related suite ran those tests.
- PASS — `go test ./internal/cloudbackend -run '^TestSavedUploadConcurrentQuotaAdmission$' -count=10`.
- PASS — `go test ./internal/savedupload -run '^TestSavedUploadConcurrentSaves$' -count=10`.
- PASS — `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` — local installer fixture.
- PASS — `go test -p 1 ./...` — used the authorized local fixture. The ignored Framework build output was moved temporarily out of the locked inputs and restored to its original path after the run.
- PASS — `$f=git ls-files -m -o --exclude-standard -- '*.go'; gofmt -l $f` and `git diff --check` from the repository root. Formatting included new Go files.
- NOT RUN — `go run ./internal/buildtool verify` — the locked frontend install and integrated artifact rebuild remain with PR 2.4.15. The focused and broad Go suites cover the changed backend paths.

## Residual Risks and Optional Developer Checks

- PRs 2.4.11 and 2.4.13 own coverage of the admitted Save race with real owner Delete and the subsequent storage cleanup. This cycle exercised a persisted Deleting state, a pre-body rejection, and independent store admissions. [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)
- PR 2.4.15 owns installed encrypted-volume same-directory rename and cross-node locking, large ingress transfers, and detailed analysis through the actual pod-local volume. Real Java-engine, configured issuer OAuth, and production-duration outbound exchange fixtures were outside the local verification. The live companion walkthrough remains with external V1 acceptance. [Phase 4 handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Disposition

- `clean`
