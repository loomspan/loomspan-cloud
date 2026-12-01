# Retained publication promotion testing plan

## Change Summary

Verify the production REST and HTTP MCP promotion paths, their common Manager admission and the imported ZIP. Use actual disposable SQL for retained versions, application access, current pointers, validation and audit. Compare the stored destination bytes and the source's served download alongside the tool response. [Implementation plan](PR-2.3.6-promote-a-retained-publication.md) · [Ticket](../tickets/PR-2.3.6-promote-a-retained-publication.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Portable ZIP rewrite | A second transform produces a new digest or changes authored content outside the namespace fields. | Byte equality across independently executed rewrites, stored SHA-256 comparison, and exact content checks for the companion body, skill documents and assets. |
| YAML paths | Mutable resolved nodes can alter unrelated alias users. The new name can be interpreted as a non-string token. | Structured assertions on both edited fields and unrelated references using aliases, flow maps, explicit tags, and a namespace with YAML-special spelling. |
| Admission and side effects | A Manager of only one target could stage across the other boundary or trigger a pack read. A second check could deny a request after it was admitted. | Count access lookups and source reads directly. Use signed role combinations through REST and MCP. Pause source reading across a membership downgrade and allow the admitted request to complete. |
| Ordinary import state | Duplicate imports could repeat validation or audit, a failed transform could replace the previous report, or a staged import could advance the current publication. | Exercise real row locking and pack store, capture the validation command and SQL/log snapshots, and observe serving status or a local Invoke before and after the import. |

## Existing Coverage and Environment Constraints

- `platform/internal/publicationpack/pack_test.go` has `fixtureArchive` and `fixtureEntry` with controllable names, compression and file modes. `TestPackLimits`, `TestPackLayout`, `TestPackZIPMetadata`, and `variables_test.go` cover the portable parser. The package fixture can build source bytes in memory. Use `archive/zip` independently to read rewritten entry names and bytes, and call ordinary `Inspect` as the destination gate.
- `platform/internal/cloudbackend/reviewed_packs_integration_test.go` supplies `startReviewedPackFixtureWithObservation`, `startReviewedPackFixtureWithInvoke`, and controlled authenticated engine exchanges. Use `seedConfirmedPublication` in `publication_integration_test.go` to seed confirmed records referencing normally staged fixtures, or existing fixture Publish calls where serving confirmation is needed. `pack_history_integration_test.go` has pack downloads and exact digest comparison. `staging_integration_test.go` covers concurrent Stage, newest revision, and retry behavior. `application_memberships_integration_test.go` provides signed membership and direct admission tests.
- Use the PR 2.3.5 production Full Cloud MCP test listener and `mcp.StreamableClientTransport` with signed bearer tokens. Recheck the actual fixture helpers when the prerequisite lands. For the same Manager use separate `authenticated` REST and canonical `/mcp` audience tokens. Keep this test on the same local runtime and Postgres database across both calls so it proves retry behavior.
- SQL integration uses `postgresFixtureSettings` and requires `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` and `LOOMSPAN_TEST_PGPASSWORD_FILE` for dedicated disposable loopback Postgres. Check verbose results for skips. Required engine evidence uses the local TLS engine fixture. Neither real companion access nor a packaged engine JAR is needed. The browser administration workstream uses the same operation later. [Phase completion evidence](../phases/go-backend-phase-3-access-and-companions.md#completion-evidence)

## Failing Test First

- Name `TestPromotionREST`.
- Type production REST routing and signed-token fixture.
- Location `platform/internal/cloudbackend/promotion_rest_test.go`.
- Arrange a signed user and a seeded destination with Manager access, using the adjacent REST fixture and a counted `applicationStore`. Submit a blank `publicationVersion` to the new POST path. Assert 400 for the normal invalid input result, and zero source lookups and pack reads.
- Expected pre-fix failure is 404 because the production router does not have the promotion route. Ordinary input parsing and authorization errors become observable after implementation.

## Tests to Add or Update

### 1. `TestRewriteNamespacePreservesContent` and `TestRewriteNamespaceSameApplication`

- Type package unit test in `platform/internal/publicationpack/promotion_test.go`.
- Assemble an explicit namespace directory, regular Store and Deflate files, UTF-8 and CP437 authored names where supported, executable file mode, mixed-ending YAML frontmatter with a CRLF Markdown body, and execution YAML containing connections and nested executor data. Include both a source-qualified explicit reference and a third-party qualified reference in an unchanged skill file. Include unqualified local reference names and an asset path containing the source namespace as a relative component.
- Independently transform the same bytes twice to the same long, valid destination. Compare complete ZIP bytes and digests, inspect the candidate under its destination, and check exact path and mode expectations through a separate ZIP reader. Compare all non-edited file bytes exactly, including the companion body and the entire skill files. Check parsed frontmatter and execution values at the two edited fields and at unrelated namespace-shaped values. Reinspect the original source and verify its bytes did not change. Include execution without an owner key and compare that entire entry byte for byte.
- Assert same-namespace output is byte for byte equal to the original ZIP, including authored metadata and the original compressed payload. Stage still applies normal preflight on that path.

### 2. `TestRewriteNamespaceYAMLIsolation` and `TestRewriteNamespaceLimits`

- Type package unit test in `platform/internal/publicationpack/promotion_test.go`.
- Exercise the companion `name` as an alias and as the original definition of an alias used by `description` or `metadata`. In execution cover `loomspan` or `executor-config` reached through an alias, an explicitly anchored owner key reused as unrelated data, and a modified anchored mapping also used by an unrelated section. Assert that the unrelated consumer still sees the source spelling and all nested values. Include flow mappings, plain and quoted keys, valid non-specific string tags, and destination `true` or `null` in a no-long-name fixture. Check that the ordinary parser still discovers the same variables and their destination owner paths. Check deterministic ZIP bytes in the alias cases as well.
- Build a valid retained archive with enough deterministic stored padding and root paths that longer destination metadata causes the 1,000,000-byte candidate limit to fail. Exercise expanded contents near 10,000,000 bytes in a separate compressed fixture and verify that a candidate oversized after rewriting is rejected by ordinary `Inspect`. Include a malformed ZIP or namespace path escaping the verified root and verify a structured `PreflightError`. Independently test a longer destination whose qualified namespace/local pair exceeds 64, even though both component names pass separately.

### 3. `TestPromotionREST` and `TestPostgresPromotionAdmissionIntegration`

- Type signed REST and direct runtime tests in `platform/internal/cloudbackend/promotion_rest_test.go` and `promotion_integration_test.go`.
- Cover the registered POST pattern, bounded body, valid media type, missing/wrong-type fields, blank selector and trailing JSON. Verify the normal startup 503 and a wrong audience or missing bearer 401. Exercise inaccessible scope 404, accessible insufficient role 403, admission store unavailability as the existing retryable 503, and destination Deleting as 409. Parse public responses to verify standard bodies rather than comparing only statuses.
- Count access calls through an injected `applicationStore` and count pack reads through the retained operation's reader seam. Deny source or destination separately and assert zero pack reads. With both admitted, pause or hook the retained read, downgrade one accepted membership in SQL, then finish the call. Assert the original promotion completes and a new call observes the lower role. Include a same-namespace call with one admission and the ordinary lifecycle check. Use synchronization channels or fixture callbacks at the relevant boundary, without a timing sleep.

### 4. `TestCloudMCPPromotionIntegration`

- Type full HTTP REST and MCP integration in `platform/internal/cloudbackend/promotion_integration_test.go`.
- Establish two applications under different owners and a verified non-owner Manager in both. Normally stage the source ZIP and retain its publication. Advance the source to a newer publication so the selected original version is retained and no longer current. Give the destination a serving publication, unique administrative settings, a saved variable set missing a name required by the original source, and a lightweight serving or status fixture.
- Call REST promotion with the Manager bearer. Inspect the ZIP and metadata sent to `/internal/v1/validate` to prove destination configuration and a transformed root, and return findings. Verify ordinary missing-variable feedback using destination variable availability. Confirm persisted revision provenance names the acting Manager and the status or a local Invoke continues to use the former destination publication. Confirm the transient operation never sends Publish to the engine or allocates a publish receipt.
- Through the actual Full Cloud HTTP MCP endpoint, check `tools/list` declares `promote_pack` with exactly the three required string arguments. Call it for the same source version and confirm the byte-identical retained staged ZIP, same revision ID, same actor and timestamp, and same original completed invalid report and report time. Confirm only one validation and one corresponding ordinary destination `push` for those two requests. Use the retained downloads and history API as public evidence, with SQL/file counters for side effects.
- Stage different bytes in the destination, then re-promote the original source version and verify a new revision and `push`, equal candidate bytes and digest to the first import, and otherwise ordinary staging and validation. Verify the Manager's actor and the new revision's timestamp through ordinary history. Download the original source again by retained version and compare SHA-256 and exact bytes. Verify source staging/history and destination serving publication stayed intact.

### 5. `TestPostgresPromotionRejectionsIntegration` and `TestPostgresPromotionConcurrencyIntegration`

- Type disposable Postgres and controlled engine tests in `platform/internal/cloudbackend/promotion_integration_test.go`.
- Exercise source-only and destination-only Managers, Caller on one target, wrong-app publication version, missing version, pending publication, and a selected retained object made unavailable in the temporary fixture pack store. Use representative errors on MCP as well as REST. Assert destination current staged ID, prior validation payload and time, row count, existing ZIP paths and digests, and push/publish count remain unchanged. Repeat the side-effect checks with a valid source whose local skill combined with the longer destination exceeds the qualified-name limit. Compare the source history before and after.
- Overlap two identical imports of the same retained version using the existing Stage validation barrier. Verify both produce the same destination revision, with one new staging row and one push, and share the in-flight/completed validation as ordinary staging does. With placement unavailable, confirm promotion returns normal validation-unavailable feedback with the accepted destination revision visible and the previous publication still current. A subsequent retry after placement recovery uses normal validation for that revision.

## Safe Verification Commands

Run from `platform/`. Provide only the disposable loopback fixture variables described above for the SQL commands.

- Initial red routing check `go test ./internal/cloudbackend -run '^TestPromotionREST$' -count=1 -v`.
- Deterministic rewrite and format regression `go test ./internal/publicationpack ./internal/skillidentity -count=1`.
- Focused REST, MCP and SQL verification `go test ./internal/cloudbackend -run 'Test(PostgresPromotion|CloudMCPPromotion|PromotionREST)' -count=1 -v`.
- Related suites `go test ./internal/cloudbackend -run 'Test(PostgresStagingIntegration|PostgresApplicationMembership|ReviewedPublicationIntegration|CloudMCPPackTransferIntegration|.*PackHistory)' -count=1 -v`.
- Full safe suite `go test -p=2 ./... -count=1` with disposable PostgreSQL enabled. Confirm `git diff --check` in the repository root.

## Optional Developer Checks

None. The live companion suite and browser administration delivery are separately scheduled. [Phase 3 handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff)

## Exit Criteria

- [x] The pre-implementation routing test fails with the intended missing-route result.
- [x] Independent package transformations produce identical bytes and preserve all required authored content.
- [x] Focused integration tests execute with disposable PostgreSQL and pass for REST, HTTP MCP, admission, side-effect denial and ordinary staging.
- [x] The full Go suite passes, including existing staging, retained history, validation and publication behavior.
- [x] Executable evidence traces each acceptance criterion and confirms that only ordinary destination staging is created.
- [x] The test run stays on disposable local fixtures.
