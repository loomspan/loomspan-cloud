---
date: 2026-11-30
repository: loomspan-cloud
branch: main
commit: a43cbe0957977c0dcb4c07c9d13398786d21390d
ticket: ai/thoughts/tickets/PR-2.3.1-share-applications-with-members.md
tags: [cloud-backend, application-permissions, memberships, publication, postgres]
---

# Application memberships and authorization research

## Research Question

Where do the existing Cloud operations authenticate, check application access, enforce lifecycle state, and record actors? What contracts and local fixtures govern the introduction of non-owner application access?

## Summary

The shared `RequireApplication` resolves applications by owner email for both recognized permissions. Most management REST handlers call it through `authorizeManager`, then call helpers or stores with an already-selected namespace. Stage, Validate, Publish, Restart, all three setting writes, variable writes, and status still have a downstream owner filter. Invoke has a shared admission function, but the REST handler calls that function separately from dispatch. Owner creation and the signed-user verifier already provide a normalized, stable identity.

## Repository State

Observed at 17:04 Pacific on November 30. `main` was at `a43cbe0957977c0dcb4c07c9d13398786d21390d`, with a clean worktree and index and no divergence from the local `origin/main` reference. Research was read-only apart from this artifact.

## Current Behavior and Data Flow

### Identity, creation, and admission

- `platform/internal/cloudbackend/applications_rest.go:65` requires exactly one Authorization header and delegates to the signed bearer verifier with audience `authenticated`. The verifier constructs the caller from a verified, normalized email. `Caller` has a private email field and `Email()` access. `platform/internal/cloudauth/verifier.go:19`, `:30`, `:74`, `:162` and `platform/internal/cloudidentity/email.go:6`.
- `CreateApplication` accepts a verified caller and calls `postgresApplicationStore.create`. Creation resolves or allocates the owner's stable numeric ID and creates or retrieves the owner/slug pair in a read committed transaction. A separate statement observes a concurrent winning insert. The namespace is the application primary key. The REST handler chooses 201, 200 on repeat, or 409 when a Deleting row reserves that slug. `platform/internal/cloudbackend/applications.go:61`, `:104`, `:145`, `platform/internal/cloudbackend/applications_rest.go:17` and `platform/internal/cloudbackend/migrations/00002_owner_applications.sql:2`.
- `RequireApplication` recognizes Manager and Caller permissions, rejects an empty caller before querying, and runs `findOwned` for either permission. It maps `sql.ErrNoRows` to `ErrApplicationNotFound`, and wraps other lookup failures in `ErrApplicationAccess`. `writeApplicationError` emits 401 for invalid credentials, 404 for no application access, and 503 when access cannot be verified or a required issuer fetch fails. There is no insufficient-role error or 403 path here. `platform/internal/cloudbackend/applications.go:36`, `:53`, `:70`, `:94` and `platform/internal/cloudbackend/applications_rest.go:73`.
- Startup embeds and applies Goose SQL migrations, then constructs `RuntimeState` with the verifier, application store, operation helpers, and engine observation dependencies. Recovery starts on the runtime lifetime and queries active namespaces/publication state directly. It does not authenticate a user. `platform/internal/cloudbackend/migrate.go:16`, `platform/internal/cloudbackend/startup.go:22`, `:73`, `platform/internal/cloudbackend/publication_recovery_store.go:15`, `:35`, `:142`.

### Existing REST operations and downstream access checks

REST route registrations are in `platform/internal/cloudbackend/backend.go:32`. Apart from creation and Invoke, the routes below authenticate and call `RequireApplication` through `authorizeManager` in `platform/internal/cloudbackend/publication_rest.go:23`.

| Operation | Downstream behavior and current evidence |
| --- | --- |
| Stage and explicit Validate | REST checks Deleting, decodes bounded ZIP or explicit revision selection, and passes the app and caller to `stage`/`revalidate`. Both SQL paths take the owner-filtered `lockOwnedApplication`, which checks Deleting in the locked snapshot. Stage checks the lock before persisting pack bytes and staged metadata. Validation reads by namespace/revision and coalesces in-flight work by that key. `platform/internal/cloudbackend/staging_rest.go:18`, `:59`, `platform/internal/cloudbackend/staging.go:62`, `:118`, `:181`, `:265`, `:281`, `:319`. |
| Reviewed Publish and Restart | REST checks Deleting and submits through the publication queue. The SQL admission path takes the owner-filtered row lock before selecting a reviewed revision or confirmed Restart origin and allocating a receipt/version. Receipt/confirmation handling and recovery use the durable application namespace/request identity. `platform/internal/cloudbackend/publication_rest.go:43`, `:77`, `platform/internal/cloudbackend/publication.go:115`, `:147`, `platform/internal/cloudbackend/publication_store.go:180`, `:222`, `:432`. |
| Status, latest operation, and receipt by ID | Status re-reads the application using `findOwnedApplication` in the same read-only repeatable-read transaction as latest operation and last confirmation. Latest operation and by-ID REST reads directly query namespace or namespace/request ID after admission. Serving status uses the current publication and live engine eligibility separately from the latest receipt. `platform/internal/cloudbackend/application_status_rest.go:12`, `:30`, `platform/internal/cloudbackend/application_status.go:33`, `:72`, `:83`, `:107`, `platform/internal/cloudbackend/publication_rest.go:119`. |
| Pack history and download | The transport parses optional `includeValidation` or one selector. The helper reads retained metadata by namespace, and downloads by namespace and selected digest. SQL list results carry `staged_by` and confirmed publication `actor`. This path does not do another owner lookup. `platform/internal/cloudbackend/pack_history_rest.go:14`, `:34`, `:55`, `platform/internal/cloudbackend/pack_history.go:75`, `:121`, `:138`, `:181`, `:203`. |
| Variables | List reads configured names by namespace and never returns values. Writes check Deleting in REST, validate input, then transactionally use the owner-filtered application lock. Set/remove persist by namespace and name and log the supplied actor after commit. Variables can be read by internal publication work independently of user admission. `platform/internal/cloudbackend/variables_rest.go:25`, `:46`, `:121`, `platform/internal/cloudbackend/variables.go:98`, `:115`, `:144`, `:162`, `:204`. |
| Runtime settings | REST checks Deleting and decodes typed settings. All three SQL helpers take the owner-filtered row lock before updating by namespace. Requests enabled reports an effective change, and its REST handler appends the setting log only for that change. Trace and timeout writes apply their existing value validation. `platform/internal/cloudbackend/application_settings_rest.go:17`, `:60`, `:100`, `platform/internal/cloudbackend/application_settings.go:17`, `:38`, `:60`. |
| Operations log | REST reads the per-namespace file after the Manager check. The log is append-only JSONL under the configured application logs mount, serialized within the process by namespace. `append` reports write failures and does not return them to callers. Read snapshots the file size and skips malformed entries. `platform/internal/cloudbackend/operations_log_rest.go:7`, `platform/internal/cloudbackend/operations_log.go:16`, `:35`, `:44`, `:82`. |
| Invoke | REST verifies the user then calls `admitInvocation` for Caller, Deleting, and requests-enabled checks. The handler validates a bounded JSON payload and passes the returned app/caller to `backend.invoke`. The dispatch helper checks current confirmed publication by namespace, selects an eligible engine, and sends verified email as subject with issuer `loomspan-cloud` and no skill roles. `platform/internal/cloudbackend/invocation_rest.go:20`, `platform/internal/cloudbackend/invocation.go:20`, `:34`, `:54`. |

The staging actor comes from the currently supplied caller and survives a same-digest retry because the current staged revision is returned instead of being rewritten. Publish and Restart persist the submitted actor on acceptance and use it for acceptance and outcome log records. The retained published history selects the actor from the successful Publish origin. `platform/internal/cloudbackend/staging.go:118`, `:145`, `:270`, `platform/internal/cloudbackend/publication_store.go:222`, `:236`, `:436`, `:466` and `platform/internal/cloudbackend/pack_history.go:181`.

## Key Components

- `platform/internal/cloudbackend/staging.go:62` is the common owner-filtered locking helper. It is used by staging, validation selection, publication admission, setting writes, and variable writes. No other non-test `lockOwnedApplication` callers were present.
- `platform/internal/cloudbackend/applications.go:98` is the owner-filtered non-locking lookup. The only non-test consumers are `findOwned` and status.
- `platform/internal/cloudbackend/server.go:67` handles the startup route gate. `http_policy.go:14` applies per-operation response budgets.
- `platform/deploy/k3s/install.ps1:6`, `:609`, `:649` validates the public hostname, sends it to the ingress renderer, and documents the resulting HTTPS origin. `platform/deploy/k3s/manifests/backend.yaml:29` passes mission timeout arguments to Go, without a hostname argument. `platform/internal/cloudconfig/config.go:25` and `decode.go:162` currently contain issuer, Postgres and mission timeout startup inputs, with no public installation URL.

## Affected Areas

| Area | Contract and current gap |
| --- | --- |
| Membership and resource identity | Ownership remains unique and fixed. The DB currently has only `cloud_owners` and the application's non-null `owner_id`. No member table, discovery query, member mutations, or role-change actions exist. The wire contract uses role values `Owner`, `Manager`, `Caller`; only the latter two are assignable. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 3 access and discovery wire shapes](../future/phase-3-api.md#discovery-and-access) |
| Current access and lifecycle | Each ordinary shared operation checks current access once for its target. Infrastructure failure is retryable 503, absent or unrelated is 404, and admitted-but-insufficient role is 403. Deleting must prevent side effects for new management writes and Invoke. Recovery remains a system activity. [Application permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 3 responsibilities](../phases/go-backend-phase-3-access-and-companions.md#access-control-responsibilities) |
| Discovery URL and interface milestones | Discovery carries the absolute installation URL for `/api/cloud/v1/applications/{applicationId}/openapi.json`; the route itself arrives in PR 2.3.7. PR 2.3.3 owns authenticated companion discovery and derives the canonical public MCP URL from installer input. PR 2.3.5 exposes retained operations and member management through MCP. PR 2.3.10 delivers discovery, docs, status, Stage, and Validate in the browser. Other browser management belongs to the administration UI workstream, and V2 delivers browser Invoke. [Wire operations](../future/phase-3-api.md) · [Interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase handoff](../phases/go-backend-phase-3-access-and-companions.md#handoff) |
| Audit | The existing entry struct has no email, previousRole or newRole fields. The wire contract requires explicit null for the missing side of addition/removal, and no access-change entry for a no-op. PR 2.3.2 adds skill-role grants and atomic cleanup on removal, and takes the effective skill roles at Invoke admission. [Phase 3 audit schema](../future/phase-3-api.md#access-changes-in-the-operations-log) · [Best-effort history](../future/go-backend-roadmap.md#application-operations-log) · [Skill role ticket](../tickets/PR-2.3.2-grant-application-skill-roles.md) |

## Existing Tests and Fixtures

- `platform/internal/cloudbackend/applications_rest_test.go:58`, `:118`, `:146` provides a local signed identity issuer and injects an `applicationStore` into a running route fixture. `TestApplicationPermission` at `:317` tests owner lookup, invalid credentials and lookup failures. `TestPostgresOwnerApplicationsIntegration` at `applications_integration_test.go:20` covers creation and repeat behavior against isolated SQL.
- `platform/internal/cloudbackend/staging_rest_test.go:71`, `publication_rest_test.go:109`, `:192`, `application_status_rest_test.go:10`, `application_settings_rest_test.go:15`, `:107`, `:154`, `pack_history_rest_test.go:18`, `variables_rest_test.go:17`, and `invocation_rest_test.go:36` cover existing transport shapes and inputs with local fixtures. These fixtures can distinguish credential failure from any store call and check engine dispatch counts.
- `platform/internal/cloudbackend/reviewed_packs_integration_test.go:200`, `:382`, `publication_integration_test.go:105`, `restart_integration_test.go:75`, `pack_history_integration_test.go:124`, `application_status_integration_test.go:185`, and `application_requests_integration_test.go:10` use disposable SQL with lightweight engine/observations for relevant lifecycle flows. `operations_log_integration_test.go:87` covers actor, mutation and best-effort append-failure behavior. Existing permission fakes rely on the owner-only lookup and do not cover membership changes or their interaction with in-flight work.
- `platform/internal/cloudbackend/database_integration_test.go:239` gates SQL integration on `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB`, and `LOOMSPAN_TEST_PGPASSWORD_FILE`. `postgresIsolate` at `:254` uses disposable databases, and `serveFixture` at `:295` starts the actual HTTP server on loopback. `platform/deploy/k3s/README.md:397` documents the test setup. Real Java tests separately gate on a packaged engine JAR, for example `staging_java_integration_test.go:153`. No tests or live services were run during research. `go` and `docker` were found on PATH. `postgres` and `initdb` were absent from PATH, and Docker daemon availability was not checked.

## Historical Context

Commit `6a1c147` delivered Phase 2 operations history and `a4b6060` delivered Phase 2 closeout. The [Phase 2 closeout ticket](../tickets/PR-2.2.12-verify-phase-two-lifecycle.md) already stated the wider 401/404/403/503 application contract and request-lifetime admission. Phase 2 could exercise that behavior only with Owner, which explains the current equal treatment of Caller and Manager in the lookup.

## Open Questions

The absolute installation URL is fixed by the wire contract and the deployment already has the hostname. The checkout does not yet expose that value inside Go, leaving the exact installer-to-runtime input and local fixture injection to planning. No product decision was needed to finish research.
