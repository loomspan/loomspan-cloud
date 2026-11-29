# Retained pack history and download testing plan

## Change Summary

Exercise the Manager's offline history and exact ZIP download against the ready Full Cloud backend. Verify the metadata and original bytes across staging, successful publication, same-version Restart and late confirmation.

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| Manager boundary | A foreign caller learns about a revision or its bytes | Signed requests with expired or tampered tokens, missing access, another application's ID and another application's selector |
| History provenance | Stage changes or later operations rewrite older metadata or make the wrong entry current | Compare REST entries with database-confirmed actor, timestamp and originating pointers after a same-version Restart and late A/B/C confirmation |
| Storage transfer | Missing files, corrupt bytes, another namespace or a duplicate digest return the wrong data | Exercise both selectors, exact size, binary equality and independently computed SHA-256, and check unavailable ZIPs are omitted |
| Optional feedback | Default listing exposes full validation or unavailable rechecks erase prior advice | Assert absent vs explicit null vs complete object by field presence. Compare the saved result including timestamp and diagnostics. |
| Side effects | Listing or download depends on Java, writes files, or establishes a hold | Disconnect the pod watch, compare file mtime and receipt/staging counts, and verify a read cannot stop later eligible removal |

## Existing Coverage and Environment Constraints

The existing `TestPostgresStagingIntegration` covers identity, exact storage bytes, reusing a file when an older digest is staged again and the staging report lifecycle. The red and parser cases can follow `TestValidateRoute` in `platform/internal/cloudbackend/staging_rest_test.go`, using `routeRuntime`, `newRESTIssuer`, `applicationSpy` and `assertMessage`. The current owner-only permission store has no reachable lower-role case that returns 403. Both routes reuse the Manager authorization operation that Phase 3 extends.

`TestPublicationRequestIntegration/restart_receipts_share_origin` exercises store-level Restart with distinct receipt identities. The native publication deadline test exercises lost 204 replies, authenticated refresh and signed receipt polling. `startReviewedPackFixture` uses mTLS, a controlled pod watch, a signed issuer and the ordinary Go state and pack root. Its request helper is POST-specific. Add a small signed GET helper in the new integration file. Reuse the storage and request assertion helpers from the existing tests.

Native tests require the disposable loopback PostgreSQL variables documented in [K3s verification](../../../platform/deploy/k3s/README.md#local-postgresql-integration). Each case uses a dedicated test database and a temporary pack root. The normal focused tests need no real Java process or Kubernetes cluster. The broad suite can use the matching Framework build recorded in the [timeout pin handoff](../implementation/PR-2.2.4-select-mission-timeouts.md#framework-candidate-and-build).

## Failing Test First

- Name. `TestRetainedPackRoutes`.
- Type and location. Full Cloud handler test in `platform/internal/cloudbackend/pack_history_rest_test.go`.
- Arrange. Register the ready backend with the signed issuer and an application spy. Use otherwise valid history and download URLs with no bearer. They should both hit the Manager gate.
- Assert. Both return 401 JSON with the Bearer challenge and no ZIP header. The route currently returns 404. Keep the assertion through implementation and extend the cases below once the mux is wired.

## Tests to Add or Update

### 1. `TestRetainedPackRoutes`

Use the ready handler/issuer double for the authorization and request-shape cases that end before a metadata read.

- Check no bearer, tampered signature, application access lookup failure, and missing or foreign application. For a malformed query on an inaccessible application, assert the established authorization outcome rather than query feedback. Confirm no unauthorized response carries `X-Content-SHA256`.
- With an authorized caller check 400 for a missing download selector, empty value, both selectors, repeated selector with equal values, repeated mixed empty value, unknown extra parameter and malformed escaping. Check invalid, duplicate and unknown list options. Use a raw query setter for malformed escapes if the test URL constructor disallows them. Encode a real opaque selector normally in native success cases.
- Check exact matching with whitespace-padded IDs, SQL-incompatible NUL or invalid UTF-8, and path-like opaque text in the native test. Expect unknown 404 for any nonempty value that does not equal a stored selector. The raw query mismatch cases should remain JSON and have no download header.

### 2. `TestRetainedPackHistoryIntegration`

Add this signed native PostgreSQL case to `platform/internal/cloudbackend/pack_history_integration_test.go`. Use `stageSQLBackend` and the controlled placement fixture with engine-call observation. Seed through the ordinary staging/publishing path where it is the subject of the test. Use narrowly seeded actor metadata for an original stager or publisher distinct from the signed Manager, which the owner-only baseline cannot otherwise create.

- Begin with no packs. Both arrays decode as empty and their JSON fields contain arrays rather than null. Stage A and complete a saved invalid or valid report with a nonempty diagnostic. Publish A through fresh valid validation or use a known confirmed receipt fixture if the original completed diagnostic is invalid. Stage B while engine placement is unavailable so the current staged pointer differs from the durable current publication and B has no completed report. Include another superseded ZIP with removable metadata plus a known pending or failed Publish row. Verify those unconfirmed operations contribute no published entry.
- Exercise default, `includeValidation=false`, and `includeValidation=true`. Inspect entry objects as raw JSON to distinguish omission and null. Decode the complete object to compare every saved report field, including `completedAt` against the saved `checked_at`. Compare stager/time and publisher/first-confirmation against durable rows. Test the independent markers and the deterministic descending timestamp order with stable opaque-ID ties where practical.
- Apply an accepted and confirmed store-level Restart using `acceptRestart`, `recordDispatch` with original JVM and generation evidence, and the normal `record` path. Read history again. It still has one published entry for A with the original publisher and first confirmation and the current marker. The Restart's separate by-ID receipt remains readable.
- Verify signed 200 ZIP reads by A's original staged revision ID and by A's publication version. Compare the exact binary body, type, private cache policy and lowercase hex digest computed from source bytes. Use the inclusive 1,000,000-byte Stage builder pattern from `staging_rest_test.go` for one round trip. Reuse a digest via more than one revision so list projection stays per selector while the physical file is shared. Snapshot file modification time before reads and compare afterward.
- Create another namespace and store its own selector and pack. Under the first namespace, each of the other application's real selectors returns 404. Under the inaccessible namespace, a foreign bearer gets the same response as a missing app. Test selection by the wrong selector type as well. An authorized read of an existing Deleting application's retained history follows the normal Manager-read policy from by-ID receipts.
- Remove a superseded eligible fixture ZIP. Verify both absent projections and selectors return 404, with other retained rows unchanged. Check a symlink or nonregular file and an altered regular file as unretained using safe temporary files and portable cases. Move or replace the temporary root in an isolated subtest to assert a distinct 503 for operational failure, without leaking filesystem locations. A historical download performs no durable writes and cannot protect the digest from later eligible removal.
- Download older A offline, publish a different B or C version to make A noncurrent, and use the downloaded bytes in ordinary Stage and Publish when the engine is available again. If using B as an earlier staged-but-unpublished pack, publish it before making the rollback selection. Verify a new revision and publication version, the durable current marker moves to the new originating request, and the engine receives byte-identical ZIP data. Confirm that the original A selectors still yield the same bytes and original provenance. Retained reads record zero engine requests while the local Java peer or placement is unavailable.

### 3. `TestRetainedPackLateConfirmationIntegration`

Use a second native PostgreSQL case in `pack_history_integration_test.go` with signed routes, a local mTLS peer and a controllable authenticated namespace snapshot. Reuse the existing `publicationOperations.exchange` test seam and `publicationObservationPeer`. Prefer a real local connection drop on A's Publish using the `http.Hijacker` pattern from `TestPublishOutboundDeadline`. Invoke the unchanged production exchange from the seam and, for A's ambiguous result only, move its observation time back by the configured hold so the real queue releases without a minute of wall-clock waiting. Set the seam before requests start and verify the ambiguous disposition from the real exchange. The opt-in real-clock test supplies independent timer evidence.

1. Give A, B and C staged ZIPs with distinguishable bytes. Drop only A's installed response. Withhold a matching snapshot. Assert that A keeps its original 202 unconfirmed receipt and no A entry in published history at this point. Use the native receipt store progress where necessary to avoid relying on goroutine scheduling.
2. Confirm B normally and confirm C afterward. Assert each successful receipt and that C is now durable current. Then allow the controlled refresh to return A's version in the same authenticated JVM. Wait on the signed GET until A's durable receipt reports success. Record A's original publisher and actual later confirmation. Verify exactly one Publish exchange for A.
3. Disconnect placement. List and download A, B and C by their original version IDs. A's history time matches its late confirmation, B remains succeeded by ID, and C alone is current. Check their exact bodies and digests. The fixture can use the original stamped identities from PostgreSQL and the signed by-ID and pack APIs as separate witnesses.

## Safe Verification Commands

- Red. `go -C platform test ./internal/cloudbackend -run '^TestRetainedPackRoutes$' -count=1 -v`.
- Focused. `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration)$' -count=1 -v` with the disposable PostgreSQL environment.
- Related. `go -C platform test ./internal/cloudbackend -run '^(TestRetainedPackRoutes|TestRetainedPackHistoryIntegration|TestRetainedPackLateConfirmationIntegration|TestPublicationRequestIntegration|TestReviewedPublicationIntegration|TestPostgresStagingIntegration|TestPostgresExplicitValidationIntegration)$' -count=1` with the same fixture.
- Broad. `go -C platform test ./... -count=1` with disposable PostgreSQL and matching pinned Java. Run `git diff --check` and check whitespace in new files as well.

## Optional Developer Checks

None.

## Exit Criteria

- [x] The red test exposes the absent routes before code changes. The implemented routes exercise Manager authorization and complete query/error coverage.
- [x] Required native suites run with real PostgreSQL and pass. History includes exact original provenance, independent markers, optional completed advice and late successes. Retained ZIP tests prove exact bytes, SHA-256 and rollback through ordinary operations.
- [x] Same-version Restart verification preserves the originating publication history. A late original Publish remains downloadable after two newer successes.
- [x] Broad Go verification and tracked/untracked whitespace checks pass.
- [x] Fixtures touch only signed loopback services, test databases and temporary pack directories.
