# PR 2.3.9 Code Review — Cycle 1

## Scope and Repository State

Reviewed the isolated engine worktree at `d1505d8`, with the previous PR 2.3.8 implementation present. The PR 2.3.9 transfer patch, new-path inventory, and prior-state snapshot define the scope. The review covered all listed source and test files, their REST and MCP callers, the routing and storage prerequisites, and the ticket and planning documents. The main checkout and PR 2.3.8 transfer bundle remain outside this review.

## Findings

### [P1] Bound the encoded records retained by a history page

- Location: `platform/internal/cloudbackend/invocation_log.go:319`
- Scenario: A caller submits many valid requests with ordinary inputs near the 20 MiB Invoke limit. A Manager opens the resulting newest history page over REST or MCP.
- Impact: The page can retain approximately 1 GiB of arguments before either transport encodes a response. Encoding adds further allocations to the same request. JSON string escapes can make the stored records larger still.
- Evidence: `TestInvocationLogPagingLargeEntries` reproduced the count-only behavior using valid ordinary inputs. The first page returned three large records together, including one whose encoded size exceeded the incoming limit.
- Fix: Limit the combined encoded record bytes to 20 MiB per page and allow the first record in full even when encoding expands it beyond the budget. Advance the cursor from the actual last entry returned. Keep the existing maximum of 50 records.

## Findings Resolved in This Context

- The history component tracks candidate encoded lengths alongside the sort position. Both transports consume the same shared page and cursor. The regression traverses all three records in order and verifies exact strings and the integer `9007199254740993` throughout.
- Review fixes are confined to `invocation_log.go`, `invocation_log_test.go`, and both PR 2.3.9 plan documents. The source files are already in `platform/build/pr239-handoff/new-paths.txt`. Copy their current worktree versions and the updated plans. The existing tracked transfer patch remains valid.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Record one routing decision before dispatch, regardless of subsequent engine outcome | `invocation.go:109` checks confirmed publication, selects a target, and attempts one synchronous append before dispatch | `TestPostgresInvocationHistoryIntegration` checks file contents from the engine callback for success, failure, and a lost reply, then verifies no-target rejection and disabled calls | Implemented |
| Preserve trusted REST, MCP and keyed identities with ordinary input and upload metadata | REST and MCP pass their own arrival and interface, credential admission supplies identity, and `invocationHistoryEntry` records decoded upload lengths | `TestPostgresInvocationHistoryIntegration` uses signed REST and actual HTTP MCP with a configured companion name, plus an issued integration key, exact ordinary integers, and upload metadata | Implemented |
| Keep writers independent and tolerate malformed or partial lines and contention | `invocation_log.go:118` holds the native file lock across tail handling and writes. The reader scans complete lines within the sampled prefix. Storage failure warns and leaves dispatch unchanged | `TestInvocationLogStore`, `TestInvocationLogLockCrossProcess`, and signed PostgreSQL integration cover independent namespaces, cross-process contention, untorn appends and continued execution after one second | Implemented |
| Return the same Manager-only view with logical expiry and stable continuation on REST and MCP | `application_operations.go:136` checks current Manager permission before the cursor. `invocation_log.go:278` uses the sampled prefix and sorts by arrival and offset | `TestInvocationHistoryRoutes`, `TestInvocationLogPaging`, `TestInvocationLogPagingLargeEntries`, and `TestPostgresInvocationHistoryPagingIntegration` verify exact expiry, scope changes, shared wire shape, and arrival ties | Implemented |
| Keep browser delivery and physical cleanup on their scheduled workstreams | The shared Manager operation carries the same contract for later browser delivery. No cleanup routine rewrites the file | Signed request with browser Origin verifies REST attribution. Logical expiry leaves the existing bytes intact, and operations history still returns its older record | Implemented |

## Active Project Guardrails

- `ai/thoughts/design-lens.md` records no active design guardrails. The repository fidelity rule applies. History preserves all ordinary submitted values. Upload bodies, transport credentials and the companion display name stay outside the record because the DTO carries only contracted fields.
- The history page safety change bounds selected record bytes without altering record content. The Phase 3 wire contract permits pages of up to 50 entries.

## Open Questions and Assumptions

- None affecting this review. File positions are stable under the append-only Phase 3 lifecycle. Phase 4 must account for cursor positions before physical file rewrites.

## Verification Results

- FAIL before fix — `go -C platform test -p=1 ./internal/cloudbackend -run '^TestInvocationLogPagingLargeEntries$' -count=1 -v` returned three records on the first page.
- PASS — `go -C platform test -p=1 ./internal/cloudbackend -run 'TestInvocationHistoryRoutes|TestPostgresInvocationHistory(Integration|PagingIntegration)|TestInvocationLog|TestApplicationOperationsLog|TestCloudMCPApplicationToolSchemasIntegration' -count=1 -v` with disposable PostgreSQL.
- PASS — `go -C platform test -race -p=1 ./internal/cloudbackend -run 'TestInvocationLog|TestPostgresInvocationHistory(Integration|PagingIntegration)' -count=1 -v` with disposable PostgreSQL and the native Windows race detector.
- FAIL — `go -C platform test -p=1 ./... -count=1` with disposable PostgreSQL. The new history tests and Cloud backend, k3s, buildtool and MCP adapter packages passed. Later traceanalysis fixture storage and package link steps failed when the C: drive ran out of space.
- PASS — `foreach ($package in @('traceanalysis','traceresolution','webassets','webhost','windowsacl','workspace')) { go -C platform test -p=1 "./internal/$package" -count=1; if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE } }`. All six affected tail packages passed after each was given a separate Go temporary directory.
- PASS — `git diff --check` and `git apply --reverse --check platform/build/pr239-handoff/tracked.patch`.
- NOT RUN — Configured two-node Longhorn verification. Native processes exercised the file lock in this review and native Linux process coverage exercised the same unchanged lock in Step 4. Only the installed check covers the production volume across nodes.

## Residual Risks and Optional Developer Checks

- The reader scans its bounded snapshot prefix per page. The candidate index retains up to 51 offsets, plus the selected page and the record being parsed. Logical expiry filters history immediately even before Phase 4 physically removes older bytes.
- Optional installed-volume cross-node verification remains with the existing disposable cluster procedure.

## Disposition

- `fixes-applied`. A fresh Step 5 context should independently verify the integrated history change.
