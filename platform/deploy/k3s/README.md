# Full Cloud on K3s

For an unpacked installer bundle, start with the [K3s runbook](../../../docs/runbook-k3s.md) and use the packaged executable for cluster operations. Each installation uses dedicated `loomspan-management` and `loomspan-engine` namespaces. Use kubectl and an explicit Kubernetes context for each operation.

For single-node development, use the source checkout's `docs/deployment/local.md` and `docs/development/linux-build.md`. These source-only guides cover importing images directly into K3s. Use Bash on Linux or WSL2. The release rehearsal and disposable acceptance fixtures below have additional dependencies.

## Build the images

For a multi-platform release rehearsal, start in a clean Cloud checkout with the Linux source build prerequisites. Run the shared build from the repository root.

```bash
bash platform/scripts/build-cloud.sh
```

The Cloud build verifies the frontend and runs host tests once, then links
`platform/build/linux/amd64/loomspan-cloud` and
`platform/build/linux/arm64/loomspan-cloud`. Both embed the same verified browser
assets and carry the independently pinned Framework compatibility version.
The release binaries use the baseline Go CPU levels for both platforms
regardless of the build host's CPU tuning.
The Java build resolves the Framework starter from Maven Central and checks the
nested JAR against the published SHA-256 pinned in `execution-engine/pom.xml`.
The engine build fetches the locked Framework commit for its fixtures and custom
JSLT build recipe. To use local Git objects, pass `--framework-source PATH`.
The build records the fixture commit, starter version,
and starter and wrapper hashes in `execution-engine/target/pinned-framework.json`.

For a local rehearsal, use a Buildx builder and Docker daemon that support
`linux/amd64` and `linux/arm64` execution, using emulation when needed. Use a
dedicated registry volume and a free port bound to loopback. The following
Linux example puts BuildKit in the registry container's network namespace
so the same address works from BuildKit, Docker and the build tool.
Set `candidateDir` to a new output path under an existing directory outside the
checkout and `registryPort` to an unused loopback port. The receipt examples use jq.

```bash
set -euo pipefail
: "${candidateDir:?Set candidateDir}" "${registryPort:?Set registryPort}"
cloudVersion=$(go -C platform run ./internal/buildtool cloud-version)
fixture="loomspan-images-$(cat /proc/sys/kernel/random/uuid)"
registry="127.0.0.1:$registryPort"
registryName="$fixture-registry"
builder="$fixture-builder"
config=$(mktemp --suffix=.toml)
docker volume create "$registryName"
docker run -d --name "$registryName" -p "$registry:$registryPort" \
  -e "REGISTRY_HTTP_ADDR=0.0.0.0:$registryPort" -v "$registryName:/var/lib/registry" registry:3
printf '[registry."%s"]\n  http = true\n' "$registry" > "$config"
docker buildx create --name "$builder" --driver docker-container \
  --driver-opt "network=container:$registryName" --buildkitd-config "$config"
docker buildx inspect --bootstrap "$builder"
go -C platform run ./internal/buildtool workload-images --builder "$builder" --registry "$registry" \
  --output "$candidateDir" --expected-version "$cloudVersion"
```

The command builds both maintained Dockerfiles, checks each registry index and
each selected platform against the retained OCI archive, and pulls both
architectures explicitly by index digest. It compares each copied backend
executable with its linked build, runs version and embedded-asset checks with
networking disabled, and verifies the engine wrapper and nested starter on
both platforms. Each build uses a new candidate registry namespace. The command
drops its local Arm image reference before pulling amd64 so Docker's classic image store can switch
platforms. The registry index remains available throughout. Preserve the
two OCI archives with `workload-images.json` and `pinned-framework.json`.
Use the receipt's `backend.reference` and `engine.reference` strings as the
two overrides to the packaged installer for a local rehearsal. A cluster needs a registry address reachable from its
nodes and must receive the same index digests. Native Arm and application
verification are separate from the local build and digest pulls.

The local engine readiness probe also uses Docker and OpenSSL to exercise
authenticated management TLS and the packaged probe. Run it on the pulled amd64
image from the repository root:

```bash
receipt="$candidateDir/workload-images.json"
bash execution-engine/verify-image.sh "$(jq -er .engine.reference "$receipt")" \
  "$(jq -er .frameworkVersion "$receipt")"
```

After retaining the verified artifacts and finishing all registry-dependent checks, remove only the disposable builder, registry container, volume and configuration created above.

```bash
docker buildx rm "$builder"
docker rm -f "$registryName"
docker volume rm "$registryName"
rm -- "$config"
```

## Cluster and database prerequisites

- Designate a non-production K3s context in `$cloudTestContext` and dedicated HTTPS hostname in `$cloudHostname`, with DNS and routing to the cluster. Use K3s Traefik 3.8 or newer in `kube-system`, a `websecure` entrypoint, the Kubernetes CRD provider and matching IngressRoute CRD with per-route read and write timeouts. Check that entrypoint policy, the backend transport and any upstream proxy preserve 210s for Publish and Restart, the configured maximum plus 30s for Invoke, and regular streaming. Permit both 20,971,520 and 20,971,521 received body bytes at each ingress hop. [Traefik IngressRoute](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/)
- Use Longhorn 1.13 or newer in `longhorn-system`, Linux nodes with NFSv4.1 clients and `dm_crypt`/cryptsetup, a healthy CSI driver, and a regular RWX share reachable from the kubelet through its IPv4 ClusterIP. Use a CNI that enforces NetworkPolicy port ranges for workload TCP/UDP, including Service and endpoint access. Enforce restricted pod security in `loomspan-engine`. Limit creation of policies and pods to trusted operators and the authorized deployment path. Admission checks confirm the schema, and the storage probes below confirm actual enforcement. [Longhorn encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/) · [Longhorn RWX](https://longhorn.io/docs/1.13.0/nodes-and-volumes/volumes/rwx-volumes/)
- Restrict reads of Longhorn share-manager Pods to trusted storage operators. Longhorn 1.13 reads the passphrase from the PV's node-publish Secret and puts its value in the share-manager Pod spec. For cluster auditing, configure metadata-only capture for Secrets and Longhorn Pods before provisioning. Use selected fields for storage evidence and exclude full Longhorn Pod specs, Secret payloads and share-manager environment dumps from diagnostic exports and support bundles. [Longhorn 1.13 share-manager controller](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go#L1466-L1476) · [Kubernetes audit levels](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/#audit-policy)
- Start with a dedicated Postgres database and a user with permission to connect and create the migration history and required schema objects. For Supabase use the direct endpoint or the session pooler with `verify-full`, using the actual endpoint hostname and its CA. Reserve `disable` for an approved cleartext private fixture. Use a test database whose interruption and restoration are explicitly authorized to exercise readiness recovery.
- Configure the dedicated Supabase issuer using [Cloud sign-in and companion OAuth](#cloud-sign-in-and-companion-oauth).
- Install cert-manager with a Ready, operator-designated `$clusterIssuer` ClusterIssuer that signs all three engine credentials and supplies the installation trust bundle in `ca.crt`. It must support DNS SANs, URI SANs and separate TLS client and server usages. Keep its private issuer key and authority under the installation's credential policy.

### Check and Prepare from a Cloud checkout

Complete [mandatory engine network protection](../../../docs/runbook-k3s.md#mandatory-engine-network-protection) first, including on single-node development clusters. Export LOOMSPAN_NETWORK_PROFILE to the reviewed JSON path in the installer shell for every operation. Use the matching node bundle and compiler target. Keep probe and workload images in a trusted registry with immutable references. Check before Prepare reports a missing RuntimeClass on fresh clusters.

From `platform` on a Linux administration host or inside WSL2, use the existing kubeconfig and kubectl. Replace `CONTEXT` and `ISSUER` with the target context and designated cert-manager ClusterIssuer.

```sh
go run ./cmd/loomspan-installer check --context CONTEXT --cluster-issuer ISSUER
go run ./cmd/loomspan-installer prepare --context CONTEXT
go run ./cmd/loomspan-installer verify-nodes --context CONTEXT
# Apply the printed eligibility label to each verified node after checking its UID.
```

`check` is optional and can run before either namespace exists. It reads named Kubernetes resources and reports `verified` for observed API evidence, `missing` for absent prerequisites or capabilities, and `unverified` for failed inspections or prerequisites that need a live observation. Missing prerequisites and failed API inspections produce a nonzero exit. Verify cross-node locking and atomic rename using the [live storage probe](#shared-trace-visibility-rename-and-locking).

`prepare` applies the guarded RuntimeClass and two Loomspan namespaces and verifies the returned engine namespace has restricted Pod Security enforcement. If a namespace is terminating, wait for deletion to finish and rerun Prepare. If namespace admission changes the engine's enforce label, correct the admission policy and rerun Prepare. Create the ingress TLS and database Secrets in `loomspan-management` after Prepare succeeds using the [operator input procedure](../../../docs/runbook-k3s.md#2-prepare-the-namespaces-and-inputs). Repeat Prepare as needed to reconcile the namespace declarations. Storage, credentials and workloads follow in the [installation procedure](#first-installation-and-ordinary-updates).

### Initialize from a Cloud checkout

After Prepare and Secret provisioning, run the Go initializer from `platform` on Linux or inside WSL2. Use candidate backend and engine references that the eligible cluster nodes can pull. Create `cloud.yaml` from [the example](cloud.example.yaml).

```sh
go run ./cmd/loomspan-installer initialize --context CONTEXT --cluster-issuer ISSUER \
  --hostname CLOUD_HOSTNAME --backend-image BACKEND_IMAGE --engine-image ENGINE_IMAGE \
  --initial-config PATH_TO_CLOUD_YAML --ingress-tls-secret INGRESS_TLS_SECRET --postgres-secret POSTGRES_SECRET
```

Both volumes default to `10Gi`. Use `--capacity` for shared data and `--history-capacity` for SQLite history. Use `--postgres-password-key` to select a key other than `password`, and `--postgres-ca-key` to select an optional CA. Initialize rechecks the selected cluster, both namespaces, engine policy, input Secrets and Certificate admission every time. Enter the externally saved Longhorn passphrase at the hidden prompt. The initializer uses it for both encrypted volumes. The application-variable key and the shared Console key are generated separately.

Initialize records the storage bindings and bootstrap Jobs, seeds the durable YAML and protected variable key copy, initializes both history tables, and prepares the trace-only engine mount. It requests the installation Certificates and deploys both workloads. A packaged installer supplies immutable backend and engine references. Each image flag overrides its corresponding bundled reference. A plain checkout build requires both image flags.

The command prints the Console URL when the requested backend and engine revisions are both Ready. The readiness wait defaults to five minutes. Use `--rollout-timeout` with a duration such as `10m` to change it. The public hostname serves the browser, REST, and MCP through the backend. The engine's authenticated snapshot probe can pass before any application is published. Application sign-in follows the procedure below.

After interruption, rerun with the same inputs and seed file. The initializer verifies the recorded prefix and continues at the first incomplete step. A recorded passphrase Secret skips the prompt. A completed bootstrap can also finish deleting its original temporary seed. A rollout timeout names the pending deployment and leaves the applied workloads and durable state in place. After correcting the cause, use [Reconcile](#reconcile-from-a-cloud-checkout) to finish a deployment with a completed bootstrap. Inspect and recover a lost or replaced recorded resource, a failed initializer Job, or a conflicting Console key before retrying. Preserve both volumes and the original keys. Verify actual mounted files and cross-node storage behavior on a disposable cluster using the [live storage probe](#shared-trace-visibility-rename-and-locking).

### Reconcile from a Cloud checkout

Run Reconcile from `platform` on Linux or inside WSL2 to update an installation with a completed Go bootstrap. Use the selected context and workload images. In a packaged installer, omit either image flag to use its bundled digest.

```sh
go run ./cmd/loomspan-installer reconcile --context CONTEXT \
  --backend-image BACKEND_IMAGE --engine-image ENGINE_IMAGE </dev/null
```

Reconcile accepts closed stdin. It reads the installed hostname, issuer, Secret references and key names, and volume settings from the immutable bootstrap record. It verifies the recorded storage and credential identities and reads the current timeout policy from durable `cloud.yaml` with a temporary read-only inspector. A compatible update or retry preserves the same storage, configuration, passphrase, and keys. Inspect an incompatible recorded resource before continuing.

An image update waits for both requested Deployment revisions. Reconcile can return on its first readiness pass when both revisions are already Ready with unchanged templates. To change timeouts, follow the [mounted settings procedure](#mounted-settings-and-engine-interface) and plan for downtime during the coordinated drain and restart. A rollout timeout names the pending deployment and preserves its applied update. Correct the cause and rerun Reconcile with the same requested images. Use `--rollout-timeout` to adjust the five-minute readiness wait.

## Cloud sign-in and companion OAuth

The shared `POST /mcp` route uses the larger of the public Invoke budget and
the 210s publication budget. Each Invoke tool call keeps its own public
Invoke deadline measured from HTTP request arrival. Allow the Full Cloud
32 MiB encoded MCP envelope at each ingress hop. Invoke measures the JSON
body or complete decoded multipart body against the shared 20 MiB limit,
and accepts up to 25 uploaded files including empty files.

Set `startup.issuer` to the exact HTTPS JWT issuer, typically
`https://<project-or-issuer-host>/auth/v1`. Set
`startup.supabase-publishable-key` to the issuer project's `sb_publishable_`
key. Cloud passes this publishable key to the browser. Deploy the standard
Supabase gateway routes for Auth and `/rest/v1/rpc` at the same issuer origin.
`startup.postgres` can point to a separate database.

The installer derives the canonical MCP endpoint
`https://<installation-host>/mcp` from `-Hostname`. Set the issuer's Site URL
to `https://<installation-host>` and its authorization path to `/oauth/consent`.
Enable asymmetric signing, **Confirm Email**, email sign-in and six-digit
codes by including the `{{ .Token }}` variable in the email sign-in template.
Every enabled sign-in method must verify control of the email address.
Enable the OAuth server and dynamic client registration. Use this issuer's
OAuth server exclusively for the installation's MCP resource.

Run [supabase-cloud-auth.sql](supabase-cloud-auth.sql) in the issuer's
PostgreSQL database as the project operator with access to the Auth tables.
Replace the example audience with the exact installed MCP URL. Enable the
Custom Access Token Hook and select `loomspan_auth.custom_access_token_hook`.
The hook preserves ordinary user sessions and assigns the MCP audience to
OAuth client access tokens during both exchange and refresh. The separate
anonymous RPC exposes just the name for a pending opaque authorization
handle. Keep the `auth` schema outside the exposed Data API schemas.

- **Hosted Supabase.** Set up the OAuth Server, URL Configuration, email
  templates, and Custom Access Token Hook in the dedicated project's
  dashboard. Verify that the publishable key reaches the project's Data API.
  [Supabase OAuth setup](https://supabase.com/docs/guides/auth/oauth-server/getting-started)
- **Self-hosted Supabase.** With Supabase Auth v2.199.0, set
  `GOTRUE_OAUTH_SERVER_ENABLED=true`,
  `GOTRUE_OAUTH_SERVER_ALLOW_DYNAMIC_REGISTRATION=true`,
  `GOTRUE_OAUTH_SERVER_AUTHORIZATION_PATH=/oauth/consent`, and
  `GOTRUE_HOOK_CUSTOM_ACCESS_TOKEN_ENABLED=true` on GoTrue. Set
  `GOTRUE_HOOK_CUSTOM_ACCESS_TOKEN_URI=pg-functions://postgres/loomspan_auth/custom_access_token_hook`,
  substituting the issuer database name when different. Route public OAuth
  metadata, registration, authorize and token requests through the issuer
  gateway; keep its native Auth routes and Data API accessible to the
  browser with the publishable key.
  [Self-hosted OAuth setup](https://supabase.com/docs/guides/self-hosting/self-hosted-oauth-server)

In an authorized test installation, request the Cloud resource metadata at
`/.well-known/oauth-protected-resource/mcp`. Discover the issuer's OAuth
metadata from its advertised issuer. With a disposable user and OAuth client,
register dynamically, start the authorization with S256 PKCE, approve the
named connection, verify callback state, exchange the code and refresh with
the same client. Both companion access tokens should initialize MCP and call
`list_applications`. The ordinary user token should discover applications
through REST and get 401 at MCP. Companion tokens should get 401 at REST.

From `platform/`, run the lightweight protocol test in a disposable issuer
environment with `go test ./internal/cloudbackend -run '^TestConfiguredCloudIssuerOAuth$' -count=1 -v`.
Set these test-only inputs before running the command.

| Variable | Value |
| --- | --- |
| `LOOMSPAN_TEST_SUPABASE_ISSUER` | Exact HTTPS issuer URL |
| `LOOMSPAN_TEST_SUPABASE_ORIGIN` | Cloud installation origin used by the audience hook |
| `LOOMSPAN_TEST_SUPABASE_SITE_ORIGIN` | Issuer Site URL, whose `/callback` is used as the test client's registered redirect |
| `LOOMSPAN_TEST_SUPABASE_PUBLISHABLE_KEY` | Issuer publishable key |
| `LOOMSPAN_TEST_SUPABASE_CA` | PEM trust file for a private fixture CA, such as a local TLS gateway |
| `LOOMSPAN_TEST_SUPABASE_SESSIONS` | File containing `browserAccessToken` and `browserRefreshedAccessToken` for one confirmed test user |

Use the browser's initial token and its replacement after an ordinary
session refresh. The test creates two OAuth clients and exercises the
real issuer before testing the returned access tokens through Cloud HTTP.
Keep the sessions file outside the repository's tracked files.

## First installation and ordinary updates

Follow the [bundled installation guide](../../../docs/runbook-k3s.md) for
the packaged Linux installer. On Windows, unpack and run the Linux bundle
inside WSL2 with its own kubectl context. For a source build, use
[Prepare](#check-and-prepare-from-a-cloud-checkout),
[Initialize](#initialize-from-a-cloud-checkout), and
[Reconcile](#reconcile-from-a-cloud-checkout).

Save the context, hostname, image digests and Secret selectors with the
installation records. Save the Longhorn passphrase outside the cluster
before entering it at the installer's hidden prompt. Keep it out of shell
transcripts. Initialize writes the installer-managed passphrase Secret
before provisioning the encrypted volumes. Run one installer operation
at a time. A workload rollout uses a single Go replica and the Recreate
strategy, so plan for a brief interruption. Longhorn reattaches the same
history claim on a Pod replacement or node move.

The installer requests three engine and two retention Certificates. It
creates an immutable namespace-local copy of one random 256-bit Console
key for each workload. Ordinary Pod replacements reuse both copies.
Preserve the `loomspan-console-key-initialized` ConfigMap with the
Secrets. Inspect and recover the original key if the two copies disagree
or are lost after provisioning.

## Mounted settings and engine interface

| Resource or path | Usage |
| --- | --- |
| `loomspan-management/loomspan-cloud` | Go ServiceAccount and Go Deployment/ClusterIP Service names |
| `loomspan-engine/loomspan-engine-discovery` | Role and RoleBinding, with core pod list/watch |
| `app.kubernetes.io/name=execution-engine` | Engine pod label and Go discovery selector |
| `loomspan-engine/loomspan-engine-traces` | Static trace-only RWX claim for the engine at `/var/lib/loomspan/engine-traces`, UID/GID 10001 or writable group 10001 |
| `loomspan-management/loomspan-data` | Retained encrypted CSI claim with scoped mounts for both Go and storage keepalive |
| `loomspan-management/loomspan-history` | Retained encrypted Longhorn `ReadWriteOnce` claim. Go mounts it at `/var/lib/loomspan/application-history` for `history.sqlite` and SQLite sidecars. |
| `/etc/loomspan/engine-tls/{tls.crt,tls.key,ca.crt}` | Required read-only engine management client certificate, key and CA |
| `/etc/loomspan/console/api-key` | Go's required immutable Console key, mirrored as `LOOMSPAN_CONSOLE_API_KEY` in the engine |
| `execution-engine.loomspan-engine.svc` | DNS-only engine server TLS identity. Go dials the watched Pod IP on 8443. |
| `/var/run/loomspan/engine-transport` and `/var/run/loomspan/engine-readiness` | Engine server TLS and the dedicated local snapshot credential |
| `/etc/loomspan/config/cloud.yaml` | Durable sole operator-edited Go YAML. Go mounts its directory read-only. |
| `/etc/loomspan/postgres/password` | Password mounted read-only through its own Secret |
| `/var/lib/loomspan/{packs,engine-traces,manual-uploads}` | Separate writable directories on the shared claim |
| `/var/run/loomspan/saved-analysis` | Go's pod-local temporary workspace on a disk-backed `emptyDir` with a 5 GiB volume limit |
| `/etc/loomspan/variable-encryption/key` | Read-only key from the immutable management Secret `loomspan-variable-encryption-key` |
| `http://<pod-ip>:8080/readyz` | Internal readiness. Kubelet probes it directly and public ingress omits it. |

Detailed saved-trace analysis uses a 4 GiB aggregate cache budget for raw working copies and indexes. Go opens the same pod-local workspace after a container restart and clears its abandoned cache files before accepting queries. Pod replacement discards the volume. Listing, basic inspection, original downloads and deletion work directly from the saved originals on the encrypted shared claim, including when the analysis cache cannot fit a file.

To update configuration, use a temporary authorized management pod with the writable `config` subdirectory. Write a temporary file in that directory, set owner `0:10001` and mode `0640`, then atomically rename it to `cloud.yaml`. During startup, Go rereads invalid YAML settings, including an unreadable password file or invalid CA file reference. It retries an unavailable database with the validated configuration. Once ready, Go rereads `reloadable` every two seconds and takes startup edits on restart. When rotating a password, update the referenced Secret out of band, wait for projection and restart Go so runtime connections use the new credentials. For a replacement Postgres database, restore it, set the replacement Secret and any new startup values, then run Reconcile and restart the existing Go deployment if its pod template is unchanged. Goose checks the restored history before serving.

Set the installation mission timeout in `startup.mission-timeout-default` and
`startup.mission-timeout-maximum` in `cloud.yaml`. Each setting independently
defaults to `60s` and `120s` respectively. Use positive durations with explicit
units and keep the default at or below the maximum. The engine exchange adds
15s to the maximum. The public Go server and the Invoke ingress route add 30s.
At a 60s maximum, the respective budgets are 75s and 90s.

To increase or decrease either setting, write the new durable `cloud.yaml`
and run `./loomspan-installer reconcile --context "$context"` from the
[unpacked bundle](../../../docs/runbook-k3s.md#3-initialize-update-and-recover).
For a checkout build, use the [source Reconcile command](#reconcile-from-a-cloud-checkout).
Plan for downtime while the workloads restart. The installer checks the
mounted timeout policy with the Cloud image and validates the matching ingress
before it stops the engine and then Go. The Go installer finishes waiting for
each deployment and its selected pods to stop before proceeding. The engine has a fixed 60s shutdown
drain and a 75s Kubernetes termination grace period regardless of the mission
timeout. The installer applies the new ingress and its matching Invoke Service
before starting either replacement. Go Reconcile applies the new templates
to stopped deployments at zero replicas and then starts the new revisions.
Startup waits if Go reads a policy that
differs from the installed pair. Keep the durable file stable during
reconciliation. After a failure, correct the reported file or deployment
prerequisite and rerun Reconcile against the existing volume and Secrets.

A Manager can set a positive application override below the maximum or clear
it to inherit the installation default. The backend caps an existing override
at a lowered maximum when preparing a generation and keeps the original
saved value. A serving generation keeps the timeout captured at publication.

## Scheduled retention

`loomspan-retention` runs one cleanup pass every five minutes in UTC. The
CronJob skips an overlapping start, and an exclusive lock on the shared
filesystem prevents concurrent passes even if Kubernetes delivers duplicate
Jobs. Keep `.loomspan-retention.lock` in place. Each pass takes one configuration
snapshot and scans the files still on disk. A pass skips cleanup when Go is
unready or the snapshot is unavailable. Changes to active limits apply on
the next pass.

The worker has a writable mount of the `engine-traces` subdirectory and a
read-only projection of `loomspan-retention-worker-tls`. It connects to
`loomspan-retention-api.loomspan-management.svc:8081` over mutual TLS. Go uses
`loomspan-retention-server-tls` and accepts the dedicated worker identity. Go
owns settings, packs and application history. Traefik uses the public Cloud
services on port 8080.

```bash
kubectl --context "$cloudTestContext" -n loomspan-management get cronjob loomspan-retention
kubectl --context "$cloudTestContext" -n loomspan-management get jobs --sort-by=.metadata.creationTimestamp
kubectl --context "$cloudTestContext" -n loomspan-management logs "job/$retentionJob"
kubectl --context "$cloudTestContext" -n loomspan-management exec deployment/loomspan-cloud -- df -k /var/lib/loomspan/engine-traces
```

Use a completed retention Job name for `$retentionJob`. The successful
measurement records give the retained engine trace count, bytes and
observation time per namespace. Correlate these over time with free space
from `df` and engine and pack trim audit records. For TLS or snapshot errors,
check the two Certificate Ready conditions and Go readiness. For a cleanup
error, check the named namespace and step in the Job log, and the backend log
for Go-owned pack or history operations. Successful removals before a failure
remain in the audit. After correction the next scheduled pass rescans.

Before a coordinated backup, volume switch or recovery, suspend the CronJob
and wait until its active Jobs finish before stopping the other writers.
Resume future scheduled starts once the matching storage and backend are
ready. The ten-second scheduling deadline limits the age of a missed tick.

```bash
kubectl --context "$cloudTestContext" -n loomspan-management patch cronjob loomspan-retention --type=merge -p '{"spec":{"suspend":true}}'
kubectl --context "$cloudTestContext" -n loomspan-management get cronjob loomspan-retention -o 'jsonpath={.status.active[*].name}'
# Resume after maintenance.
kubectl --context "$cloudTestContext" -n loomspan-management patch cronjob loomspan-retention --type=merge -p '{"spec":{"suspend":false}}'
```

During the designated installation checks, observe consecutive scheduled
Jobs and their logs and verify the worker's two mounts. Use the shared-volume
checks below to verify cross-node lock contention and release and same-directory
rename, then verify retained lookup after replacing the engine.

## Failure and volume recovery

Preserve the passphrase Secret, state ConfigMap, all claims and PVs, and both Longhorn volumes while diagnosing a partial installation. Verify the exact fault named by the installer using resource metadata, PV CSI references, Longhorn volume state and share service fields. A restored or replaced prerequisite can have a different UID. Treat re-establishing recorded identity as explicit storage recovery. Do not alter state to make a drift check pass. Stop writers and work from a verified backup before repairing bindings.

Keep protected off-cluster encrypted Longhorn backups of both filesystems and the corresponding Postgres backup. Quiesce Go and wait for its pod to exit before taking the history backup. Back up the entire history filesystem including any SQLite sidecars, and preserve the passphrase separately. Postgres contains the application creation UUIDs used by the history rows. The shared data volume backup includes durable config and `operator-recovery/variable-encryption-key`. The key copy is a root-owned file with mode 0400 in a root-owned directory with mode 0700. Regular Go, engine and storage keepalive workloads have no mount of this directory.

Use Longhorn's recovery procedure to reattach the surviving encrypted volumes or restore their backups as detached encrypted Longhorn volumes. The shared data volume uses RWX and the history volume uses RWO. Keep the saved passphrase available and inspect the names, sizes and encryption. Restore the matching Postgres database, prepare the namespaces, provision fresh ingress and database Secrets, and select the replacement cluster's issuer. Recover provisions new engine and retention TLS credentials and a new environment Console key. The application variable Secret uses the original key from the restored shared data volume.

### Recover from a Cloud checkout

Repeat [network qualification and promotion](../../../docs/runbook-k3s.md#2-prepare-the-namespaces-and-inputs) against replacement node UIDs and routes before restoring workload service. Run from `platform` on Linux or inside WSL2 after Prepare. Use the matching Postgres backup with its original variable-key check value, the restored Longhorn handles, the original volume passphrase, and fresh operator Secrets for the replacement cluster.

```sh
go run ./cmd/loomspan-installer recover --context CONTEXT --cluster-issuer ISSUER \
  --hostname CLOUD_HOSTNAME --backend-image BACKEND_IMAGE --engine-image ENGINE_IMAGE \
  --ingress-tls-secret INGRESS_TLS_SECRET --postgres-secret POSTGRES_SECRET \
  --recovered-volume SHARED_VOLUME --recovered-history-volume HISTORY_VOLUME
```

When starting both histories empty, use `--empty-history` in place of `--recovered-history-volume HISTORY_VOLUME`. A new encrypted history claim defaults to `10Gi`; set `--history-capacity` for that case if needed. Restore the shared filesystem and matching Postgres database in either case. Use `--postgres-password-key` for a selected password key and `--postgres-ca-key` for an optional CA. A packaged installer supplies the image digests for either omitted image flag.

Recover checks that the selected volumes are detached and unused on first binding. It reuses the exact recorded bindings after interruption. Enter the original passphrase at the hidden prompt when requested. The installer validates the restored SQLite database or the explicitly selected empty history, rebuilds the trace-only projection and reads the original application-variable key from a temporary read-only mount. A short-lived backend Pod authenticates the key against the existing Postgres check record in a read-only transaction. Recover removes its temporary Pods before applying the runtime workloads. The selected context needs permission to create, inspect and delete those Pods and read the protected copy by exec. Certificate admission is checked on each invocation.

Retry with the original sources and options after correcting a prerequisite or database fault. Preserve the retained volumes and credentials. An unusable history backup requires choosing the empty-history path before starting that recovery. Inspect a terminal initializer Job or conflicting recorded identity before trying to resume. A workload timeout leaves the completed storage state for Recover retry or ordinary Reconcile.

After both requested deployment revisions are Ready, the installer prints `Cluster recovery complete` and the Console URL. Open the Console and verify each application's **Serving status**, which may still show a pending restore. After each application is serving, check a retained pack, a previously uploaded trace and its existing invocation and operation records. In the explicit empty-history case verify both histories initially contain no records and the recovered shared data remains usable.

If history remains unavailable, inspect the restored history claim and
the bootstrap and backend logs. Application histories are keyed by creation
UUID. A new application reusing a namespace cannot see the original
application's history. [Longhorn backup restore](https://longhorn.io/docs/1.13.0/snapshots-and-backups/backup-and-restore/restore-from-a-backup/)

If the immutable variable key Secret is lost or replaced, stop Go and
preserve the original protected key file, both volumes and matching
Postgres backup. Use the [bundled Recover procedure](../../../docs/runbook-k3s.md#3-initialize-update-and-recover)
or the [checkout procedure](#recover-from-a-cloud-checkout) to establish
new resource identities with the original key. Keep the key out of shell
arguments and output. Record equality and readiness only. Key rotation
is outside V1.

## Verification on the designated fixture

Use a separate Bash session from `platform/` with kubectl, jq and the intended `cloudTestContext`. Run storage checks before installing the engine client TLS Secret if necessary. Keep test pods, markers and responder resources scoped to the designated fixture. Record exit statuses and nonsecret fields. Read Secret values only in process when comparing them and print a boolean.

### Certificate issuance and cold-start observation

```bash
kubectl --context "$cloudTestContext" -n loomspan-management wait --for=condition=Ready --timeout=180s certificate/loomspan-management-client-tls
kubectl --context "$cloudTestContext" -n loomspan-engine wait --for=condition=Ready --timeout=180s certificate/loomspan-engine-server-tls certificate/loomspan-engine-readiness-tls
kubectl --context "$cloudTestContext" -n loomspan-engine wait --for=condition=available --timeout=180s deployment/execution-engine
kubectl --context "$cloudTestContext" -n loomspan-engine get pods -l 'app.kubernetes.io/name=execution-engine' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,IP:.status.podIP,READY:.status.containerStatuses[0].ready,RESTARTS:.status.containerStatuses[0].restartCount'
kubectl --context "$cloudTestContext" -n loomspan-management logs deployment/loomspan-cloud
```

Check the initial `Engine Pod discovery changed` event for an authoritative watch, and the following `Engine Console connected` event for the matching Pod UID/IP, authenticated JVM ID, release version and zero publications. A built-in namespace can appear with no publication version. Check the projected TLS filenames without reading their contents. If a Pod waits on a Secret, record the affected Pod event and Certificate condition reason and rerun after issuance. For cert-manager renewal record Certificate revision and current leaf serial before and after projection, then observe a fresh verified engine session. Keep unrelated fixture values out of captured logs.

With approved impersonation and a short-lived fixture, exercise actual read-only list and watch using the installed ServiceAccount identity and RoleBinding. Use the JSON list's resourceVersion for the watch:

```bash
identity=system:serviceaccount:loomspan-management:loomspan-cloud
podsUri='/api/v1/namespaces/loomspan-engine/pods?labelSelector=app.kubernetes.io%2Fname%3Dexecution-engine'
rv=$(kubectl --context "$cloudTestContext" --as "$identity" get --raw "$podsUri" |
  jq -er '.metadata.resourceVersion | @uri')
kubectl --context "$cloudTestContext" --as "$identity" get --raw "$podsUri&watch=true&resourceVersion=$rv&timeoutSeconds=10"
```

Observe the installed backend's own list/watch transition too. Correlate its attributed metadata with API audit records if the fixture has audit enabled. Readiness and watch synchronization are independent, so the existing database recovery procedure still uses the same Go Pod and listener.

On the designated test installation, compare the Secret values in memory before and after closed-stdin Reconcile and an approved ordinary engine Pod replacement. Observe a fresh authenticated JVM snapshot after each step. A planned same-Pod JVM restart should keep the UID and change the JVM ID. On replacement both identities should change. For TLS and NetworkPolicy checks, use authorized temporary fixture peers and remove them after checking. From an allowed Go network identity exercise the correct cert/key, missing client cert, wrong-URI trusted client, wrong/untrusted server DNS identity and missing/incorrect key. From a non-Go Pod in management and a Go-labeled Pod in a differently named approved fixture namespace, confirm the engine API port does not accept traffic. Avoid injecting watch interruption unless approved for this cluster.

```bash
set +x
console_key_hash() {
  ( set -eo pipefail
    kubectl --context "$cloudTestContext" -n "$1" get secret loomspan-console-api-key -o json |
      jq -er '.data["api-key"] | select(length > 0)' | sha256sum
  )
}
compare_console_keys() {
  local current
  for ns in loomspan-management loomspan-engine; do
    current=$(console_key_hash "$ns") || return 1
    [[ $current == "$originalKeyHash" ]] || { echo "Key mismatch in $ns"; return 1; }
  done
  echo 'Both copies match the original.'
}
originalKeyHash=$(console_key_hash loomspan-management) && compare_console_keys
# Repeat compare_console_keys after closed-stdin Reconcile and each approved replacement.
# After the final comparison, run unset originalKeyHash.
```

For ordinary engine replacement, record the Pod's UID, delete the designated fixture Pod by name, and wait for a Ready engine with a different UID. Then correlate the new Pod and JVM ID in the Go logs and run the equality comparison again:

```bash
kubectl --context "$cloudTestContext" -n loomspan-engine delete pod "$enginePod" --wait=true
kubectl --context "$cloudTestContext" -n loomspan-engine get pods -l 'app.kubernetes.io/name=execution-engine' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.containerStatuses[0].ready'
kubectl --context "$cloudTestContext" -n loomspan-management logs deployment/loomspan-cloud
```

Record the Ready Pod names in `$enginePod` and `$goPod`. Write a unique fixture marker through the actual engine's trace mount, compare it through Go's trace mount, and remove that marker:

```bash
(
  set -e
  marker=$(cat /proc/sys/kernel/random/uuid)
  traceMarker="/var/lib/loomspan/engine-traces/verification-$marker"
  engine_exec() { kubectl --context "$cloudTestContext" -n loomspan-engine exec "$enginePod" -- "$@"; }
  engine_exec sh -c 'umask 077; printf %s "$1" > "$2"' marker "$marker" "$traceMarker"
  trap 'engine_exec rm -- "$traceMarker"' EXIT
  observed=$(kubectl --context "$cloudTestContext" -n loomspan-management exec "$goPod" -- cat "$traceMarker")
  [[ $observed == "$marker" ]] || { echo 'Trace marker mismatch' >&2; exit 1; }
)
kubectl --context "$cloudTestContext" -n loomspan-engine get deployment execution-engine -o 'jsonpath={.spec.template.spec.volumes[?(@.name=="traces")].persistentVolumeClaim.claimName}{"\n"}{.spec.template.spec.containers[0].volumeMounts[?(@.name=="traces")].mountPath}{"\n"}'
```

Inspect all Java workload volume and mount fields to confirm that its storage access is limited to the trace claim. Complete the storage and ingress checks below separately.

### Inspect Go installation storage

From the Linux or WSL2 shell used for the bundled installer, retain the explicit
`context` from the entry guide. Read the bound PVs and CSI handles from live
objects. Compare names and UIDs before and after a closed-stdin Reconcile.

```sh
shared_pv=$(kubectl --context "$context" -n loomspan-management get pvc loomspan-data -o 'jsonpath={.spec.volumeName}')
history_pv=$(kubectl --context "$context" -n loomspan-management get pvc loomspan-history -o 'jsonpath={.spec.volumeName}')
shared_handle=$(kubectl --context "$context" get pv "$shared_pv" -o 'jsonpath={.spec.csi.volumeHandle}')
history_handle=$(kubectl --context "$context" get pv "$history_pv" -o 'jsonpath={.spec.csi.volumeHandle}')
kubectl --context "$context" -n loomspan-management get pvc loomspan-data loomspan-history \
  -o 'custom-columns=CLAIM:.metadata.name,UID:.metadata.uid,VOLUME:.spec.volumeName'
kubectl --context "$context" get pv "$shared_pv" "$history_pv" \
  -o 'custom-columns=PV:.metadata.name,UID:.metadata.uid,RECLAIM:.spec.persistentVolumeReclaimPolicy,HANDLE:.spec.csi.volumeHandle,STAGESECRET:.spec.csi.nodeStageSecretRef.name'
kubectl --context "$context" -n longhorn-system get volumes.longhorn.io "$shared_handle" "$history_handle" \
  -o 'custom-columns=VOLUME:.metadata.name,UID:.metadata.uid,ENCRYPTED:.spec.encrypted,MODE:.spec.accessMode'
kubectl --context "$context" -n longhorn-system get "service/$shared_handle" \
  -o 'custom-columns=SERVICE:.metadata.name,UID:.metadata.uid,IP:.spec.clusterIP'
kubectl --context "$context" -n loomspan-engine get pvc loomspan-engine-traces \
  -o 'custom-columns=CLAIM:.metadata.name,UID:.metadata.uid,VOLUME:.spec.volumeName'
trace_pv=$(kubectl --context "$context" -n loomspan-engine get pvc loomspan-engine-traces -o 'jsonpath={.spec.volumeName}')
kubectl --context "$context" get pv "$trace_pv" \
  -o 'custom-columns=PV:.metadata.name,UID:.metadata.uid,SERVER:.spec.nfs.server,PATH:.spec.nfs.path'
```

Both Longhorn volumes must be encrypted. Expect RWX for `loomspan-data` and RWO
for `loomspan-history`. The engine claim must project only `engine-traces` from
the shared volume. If a recorded-identity comparison is needed, use `jq` to
select the three relevant entries from `data["bootstrap.json"]`:

```sh
kubectl --context "$context" -n loomspan-management get configmap loomspan-storage-state \
  -o 'jsonpath={.data.bootstrap\.json}' |
  jq '.Entries[] | select(.Name == "shared binding" or .Name == "history binding" or .Name == "NFS share")'
```

Match claim, PV, and volume UIDs and handles to the binding entries. Match
the Service UID and IPv4 address to the NFS share entry. Match the trace PV's
NFS server and path to the same entry. Read only Secret
metadata for identity comparisons. Follow the
[volume recovery procedure](#failure-and-volume-recovery) if a recorded resource
has been replaced.

### Encryption, repeatability and volume boundaries

Confirm Initialize reads the saved passphrase at a hidden prompt. Write
a unique marker through a scoped probe, [record the storage identities](#inspect-go-installation-storage),
run Reconcile with stdin closed, and recheck the marker and identities.
Have an authorized fixture operator compare the passphrase Secret only in
process and record the equality result. To exercise refusal without removing
a prerequisite, use a separate test operator denied access to one required
storage resource. Confirm that no PVC, PV, or volume was created or replaced.

### Shared trace visibility, rename and locking

Use a disposable installation that has passed the
[Go storage identity checks](#inspect-go-installation-storage). Check reports
API evidence only. This probe requires two distinct schedulable nodes and the
actual encrypted Longhorn mounts. Use the backend digest in the unpacked bundle's
`workload-images.json` or the same backend digest override used for deployment.
Each selected node must be able to pull it. Access to a registry from the Linux
or WSL2 administration host does not establish access from the nodes.

Set `management_node` and `engine_node` to actual node names, `context` to the
disposable context, and `backend_image` to that digest reference. Run the setup
in a shell where a failing command stops the sequence, such as `sh -e`. The
printed marker and probe name are needed for the separate terminal steps.

```sh
test -n "$context" && test -n "$backend_image" &&
  test -n "$management_node" && test -n "$engine_node" &&
  test "$management_node" != "$engine_node" || exit 1
management_label=$(kubectl --context "$context" get node "$management_node" \
  -o 'jsonpath={.metadata.labels.kubernetes\.io/hostname}')
engine_label=$(kubectl --context "$context" get node "$engine_node" \
  -o 'jsonpath={.metadata.labels.kubernetes\.io/hostname}')
test -n "$management_label" && test -n "$engine_label" &&
  test "$management_label" != "$engine_label" || exit 1
marker_dir=$(mktemp -d)
marker=$(basename "$marker_dir")
rmdir "$marker_dir"
probe="loomspan-trace-$(printf '%s' "$marker" | tr '[:upper:].' '[:lower:]-')"
printf 'probe=%s marker=%s\n' "$probe" "$marker"

create_trace_probe() {
  kubectl --context "$context" -n "$1" create -f - <<EOF
apiVersion: v1
kind: Pod
metadata:
  name: "$probe"
spec:
  nodeSelector:
    kubernetes.io/hostname: "$3"
  automountServiceAccountToken: false
  restartPolicy: Never
  securityContext:
    runAsNonRoot: true
    runAsUser: 10001
    runAsGroup: 10001
    seccompProfile:
      type: RuntimeDefault
  containers:
    - name: probe
      image: "$backend_image"
      command: ["/bin/sleep", "infinity"]
      securityContext:
        allowPrivilegeEscalation: false
        readOnlyRootFilesystem: true
        capabilities:
          drop: ["ALL"]
      volumeMounts:
        - name: trace
          mountPath: /var/lib/loomspan/engine-traces
$4
  volumes:
    - name: trace
      persistentVolumeClaim:
        claimName: "$2"
EOF
}
create_trace_probe loomspan-management loomspan-data "$management_label" '          subPath: engine-traces'
create_trace_probe loomspan-engine loomspan-engine-traces "$engine_label" ''
for namespace in loomspan-management loomspan-engine; do
  kubectl --context "$context" -n "$namespace" wait --for=condition=Ready --timeout=180s "pod/$probe"
  kubectl --context "$context" -n "$namespace" get pod "$probe" \
    -o 'custom-columns=POD:.metadata.name,UID:.metadata.uid,NODE:.spec.nodeName'
done
test "$(kubectl --context "$context" -n loomspan-management get pod "$probe" -o 'jsonpath={.spec.nodeName}')" = "$management_node"
test "$(kubectl --context "$context" -n loomspan-engine get pod "$probe" -o 'jsonpath={.spec.nodeName}')" = "$engine_node"
kubectl --context "$context" -n loomspan-management exec "$probe" -- \
  sh -ec 'cd /var/lib/loomspan/engine-traces; printf "%s" "$1" > "$1.tmp"; mv "$1.tmp" "$1"' sh "$marker"
kubectl --context "$context" -n loomspan-engine exec "$probe" -- \
  sh -ec 'cd /var/lib/loomspan/engine-traces; test "$(cat "$1")" = "$1"; test ! -e "$1.tmp"' sh "$marker"
```

In a separate terminal with the same `context`, `probe` and `marker`, start the
holder below. It prints `held` after acquiring the lock and waits for release.

```sh
kubectl --context "$context" -n loomspan-management exec "$probe" -- \
  flock -x "/var/lib/loomspan/engine-traces/$marker.lock" \
  sh -ec 'echo held; while test ! -f "$1.release"; do sleep 1; done' \
  sh "/var/lib/loomspan/engine-traces/$marker"
```

After `held`, run the contention check and release in the first terminal.
An I/O failure or a different exit status leaves lock contention unverified.

```sh
trace_dir=/var/lib/loomspan/engine-traces
lock_status=0
kubectl --context "$context" -n loomspan-engine exec "$probe" -- \
  flock -E 91 -n "$trace_dir/$marker.lock" true || lock_status=$?
printf 'contending lock exit=%s\n' "$lock_status"
kubectl --context "$context" -n loomspan-management exec "$probe" -- touch "$trace_dir/$marker.release"
test "$lock_status" -eq 91
```

Wait for the holder to exit. Retry the engine lock and require exit 0.

```sh
kubectl --context "$context" -n loomspan-engine exec "$probe" -- \
  flock -E 91 -n "$trace_dir/$marker.lock" true
```

While the probes are running, verify the existing direct-NFS NetworkPolicy
boundary separately from file access. Read only the Service IP and share manager
Pod IP and require an actual TCP connection attempt from the engine probe to
each to fail. Check for the completion line emitted by the remote shell.
An exec error, missing tool, or missing address leaves the check unverified.

```sh
share_ip=$(kubectl --context "$context" -n longhorn-system get "service/$shared_handle" -o 'jsonpath={.spec.clusterIP}')
share_pod_ip=$(kubectl --context "$context" -n longhorn-system get "pod/share-manager-$shared_handle" -o 'jsonpath={.status.podIP}')
test -n "$share_ip" && test -n "$share_pod_ip" || exit 1
for address in "$share_ip" "$share_pod_ip"; do
  result=$(kubectl --context "$context" -n loomspan-engine exec "$probe" -- \
    sh -c 'command -v timeout >/dev/null && command -v bash >/dev/null || exit 1
      status=0
      timeout 5 bash -c '"'"'exec 3<>"/dev/tcp/$1/2049"'"'"' sh "$1" || status=$?
      printf "direct NFS exit=%s\n" "$status"' sh "$address")
  printf '%s %s\n' "$address" "$result"
  case "$result" in
    'direct NFS exit=1'|'direct NFS exit=124') ;;
    *) exit 1 ;;
  esac
done
```

Remove the probe files and both pods after recording the results. If
interrupted, use the same names to clean up after releasing the holder.

```sh
kubectl --context "$context" -n loomspan-management exec "$probe" -- \
  rm -f -- "$trace_dir/$marker" "$trace_dir/$marker.tmp" "$trace_dir/$marker.lock" "$trace_dir/$marker.release"
kubectl --context "$context" -n loomspan-management delete pod "$probe"
kubectl --context "$context" -n loomspan-engine delete pod "$probe"
```

For the other backend volume boundaries, model a management probe on
`backend.yaml` and omit its traffic selector and Secrets. Mount each
declared subdirectory, use `findmnt -T` to check mount options, read
the config path metadata, and create, read and remove a unique file in
each writable directory. The engine probe should have only the trace
volume and no operator recovery directory.

### Kubernetes identity and backend readiness

```bash
goIdentity='system:serviceaccount:loomspan-management:loomspan-cloud'
kubectl --context "$cloudTestContext" auth can-i list pods --as "$goIdentity" -n loomspan-engine
kubectl --context "$cloudTestContext" auth can-i watch pods --as "$goIdentity" -n loomspan-engine
kubectl --context "$cloudTestContext" auth can-i delete pods --as "$goIdentity" -n loomspan-engine
kubectl --context "$cloudTestContext" auth can-i get secrets --as "$goIdentity" -n loomspan-engine
kubectl --context "$cloudTestContext" -n loomspan-management get pods -l 'app.kubernetes.io/name=loomspan-cloud' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.containerStatuses[0].ready,CONTAINER:.status.containerStatuses[0].containerID,RESTARTS:.status.containerStatuses[0].restartCount'
kubectl --context "$cloudTestContext" -n loomspan-management port-forward "pod/$goPod" 18080:8080
```

Record `$goPod` from the listing. Exercise malformed YAML and invalid/HTTP issuer values while the process starts, then atomically replace the config with an offline but valid HTTPS issuer. Also start a fresh Go process with the authorized Postgres fixture offline, record the original pod/container identities, run `curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:18080/readyz`, restore Postgres, and repeat until status switches from 503 to 200. Verify identity and restart count are unchanged. Observe the Go Service after readiness with `kubectl --context $cloudTestContext -n loomspan-management get endpointslice -l kubernetes.io/service-name=loomspan-cloud`. Check `curl -i "https://$cloudHostname/"` with normal certificate validation and confirm upstream routing to the Go Service from the fixture's Traefik access log. At this checkpoint the empty Cloud router returns 404. `/readyz` is observable through the port-forward and will never be routed through the public IngressRoute.

Write a unique pack marker through a scoped probe using `printf '%s'` to write a known value. Record the filename in `$packMarker` and the value in `$packMarkerValue`. Replace only `$goPod` in the designated test installation and wait for the new Go pod to become ready. Verify that the pod UID changed and the replacement pod reads the same bytes:

```bash
kubectl --context "$cloudTestContext" -n loomspan-management exec "$newGoPod" -- sh -ec 'printf "%s" "$2" | cmp -s - "$1"' sh "/var/lib/loomspan/packs/$packMarker" "$packMarkerValue"
```

Repeat the HTTPS check and clean up the marker. If the engine TLS Secret blocks Go startup, record the missing mount evidence with the affected check and rerun after PR 2.1.3 issues it.

### Ingress response and body verification

Inspect the admitted route with `kubectl --context $cloudTestContext -n loomspan-management get ingressroute loomspan-cloud -o yaml`. For timing and body tests use a dedicated, access-controlled verification hostname and an authorized disposable responder Service on port 8080. Use the installed Invoke budget with the verification hostname and responder Service.

```bash
# Set probeHostname and probeIngressTlsSecret for the disposable host.
(
  set -euo pipefail
  : "${probeHostname:?}" "${probeIngressTlsSecret:?}"
  installed=$(kubectl --context "$cloudTestContext" -n loomspan-management get ingressroute loomspan-cloud -o json)
  [[ $probeHostname =~ ^[a-z0-9][a-z0-9.-]*$ ]]
  jq -e --arg host "$probeHostname" --arg secret "$probeIngressTlsSecret" '
    def hostRule: "^Host[(]`[^`]+`[)]";
    if any(.spec.routes[]; (.match | test(hostRule) | not) or
          (.match | startswith("Host(`"+$host+"`)")))
    then error("Expected a different, explicit installation hostname") else . end |
    .metadata = {name:"loomspan-http-probe",namespace:"loomspan-management"} |
    .spec.tls.secretName = $secret |
    .spec.routes[].match |= sub(hostRule; "Host(`"+$host+"`)") |
    .spec.routes[].services[].name = "loomspan-http-probe"
  ' <<<"$installed" | kubectl --context "$cloudTestContext" create -f -
)
```

Use the installation's approved test responder. For a disposable equivalent, save the following as `probe.py` in a temporary directory. Choose an approved Python 3 image in `$probeImage`.

```python
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from time import sleep
from urllib.parse import parse_qs, urlsplit

class Probe(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def do_POST(self):
        if self.headers.get("Transfer-Encoding", "").lower() == "chunked":
            count = 0
            while True:
                size = int(self.rfile.readline().split(b";", 1)[0], 16)
                if size == 0:
                    self.rfile.readline()
                    break
                count += len(self.rfile.read(size))
                self.rfile.read(2)
        else:
            count = len(self.rfile.read(int(self.headers.get("Content-Length", "0"))))
        delay = int(parse_qs(urlsplit(self.path).query).get("delay", ["0"])[0])
        sleep(delay)
        body = f"{count}\n".encode()
        self.send_response(200)
        self.send_header("Content-Type", "text/plain")
        self.send_header("Content-Length", str(len(body)))
        self.end_headers()
        self.wfile.write(body)

    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Transfer-Encoding", "chunked")
        self.end_headers()
        for part in (b"data: first\n\n", b"data: second\n\n"):
            self.wfile.write(f"{len(part):x}\r\n".encode() + part + b"\r\n")
            self.wfile.flush()
            if part.startswith(b"data: first"):
                sleep(215)
        self.wfile.write(b"0\r\n\r\n")

ThreadingHTTPServer(("0.0.0.0", 8080), Probe).serve_forever()
```

```bash
probeScript=/path/to/probe.py
kubectl --context "$cloudTestContext" -n loomspan-management create configmap loomspan-http-probe --from-file="probe.py=$probeScript"
kubectl --context "$cloudTestContext" -n loomspan-management create -f - <<YAML
apiVersion: v1
kind: Pod
metadata:
  name: loomspan-http-probe
  labels: {app: loomspan-http-probe}
spec:
  automountServiceAccountToken: false
  containers:
    - name: probe
      image: ${probeImage:?Set probeImage}
      command: [python, /probe/probe.py]
      ports: [{containerPort: 8080}]
      volumeMounts: [{name: probe, mountPath: /probe, readOnly: true}]
  volumes:
    - name: probe
      configMap: {name: loomspan-http-probe}
YAML
kubectl --context "$cloudTestContext" -n loomspan-management expose pod loomspan-http-probe --port=8080
kubectl --context "$cloudTestContext" -n loomspan-management wait --for=condition=Ready --timeout=120s pod/loomspan-http-probe
```

- For POST on the exact Publish and Invoke paths, accept `delay` seconds in the query, hold the response and return status 200 with the number of received body bytes. Read both Content-Length and HTTP/1.1 chunked bodies fully. Run Publish with delays 95 and 215 seconds. For a 60s maximum, run Invoke with delays 85 and 95 seconds. For other maximums, test just below and above the configured maximum plus 30s. Use an outer client timeout above each test duration and record the elapsed time, response or disconnect, and transport mode.
- For an ordinary stream, flush one chunk promptly and another after 215 seconds. Confirm separate received timestamps with `curl --no-buffer` and an outer timeout over 215s.
- Create files of exactly 20,971,520 and 20,971,521 bytes. Send each to the Invoke fixture with `curl --http1.1 --data-binary "@$bodyPath" "https://$probeHostname/api/cloud/v1/applications/u42-probe/invoke"`. Repeat with `-H 'Transfer-Encoding: chunked'`. Verify that the responder reports the exact count in all four cases. For a 60s maximum, repeat one full-size upload with `--limit-rate 300K --max-time 100`. Expect the complete byte count after roughly 68 seconds, within the 90s Invoke budget. The route overrides Traefik's default 60s request read timeout. PR 2.1.7 owns the real Go Invoke rejection above 20 MiB. PR 2.1.5 owns the exact 1,000,000 original ZIP-byte Stage boundary. PR 2.1.6 owns a real Publish completed after 90 seconds.

Remove the temporary route, responder and generated bodies by their exact names when done. Keep the responder off the production hostname.

```bash
kubectl --context "$cloudTestContext" -n loomspan-management delete ingressroute loomspan-http-probe
kubectl --context "$cloudTestContext" -n loomspan-management delete service,configmap,pod loomspan-http-probe
```

### Local PostgreSQL integration

The Go test suite performs no PostgreSQL network calls by default. For an explicit disposable loopback server, set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` (with the `loomspan_test_` prefix), and `LOOMSPAN_TEST_PGPASSWORD_FILE` (an absolute temporary test password file). Give the fixture role permission to create test databases. The row security test also needs `CREATEROLE` on the disposable server to simulate a client with accidental table grants. It rolls back the test role and grants. Keep this privilege out of the deployed backend's requirements.

```bash
go test ./internal/cloudbackend -run '^TestPostgres(Migration|RowSecurity)Integration$' -count=1 -v
```

The test creates and removes dedicated databases, holds the actual PostgreSQL advisory key, interrupts connection through a loopback gate, and checks both committed and failed Goose migrations.
