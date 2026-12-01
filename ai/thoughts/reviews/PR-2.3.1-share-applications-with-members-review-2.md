# Application membership and authorization code review, cycle 2

## Scope and Repository State

Reviewed the PR 2.3.1 working-tree diff against `a43cbe0`, the untracked membership implementation, migration, and tests, and the ticket's research and plans. The index contained no changes. Planning and research from subsequent tickets remained outside this review. Traced the production Full Cloud startup and REST mux through shared admission, SQL queries and row locks, publication and staging work, engine dispatch, and history writes.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Grant access before sign-in and discover every accessible application with the actual role and configured documentation URL | `00009_application_memberships.sql` keys only assignable roles to namespace and email. `application_memberships.go:47` builds discovery from the configured origin. `application_memberships.go:95` normalizes edits and `:183` locks the namespace row around old-role selection and change. Owner stays on `cloud_applications`. | `TestPostgresApplicationMembershipIntegration` observes the grant before an owner record exists for that address, then checks signed discovery for owned, Manager, Caller, inaccessible and empty cases. It checks repeat creation, immutable ownership and rejected roles. | Implemented |
| Authorize ordinary operations once and permit Manager lifecycle and settings | `applications.go:104` selects the application and actual role from a single lookup and enforces the minimum. `application_operations.go` covers staging, publication, settings, variables and reads. `application_status.go:85` admits once before its namespace-scoped snapshot. `staging.go:62` and `publication_store.go:180` preserve lifecycle locking by namespace. | `TestApplicationMembershipREST`, `TestApplicationPermission`, and `TestPostgresApplicationMembershipLifecycleIntegration` check inherited permissions, the shared status call, Manager Stage, Validate, Publish, Restart, receipt reads, history, variable and settings changes, actor attribution and unchanged data after denied calls. | Implemented |
| Preserve request admission after a role change and check access afresh on each request | `application_operations.go:55` authorizes before reading Publish input. The publication store locks and selects by namespace. `invocation.go:30` owns Caller admission and Deleting and requests-enabled gates before body handling or dispatch. | `TestPostgresApplicationMembershipAdmissionIntegration` changes the role between Publish admission and persistence, confirms Publish finishes, compares the revoked poll with a missing app, verifies 403 after downgrade and dispatches a Caller Invoke. It also verifies no effects in Deleting. | Implemented |
| Return matching shared and REST outcomes and retry safely on access failure | `applications_rest.go:59` verifies the bearer at the transport edge. `:80` maps shared application errors. `application_operations.go:194` checks Manager and Deleting before changing the requests switch or appending its audit entry. | `TestApplicationMembershipSettingsParity` verifies both entry paths for Owner, Manager, Caller and an isolated lookup failure against the real persistence and audit paths. `TestApplicationMembershipREST` checks authentication before discovery storage. `TestApplicationMembershipStartupResponse` runs the production readiness wrapper. | Implemented |
| Preserve audit history and actor attribution | `application_memberships.go:125` appends effective transitions after commit. `operations_log.go` preserves explicit null role fields for membership changes and reports writing failures. Staging and publication write the actual admitted actor. | `TestPostgresApplicationMembershipIntegration` checks ordered history, normalized member email, previous and new roles, no-op behavior and a failed append with a successful membership change. `TestPostgresApplicationMembershipLifecycleIntegration` checks Manager provenance in storage and public history. | Implemented |
| Use the installer origin and reuse authorized operations across interfaces | `install.ps1:642`, `manifests/backend.yaml:31`, `cmd/loomspan-cloud/main.go:38` and `cloudbackend/startup.go:75` pass and validate the origin. Discovery uses this value and the stored namespace to build the URL. The Phase 3 wire contract and phase handoff schedule the MCP and browser consumers and the OpenAPI endpoint. | `TestApplicationMembershipPublicOrigin` covers malformed origins. Signed SQL discovery checks the configured absolute URL through the local REST server. The Go suite includes the deployment renderer. | Implemented for this milestone |

## Active Project Guardrails

No active entries in the design lens. The shared operations own permission checks for REST and future browser and MCP adapters in accordance with the Full Cloud interface contract. Runtime and SQL callers use the new signatures directly. Stored role values and audit fields follow the Phase 3 wire contract.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `go test ./internal/cloudbackend -run 'TestApplicationMembership|TestApplicationPermission|TestPostgres(ApplicationMembership.*|Migration|OwnerApplications)Integration' -count=1 -v` executed the PostgreSQL cases against a disposable loopback instance.
- FAIL — `go test ./... -count=1` from `platform` with the same disposable PostgreSQL settings. The Full Cloud and installer packages passed. An unmodified `internal/applicationclient` TLS test reported the transport-unavailable classification at its one-second deadline during the parallel run.
- PASS — `go test ./internal/applicationclient -run '^TestTransportUsesOptionalCustomCAWithoutWeakeningVerification$' -count=5` from `platform`.
- PASS — `go test -p=3 ./... -count=1` from `platform` with disposable PostgreSQL. The full lower-concurrency run included the TLS test and passed across every package.
- PASS — `go build -o build/phase3-review2-loomspan-cloud.exe ./cmd/loomspan-cloud` from `platform`.
- PASS — `go run ./internal/buildtool framework-inputs verify` from `platform` verified 232 inputs.
- PASS — `git diff --check a43cbe0`.

## Residual Risks and Optional Developer Checks

Packaged Java and live installation checks were outside the fixture boundary for this ticket. The lightweight loopback engine covers the changed admission and provenance, and the SQL fixture covers migrations and data changes. Phase 3 schedules cross-interface coverage with its browser and MCP entry points. No additional developer check is required for this review.

## Disposition

Clean. This review made no implementation changes.
