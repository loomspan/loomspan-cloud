# PR 2.4.8 Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline worktree against cumulative commit `4275afd`. The review covered unstaged changes to the pack store, publication protection query, SQLite history owner and its tests, and startup wiring. It also covered the new untracked retention owner, filesystem and integration tests, and the supplied research and planning artifacts. The index was empty. The unrelated untracked `platform/web/debug.log` was outside the review and remained unopened.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Reconsider older ZIPs after their protection is released

- **Location** `platform/internal/cloudbackend/application_retention.go:134` and `:153`.
- **Scenario** Start over quota with the oldest scanned ZIP protected by the current staged revision and two newer ZIPs eligible. The pass skips the oldest file and removes the next file. Stage a new current revision between removal turns, making the oldest file eligible.
- **Impact** The original pass included the released file's bytes when deciding whether it was still over quota, then removed the newest file because the loop had already advanced past the oldest one. This can discard a newer downloadable pack while keeping an older eligible pack.
- **Evidence** The original loop locked and read current protections independently for each original candidate, using a forward-only cursor. The pack-history contract establishes upload timestamp order and applies protection at deletion time. [Pack history](../future/go-backend-roadmap.md#pack-history)
- **Fix** Retain held candidates in order and reconsider them before advancing to newer candidates at the next locked turn. Each transaction uses one live protection sample and applies at most one removal. Inventory and sorting stay outside the lock. `TestPostgresPackRetentionProtectionChanges` uses two production turns separated by a real Stage pointer change and asserts that the newly eligible old ZIP is removed while the newer ZIP survives.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Count a physical digest once, trim oldest eligible ZIPs, exclude all three live reference sources, and return eligible bytes and UTC measurement time at positive and zero quotas | `pack_store.go:120`, `publication_store.go:290`, and `application_retention.go:110`–`:216` | `TestPackRetentionInventory`, `TestPostgresPackRetentionAccounting`, and `TestPostgresPackRetentionProtectionChanges` check disk contents, original age, exact threshold, measured usage, pending Publish and Restart, and changes to Stage protection | Implemented |
| Preserve the accepted Publish ZIP or require re-upload if cleanup wins, with the shared row lock released before engine work | `publication_store.go:188`, `staging.go:77`, `application_retention.go:38` and `:153` | `TestPostgresPackRetentionPublishRace` uses a signed reviewed Publish request, a held engine validation exchange, and durable receipt checks for both orderings | Implemented |
| Physically expire both SQLite histories inclusively for the original creation, preserve recent and concurrent writes, and protect replacement files and rows | `application_retention.go:85` and `application_history.go:293`; the read boundary at `application_history.go:547` remains independent | `TestApplicationHistoryPhysicalExpiry`, `TestApplicationHistoryExpiryRollback`, and `TestPostgresRetentionCreationIsolation` inspect SQLite rows directly and cover late ineligibility, Deleting, gone, and recreated namespaces | Implemented |
| Keep storage operations internal and preserve existing authorized reads and data boundaries | `startup.go:167` wires the ready Go owners. `application_operations.go:149` and `:161` serve the same retained-pack storage through REST, the browser, and MCP | Signed retained-pack download tests and existing REST/MCP transport regressions | Implemented under the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) and [Phase 4 scope](../phases/go-backend-phase-4-diagnostics-and-deletion.md) |
| Recheck live references without holding the row lock for an inventory scan | The pass keeps an ordered list of deferred protected candidates and uses the current reference set on each short removal turn | `TestPostgresPackRetentionProtectionChanges` and `TestPostgresPackRetentionPublishRace` | Safe plan deviation. An initially held candidate can be reconsidered before a later removal. |

## Active Project Guardrails

The design lens records no active guardrails. Repository rules for content fidelity and authorized access hold. Pack and history reads retain their Manager boundary and existing content. Retention changes operate on confined names and creation IDs and introduce no payload logging, compatibility shim, or schema change.

## Open Questions and Assumptions

None. The pack-history and cleanup contracts establish which live references take precedence and require cleanup to stop for ineligible creations. PR 2.4.9 owns snapshot and configuration eligibility, scheduled internal caller authentication, and per-app failure handling. [Scheduled retention](../tickets/PR-2.4.9-run-retention-passes.md)

## Verification Results

Run in the platform module with Go 1.26.5 and the prepared disposable loopback PostgreSQL fixture. Focused runs executed all seven tests, including the signed Publish ordering tests, the Stage protection regression and the filesystem symlink test.

- PASS — `go test -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetentionCreationIsolation)'`.
- PASS — `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(PackRetentionInventory|PostgresPackRetention|ApplicationHistory.*Expir|PostgresRetentionCreationIsolation)'` with the configured MinGW compiler and CGO enabled.
- PASS — `go test -p 1 -count=1 ./internal/cloudbackend` with the prepared PostgreSQL fixture. Existing hosted, full outbound deadline, and real Java fixtures remain opt-in.
- PASS — `git diff --check`.
- NOT RUN — `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool verify` in this review context. The implementation context ran these gates. The review fix only affects the Go cloud backend; focused executable acceptance and package regression checks cover it.

## Residual Risks and Optional Developer Checks

No optional developer checks for this component. The byte observation can change immediately with concurrent Stage or Publish. PR 2.4.9 owns scheduled pass and failure/audit verification. PR 2.4.10 owns quota visibility, PR 2.4.13 owns the actual deletion and recreation overlap, and PR 2.4.15 owns installer and mounted-volume verification. [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)

## Disposition

`fixes-applied`. Launch a fresh Step 5 review context.
