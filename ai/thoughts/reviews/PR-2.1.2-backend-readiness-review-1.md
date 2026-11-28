# PR 2.1.2 Backend Readiness Code Review — Cycle 1

## Scope and Repository State

Reviewed the Full 5-Step Pipeline change against local baseline `502af6f4511b87940bc6c3f9860b99c1a14c1476`. The index was empty. Scope included tracked modifications and all untracked ticket files: the command and its listener, configuration and namespace rules, Postgres and Goose, Go HTTP budgets, the K3s installer and rendered assets, image packaging, tests, plans, and implementation handoff. Traced the shared Console composition into its empty Cloud router and followed the mounted data and Secrets from install through readiness. Excluded archived PR 1 assets and adjacent repositories from changes. The developer's authorized checkpoint covers local execution and leaves the deployed acceptance evidence pending a designated fixture.

## Findings

No actionable findings remain after the fixes below. The installed controller's behavior and storage boundaries still require the designated K3s fixture.

## Findings Resolved in This Context

### [P2] Keep malformed PostgreSQL host settings in the configuration reread loop

- Location `loomspan-console/internal/cloudconfig/decode.go:155` and `loomspan-console/internal/cloudbackend/startup.go:56`.
- An operator could enter `localhost:5432` in `startup.postgres.host` while also supplying the required `port`. The decoder accepted the host, and startup left the configuration reread loop with an unusable host fixed for that process. Correcting the YAML then required a restart.
- Adding the case to `TestFullCloudReadinessRecoversOnSameListener` reproduced the database retry at one second where a configuration reread was expected at two seconds. Reject bracketed addresses and colon-containing non-IP hosts locally, name the separate port field in the diagnostic, and preserve bare IPv6. The same test now verifies a corrected file advances the existing listener to readiness. It also checks malformed HTTPS and HTTP issuer values through the configuration loop.

### [P3] Link the conditional deployment checks from the receiving ticket

- Location `ai/thoughts/tickets/PR-2.1.3-engine-observation.md:52` and `ai/thoughts/implementation/PR-2.1.2-backend-readiness.md:63`.
- PR 2.1.3 accepted reruns after cert-manager issues the client TLS Secret. Its Pipeline notes had no direct link to the artifact that lists which checks need the Secret and which can proceed independently. A fresh context had to infer the scope and prerequisites from the sending ticket and its handoff.
- Linked the specific pending-verification section from the receiving Pipeline notes and linked back to those notes. Kept the absent environment designation distinct from a future Pod event reporting a missing Secret. No cluster outcome was recorded.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Implementation evidence | Independent verification | Result |
| --- | --- | --- | --- |
| Encrypted RWX initialization, passphrase reuse, unavailable prerequisite | `install.ps1` and `manifests/storage.yaml` require the node-side Secret before the claim and check recorded storage identities before workload writes. Reconcile never recreates missing storage. | `TestInstallerContract` verifies ordered create, synthetic Secret input and stable object identity. `TestInstallerRejectsStorageDrift` verifies missing and forbidden reads and changed UID/share/claim metadata. | Implemented. The terminal prompt, encrypted volume, marker bytes and equality-only comparison on an actual unattended rerun remain pending. |
| Credential-free example | `cloud.example.yaml` and the production parser implement both sections, defaults, independent per-quota inheritance and explicit zero. | `TestProductionExample` loads the shipped file. | Implemented. |
| Local override validation and isolation | `cloudidentity.ValidApplicationNamespace`, `decodeOverrides` and `QuotasFor` use the literal namespace without any DB call. | Parser and namespace tests cover the 61-character boundary, absent namespaces, invalid siblings and zero. The reload integration checks skipped state and recovery. The same literal lookup applies across recreation. | Implemented. Application creation and quota consumers belong to their later tickets. |
| Reject malformed and HTTP issuer, then become ready with HTTPS issuer offline | URL validation is local. `startup.go` polls invalid file contents and uses database connection and migration as the readiness gates. | Socket regression checks invalid configuration before database attempts, waits on migrations, and becomes ready with the reserved `.invalid` HTTPS issuer on the original listener. | Implemented. Preserve the deployed observation for the designated fixture. |
| Publish and Invoke budgets, ordinary streams and body forwarding | `http_policy.go` sets 210s and 90s deadlines by exact method and path. `ingress.yaml` routes the same POST shapes with 210s and 90s Traefik write timeouts, leaves the catch-all stream unbounded and supplies no body cap. | Go policy and loopback socket assertions verify context/socket deadlines, flushing and request preservation. Installer fixture parses the rendered admission payload. Traefik 3.8 documents the configured per-route fields and zero write timeout. | Implemented. Live wire timings and both byte boundaries remain pending. PR 2.1.6 owns the real Publish beyond 90s, and PR 2.1.7 owns Invoke body rejection. |
| Exclusive lock on the same file across schedulable nodes | The CSI source and static trace mount share one Longhorn NFSv4.1 export, with the engine pointed at the trace subdirectory. The README requires explicit placement and distinct node names. | Installer fixture checks projection shape and refuses drift. Longhorn 1.13's share-manager source confirms the regular ClusterIP Service and share URI; its actual NFS mount and lock behavior are fixture-dependent. | Implemented. A two-node contention and release observation remains pending; actual node count is unknown. |
| K3s deployment, ingress, and persistent data after Go replacement | `backend.yaml`, `identity.yaml` and the installer wire Recreate, Service selector, probe, required client TLS, separate Postgres Secret, read-only configuration and writable pack/trace roots. Keepalive attaches the CSI claim independently of the TLS mount. | Installer fixture asserts the manifest boundaries and Go integration verifies the socket endpoint. | Implemented. Effective Service and ingress routing, permissions and marker bytes after a pod replacement remain pending. |
| Same-process startup recovery | Startup retries invalid config, freezes the first valid startup settings and retries native connections with capped backoff. | The command regression shows invalid file and field correction on the same listener. The disposable PostgreSQL test opens the loopback DB gate and observes 503 to 200 on the original listener. | Implemented locally. Same UID and container identity on K3s remain pending. |
| Reload as one snapshot, restart-only startup | `ReadReloadable` validates independently of startup values, and an atomic pointer publishes the new state. | `TestConfigReloadPublishesOneSnapshot` verifies concurrent readers, deferred startup changes, prior-state retention, inherited values and per-entry isolation. | Implemented. |
| Goose lock, failure readiness and Secret/mount boundaries | `migrate.go` embeds the baseline and uses `ApplyVersion` with the session locker. Separate mounts scope Postgres, management client TLS and persistent data; the engine claim targets the trace path. | Real Postgres verifies two lock contenders, exactly one SQL effect, restart, transactional failure with readiness false, and native TLS trust and hostname handling. Installer and manifest checks cover local scoping evidence. | Implemented. Live Kubernetes mount, direct NFS connectivity, encryption and shared-volume capabilities remain pending. |

The concrete deployment profile follows the plan for Traefik and Longhorn. The Go config is the sole authored startup and reloadable source. The initial YAML seed is discarded after recording storage identity. Namespace-specific quota processing and business schema and routes remain assigned to their owning tickets. Consulted [Traefik 3.8 IngressRoute](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/), [Longhorn 1.13 encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/), and [Longhorn 1.13 share-manager implementation](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go).

## Active Project Guardrails

- No active project-specific guardrails are recorded in the design lens. Applied the repository and Console instructions and traced behavior to the roadmap and Phase 1 REST and storage contracts.
- The installed credential references and local synthetic fixtures preserve Console data fidelity. The moved standalone Console retains its own startup and HTTP path.
- The existing dependency and linker paths are used directly with the locked Framework input version.

## Open Questions and Assumptions

- The developer has deferred live verification until they designate the non-production K3s context, HTTPS ingress host and interruptible PostgreSQL fixture. The incoming PR 2.1.3 link records the checks that depend on its required Secret. Cluster Secret status remains unknown.

## Verification Results

- FAIL before fix, PASS after fix — `go test ./cmd/loomspan-cloud -run '^TestFullCloudReadinessRecoversOnSameListener$' -count=1` — The red run observed database backoff for malformed host configuration. The fixed path waits for configuration correction and reaches readiness on the existing listener.
- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s -count=1` — Five packages passed, including the actual installer path with synthetic kubectl.
- PASS — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — All four subtests passed against a disposable, loopback-only PostgreSQL 17 container. The container and password file were removed.
- PASS — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig` — Native Windows Go 1.26.5, `CGO_ENABLED=1` and MSYS2 gcc.
- PASS — `go run ./internal/buildtool verify` — Pinned Node and npm, TypeScript checks, 612 Vitest tests, web asset build, replay and skill checks, and the full Go suite passed after the review fixes.
- FAIL on concurrent first attempt, PASS on rerun — `go test ./...` — An initial run raced with `npm ci` and could not traverse an in-flight `web/node_modules` directory. The suite passed after npm installation completed.
- PASS — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version`, and `go run ./internal/buildtool framework-inputs version` — Both version commands returned `1.0.0-beta.10-SNAPSHOT`.
- PASS — `go build -trimpath -ldflags "-X=github.com/loomspan/loomspan-cloud/loomspan-console/internal/release.productVersion=$version" -o $binary ./cmd/loomspan-cloud` with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`, followed by `docker run --pull never --rm --network none --mount "type=bind,source=$binary,target=/review-cloud,readonly" --entrypoint /review-cloud loomspan-cloud-pr212-local:verify --version` — The freshly built binary returned the pinned version in the cached nonroot runtime image.
- PASS — `git diff --check` — Git reported only an ordinary working-tree line-ending warning. PowerShell AST parsing of `deploy/k3s/install.ps1` also succeeded.
- NOT RUN — `install.ps1 -Mode Initialize|Reconcile|Recover -Context <designated context>` and the scoped kubectl/curl fixture checks in the installer README — pending designated targets. No cluster, hosted database, or live ingress requests were issued.

## Residual Risks and Optional Developer Checks

Actual encrypted provisioning and passphrase reuse, atomic rename, lock exclusion across two nodes, admitted Traefik timing and body transfer, Secret projections, retained bytes after pod replacement, and replacement-cluster recovery await the designated fixtures. These are outstanding acceptance observations under the developer's deferred verification decision. The conditional PR 2.1.3 reruns apply only when the required client TLS Secret prevents the relevant deployed check. Independent storage and ingress responder checks do not need that Secret. Details and prerequisites are in the [implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification).

## Disposition

- `fixes-applied` — Fresh Step 5 review is required because this context changed the parser, its tests, the receiving ticket and the implementation handoff.
