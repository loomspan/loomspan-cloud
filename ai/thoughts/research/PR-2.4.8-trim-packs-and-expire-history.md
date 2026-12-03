---
date: 2026-12-03
repository: loomspan-cloud
branch: main
commit: 4275afd0063a7508363f9975868bbb54314859ce
ticket: ai/thoughts/tickets/PR-2.4.8-trim-packs-and-expire-history.md
tags: [go, retention, pack-storage, sqlite, application-lifecycle]
---

# Pack trimming and physical application history expiry research

## Research Question

Which Go storage paths own pack files and history rows today, how do their existing lifecycle and concurrency boundaries work, and what evidence exists for safely applying one retention-pass selection?

## Summary

Go already owns a namespace-scoped, digest-addressed filesystem pack store and a dedicated SQLite history database. Publish and Restart establish a pending digest reference under the same PostgreSQL application-row lock Stage uses. The pack protection lookup has three reference sources and is currently used only by tests. History reads already enforce a rolling 30-day cutoff using the same indexed event-time columns the physical operation will need. The baseline has neither a production pack trimmer nor a physical history expiry operation.

## Repository State

Observed at 12:18:32 PST on December 3, 2026. HEAD is `4275afd0063a7508363f9975868bbb54314859ce` on `main`, following PR 2.4.7. There were no staged or unstaged tracked changes before research. The unrelated untracked `platform/web/debug.log` was left in place and unread. This is Step 1 of the developer-selected Full 5-Step Pipeline. The ticket authorizes pre-release breaking changes without shims, a local exact-title commit by the orchestrator after completion, and documented named downstream handoffs where needed, with no sync.

## Current Behavior and Data Flow

### Pack storage and upload age

- `platform/internal/cloudbackend/startup.go:141` resolves the pack root and `:165` injects one `packStore` into staging, publications, and retained pack reads. `platform/internal/cloudconfig/config.go:18` gives the deployed root as `/var/lib/loomspan/packs`.
- `platform/internal/cloudbackend/pack_store.go:27` validates the namespace, opens the store and namespace as confined `os.Root` handles, rejects a namespace entry that is not a directory, and compares the opened directory with the previous `Lstat` using `os.SameFile`. A missing namespace in the read path is distinguished by `errPackMissing`. Symlink and ordinary file entries have distinct metadata from directories and cannot stand in for the namespace.
- `pack_store.go:109` derives the physical basename from SHA-256 as lowercase hex plus `.zip`. `:111` checks the opened object against its `Lstat` identity, type, data size and digest. `:142` ensures one file per digest per namespace and reuses existing bytes without touching its modification time. A new ZIP is written through an exclusive `.stage-*` temporary sibling, synced and renamed to the digest filename at `:168`. The file's modification time records the write. Staged-row timestamps record revision admission and can be newer than the shared file. The ZIP is written before PostgreSQL inserts or updates metadata, so a successfully stored ZIP can remain after a later SQL error or rollback. The roadmap describes eligible bytes in terms of files on disk.
- `platform/internal/cloudbackend/staging.go:125` starts a read-committed transaction, locks the authorized creation, ensures the file, and updates the current staged revision. An identical current digest retains its revision and actor/time. Restaging an older digest while another is current makes a new revision of the same physical file. Staging logs the operation after commit. Validation is started from the operations layer outside the admission transaction at `:278` and `:332`.

### Publication protection and access

- `staging.go:62` locks the application row with `FOR UPDATE OF a` and distinguishes no row, `Deleting`, and database failure. `:77` compares an admitted nonempty `historyID` with the locked row. Some older fixtures pass only a namespace, while a database-loaded application carries its UUID.
- `platform/internal/cloudbackend/publication_store.go:188` takes the same application lock, checks the publication slot, resolves the selection or current confirmed pack for Restart, checks retained regular-file metadata at `:218`, and inserts a pending receipt with the digest at `:233`. Missing bytes yield re-upload instructions before a receipt is allocated. Reviewed Publish rechecks the expected staged selection at `:253`. Acceptance commits at `:240`. `platform/internal/cloudbackend/publication.go:59` invokes the exchange after acceptance, including any wait for restore, reading the accepted ZIP, validation and engine Publish at `:98` onward. Outcome persistence reacquires the application row and verifies the creation, then updates the receipt and any successful Publish pointer together. [Outcome store](../../../platform/internal/cloudbackend/publication_store.go#L320)
- `publication_store.go:290` checks the current staged revision's digest, the current publication pointer's digest, and all pending receipt digests for the namespace. Its caller must hold the row lock through deletion. `:36` defines outstanding as `pending` for both operations. A terminal failure or `outcome_unknown` releases that receipt's hold. Protection from another source still applies. This matches the later [publication-attempt contract](../future/go-backend-roadmap.md#publication-attempts).
- `platform/internal/cloudbackend/pack_history.go:81` loads retained-pack metadata and then checks available files. It omits missing, unusable or corrupt ZIPs from listings. At `:209` download resolves its exact selector and verifies original bytes. Reads establish no durable protection. Public Stage/Publish/Restart and retained-pack/history reads meet in authenticated operations at `platform/internal/cloudbackend/application_operations.go:21`, `:95`, `:116`, and `:149` onward. Ordinary restore selects the durable current publication and uses its saved ZIP, with restore selection excluding Deleting applications. [Restore storage](../../../platform/internal/cloudbackend/publication_recovery_store.go#L9) · [Restore operation](../../../platform/internal/cloudbackend/publication_recovery.go#L127)

### History creation and timestamps

- `platform/internal/cloudbackend/migrations/00014_application_history_identity.sql:2` adds unique, non-null `history_id uuid DEFAULT gen_random_uuid()` to the PostgreSQL row. `applications.go:154` and `:246` project it into private `Application.historyID`. The namespace can be reused. The new physical pack path would therefore be identical for the same digest. SQLite separates those creations by `application_id`, the private UUID stored as text.
- `platform/internal/cloudbackend/application_history.go:68` opens an existing regular SQLite file in read/write mode. Initialization explicitly creates WAL storage at `:95` and separate `invocations` and `operations` tables at `:128`. Both have INTEGER `event_time` and an index beginning with `application_id, event_time`. The deploy path is `/var/lib/loomspan/application-history/history.sqlite`. When opening or verifying it fails, startup logs the failure and installs an unavailable history store while the backend otherwise continues. [Startup wiring](../../../platform/internal/cloudbackend/startup.go#L151)
- `invocation_rest.go:20` and `mcp.go:70` capture arrival. The shared invocation path appends after routing has selected its outcome, while its history entry retains arrival time. Management paths pass an operation event timestamp. `application_history.go:259` and `:266` feed both into `:273`, where rows are keyed by creation and encoded with `at.UnixNano()`. Writers currently queue via a one-slot channel, wait up to one second and retry SQLite busy conditions. They are best effort with operator logging. SQLite WAL permits concurrent reads, with one writer at a time. [Invocation recording](../../../platform/internal/cloudbackend/invocation.go#L109)
- `application_history.go:477` opens a read-only transaction and binds cursors to history kind, creation and filter scope. `:513` filters `event_time > store.now().Add(-historyRetention).UnixNano()` on every read, including continuation. `:26` gives `historyRetention = 30 * 24 * time.Hour`; exact-cutoff rows are already hidden. No production SQL in this checkout deletes from either table. Removing a PostgreSQL row affects neither SQLite table automatically.

## Key Components

| Area | Current behavior and evidence |
| --- | --- |
| Creation identity and eligibility | `staging.go:62`/:77 and `applications.go:154` keep state and identity distinct from the namespace path. `platform/internal/cloudconfig/config.go:76` stores quota defaults and per-namespace overrides in an immutable reloadable snapshot. `:94` returns false for skipped overrides. `startup.go:185` replaces the current runtime configuration on a successful reload. |
| Filesystem candidates | `pack_store.go:27`/:109/:168 covers path confinement, canonical physical names, and temporary writes. The store has no enumeration, quota, removal, or measurement path today. The protection lookup's current call sites are simulated tests. |
| Deletion and measurements | The baseline exposes a Deleting state and guards writes, with owner admission and final cleanup assigned to later tickets. No five-minute consumer or quota report exists in the current Go backend or installer. Retained-run indexing from PR 2.4.6/7 is a read path over engine trace files. |
| Existing public surfaces | Retained pack listing and download currently consult storage on use. The retention effects are therefore reflected through the existing browser, REST and MCP reads. Scheduled operations themselves are internal under the [Phase 4 scope](../phases/go-backend-phase-4-diagnostics-and-deletion.md) and the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces). |

## Existing Tests and Fixtures

- `publication_integration_test.go:325` simulates candidate removal using the real row lock, protection predicate and an explicit filesystem removal. It orders acceptance and simulated removal both ways, checks current staged and published protection, shared-digest protection through another revision, terminal unknown releasing its hold, and no receipt on a removed selection. It exercises a helper within the test, so it cannot establish production scan ordering, quota counts, cutoff races, or actual trimmer behavior.
- `reviewed_packs_integration_test.go:68` starts the disposable PostgreSQL/signed-token backend fixture with a temp pack root and a controllable local Validate/Publish exchange. It exposes request/response synchronization at `:174`, real Stage at `:189`, and reviewed publication coverage at `:392`. `staging_integration_test.go:237` tests file identity and preserved modification time when restaging an older digest.
- `pack_history_integration_test.go:113` reads stored modification time. The integration test at `:124` covers retained selectors, exact bytes and timestamps; `:268` removes an old pack under the lock, then tests that missing, nonregular and corrupt payloads are unavailable. `operations_log_integration_test.go:247` simulates pack removal and verifies SQLite operation history is unchanged after reopening the backend.
- `application_history_test.go:19` and `:28` create and open isolated SQLite files with injected clocks, and `:47` inspects raw stored payloads. `:95` tests read-time expiry immediately before and exactly at the boundary; `:281` tests concurrent writes. `application_history_transport_test.go:132` recreates an application at the same namespace and verifies UUID, row and cursor isolation after reopening history. `invocation_history_integration_test.go:321` tests paging and that read expiry leaves physical records intact. No baseline test drives a production two-table delete, its transaction rollback, or a stale selection through the production pack remover.
- `database_integration_test.go:246` gates PostgreSQL tests on the disposable loopback fixture using `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and `LOOMSPAN_TEST_PGPASSWORD_FILE`; `:283` opens fixture databases and `:308` starts a production-wired backend with fixture overrides. SQLite-only tests use the repository's modernc driver and temporary files. Disposable PostgreSQL is available for implementation and review per pipeline handoff. Research ran no tests or live operations.

## Dependencies and Operational Constraints

- [Pack history](../future/go-backend-roadmap.md#pack-history) defines on-disk eligible ZIP bytes, including superseded staged but never-published packs, with shared files counted once and protected files excluded from usage even with positive quota. It specifies oldest upload time first, recheck per removal, a short PostgreSQL lock held through removal, and post-cleanup eligible bytes with measurement time. A zero quota preserves protected ZIPs.
- [Trace cleanup job](../future/go-backend-roadmap.md#trace-cleanup-job) fixes config eligibility at pass start and defers quota edits to the next pass. Pass processing skips namespaces whose override failed validation and whose application is Deleting. Creation identity and lifecycle must still be valid for destructive work. Both history tables use one SQLite transaction with an inclusive cutoff. The design leaves manual uploads and engine trace policy under separate boundaries.
- [Durable execution traces](../future/roadmap.md#durable-execution-traces) reserves pack filesystem access and the dedicated encrypted RWO history volume for Go. `platform/deploy/k3s/manifests/backend.yaml:50` and `:59` mount them separately. The history initializer is explicit and ordinary startup cannot silently recreate the database. The installed cross-node filesystem checks are separate from local tests. [Installer storage and recovery](../../../platform/deploy/k3s/README.md#failure-and-volume-recovery)

## Historical Context

- PR 2.2.6 established protection and demonstrable simulated removal, assigning production trimming to Phase 4. PR 2.2.7 established physical ZIP upload-time preservation, downloadable history, and the absence of a download hold. Those tickets describe older publication reconciliation behavior. PR 2.3.13 made unknown outcomes terminal and removed late confirmation or replay. The current predicate and current roadmap explicitly release an unknown attempt's hold. [Reviewed Publish](../tickets/PR-2.2.6-publish-reviewed-packs.md) · [Pack reads](../tickets/PR-2.2.7-download-retained-packs.md) · [Publication outcomes](../tickets/PR-2.3.13-simplify-publication-outcomes.md)
- PR 2.3.15 replaced JSONL logs with Go-owned, creation-scoped SQLite and explicitly assigned physical expiry to Phase 4. SQLite and read-time expiry are implemented in the baseline. Durable publication receipts remain in PostgreSQL and still determine publication outcomes. [SQLite histories](../tickets/PR-2.3.15-search-application-history.md)
- PR 2.4.9 owns authenticated internal calls, configuration and eligible-creation snapshot capture, the cadence and engine-trace trimming, cross-step failure handling and successful usage reports. PR 2.4.10 owns Manager-authorized REST, browser and MCP quota visibility and caching the report by creation. PR 2.4.13 owns drained owner deletion, complete application cleanup and stale pass/report evidence across actual slug reuse. PR 2.4.15 owns integrated verification and the installed filesystem handoff. [Job](../tickets/PR-2.4.9-run-retention-passes.md) · [Quotas](../tickets/PR-2.4.10-show-application-quotas.md) · [Deletion](../tickets/PR-2.4.13-finish-application-deletion.md) · [Phase close](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Open Questions

No developer decision is needed to finish research. The contract determines the protection sources, stale-creation boundary, inclusive cutoff and per-pass configuration semantics. The baseline provides no return shape for a selection that becomes stale or Deleting, no existing ordering for equal filesystem timestamps, and no consistency mechanism for a byte measurement during ongoing Stage or Publish. These are planning details for the internal operation and its downstream caller. A candidate's namespace and digest identify a pathname shared by different creations, and its file can change between a scan and a row-locked removal. The current filesystem and database code supplies evidence for both identity checks, while the trimmer's behavior is still to be defined.

## Step Report: 1_research_codebase

STATUS: complete
ARTIFACTS:
  - ai/thoughts/research/PR-2.4.8-trim-packs-and-expire-history.md
SUMMARY: Traced pack storage, publication holds, SQLite history and creation identity. Located simulated removal and read-expiry fixtures and recorded the boundary with the downstream retention and deletion tickets.
DECISIONS: none
DEVELOPER QUESTION: none
EVIDENCE: none
RECOMMENDATION: none
NEXT: Run implementation planning and test planning in the same fresh context.
