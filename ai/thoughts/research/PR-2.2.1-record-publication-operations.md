---
date: 2026-11-29
repository: loomspan-cloud
branch: main
commit: 05fa9f8766ad047c68455ab4e17bee82e9ff5b53
ticket: ai/thoughts/tickets/PR-2.2.1-record-publication-operations.md
tags: [go, publication, postgres, engine]
---

# Publication receipts and identity research

## Research Question

How does Phase 1 accept, dispatch, confirm, and serve a publication, and which persisted facts distinguish an accepted request from a current publication or a request that reached the engine?

## Summary

Phase 1 persists one Publish row per request before dispatch. The application points to its current publication by target version. The schema allows only `publish` and uses a unique constraint across all target versions in an application. One transaction records confirmation and advances current only when no newer receipt exists. The engine identity is populated by the result transaction after the exchange begins, so an interrupted Phase 1 pending row without an identity cannot prove that nothing was sent.

## Repository State

`main` was clean and aligned with its local tracking ref `origin/main` when research began. The checkout has commits for all seven Phase 1 tickets and the later common `platform/` layout and roadmap updates. This step adds the research artifact only.

## Current Behavior and Data Flow

1. `platform/internal/cloudbackend/publication_rest.go:22` verifies the bearer token and current Manager permission for both routes. The POST checks `Deleting`, decodes `selectedRevisionId`, and calls the shared Go operation. GET passes namespace and request ID to the store and returns HTTP 200 for a found receipt regardless of its operation outcome, 404 for an unknown ID, and 503 on lookup failure. The only registered publication routes are Publish and by-ID lookup.
2. `platform/internal/cloudbackend/publication.go:110` holds a namespace-level Go admission gate across store acceptance and placement in the in-process queue. Before insertion, `publication_store.go:140` opens a transaction and uses `staging.go:54` to recheck the owner and application state with `FOR UPDATE OF a`. It checks the selected revision and already-published outcome, reads its digest, and performs a complete ZIP read and hash verification while the lock is held. Missing ZIP yields a re-upload selection response before ID allocation. `publication_store.go:201` resolves an uncertain transaction commit by reacquiring the application row lock and reading the original ID.
3. `platform/internal/cloudbackend/publication.go:297` reads and verifies the ZIP again, inspects it, selects a target, sends a new Validate call, and selects a target again after validation. It sends the exact ZIP through `Client.Install` directly after that second selection. The phase document calls out that the original pod UID and JVM instance ID are only stored after the call. No separate durable dispatch marker exists. `engine_observation.go:130` admits a sole watched, nonterminating pod with a connected authenticated snapshot. `EngineTarget` includes pod and instance identity and omits namespace generation. `RefreshEngine` at line 162 reads the fresh authenticated instance limited to the requested pod/JVM. `platform/internal/applicationclient/instance.go:34` already decodes a generation ID for every namespace entry.
4. `platform/internal/applicationclient/publication.go:150` defines `InstallDisposition` and `InstallResult`. The method at line 174 sends `POST /internal/v1/publish` over a new authenticated connection, marks the request ambiguous after connection handoff when a definitive reply is missing, distinguishes a provably unsent call, accepts 204, and consumes text diagnostics for definite rejection. The name mismatch is in Go, while the HTTP route already uses `publish`.
5. `platform/internal/cloudbackend/publication.go:284` treats 204 as definitive for new Publish and triggers independent routing refresh. An ambiguous result starts the caller wait and dispatch hold from the exchange's `ObservedAt` timestamp. The match at line 406 requires the intended JVM, namespace and target version. It releases the queue on observation and separately records the older receipt's outcome. The 90-second queue clock, 30-second caller confirmation wait and 60-second dispatch hold all live in process memory. There is no startup reconciliation of the request table yet.
6. `platform/internal/cloudbackend/publication_store.go:258` changes pending rows to outcomes and permits unconfirmed rows to become succeeded. The same update writes `pod_uid` and `instance_id`. Success and failure take the application lock. The unconfirmed-progress update only locks its own request. Successful current advancement at line 294 checks higher `acceptance_order` without filtering by newer status. This permits late success on the older ID and preserves a prior current version when the newer request is queued or failed.
7. `platform/internal/cloudbackend/publication_store.go:112` resolves current by namespace and target version and returns that version, the revision ID and digest. `invocation.go:35` checks that this durable current exists before routing, then uses the live eligible namespace rather than comparing its version to the stored one. The generic `Application.CurrentPublication` scan in `applications.go:90` and `:153` reads the raw pointer. Its remaining consumers are the Publish admission existence check and fixtures. The current-publication helper also has Go integration callers.

## Key Components

- `platform/internal/cloudbackend/migrations/00004_publication_requests.sql:4` defines the composite receipt key `(namespace, request_id)`, unique `(namespace, target_version)`, immutable staged revision/digest FK, status and timestamp constraints, serial acceptance order and latest-order index. `operation` is constrained to `publish`. The application FK at line 33 references `(namespace, target_version)`. Both pod and JVM identify a dispatch together. Succeeded and unconfirmed rows require both. There is no generation field or explicit absence field.
- `platform/internal/cloudbackend/pack_store.go:23` opens confined `os.Root` handles and rejects a namespace symlink or replaced directory. `readStoredPack` at line 83 uses `Lstat`, checks regular mode and `SameFile`, then reads bounded bytes and compares SHA-256. A metadata-only retained-file check does not exist. `ensure` at line 114 is used when staging under the application lock. A production retention remover has not been implemented.
- `platform/internal/cloudbackend/migrate.go:17` embeds `migrations/*.sql`. `:20` loads the embedded files and `:41` notes startup locking around Goose application. `startup.go:93` constructs the publication store with the live SQL handle and durable pack path after startup prerequisites.
- `platform/internal/cloudbackend/publication_store.go:236` already reads `operation` as a stored string for by-ID results. There is no latest-operation or last-confirmation query helper. `confirmed_at` belongs to the request and is only present on success.

## Affected Areas

| Area | Current behavior and evidence |
| --- | --- |
| Receipt identity | Phase 1 versions and request IDs are generated independently with `rand.Text()`. Fixture helper `seedConfirmedPublication` gives them identical values, hiding code paths that conflate them. |
| Pointer migration | The old FK validates only the matching namespace/version, while application code only sets current on successful Publish. The baseline fixture SQL directly updates `current_publication`, including in `invocation_integration_test.go:183` and `:185`. |
| Acceptance and ZIP lifetime | The application lock serializes Stage and Publish acceptance. The accepted receipt persists the revision and digest. The application has no trimming implementation. The integration test manually removes a ZIP before admission. |
| Original engine evidence | Phase 1 outcome updates may set or clear pod/JVM fields. A queued request has neither, and a previously in-flight request interrupted before writing its outcome may look the same. The ticket's pre-send durability boundary and Restart generation fields do not exist. |
| Scope boundaries | PR 2.2.7 owns the history/download surface, PR 2.2.8 owns the Restart HTTP route and generation-based confirmation, PR 2.2.9 owns startup reconciliation and restore, and PR 2.2.10 owns the public latest-operation and status routes. |

## Existing Tests and Fixtures

- `platform/internal/cloudbackend/publication_integration_test.go:94` uses a disposable Postgres database, local signed owner tokens and a fake HTTPS engine. The upgrade subtest at line 98 seeds migration 3 and checks staging data and exact ZIP preservation. The scoped REST subtest at line 141 covers durable request lookup, foreign IDs and publish outcomes, including ZIP removal before admission at line 259. The transaction subtest at line 367 seeds P, accepts A, records A unconfirmed, accepts B, and exercises pending, failed and succeeded B before recording A’s late success. It preserves A’s first confirmation through retries. It does not seed a successful Phase 1 current row before running a newer migration or reopen the database for those late-success assertions.
- `platform/internal/cloudbackend/publication_test.go:98`, `:210`, `:310`, and `:354` cover queue deadlines, caller confirmation, ordering when persistence is delayed, and releasing the queue before durable confirmation. Its in-memory store is an implementation of `publicationStore`. `publication_rest_test.go:15` checks Publish handler authorization and response shapes. `platform/internal/applicationclient/publication_test.go:24` checks the wire route and result dispositions against loopback TLS.
- `platform/internal/cloudbackend/database_integration_test.go:84` hardcodes a four-file migration inventory. `:237` through `:274` require an explicitly configured loopback fixture and create isolated databases. `platform/deploy/k3s/README.md:356` lists the required `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and `LOOMSPAN_TEST_PGPASSWORD_FILE` variables and disposable database naming requirement.
- `platform/internal/cloudbackend/publication_deadline_test.go:18` gates real exchange timing behind `LOOMSPAN_TEST_STAGE_DEADLINE=1`. `publication_java_integration_test.go:19` requires `LOOMSPAN_TEST_STAGE_ENGINE_JAR` as well as Postgres. The default test command does not exercise either gated boundary.

## Dependencies and Operational Constraints

Go and the Docker CLI are present in the checkout environment. The pipeline orchestrator provisioned a disposable PostgreSQL 17 loopback fixture for later stages. Scoped client, queue, and handler checks use loopback or in-memory fixtures. Executable migration and persistence evidence uses the disposable PostgreSQL fixture through the repository's existing test harness. No suite was run during research.

## Historical Context

Phase 1 implementation lives in commits `502af6f` through `28dec27`. `68c6107` moved the current Go packages into `platform/`. The [Phase 2 lifecycle handoff](../phases/go-backend-phase-2-publication-lifecycle.md#handoff) explicitly identifies the post-send evidence gap. The [confirmation rules](../future/go-backend-roadmap.md#unconfirmed-publications) distinguish most recent acceptance, terminal confirmation, durable current and live serving. The [engine request contract](../future/execution-engine-api.md#internal-api-requests) already calls this wire operation Publish. The [Phase 2 REST contract](../future/phase-2-rest-api.md#publication-and-packs) defines by-ID receipt behavior, including the interrupted-before-dispatch outcome owned by recovery.

## Open Questions

- Existing Phase 1 pending records with no original identity are indistinguishable at the point of migration. The documents define how recovery treats provably unsent versus possibly sent Phase 2 records, and the Phase 2 ticket requires migrating existing successful current publications. The user has authorized breaking changes during development with no active deployments. There is no documented requirement for recovery of interrupted Phase 1 requests without original identity.
