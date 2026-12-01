# PR 2.3.6 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree on `main` against `9e14c2a`, including its untracked promotion source and tests. Reviewed shared Manager admission, REST startup and error handling, the Full Cloud MCP adapter, retained ZIP reads, destination staging, the deterministic ZIP transformer, and its YAML rendering and limits. Other tickets’ planning artifacts and ignored worktrees were outside scope. The review used signed loopback HTTP, disposable PostgreSQL, and the controlled local engine fixture.

## Findings

No actionable findings remain in this context.

## Findings Resolved in This Context

### [P2] Reject a destination entry name beyond the ZIP header limit

- Location: `platform/internal/publicationpack/promotion.go:50`
- A valid retained source ZIP can have a 65,535-byte companion asset path. Replacing its namespace with a longer one creates a destination path that cannot fit in the ZIP format’s 16-bit name-length field. The existing Java publication adapter handles companion paths in memory and applies no smaller path-length limit.
- Go’s ZIP writer returned an untyped `FileHeader.Name too long` error, so REST sent HTTP 500 and MCP would report a generic failure. The signed PostgreSQL test staged and retained the valid source, then reproduced REST 500 when attempting promotion.
- Check the actual UTF-8 byte length before writing the destination ZIP header. Promotion now returns the ordinary structured preflight error as REST 400 and an actionable MCP tool error. The test verifies that destination files, revision, completed report, and audit history survive the rejected attempt.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Retry a retained version from REST through MCP, then restage after a different upload while the existing publication keeps serving | Both entry points invoke `RuntimeState.Promote`, which calls the ordinary `stagingOperations.stage` on the destination. `RewriteNamespace` uses stable headers, entry order and deterministic YAML rendering. | `TestCloudMCPPromotionIntegration` exercises both public paths with signed Manager tokens, verifies one original revision and invalid report, then creates a new revision after an intervening upload. | Implemented |
| Admit both applications before reading, reject unknown and unretained versions, and apply destination limits without side effects | `application_operations.go:49` admits the destination and distinct source and calls `retainedPackOperations.download`. The existing selector requires a confirmed original Publish. Destination preflight and lifecycle checks remain on ordinary Stage. | `TestPostgresPromotionAdmissionIntegration`, `TestPostgresPromotionRejectionsIntegration`, `TestPromotionREST`, and `TestCloudMCPApplicationToolSchemasIntegration`. The rejection test includes qualified-name and ZIP-entry-name expansion. | Implemented |
| Preserve original download, authored instructions and nested references, and record ordinary destination provenance | The source read uses its immutable digest. `promotion.go` rewrites the root, companion name, and executor owner, keeps the Markdown body and other entry payloads, and preserves other YAML alias values. Stage owns audit and revision attribution. | `TestRewriteNamespacePreservesContent`, `TestRewriteNamespaceYAMLIsolation`, and `TestCloudMCPPromotionIntegration` verify byte identity, reference fidelity, and push actor and timestamp. | Implemented |
| Preserve same-namespace bytes, coalesce simultaneous retries, and keep an accepted revision when validation is unavailable | Same-namespace promotion reuses the admitted application and ZIP bytes. Ordinary destination staging owns locking, duplicate detection, and validation attempts. | `TestRewriteNamespaceSameApplication`, `TestPostgresPromotionAdmissionIntegration`, and `TestPostgresPromotionConcurrencyIntegration`. | Implemented |
| Use one authorized operation for each interface and defer browser controls to their scheduled workstream | REST and MCP call the shared operation. The browser administration handoff uses that same interface contract. [Promotion contract](../future/go-backend-roadmap.md#publication-promotion) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) | Signed REST and MCP integration tests. | Implemented for this phase |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. The package tests verify the repository’s content-fidelity requirement on Markdown, skill definitions, asset bytes, and the unrelated nested values and explicit references.

## Open Questions and Assumptions

None.

## Verification Results

- FAIL before fix — `go -C platform test -p=2 ./internal/cloudbackend -run '^TestPostgresPromotionRejectionsIntegration$' -count=1 -v` reproduced REST 500 where the signed client expected a 400 preflight response.
- PASS — `go -C platform test -race -p=2 ./internal/publicationpack ./internal/cloudbackend -run 'Test(RewriteNamespace|PostgresPromotion|CloudMCPPromotion|PromotionREST|CloudMCPApplicationToolSchemasIntegration)' -count=1 -v` with disposable PostgreSQL.
- PASS — `go -C platform test -p=2 ./... -count=1` with disposable PostgreSQL.
- PASS — `git diff --check 9e14c2a`.

## Residual Risks and Optional Developer Checks

None. Browser administration and live companion checks remain with their scheduled workstreams.

## Disposition

`fixes-applied`. A fresh independent review is required.
