# Run Loomspan Full Cloud on K3s

The installer deploys the Go backend, Java execution engine, and scheduled trace retention into an existing K3s cluster. The browser, REST, and MCP interfaces share one public HTTPS hostname. The engine stays internal.

Before v1, use disposable test data. An upgrade between beta releases can require a fresh installation. For a compatible installation, follow Reconcile or Recover to preserve its data and credentials.

## 1. Verify and unpack the installer

Choose the Linux bundle matching the administration host. Use `linux-amd64` for x86-64 or `linux-arm64` for AArch64. On Windows, use the bundle matching your WSL2 distribution and run the installer and kubectl from that shell. The administration host and the K3s nodes can use different architectures.

In a directory containing the archive and its checksum sidecar, substitute your release version and administration-host architecture:

```sh
archive=loomspan-installer-VERSION-linux-amd64.tar.gz
sha256sum -c "$archive.sha256" &&
  tar -xzf "$archive" &&
  cd "${archive%.tar.gz}" &&
  ./loomspan-installer --version
```

The bundle root contains this executable and `workload-images.json`, which lists its two default multi-platform image references. Inspect the embedded YAML copies under `platform/deploy/k3s/manifests/`. Only Linux and access to the target cluster through kubectl are needed to run the installer.

| You provide | What the installation needs |
| --- | --- |
| K3s and operator access | Linux nodes, kubectl with a named kubeconfig context, and permission to provision namespaces, storage, and workloads. Use two distinct eligible nodes to verify cross-node locking. |
| DNS, TLS, and ingress | A dedicated hostname routed to Traefik 3.8 or newer in `kube-system`, the `websecure` entrypoint, Kubernetes CRD provider and compatible IngressRoute CRD. Supply the hostname certificate and matching key. |
| Network | A CNI that enforces NetworkPolicy port ranges for TCP and UDP, including Service and endpoint traffic. The backend needs network access to the configured PostgreSQL and Auth endpoints. |
| Storage | Healthy Longhorn 1.13 or newer in `longhorn-system`, CSI provisioning, encrypted RWO and RWX volumes, and nodes with NFSv4.1 clients and dm-crypt/cryptsetup. The kubelet must reach the RWX share through its IPv4 ClusterIP. |
| Internal certificates | cert-manager and a Ready `ClusterIssuer` that issues client and server certificates with DNS and URI SANs and supplies the trust bundle in `ca.crt`. |
| Auth and PostgreSQL | Configure the hosted project and apply the auth SQL. Prepare the installation YAML, including the Auth issuer and publishable key, plus the database password and optional CA. Follow the [Supabase runbook](runbook-supabase.md). |
| Workload images | The eligible cluster nodes can pull both bundled indexes or both selected overrides. The nodes select compatible platform images from those indexes. |

Check upstream proxies and load balancers too. Publish and Restart need 210 seconds, Invoke needs the configured maximum plus 30 seconds, and live diagnostics need streaming. Allow the 32 MiB MCP envelope through each hop. See [cluster prerequisites](../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) and [ingress verification](../platform/deploy/k3s/README.md#ingress-response-and-body-verification).

## 2. Prepare the namespaces and inputs

Run the rest of the examples from the unpacked bundle root. The context must resolve in the same shell. For a first installation, choose a designated non-production context.

```sh
context=my-k3s-context
issuer=my-internal-issuer
hostname=cloud.example.com
ingress_secret=loomspan-ingress-tls
postgres_secret=loomspan-postgres
config=/path/to/installation/cloud.yaml

kubectl --context "$context" get nodes
./loomspan-installer check --context "$context" --cluster-issuer "$issuer"
./loomspan-installer prepare --context "$context"
```

`check` is optional and read-only. Review missing prerequisites and the items it could not verify. `prepare` creates the installation namespaces. Use your Secret provisioning process to create both inputs in `loomspan-management` after Prepare succeeds:

- A `kubernetes.io/tls` Secret named by `ingress_secret`, with the public hostname certificate and matching private key.
- A Secret named by `postgres_secret`, with the exact password bytes under `password`. Use `--postgres-password-key` if you select another key. If a CA is needed, add its PEM to the Secret, select its key with `--postgres-ca-key`, and set the corresponding CA file path in the YAML.

Copy [cloud.example.yaml](../platform/deploy/k3s/cloud.example.yaml) to your installation YAML path and fill in the project and database settings from the [Supabase runbook](runbook-supabase.md#4-prepare-the-database-connection-for-k3s). Use the public hostname you configured in Supabase. Save a Longhorn volume passphrase securely outside the cluster for the installer's hidden prompt.

## 3. Initialize, update, and recover

```sh
./loomspan-installer initialize --context "$context" --cluster-issuer "$issuer" \
  --hostname "$hostname" --initial-config "$config" \
  --ingress-tls-secret "$ingress_secret" --postgres-secret "$postgres_secret"
```

Initialize seeds durable configuration, provisions encrypted storage for packs, traces, and uploads, and provisions a separate SQLite history volume. Each volume defaults to `10Gi`. Set `--capacity` and `--history-capacity` if needed. The backend applies its PostgreSQL application migrations at startup. The installer prints the Console URL after both requested workload revisions are Ready.

For a local image rehearsal, add the two flags below to the same command. Supply complete digest references that each K3s node can pull. Verify registry access from the nodes separately from access through Linux or WSL2. Each flag overrides its respective bundled reference.

```sh
./loomspan-installer initialize --context "$context" --cluster-issuer "$issuer" \
  --hostname "$hostname" --initial-config "$config" \
  --ingress-tls-secret "$ingress_secret" --postgres-secret "$postgres_secret" \
  --backend-image "$backend_image" --engine-image "$engine_image"
```

To update or finish a compatible installation, use `./loomspan-installer reconcile --context "$context"` with the same image overrides if needed. The initial YAML seeds storage once. Use the [mounted settings procedure](../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface) to change it and retain the recorded volumes and credentials for retries.

For a replacement cluster, restore the matching PostgreSQL and encrypted Longhorn backups. Keep the original volume passphrase and the protected application-variable key in the restored shared filesystem. Complete Prepare and provision fresh operator Secrets. Recover requests fresh internal TLS certificates and a new Console key for the replacement cluster. Follow the [recovery procedure](../platform/deploy/k3s/README.md#failure-and-volume-recovery) before running the command below.

```sh
./loomspan-installer recover --context "$context" --cluster-issuer "$issuer" \
  --hostname "$hostname" --ingress-tls-secret "$ingress_secret" --postgres-secret "$postgres_secret" \
  --recovered-volume "$restored_shared_volume" --recovered-history-volume "$restored_history_volume"
```

Choose `--empty-history` instead of `--recovered-history-volume` only when deliberately starting with new, empty history. After the command prints the Console URL, open it and verify each application's Serving status.

## 4. Verify the first start

```sh
kubectl --context "$context" -n loomspan-management get pvc,certificate
kubectl --context "$context" -n loomspan-engine get pvc,certificate
kubectl --context "$context" -n loomspan-management rollout status deployment/loomspan-cloud --timeout=5m
kubectl --context "$context" -n loomspan-engine rollout status deployment/execution-engine --timeout=5m
kubectl --context "$context" -n loomspan-management get cronjob loomspan-retention
kubectl --context "$context" -n loomspan-management logs deployment/loomspan-cloud --tail=100
```

Expect bound claims, Ready certificates, and available deployments. In the Go logs, look for `Engine Pod discovery changed` followed by `Engine Console connected` for the running engine. Zero publications is normal on first start. If Go stalls before readiness, check the mounted configuration and the database endpoint, CA, and password. For a pending engine Pod, inspect its events, claim, and certificate conditions. [Cold-start checks](../platform/deploy/k3s/README.md#certificate-issuance-and-cold-start-observation)

Open the Console and sign in with an email code. Verify the installed MCP endpoint and configured authorization server through `/.well-known/oauth-protected-resource/mcp` on the public hostname. Complete the [browser and companion checks](runbook-supabase.md#verify-after-cloud-starts), [Go storage identity checks](../platform/deploy/k3s/README.md#inspect-go-installation-storage), [cross-node storage probes](../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking), and [ingress checks](../platform/deploy/k3s/README.md#ingress-response-and-body-verification).
