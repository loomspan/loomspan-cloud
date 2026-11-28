# Full Cloud backend readiness implementation plan

## Overview

- [Ticket](../tickets/PR-2.1.2-backend-readiness.md)
- [Research](../research/PR-2.1.2-backend-readiness.md)
- Start the Cloud listener with mounted configuration and keep it unready until the original process can connect to PostgreSQL and complete its locked Goose migration check. Package the linked binary, install it behind HTTPS on K3s, and preserve one encrypted backing volume across installer reruns and pod replacements.

## Current State

`loomspan-console/cmd/loomspan-cloud/main.go` handles version and signals. Its `run` creates `cloudbackend.New()` and waits for cancellation. `internal/cloudbackend/backend.go` supplies the empty Cloud mux and shares one Console client factory across the four in-process components. The Cloud command has no listener, database, configuration, or migration handling. `internal/config/decode.go` reads the standalone YAML format and `internal/skillidentity/identity.go` supplies portable namespace validation. The current tree contains the Java engine image and no maintained Cloud K3s installer. The PR 2.1.1 local checkpoint is `502af6f`, with only the Step 1 research artifact added at planning pickup. [PR 2.1.1 handoff](../implementation/PR-2.1.1-console-home.md)

## Desired End State

Kubernetes can probe the running Go process before its dependencies are usable. A successful migration check enables the Cloud handler and the Service endpoints. Postgres becoming available can advance a waiting process. Reloads replace the entire reloadable snapshot together, including its skipped-application set. Effective quota calculation uses the literal namespace key and current defaults and makes no database call. The installer preflights its target and preserves the installed storage identity and credentials during unattended reruns. The acceptance criteria table maps all ten ticket checks to these flows.

## Scope

### In scope

- Full Cloud listener, configuration/reload, PostgreSQL connection and migration startup, image packaging, K3s install and recovery procedure.
- Scoped shared storage, discovery RBAC and selector, required engine client TLS Secret paths, public HTTPS budgets, and downstream handoff.

### Out of scope

- JWT verification and application schema, engine certificate issuance and observation, business route handlers, pack staging, and live quota and subscription consumers.
- Database downgrades after applying newer migrations, hosted publication, or changes in the sibling Framework and test-suite checkouts.

## Active Project Guardrails

No active decisions are recorded in the design lens. Apply both repository instruction files. Preserve recorded content and enforced access boundaries and keep the standalone Console behavior intact. Use the committed PR 2.1.1 module and pinned inputs.

## Impact and Risk Analysis

- Separate process startup, Kubernetes pre-start mounts, and the application readiness gate. A missing required Secret blocks container startup. An invalid configuration or unavailable database leaves an already-running listener available for its readiness probe.
- Duplicate or malformed global YAML must reject the snapshot. Duplicate fields within one application and bad application keys or values must isolate the whole affected entry and preserve the other applications. Use field names and application IDs in diagnostics, and keep database connection parameters, password values, and complete structured driver errors out of persistent evidence.
- Select ingress per-route wall-clock behavior, preserve stream flushing, and check earlier deadlines imposed by the actual controller or external load balancer. Go handler deadlines alone cannot establish ingress behavior.
- Cross-namespace claims cannot share a PVC by name. The engine mount and management mount need one physical backing directory, with trace-only workload visibility. Installer interruptions and resource drift need an observable path to recovery before reconciling workloads.

## Implementation Approach

Poll YAML while startup or global reloadable settings fail local validation, including password and CA file settings. Retry an unavailable database using the validated configuration. Read the current password and CA files on each connection attempt. Apply startup YAML edits on restart once configuration has validated. If Goose returns a migration error, log the migration stage/version where available and remain unready until an operator remediates and restarts. Connection retries apply before migration starts. Keep successful startup readiness separate from later app/engine status and from the success of reload attempts.

Reuse portable namespace validation, with the Cloud owner-prefix shape and 61 ASCII character cap added by a shared Cloud helper. Check `u` plus ASCII digits followed by a hyphen and a nonempty slug under the full portable grammar. Preserve exact spelling and use numeric syntax alone per the local validation contract. This allows an otherwise valid numeric spelling to enter the config even when it will never match a generated ID. Application creation in PR 2.1.4 generates the actual owner prefix from its stored ID and can reuse the helper; config gains no owner ID database type or existence dependency in this ticket.

Use the released Traefik 3.8 CRD `IngressRoute` as the concrete installation profile. Its per-route `respondingTimeouts.writeTimeout` applies to request processing and response writes. K3s packages Traefik by default, but an existing K3s release can still ship an older controller or CRD. Preflight the actual version, schema, HTTPS entrypoint, and public cert rather than changing a shared controller or installing a second one implicitly. Use one host rule, two higher-priority anchored method/path rules, and the ordinary catch-all. Set an effective `0s` write timeout on the catch-all and leave buffering off for streamed responses. [K3s networking](https://docs.k3s.io/networking/networking-services) · [Traefik router timeouts](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/http/routing/router/) · [IngressRoute fields](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/)

For storage, use a management PVC bound by Longhorn CSI to the single retained encrypted RWX backing volume. Project the same Longhorn NFSv4.1 share into the engine namespace with a prebound static NFS PV/PVC, taking the export from the backing volume's live share endpoint and using the exact trace subdirectory. Use the supported regular share with a node-reachable Service ClusterIP. Keep a small management CSI consumer attached, mounting only the trace subdirectory read-only, so backend replacement and the required TLS Secret do not control share-manager lifetime. Validate this topology on the designated Longhorn release before claiming support. A second Longhorn CSI claim that provisions its own disk would fail the same-directory requirement. A raw static NFS consumer also cannot keep Longhorn's share alive by itself. Keep engine containers unprivileged, prevent their direct access to the root NFS export with the designated cluster's workload network controls, and prove the kubelet still mounts the trace projection. Preflight the supported projection and stop on drift or unsupported storage networking. [Longhorn RWX](https://longhorn.io/docs/1.13.0/nodes-and-volumes/volumes/rwx-volumes/) · [Share-manager attachment lifecycle](https://github.com/longhorn/longhorn-manager/blob/master/controller/share_manager_controller.go) · [Encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/)

## Phase 1 — Full Cloud configuration and local validation

### Changes

- [x] `loomspan-console/internal/cloudconfig/config.go` and `decode.go` define `ReadStartup` and `ReadReloadable`, strict single-document decoding with known fields and types, and path-specific errors. Require `startup.issuer` and `startup.postgres` with `host`, `port`, `database`, `user`, `tls.mode`, optional `tls.root-ca-file`, and `password-file`. Use an absolute HTTPS issuer with a nonempty hostname, preserving the configured issuer identifier for the verifier. Reject URL userinfo, fragments, malformed port and non-URL forms locally. Support PostgreSQL hostname verification with `verify-full` and system or explicitly mounted CA roots. An explicit `disable` supports local/private cleartext PostgreSQL fixtures only, with the hosted Supabase examples using `verify-full`. Parse required values strictly, including integer port in 1–65535 and an absolute Secret file path.
- [x] In the same decoder support `reloadable.subscription-permission-check-interval`, `reloadable.quota-defaults`, and `reloadable.application-overrides`. The three quota keys are `manual-upload-bytes`, `engine-trace-bytes`, and `pack-history-bytes`. Use 60 seconds and decimal 100,000,000-byte defaults, a positive Go duration, and nonnegative integer bytes within the supported integer representation. Track field presence so explicit zero survives. Validate global sections strictly and decode override entries individually, with duplicate application keys marking that application skipped. Use a private snapshot with lookup accessors and no mutable map exposed to readers.
- [x] `loomspan-console/internal/cloudidentity/namespace.go` owns `ValidApplicationNamespace` and reuses `skillidentity.ValidNamespace` for ASCII portable naming. `loomspan-console/deploy/k3s/cloud.example.yaml` shows the production structure and a partial `u42-sales` override with an explicit zero. `cloudconfig/config_test.go` loads this real example and verifies effective values.

### Automated verification

- [x] `go test ./internal/cloudconfig ./internal/cloudidentity ./internal/config ./internal/skillidentity` from `loomspan-console` passes. Cover duplicate/unknown/type errors at both levels, local validation, zero and inheritance, and independent reload parsing.

### Optional developer checks

None.

## Phase 2 — Listener, lifecycle, and migrations

### Changes

- [x] `loomspan-console/cmd/loomspan-cloud/main.go` serves the production composition, preserves `--version` and signals, and propagates bind/serve failures. `internal/cloudbackend/server.go` opens the server immediately, serves an internal `/readyz` endpoint that returns 503 before startup and 200 after startup, and gates other requests until startup succeeds. Use bounded graceful shutdown, stop polling/retry on cancellation, and close the owned database handle after server work ends or startup fails. Wire the flags or fixed paths used to select the listener and locate the sole mounted YAML without introducing an alternate operator configuration schema.
- [x] `internal/cloudbackend/startup.go` validates both sections, pings a single native pgx-backed `*sql.DB` with bounded attempt contexts and capped backoff, runs the migration check, and publishes ready only after registering the validated immutable state and database handle. Start a periodic reload of the same path when ready. Validate only reloadable settings from syntactically valid YAML, atomically swap on success, and retain last valid on read, parse, or global reload failure. Provide deterministic timing seams to tests without changing operator settings.
- [x] `internal/cloudbackend/database.go` supplies pgx configuration using explicit parsed parameters, no inherited database overrides or credential logging, and compatible direct and session-pooler connections. `internal/cloudbackend/migrate.go` embeds versioned SQL and runs each embedded version in ascending order with Goose `Provider.ApplyVersion` and `WithSessionLocker(lock.NewPostgresSessionLocker(...))`. In the pinned version, Goose `Up` can read and initialize migration history before locking. `ApplyVersion` checks and applies the version on the same locked PostgreSQL session. Keep enough pool capacity for Goose's lock session and its operations. Use a documented versioned `SELECT 1` baseline SQL file at `internal/cloudbackend/migrations/00001_backend_baseline.sql` because Goose requires at least one migration. Leave business schema versions to their owning tickets and avoid a pre-check path that bypasses the configured lock. Pin compatible pgx and Goose in `go.mod` and `go.sum`. [Goose Provider](https://github.com/pressly/goose/blob/main/provider.go) · [Goose locking options](https://github.com/pressly/goose/blob/main/provider_options.go)
- [x] `internal/cloudbackend/http_policy.go` installs a production policy with exact method and segment matching for the two POST routes, an operation context deadline and route write deadline of 210/90 seconds as applicable. Leave the global response write timeout unset for Console streams, preserve ordinary flush behavior, and supply a bounded header timeout. Keep actual capped body reads with the later Invoke and Stage handlers. Carry the exact inclusive 20 MiB received JSON and 1,000,000 original ZIP bytes in the handoff to PR 2.1.7 and PR 2.1.5 respectively.

### Automated verification

- [x] `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/applicationclient` passes. Verify same listener/process recovery, all-or-nothing reload, failure, drainage and stream behavior with local loopback and injected dependencies.
- [x] Run the opt-in native PostgreSQL check in the testing plan on a disposable loopback fixture where available. A production-equivalent driver test verifies the lock, exactly-once migration, later startup, and failed migration readiness semantics.

### Optional developer checks

None. Native Postgres and deployed observations have their own required verification rows.

## Phase 3 — Install, retain, and hand off

### Changes

- [x] `loomspan-console/deploy/k3s/install.ps1` drives an explicit `-Context` on every Kubernetes operation. Implement explicit initialization and routine reconcile modes. Render from `deploy/k3s/manifests/` so placement, image, cluster version and HTTPS prerequisites remain inspectable. Require a public hostname, image reference, existing ingress TLS Secret reference, existing Postgres Secret/key reference, and an initial YAML file for first install. Create management and engine namespaces before namespaced resources. Use the PR 2.1.1 `build-cloud` binary in a Linux image with system CA certificates and a nonroot runtime. Provide an image build path in `deploy/k3s/Dockerfile`. Link with the verified Framework pin.
- [x] `manifests/storage.yaml` specifies one encrypted Longhorn filesystem StorageClass with node-side Secret references and a retained RWX management claim. Create the dedicated passphrase Secret from a hidden prompt before creating the claim, using stdin for the secret-bearing API payload and create semantics. Never place the value in arguments or a rendered artifact. Resolve and record the bound volume handle, PV and claim UIDs and Secret identity in a nonsecret installer state ConfigMap in the management namespace. On rerun verify the tracked resources, CSI handle, encryption, access mode, references, claim binding, and expected NFS projection before workload reconciliation. Distinguish absent resources from forbidden/API errors. Stop on missing identity, incompatible or partial storage, and never recreate a lost prerequisite in reconcile mode. Reconcile also supports retry after the required storage state is complete and workload deployment was interrupted.
- [x] `manifests/storage-bootstrap.yaml` creates the durable subdirectories and seeds `config/cloud.yaml` once without replacing existing bytes. Give scoped workload users appropriate directory permissions. Keep `operator-recovery` outside workload mounts and back it up with config and data. Create the static engine alias and CSI keepalive as described above. Only the operator bootstrap/recovery access path needs the volume root.
- [x] `manifests/backend.yaml` runs one Go replica with `Recreate`, a ClusterIP Service and a readiness probe on `/readyz`. Mount writable directories separately for packs, traces, manual uploads, application logs and catalogs and mount the config directory read-only so atomic file replacement is observed. Mount the Postgres password file from its own Secret volume. Require `loomspan-management-client-tls` at `/etc/loomspan/engine-tls` with `tls.crt`, `tls.key`, and `ca.crt`, each read-only. Fixed config path is `/etc/loomspan/config/cloud.yaml`, pack root `/var/lib/loomspan/packs` and trace mount `/var/lib/loomspan/engine-traces` in both workloads. Align Go's path constants with these manifests.
- [x] `manifests/identity.yaml` establishes `loomspan-management/loomspan-cloud` service account, `loomspan-engine` Role and RoleBinding with core pod `list/watch`, and the installer supplies `app.kubernetes.io/name=execution-engine` as the engine label/selector for PR 2.1.3. Keep engine traffic internal.
- [x] `manifests/ingress.yaml` implements the single hostname on Traefik's HTTPS entrypoint with the operator's TLS Secret, exact anchored POST classifiers with explicit priorities and 210s/90s timeouts, and streaming fall-through to the same Service. Exclude the internal probe from public routing. Do not impose an ingress limit below 20,971,521 bytes, including chunked input. Keep Stage raw ZIP accounting in Go's later route.
- [x] `deploy/k3s/README.md` documents explicit target selection, dependencies and resource checks, reusing credentials on closed-stdin rerun, the saved passphrase recovery path for a surviving or restored encrypted volume, and the operator steps for a replacement database/password mount. Document Supabase Confirm Email and verified configured sign-in methods, direct/session-pooler TLS configuration, and PR 2.1.4's test issuer going through the same key. Provide mount/RBAC checks and the scope and cleanup of the deployed verification commands.
- [x] `ai/thoughts/implementation/PR-2.1.2-backend-readiness.md` records actual commands/results and nonsecret environment identifiers, readiness/migration entry points, credential references, exact engine selector/TLS/trace and pack paths, and the downstream owners. Put each specifically TLS-blocked check and its observed failure in this handoff and link it under PR 2.1.3 Pipeline notes. Record one-node cross-node locking as pending when confirmed; Phase 1 still needs evidence from two distinct nodes. For a missing environment designation record the check as not run with its prerequisite, without asserting a cluster failure or using the Secret exception.

### Automated verification

- [x] `go test ./...` and `go run ./internal/buildtool verify` from `loomspan-console` pass, and `go run ./internal/buildtool build-cloud` links the Full Cloud artifact from PR 2.1.1's pinned inputs. Installer tests execute its normal command path using a fake kubectl process and disposable fixtures. The testing plan gives required authorized K3s observations and their narrow deferrals.

### Optional developer checks

None.

## Test Strategy

Use the production parser with both the shipped YAML and adversarial syntactic/semantic test cases. Drive the actual listener, reload loop and cancellation against loopback and controlled dependencies. Run Goose against a disposable real PostgreSQL instance to prove session lock behavior. Inspect and exercise rendered manifests through the real installer entry point with a kubectl fixture. Verify storage and ingress behavior on the authorized cluster, where identities, mount scoping, timing and locks can actually be observed. [Testing plan](PR-2.1.2-backend-readiness-testing.md)

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| 1. Encrypted initial install and preservation | Installer initialization/reconcile and retained StorageClass, claim and identity | Required deployed hidden prompt and closed-stdin rerun with identical volume, Secret value and marker; incompatible prerequisite fails without replacement |
| 2. Credential-free example shape | `cloud.example.yaml` and production decoder | Example parser test asserts values, types, zero and inherited defaults |
| 3. Local namespace and quota validation | Cloud identity helper, per-entry validation and snapshot lookups | Length, grammar, skipped entry, correction, inherited and literal lookup tests without DB |
| 4. Correct issuer in same process | Startup validation retries and no issuer transport | Socket readiness test with malformed, HTTP, then offline HTTPS |
| 5. Ingress/Go budgets | Traefik route timeouts and Go deadline policy | Effective Go deadlines and real Traefik routing/timing and body transfer, plus PR 2.1.6's business Publish crossing 90 seconds |
| 6. Cross-node exclusive locks | Encrypted RWX claim and engine trace projection | Two actual node names, same file, contention and successful acquisition after release |
| 7. K3s mounts and replacement | Backend Deployment, Service, ingress and durable directory mounts | HTTPS reaches Cloud, read-only config and writable pack, replacement UID with identical marker bytes |
| 8. Recover invalid config/offline DB | Startup loop and bounded connection retry | Same listener for local lifecycle; same Go container and native Postgres for real DB recovery |
| 9. Reload consistency and restart-only startup | Atomic snapshots and separate startup/reload validators | Running file edits plus atomic state access, failures and namespace skip/recovery; restart observes startup edit |
| 10. Goose and volume boundaries | Embedded baseline, session lock, scoped mounts and Secret projections | Native Postgres concurrent providers and failure check, deployed rename and permissions across intended scopes |

## Risks and Rollback/Recovery

Keep the encrypted disk, storage class, claim bindings and Secret intact across a failed deployment. Restore a missing storage prerequisite using the README's explicit recovery flow and the saved passphrase. Keep workloads paused when changing the backing volume in recovery. Correct startup YAML or connectivity before release, and resolve failed migration SQL/data before restarting. Restoring earlier binaries after schema advances is outside the supported rollback contract.

The developer authorized implementation and all locally runnable checks. Live verification remains pending until the developer designates a non-production K3s context, ingress hostname, and interruptible PostgreSQL fixture. Record exact prerequisites and commands for each pending check. Use the documented PR 2.1.3 handoff for checks that require its management client TLS Secret. Cluster compatibility, encryption, rerun safety, and mounted persistence still require actual deployed evidence.

## References

- [Go configuration and application creation](../future/go-backend-roadmap.md#go-backend-configuration)
- [Phase 1 API](../future/phase-1-rest-api.md)
- [Deployment and durable storage](../future/roadmap.md#starting-point-for-placement-and-routing)
- [Phase 1 completion](../phases/go-backend-phase-1-first-application.md)
- [PR 2.1.3 deployment recipient](../tickets/PR-2.1.3-engine-observation.md)
