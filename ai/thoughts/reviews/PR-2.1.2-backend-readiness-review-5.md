# PR 2.1.2 Code Review — Cycle 5

## Scope and Repository State

Independent Step 5 for the Full 5-Step Pipeline. Compared the working tree with the clean PR 2.1.1 checkpoint `502af6f4511b87940bc6c3f9860b99c1a14c1476`. Reviewed the tracked and untracked readiness runtime, configuration, installer, migrations, tests, and PR 2.1.3 handoff. Git had no staged changes at pickup. Reviewed the governing ticket, roadmap sections, linked API, naming and storage contracts, and the research, planning, testing and implementation handoffs.

## Findings

No remaining actionable findings.

## Findings Resolved in This Context

### [P2] Reject malformed PostgreSQL DNS names before entering connection backoff

- **Location** `loomspan-console/internal/cloudconfig/decode.go:156` and `loomspan-console/internal/cloudbackend/startup.go:114`.
- **Scenario** An operator initially writes `startup.postgres.host: db..invalid`. The former delimiter check accepted it. Startup treated the malformed hostname like a validated but offline endpoint and retained it in the connection loop. The original process could not recover when the operator corrected the mounted YAML.
- **Evidence** The added case in `TestFullCloudReadinessRecoversOnSameListener` reproduced a one-second database retry where a two-second configuration reread was required. After repair the case reaches readiness through the original listener.
- **Fix** Validate the DNS label structure and length locally for hostnames, with a separate IP parse. Valid DNS names, qualified names ending in a root dot and bare IPv4/IPv6 values preserve their configured spelling. Added coverage for these supported inputs.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Encrypted initialization and unattended preservation | `install.ps1` provisions the immutable Secret before the retained encrypted claim, verifies recorded identities before workload reconciliation, and documents recovery. | The fake kubectl fixture executes both modes and asserts ordering, identity preservation and refusal on storage drift. | Implemented locally. Encryption, hidden terminal behavior and preservation of real storage and Secret values await the designated cluster. |
| Credential-free example | `cloud.example.yaml` uses the production `cloudconfig` decoder. | `TestProductionExample` checks named settings, types, zero and inherited defaults. | Implemented. |
| Local namespace/quota validation | `cloudidentity.ValidApplicationNamespace` enforces the portable grammar and Cloud prefix/length. An immutable reloadable snapshot uses literal namespace lookups without Postgres. | Identity and parser tests exercise future namespaces, explicit zero, malformed entry isolation and correction. | Implemented. |
| Issuer validation and same-process correction | `ReadStartup` validates HTTPS locally. `startupLoop.prepare` retries invalid YAML and local file settings. | The socket test exercises malformed issuer, HTTP issuer, malformed Postgres hosts and correction to an offline HTTPS issuer on the same listener. | Implemented locally. Mounted pod observations are pending. |
| Response budgets and byte forwarding | Specific Go and Traefik POST classifiers specify 210s and 90s. The ordinary ingress route has a zero write timeout and no buffering middleware. Actual Stage and Invoke body enforcement belongs to their feature tickets. | Go tests exercise deadline classification, a slow request body and stream flush/disconnect. Fake kubectl captures the rendered ingress. | Implemented locally. Effective ingress timing and exact boundary bytes await the configured responder. |
| Cross-node locks | The management CSI claim and the static engine claim point to the same Longhorn share with NFSv4.1. | Installer tests verify the trace-only share path, bound identity and mount options. The live protocol specifies exclusive contention and release across two confirmed node names. | Required cross-node evidence is pending. |
| Scoped mounts, public routing and pod replacement | The `Recreate` backend mounts separate writable paths and a read-only config directory, with one ClusterIP Service and hostname. Trace and keepalive mounts exclude the rest of the volume. | Render checks cover the Deployment, Service, IngressRoute, scoped directories and distinct Secret projections. Local Docker runs the nonroot image and bootstraps an ephemeral filesystem. | Implemented locally. Actual mount scoping, HTTPS routing, atomic rename and replacement persistence await K3s. |
| Invalid config and offline database recovery | The listener binds before startup and gates routes. The startup loop rereads invalid local settings and retries a validated PostgreSQL endpoint with a bounded delay. | Socket and native PostgreSQL gate recover on the original listener. | Implemented locally. Original-pod evidence is pending. |
| Atomic reload and restart-only startup | Reload publishes one immutable runtime snapshot and keeps the original startup configuration and database. | `TestConfigReloadPublishesOneSnapshot` exercises global failure retention, concurrent snapshot readers, override removal, skipped entries, correction and fresh startup parsing. | Implemented. |
| Goose lock, migration failures and access boundaries | Embedded baseline runs through `ApplyVersion` with a PostgreSQL session lock. Deployment grants the management ServiceAccount pod list/watch in the engine namespace and uses separate Secret projections. | Native PostgreSQL verifies two contenders, one committed migration, restart, SQLSTATE failure and verified TLS. Installer checks rendered identity and mount references. | Implemented locally. Actual Kubernetes permissions and storage evidence are pending. |

## Active Project Guardrails

- The design lens records no active project-specific guardrails. Source review traced the separate Full Cloud listener and database configuration without changes to standalone Console or its diagnostic data. Startup database diagnostics expose the stage and safe error class. The installer keeps the passphrase in the Secret payload on stdin and separately documents Longhorn's share-manager Secret handling.
- The release build uses the existing pinned Framework inputs. Discovery, writable pack path, certificate references, schema ownership and remaining checks are named in the handoff. The downstream ticket links to the pending checks requiring its client TLS Secret.

## Open Questions and Assumptions

- The developer authorized locally runnable verification and deferred live verification until a non-production K3s context, HTTPS hostname and interruptible PostgreSQL fixture are named. No live environment, deployment failure, node inventory or mount status was observed.
- The storage and ingress responder checks run before the engine client TLS Secret is issued. The actual Go pod requires that Secret. The documented live procedures remain the source for those observations. [Implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)

## Verification Results

- FAIL before repair and PASS afterward — `go test ./cmd/loomspan-cloud -run '^TestFullCloudReadinessRecoversOnSameListener$' -count=1` — reproduced the invalid-host retry and confirmed original-listener recovery after the fix.
- PASS — `go test ./internal/cloudconfig ./internal/cloudidentity -count=1` — includes the accepted DNS and IP forms.
- PASS — `go test ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig ./internal/cloudidentity ./deploy/k3s -count=1` — runtime and installer contracts, including protected resource drift controls.
- PASS after repair — `go test -race ./cmd/loomspan-cloud ./internal/cloudbackend ./internal/cloudconfig -count=1` — native Windows MSYS2 gcc and `CGO_ENABLED=1`.
- PASS after repair — `go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v` — all four native subtests against a disposable `postgres:17-alpine` instance, with an ephemeral loopback port and temporary password file. Removed the fixture and password file.
- PASS after repair — `go run ./internal/buildtool build-cloud`, `./build/loomspan-cloud.exe --version`, and `go run ./internal/buildtool framework-inputs version` — the linked Windows binary and Framework input version both reported `1.0.0-beta.10-SNAPSHOT`.
- PASS after repair — `go run ./internal/buildtool verify` — pinned Go 1.26.5, Node 24.18.0 and npm 12.0.2. The frontend passed 612 tests and type checks. The buildtool verified the asset manifest and ran its bundled checks and Go suite.
- PASS after repair — `go test ./... -count=1` — separate uncached full Go run after canonical verification.
- PASS — `docker run --rm --pull=never --network none loomspan-cloud-pr212-local:verify --version` — linked release `1.0.0-beta.10-SNAPSHOT`. A separate ephemeral loopback run of the cached image returned 503 from `/readyz` without its config mount.
- PASS — `docker run --rm --pull=never --network none --user 0 --read-only --cap-drop ALL --cap-add CHOWN --cap-add DAC_OVERRIDE --cap-add FOWNER --cap-add FSETID --security-opt=no-new-privileges --tmpfs /data --tmpfs /initial --entrypoint /bin/sh loomspan-cloud-pr212-local:verify -ec 'printf "%s" "$1" | base64 -d | /bin/sh -es' sh $payload` — the extracted bootstrap command initialized `0640:0:10001` config, `2770:0:10001` traces and `0700:0:0` recovery paths. A second invocation with a changed seed preserved the original YAML.
- PASS — PowerShell `Parser.ParseFile` on `install.ps1`, `Parser.ParseInput` on 15 README blocks and Python `compile()` on the README responder.
- PASS — `git -c core.autocrlf=false diff --check 502af6f` and `git -c core.autocrlf=false diff --no-index --check -- NUL $path` for 35 untracked implementation files. The untracked files were examined without staging.

## Residual Risks and Optional Developer Checks

- The exact authorized-environment command and prerequisite list is in the implementation handoff. It covers encrypted Longhorn provisioning, closed-stdin preservation and unavailable-prerequisite failure, mount boundaries and rename, cross-node locks, RBAC, real ingress and body/timing observations, same-pod readiness and replacement persistence, and replacement-cluster recovery. Storage enforcement and the engine-only trace projection require the live designated profile. [Implementation handoff](../implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
- The reviewed controller interfaces support explicit route timeout overrides and describe the regular node-mounted NFS share. The live checks establish their effective behavior on the selected cluster. [Traefik router timeouts](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/http/routing/router/) · [Longhorn RWX](https://longhorn.io/docs/1.13.0/nodes-and-volumes/volumes/rwx-volumes/) · [Longhorn encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/)

## Disposition

`fixes-applied`. The hostname validation fix and regression tests require a fresh independent Step 5 context.
