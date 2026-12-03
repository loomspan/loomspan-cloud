# PR 2.4.2 Code Review — Cycle 1

## Scope and Repository State

Independent pipeline review under the Full 5-Step Pipeline. Compared the checkout with clean baseline `ee70150`, including modified and untracked source, fixtures, installer files, research and plans. The index was empty and no unrelated tracked changes were identified. Reviewed both HTTP compositions, their credential and role boundaries, the shared store and processor, quota reload and admission, cache lifecycle, raw streaming, and local bulk removal.

The shared capabilities serve signed Full Cloud REST and authenticated loopback Console operations in this ticket. PR 2.4.3 owns MCP delivery, PR 2.4.4 owns the browser workflows, and PRs 2.4.11 and 2.4.13 own overlap with real deletion admission and cleanup. [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase handoff](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Findings

The initial review identified three actionable issues. The review fixes below address all three.

### [P2] Validate the Cloud query before building its analysis cache

- Location: `platform/internal/cloudbackend/saved_uploads_rest.go:97`
- Scenario: A Manager posts malformed JSON, chooses the transient source for a saved upload, or names an unsupported analysis operation for a previously uncached upload.
- Impact: The handler could open, copy and process a multi-gigabyte original before rejecting the request. A rejected request could fill the shared cache and evict otherwise reusable bundles.
- Evidence: The REST handler called the resolving operation before the common handler decoded input or dispatched the operation. The paired route deferred resolution to the common handler.
- Fix: Authorize the application before decoding the request and resolve its upload only after operation and request-shape validation. The signed REST fixture asserts rejected requests leave cache usage at zero.

### [P2] Keep shared analysis running for remaining callers

- Location: `platform/internal/artifact/import.go:119`
- Scenario: Two authorized requests select one uncached upload and the first request disconnects while the worker is processing it.
- Impact: Cancellation by the initiating request could fail the other request even though it was still connected and authorized.
- Evidence: The acquiring entry's context was tied to the initiating request, and later waiters only awaited that entry's terminal result. The existing target acquisition lifecycle instead counts active waiters.
- Fix: Give the saved-analysis worker ownership of the selected snapshot and track waiters independently. Joining callers close their redundant file handles before waiting. The worker cancels when the last waiter leaves or the service closes. A regression test holds the processor, cancels the initiating caller, and verifies the other caller receives the successful result of the same build and both handles close.

### [P2] Reclaim analysis cache files after a same-pod container restart

- Location: `platform/internal/cloudbackend/startup.go:198`
- Scenario: The Cloud container exits without draining while its analysis cache occupies a substantial part of the pod's temporary volume. Kubernetes restarts the container in the same pod.
- Impact: Starting with a fresh randomly named workspace on every container launch leaves prior working copies on the volume. They can outlive the in-process accounting and leave insufficient space for new analysis.
- Evidence: The Deployment's `emptyDir` survives container restarts. The original startup path used `MkdirTemp` and reclaimed only its own directory at graceful shutdown.
- Fix: Give the installed process a stable marked workspace on that volume and use existing workspace locking and startup cleanup. Keep independent temporary directories for local contexts that omit the installed path. The recovery test seeds an abandoned cache and verifies it is cleared while a neighboring file survives. The installer fixture checks the configured path and bounded volume.

## Findings Resolved in This Context

- Deferred the Cloud upload resolver until the shared handler accepts the operation and request shape. Scope is authorized at the original application boundary before the JSON body is read.
- Reused waiter-based acquisition semantics for concurrent saved analysis. Closing a request releases its own waiter. The worker closes its selected original and joined callers release their redundant handles before waiting.
- Configured a stable, protected workspace for the deployed Cloud process and updated the installation notes and verification plans. The cache remains disposable and separate from committed files.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Signed role matrix, destination and write admission, namespace isolation, incompatible inspection, exact raw bytes and selected deletion | Cloud REST uses application operations and Manager admission. The shared store separates namespace and recorded identity, and handles raw reads and deletion independently of compatibility. | `TestPostgresSavedUploadRoutesIntegration`, `TestSavedUploadRouteAdmission`, `TestSavedUploadVersionMismatch`, `TestSavedUploadImportLimits` | Implemented |
| Exact byte fields on rejection, quota reduction preservation, over-limit neutral and decreasing writes, tolerated concurrent overshoot, invalid override isolation | Save callback loads the active effective quota and uses committed usage and observed replacement size. Publication uses the shared store's observed duplicate check and same-directory rename. | `TestSavedUploadQuotaReloadAndReplacement`, `TestSavedUploadConcurrentQuotaAdmission`, `TestSavedUploadConcurrentSaves` | Implemented |
| Paired Console survives an offline restart, requires a fresh target for new writes, shares matching namespace collections, and retries local bulk survivors | Console owns the persistent store. Target-scoped import probes and the paired session, Host, Origin and mutation CSRF checks guard their respective operations. Shared confined deletion continues after per-file failures. | `TestConsoleSavedUploadsOfflineAndAcrossTargets`, `TestLocalSavedUploadRoutes`, `TestSavedUploadDeleteAllContinues`, `TestSavedUploadDeleteAllReportsCollectionScanFailure` | Implemented |
| Detailed analysis scopes the current source, destination and selected copy. Transient evidence and raw originals retain their separate lifetimes. | Source-qualified reference and authorization, open-file cache identity, existing analysis handlers, bounded cache, and stable installed workspace. | `TestSavedUploadAnalysisSelection`, `TestSavedUploadAnalysisCapacityPreservesOriginal`, `TestSavedUploadAnalysisSurvivesFirstRequestCancellation`, `TestSavedUploadAnalysisWorkspaceRecoversAfterRestart`, signed and paired detail requests | Implemented |
| Delivery across all three Full Cloud interfaces | Shared operations and REST are delivered here. Named MCP and browser handoffs preserve the same permission and behavior contract. | Signed REST and paired production Console fixtures, with MCP and the new browser UI tracked by the named downstream tickets | Implemented for this ticket |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- Repository and platform instructions require shared authorized operations, byte-exact originals and faithful processor diagnostics. Source selection and HTTP response handling preserve those requirements. The changes use one current contract and no compatibility-version increment.

## Open Questions and Assumptions

None requiring a developer decision. The installed deployment provides a stable workspace path on the dedicated pod volume. Local startup contexts can supply an isolated path or use a temporary directory.

## Verification Results

- PASS — `go test -p 1 ./internal/savedupload ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload' -v -count=1` — initial signed PostgreSQL matrix, raw stream handling, quota scenarios and Console restart ran and passed.
- PASS — `go test -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudconfig ./internal/cloudbackend ./cmd/loomspan-cloud -count=1` — sibling regression suite with the named PostgreSQL fixture, Go analysis corpus and Cloud executable startup coverage. The race checks below also covered the final redundant-handle cleanup.
- PASS — `go test -race -p 1 ./internal/savedupload ./internal/artifact ./internal/traceanalysis ./internal/browserapi ./internal/console ./internal/cloudbackend -run 'SavedUpload' -count=1` — final focused race suite with the installed compiler and disposable loopback PostgreSQL. The trace-analysis package has no tests matching that filter and its corpus is exercised by the broader suites.
- PASS — `go test -race ./internal/artifact -run '^TestSavedUploadAnalysisSurvivesFirstRequestCancellation$' -count=20` — repeatedly verified the joined-request cancellation and snapshot-handle closure behavior.
- FAIL — `go test -p 1 ./...` — Windows denied the directory rename at `TestRetainedPackHistoryIntegration/unavailable_pack_mount` before the test issued its unavailable-storage requests. The existing test renames its separate fixture `PackRoot`, outside the saved-upload store and its cache. The remaining packages completed without failures. The Cloud sibling suite passed before this run and the test passed all five isolated repetitions afterward. The ignored Framework build output was restored to its original path.
- PASS — `go test ./internal/cloudbackend -run '^TestRetainedPackHistoryIntegration$' -count=5` — five consecutive passes after the full-suite rename failure.
- PASS — `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` — the stub-rendered Deployment preserves its read-only root and mounts the bounded disk-backed workspace. The fixture applies nothing to a cluster.
- PASS — `git diff --check` and `gofmt -l` for modified and untracked Go files — no whitespace or formatting defects.
- NOT RUN — `go run ./internal/buildtool verify` — the locked frontend dependency install and rebuild belong to PR 2.4.15. The ticket changes Go production code and its installation configuration.

## Residual Risks and Optional Developer Checks

PR 2.4.15 owns installation checks for atomic replacement on the encrypted volume, installed ingress streaming and analysis on the pod workspace. The live-companion walkthrough remains with the external acceptance suite. No deployment, installed storage or live companion was used. [Verification ownership](../phases/go-backend-phase-4-diagnostics-and-deletion.md#ticketing-handoff)

## Disposition

- `fixes-applied`
