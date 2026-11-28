# PR 2.1.4 Owner Applications Code Review — Cycle 2

## Scope and Repository State

Reviewed the working tree and index against `e9fb6c8` with no staged changes. The ticket diff adds the Full Cloud Create route, bearer and JWKS verification, a Goose owner/application migration, shared owner authorization, the reusable HTTPS fixture, and supporting tests and handoffs. The browser, engine and production deployment manifests are outside the ticket diff. The review traced the production listener from `cmd/loomspan-cloud` through startup, routing, authentication and native PostgreSQL. It included new files in addition to the tracked diff.

The review used the [ticket](../tickets/PR-2.1.4-owner-applications.md), [research](../research/PR-2.1.4-owner-applications.md), [implementation plan](../plans/PR-2.1.4-owner-applications.md), [testing plan](../plans/PR-2.1.4-owner-applications-testing.md), [implementation handoff](../implementation/PR-2.1.4-owner-applications.md), and the linked REST, authentication, naming and backend contracts. The PR 2.1.1 through 2.1.3 implementation handoffs establish the local baseline and the live checks still outstanding.

## Findings

No actionable findings.

The issuer client uses normal HTTPS and builds the JWKS endpoint from the configured issuer. Token headers only select a key by ID. The verifier constrains signing algorithms to the Auth asymmetric methods and checks the key's type, curve and declared restrictions. A refresh publishes one complete key set, and a failed refresh preserves its last successful timestamp. Cancellation stops an individual request waiting for the refresh while the client bounds the shared fetch. [Supabase hosted signing keys](https://supabase.com/docs/guides/auth/signing-keys) · [Supabase Auth signing implementation](https://raw.githubusercontent.com/supabase/auth/master/internal/conf/jwk.go)

The Create path has no engine call and authenticates before reaching `ApplicationOperations`. PostgreSQL enforces identity and application uniqueness. After an insert loses a race, a separate statement under `READ COMMITTED` sees the committed winner. An invalid assembled namespace rolls back the transaction. A repeat reads each existing row without updating it. The permission query combines namespace and normalized owner email in one current database read. Both successful permissions carry lifecycle state, and no-row outcomes share the same error mapping.

## Findings Resolved in This Context

None. This context wrote only the review artifact.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| A signed owner can create through the regular Full Cloud listener with a normally verified HTTPS issuer reachable from its Pod | `cmd/loomspan-cloud/main.go`, `internal/cloudbackend/backend.go`, `internal/cloudauth/jwks.go`, `deploy/k3s/testissuer` | Focused listener and TLS tests, fresh Linux production image, and isolated K3s Pod using the fixture Service DNS name and CA | Implemented |
| Ready with cold keys and issuer offline, effect-free 503, original bearer works after issuer recovery | `startupLoop.run` publishes the verifier and SQL operations after migrations, and `Backend.createApplication` verifies before parsing or store calls | `TestCreateApplicationIssuerRecovery` counts zero store calls and one fetch per attempt. Fresh Docker and Pod checks returned ready 200, Create 503 with zero application rows, and Create 201 after only the issuer came online | Implemented |
| Matching key works through 9:59, refreshes at 10:00, and issuer recovery starts a new fixed window | `Verifier.cachedKey`, `Verifier.refreshKeys` | `TestVerifierKeyCacheWindow` measures fetch time at completion and checks request counts before and at the first and recovered cutoffs | Implemented |
| Unknown `kid` fetches once, with 503 for an unavailable issuer, 401 when a successful set lacks the key and a verified caller when the key appears | `Verifier.signingKey`, `Verifier.fetchKeys` | `TestVerifierUnknownKeyRefresh`, `TestVerifierRefreshConcurrency`, `TestVerifierSharesOverlappingFailedRefresh` and `TestCreateApplicationAuthentication` cover replacement, shared attempts, cancellation, and zero app calls for failed verifications | Implemented |
| Strict signed email and anonymous claims, ignored metadata, exact REST audience, issuer and expiry, and bearer-derived ownership | `Verifier.VerifyBearer`, `Verifier.caller`, `cloudidentity.NormalizeEmail`, `verifyRESTCaller` | Signed HTTP claim and signature cases in `TestCreateApplicationAuthentication`, with both audience forms and store call assertions. Native PostgreSQL verifies body-supplied email never selects the owner | Implemented |
| Concurrent and repeated creates are idempotent, different owners reuse a slug independently, and a Deleting application reserves its slug | Goose migration 2, `postgresApplicationStore.create`, `getOrCreateOwner`, and `Backend.createApplication` | Explicit native PostgreSQL integration verifies one 201 under concurrent same-slug requests, a shared owner ID across concurrent different-slug requests, independent owners, persisted settings across restart, seeded Deleting 409, and recreation after slug release | Implemented |
| Both REST identity fields use the stored namespace, with exact lexical and prefix-dependent length checks and required creation defaults | `ValidApplicationNamespace`, `postgresApplicationStore.create`, and Goose defaults/constraints | `TestPostgresOwnerApplicationsIntegration` checks matching identities, a multi-digit prefix, 61/62-byte boundaries and diagnostic, exact names, normalization, and defaults | Implemented |
| Owner grants Manager and Caller, inaccessible and missing are indistinguishable, and a failed required lookup returns 503 before downstream work | `ApplicationOperations.RequireApplication`, `postgresApplicationStore.findOwned`, `writeApplicationError` | `TestApplicationPermission` checks fresh queries, both grants, byte-equal 404 bodies through the shared writer, Deleting disclosure only after authorization, and zero downstream work on lookup failure. Native PostgreSQL tests the actual SQL read and unavailable connection | Implemented |
| Runtime handoff to Stage, Publish and Invoke, with issuer independence across reload | `RuntimeState`, `startupLoop.run`, shared verifier, creation and current permission operations | `TestConfigReloadPublishesOneSnapshot` and the Full Cloud listener suite. The handoff names the common entry points and owner permissions | Implemented |

## Active Project Guardrails

- The design lens records no active application-specific guardrails. The review used the current ticket and linked backend contracts for product behavior.
- The production path enforces authentication and current authorization. It introduces no prompt or data transformation and no compatibility adapter. The generated fixture credentials stayed inside the named fixtures or in the HTTP runner's memory.

## Open Questions and Assumptions

- None for this ticket. The initial `Active` state is internal. The signed identity contract relies on the installation issuer verifying the supplied address, as required by the authentication roadmap.

## Verification Results

Go commands ran from `loomspan-console` with Go 1.26.5. Canonical verification used Node 24.18.0 and npm 12.0.2.

- PASS — `go test ./internal/cloudauth ./internal/cloudidentity ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud ./deploy/k3s/... -count=1` — focused authentication, lifecycle, listener and deployment suites.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgres(Migration|OwnerApplications)Integration$' -count=1 -v` — both tests executed on fresh Docker PostgreSQL 17, using the four explicit fixture environment variables, a disposable `loomspan_test_*` database and a loopback-only port. Migration coverage included baseline upgrade, offline startup recovery, restart, lock contention, failed transaction, and PostgreSQL hostname and CA checks.
- PASS — `go test ./...` and `go run ./internal/buildtool verify` — full Go suites, pinned Framework input use, explicit type checking, 612 frontend tests, and production frontend assets.
- PASS — `go test -race ./internal/cloudauth ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud -count=1` — MSYS2 gcc and `CGO_ENABLED=1`.
- PASS — `go run ./internal/buildtool build-cloud` and `go build -o ./build/loomspan-testissuer.exe ./deploy/k3s/testissuer` — Windows production and fixture binaries.
- PASS — `go run ./internal/buildtool framework-inputs version`, `go build -trimpath -ldflags "-X github.com/loomspan/loomspan-cloud/loomspan-console/internal/release.productVersion=$productVersion" -o build/pr214-fixtures/backend-image/build/loomspan-cloud ./cmd/loomspan-cloud`, and `go build -trimpath -o build/pr214-fixtures/issuer-image/loomspan-testissuer ./deploy/k3s/testissuer` — fresh Linux amd64 binaries with CGO off. The standard image built with `docker build --pull=false --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr214-local:verify build/pr214-fixtures/backend-image`, and `docker run --rm --pull never --network none loomspan-cloud-pr214-local:verify --version` printed `1.0.0-beta.10-SNAPSHOT`.
- PASS — `./build/pr214-fixtures/verify-image.ps1` — fresh production image and separate local PostgreSQL/issuer on a named Docker bridge. Readiness was 200 before the issuer started. Create returned 503 with zero rows, then 201, 200 and 201 for the original caller, their repeat and a distinct caller, respectively. The backend container ID, start time and zero restart count stayed the same. Separate ready backends returned 503 with the expected TLS failure for untrusted CA and for a mismatched hostname. An initial setup attempt used Docker's `none` network, which cannot join a second network. The successful retry used a private bootstrap bridge for PostgreSQL.
- PASS — `./build/pr214-fixtures/verify-k3s.ps1 -NodeName loomspan-pr214-review2-k3s` — fresh `rancher/k3s:v1.34.13-k3s1` node with overlay snapshots, an isolated bridge and no published Kubernetes API. The helper executed `docker exec loomspan-pr214-review2-k3s ctr -n k8s.io images import --snapshotter overlayfs /tmp/pr214-pod-images.tar`, waited for the test issuer, PostgreSQL and Cloud Pods through the node's explicit `default` context, and used a loopback-bound bridge proxy for the Pod port-forward. The production Pod was ready before the issuer listener started, resolved the fixture Service and received a refused connection. Create returned 503 and PostgreSQL stayed at zero app rows. Starting only the issuer gave 201 for `u1-sales`, 200 with the same identity for the repeat, and 201 for `u2-sales`, with two application rows. The Pod UID `4a4e56e9-3c79-4f94-8a01-c5f2a5b780dc`, container ID and restart count of zero matched before and after. The fixture CA and matching DNS SAN were used through ordinary TLS verification.
- PASS — `git diff --check e9fb6c8`, `git diff --cached --check`, and `git diff --no-index --check -- /dev/null <untracked path>` for each new ticket file — no whitespace errors. Git emitted its line-ending conversion notices for Markdown.
- NOT RUN — live deployment procedures listed in the [PR 2.1.2 readiness ledger](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) and [PR 2.1.3 observation ledger](../implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification) — prior deferrals are still open pending the designated environment and listed prerequisites.

## Residual Risks and Optional Developer Checks

The local K3s proof verifies this ticket's Pod-specific issuer behavior. The original ledgers carry the separate installer, ingress, storage and live engine checks and their prerequisites. Real Supabase email-code sign-in belongs to the post-V1 test suite, and PR 2.1.7 owns the deployed Create-to-Invoke walkthrough. The review removed all named disposable containers, images, networks and volumes it created and verified the named resources were gone.

## Disposition

`clean`
