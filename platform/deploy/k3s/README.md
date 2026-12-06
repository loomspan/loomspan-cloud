# Full Cloud on K3s

For an unpacked installer bundle, start with the [K3s runbook](../../../docs/runbook-k3s.md) and use the packaged executable for cluster operations. Each installation uses dedicated `loomspan-management` and `loomspan-engine` namespaces. Use kubectl and an explicit Kubernetes context for each operation.

The image build, Cloud checkout commands, and PowerShell lifecycle procedure in this reference require a source checkout. The cluster prerequisites, settings, recovery, and verification guidance also apply to packaged installations.

## Build the images

Use a clean Cloud source snapshot from local Git and an absolute
`$frameworkSource` path to a local Framework repository containing the exact
locked commit. From the Cloud repository root, use the
pinned Go 1.26.5, Node.js 24.18.0, npm 12.0.2, and Java 21 with Maven:

```powershell
go -C platform run ./internal/buildtool framework-inputs materialize --source $frameworkSource
$cloudVersion = go -C platform run ./internal/buildtool cloud-version
go -C platform run ./internal/buildtool build-cloud --expected-version $cloudVersion --linux-images
pwsh -NoProfile -File ./execution-engine/build-pinned.ps1 -FrameworkSource $frameworkSource
```

The Cloud build verifies the frontend and runs host tests once, then links
`platform/build/linux/amd64/loomspan-cloud` and
`platform/build/linux/arm64/loomspan-cloud`. Both embed the same verified browser
assets and carry the independently pinned Framework compatibility version.
The release binaries use the baseline Go CPU levels for both platforms
regardless of the build host's CPU tuning.
The Java build verifies the nested Framework starter and records the commit,
POM version and byte hashes in `execution-engine/target/pinned-framework.json`.

For a local rehearsal, use a Buildx builder and Docker daemon that support
`linux/amd64` and `linux/arm64` execution, using emulation when needed. Use a
dedicated registry volume and a free port bound to loopback. The following
Docker Desktop example puts BuildKit in the registry container's network
namespace so the same address works from BuildKit, Docker and the build tool.
Choose a new `$candidateDir` under an existing output parent outside the
temporary source snapshot, and an available `$registryPort`.

```powershell
$fixture = "loomspan-images-$([guid]::NewGuid().ToString('N'))"
$registry = "127.0.0.1:$registryPort"
$registryName = "$fixture-registry"
$builder = "$fixture-builder"
$config = Join-Path ([IO.Path]::GetTempPath()) "$fixture.toml"
docker volume create $registryName
docker run -d --name $registryName -p "${registry}:$registryPort" `
  -e "REGISTRY_HTTP_ADDR=0.0.0.0:$registryPort" -v "${registryName}:/var/lib/registry" registry:3
@("[registry.`"$registry`"]", "  http = true") | Set-Content -Encoding utf8NoBOM $config
docker buildx create --name $builder --driver docker-container `
  --driver-opt "network=container:$registryName" --buildkitd-config $config
docker buildx inspect --bootstrap $builder
go -C platform run ./internal/buildtool workload-images --builder $builder --registry $registry `
  --output $candidateDir --expected-version $cloudVersion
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

```powershell
$images = Get-Content -Raw (Join-Path $candidateDir 'workload-images.json') | ConvertFrom-Json
pwsh -NoProfile -File ./execution-engine/verify-image.ps1 -Image $images.engine.reference -FrameworkVersion $images.frameworkVersion
```

## Cluster and database prerequisites

- Designate a non-production K3s context in `$cloudTestContext` and dedicated HTTPS hostname in `$cloudHostname`, with DNS and routing to the cluster. Use K3s Traefik 3.8 or newer in `kube-system`, a `websecure` entrypoint, the Kubernetes CRD provider and matching IngressRoute CRD with per-route read and write timeouts. Check that entrypoint policy, the backend transport and any upstream proxy preserve 210s for Publish and Restart, the configured maximum plus 30s for Invoke, and regular streaming. Permit both 20,971,520 and 20,971,521 received body bytes at each ingress hop. [Traefik IngressRoute](https://doc.traefik.io/traefik/v3.8/reference/routing-configuration/kubernetes/crd/http/ingressroute/)
- Use Longhorn 1.13 or newer in `longhorn-system`, Linux nodes with NFSv4.1 clients and `dm_crypt`/cryptsetup, a healthy CSI driver, and a regular RWX share reachable from the kubelet through its IPv4 ClusterIP. Use a CNI that enforces NetworkPolicy port ranges for workload TCP/UDP, including Service and endpoint access. Enforce restricted pod security in `loomspan-engine`. Limit creation of policies and pods to trusted operators and the authorized deployment path. Admission checks confirm the schema, and the storage probes below confirm actual enforcement. [Longhorn encryption](https://longhorn.io/docs/1.13.0/advanced-resources/security/volume-encryption/) · [Longhorn RWX](https://longhorn.io/docs/1.13.0/nodes-and-volumes/volumes/rwx-volumes/)
- Restrict reads of Longhorn share-manager Pods to trusted storage operators. Longhorn 1.13 reads the passphrase from the PV's node-publish Secret and puts its value in the share-manager Pod spec. For cluster auditing, configure metadata-only capture for Secrets and Longhorn Pods before provisioning. Use selected fields for storage evidence and exclude full Longhorn Pod specs, Secret payloads and share-manager environment dumps from diagnostic exports and support bundles. [Longhorn 1.13 share-manager controller](https://github.com/longhorn/longhorn-manager/blob/v1.13.0/controller/share_manager_controller.go#L1466-L1476) · [Kubernetes audit levels](https://kubernetes.io/docs/tasks/debug/debug-cluster/audit/#audit-policy)
- Start with a dedicated Postgres database and a user with permission to connect and create the migration history and required schema objects. For Supabase use the direct endpoint or the session pooler with `verify-full`, using the actual endpoint hostname and its CA. Reserve `disable` for an approved cleartext private fixture. Use a test database whose interruption and restoration are explicitly authorized to exercise readiness recovery.
- Configure the dedicated Supabase issuer using [Cloud sign-in and companion OAuth](#cloud-sign-in-and-companion-oauth).
- Install cert-manager with a Ready, operator-designated `$clusterIssuer` ClusterIssuer that signs all three engine credentials and supplies the installation trust bundle in `ca.crt`. It must support DNS SANs, URI SANs and separate TLS client and server usages. Keep its private issuer key and authority under the installation's credential policy.

### Check and Prepare from a Cloud checkout

From `platform` on a Linux administration host or inside WSL2, use the existing kubeconfig and kubectl. Replace `CONTEXT` and `ISSUER` with the target context and designated cert-manager ClusterIssuer.

```sh
go run ./cmd/loomspan-installer check --context CONTEXT --cluster-issuer ISSUER
go run ./cmd/loomspan-installer prepare --context CONTEXT
```

`check` is optional and can run before either namespace exists. It reads named Kubernetes resources and reports `verified` for observed API evidence, `missing` for absent prerequisites or capabilities, and `unverified` for failed inspections or prerequisites that need a live observation. Missing prerequisites and failed API inspections produce a nonzero exit. Verify cross-node locking and atomic rename using the [live storage probe](#shared-trace-visibility-rename-and-locking).

`prepare` applies the two Loomspan namespaces and verifies the returned engine namespace has restricted Pod Security enforcement. If a namespace is terminating, wait for deletion to finish and rerun Prepare. If namespace admission changes the engine's enforce label, correct the admission policy and rerun Prepare. Create the ingress TLS and database Secrets in `loomspan-management` after Prepare succeeds using the [operator input procedure](../../../docs/runbook-k3s.md#2-prepare-the-namespaces-and-inputs). Repeat Prepare as needed to reconcile the namespace declarations. Storage, credentials and workloads follow in the [installation procedure](#first-installation-and-ordinary-updates).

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

Prepare the two namespaces so the operator can provision input Secrets before installing workloads.

```powershell
pwsh -NoProfile -File ./deploy/k3s/install.ps1 -Context $cloudTestContext -Mode Prepare
```

In `loomspan-management`, use the installation's Secret provisioning process to provide:

- `$ingressTlsSecret`, a `kubernetes.io/tls` Secret with a current certificate and matching private key for `$cloudHostname`.
- `$postgresSecret`, a separate Secret containing the exact password bytes as key `password` by default. Set `-PostgresPasswordKey` to project a different key at the same fixed path. Add `-PostgresCaKey` to project a private CA at `/etc/loomspan/postgres/ca.crt` if needed. The example uses system roots when `root-ca-file` is omitted.
Create `$initialYaml` from [cloud.example.yaml](cloud.example.yaml), supplying environment-specific settings and leaving password bytes in the Secret. Generate a Longhorn passphrase and save it out of cluster before answering the installer's hidden prompt. The installer creates the immutable passphrase Secret before provisioning the claim. The input travels via kubectl stdin. Do not use shell transcription that could persist credential input. The bootstrap job seeds the file onto the volume once and the installer discards the temporary ConfigMap once the installation records storage identity.

```powershell
$install = @{
    Context = $cloudTestContext; Hostname = $cloudHostname; Image = $cloudImage
    EngineImage = $engineImage; ClusterIssuer = $clusterIssuer
    IngressTlsSecret = $ingressTlsSecret; PostgresSecret = $postgresSecret
}
& ./deploy/k3s/install.ps1 @install -Mode Initialize -InitialConfig $initialYaml
```

Both claims default to `10Gi`. Set `-Capacity` for the shared data filesystem and `-HistoryCapacity` for the dedicated history filesystem when initializing. The history bootstrap job creates both SQLite tables on the encrypted history claim before workloads are applied. Store the context, hostname, image, resource names and Secret references in your operator records. For unattended changes, call the same entry point with closed stdin, as in a job without an input stream:

```powershell
& {} | pwsh -NonInteractive -NoProfile -File ./deploy/k3s/install.ps1 -Mode Reconcile -Context $cloudTestContext -Hostname $cloudHostname -Image $cloudImage -EngineImage $engineImage -ClusterIssuer $clusterIssuer -IngressTlsSecret $ingressTlsSecret -PostgresSecret $postgresSecret
```

Use the same optional CA/password-key arguments on subsequent runs if configured. The installer checks the immutable `loomspan-storage-state` ConfigMap against the actual Secret, both StorageClasses, PVCs, PVs and Longhorn volumes, and the share Service and trace projection before workload writes. Missing, replaced or incompatible storage stops reconciliation. Ordinary upgrades use one Go replica and `Recreate`, which can briefly interrupt service. On pod replacement or node movement, Longhorn reattaches the same history claim and Go opens the existing database. Reconcile can resume workload application after a confirmed storage bootstrap. Avoid concurrent operator runs.

The installer issues three cert-manager Certificate resources and creates two immutable namespace-local copies of one random 256-bit Console key. On retry after a partial key creation, Reconcile copies the one valid existing value. A conflicting create stops the current invocation. Rerun after inspecting the Secret state and preserve the winner's key when both copies agree. A mismatch, invalid value, or both copies missing after provisioning requires operator recovery of the original key. Preserve the credential-free `loomspan-console-key-initialized` ConfigMap alongside the two Secrets during workload changes. Ordinary Pod replacements reuse the two Secrets.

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
Use the following command for an installation made with the PowerShell entry
point.

```powershell
& ./deploy/k3s/install.ps1 @install -Mode Reconcile
```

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

```powershell
kubectl --context $cloudTestContext -n loomspan-management get cronjob loomspan-retention
kubectl --context $cloudTestContext -n loomspan-management get jobs --sort-by=.metadata.creationTimestamp
kubectl --context $cloudTestContext -n loomspan-management logs job/$retentionJob
kubectl --context $cloudTestContext -n loomspan-management exec deployment/loomspan-cloud -- df -k /var/lib/loomspan/engine-traces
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

```powershell
kubectl --context $cloudTestContext -n loomspan-management patch cronjob loomspan-retention --type=merge -p '{"spec":{"suspend":true}}'
kubectl --context $cloudTestContext -n loomspan-management get cronjob loomspan-retention -o 'jsonpath={.status.active[*].name}'
# Resume after maintenance.
kubectl --context $cloudTestContext -n loomspan-management patch cronjob loomspan-retention --type=merge -p '{"spec":{"suspend":false}}'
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

Run from `platform` on Linux or inside WSL2 after Prepare. Use the matching Postgres backup with its original variable-key check value, the restored Longhorn handles, the original volume passphrase, and fresh operator Secrets for the replacement cluster.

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

### PowerShell recovery

```powershell
& ./deploy/k3s/install.ps1 @install -Mode Recover -RecoveredVolume $restoredVolume -RecoveredHistoryVolume $restoredHistoryVolume
```

Enter the original volume passphrase. Recover prebinds a static CSI PV to the restored handle and requires the existing durable `config/cloud.yaml` and protected key copy. Confirm the restored config points to the matching database before running Recover. The operator needs permission in `loomspan-management` to create, observe, exec into and remove a temporary recovery Pod, and to create the immutable Secret. Recover uses a short-lived Pod with the recovery subdirectory mounted read-only. It captures the key in memory, creates the Secret through kubectl stdin and removes the Pod before deploying Go. The projection is rebuilt from the volume's live share endpoint. Check readiness, a restored pack, a manual upload and a historical trace, then write a new trace before retiring the previous storage. [Longhorn backup restore](https://longhorn.io/docs/1.13.0/snapshots-and-backups/backup-and-restore/restore-from-a-backup/)

Recover also binds the restored history volume and checks the SQLite database before applying workloads. Verify searchable invocation and operations records for the restored applications. An application created again under a reused namespace has a new creation UUID and cannot see the prior creation's records. If the history attachment fails or Go cannot open the database, inspect the history claim and the backend or bootstrap logs. Once the correct volume is available, restart Go. A failed history read reports unavailable.

If the history backup is unusable, choose empty history explicitly. This provisions a new volume and starts both tables empty. Keep the rest of the shared data and Postgres recovery procedure.

```powershell
& ./deploy/k3s/install.ps1 @install -Mode Recover -RecoveredVolume $restoredVolume -StartEmptyHistory
```

Initialize creates the variable key once. Go Reconcile verifies the immutable Secret against the identity in the completed bootstrap record. If that Secret is lost or replaced, stop Go and preserve the original key file, both volumes, and the corresponding Postgres backup for explicit recovery. Follow the [bundled Recover procedure](../../../docs/runbook-k3s.md#3-initialize-update-and-recover) to establish new resource identities with the original variable key. A [source checkout procedure](#recover-from-a-cloud-checkout) is also available.

For an installation made with the PowerShell entry point, stop Go after losing the Secret and have the authorized storage operator restore the original file from the protected volume or matching backup. Read it from a temporary Pod scoped to the read-only `operator-recovery` subdirectory. Recreate an immutable Opaque Secret named `loomspan-variable-encryption-key` in `loomspan-management` with the exact file bytes in `stringData.key`, submitting the object through kubectl stdin. Remove the temporary Pod, run PowerShell Reconcile and restart Go. The key file holds a canonical base64 string for 32 random bytes. Go requires the original key to authenticate the check value in Postgres before it becomes ready. Keep the key out of shell arguments and output, store no exported Secret manifests, and record only equality and readiness results. Key rotation is outside V1.

## Verification on the designated fixture

Run storage checks before installing the engine client TLS Secret if necessary. Keep test pods, markers and responder resources scoped to the designated fixture. Record exit statuses and nonsecret fields. Read Secret values only in process when comparing them and print a boolean.

### Certificate issuance and cold-start observation

```powershell
kubectl --context $cloudTestContext -n loomspan-management wait --for=condition=Ready --timeout=180s certificate/loomspan-management-client-tls
kubectl --context $cloudTestContext -n loomspan-engine wait --for=condition=Ready --timeout=180s certificate/loomspan-engine-server-tls certificate/loomspan-engine-readiness-tls
kubectl --context $cloudTestContext -n loomspan-engine wait --for=condition=available --timeout=180s deployment/execution-engine
kubectl --context $cloudTestContext -n loomspan-engine get pods -l 'app.kubernetes.io/name=execution-engine' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,IP:.status.podIP,READY:.status.containerStatuses[0].ready,RESTARTS:.status.containerStatuses[0].restartCount'
kubectl --context $cloudTestContext -n loomspan-management logs deployment/loomspan-cloud
```

Check the initial `Engine Pod discovery changed` event for an authoritative watch, and the following `Engine Console connected` event for the matching Pod UID/IP, authenticated JVM ID, release version and zero publications. A built-in namespace can appear with no publication version. Check the projected TLS filenames without reading their contents. If a Pod waits on a Secret, record the affected Pod event and Certificate condition reason and rerun after issuance. For cert-manager renewal record Certificate revision and current leaf serial before and after projection, then observe a fresh verified engine session. Keep unrelated fixture values out of captured logs.

With approved impersonation and a short-lived fixture, exercise actual read-only list and watch using the installed ServiceAccount identity and RoleBinding. Use the JSON list's resourceVersion for the watch:

```powershell
$identity = 'system:serviceaccount:loomspan-management:loomspan-cloud'
$podsUri = '/api/v1/namespaces/loomspan-engine/pods?labelSelector=app.kubernetes.io%2Fname%3Dexecution-engine'
$list = kubectl --context $cloudTestContext --as $identity get --raw $podsUri | ConvertFrom-Json
$rv = [uri]::EscapeDataString($list.metadata.resourceVersion)
kubectl --context $cloudTestContext --as $identity get --raw "$podsUri&watch=true&resourceVersion=$rv&timeoutSeconds=10"
```

Observe the installed backend's own list/watch transition too. Correlate its attributed metadata with API audit records if the fixture has audit enabled. Readiness and watch synchronization are independent, so the existing database recovery procedure still uses the same Go Pod and listener.

On the designated test installation, compare the Secret values in memory before and after closed-stdin Reconcile and an approved ordinary engine Pod replacement. Observe a fresh authenticated JVM snapshot after each step. A planned same-Pod JVM restart should keep the UID and change the JVM ID. On replacement both identities should change. For TLS and NetworkPolicy checks, use authorized temporary fixture peers and remove them after checking. From an allowed Go network identity exercise the correct cert/key, missing client cert, wrong-URI trusted client, wrong/untrusted server DNS identity and missing/incorrect key. From a non-Go Pod in management and a Go-labeled Pod in a differently named approved fixture namespace, confirm the engine API port does not accept traffic. Avoid injecting watch interruption unless approved for this cluster.

```powershell
function Read-InstallConsoleKey([string]$namespace) {
    $encoded = kubectl --context $cloudTestContext -n $namespace get secret loomspan-console-api-key -o 'jsonpath={.data.api-key}'
    if ($LASTEXITCODE -or !$encoded) { throw 'Could not read the installation Console key.' }
    return $encoded
}
$originalKey = Read-InstallConsoleKey loomspan-management
$javaKey = Read-InstallConsoleKey loomspan-engine
[pscustomobject]@{ InitialCopiesAgree = $originalKey -ceq $javaKey }
# Run the closed-stdin Reconcile above, then repeat this comparison after each approved Pod replacement.
$goKey = Read-InstallConsoleKey loomspan-management
$javaKey = Read-InstallConsoleKey loomspan-engine
[pscustomobject]@{ GoMatchesOriginal = $goKey -ceq $originalKey; JavaMatchesOriginal = $javaKey -ceq $originalKey }
Remove-Variable originalKey,goKey,javaKey
```

For ordinary engine replacement, record the Pod's UID, delete the designated fixture Pod by name, and wait for a Ready engine with a different UID. Then correlate the new Pod and JVM ID in the Go logs and run the equality comparison again:

```powershell
kubectl --context $cloudTestContext -n loomspan-engine delete pod $enginePod --wait=true
kubectl --context $cloudTestContext -n loomspan-engine get pods -l 'app.kubernetes.io/name=execution-engine' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.containerStatuses[0].ready'
kubectl --context $cloudTestContext -n loomspan-management logs deployment/loomspan-cloud
```

Record the Ready Pod names in `$enginePod` and `$goPod`. Write a unique fixture marker through the actual engine's trace mount, compare it through Go's trace mount, and remove that marker:

```powershell
$marker = [guid]::NewGuid().ToString('N')
$traceMarker = "/var/lib/loomspan/engine-traces/verification-$marker"
kubectl --context $cloudTestContext -n loomspan-engine exec $enginePod -- sh -c 'umask 077; printf %s "$1" > "$2"' marker $marker $traceMarker
if ($LASTEXITCODE) { throw 'The engine could not write to its trace mount.' }
try {
    $observed = kubectl --context $cloudTestContext -n loomspan-management exec $goPod -- cat $traceMarker
    if ($LASTEXITCODE -or $observed -cne $marker) { throw 'Go did not read the same trace marker.' }
} finally {
    kubectl --context $cloudTestContext -n loomspan-engine exec $enginePod -- rm -- $traceMarker
}
kubectl --context $cloudTestContext -n loomspan-engine get deployment execution-engine -o 'jsonpath={.spec.template.spec.volumes[?(@.name=="traces")].persistentVolumeClaim.claimName}{"\n"}{.spec.template.spec.containers[0].volumeMounts[?(@.name=="traces")].mountPath}{"\n"}'
```

Inspect all Java workload volume and mount fields to confirm that its storage access is limited to the trace claim. Complete the storage and ingress checks below separately.

### Encryption, repeatability and volume boundaries

```powershell
$state = kubectl --context $cloudTestContext -n loomspan-management get configmap loomspan-storage-state -o json | ConvertFrom-Json
kubectl --context $cloudTestContext get pv $state.data.pvName -o 'custom-columns=PV:.metadata.name,UID:.metadata.uid,RECLAIM:.spec.persistentVolumeReclaimPolicy,HANDLE:.spec.csi.volumeHandle,STAGESECRET:.spec.csi.nodeStageSecretRef.name'
kubectl --context $cloudTestContext -n longhorn-system get volumes.longhorn.io $state.data.volumeHandle -o 'custom-columns=VOLUME:.metadata.name,ENCRYPTED:.spec.encrypted,MODE:.spec.accessMode'
kubectl --context $cloudTestContext -n loomspan-management get pvc loomspan-data -o 'custom-columns=CLAIM:.metadata.name,UID:.metadata.uid,VOLUME:.spec.volumeName'
```

Initialize interactively once and observe that the terminal does not echo the saved passphrase. Write a unique marker through a scoped probe below, record UIDs/handle, then run the closed-stdin Reconcile and recheck the marker and identities. For Secret preservation, capture the encoded `CRYPTO_KEY_VALUE` with `kubectl --context $cloudTestContext -n loomspan-management get secret loomspan-volume-passphrase -o 'jsonpath={.data.CRYPTO_KEY_VALUE}'` into a variable before and after. Print the equality result only, then clear both variables. Use a separate test operator with denied access to one storage prerequisite to verify the failure path without removing that prerequisite. Record that no PVC, PV or volume was created or replaced.

### Shared trace visibility, rename and locking

Pick `$managementNode` and `$engineNode` from the actual schedulable node inventory, using their `kubernetes.io/hostname` labels. Use two different nodes for the locking check. Create test pods with the same image and workload identity as the deployable mounts:

```powershell
function New-TraceProbe($namespace, $claim, $node, $subdir) {
    $mount = @{ name = 'trace'; mountPath = '/var/lib/loomspan/engine-traces' }
    if ($subdir) { $mount.subPath = $subdir }
    $pod = @{
        apiVersion = 'v1'; kind = 'Pod'; metadata = @{ name = 'loomspan-trace-probe'; namespace = $namespace }
        spec = @{
            nodeSelector = @{ 'kubernetes.io/hostname' = $node }
            automountServiceAccountToken = $false; restartPolicy = 'Never'
            securityContext = @{ runAsNonRoot = $true; runAsUser = 10001; runAsGroup = 10001; seccompProfile = @{ type = 'RuntimeDefault' } }
            containers = @(@{
                name = 'probe'; image = $cloudImage; command = @('/bin/sleep','infinity'); volumeMounts = @($mount)
                securityContext = @{ allowPrivilegeEscalation = $false; readOnlyRootFilesystem = $true; capabilities = @{ drop = @('ALL') } }
            })
            volumes = @(@{ name = 'trace'; persistentVolumeClaim = @{ claimName = $claim } })
        }
    }
    $pod | ConvertTo-Json -Depth 15 | kubectl --context $cloudTestContext create -f -
}
New-TraceProbe 'loomspan-management' 'loomspan-data' $managementNode 'engine-traces'
New-TraceProbe 'loomspan-engine' 'loomspan-engine-traces' $engineNode ''
kubectl --context $cloudTestContext -n loomspan-management wait --for=condition=Ready --timeout=180s pod/loomspan-trace-probe
kubectl --context $cloudTestContext -n loomspan-engine wait --for=condition=Ready --timeout=180s pod/loomspan-trace-probe
kubectl --context $cloudTestContext -n loomspan-management get pod loomspan-trace-probe -o wide
kubectl --context $cloudTestContext -n loomspan-engine get pod loomspan-trace-probe -o wide
$marker = 'verification-' + [Guid]::NewGuid().ToString('n')
kubectl --context $cloudTestContext -n loomspan-management exec loomspan-trace-probe -- sh -ec 'cd /var/lib/loomspan/engine-traces; printf "%s" "$1" > "$1.tmp"; mv "$1.tmp" "$1"' sh $marker
kubectl --context $cloudTestContext -n loomspan-engine exec loomspan-trace-probe -- sh -ec 'cd /var/lib/loomspan/engine-traces; test "$(cat "$1")" = "$1"; test ! -e "$1.tmp"' sh $marker
kubectl --context $cloudTestContext -n loomspan-engine exec loomspan-trace-probe -- timeout 5 bash -c 'exec 3<>"/dev/tcp/$1/2049"' sh $state.data.shareHost
$sharePod = "share-manager-$($state.data.volumeHandle)"
$sharePodIP = kubectl --context $cloudTestContext -n longhorn-system get pod $sharePod -o 'jsonpath={.status.podIP}'
kubectl --context $cloudTestContext -n loomspan-engine exec loomspan-trace-probe -- timeout 5 bash -c 'exec 3<>"/dev/tcp/$1/2049"' sh $sharePodIP
```

Verify that both direct NFS connections fail, using the share manager Service IP and Pod IP. The mounted file must remain readable and writable through the scoped Kubernetes projection. For read-only configuration and writable data directories, use a management probe modeled on `backend.yaml` omitting its traffic selector and Secrets. Mount each declared subdirectory, use `findmnt -T` to inspect options, read the config path metadata, and create/read/remove a unique file in each writable directory. Confirm the engine probe has only its trace volume, with no operator recovery directory.

Use a separate terminal to hold the exclusive lock below. Pass the same `$marker` and context to both terminals.

```powershell
kubectl --context $cloudTestContext -n loomspan-management exec loomspan-trace-probe -- sh -ec 'cd /var/lib/loomspan/engine-traces; flock -x "$1.lock" sh -ec "echo held; while test ! -f \"\$1.release\"; do sleep 1; done" sh "$1"' sh $marker
```

After `held` appears, attempt the lock on the engine node. Expect exactly exit 91 on contention, then exit 0 after explicit release. An I/O failure or matching node names leaves the cross-node check unverified.

```powershell
kubectl --context $cloudTestContext -n loomspan-engine exec loomspan-trace-probe -- flock -E 91 -n "/var/lib/loomspan/engine-traces/$marker.lock" true
$LASTEXITCODE
kubectl --context $cloudTestContext -n loomspan-management exec loomspan-trace-probe -- touch "/var/lib/loomspan/engine-traces/$marker.release"
# Wait for the holding command to finish.
kubectl --context $cloudTestContext -n loomspan-engine exec loomspan-trace-probe -- flock -E 91 -n "/var/lib/loomspan/engine-traces/$marker.lock" true
$LASTEXITCODE
kubectl --context $cloudTestContext -n loomspan-management exec loomspan-trace-probe -- rm -- "/var/lib/loomspan/engine-traces/$marker" "/var/lib/loomspan/engine-traces/$marker.lock" "/var/lib/loomspan/engine-traces/$marker.release"
kubectl --context $cloudTestContext -n loomspan-management delete pod loomspan-trace-probe
kubectl --context $cloudTestContext -n loomspan-engine delete pod loomspan-trace-probe
```

### Kubernetes identity and backend readiness

```powershell
$goIdentity = 'system:serviceaccount:loomspan-management:loomspan-cloud'
kubectl --context $cloudTestContext auth can-i list pods --as $goIdentity -n loomspan-engine
kubectl --context $cloudTestContext auth can-i watch pods --as $goIdentity -n loomspan-engine
kubectl --context $cloudTestContext auth can-i delete pods --as $goIdentity -n loomspan-engine
kubectl --context $cloudTestContext auth can-i get secrets --as $goIdentity -n loomspan-engine
kubectl --context $cloudTestContext -n loomspan-management get pods -l 'app.kubernetes.io/name=loomspan-cloud' -o 'custom-columns=NAME:.metadata.name,UID:.metadata.uid,READY:.status.containerStatuses[0].ready,CONTAINER:.status.containerStatuses[0].containerID,RESTARTS:.status.containerStatuses[0].restartCount'
kubectl --context $cloudTestContext -n loomspan-management port-forward "pod/$goPod" 18080:8080
```

Record `$goPod` from the listing. Exercise malformed YAML and invalid/HTTP issuer values while the process starts, then atomically replace the config with an offline but valid HTTPS issuer. Also start a fresh Go process with the authorized Postgres fixture offline, record the original pod/container identities, run `curl -s -o NUL -w '%{http_code}' http://127.0.0.1:18080/readyz` on Windows (`/dev/null` on Linux), restore Postgres, and repeat until status switches from 503 to 200. Verify identity and restart count are unchanged. Observe the Go Service after readiness with `kubectl --context $cloudTestContext -n loomspan-management get endpointslice -l kubernetes.io/service-name=loomspan-cloud`. Check `curl -i "https://$cloudHostname/"` with normal certificate validation and confirm upstream routing to the Go Service from the fixture's Traefik access log. At this checkpoint the empty Cloud router returns 404. `/readyz` is observable through the port-forward and will never be routed through the public IngressRoute.

Write a unique pack marker through a scoped probe using `printf '%s'` to write a known value. Record the filename in `$packMarker` and the value in `$packMarkerValue`. Replace only `$goPod` in the designated test installation and wait for the new Go pod to become ready. Verify that the pod UID changed and the replacement pod reads the same bytes:

```powershell
kubectl --context $cloudTestContext -n loomspan-management exec "$newGoPod" -- sh -ec 'printf "%s" "$2" | cmp -s - "$1"' sh "/var/lib/loomspan/packs/$packMarker" $packMarkerValue
```

Repeat the HTTPS check and clean up the marker. If the engine TLS Secret blocks Go startup, record the missing mount evidence with the affected check and rerun after PR 2.1.3 issues it.

### Ingress response and body verification

Inspect the admitted route with `kubectl --context $cloudTestContext -n loomspan-management get ingressroute loomspan-cloud -o yaml`. For timing and body tests use a dedicated, access-controlled verification hostname and an authorized disposable responder Service on port 8080. Use the installed Invoke budget with the verification hostname and responder Service.

```powershell
$installedIngress = kubectl --context $cloudTestContext -n loomspan-management get ingressroute loomspan-cloud -o json | ConvertFrom-Json
$probeInvokeBudget = ($installedIngress.spec.routes | Where-Object priority -EQ 200).respondingTimeouts.readTimeout
$probeMCPBudget = ($installedIngress.spec.routes | Where-Object priority -EQ 250).respondingTimeouts.readTimeout
$probeRoute = (Get-Content -Raw ./deploy/k3s/manifests/ingress.yaml).
    Replace('__HOSTNAME__', $probeHostname).
    Replace('__INGRESS_TLS__', $probeIngressTlsSecret).
    Replace('__PUBLIC_BUDGET__', $probeInvokeBudget).
    Replace('__MCP_BUDGET__', $probeMCPBudget).
    Replace('loomspan-invoke-__PUBLIC_NANOS__', 'loomspan-http-probe').
    Replace('name: loomspan-cloud', 'name: loomspan-http-probe')
$probeRoute | kubectl --context $cloudTestContext apply -f -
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

```powershell
kubectl --context $cloudTestContext -n loomspan-management create configmap loomspan-http-probe --from-file="probe.py=$probeScript"
$responder = @{
    apiVersion = 'v1'; kind = 'Pod'
    metadata = @{ name = 'loomspan-http-probe'; namespace = 'loomspan-management'; labels = @{ app = 'loomspan-http-probe' } }
    spec = @{
        automountServiceAccountToken = $false
        containers = @(@{ name = 'probe'; image = $probeImage; command = @('python','/probe/probe.py')
            ports = @(@{ containerPort = 8080 }); volumeMounts = @(@{ name = 'probe'; mountPath = '/probe'; readOnly = $true }) })
        volumes = @(@{ name = 'probe'; configMap = @{ name = 'loomspan-http-probe' } })
    }
}
$responder | ConvertTo-Json -Depth 12 | kubectl --context $cloudTestContext create -f -
kubectl --context $cloudTestContext -n loomspan-management expose pod loomspan-http-probe --port=8080
kubectl --context $cloudTestContext -n loomspan-management wait --for=condition=Ready --timeout=120s pod/loomspan-http-probe
```

- For POST on the exact Publish and Invoke paths, accept `delay` seconds in the query, hold the response and return status 200 with the number of received body bytes. Read both Content-Length and HTTP/1.1 chunked bodies fully. Run Publish with delays 95 and 215 seconds. For a 60s maximum, run Invoke with delays 85 and 95 seconds. For other maximums, test just below and above the configured maximum plus 30s. Use an outer client timeout above each test duration and record the elapsed time, response or disconnect, and transport mode.
- For an ordinary stream, flush one chunk promptly and another after 215 seconds. Confirm separate received timestamps with `curl --no-buffer` and an outer timeout over 215s.
- Create files of exactly 20,971,520 and 20,971,521 bytes. Send each to the Invoke fixture with `curl --http1.1 --data-binary "@$bodyPath" "https://$probeHostname/api/cloud/v1/applications/u42-probe/invoke"`. Repeat with `-H 'Transfer-Encoding: chunked'`. Verify that the responder reports the exact count in all four cases. For a 60s maximum, repeat one full-size upload with `--limit-rate 300K --max-time 100`. Expect the complete byte count after roughly 68 seconds, within the 90s Invoke budget. The route overrides Traefik's default 60s request read timeout. PR 2.1.7 owns the real Go Invoke rejection above 20 MiB. PR 2.1.5 owns the exact 1,000,000 original ZIP-byte Stage boundary. PR 2.1.6 owns a real Publish completed after 90 seconds.

Remove the temporary route, responder and generated bodies by their exact names when done. Keep the responder off the production hostname.

```powershell
kubectl --context $cloudTestContext -n loomspan-management delete ingressroute loomspan-http-probe
kubectl --context $cloudTestContext -n loomspan-management delete service,configmap,pod loomspan-http-probe
```

### Local PostgreSQL integration

The Go test suite performs no PostgreSQL network calls by default. For an explicit disposable loopback server, set `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` (with the `loomspan_test_` prefix), and `LOOMSPAN_TEST_PGPASSWORD_FILE` (an absolute temporary test password file). Give the fixture role permission to create test databases. Then run:

```powershell
go test ./internal/cloudbackend -run '^TestPostgresMigrationIntegration$' -count=1 -v
```

The test creates and removes dedicated databases, holds the actual PostgreSQL advisory key, interrupts connection through a loopback gate, and checks both committed and failed Goose migrations.
