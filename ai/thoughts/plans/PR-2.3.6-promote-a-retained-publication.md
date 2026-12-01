# Retained publication promotion implementation plan

## Overview

- Ticket `ai/thoughts/tickets/PR-2.3.6-promote-a-retained-publication.md`
- Research `ai/thoughts/research/PR-2.3.6-promote-a-retained-publication.md`
- A Manager of two applications can stage a namespace-adjusted copy of a retained source publication through REST or MCP. Ordinary destination staging records the promoting user and applies destination validation and retry behavior.

## Current State

`RuntimeState.Stage` and `RuntimeState.DownloadRetainedPack` in `platform/internal/cloudbackend/application_operations.go` each admit a Manager and then call the respective internal operation with the admitted application. `retainedPackOperations.download` in `pack_history.go` selects a confirmed original publication within that application's namespace and verifies the exact digest file. It can read a retained version other than the one currently serving. `stagingOperations.stage` and `postgresStagingStore.accept` in `staging.go` apply pack preflight, the destination row lock and lifecycle check, digest deduplication, one ordinary push entry for new staging, and validation against destination settings and variable availability.

`publicationpack.Inspect`, `openArchive`, `readEntry`, `checkCompanion`, and `checkExecution` validate the portable ZIP in memory. `parseDocument` in `variables.go` retains parsed YAML nodes, bounds alias expansion, and restores the string semantics of non-specific tags. The pack layer currently has no namespace transformation. At the planning baseline PR 2.3.1 is committed and PR 2.3.2 is in progress. PR 2.3.5's MCP registry and HTTP fixture exist as plans. Recheck their committed signatures, registration and error helpers before implementation. [Research](../research/PR-2.3.6-promote-a-retained-publication.md)

## Desired End State

- `POST /api/cloud/v1/applications/{applicationId}/promotions` takes `sourceApplicationId` and `publicationVersion`. `promote_pack` takes those two arguments and `destinationApplicationId`. Both use the same admitted Go operation and return the ordinary destination staging result.
- The operation admits Manager on both namespaces before opening the source pack. The same namespace can occupy both positions, with one Manager admission and the usual destination lifecycle checks. A successful admission remains effective for that request. Different owners confer no special direction or privilege.
- For different namespaces, the import changes only the root path and the prescribed YAML fields. Equivalent retries of the same retained bytes and destination produce identical ZIP bytes. Same-namespace promotion stages the exact retained bytes.
- Each new destination revision uses ordinary provenance, settings and validation. A rejected admission or invalid archive leaves destination files, revision and report untouched. A validation-unavailable result keeps the accepted revision staged. The current serving publication and original source bytes and history remain intact. [Promotion](../future/go-backend-roadmap.md#publication-promotion) · [Stage](../future/go-backend-roadmap.md#staging-revisions-and-validation)

## Scope

### In scope

- The shared promotion operation, REST registration including startup behavior, MCP tool registration, confined deterministic transformation, and repository-backed acceptance tests.
- Parse and preserve arbitrary valid companion content, nested executor settings, relative skill references, and explicitly qualified references outside the prescribed edits. Apply ordinary destination package limits and preflight.

### Out of scope

- The later browser administration workflow, publication of the staged revision, direction rules, promotion-specific attribution fields, migrations, and live companion testing. The administration UI will call the same operation. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Active Project Guardrails

None recorded in [the design lens](../design-lens.md). Apply the repository's exact-content and no-sanitization rules. Changes to companion content and execution data are limited to the contracted paths.

## Impact and Risk Analysis

- Two resource identifiers enter one operation. Authorization has to run on each distinct target before bytes are opened, and the staging transaction must retain its destination lifecycle check. Calling both public single-target operations from a promotion wrapper would recheck permissions partway through the request.
- Staging compares exact content digests. Timestamp, ZIP metadata, entry traversal, name encoding and YAML ordering can change bytes even for logically equivalent archives. Determinism must hold across independent calls without a cache or new tracking rows.
- YAML aliases can refer into or out of a namespace-specific branch. Editing a resolved scalar or mapping in place can silently change an unrelated alias consumer. Preserve semantic values, tags and aliases when rendering edited YAML, and preserve the exact Markdown body and untouched entry payloads.
- The source can fit its namespace and limits while the rewritten package fails destination preflight. The shared Stage must still inspect the candidate and apply the destination's limits before storage. Missing saved variables instead belong to validation feedback after staging.

## Implementation Approach

Orchestrate promotion in `RuntimeState` using the existing admitted download and stage methods. Keep package format work in `publicationpack`. Rebuild a deterministic ZIP only for a namespace change, using verified path metadata and preserving compressed bytes of unchanged files. Parse the two editable documents and modify structured paths. Re-emitting only edited YAML allows aliases and flow syntax while avoiding accidental replacement of namespace-shaped text in data. Keep source entry order to preserve deterministic layout without sorting. Use stable headers and discard authoring-tool ZIP metadata that can carry stale names or structural offsets. Preserve entry kind, authored relative path, payload, and supported mode bits.

## Phase 1 — Transform a retained pack

### Changes

- [x] `platform/internal/publicationpack/promotion.go` — add `RewriteNamespace(source, destination string, authored []byte) ([]byte, error)`. Return `authored` immediately when namespaces match. For a namespace change use `openArchive` and its decoded paths and local-record boundaries. Replace only the verified first component. Preserve central directory entry order. Never extract entries to filesystem paths.
- [x] `platform/internal/publicationpack/promotion.go` — reconstruct stable ZIP headers from decoded relative paths, supported mode attributes and CRC/size information. Use validated raw compressed file payloads for unchanged files with `zip.Writer.CreateRaw` and canonical UTF-8 name flags, dropping stale ZIP64/path/timestamp extras. Emit directory headers without file payloads, including source directories using empty Deflate streams. Recompress edited files deterministically with the Go ZIP writer. Preserve entry and file-size budgets using a bounded writer that rejects a candidate after `MaxZIPBytes`. Use existing bounded `readEntry` for edited contents and return structured `PreflightError` for invalid inputs or oversized transformed contents. Ordinary destination `Inspect` validates all resulting records, total expansion, and skill names before mutation.
- [x] `platform/internal/publicationpack/layout.go` and `promotion.go` — share exact-byte frontmatter splitting between companion validation and transformation. Recognize the existing opening and closing line rules with LF or CRLF and preserve the original delimiter lines and every byte of the Markdown body. Parse and edit the top-level `name`; encode it as a YAML string even when the namespace resembles a YAML boolean or null. Preserve all other parsed frontmatter values. For `loomspan/execution.yaml`, follow precisely `loomspan.executor-config` and change only each source owner key. Copy the original execution payload if that path has no owner key. Preserve both declarations and explicit references in the remainder of the ZIP.
- [x] `platform/internal/publicationpack/promotion.go` — copy the YAML mapping nodes on the edited path and replace the selected scalar occurrence. Keep original anchored nodes immutable, including when an edited ancestor is reached through an alias. Render the resulting node graph in deterministic order. For an original anchored node, register one output definition on its first visit and emit subsequent uses as aliases to that definition. Materialize the original at its first remaining use if the edited path replaced the original anchored definition. Assign unique stable anchor names per original node and retain semantic tags through `parseDocument`. This supports referenced names, anchored owner keys, or shared configuration mappings without changing the values of other occurrences or eagerly expanding every alias. Keep the decoded-node and final ZIP limits.
- [x] `platform/internal/publicationpack/promotion_test.go` — cover deterministic exact bytes, no-op identity, alias isolation, semantic scalar fidelity, mixed line endings, paths and payloads, and transformed size limits. Compare source and destination through the existing inspector and verify untouched entries in the output independently.

### Automated verification

- [x] `go test ./internal/publicationpack -run '^TestRewriteNamespace' -count=1` from `platform/`. All authored-preservation and byte-determinism assertions pass.
- [x] `go test ./internal/publicationpack ./internal/skillidentity -count=1` from `platform/`. Existing preflight, variable discovery and skill identity coverage passes.

### Optional developer checks

None.

## Phase 2 — Admit, read and stage through REST and MCP

### Changes

- [x] `platform/internal/cloudbackend/application_operations.go` — add `RuntimeState.Promote` with destination namespace and deferred typed `promotionSelection` input containing source application ID and publication version. Use `Applications.admitWrite` for destination Manager and initial Deleting check. Read and validate the input without changing application identifiers. Use `RequireApplication` for a distinct source at Manager permission. For matching IDs, reuse the admitted destination identity. Carry both admitted scopes through the rest of the request.
- [x] `platform/internal/cloudbackend/application_operations.go` — call `state.packHistory.download` with the source and a `publishedPackSelector` after both admissions. Distinguish source download errors from downstream staging errors so both interfaces reuse existing retained-pack and staging outcomes. Call `publicationpack.RewriteNamespace` and `state.staging.stage` with the admitted destination and original verified user. Use the usual stage return type, lifecycle checks, validation wait and process context. Record the ordinary push with destination revision and actual actor. Omit the optional cross-namespace note and avoid storing any source provenance.
- [x] `platform/internal/cloudbackend/promotion_rest.go`, `backend.go`, `server.go`, and `staging_rest.go` — register the exact POST route and include its production startup dispatch. Authenticate a REST user, parse a bounded `application/json` object with `sourceApplicationId` and `publicationVersion` through the operation input callback, and reject missing, blank, non-string or trailing values using the usual input conventions. Return 200 with `stageResult`, including ordinary validation feedback. Share the existing Stage response handling for preflight failures, Deleting and stage unavailability. Project a missing source selection as retained-pack 404, scoped permission errors using `writeOperationError`, and source read outages using the existing pack projection. Use the standard retryable startup response and cache headers.
- [x] `platform/internal/cloudbackend/promotion_mcp.go` and the Full Cloud MCP registration path from PR 2.3.5 — register `promote_pack` with three required string arguments. Call the shared operation with the verified request-scoped caller and typed input. Use Stage's tool result encoding and equivalent missing, role, preflight and unavailable errors. Reuse MCP admission, readiness, and HTTP policy. Audit `tools/list` assertions in the actual prerequisite to ensure registration reaches production and tests.
- [x] `platform/internal/cloudbackend/pack_history.go` — keep the ordinary retained ZIP reader behind a one-method interface so disposable SQL acceptance tests can count reads and pause an authorized request at the actual read boundary.
- [x] `platform/internal/cloudbackend/promotion_integration_test.go` — use the signed users, disposable SQL and controlled HTTP engine fixtures to prove destination-specific validation, that a repeat REST/MCP import preserves revision and audit, unchanged serving state, retained source download fidelity, rejected access and name limits, and convergence under overlapping imports.

### Automated verification

- [x] `go test ./internal/cloudbackend -run 'Test(PostgresPromotion|CloudMCPPromotion|PromotionREST)' -count=1 -v` from `platform/`, using the disposable SQL fixture where required. The real REST and HTTP MCP paths agree on results and both authorization checks.
- [x] `go test -p=2 ./... -count=1` from `platform/` with the disposable SQL fixture. Existing retained lifecycle, role, validation, settings and transport tests pass.

### Optional developer checks

None.

## Test Strategy

Use the publication pack fixture and independent archive reads for determinism and preservation. Use one two-application PostgreSQL fixture to verify ordinary staged provenance, storage, validation, permission combinations and source retention across signed REST and MCP. Drive validation through a controlled local engine and use existing receipt or status evidence for serving state. Include a direct operation admission test with counted permission lookups so an accidental second admission cannot pass even if role assignments remain valid during a request. [Testing plan](PR-2.3.6-promote-a-retained-publication-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| REST then MCP retry with unchanged revision, actor, time and invalid report, then new staging after intervening bytes | `RewriteNamespace`, `RuntimeState.Promote`, ordinary `stagingOperations.stage` | `TestRewriteNamespacePreservesContent`, `TestCloudMCPPromotionIntegration` |
| Both permissions, unknown or unretained publication, destination preflight failure, and destination variable feedback | `RequireApplication`, `admitWrite`, retained selector, destination `Inspect` and staged validation | `TestPostgresPromotionRejectionsIntegration`, `TestCloudMCPPromotionIntegration`, `TestPromotionREST` |
| Original source download, one push per new destination revision, unchanged former revision and report on long destination names | immutable `download`, ordinary staging acceptance and push, `skillidentity.ValidQualified` through `Inspect` | `TestCloudMCPPromotionIntegration`, `TestPostgresPromotionRejectionsIntegration` |
| Concurrent retries, same-namespace byte reuse, and offline validation | deterministic transform, existing row lock and shared validation attempt | `TestRewriteNamespaceSameApplication`, `TestPostgresPromotionConcurrencyIntegration` |

## Implementation Evidence

- The route test reproduced the baseline 404. Signed REST and MCP now call one operation, and the counted retained reader proves both Manager admissions precede the ZIP read. A membership downgrade during an admitted read does not change that request's outcome.
- The package tests verify exact bytes for unchanged entries and the Markdown body, deterministic cross-namespace archives, semantic YAML alias isolation and expanded, compressed and qualified-name limits.
- The signed REST/MCP fixture verified idempotent validation feedback and ordinary push provenance, original source download integrity, repeated promotion after an intervening stage, and preservation of the serving publication. An overlapping pair shared validation, and a retry reused the ordinary staged revision after placement became available.
- The initial broad run found that the isolated prerequisite scaffold held the signed no-store regression assertion without the reviewed adapter fix. The scaffold now uses the committed PR 2.3.5 adapter. It remains outside the promotion transfer.

## Risks and Rollback/Recovery

The change adds no database state beyond ordinary staged revisions and history. Failed admission or preflight has no staging side effects. A request interrupted after Stage accepts the pack leaves the normal staged revision available. A retry can recover its result by the same transformed digest. Rollback removes the entry points and implementation without changing the accessibility of ZIPs already staged through the existing lifecycle.

## References

- [Ticket](../tickets/PR-2.3.6-promote-a-retained-publication.md) · [Research](../research/PR-2.3.6-promote-a-retained-publication.md) · [Testing plan](PR-2.3.6-promote-a-retained-publication-testing.md)
- [Phase 3 wire contract](../future/phase-3-api.md#packs-publication-and-settings) · [Portable publication package](../future/publication-package-format.md) · [Promotion roadmap](../future/go-backend-roadmap.md#publication-promotion)
- [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 completion evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence) · [MCP prerequisite plan](PR-2.3.5-manage-publications-through-mcp.md)
