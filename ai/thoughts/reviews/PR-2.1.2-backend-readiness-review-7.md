# PR 2.1.2 Code Review — Cycle 7

## Scope and Repository State

Independently compared the checkout against the clean PR 2.1.1 baseline at `502af6f4511b87940bc6c3f9860b99c1a14c1476`. There were no staged changes or intervening commits. The reviewed work included the tracked Full Cloud command, composition and module changes, the untracked Go runtime and test files, embedded and fixture SQL, the K3s installer, manifests, image recipe, operator instructions, and the PR 2.1.3 handoff link. Read the ticket, roadmap contracts, implementation and test plans, research, and implementation handoffs without using earlier reviews.

Followed the Full Cloud entry point from listener bind and readiness gating into startup validation, bounded PostgreSQL connection attempts, Goose session locking, reload publication, and shutdown. Followed the installer from explicit context selection through namespace setup, preflight, Secret and claim creation, bootstrap, trace projection and state recording, and then through unattended reconciliation and the replacement-cluster restore path.

## Findings

No actionable findings.

The native pgx path uses explicit host, port, database, user, password projection and TLS policy. The Goose provider's version check executes with the session lock held, which the two-contender fixture verifies. Startup publishes database and configuration together after migrations. Reload builds a new private snapshot before replacing its pointer. The listener cancels and waits for its startup worker and then closes the owned database.

The installer uses create-only storage operations on initialization, checks the recorded identities and resource shape before reconciliation, and keeps bootstrap access distinct from workload mounts. The required TLS projection can delay Go startup independently of storage setup. The documented audit and Pod visibility prerequisites account for Longhorn's handling of the passphrase in its share-manager; the fixture records equality rather than credential contents. The Traefik CRD supports overriding request read and response write timeouts per route. The actual CNI and transport behavior remain environment checks. [Longhorn encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/) · [Longhorn RWX](https://longhorn.io/docs/1.13.0/nodes-and-volumes/volumes/rwx-volumes/) · [Traefik IngressRoute](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/)

## Findings Resolved in This Context

None. This context made no implementation, configuration, test, or handoff edits.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| 1. Encrypted fresh storage and fail-closed unattended rerun | `deploy/k3s/install.ps1` uses hidden input, immutable Secret creation before the retained encrypted claim, and stored binding and share identities. | Installer executable fixture proves sequencing, no create/delete during routine reconcile, unchanged objects, forbidden and missing resource handling, and drift failures. Bootstrap shell preserves installed file bytes on a second seed. Interactive prompt, Longhorn encryption and retained marker verification remain pending. | Implemented |
| 2. Credential-free example and parser | `deploy/k3s/cloud.example.yaml`, `internal/cloudconfig/decode.go` and `config.go`. | `TestProductionExample` parses the shipped YAML, verifies the password-file reference, interval, quotas and explicit zero with inheritance. | Implemented |
| 3. Local namespace and quota validation | `internal/cloudidentity/namespace.go` combines the portable grammar with the owner prefix and 61-character cap. `decodeOverrides` independently handles each entry by literal namespace. | Namespace boundary, malformed and duplicate entries, valid independent overrides, and effective quotas are exercised by Cloud parser and loop tests. The startup read precedes native database connection. | Implemented |
| 4. Invalid issuer to offline HTTPS readiness | `decodeStartup` locally validates issuer syntax and `prepare` rereads invalid startup input. No issuer request occurs in startup. | `TestFullCloudReadinessRecoversOnSameListener` probes malformed and HTTP issuers before recovery with a locally valid offline issuer. Deployed identity evidence remains pending. | Implemented |
| 5. Go and ingress Publish/Invoke budgets, streams, and body boundaries | `http_policy.go`, `server.go` and `manifests/ingress.yaml` apply 210 seconds and 90 seconds to the exact POST routes, with no ingress buffering or smaller ceiling configured. Ordinary responses retain streaming. | Local deadline, timed body read, flush and cancellation tests plus rendered route assertions passed. Live wire timing and inclusive/one-over body forwarding remain pending. PR 2.1.5, 2.1.6 and 2.1.7 own Stage byte counting, real Publish and the real Invoke rejection. | Implemented |
| 6. Different-node exclusive locking | The management CSI mount and engine NFSv4.1 projection use one Longhorn share and one trace directory. The README specifies two actual node names and hold, contention and release observations. | The fixture verifies the rendered projection and drift rejection. Two-node contention remains pending on the designated volume. | Implemented |
| 7. Deployment, scoped storage, ingress and replacement | `backend.yaml` configures one Recreate replica, ClusterIP Service and readiness probe, read-only config, separate mounted Secrets, writable pack and trace paths. `identity.yaml` places pod list/watch in the engine namespace. | Rendered mounts, RBAC, Service, route and restart policy checks passed. The built Linux process as UID/GID 10001 served 503 on loopback with no config. Public HTTPS, actual mount properties and replacement-pod persistence remain pending. | Implemented |
| 8. Bad config and offline database recovery | `startup.go` polls invalid file settings, holds readiness during connection failures, then runs migration. | Production serve-path test and real pgx connection gate both transitioned the original listener from 503 to 200. Deployed Pod UID, container ID and restart count remain pending. | Implemented |
| 9. Runtime reload, atomic publication and last-valid retention | `ReadReloadable` ignores startup values and publishes a complete new snapshot only after global validation. Skipped entries remain independent of valid neighbors. | `TestConfigReloadPublishesOneSnapshot` drives the poll loop with alternate snapshots, independent readers, startup edits, removed overrides, malformed and missing files, invalid global settings and corrected entries. | Implemented |
| 10. Goose lock, version once, failure readiness and mounts | `migrate.go` embeds baseline SQL, uses Goose session lock and applies pending versions on the locked session. Required mTLS paths, NFS lock options and scoped storage are declared in manifests. | PostgreSQL 17 fixture proves same-listener recovery, baseline and subsequent startup, two blocked sessions before release and one committed result, failed transaction, unready status, TLS trust and wrong-host handling. Kubernetes mount facts and shared-volume capabilities remain pending. | Implemented |

## Active Project Guardrails

- The Full Cloud entry point continues to share the Console proxy without exposing the standalone Console routes. Canonical Console verification and the full Go suite completed.
- The readiness/runtime work preserves prompt and trace data fidelity. It adds no prompt or data classification, sanitization, or change to recorded content. Configuration and migration diagnostics retain actionable stages and fields without reporting PostgreSQL passwords.
- The applicable design lens records no active project-specific guardrail. The roadmap, ticket, module instructions and pinned Framework build inputs govern this checkpoint.

## Open Questions and Assumptions

- The developer authorized the local checkpoint. The non-production K3s context, HTTPS hostname and interruptible PostgreSQL fixture are still to be designated for deployment evidence. There was no ambient context or remote database use.
- The dedicated Traefik and Longhorn profiles and the required engine client TLS Secret stay as planned. The existing implementation handoff distinguishes target designation from the checks that need PR 2.1.3's Secret.

## Verification Results

Commands below used Go 1.26.5 from `loomspan-console/` unless indicated.

- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s` — included the PowerShell installer through fake kubectl.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — four subtests ran against a fresh PostgreSQL 17 container started with `--pull=never`, an ephemeral loopback port and a temporary password file. The fixture container and file were removed.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig` — native Windows with `CGO_ENABLED=1` and MSYS2 mingw64 gcc.
- PASS — `go run ./internal/buildtool verify` followed by `go test ./...` — Node 24.18.0 and npm 12.0.2, 612 frontend tests, asset generation and verification, and both Go suite invocations.
- PASS — `go run ./internal/buildtool build-cloud`, `go run ./internal/buildtool framework-inputs version`, and `./build/loomspan-cloud.exe --version` — the pinned inputs and executable both reported `1.0.0-beta.10-SNAPSHOT`.
- FAIL — `docker build --network none --pull=false --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr212-local:review7 .` — the Debian package-install layer is outside the network-disabled build cache and could not resolve Debian repositories. The retry below completed with the ordinary build network configuration.
- PASS — `docker build --pull=false --file deploy/k3s/Dockerfile --tag loomspan-cloud-pr212-local:review7 .` and `docker run --rm --pull=never --network none loomspan-cloud-pr212-local:review7 --version` — rebuilt the image from the fresh Linux amd64 Go artifact using the same release linker setting, then observed the pinned version.
- PASS — `curl.exe --silent --max-time 1 --output NUL --write-out '%{http_code}' http://127.0.0.1:<ephemeral-port>/readyz` — the disposable Cloud image used UID/GID `10001:10001` and returned 503 without its config mount.
- PASS — `docker run -i --rm --pull=never --network none --user 0 --cap-drop ALL --cap-add CHOWN --cap-add DAC_OVERRIDE --cap-add FOWNER --cap-add FSETID --read-only --tmpfs /data --tmpfs /initial --entrypoint /bin/sh loomspan-cloud-pr212-local:review7 -ec 'tr -d "\r" | sh -e'` — fed the actual bootstrap script and assertions over stdin. Observed scoped config, trace and recovery permissions, plus preservation of original YAML bytes on a second invocation.
- PASS — PowerShell AST parsing of the installer and the README's PowerShell snippets, and Python `compile()` of its responder — parsed the installer and all 16 executable README blocks.
- PASS — `git diff --check 502af6f` plus direct PowerShell whitespace inspection of 35 untracked ticket files — checked trailing whitespace and final newlines without staging.
- NOT RUN — designated K3s `install.ps1 -Mode Initialize`, closed-stdin `-Mode Reconcile`, scoped storage probes and lock commands, public HTTPS timing, K3s Pod and readiness checks, and `-Mode Recover` — developer designation and the exact applicable prerequisites in the [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification) are pending.

## Residual Risks and Optional Developer Checks

Environment-dependent acceptance evidence remains pending under the accepted handoff. It includes fresh Longhorn encryption, retained identities and bytes, direct NFS network isolation, actual cross-node locking, ingress timings and body forwarding, Pod replacement and restoration. Run storage and ingress responder checks independently once the designated environment is available. The required management TLS Secret and actual Java/Go mount checks are tracked by PR 2.1.3. No optional developer checks.

## Disposition

`clean` for the developer-authorized local checkpoint. No actionable findings or implementation edits in this fresh review.
