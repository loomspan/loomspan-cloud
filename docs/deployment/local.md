# Run Full Cloud on a development machine

Use Ubuntu for development, builds, testing and installation, either natively or under WSL2. Run the installer, kubectl, certificate setup and cluster checks in Bash. Reserve PowerShell for Windows host integration such as certificate trust. For a source installation, [build the images and installer in Linux](../development/linux-build.md).

On one Ubuntu/WSL2 machine we built both images, initialized Full Cloud on single-node K3s and reached the sign-in page over trusted HTTPS. A separate [storage rehearsal](../../ai/thoughts/future/documentation-roadmap.md#single-node-k3s-storage-rehearsal-december-11-2026) verified encrypted volume recovery after WSL shutdown. Native Ubuntu, authenticated workflows and redeployment still need independent testing.

## Ask your companion to prepare the cluster

Open the Loomspan Cloud checkout with your companion and paste the prompt below. Review the readiness report before using the [installation prompt](#ask-your-companion-to-install-full-cloud).

For hosted Supabase setup, prefer [Supabase MCP](https://supabase.com/docs/guides/getting-started/mcp). It lets your companion administer the development project. Full Cloud runs independently of this connection and exposes its own MCP endpoint at `https://cloud.loomspan.localhost/mcp`.

Already have an SMTP provider? Keep it. If you need one, the [optional Brevo setup and companion prompt](../runbook-supabase.md#optional-set-up-brevo) walk you through account creation and sign-in email delivery.

```text
Help me prepare and verify a single-node K3s development cluster on Ubuntu. Detect native Linux or WSL2. Run all shared setup and cluster verification in Linux Bash. Use PowerShell only for Windows host tasks on WSL2. Use docs/runbook-k3s.md, docs/runbook-supabase.md, and platform/deploy/k3s/README.md from this checkout for current requirements. The WSL2 observations in ai/thoughts/future/documentation-roadmap.md are troubleshooting evidence from one machine.

1. Identify the target Ubuntu distribution and local Kubernetes context. Inventory what already works and reuse it. Check available CPU, memory, and physical space for images and volumes. On WSL2 also check the Windows drive backing the virtual disk. Coordinate any host restart or WSL shutdown with me first.

2. Prepare the local node. Verify systemd, K3s node readiness, the iSCSI TCP transport, iscsid, the dm-crypt target, and the NFSv4.1 client. Verify Longhorn and its CSI driver are ready. On a dedicated single-node cluster, set Longhorn's default replica count to one and confirm it on a fresh volume without a replica override. Apply a machine-specific workaround only if you reproduce the problem and can test the fix.

3. Check that Longhorn can provision encrypted ReadWriteOnce and ReadWriteMany storage. Reuse prior evidence on an unchanged cluster. If uncertain, use small disposable claims in a dedicated test namespace and verify a pod can write and read both mounts.

4. Reserve reboot, remount, rename and locking experiments for troubleshooting or release validation using the documentation roadmap. Cross-node tests require multiple nodes.

5. From the checkout root in Ubuntu run sudo bash platform/scripts/local-certificates.sh. Verify certificate issuance from loomspan-local. Check a known Traefik HTTPS route on cloud.loomspan.localhost with normal hostname and certificate verification from Ubuntu. If I use Windows clients with WSL2, check the same URL with curl.exe from Bash. Only if Windows lacks trust, follow the Windows trust section below and let me confirm the certificate. Report any pending confirmation.

6. Follow "Verify Supabase MCP" below. Reuse a dedicated development project if it exists. For a new project, list organizations and projects through Supabase MCP, then confirm the organization, region and cost with me before creating it. Scope the connection to the project's reference. Check the project URL in this chat or verify the reference in the dashboard before making changes.

7. Follow docs/runbook-supabase.md. Prefer Supabase MCP where supported and use the verified project dashboard for missing tools. Reuse my email provider or offer the optional Brevo walkthrough. Confirm the test mailbox before sending and verify six-digit code delivery. Explain public client registration before enabling it. Set the Site URL to https://cloud.loomspan.localhost and the consent path to /oauth/consent. Apply the repository auth SQL with https://cloud.loomspan.localhost/mcp as the audience and enable the Postgres hook. Keep credentials, codes, tokens and Secret contents out of chat and reports.

8. Check Traefik, IngressRoute support and NetworkPolicy enforcement. For a source build, follow docs/development/linux-build.md in a Linux filesystem checkout. Reuse compatible packages, build and test both workloads in Linux, and save the two imported image digests. For a verified bundle use its installer and images. Run the Linux installer's read-only check with the intended context and issuer. Follow section 3 below through namespace and input Secret preparation. Keep probes separate from installer-owned resources.

9. For a new or changed Supabase setup, follow the runbook's first-install checks. Confirm Auth settings and Data API exposure. Use the actual backend login from K3s with verify-full to check the database identity and default table and sequence grants in one rolled-back transaction. Use the extended Auth diagnostics only when troubleshooting or validating a release. Reuse prior results for unchanged settings.

10. Keep development, builds and tests in Linux. Confirm K3s can use both workload images by digest. Remove disposable probes. Report each prerequisite as passed, failed or pending with evidence. Explain blockers and list any remaining test resources. Stop before initializing Full Cloud.
```

## Verify Supabase MCP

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

## 1. Prepare your host

- **Native Ubuntu** — Open a Bash shell on the development machine and change to the checkout root. Check available resources with `nproc`, `free -h`, and `df -h /`.
- **Windows with WSL2** — Use `wsl.exe --list --verbose` in Windows to identify the Ubuntu distribution. Check free space on its Windows backing drive, then open that distribution and change to the checkout root in Bash.

## 2. Prepare the Linux environment

Start with a dedicated single-node K3s development cluster. Check `sudo k3s kubectl get nodes`. The script expects the local K3s kubeconfig, a node named after the host or `loomspan-wsl`, OpenSSL and Ubuntu's `ca-certificates` package. Initial setup needs access to GitHub and the image registry. Verify the storage, networking and ingress requirements in the [K3s runbook](../runbook-k3s.md).

### Set up local certificates

Run the [shared Bash script](../../platform/scripts/local-certificates.sh) from the checkout root in Ubuntu.

```bash
sudo bash platform/scripts/local-certificates.sh
```

The script installs cert-manager v1.21.3 if absent, waits for its controllers, and configures the internal CA and `loomspan-local` ClusterIssuer. It creates or reuses a separate server certificate for `cloud.loomspan.localhost` and installs the public certificate in Ubuntu's trust store. The internal CA stays in K3s. Rerunning the command reuses a valid certificate. Replace it before the printed expiration date and refresh the ingress Secret and client trust when it changes.

### Trust HTTPS on Windows (WSL2 only)

Skip this step on native Linux or if all clients run in Ubuntu. For a Windows browser or IDE, first try the same known HTTPS route with `curl.exe` from WSL. If Windows already trusts it, continue to step 3. For a certificate trust error, locate the public server certificate and print its thumbprint in Ubuntu.

```bash
cert=/usr/local/share/ca-certificates/loomspan-dev-https.crt
openssl x509 -in "$cert" -noout -subject -enddate -fingerprint -sha1
wslpath -w "$cert"
```

Open the printed path in Windows File Explorer. Confirm the certificate is for `cloud.loomspan.localhost` and compare its thumbprint under **Details** with the Ubuntu output. Choose **Install Certificate → Current User → Place all certificates in the following store → Trusted Root Certification Authorities** and confirm only the matching certificate. Keep the private key in Ubuntu. Retry the HTTPS request without disabling verification.

If you already have a trusted local copy of the [optional Windows helper](../../platform/scripts/trust-wsl-https.ps1), you can use it instead. Pass `-Distribution` with the actual distribution name and use `-WhatIf` to preview. Windows may block scripts on WSL network paths. The certificate wizard needs no script execution or separate Windows checkout.

### Configure single-node storage

On a dedicated development node, set Longhorn's default replica count to one before provisioning volumes. This provides no redundant copy. Loomspan creates its own encrypted storage classes that inherit this setting. The class named `longhorn` can specify its own replica count, so inspecting that class alone can be misleading. Verify a fresh claim using a class without a replica override and check the resulting Longhorn volume's `spec.numberOfReplicas`. Existing volumes keep their replica counts.

## 3. Install and verify Full Cloud

Back in Ubuntu, verify the hostname reaches Traefik and check a known HTTPS route from each client host. Configure [Supabase](../runbook-supabase.md) with Site URL `https://cloud.loomspan.localhost`, consent path `/oauth/consent` and token audience `https://cloud.loomspan.localhost/mcp`. Review the [saved Auth settings](../runbook-supabase.md#verify-auth-before-installing-full-cloud).

Follow the [installer procedure](../runbook-k3s.md#2-prepare-the-namespaces-and-inputs) in Linux with the intended local context, issuer `loomspan-local`, and hostname `cloud.loomspan.localhost`.

1. Run `check`, review any unverified prerequisites, then run `prepare` to create the namespaces. Keep a private installation directory outside the checkout, for example `/etc/loomspan-dev` with mode `0700`. Store the installation copy of `cloud.yaml` there and save the volume passphrase securely outside K3s. Keep an independent backup for recovery.
2. Supply two Secrets in `loomspan-management`. Create `loomspan-ingress-tls` from Ubuntu's `/etc/loomspan-dev-https/tls.crt` and `tls.key`. Prepare `loomspan-postgres` with the [backend password and database CA](../runbook-supabase.md#4-prepare-the-database-connection-for-k3s). Include `--postgres-ca-key ca.crt` when using that CA key.
3. Complete the [first-install checks](../runbook-supabase.md#first-install-checks) before initialization. Leave the engine egress policy, internal certificates, application keys and encrypted volumes to the installer. It tracks their creation and can reject even an identical resource created ahead of time. If it reports an untracked resource, establish its origin before cleanup. Preserve resources from earlier installations.
4. For a fresh installation, use the companion prompt or follow the source instructions below. For a verified bundle, use its [initialization command](../runbook-k3s.md#3-initialize-update-and-recover) and the same startup checks.

### Ask your companion to install Full Cloud

Use this prompt after reviewing the preparation report. Initialization creates persistent storage and the backend applies database migrations.

```text
Install Full Cloud on the prepared local single-node K3s cluster. Follow section 3 of docs/deployment/local.md in Ubuntu Bash. Use the reviewed context, Supabase project, configuration, Secrets and image references. Keep passphrases, Secret contents and tokens out of chat, logs and command arguments.

1. Confirm the intended node, context and inputs still match the preparation report. Check physical disk headroom including the Windows backing drive on WSL2. Report the two chosen volume sizes. If the target is uncertain, prerequisites failed or installation state already exists, stop and explain what needs review. Preserve existing data.
2. For a source build, verify both saved digests are available in K3s and run the local wrapper with both overrides. For a verified bundle use its installer and images. Use the hidden prompt for the backed-up volume passphrase. Let me enter it privately if needed.
3. Verify startup as described below. Compare both deployed image references with the intended digests. Check encrypted volume health and mounts, certificates, bootstrap jobs, deployment readiness, restart counts, database startup, engine connection and the first successful scheduled retention run. Inspect relevant events and sanitized logs if a check fails. Do not repeat the Supabase permission audit or storage rehearsal.
4. Check trusted HTTPS from Ubuntu and any Windows client, the Console sign-in page, MCP discovery and unauthenticated REST and MCP responses. Report passed, failed and pending checks with brief evidence and the Console URL. Stop before requesting an email code, signing in or granting consent.
```

### Initialize from a Linux source build

Each volume defaults to `10Gi`. Check free space again **after** building the images. On WSL2 the Linux filesystem can report more space than the Windows drive can supply. With about 19 GiB free on that drive we used `5Gi` each for shared data and history to leave room for builds and logs. Adjust these examples for your workload.

Run from the checkout root after [importing both images and running preflight](../development/linux-build.md#run-preflight). Use the file from that successful build. This example assumes context `default` and a database CA stored under `ca.crt`.

```bash
(
  set -eu
  source "$HOME/.config/loomspan/linux-images.env"
  sudo k3s crictl inspecti "$backend_image" >/dev/null
  sudo k3s crictl inspecti "$engine_image" >/dev/null
  sudo bash platform/scripts/local-installer.sh initialize --context default \
    --cluster-issuer loomspan-local --hostname cloud.loomspan.localhost \
    --initial-config /etc/loomspan-dev/cloud.yaml \
    --ingress-tls-secret loomspan-ingress-tls \
    --postgres-secret loomspan-postgres --postgres-ca-key ca.crt \
    --capacity 5Gi --history-capacity 5Gi --rollout-timeout 8m \
    --backend-image "$backend_image" --engine-image "$engine_image"
)
```

Enter the saved volume passphrase at the hidden prompt. Keep it, the original YAML and the image references outside the checkout. The YAML seeds durable settings once. For a compatible partial install or an update, follow the [reconcile procedure](../runbook-k3s.md#3-initialize-update-and-recover) with the same wrapper and both intended image overrides. Preserve the recorded volumes and credentials.

### Verify startup

The installer prints the Console URL when both deployments are ready. Run the [first-start checks](../runbook-k3s.md#4-verify-the-first-start) with `sudo k3s kubectl` and your local context. Check both namespaces for the expected images and any restarts.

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

Expect HTTP 200 for the Console, discovery JSON naming `$url/mcp` and your Supabase Auth issuer, then HTTP 401 for both unauthenticated requests. With Windows clients, repeat the first request using `curl.exe` from WSL. Open the [Console](https://cloud.loomspan.localhost/) in your browser and confirm the sign-in form appears without a certificate warning. Continue with [live authentication checks](../runbook-supabase.md#verify-after-cloud-starts) when ready to sign in.

## 4. Host-specific troubleshooting

If HTTPS fails from Windows, compare the route from Ubuntu with the same URL in Windows curl. A connection failure calls for checking the WSL listener and Traefik destination. A trust error calls for checking the selected distribution and the certificate served by Traefik. See the [WSL2 rehearsal](../../ai/thoughts/future/documentation-roadmap.md#windows-and-ubuntu-https-rehearsal) for observations from one host.
