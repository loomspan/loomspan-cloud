# Run Full Cloud on a development machine

Use Ubuntu for development, builds, testing and installation, either natively or under WSL2. Run the installer, kubectl, certificate setup and cluster checks in Bash. Reserve PowerShell for Windows host integration such as certificate trust.

One WSL2 amd64 build reached the trusted sign-in page, MCP discovery and unauthenticated REST and MCP rejection **before mandatory network protection**. A fresh protected installation, authenticated workflows, redeployment and native Ubuntu remain unverified. See [release requirements](../development/verification-follow-up.md).

## 1. Prepare your host

- **Native Ubuntu** — Open a Bash shell on the development machine and change to the checkout root. Check available resources with `nproc`, `free -h`, and `df -h /`.
- **Windows with WSL2** — Use `wsl.exe --list --verbose` in Windows to identify the Ubuntu distribution. Check free space on its Windows backing drive, then open that distribution and change to the checkout root in Bash.

Confirm the distribution, node and context with the operator. Inventory existing services and CPU, memory and disk before changes. Coordinate host or K3s restarts and WSL shutdown first. Use only designated disposable probe resources. Keep passphrases, Secret values, codes and tokens out of command arguments, chat, logs and reports. Apply [Longhorn audit precautions](../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) before provisioning. Even a share-manager Pod spec can contain the passphrase.

## 2. Prepare the Linux environment

Verify systemd, active `iscsid`, kernel iSCSI TCP transport, dm-crypt, cryptsetup and NFSv4.1 (`nfs-common`, `mount.nfs4`). Installed iSCSI tools alone are insufficient. Check the running kernel configuration for `CONFIG_ISCSI_TCP`. For a module, check `modinfo iscsi_tcp`, load with `sudo modprobe iscsi_tcp` and verify `/sys/class/iscsi_transport/tcp`. On one WSL2 host the old kernel lacked support. An approved WSL update and full shutdown brought in a stock kernel with the module.

Start with a dedicated single-node K3s development cluster. Check `sudo k3s kubectl get nodes`. Confirm NetworkPolicy enforcement and Traefik route timeout support. The certificate script expects the local K3s kubeconfig, a node named after the host or `loomspan-wsl`, OpenSSL and Ubuntu's `ca-certificates` package. Initial setup needs access to GitHub and the image registry. Verify the storage, networking and ingress requirements in the [K3s runbook](../runbook-k3s.md).

### Set up local certificates

Run the [shared Bash script](../../platform/scripts/local-certificates.sh) from the checkout root in Ubuntu.

```bash
sudo bash platform/scripts/local-certificates.sh
```

The script installs cert-manager v1.21.3 if absent, waits for its controllers, and configures the internal CA and `loomspan-local` ClusterIssuer. It creates or reuses a separate server certificate for `cloud.loomspan.localhost` and installs the public certificate in Ubuntu's trust store. The internal CA stays in K3s. Rerunning the command reuses a valid certificate. Replace it before the printed expiration date and refresh the ingress Secret and client trust when it changes.

Verify issuance from `loomspan-local` and test a known Traefik HTTPS route with normal hostname and trust checks from Ubuntu. The script does not provision a route. Keep any temporary route and Secret separate from installer resources.

### Trust HTTPS on Windows (WSL2 only)

Skip this step on native Linux or if all clients run in Ubuntu. For a Windows browser or IDE, first try the same known HTTPS route with `curl.exe` from WSL. If Windows already trusts it, continue to storage. For a certificate trust error, locate the public server certificate and print its thumbprint in Ubuntu.

```bash
cert=/usr/local/share/ca-certificates/loomspan-dev-https.crt
openssl x509 -in "$cert" -noout -subject -enddate -fingerprint -sha1
wslpath -w "$cert"
```

Open the printed path in Windows File Explorer. Confirm the certificate is for `cloud.loomspan.localhost` and compare its thumbprint under **Details** with the Ubuntu output. Choose **Install Certificate → Current User → Place all certificates in the following store → Trusted Root Certification Authorities** and confirm only the matching certificate. Keep the private key in Ubuntu. Retry the HTTPS request without disabling verification.

If you already have a trusted local copy of the [optional Windows helper](../../platform/scripts/trust-wsl-https.ps1), you can use it instead. Pass `-Distribution` with the actual distribution name and use `-WhatIf` to preview. Windows may block scripts on WSL network paths. The certificate wizard needs no script execution or separate Windows checkout.

### Configure single-node storage

On a dedicated development node, set Longhorn's default replica count to one before provisioning volumes. This provides no redundant copy. Loomspan creates its own encrypted storage classes that inherit this setting. The class named `longhorn` can specify its own replica count, so inspecting that class alone can be misleading. Verify a fresh claim using a class without a replica override and check the resulting Longhorn volume's `spec.numberOfReplicas`. Existing volumes keep their replica counts.

Check Longhorn and CSI readiness. Without current evidence on an unchanged cluster, verify encrypted RWO and RWX provisioning and pod write/read using small disposable claims in a dedicated test namespace.

### Hosted dependencies

Reuse a dedicated development project. Before creating one confirm the organization, region and cost. Review public client registration risks before enabling it. Confirm the test mailbox before verifying six-digit delivery. Use [Supabase setup](../runbook-supabase.md) with Site URL `https://cloud.loomspan.localhost`, consent path `/oauth/consent` and audience `https://cloud.loomspan.localhost/mcp`. Defer the mounted Secret check until after node verification.

#### Verify Supabase MCP

For a new project, choose an available [Supabase region](https://supabase.com/docs/guides/platform/regions) close to the development machine to reduce latency between the local K3s cluster and PostgreSQL. Confirm the region before provisioning. Changing it later requires a new project.

If you already have a dedicated project, skip to project-scoped access below. For provisioning, connect your companion to `https://mcp.supabase.com/mcp?features=account` and authorize the intended organization in the browser. In Codex, run these commands on the host running the companion. Skip `add` if the server is already registered. Skip `login` if registration completed sign-in.

```sh
codex mcp add supabase --url 'https://mcp.supabase.com/mcp?features=account'
codex mcp login supabase
codex mcp list
```

Expect `enabled` and `OAuth`. In the current chat, ask the companion to call `list_organizations` and `list_projects` through Supabase MCP. Check that the intended organization appears and that no dedicated project already exists. A successful browser sign-in alone does not verify access from the chat.

For an existing project or after creation, use the [Supabase MCP configuration panel](https://supabase.com/docs/guides/getting-started/mcp) to replace the account connection with a project-scoped URL. Select database, development and debugging tools. Sign in again if prompted and check that `get_project_url` matches the intended project before running SQL. Account tools are unavailable in project-scoped mode.

If the chat still lists only account tools, check the configured URL with `codex mcp get supabase` and retry in a fresh session. Alternatively, match the project reference in the dashboard URL and use its SQL Editor. Record which path you verified. The [Supabase runbook](../runbook-supabase.md#verify-auth-before-installing-full-cloud) covers checks you can run before the Console is available.

## 3. Install and verify Full Cloud

1. For source, [build, test and import both images](../development/linux-build.md) first. For a verified bundle use its installer and image defaults. Confirm `sudo k3s kubectl config current-context` and verify the selected node. Use `sudo k3s kubectl` for local cluster commands. The [source wrapper](../../platform/scripts/local-installer.sh) pins the K3s kubeconfig and kubectl. From the checkout root substitute `sudo bash platform/scripts/local-installer.sh` for `./loomspan-installer` in installer commands. Keep the guard command in its own bundle directory.
2. Set `context` to the verified local context and follow [mandatory protection](../runbook-k3s.md#mandatory-engine-network-protection) on the quarantined node, including the trusted matching architecture guard bundle, reviewed root-only profile, K3s restart and generated runtime check. Use the trusted backend digest for `ProbeImage` and verify availability on the node. Keep engine callbacks to the local-only origin blocked. Independent public HTTPS connectivity remains mandatory.
3. Follow [preparation and promotion](../runbook-k3s.md#2-prepare-the-namespaces-and-inputs) with issuer `loomspan-local`. After every installer subcommand except `prepare`, pass `--network-profile /etc/loomspan/network.json` explicitly through sudo. For example, after Prepare run `sudo bash platform/scripts/local-installer.sh check --network-profile /etc/loomspan/network.json --context default --cluster-issuer loomspan-local` if the context is `default`. Resolve failures, run `verify-nodes`, recheck UIDs and apply the printed label before scheduling.
4. Keep the installation YAML outside the checkout in a private directory such as `/etc/loomspan-dev` (0700). Back up the volume passphrase independently outside K3s.
5. Supply two Secrets in `loomspan-management`. Create `loomspan-ingress-tls` from Ubuntu's `/etc/loomspan-dev-https/tls.crt` and `tls.key`. Prepare `loomspan-postgres` with the [backend password and database CA](../runbook-supabase.md#4-prepare-the-database-connection-for-k3s). Include `--postgres-ca-key ca.crt` when using that CA key.
6. Complete the [first-install checks](../runbook-supabase.md#first-install-checks) before initialization. Leave the engine egress policy, internal certificates, application keys and encrypted volumes to the installer. It tracks their creation and can reject even an identical resource created ahead of time. If it reports an untracked resource, establish its origin before cleanup. Preserve resources from earlier installations.
7. Remove disposable probes. Report passed, failed and pending checks, evidence and residual resources. Stop before initialization for operator review of target, inputs, disk and both volume sizes. Initialization creates persistent storage and triggers database migrations. Preserve existing installations and stop on uncertainty or failed prerequisites. For a verified bundle, use its [initialization command](../runbook-k3s.md#3-initialize-update-and-recover) and the same startup checks.

### Initialize from a Linux source build

Each volume defaults to `10Gi`. Check free space again **after** building the images. On WSL2 the Linux filesystem can report more space than the Windows drive can supply. With about 19 GiB free on that drive we used `5Gi` each for shared data and history to leave room for builds and logs. Adjust these examples for your workload.

Run from the checkout root after [node promotion and input checks](#3-install-and-verify-full-cloud). Use only the digest file from the successful build. This example assumes context `default` and a database CA stored under `ca.crt`.

```bash
(
  set -eu
  source "$HOME/.config/loomspan/linux-images.env"
  sudo k3s crictl inspecti "$backend_image" >/dev/null
  sudo k3s crictl inspecti "$engine_image" >/dev/null
  sudo bash platform/scripts/local-installer.sh initialize --network-profile /etc/loomspan/network.json --context default \
    --cluster-issuer loomspan-local --hostname cloud.loomspan.localhost \
    --initial-config /etc/loomspan-dev/cloud.yaml \
    --ingress-tls-secret loomspan-ingress-tls \
    --postgres-secret loomspan-postgres --postgres-ca-key ca.crt \
    --capacity 5Gi --history-capacity 5Gi --rollout-timeout 8m \
    --backend-image "$backend_image" --engine-image "$engine_image"
)
```

Enter the saved volume passphrase at the hidden prompt. Keep it, the original YAML and the image references outside the checkout. The YAML seeds durable settings once. For interrupted bootstrap, retry Initialize with identical inputs. Use Reconcile after bootstrap completes. Follow [maintenance](../runbook-k3s.md#network-maintenance) for changes and [recovery](../runbook-k3s.md#3-initialize-update-and-recover) for a replacement cluster. Source Initialize, Reconcile and Recover all require both intended digest flags shown above. Supply the database CA key on Initialize and Recover when applicable.

### Verify startup

The installer prints the Console URL when both deployments are ready. Before any live authentication, run the infrastructure portion of the [first-start checks](../runbook-k3s.md#4-verify-the-first-start) with `sudo k3s kubectl` and your local context. Compare both deployment digests with the intended references and check for restarts.

```bash
for ns in loomspan-management loomspan-engine; do
  sudo k3s kubectl -n "$ns" get pods,jobs,pvc,certificate
  sudo k3s kubectl -n "$ns" get deployments -o 'custom-columns=NAME:.metadata.name,IMAGE:.spec.template.spec.containers[*].image'
done
sudo k3s kubectl -n longhorn-system get volumes.longhorn.io \
  -o 'custom-columns=VOLUME:.metadata.name,ENCRYPTED:.spec.encrypted,STATE:.status.state,HEALTH:.status.robustness'
sudo k3s kubectl -n loomspan-management get cronjob loomspan-retention \
  -o 'custom-columns=SCHEDULE:.spec.schedule,LAST_SUCCESS:.status.lastSuccessfulTime'
```

Match the claim volume names to healthy, attached, encrypted Longhorn volumes. Expect both bootstrap jobs to complete, certificates to be Ready and the backend, storage keepalive and engine pods to be running. Check backend logs for migration errors and confirm `Engine Console connected`. Zero publications is normal. The retention job runs every five minutes. If the last success is empty, recheck after the first scheduled run.

```bash
url=https://cloud.loomspan.localhost
curl -fsS -o /dev/null -w '%{http_code}\n' "$url/"
curl -fsS "$url/.well-known/oauth-protected-resource/mcp"
curl -sS -o /dev/null -w '%{http_code}\n' "$url/api/cloud/v1/applications"
curl -sS -o /dev/null -w '%{http_code}\n' -H 'Content-Type: application/json' -d '{}' "$url/mcp"
```

Expect HTTP 200 for the Console, discovery JSON naming `$url/mcp` and your Supabase Auth issuer, then HTTP 401 for both unauthenticated requests. With Windows clients, repeat the first request using `curl.exe` from WSL. Open the [Console](https://cloud.loomspan.localhost/) in your browser and confirm the sign-in form appears without a certificate warning. Report results and stop before code requests, sign-in or consent unless authorized for [live authentication checks](../runbook-supabase.md#verify-after-cloud-starts).

## 4. Host-specific troubleshooting

If HTTPS fails from Windows, compare the route from Ubuntu with the same URL in Windows curl. A connection failure calls for checking the WSL listener and Traefik destination. A trust error calls for checking the selected distribution and the certificate served by Traefik.

On one mirrored-network WSL2 host the advertised load balancer IP failed from Windows. A systemd socket on IPv4 and IPv6 loopback port 443 forwarded TCP to the Traefik Service IP on 443. Recheck the destination after Service recreation and loopback resolution from both hosts. Explicit certificate trust does not prove default trust. When bundled Traefik was too old, a K3s HelmChartConfig on `kube-system/traefik` overriding the image repository and tag to `library/traefik` and `3.8.2` worked on that host. Verify the running version and revisit any pin after upgrades.

### Kubelet startup and empty RWX mounts after WSL shutdown

Apply these host-specific remedies only after reproducing the corresponding fault.

- For `wrong number of fields (expected 6, got 7)`, inspect mount records. Docker Desktop's 9p mount at `/Docker/host` produced a seven-field record on one machine. A K3s systemd override isolated that mount in the service namespace. Recheck the service command after upgrades.
- If a pod sees an empty directory, stop writes and inspect its mount table before assuming data loss. After a cold start the encrypted export and host NFS mount were healthy while the pod saw root ext4. Compare host and K3s mount namespaces and propagation. Hiding the 9p mount alone did not preserve sharing.
- The working setup used a systemd unit **before K3s** to bind `/var/lib/kubelet` onto itself if needed and make it recursively shared. The K3s service entered its own namespace with `unshare --mount --propagation unchanged`, made `/Docker/host` private there before unmounting it locally and left the host mount intact.

For an authorized recovery test record claim UIDs, PVs, boot ID and known bytes on disposable encrypted volumes. After WSL shutdown and relaunch require a changed boot ID, Ready node, recovered Longhorn manager and CSI, and unchanged claim and PV identities. Compare bytes from a fresh read-only pod. Confirm actual mapper-backed ext4 for RWO and TCP NFSv4.1 via the IPv4 share Service for RWX. This passed on one host. Same-node rename visibility and exclusive lock contention and acquisition after release still leave [cross-node proof](../../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking) open.
