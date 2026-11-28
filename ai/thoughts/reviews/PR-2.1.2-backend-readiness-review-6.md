# PR 2.1.2 Backend Readiness Code Review — Cycle 6

## Scope and Repository State

Reviewed the tracked and untracked ticket changes against PR 2.1.1 checkpoint `502af6f`. The scope was the Full Cloud command, its HTTP lifecycle and config reader, native PostgreSQL and Goose, the K3s installer, its manifests and operator instructions, and the PR 2.1.3 handoff. The review followed the readiness ticket, its application namespace, REST and storage contracts, and the research, planning, testing and implementation artifacts. The index had no staged changes.

## Findings

No actionable findings remain after the fix below.

## Findings Resolved in This Context

### [P2] Apply the Invoke budget to request-body reads at ingress

- Location: `loomspan-console/deploy/k3s/manifests/ingress.yaml:13` and `loomspan-console/deploy/k3s/manifests/ingress.yaml:21`
- Scenario: A client sends a 20,971,520-byte Invoke request or the one-byte-over case at 300 KiB/s, taking about 68 seconds to transfer.
- Impact: The previous ingress configuration overrode the write timeout alone. Traefik retained the entrypoint's default 60-second request read deadline and could end the transfer before Go received its bytes, even within Go's 90-second budget. That preempted Go's boundary handling. [Traefik entrypoint defaults](https://doc.traefik.io/traefik/v3.8/reference/install-configuration/configuration-options/) · [Traefik router timeouts](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/http/routing/router/)
- Evidence: The expanded installer test failed against the prior manifest with an unexpected ingress route. It passed after the change. Go already applies the route deadline to body reads and response writes.
- Fix: Set the read and write budgets to 210s on Publish and 90s on Invoke. Require both fields in the Traefik CRD preflight. The streaming route retains its unlimited write budget and the entrypoint's read policy. The operator instructions and implementation handoff include a rate-limited boundary upload for the designated ingress fixture.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Encrypted first install and fail-closed unattended rerun | Installer creates the immutable passphrase Secret before the retained encrypted RWX claim. Reconcile verifies recorded identities and projections. | Normal installer fixture verifies order, protection from drift and no replacement. Encrypted-volume proof, prompt observation and persisted marker require the designated cluster. | Implemented, live evidence pending |
| 2. Credential-free production example | `cloud.example.yaml` and the strict `cloudconfig` parser use the real startup and reloadable layout. | Production example test verifies the mounted password path, interval, quota defaults, explicit zero and inheritance. | Implemented |
| 3. Local namespace and quota validation | `cloudidentity.ValidApplicationNamespace` reuses portable syntax and enforces 61 characters. Snapshots use literal keys and isolate invalid entries. | Parser and reload tests exercise malformed entries, unknown applications, length, leading-zero identity, inheritance and recovery without application SQL. | Implemented |
| 4. Correct issuer in the same process | Startup only parses the HTTPS issuer locally and rereads invalid configuration. | Production command serve-path test changes malformed and HTTP issuers to a valid offline HTTPS issuer before readiness on the original listener. | Implemented, deployed repeat pending |
| 5. Publish and Invoke budgets and request forwarding | Go applies 210s and 90s to exact POST routes. Traefik has matching read and write budgets and a streaming catch-all. | Installer checks the effective rendered rules, Go tests check deadlines, body reads and flushing. The real HTTPS fixture must still exercise timing and exact boundary transfers. | Implemented, live evidence pending |
| 6. Shared-volume cross-node locking | Static NFSv4.1 engine trace projection uses the same backing directory as Go's CSI subPath. | The mount options are reviewed and tested through the installer. Two actual schedulable nodes and the lock hold, contend and release sequence are required. | Implemented, live evidence pending |
| 7. HTTPS service and persistent Go replacement | One `Recreate` backend, a ClusterIP Service, HTTPS IngressRoute and durable, scoped directory mounts. | The installer renders the deployment contract. The packaged Linux image served loopback readiness. HTTPS, pod replacement and pack-marker persistence require the designated deployment. | Implemented, live evidence pending |
| 8. Invalid config and offline Postgres recovery | Startup separates local validation, capped database retry and migration-gated readiness. | The Full Cloud listener and native PostgreSQL fixture exercised 503 to 200 without listener replacement after restoring the connection. | Implemented, deployed repeat pending |
| 9. Atomic reload and restart-only startup changes | `Backend.Runtime` reads one atomically published snapshot. Reload preserves valid settings across read, parse and validation failures. | The running-loop test verifies concurrent reads, multiple changed fields, skipped namespace recovery and restart-only issuer edits under the race detector. | Implemented |
| 10. Locked Goose migrations and storage boundaries | The normal startup embeds the baseline and applies versions with the Goose PostgreSQL session locker. Mounts isolate credentials, configuration and writable scopes. | Native PostgreSQL tests establish two independent lock contenders, one applied version/effect, restart, rollback and a failing unready listener. Local bootstrap validates modes and seed retention. Actual mount, namespace and Secret boundaries require deployed verification. | Implemented, live evidence pending |

## Active Project Guardrails

The design lens has no active project-specific entries. The root roadmap instruction and Console scope and data-fidelity instructions apply. This change leaves the existing standalone entry point in place, keeps the Cloud configuration and credentials on explicit mounts, and preserves the narrow engine pod observation permissions for PR 2.1.3.

## Open Questions and Assumptions

The developer's authorized local scope includes a disposable loopback database. Live verification awaits the designated non-production K3s context, HTTPS hostname and interruptible PostgreSQL fixture. The installer prerequisites specify the supported Traefik and Longhorn profiles.

## Verification Results

- FAIL before the fix — `go test ./deploy/k3s -run '^TestInstallerContract$' -count=1` — the regression assertion found the missing route read timeout.
- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s -count=1` — rerun after the fix through the production Go and installer entry points.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig -count=1` — MSYS2 MinGW and `CGO_ENABLED=1`.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — disposable cached `postgres:17-alpine` with loopback-only publishing. Exercised offline recovery and restart, blocking lock and exactly-once application, failed migration transaction and readiness, and TLS trust and name checks.
- PASS — `go run ./internal/buildtool verify` — rerun after the fix with Go 1.26.5, Node 24.18.0 and npm 12.0.2. Verified the frontend build, manifest, type checks, 612 Vitest cases and the Go suite.
- PASS — `go test ./...` — separate full rerun after canonical verification.
- PASS — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version` and `go run ./internal/buildtool framework-inputs version` — the linked executable and verified Framework inputs both reported `1.0.0-beta.10-SNAPSHOT`.
- PASS — `docker run --rm --pull=never --network none loomspan-cloud-pr212-local:verify --version` — the cached Linux image reported `1.0.0-beta.10-SNAPSHOT`. Its normal runtime entry point separately served 503 as UID 10001 on a temporary loopback port without config. The bootstrap shell from the current manifest ran twice in an isolated local container and confirmed preserved config and modes for config, trace and operator recovery directories.
- PASS — `git diff --check 502af6f` and `git -c core.safecrlf=false diff --no-index --check -- NUL $path` for each of the 35 untracked ticket paths — no whitespace issues. The installer and README PowerShell snippets passed AST parsing.
- NOT RUN — `install.ps1 -Mode Initialize`, closed-stdin `-Mode Reconcile`, `-Mode Recover`, and the README's authorized `kubectl` and HTTPS responder procedures — target context, ingress hostname and interruptible database are pending. The recovery check also requires a designated replacement cluster and restored volume.

## Residual Risks and Optional Developer Checks

Live deployment, encryption, preservation, scoped mounts, HTTPS wire behavior and two-node locking remain required authorized-environment evidence. The [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) records the procedures and prerequisites. The TLS-dependent checks are linked from PR 2.1.3, and the storage and HTTPS responder checks can run before that Secret is issued. No live environment was queried.

## Disposition

- `fixes-applied`. The resolved ingress gap requires a new independent review context.
