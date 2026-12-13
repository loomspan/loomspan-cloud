# Deployment and development documentation roadmap

Single-node K3s and encrypted Longhorn volume remounts passed on WSL2 on December 11, 2026. The Linux build and [Full Cloud startup](#full-cloud-startup-on-wsl2) passed through the Console sign-in page on December 13. Authenticated workflows, redeployment and native Ubuntu remain pending. Cross-node storage requires a separate multi-node environment.

## Goal and audience

A developer should be able to start with a fresh supported machine, run Full Cloud, change the code, and verify the change using only the documented instructions.

Treat developers as deployers when establishing their local environment. Separate deployment tasks (install and verify) from development tasks (build, change, test, and debug). Later, internal-network and cloud-provider operators will reuse the same shared installation procedures.

## Governing contracts

- [Deployment intent](../../../docs/product-intent.md#deployment-and-durable-state) retains K3s across environments, one HTTPS hostname, authenticated internal engine access, encrypted Longhorn storage, and hosted or operator-managed authentication/database options. Local deployment need not use the literal `localhost` hostname or be entirely self-hosted. Do not silently substitute a different storage architecture to make local setup pass.
- [Interface intent](../../../docs/product-intent.md#product-and-interface-boundaries) governs browser, REST, and MCP verification, including the V1 REST/MCP invocation and later browser playground distinction.
- [Verification ownership](../../../docs/development/verification-follow-up.md#application-and-companion-workflow) assigns local signed-token fixtures and MCP clients to this repository; live AI companion testing belongs to `loomspan-cloud-test-suite`.
- [Publication intent](../../../docs/product-intent.md#publication-and-execution) preserves Restart using the current ZIP and version. Publish an application before testing application Restart.

Use the current [cluster prerequisites](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) as the implementation baseline. This plan does not change those requirements.

## Documentation structure

```text
docs/
  README.md
  deployment/
    README.md
    local.md
    prerequisites.md       # Future shared requirements
    installation.md        # Future shared installation procedure
    authentication.md      # Future authentication setup
    verification.md        # Future installation verification
  development/
    README.md
    build-and-run.md        # Future contributor workflow
    testing.md             # Future test selection and execution
    debugging.md           # Future diagnostics and debugging
    standalone-console.md  # Future Console-only workflow
```

Create shared procedure pages when there is validated content to put in them. The deployment index reserves internal-network and cloud-provider paths without creating empty provider directories or implying support has been tested.

Keep `docs/runbook-k3s.md` and `docs/runbook-supabase.md` in place during this first milestone. Installer packaging explicitly includes those paths. Any later move must update links, bundle contents, and relevant packaging checks together.

## Local environment validation plan

### First host inventory (December 11, 2026)

Windows 11 Pro build 26300 has 32 GiB RAM and 33 GiB free on C:, which also backs Ubuntu's virtual disk. WSL 2.1.5.0 runs Ubuntu 20.04 LTS on kernel 5.15.146.1-microsoft-standard-WSL2 (x86_64). Ubuntu sees 16 logical CPUs, 15 GiB RAM and 4 GiB swap. Its 228 GiB of reported filesystem headroom exceeds the physical free space. These are observations of the candidate, not validated sizing.

Docker 29.10.1 responds in Ubuntu and Windows. Ubuntu has kubectl 1.36.1, cryptsetup and open-iscsi. K3s was absent from PATH and neither shell listed a Kubernetes context. Ubuntu runs WSL init as PID 1. The NFS client package is absent. The running kernel enables dm-crypt and NFSv4.1, disables CONFIG_ISCSI_TCP, and has no matching iscsi_tcp module file under its module directory. Recheck with `uname -r`, `zcat /proc/config.gz` and `find /lib/modules/$(uname -r) -iname '*iscsi*tcp*'` on the next candidate.

First resolve kernel iSCSI TCP support and host disk headroom. Then test encrypted RWO attachment and an RWX mount through the kubelet before installing the application. The [Longhorn 1.13 installation requirements](https://longhorn.io/docs/1.13.0/deploy/install/) specify the iSCSI prerequisite for the default V1 data engine. Cluster components, hosted services, ingress trust, workload image access and persistence still require verification.

Start with Windows/WSL2. Record commands and observations as working evidence; do not present experimental commands as supported setup instructions. Validate infrastructure before spending time on application setup.

### Stock WSL kernel verification (December 11, 2026)

Passed on this host. After `wsl.exe --update` and `wsl.exe --shutdown`, WSL reported version 3.0.5.0 and Ubuntu booted `6.18.58.1-microsoft-standard-WSL2` on x86_64. The running kernel reported `CONFIG_ISCSI_TCP=m`. Inside Ubuntu, `modinfo -F filename iscsi_tcp` resolved the installed module and `modprobe iscsi_tcp` succeeded as root. Both `/sys/module/iscsi_tcp` and `/sys/class/iscsi_transport/tcp` existed afterward. This verifies the stock kernel prerequisite. Encrypted Longhorn RWO attachment and RWX mounts still require cluster testing.


### Single-node K3s storage rehearsal (December 11, 2026)

The Windows drive backing Ubuntu had 31.8 GiB free at setup. Ubuntu reported 228 GiB free inside its virtual disk. For this rehearsal, use two disposable 1 GiB claims with one Longhorn replica each. The Full Cloud installer defaults to two 10 GiB claims. Capacity for a full installation, replication, and the build/redeploy cycle still needs measurement.

Installed Ubuntu's `nfs-common`, enabled systemd in `/etc/wsl.conf`, restarted Ubuntu, and verified `iscsid` active and `mount.nfs4` available. Installed stable K3s v1.37.3+k3s1 and Longhorn v1.13.0. On this host the kubelet initially exited with `wrong number of fields (expected 6, got 7)`. The Docker Desktop 9p mount at `/Docker/host` produced the seven-field record. A systemd drop-in at `/etc/systemd/system/k3s.service.d/loomspan-wsl-mount.conf` starts K3s in a separate mount namespace, unmounts that path inside it, then enables shared mount propagation there. The node became Ready and the original mount remained visible in Ubuntu. Revalidate this workaround after K3s upgrades because the drop-in sets the service command. The bundled Traefik image on this candidate is 3.7.19; Full Cloud ingress validation requires 3.8 or newer.

**Storage result.** In namespace `loomspan-storage-probe`, claims `rwo` and `rwx` bound through the Longhorn CSI driver. Both Longhorn volumes reported encryption enabled and healthy. A writer pod wrote and renamed a file on each mount. After deleting the writer and observing both volumes reach `detached`, a new reader pod read back both files and exited successfully. Its mount table showed ext4 on a device-mapper device for RWO and NFSv4.1 over TCP via the share's IPv4 ClusterIP for RWX. Windows reported 28.6 GiB free during the remount test. The completed reader and claims are available for inspection with `sudo k3s kubectl -n loomspan-storage-probe get pods,pvc` inside Ubuntu. This run covers pod replacement on one node. Cross-node locking still needs a second node.

### WSL shutdown and storage recovery (December 11, 2026)

On the first cold start, K3s and Longhorn recovered and the original RWO file matched. The RWX file still existed on the encrypted export, but the pod saw an empty directory on Ubuntu's root ext4 filesystem. The host had mounted NFS under the kubelet directory in a different mount namespace.

The corrected setup uses `loomspan-kubelet-mount.service` to bind-mount `/var/lib/kubelet` onto itself if needed and mark it recursively shared before K3s starts. The K3s drop-in preserves that shared group with `unshare --mount --propagation unchanged`. It makes the Docker host mount private before unmounting it in the K3s namespace.

After a second `wsl.exe --shutdown` and Ubuntu relaunch, the kernel boot ID changed, K3s started automatically, the node became Ready, and the Longhorn manager and CSI daemon sets recovered. Both claim UIDs and PVs matched their pre-shutdown identities. Fresh pod `cold-readback-k6bsc` mounted both volumes read-only and matched the original `storage-ok` line byte for byte in each `result` file. Its mount table confirmed ext4 on the encrypted device mapper for RWO and NFSv4.1 over TCP for RWX. Inspect the saved evidence in Ubuntu with `sudo k3s kubectl -n loomspan-storage-probe logs cold-readback-k6bsc`.

### Traefik upgrade and preinstall checks (December 11, 2026)

Upgraded the single-node cluster from 3.7.19 to [Traefik 3.8.2](https://github.com/traefik/traefik/releases/tag/v3.8.2) with a [K3s HelmChartConfig](https://docs.k3s.io/helm#customizing-packaged-components-with-helmchartconfig). The separate manifest at `/var/lib/rancher/k3s/server/manifests/loomspan-traefik-version.yaml` targets `kube-system/traefik` and overrides `image.repository` with `library/traefik` and `image.tag` with `3.8.2`. The rollout completed and the running binary reported 3.8.2. Reassess the pin when upgrading K3s.

The source-built installer's read-only check verified the Traefik deployment, route timeout CRD, Longhorn driver, volume API and manager. The Certificate API was missing and the example issuer could not be verified. A temporary HTTPS IngressRoute with read and write timeouts served the expected response from Ubuntu through both the ClusterIP and advertised LoadBalancer IP. This used a test Host override and skipped certificate verification. Windows could not connect to the advertised IP on 443 or to loopback on 443 or the HTTPS NodePort. A trusted development hostname accessible from both hosts remains open.

Two pods on the same node mounted the existing encrypted RWX claim. The second saw a file renamed by the first, received contention on a nonblocking exclusive lock while the first held it, and acquired the same lock after release. Temporary route, service, pods and markers were removed. Windows had 27.7 GiB free. Outstanding preinstall work includes host ingress and TLS, cert-manager issuance, NetworkPolicy enforcement, Supabase and database connectivity and installation inputs, chosen workload image availability from K3s, and disk sizing for the intended volumes.

### Windows and Ubuntu HTTPS rehearsal

The local development origin is `https://cloud.loomspan.localhost`. On this mirrored-network WSL host, `loomspan-dev-https.socket` listens on IPv4 and IPv6 loopback port 443. Its paired systemd service forwards TCP to the Traefik Service at `10.43.132.61:443`. Recheck that destination if the Service is recreated. Windows resolves the hostname to loopback. The socket's startup command maintains the Ubuntu hosts entry pointing the hostname to `::1`.

The exact test path is `/__loomspan/ingress-check`, served by an IngressRoute in `loomspan-ingress-probe`. Its TLS Secret contains a self-signed server certificate for this hostname. Only the public certificate is distributed for trust. Renew the certificate and replace its trust entries before June 10, 2027 at 04:33 UTC. The local origin is intended for clients running on this development machine.

Ubuntu curl verified HTTPS through its system trust store. Windows curl verified HTTPS with the public certificate supplied explicitly. Both returned HTTP 200 and `loomspan-local-https-ok` through normal hostname resolution. Repeat the default-trust test with `curl.exe --fail https://cloud.loomspan.localhost/__loomspan/ingress-check` on Windows and `curl --fail https://cloud.loomspan.localhost/__loomspan/ingress-check` in Ubuntu.

### Hosted Supabase checkpoint (December 13, 2026)

The WSL2 rehearsal uses a dedicated Free plan project in `us-west-1` for Supabase Auth and PostgreSQL. Follow the [local companion prompt](../../../docs/deployment/local.md#ask-your-companion-to-prepare-the-cluster) and [Supabase runbook](../../../docs/runbook-supabase.md) for repeatable steps.

| Area | Evidence |
| --- | --- |
| Administration | Supabase MCP listed the organization and projects and provisioned the development project. Project-scoped OAuth sign-in succeeded, but the active chat retained account tools only. The dashboard and SQL Editor were used for Auth and SQL. Project-scoped database tool use remains unverified. |
| Email | Saved six-digit OTP settings and both templates. Brevo rejected the first attempt with SMTP 525. After the operator authorized the matching sending IP, a confirmation message with six digits reached the inbox. No code was redeemed. |
| Companion OAuth | Verified the local HTTPS origin, consent URL, dynamic registration setting, discovery endpoints, S256 and an ES256 public key. The enabled hook returned the local MCP audience for a synthetic client and preserved the browser audience. The anonymous lookup returned HTTP 200 and an empty list for an invalid handle. Both private Auth schemas were excluded. |
| Hosted database | Turning off automatic table exposure left residual grants. After revocation, disposable table operations were denied for anonymous and simulated browser and companion roles. A separate sequence check found remaining UPDATE grants. After removal, neither client role could read, use or update a new sequence. All probes rolled back. |
| Local PostgreSQL 17 | Migration 16 enabled RLS across 13 application tables in a disposable fixture. A non-superuser backend owner created and read an application. An ordinary client with explicit data grants could see or change no rows and could not insert. The hosted application tables have not yet been created. |

**K3s PostgreSQL connectivity (December 13, 2026)** — A disposable PostgreSQL 17 client pod in the default namespace could resolve the direct host but had no IPv6 route. The IPv4 session pooler on port 5432 worked with `sslmode=verify-full` and the database CA from **Database → Settings → SSL configuration**. The image's system roots alone failed verification, and a mismatched hostname was rejected. A temporary restricted login completed a read-only query over TLS 1.3 against PostgreSQL 17.12 and confirmed the Loomspan consent function was present. The login and pod were removed.

**Installation inputs verified on December 13, 2026** — A disposable management pod used the backend service account, mounted Secret and permanent login through the session pooler with TLS hostname verification. The role created and accessed an RLS-enabled table as owner. Neither client role had table or sequence privileges. The transaction rolled back. No egress policy selected the backend. The installer check and separate read-only initialization checks passed after removing the untracked engine egress policy from the rehearsal. A fresh claim without a replica override confirmed Longhorn's one-replica default.

**Build baseline** — Windows-hosted builds and Docker Desktop produced both Linux amd64 images. Temporary K3s pods with pulls disabled verified the embedded backend binary and engine JAR against the build hashes. The Linux rehearsal below supersedes this path for local development.

**Before closing the rehearsal** — rotate the temporary SMTP key and retest delivery. Keep the detailed OAuth, token and access tests as release evidence. Routine project setup follows the [first-install checks](../../../docs/runbook-supabase.md#first-install-checks).

**After startup** — verify new and returning browser sign-in, named companion consent, callback, token exchange and refresh. Check REST and MCP token separation and verify direct Data API denial with both live identities against a disposable application.

### Linux source build rehearsal

On December 13, 2026 the [Linux source workflow](../../../docs/development/linux-build.md) passed on Ubuntu 20.04 under WSL2 amd64. An independent Linux filesystem checkout included the pending Cloud changes. The build used the local Framework repository at its locked commit. Git 2.25 ignored the fixture repository mapping. A newer Git resolved it. The HTTP deadline test now checks deadline expiry regardless of which timer fires first and passed 100 repeated runs.

The browser suite (691 tests), Go suite, JSLT tests and engine suite (78 tests) passed. Standalone BuildKit packaged both images. K3s ran both by digest with pulls disabled and the binary and JAR checksums matched the Linux build outputs. The temporary pods were removed. The Linux installer used the K3s kubectl and verified seven prerequisites. This did not exercise application startup.

### Full Cloud startup on WSL2

On December 13, 2026 the [Linux initialization and startup checks](../../../docs/deployment/local.md#initialize-from-a-linux-source-build) passed on the same single node with hosted Supabase. Both deployment digests matched the Linux build. With about 19 GiB free on the Windows backing drive we chose two encrypted, single-replica 5 GiB volumes. Both bootstrap jobs and the first scheduled retention run completed. All five certificates were Ready. The backend connected to the engine and the running pods had zero restarts.

All 16 migrations applied. The backend owned all 13 application tables with RLS enabled. Neither anonymous nor authenticated clients had direct table or sequence privileges. Keep this audit as validation evidence. Routine setup uses the first-install checks above.

Ubuntu and Windows trusted the HTTPS route. Chrome displayed the sign-in form. MCP discovery identified the expected resource and issuer. Unauthenticated REST and MCP calls returned HTTP 401.

Next, complete the live authentication checks, publish and invoke an application, then exercise the development loop. Repeat the shared workflow on native Ubuntu independently. Keep PowerShell limited to Windows host integration.

### 1. Record the candidate and dependencies

- Record Windows, WSL, Linux distribution/kernel, architecture, and tool versions; available CPU, memory, and disk; filesystem placement; and the chosen cluster topology.
- Identify the exact K3s, ingress, storage, and cert-manager versions and settings being tested. Determine required Linux services, packages, kernel capabilities, and resource allocation.
- Record the authentication/database arrangement and all hosted dependencies. Use the [hosted Supabase checkpoint](#hosted-supabase-checkpoint-december-13-2026) for the first rehearsal. Record email delivery, endpoint access, and any costs or account provisioning needed.
- Define the local HTTPS hostname, Windows/Linux resolution, certificate issuance and trust, ingress reachability, and registry access from the actual cluster nodes.

Exit evidence: a reproducible candidate configuration with explicit dependencies and unresolved choices. Surface any consequential choice that the contracts do not determine before treating it as settled.

### 2. Prove infrastructure viability

- Install and start K3s with the required ingress and NetworkPolicy behavior. Verify Windows browser access as well as Linux command-line access.
- Verify cert-manager issuance and trust for the required DNS/URI SANs and client/server usages.
- Prove Longhorn CSI provisioning, encrypted RWO and RWX mounts, NFS connectivity, required kernel facilities, and successful volume reattachment after workload restarts.
- Exercise the existing shared storage visibility, atomic rename, and locking probes. Cross-node locking requires two distinct eligible nodes; a single-node result cannot establish it. Record the topology needed for that check and any pending acceptance separately.
- Record measured resource consumption and failures. Do not infer native Linux support solely from a WSL2 pass.

Exit evidence: results for each prerequisite, with blockers and reproducible fixes. If WSL2 cannot meet the required infrastructure reliably, evaluate a Linux VM on the development machine. A relaxed product requirement needs an explicit contract decision, not an undocumented workaround.

### 3. Install and exercise Full Cloud

- Build or select a pinned candidate and deploy it using the existing installer and runbooks. Record source revision, images, configuration shape, and commands without credentials.
- Verify readiness, backend-to-engine discovery and authenticated connectivity, persistent mounts, and ingress behavior.
- Sign in, create an application, stage and validate a pack, publish it, invoke it, and inspect diagnostics. Check the browser, REST, and MCP paths under the interface contract; cite explicit release deferrals where applicable.
- Use local MCP clients and fixtures for repository-owned checks. Track live AI companion acceptance separately with its owning test-suite repository.

Exit evidence: a small repeatable smoke procedure with expected results and an interface coverage record. Every unchecked item remains explicitly pending.

### 4. Prove persistence and the development loop

- Make a source change, build updated images, deploy them, and verify the changed behavior. Record iteration time and any manual steps.
- Exercise application Restart after first publication, workload replacement, and WSL/host restart. Confirm stored configuration, publications, traces, and histories remain usable as required.
- Verify logs and practical debugging access. Distinguish tested workflows from proposed hot reload or debugger features.
- Document a scoped reset of disposable development data and a clean reinstall. Specify what is preserved and what is deleted.
- Repeat setup from a fresh disposable environment using the recorded steps.

Exit evidence: reproducible first setup, edit/build/redeploy, restart, and reset procedures, with measured resource guidance.

### Evidence and decision record

For each check, record the date, exact candidate versions/topology, commands, expected and observed result, pass/fail/pending status, and evidence location. Exclude secrets and credential-bearing dumps; follow the existing storage evidence guidance.

Conclude with a WSL2 recommendation, blockers or limitations, and the next environment to evaluate if needed. Keep daily single-machine smoke verification distinct from full multi-node deployment acceptance. A deferred check is not a pass; qualify the recommendation accordingly.

## Implementation sequence after validation

1. **Define and validate the local environment.** Start with Windows/WSL2. Establish resource requirements, cluster setup, storage, local hostname/TLS, and the authentication/database arrangement. Explicitly identify hosted dependencies. Complete the validation plan above before writing executable setup instructions.
2. **Write the complete first-run path.** Cover a fresh machine through installation, sign-in, application publication, invocation, and diagnostics, including browser, REST, and MCP verification under the governing contracts.
3. **Document the development loop.** Build from source, make a change, redeploy it, run relevant tests, inspect failures, and reset disposable development data.
4. **Extract shared deployment procedures.** Adapt the existing K3s and Supabase runbooks into shared pages while preserving working links and installer-bundle references. Keep one authoritative procedure for each shared task.
5. **Add other deployment environments later.** Internal-network and cloud-provider guides supply infrastructure-specific preparation and reuse shared installation and verification. Add Amazon, Google, Azure, Oracle, or other provider instructions only when their procedures can be validated.

## Local guide shape

Expand [deployment/local.md](../../../docs/deployment/local.md) using this agreed structure:

1. **Prepare your host:** Windows/WSL2 or native Linux, with support claims tied to actual validation; substitute the validated VM path if necessary.
2. **Prepare the Linux environment:** shared prerequisites.
3. **Install and verify Full Cloud:** shared procedure.
4. **Host-specific troubleshooting:** only where needed.

Use one guide with host-specific entry paths rather than duplicate complete installation guides. Validate native Linux independently before describing its entry path as tested.

## Completion criteria for the first documentation milestone

- A fresh supported development machine can reach a working Full Cloud installation using the guide.
- A developer can change, rebuild, redeploy, test, and diagnose that installation using documented steps.
- Dependencies, tested versions, resource requirements, persistence, and reset behavior are explicit.
- Verification covers browser, REST, and MCP with contract-governed deferrals and outstanding deployment acceptance clearly identified.
- Existing runbook links and installer packaging remain valid; planned internal-network and provider coverage is clearly distinguished from available guidance.
