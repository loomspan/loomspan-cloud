# PR 2.2.1 Code Review — Cycle 1

## Scope and Repository State

Reviewed the working tree against local base `05fa9f8766ad047c68455ab4e17bee82e9ff5b53` on `main`. The review included the unstaged Go application, engine client and fixture changes, the untracked migration and interruption test, the changed Phase 1 ingress runner, and the ticket artifacts. The index was empty.

Traced owner REST admission through the application row lock, retained-pack checks, receipt commit and queue dispatch. Rechecked the marker write and engine identity comparison before the network call. Followed both definitive outcomes and snapshot confirmation through the receipt transaction and the current pointer read used by invocation. Reviewed scope and state checks for reads and writes, ZIP path confinement, and handling of the stored engine diagnostic.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Independent test evidence | Result |
| --- | --- | --- | --- |
| Publish admission, failure, confirmation and scoped by-ID lookup | `publication_rest.go` verifies current access. The store retains one scoped receipt and the engine client sends Publish over the existing POST route. | `durable_requests_and_scoped_REST` exercises access, selection, normal publication and terminal outcomes. The full suite includes the engine Publish wire and real Java checks. | Implemented |
| Two Restart receipts for one version, original provenance and successful Phase 1 pointer upgrade | Migration 5 backfills the origin ID and preserves Publish-only version uniqueness. `acceptRestart` pins the origin ZIP and version. The confirmation transaction points to the successful originating Publish. | `restart_receipts_share_origin` reads both receipts through signed-owner REST and checks provenance, pointer, and last confirmation. `upgrade_keeps_staged_advice_and_pack` verifies migration of distinct IDs and exact ZIP bytes. | Implemented |
| A committed marker precedes the engine call and distinguishes interruption boundaries | `publication.go:334` writes the marker before the call. `publication_store.go:326` guards the write against replacement and terminal rows. Migration 5 constrains Restart pre-generation evidence. | `TestPublicationDispatchPersistence` kills the fixture process on each side of the real SQL write and reopens the store. `TestPublishPlacement` checks the marker from a separate pool on receipt of the wire call and exercises marker failure and placement change. | Implemented |
| A protected digest survives simulated retention. A missing digest prevents acceptance. | `publication_store.go:161` holds the application row lock across the regular-file check and insertion. `pack_store.go:67` checks confined metadata. Dispatch later opens and hashes the bytes. | `receipt_protects_ZIP_across_retention` exercises both simulated orderings. `durable_requests_and_scoped_REST` checks the 409 response, rejected symlink, and post-acceptance integrity check. The deployed retention policy belongs to later tickets. | Implemented |
| Late A succeeds, latest B remains pending or failed, and P stays current | `publication_store.go:345` updates the accepted receipt and current pointer in one transaction. Any later acceptance fences advancement. Independent queries read by acceptance order and confirmation time. | `terminal_transactions_preserve_first_confirmation_and_latest_acceptance` reopens SQL and reads all three independently. Cases include a pending Restart and a failed Publish. | Implemented |
| Handle ambiguous Phase 1 pending rows | Migration 5 removes legacy pending rows without a recorded engine identity. Those rows cannot establish non-dispatch. The pre-release authorization covers this one-time cleanup. The migration preserves the original successful pointer and receipts with identity or established outcomes. | The upgrade fixture supplies both legacy pending row shapes and verifies removal or retention as applicable. | Implemented |

## Active Project Guardrails

`ai/thoughts/design-lens.md` records no active design guardrails. The Go and Console repository instructions govern migration, the engine contract and preservation of diagnostic data. The client rename takes effect in place and the existing validated engine diagnostic path preserves the reply body.

## Open Questions and Assumptions

None for this ticket. The Restart REST operation, full retained-pack selection, and startup reconciliation have dedicated Phase 2 tickets.

## Verification Results

- PASS — `go test ./internal/cloudbackend -run '^Test(PublicationRequestIntegration|PublicationDispatchPersistence|PublishPlacement|PostgresMigrationIntegration)$' -count=1 -v` from `platform/`. All named tests and PostgreSQL subtests ran against the disposable loopback fixture in 21.506 seconds.
- PASS — `go test ./... -count=1` from `platform/`, with disposable PostgreSQL and the pinned Java integration fixture configured.
- PASS — `git diff --check` at the repository root.
- PASS — `python -I -c "import ast, pathlib; ast.parse(pathlib.Path('platform/deploy/k3s/phase1-acceptance/verify.py').read_text(encoding='utf-8'))"` at the repository root.
- NOT RUN — Deployed ingress walkthrough. PR 2.2.12 owns integrated verification. The updated runner queries the new durable pointer while retaining the version in its output. This review verified Python syntax and exercised the equivalent pointer resolution through native PostgreSQL tests.

## Residual Risks and Optional Developer Checks

No optional developer checks for this ticket. The real deployment will exercise the updated ingress runner during closeout. Same-version Java generation confirmation and recovery after Go or engine replacement remain Phase 2 integration work.

## Disposition

`clean`. The review made no implementation-artifact changes.
