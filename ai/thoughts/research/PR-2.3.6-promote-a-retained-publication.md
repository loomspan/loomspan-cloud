---
date: 2026-11-30
repository: loomspan-cloud
branch: main
commit: 9464c021de800b4cf91129cd03aa2348ae4883d6
ticket: ai/thoughts/tickets/PR-2.3.6-promote-a-retained-publication.md
tags: [cloud, publication, staging, authorization, zip]
---

# Retained publication promotion research

## Research Question

How does Full Cloud currently authorize and download a retained publication, inspect a portable ZIP, and stage it under another application with that application's settings, and where does promotion differ from those existing operations?

## Summary

The existing shared Go download and Stage operations each perform Manager admission for their own application and pass an admitted application to their storage and lifecycle code. Both lower-level paths already work with explicit namespace identities. The checkout has no promotion operation, route, tool, or portable ZIP writer. Staging keys identity to the exact candidate ZIP digest, so repeat-promotion convergence depends on identical transformed bytes.

## Repository State

Research began November 30, 2026 at 5:51 p.m. Pacific. The committed baseline was `9464c021de800b4cf91129cd03aa2348ae4883d6` on `main`, the PR 2.3.1 membership commit. The working tree included PR 2.3.2 changes to application admission, membership, skill roles, engine invocation and tests, plus research and planning artifacts for earlier tickets. PR 2.3.5 MCP publication delivery existed as plans. Source anchors describe the observed checkout and need to be rechecked after prerequisite commits. This research made no implementation changes or test runs.

## Current Behavior and Data Flow

### Interface and access boundaries

- REST Stage and pack download are registered separately in `platform/internal/cloudbackend/backend.go:43` and `:51`. Existing handlers call `authenticateREST` (`applications_rest.go:59`) before handing the path namespace and deferred input parsing to `RuntimeState`. Under startup, `server.go:67` recognizes the two route patterns and allows them to return the authenticated API's usual startup response. No promotion route participates in this registry.
- `RuntimeState.DownloadRetainedPack` (`application_operations.go:113`) admits Manager access using `RequireApplication`, validates one selector, then calls `retainedPackOperations.download`. `RuntimeState.Stage` (`application_operations.go:28`) uses `admitWrite` (`:20`) for Manager permission and the initial Deleting check, then calls `stagingOperations.stage` with the admitted application and verified caller. Calling the two public methods after a separate promotion admission would perform fresh access checks because neither public method accepts an admission result.
- `RequireApplication` (`applications.go:115`) is the shared app-boundary entry point. The committed membership model supplies Owner, Manager and Caller, makes inaccessible and missing applications share 404, and distinguishes insufficient role (403) and unavailable permission verification (retryable 503). The existing in-progress PR 2.3.2 changes are for skill-role admissions. Publication and staging continue to use ordinary Manager admission. `applications_rest.go:80` projects typed operation errors to REST responses.
- The Phase 3 shared Go operation is the sole role check for each target at request admission. Both source and destination need Manager. Membership changes after admission do not invalidate that ordinary request. The destination write still observes lifecycle and locking rules. The REST request is `POST /api/cloud/v1/applications/{applicationId}/promotions` with destination in the path and `{sourceApplicationId, publicationVersion}` in JSON. MCP `promote_pack(sourceApplicationId, destinationApplicationId, publicationVersion)` names both inputs. Both return the ordinary stage result. The browser administration workstream delivers promotion later through the same operation. [Wire contract](../future/phase-3-api.md#packs-publication-and-settings) · [Phase responsibilities and handoff](../phases/go-backend-phase-3-access-and-companions.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

### Retained publication read

- In `pack_history.go:205`, the download code takes an admitted `Application`, resolves the selector within its namespace using a five-second SQL context, and reads the exact bytes before returning. `lookupDigest` (`:222`) scopes the publication version to that namespace and requires a successful original Publish (`:181`). The selector ignores Restart receipt rows even when Restart preserves the version. The original Publish result supplies the digest. The version need not be serving and the read has no engine dependency.
- `packStore.read` (`pack_store.go:95`) opens confined `os.Root` handles and reads a regular file at the digest-based name in that namespace. `readStoredPack` (`:111`) checks file identity across open, enforces the 1,000,000-byte limit, and verifies SHA-256. A missing, nonregular or digest-mismatched retained object is unavailable through the retained download operation as `sql.ErrNoRows`. Other filesystem failures propagate as storage-unavailable. REST download returns original ZIP bytes and `X-Content-SHA256` and maps missing selection to `404 Retained pack not found.` (`pack_history_rest.go:35`, `:66`). The path does not mutate source history or storage.
- Source selection and file read are separate steps. A missing file after SQL resolves its digest becomes the ordinary unretained outcome. After a successful read, the complete verified byte slice is available in memory. The source application's current staged or serving pointers play no part in selecting a successful old publication.

### Portable ZIP and namespace boundaries

- `publicationpack.Inspect` (`platform/internal/publicationpack/pack.go:47`) consumes exact archive bytes and returns SHA-256 plus variable discovery. It reads every entry to enforce 1,000 entries, 1,000,000 compressed bytes including metadata, and 10,000,000 expanded bytes. It retains parsed content for required companion, execution config and skill files. `zipDiscoveryView` (`zip_directory.go:19`) handles ZIP directory bounds and compatibility with supported ZIP64 encodings. `openArchive`, `authoredPath` and `readEntry` (`zip.go:29`, `:74`, `:295`) enforce the single explicit namespace, UTF-8 or CP437 as signaled by the entry, supported Store/Deflate methods, local and central header consistency, CRC and measured expansion. Case-folded path conflicts, overlapping records, ambiguous separators and directory/file type mismatches are rejected. Archive entries are never extracted to paths.
- `checkExecutionLayout` (`layout.go:14`) requires exactly the contracted layout under `loomspan/` and leaves companion assets elsewhere available. `checkCompanion` (`:42`) normalizes CRLF for inspection, parses YAML frontmatter separately from the Markdown instructions, validates recognized field types and requires `name` to match the namespace. `checkExecution` (`:152`) checks `loomspan.executor-config` owner keys against the namespace and rejects the reserved `session` and `execution-trace` sections. The parser permits YAML structures such as aliases, quoted scalars and flow mappings, and normalizes non-specific tags for discovery parity (`variables.go:69`, `:278`, `:323`). A source namespace string can also occur in descriptions, bodies, references, nested configuration and skill definitions. Those occurrences are outside the three contracted edit locations.
- `checkDeclarations` (`layout.go:119`) validates local skill names and passes explicit namespace and local name to `skillidentity.ValidQualified` (`identity.go:17`). It counts `len(namespace) + 2 + len(localName)` against the inclusive 64-character limit even though the qualified wire name itself uses a single colon. A pack that previously passed for a shorter source namespace can fail at the destination. Variable marker discovery and its 32 MiB diagnostic budget also run inside ordinary preflight. No application variable lookup is involved in discovery.
- Only the roadmap specifies the transformation in the current checkout. Rename the root and the named frontmatter/owner fields when namespaces differ while preserving authored instructions, skill definitions, nested settings and explicit external references. When no edit is needed, the roadmap specifies reuse of the original bytes, including promotion to the same namespace. No archive serialization method, metadata retention policy, or byte-for-byte rendering rule for the two edited YAML documents is specified. [Promotion contract](../future/go-backend-roadmap.md#publication-promotion) · [Package contract](../future/publication-package-format.md)

### Destination staging and validation

- `stagingOperations.stage` (`staging.go:270`) runs `Inspect` against the provided application's namespace before calling `postgresStagingStore.accept` (`:117`). A destination preflight error leaves pack storage, current staging and feedback unchanged. Existing REST Stage emits structured `PreflightError` as 400 and stage unavailability as a retryable 503 (`staging_rest.go:52`). REST raw-upload overflow is independently a 413, while the shared inspector's candidate-size error is a preflight error.
- `accept` locks the admitted destination application row by namespace (`staging.go:62`) and checks Deleting again. While locked it obtains the current revision, ensures the exact digest ZIP is durable, compares digests, and updates only `current_staged_revision` on change. The original current publication is untouched. `packStore.ensure` (`pack_store.go:142`) reuses a matching digest file. If the incoming digest matches a retained older ZIP but the current digest differs, staging records a new revision referencing the stored bytes.
- A new revision stores the verified actor and database timestamp. The existing best-effort operations log records one `push` with actor, timestamp and revision ID after commit. An identical current digest keeps the original revision and adds no entry. The roadmap permits an optional ordinary push note for cross-namespace promotion while forbidding retained source application/version provenance. Existing stage results contain `stagedRevisionId` and `validation`. Actor and time are available through pack history and the push entry. [Operations history](../future/go-backend-roadmap.md#application-operations-log)
- If a completed validation exists, staging returns it, including an invalid report. Otherwise it shares an active stage attempt keyed by destination namespace and revision (`staging.go:324`) or starts one. The attempt uses saved target settings from the accepted row and reads configured variable names for the destination (`:388`). `validation.go:64` combines engine validation with locations of missing variable names. The staging check sends the authored ZIP, settings and variable-name availability, while publication later supplies actual saved values. No placement yields unavailable feedback and leaves the revision staged. A validation attempt uses process context and survives caller disconnect after acceptance. Promote does not itself create a Publish receipt under the roadmap.

## Key Components

| Component | Source |
| --- | --- |
| Existing trusted entry points and startup routing | `platform/internal/cloudbackend/backend.go:43`, `server.go:67`, `applications_rest.go:59` |
| Manager admission, transport argument reader and shared retained/stage calls | `platform/internal/cloudbackend/application_operations.go:14`, `:20`, `:28`, `:113` |
| Published selection and immutable file read | `platform/internal/cloudbackend/pack_history.go:181`, `:205`, `:222`, `pack_store.go:95` |
| Package parser, ZIP reader and semantic checks | `platform/internal/publicationpack/pack.go:47`, `zip.go:29`, `layout.go:42`, `:119`, `:152` |
| Destination actor, staging index and validation attempt | `platform/internal/cloudbackend/staging.go:62`, `:117`, `:270`, `:324`, `:388` |
| Serving proof and orchestration fixtures | `platform/internal/cloudbackend/reviewed_packs_integration_test.go:53`, `:140`, `:164` |

## Affected Areas

| Area | Current behavior and evidence |
| --- | --- |
| Application authorization | Public Stage and download admit one namespace each. Their internal operations already accept scoped identities. The Phase 3 requirement is one shared operation with two ordinary Manager checks. |
| Deterministic candidate bytes | Current package code reads but never writes publication ZIPs. The storage digest includes metadata and entry order as well as content. Equivalent logical packs with different archive bytes would create different staging revisions under existing behavior. |
| Package validation and portable fidelity | Root renaming and field-level edits interact with parsed YAML, aliases and non-specific tags. Destination name limits and configured variables can differ from the source. There are distinct checks for structural preflight and completed advisory validation. |
| REST, MCP and browser | No current promotion surface. PR 2.3.5 plans the Full Cloud SDK registry in `mcp.go` and `mcp_pack_tools.go`. PR 2.3.10 reserves browser promotion for administration UI. |
| Storage and audit | Retained reads are immutable. The existing destination transaction, push log and revision report carry ordinary staging provenance. No source-to-destination record or new migration is described in the promotion contract. |

## Existing Tests and Fixtures

- `publicationpack/pack_test.go:69`, `:178` and `:246` exercise archive bounds, layout and local/central ZIP metadata. The package has `fixtureArchive` and `fixtureEntry` helpers for controlled authored paths, methods and contents. `variables_test.go` exercises discovery parity, and `skillidentity/identity_test.go:14` covers the portable identity pair boundaries. None exercises transformation or byte-deterministic output.
- `cloudbackend/pack_history_integration_test.go:60` and `:124` verify original bytes, digest and history by version, independent current markers, retained old versions, pending selection denial, scoped reads, corrupted/unretained objects and offline history. `seedConfirmedPublication` (`publication_integration_test.go:30`) seeds a known current publication in disposable SQL. The reviewed pack fixture (`reviewed_packs_integration_test.go:53`, `:164`, `:179`) can drive engine replies and verify actual bytes. `staging_fixture_test.go:70` generates portable test packs.
- `cloudbackend/staging_integration_test.go:33` verifies identical concurrent staging, original stored bytes, actor/time, cached invalid or completed feedback, lifecycle denial, changed revision, offline staging and configured settings. `operations_log_integration_test.go:87` verifies ordinary push attribution and best-effort writes. `application_memberships_integration_test.go:216` and `:296` exercise non-owner Manager and admission lifetime. Existing tests have no two-app promotion denial or cross-interface retry evidence.
- The source fixture for HTTP MCP, signed users, 1,000,000-byte transfer and exact publication lifecycle is planned in PR 2.3.5. Its actual registry, context, client and fixture symbols are pending at this research baseline. [PR 2.3.5 plan](../plans/PR-2.3.5-manage-publications-through-mcp.md)

## Dependencies and Operational Constraints

- Database-backed tests use a disposable PostgreSQL loopback fixture. `database_integration_test.go:242` requires `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE`. A lightweight local engine can supply validation and serving responses. The real staged Java integration separately requires an exact packaged engine JAR with `LOOMSPAN_TEST_STAGE_ENGINE_JAR` (`staging_java_integration_test.go:154`).
- PR 2.3.11 accounts for the promotion verification, including retry determinism and later restaging. Real companion acceptance remains in the cross-phase external suite. No repository or deployment synchronization is required. [Phase closeout](../tickets/PR-2.3.11-verify-phase-three-access-and-companions.md) · [Phase 3 completion evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)

## Historical Context

`cf2cb70` implemented retained pack listing and download with exact selectors, `6a1c147` added the application operations log, and `9464c02` introduced the membership-aware shared boundary. Retained publication reads and staged revision writes remain separate in the checked-out code.

## Open Questions

The exact error projection, archive representation after a required namespace edit, and source/destination admission order are planning details. Current REST Stage and download have separate error projections, while the MCP transport is a prerequisite still in progress. Planning can compare accepted YAML varieties and archive limits with candidate serialization behavior. The contracts settle same-namespace reuse, required Manager grants on both targets, continued serving, and browser delivery timing. No product decision was required for this research.
