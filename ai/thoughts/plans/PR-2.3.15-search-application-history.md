# Search application history implementation plan

## Overview

- Ticket: `ai/thoughts/tickets/PR-2.3.15-search-application-history.md`
- Research: `ai/thoughts/research/PR-2.3.15-search-application-history.md`
- Outcome: Managers can search and page 30 days of invocation and operations history through one application History screen, REST, and MCP. Go owns the SQLite database on a dedicated encrypted Longhorn volume.
- Execution baseline: `953980346536dd67a7e2164a46b58b2b9cf45e78` on `main`. The untracked ticket preceded the run. The research and plans are the pipeline artifacts.
- Execution profile: The developer approved the Full 5-Step Pipeline at Step 0.

## Current State

- `applications.go` projects a namespace-keyed Postgres row through `applicationColumns` and `scanApplication`. Owner and slug determine the namespace. `RequireApplication` checks current access and returns that row, including for each invocation history continuation.
- `invocation.go` records one decision from `invokeAdmitted` before dispatch. `invocation_log.go` pages a fixed JSONL prefix with a timestamp and offset cursor, a 30-day cutoff, and a 20 MiB encoded record budget. `operations_log.go` reads a separate JSONL file in append order. `publication_store.go` and `publication_recovery_store.go` commit durable receipts before emitting best-effort management events.
- `startup.go` wires both file owners. `deploy/k3s/manifests/backend.yaml` mounts the application's logs subdirectory from the management RWX volume. `deploy/k3s/install.ps1` provisions and verifies that volume's binding and records immutable storage identities.
- `web/src/app/modules.tsx` mounts the Cloud application workspace and Management and Documentation routes. `CloudApplicationWorkspace.tsx` scopes the outlet by application and role. The existing general resource hook replaces data with errors and polls without regard to visibility.

## Desired End State

Each application creation has a durable, immutable private identifier. Both history tables partition by that identifier. REST and MCP preserve the current route and tool names and accept equivalent structured filters and cursors. The Manager screen uses those operations and shows the existing record payloads. Each read checks current Manager access and applies the same rolling age boundary. The recorded event semantics and Postgres publication receipts retain their existing ownership and meaning.

Fresh installation explicitly creates the database on a dedicated claim. Runtime opens the existing database without creation capability. Recovery validates a restored database or explicitly initializes one empty database containing both tables. SQLite read failures report unavailable. SQLite write failures are logged and leave the ordinary application operation free to finish.

## Scope

### In scope

- Private application creation identity, two SQLite tables, indexed filtered reads, shared authorization, bounded best-effort writes, browser history routes and polling, installer and restore procedures, fixture cutover, and governing contracts.

### Out of scope

- SQLite import or dual writes, JSONL compatibility, changes to receipt semantics or other quota limits, deployment to a configured installation, and implementation of the Phase 4 retention scheduler or application deletion workflow. This ticket specifies both history tables in those future contracts.

## Active Project Guardrails

None recorded in `ai/thoughts/design-lens.md`. Apply the repository Full Cloud shared-operation contract and existing content fidelity instructions.

## Impact and Risk Analysis

- Namespace reuse can re-expose a prior creation's events after a volume restore. Bind the storage and cursor to the database-issued creation ID and carry it from admission and mutation snapshots. Preserve the original write scope when asynchronous work or a receipt commit overlaps lifecycle changes.
- Arrival time and append order can differ. Capture an insertion high-water mark separately from the timestamp sort key so backdated concurrent inserts do not appear on an older snapshot. Apply read-time expiry again on each continuation.
- Contention on a single SQLite writer must stay bounded. The write deadline must include pool wait and SQLite lock contention. Avoid making a history failure a receipt, admission, or command failure.
- A mount pointer, a restored volume with a missing DB, and legitimate zero matches represent different states. Give initialization a separate installer-only path. Runtime and routine reconciliation must not provision a fallback; test these boundaries in both Go and the installer.
- A response for the prior search scope, or a poll that completes after access loss, must never repopulate the screen. Preserve the current page on temporary errors without retaining records on authorization failures.

## Implementation Approach

### Identity and record storage

Use a Postgres `uuid NOT NULL UNIQUE DEFAULT gen_random_uuid()` column, named `history_id`, in a new Goose migration. Existing rows receive independent IDs; repeated idempotent Create returns the existing ID; a repeated namespace after deletion inserts a different ID. Add the private field to the `Application` scan projection. Preserve namespace as the public application selector and engine name. Do not expose the private field in existing application responses.

Use the repository's already resolved pure-Go `modernc.org/sqlite` v1.62.0 dependency. It preserves the CGO-disabled Linux build. Open one store through `database/sql` on the dedicated filesystem and use WAL for concurrent reads with the single SQLite writer. A one-second context covers both waiting for the bounded pool and retrying SQLite contention. Retries observe the remaining deadline after the pool wait. Start history write waits after the underlying Postgres mutation commits where applicable. Derive best-effort write deadlines independently of client cancellation so cancellation of a completed operation cannot immediately discard the history attempt. Keep read deadlines tied to the request. Log failures with namespace and history kind, with no encoded payload in diagnostics.

Queue local writes behind one context-aware permit before acquiring a database connection. The same deadline covers the local queue, connection, and external SQLite lock retries. Searches do not use the write permit.

Use `invocations` and `operations` tables, each with an `INTEGER PRIMARY KEY AUTOINCREMENT` insertion ID, application UUID, integer UTC Unix-nanosecond event time, exact indexed filter fields, and the existing typed record encoded as a JSON BLOB. Add the default index ordered by application, time and ID and matching indexes for individual filter dimensions with the same time/ID suffix. The installer-only initializer creates the schema and its version. Runtime opens read/write with SQLite `mode=rw`, validates schema and never creates a database or missing tables. An unavailable store is reported as such to authorized reads and to the operator, and does not prevent unrelated backend operations or receipt classification. Close the store during normal server shutdown after dependent work stops.

Compound membership and skill-role edits share one history write deadline across their primary event and derived revocations. Startup classification likewise uses one history deadline for its committed receipt batch.

### Shared search and wire behavior

Keep `GET /invocation-history` and `list_invocations` with optional flattened `from`, `to`, `skill`, `caller`, `interface`, `routingDecision`, and `cursor`. Keep `GET /operations-log` and `get_operations_log` with optional `from`, `to`, `actor`, `action`, `requestId`, `status`, and `cursor`. Both return `{entries, nextCursor}` with an empty array for zero matches and null cursor on the terminal page. The browser calls these REST routes. Filters are ANDed. Parse RFC 3339 times with offsets and fractions, normalize to the same UTC instant, require representable signed nanosecond values, make `from` inclusive and `to` exclusive, and reject reversed or empty explicit ranges. Apply normalized email equality for `actor` and the email arm of `caller`, while comparing the same caller input exactly with the integration ID field. The two caller arms represent alternative identities. Preserve exact skill and other identifier matches. Use the recorded interface, decision, and outcome vocabulary. Reject invalid time, explicit empty fields and cursors, unknown enum values, and duplicated REST fields through the normal invalid-input paths. The route defers parsing until authorization, using `operationInput` as today. Surface unavailable distinctly through 503 and a specific MCP tool error.

For the caller filter, merge bounded candidate pages from separate email and integration-ID index searches before applying the final page limit. Both arms use the same app scope, eligibility filters and continuation position.

At the start of a fresh search, capture an insertion-ID ceiling and a current expiry cutoff. Use an indexed ordered query with `id <= ceiling`, `event_time > cutoff`, and normalized filters. For a continuation add `(event_time, id) < (last_time, last_id)`. Use an opaque versioned cursor with history kind, a digest of the private creation ID and canonical filters, ceiling, and last returned tuple. Authenticate these fields using a cursor key stored in the same SQLite database. The key survives ordinary reopen, and explicit empty initialization creates a new key. The continuation must carry the same normalized filters. Validate cursor structure, authentication and size before use. No cursor supplies authorization. Select up to 51 matching candidates, use the existing 50-entry maximum, and preserve the invocation encoded-size budget and whole-record exception for one oversized record. Select candidate positions and lengths before reading payloads in the same read transaction. A smaller byte-limited page advances from its last returned row, and a fresh search captures newly inserted matches.

### Storage lifecycle

Follow installer identity checks for the new dedicated encrypted, non-migratable Longhorn RWO filesystem with Retain reclaim policy. Reuse the installation passphrase Secret; keep the claim separate from the RWX volume and mount it only on the backend during normal operation. The backend stays a single replica with Recreate. Add an installer-only Job on the history claim that runs the Cloud binary with an explicit `--initialize-history` or `--check-history` mode. Initialize exclusively on fresh provision, reject an existing destination, and create both tables together. Verify restored data in check mode with an existing-file open. Keep bootstrap filesystem permissions compatible with backend UID/GID 10001. A separate Job can set its own volume group without changing permissions on existing RWX mounts.

Support an optional history capacity on fresh provisioning and explicit recovery using either a restored encrypted detached RWO Longhorn backing volume or an empty-history switch. Validate that these options are mutually exclusive and only accepted for Recover. A restored volume gets its own static PV and bound claim with correct CSI/node Secret references. Record and verify class, claim, PV and Longhorn UIDs, volume handle, capacity, and their shapes in the immutable installation state. Fresh mode detects retained history PVs and partial bootstrap resources. Reconcile verifies the tracked history binding and never executes history initialization. Validate restored history before workloads roll out, with diagnostic instructions when validation fails.

Use a quiescent backup of the entire history filesystem, including any SQLite sidecars that exist, and retain corresponding Postgres application identities and the volume passphrase. Document operator workflows for backup, normal reattachment, restore, and explicit empty recovery. No routine action selects empty recovery automatically.

## Phase 1 — SQLite store and identity

### Changes

- [x] `platform/internal/cloudbackend/migrations/00014_application_history_identity.sql` and `applications.go` — add and project the private creation UUID throughout the common application scanner, including integration admission and transaction locks. Keep JSON responses private.
- [x] `platform/internal/cloudbackend/application_history.go`, `invocation_log.go`, and `operations_log.go` — implement the shared SQLite owner, schema creation/verification, bounded inserts, keyset search, size budget, and shared cursor normalization. Keep record field definitions and remove JSONL file paths, readers, writers, and log-lock helpers. Remove file-only decoder rules with no remaining consumer.
- [x] `platform/internal/cloudconfig/config.go`, `platform/cmd/loomspan-cloud/main.go`, `platform/internal/cloudbackend/startup.go`, and `server.go` — wire the dedicated database path, explicit initialization and check commands, existing-only runtime open, fixture path and clock overrides, cleanup on startup failure and final shutdown.
- [x] `platform/go.mod` and `go.sum` — declare SQLite and its resolved dependencies. Replace JSONL store tests with temp-file SQLite tests.

### Automated verification

- [x] From `platform`, `go test ./internal/cloudbackend -run 'TestApplicationHistoryStore'` proves correct snapshot paging, expiry, persistence, failure, and contention. `go test ./cmd/loomspan-cloud ./internal/cloudconfig` covers configuration and command dispatch.

## Phase 2 — Recording and REST/MCP search

### Changes

- [x] `platform/internal/cloudbackend/invocation.go`, `invocation_rest.go`, `mcp.go` — preserve request arrival, interface, and routing order. Append with the admitted application's history ID. Keep arrival clock behavior separate from failed storage opens.
- [x] `platform/internal/cloudbackend/staging.go`, `variables.go`, `application_operations.go`, `application_settings.go`, `application_memberships.go`, `application_skill_roles.go`, and `application_integrations.go` — append after effective committed changes. Preserve the admitted or locked creation ID through the mutation and append, including individual derived grant removals. Where a namespace-based mutation reacquires the row, compare the locked ID with the admitted ID before mutating when both are available. Carry a single event timestamp for derived events where currently shared.
- [x] `platform/internal/cloudbackend/publication.go`, `publication_store.go`, and `publication_recovery_store.go` — use the locked creation for acceptance and link asynchronous outcomes to the accepted receipt's creation, including the startup transaction's classification events. Obtain the latter creation in the classification SQL transaction. Use an exact request ID and matching locked application through terminal transitions. Preserve report resolution when the Postgres commit reply is ambiguous.
- [x] `platform/internal/cloudbackend/application_operations.go`, `invocation_history_rest.go`, `operations_log_rest.go`, `mcp_invocation_history_tool.go`, and `mcp_application_tools.go` — share authorization and search validation, publish explicit MCP string argument schemas, map bad input and unavailability, and keep existing public paths and tool names.
- [x] Update tests and fixtures that construct logs, decode operations pages, rely on append ordering, or inject failure with a JSONL path. Use a DB lock, unavailable history store, or intentionally missing temp path as appropriate. Update the K3s phase acceptance script's operations order and response expectations.

### Automated verification

- [x] From `platform`, `go test ./internal/cloudbackend ./internal/mcpadapter` with the repository's explicitly isolated loopback Postgres settings where available. Lightweight route and store tests also run without Postgres.

## Phase 3 — Application History screen

### Changes

- [x] `platform/web/src/app/modules.tsx`, `platform/web/src/cloud/CloudApplicationWorkspace.tsx`, and `platform/web/src/cloud/applicationApi.ts` — add the app-scoped History route and Manager/Owner navigation. Use shared Cloud request and error conventions and add typed page/record shapes. Time filters may use local date/time inputs converted to UTC RFC 3339 bounds with the boundary labels visible.
- [x] `platform/web/src/cloud/ApplicationHistoryPage.tsx` — build Invocations and Operations tabs, accessible filters, results showing timestamps, caller/actor and recorded details, explicit Previous/Next controls, and an off-by-default auto-refresh control. Tab or applied filter changes clear paging. Retain prior page cursors for back navigation; returning to page one issues a fresh search. Keep a filter draft separate from active filters if using a submit button.
- [x] Keep History's polling behavior scoped to its screen. Use a cancelable request per active scope and prevent stale completion after tab, filters, application, cursor, permission, or visibility changes. Schedule five-second polling while auto-refresh is enabled and page one is visible. Suppress overlap. Temporary poll failures preserve the last successful rows and show a retry indication. On 401/403/404 or authoritative role or scope loss, discard rows and cursor state, stop polling the denied scope, and refresh discovery as appropriate. Manual retry or rediscovery may reacquire access.
- [x] `platform/web/src/cloud/CloudApplicationWorkspace.test.tsx` — exercise both tabs, filters, scope changes, paging, polling, hidden pages, failure, and revoked access.

### Automated verification

- [x] From `platform`, `npm --prefix web run test -- src/cloud/CloudApplicationWorkspace.test.tsx` and `npm --prefix web run typecheck`.

## Phase 4 — Installer, operation, and contracts

### Changes

- [x] `platform/deploy/k3s/install.ps1` and `manifests/{history-storage,history-recovered-volume,history-bootstrap,backend,storage-bootstrap}.yaml` — provision and inspect the dedicated claim and bootstrap phases, wire explicit restore or empty mode, remove the old mount and its bootstrap directory. Reuse the existing storage shape/UID verification pattern without weakening RWX and trace projection validation.
- [x] `platform/deploy/k3s/installer_test.go` and `phase1-acceptance/verify.py` — verify manifests, guard against missing/drifted/detached restored storage, exercise all selection modes, and update legacy fixture mount and wire expectations.
- [x] `platform/deploy/k3s/README.md` — document capacity, regular reattachment, paired backup, restored RWO binding and explicit empty mode, and failure handling.
- [x] `ai/thoughts/future/{go-backend-roadmap,roadmap,phase-2-rest-api,phase-3-api}.md` and `ai/thoughts/phases/{go-backend-phase-3-access-and-companions,go-backend-phase-4-diagnostics-and-deletion}.md` — replace old storage and unpaged descriptions, state the shared filters/page rules and browser behavior, and document the updated Phase 4 contracts. In Phase 4, Go will trim rows from both tables with `event_time <= cutoff` for the snapshot's eligible creation IDs, and delete only the drained application's ID before releasing its namespace. Use SQLite transactions to serialize with writers, and complete/drain history-producing work before application row removal. Cover recent and concurrent writes and stale cleanup after replacement.

### Automated verification

- [x] From `platform`, `go test -count=1 ./deploy/k3s`. Build Linux Cloud with CGO disabled and compile the acceptance Python fixture.
- [x] Run `go test ./...` and `go run ./internal/buildtool verify`. Both encountered the existing `.framework-inputs/target` directory. Every other Go package passed in the out-of-sandbox run. See the [testing plan](PR-2.3.15-search-application-history-testing.md#execution-results).

### Optional developer checks

- [ ] On an explicitly authorized disposable K3s installation, record both history types, replace the pod, move the workload to another node, and confirm both remain searchable. Restore a backup on a detached encrypted RWO volume, verify the paired application identities and explicit empty recovery path, and inspect failure behavior with a missing attachment.

## Test Strategy

Use native SQLite with temporary files for SQL correctness and lock behavior, existing signed REST/MCP fixtures for cross-interface application behavior, fake timers and actual route components for the browser, and disposable fake kubectl state for installer lifecycle. Use CI's isolated Postgres pattern for the creation lifecycle and durable receipts. Keep configured Longhorn actions optional.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Search, paging, authorization | Shared `RuntimeState` reads and store paging, REST/MCP argument schemas, browser tabs | Both transport fixtures, tied/backdated appends across 50 rows, filters, foreign cursors, and access revoked on continuation |
| Polling behavior | Visibility, page eligibility, cancellation and error handling in History | Fake timers, tab/filter/page transitions, transient failures and denial |
| Concurrent recording and failure | Existing record boundaries connected to SQLite with write deadline; receipt events retain IDs | Concurrent store and REST tests, locked DB write, linked publication entries, unavailable reads |
| Retention and deletion | SQL read cutoff and Phase 4 cleanup/deletion contracts | Deterministic just-under/exact-30-day cases on first page and continuation for both tables; Phase 4 completion scenarios recorded |
| Install, restart, recovery | Encrypted dedicated PVC, verified tracked identity, create/check split, private application UUID | Fake kubectl lifecycle, Go reopen with both tables and distinct creation IDs, restore-file test, and optional Longhorn observation |
| Contract and legacy cutover | REST/MCP, milestone, roadmap and recovery documentation; removed JSONL paths | Changed fixtures exercised and obsolete runtime/fixture reference inventory |

## Risks and Rollback/Recovery

The pre-V1 cutover starts both histories empty under explicit initialization. There are no deployed history consumers to migrate. After initial provisioning, protect the dedicated claim and immutable identity metadata. A failed attachment or absent schema leaves history operations unavailable until the original database or an explicitly restored replacement is provided. Recover together from the same backup. If a usable backup is unavailable, the operator may explicitly initialize a replacement with both histories empty.

## References

- [Ticket](../tickets/PR-2.3.15-search-application-history.md)
- [Research](../research/PR-2.3.15-search-application-history.md)
- [Shared interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- [Go backend history and retention](../future/go-backend-roadmap.md#application-invocation-log)
- [Phase 4 contract](../phases/go-backend-phase-4-diagnostics-and-deletion.md)
- [Installer recovery](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)
