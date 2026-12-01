# PR 2.3.6 Code Review — Cycle 2

## Scope and Repository State

Reviewed unstaged and untracked promotion source and tests on `main` at `9e14c2a`, the committed PR 2.3.5 prerequisite. The staged diff was empty. The review covered ZIP rewriting, signed REST and MCP registration, both Manager checks, immutable retained-pack reads, and destination staging and validation. Other ticket artifacts and ignored worktrees were outside scope.

## Findings

No actionable findings.

The shared operation checks the destination before reading the request selection, then checks a distinct source before looking up or opening its ZIP. Same-application requests reuse their admitted scope. Both adapters use the verified caller. The retained read is namespace-scoped and verifies the ZIP digest. Ordinary stage preflight, transaction, validation and history remain in the existing path.

The rewrite bounds output including ZIP metadata, checks the UTF-8 byte length before writing each header, and preserves the original bytes for same-namespace promotion. It keeps unchanged entry payloads and the exact companion instruction body. The structured edits isolate aliases that are used elsewhere in the document. Destination inspection validates the resulting layout, archive limits and qualified skill names before storage. The signed rejection test exercises typed preflight errors on both interfaces and compares the previous revision, completed validation, ZIPs and operational history.

## Findings Resolved in This Context

None. No implementation artifacts changed in this cycle.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Shared admission with scoped signed REST and MCP entry points | `platform/internal/cloudbackend/application_operations.go:49`, `promotion_rest.go:13`, `promotion_mcp.go:16` | `TestPromotionREST`, `TestPostgresPromotionAdmissionIntegration`, `TestCloudMCPApplicationToolSchemasIntegration` | Implemented |
| Deterministic rewrite preserves body, assets, nested configuration and explicit references | `platform/internal/publicationpack/promotion.go:14`, `promotion.go:105`, `promotion.go:128`, `promotion.go:204` | `TestRewriteNamespacePreservesContent`, `TestRewriteNamespaceSameApplication`, `TestRewriteNamespaceYAMLIsolation` | Implemented |
| REST and MCP repeat share the revision and completed invalid report. Promotion after new intervening bytes creates a revision and keeps the serving version | `platform/internal/cloudbackend/application_operations.go:49`, `staging.go:270` | `TestCloudMCPPromotionIntegration`, `TestPostgresPromotionConcurrencyIntegration` | Implemented |
| Source-only and destination-only Manager denial, unretained selection, and invalid transformed ZIP preserve destination state | `platform/internal/cloudbackend/application_operations.go:49`, `pack_history.go:209`, `platform/internal/publicationpack/promotion.go:50` | `TestPostgresPromotionRejectionsIntegration`, `TestPostgresPromotionAdmissionIntegration`, `TestRewriteNamespaceLimits` | Implemented |
| Source remains downloadable byte for byte. Ordinary push records the promoting Manager and time, with no repeat entry. Destination variable feedback and unavailable validation follow staging | `platform/internal/cloudbackend/pack_history.go:209`, `staging.go:270` | `TestCloudMCPPromotionIntegration`, `TestPostgresPromotionConcurrencyIntegration` | Implemented |
| Browser administration uses the same operation at its scheduled milestone | Phase 3 handoff and shared `RuntimeState.Promote` | Signed entry-point parity in `TestCloudMCPPromotionIntegration`. Browser delivery belongs to the administration workstream. | Implemented for Phase 3 |

## Active Project Guardrails

The design lens records no additional guardrails. The admitted operation follows the Full Cloud interface contract. Transformation changes the contracted root and namespace fields and preserves the body, definitions and authored references. [Full Cloud internal APIs and external interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) · [Promotion contract](../future/go-backend-roadmap.md#publication-promotion) · [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go -C platform test -race -p=2 ./internal/publicationpack ./internal/cloudbackend -run 'Test(RewriteNamespace|PostgresPromotion|CloudMCPPromotion|PromotionREST|CloudMCPApplicationToolSchemasIntegration)' -count=1 -v` with disposable PostgreSQL. All four rewrite tests, the production tool schema, signed cross-interface promotion, admission, rejection, concurrency and REST route tests executed without skips.
- FAIL — `go -C platform test -p=2 ./... -count=1` with disposable PostgreSQL. The unchanged `TestStreamFlushAndUnboundedWriteDeadline` fixture observed a canceled context where it expected a deadline. The fixture's short deadline uses a synthetic Publish request and does not reach the promotion handler or a promotion router registration.
- PASS — `go -C platform test -p=1 ./internal/cloudbackend -run '^TestStreamFlushAndUnboundedWriteDeadline$' -count=10`.
- PASS — `go -C platform test -p=1 ./... -count=1` with disposable PostgreSQL. The complete serial rerun exited successfully, including the backend and installer packages.
- PASS — `git diff --check 9e14c2a`.

## Residual Risks and Optional Developer Checks

None for this ticket. Live companion acceptance remains with `loomspan-cloud-test-suite`.

## Disposition

- `clean`
