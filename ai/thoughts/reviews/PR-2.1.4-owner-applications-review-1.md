# PR 2.1.4 Owner Applications Code Review — Cycle 1

## Scope and Repository State

Full 5-Step Pipeline, independent Step 5 against clean integration baseline
`e9fb6c8`. The index was empty. The unstaged and untracked changes comprised
the owner-application ticket and its execution artifacts, JWT/JWKS verification,
its Go dependency, the Create route, runtime composition, PostgreSQL migration,
shared ownership checks, and local HTTPS fixture and tests. The prior three
implementation handoffs established the existing listener, readiness, and
engine boundaries. The production flow reviewed was the Full Cloud listener
through startup and migration, REST authentication, and the native SQL
application store.

## Findings

No remaining actionable findings.

## Findings Resolved in This Context

### [P2] Share an in-progress JWKS fetch across overlapping verifications

- Location: `loomspan-console/internal/cloudauth/verifier.go:103`
- Scenario: Concurrent requests using valid credentials need keys from an empty
  or expired cache during an issuer outage. Previously each waiter acquired the
  refresh gate after the preceding fetch failed and started another network
  request.
- Impact: With a stalled issuer, a burst of legitimate requests can wait through
  multiple consecutive five-second HTTP timeouts before receiving 503, even
  though the single shared issuer dependency has already failed.
- Evidence: The new `TestVerifierSharesOverlappingFailedRefresh` held the first
  issuer response until a second verification arrived. Before the fix, the two
  requests performed two fetches during the same outage. The test now observes
  one fetch, both unavailable outcomes, and a successful sequential retry after
  restoring the issuer. The existing concurrency, cancellation, successful
  refresh, expiry and rotation tests also passed.
- Fix: Share the result of the fetch currently in progress. Individual requests
  can stop waiting. The issuer client's timeout bounds the fetch and a completed
  failure leaves the cache timestamp untouched and allows the next request to
  retry.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Normally trusted HTTPS issuer with distinct signed users | The fixture serves public JWKS at the configured issuer path; the backend uses hostname and CA verification | `TestIssuerFixtureHTTPS`, `TestIssuerJWKSHTTPS`, disposable K3s production Pod | Implemented |
| Ready with issuer offline; cold 503 before application work; same process recovers | Startup publishes the runtime without fetching keys; the Create adapter authenticates before calling the store | `TestCreateApplicationIssuerRecovery`, database row counts, and unchanged K3s Pod UID/container ID with zero restarts | Implemented |
| Fixed 9:59 and 10:00 expiry, retry and new successful window | Immutable snapshot timestamped at fetch completion and replaced only on success | `TestVerifierKeyCacheWindow` verifies the exact edge and counts attempts | Implemented |
| Unknown key fetches once when required, distinguishes 401 and 503, and precedes all application access | Verifier uses the configured endpoint and the REST adapter checks the result before reaching the store; overlapping callers can consume one in-progress fetch | `TestVerifierUnknownKeyRefresh`, `TestCreateApplicationAuthentication`, and the new failed-refresh concurrency regression | Implemented |
| Verified identity and exact REST audience, independent of editable metadata or body email | Claims come from the verified token, are checked by exact top-level name and type, and normalize only through `cloudidentity.NormalizeEmail` | Signed-claims matrix, wrong issuer/signature and expiry cases, body-identity probe and SQL normalization test | Implemented |
| Race/repeat, separate owners, Deleting conflict and slug reuse | PostgreSQL uniqueness, transaction and read-after-conflict semantics; owner mapping persists independently; REST maps existing states | `TestPostgresOwnerApplicationsIntegration` with native SQL, HTTP races, restart, seeded updates and deletion | Implemented |
| Exact ID and namespace, prefix boundary, and durable defaults | Namespace is the primary key, both REST fields use it, portable validation enforces the complete name, and migration supplies defaults | Native PostgreSQL tests cover ID equality, 61/62 bytes for the actual prefix, persisted defaults and unchanged settings | Implemented |
| Current Manager/Caller access, identical missing/nonowner 404, unavailable 503 before work | Shared lookup uses parameterized SQL by verified email and namespace, returns lifecycle to the owner, and maps data errors separately | `TestApplicationPermission` verifies byte-identical 404 and no downstream work; native SQL verifies owner and error outcomes | Implemented |
| Upgrade, restart and handoff to Stage, Publish and Invoke | Embedded migration applies under Goose locking; shared typed runtime operations expose authorized lifecycle state | Native baseline-to-business upgrade and restart, startup reload identity tests, documented operation and fixture entry points | Implemented |

## Active Project Guardrails

- The design lens records none. The module's data-fidelity rule is preserved.
  This change implements verified caller and application access boundaries and
  introduces no prompt or trace processing.
- The Full Cloud route uses the existing listener and runtime and preserves
  the standalone profile's existing access rules. The issuer and application
  store survive reload while reloadable settings update.

## Open Questions and Assumptions

- The configured issuer is dedicated to this installation and its enabled
  sign-in methods verify control of the email they supply, as required by the
  roadmap. The real email-code sign-in has its assigned post-V1 test owner.
- An overlapping caller consumes the same pending fetch result. A request
  that arrives after a fetch completes can trigger its own fetch when the
  ticket's empty, expired or unknown-key condition still applies.

## Verification Results

Commands ran from `loomspan-console/` unless stated otherwise. Native Windows
verification used Go 1.26.5, Node 24.18.0 and npm 12.0.2.

- PASS — `go test ./internal/cloudauth ./internal/cloudidentity ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud ./deploy/k3s/... -count=1`.
- FAIL before fix — `go test ./internal/cloudauth -run '^TestVerifierSharesOverlappingFailedRefresh$' -count=1` — reproduced two fetches for overlapping requests.
- PASS after fix — `go test ./internal/cloudauth -count=20` and `go test -race ./internal/cloudauth ./internal/cloudbackend ./internal/testissuer ./cmd/loomspan-cloud -count=1` with MSYS2 gcc and `CGO_ENABLED=1`.
- PASS before and after the fix — `go test ./internal/cloudbackend -run '^TestPostgres(Migration|OwnerApplications)Integration$' -count=1 -v` — fresh PostgreSQL 17 containers bound to ephemeral loopback ports with explicit disposable fixture settings. Both named tests executed in each run.
- PASS after the fix — `go run ./internal/buildtool verify` — type checking, 612 frontend tests, asset verification and the canonical Go suite.
- PASS after the fix — `go test ./...` as a standalone run.
- PASS after the fix — `go run ./internal/buildtool build-cloud` and `go build -o ./build/loomspan-testissuer.exe ./deploy/k3s/testissuer`.
- PASS — Linux amd64 production Go and issuer fixture builds using the verified Framework version and `CGO_ENABLED=0`; `docker build --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr214-local:verify build/pr214-fixtures/backend-image`.
- PASS — `pwsh -NoProfile -File ./build/pr214-fixtures/verify-k3s.ps1 -NodeName loomspan-pr214-k3s-overlay` — rebuilt production image in a new K3s v1.34.13 overlay node with unpublished API. Initial readiness 200, refused issuer connection and Create 503 with zero application rows. On starting only the issuer, Create statuses were 201/200/201 with `u1-sales`, `u1-sales` and `u2-sales`, and two application rows. Pod UID `6b570f3e-ddf6-4313-a3a9-e54f4e5749db`, container ID `containerd://3be7512a76dfa17ad7af6910616ed299a9f33feefbd0a0f406f47ccab968853e`, and restart count 0 matched before and after. Initial node wait observed no registered nodes and was retried after node registration. The fixture node, network, image tags and temporary password and image archive were cleaned up.
- PASS — from repository root, `git diff --check` and `git -c core.autocrlf=false diff --no-index --check -- /dev/null <file>` for every untracked ticket file.
- NOT RUN — designated installation commands in the PR 2.1.2 and PR 2.1.3 ledgers. The developer's explicit live-check deferral remains in force. The disposable issuer Pod check above independently established this ticket's acceptance.

## Residual Risks and Optional Developer Checks

- The inherited installer, storage, ingress and engine observations remain open
  under their existing designated-environment prerequisites. The Pod proof here
  exercises the normal production issuer verifier with its own fixture inputs.
- Membership-backed 403, Cloud UI sign-in and MCP, and actual application
  deletion are assigned to downstream phases.

## Disposition

`fixes-applied`. A fresh Step 5 context is required.
