# Run Loomspan Full Cloud on K3s

The installer deploys the Go backend, Java execution engine, and scheduled trace retention into an existing K3s cluster. The browser, REST, and MCP interfaces share one client-facing HTTPS hostname. The engine stays internal.

Before v1, use disposable test data. An upgrade between beta releases can require a fresh installation. For a compatible installation, follow Reconcile or Recover to preserve its data and credentials.

## 1. Verify and unpack the installer

Choose the Linux bundle matching the administration host. Use `linux-amd64` for x86-64 or `linux-arm64` for AArch64. On Windows, use the bundle matching your WSL2 distribution and run the installer and kubectl from that shell. The administration host and the K3s nodes can use different architectures.

Authenticate the release checksum independently before unpacking or executing anything. In a directory containing the archive and its checksum sidecar, substitute your release version and administration-host architecture:

```sh
archive=loomspan-installer-VERSION-linux-amd64.tar.gz
sha256sum -c "$archive.sha256" &&
  tar -xzf "$archive" &&
  cd "${archive%.tar.gz}" &&
  ./loomspan-installer --version
```

The bundle root contains this executable and `workload-images.json`, which lists its two default multi-platform image references. Inspect the embedded YAML copies under `platform/deploy/k3s/manifests/`. Select the intended kubectl context (`context=my-k3s-context`) before inventory.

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

## Mandatory engine network protection

Use the same guard on local and public installations. Require IPv4-only K3s with the ServiceCIDR API, Flannel CNI 1.0.0, containerd v3 configuration, runc and enforced NetworkPolicy. Keep NodeRestriction and node authorization enabled. Reserve Node labels, trusted workload labels, DNS, Service addresses, route and firewall changes, admission, engine images and both installation namespaces for trusted administrators. Prevent admission injectors or other users from changing these pods. Customer code deployment is unsupported.

Copy [network.example.json](../platform/deploy/k3s/network.example.json) to a private installation directory. Replace all examples. Collect the union of IPv4 routes and aliases from every node with `ip -j -4 route show table all` and `ip -j -4 address`. Compare `kubectl --context "$context" get nodes,servicecidrs -o yaml` and `kubectl --context "$context" get services -A -o yaml` with K3s server and upstream NAT configuration.

- Set Pods and Services to the configured CIDRs and DNS to the kube-dns Service IP. Put all connected and private infrastructure ranges, including globally numbered networks and host aliases, in Routes. Include original addresses of private DNAT, external IP and load balancer mappings in Translations, using /32 for individual addresses. Use an empty array only after verifying none exist. The helper sees destinations before host translation. Reject any unresolved mapping.
- Only for an otherwise excluded public address shared with ingress, set Ingress to that IPv4 address after proving TCP 443 exclusively reaches public Traefik. Never map an allowed address or DNS tuple to a private listener. Confirm Traefik targets 8443. Local client names such as cloud.loomspan.localhost cannot receive engine callbacks. Public HTTPS callbacks require ordinary authorization.
- Map every candidate node name to its current UID in Nodes. Set Private and NFS to authorized, continuously reachable private TCP fixtures on a non-2049 port and on 2049 respectively. Use an independent public DNS hostname accepting HTTPS HEAD on port 443 for PublicHost. Its IPv4 answers must be outside the excluded ranges, including any shared ingress address. Set ProbeImage to the installer release's trusted backend image by digest. Use no credentials. Keep this file separate from the Cloud configuration.

On each quarantined Linux amd64 or arm64 node, use the matching architecture bundle unpacked in a root-owned directory. Require real root-owned files at /usr/bin/ip, /usr/bin/nsenter and /usr/sbin/nft, standard /var/lib/rancher/k3s paths and a root-only profile. Use the following as administrator.

```sh
sha256sum -c loomspan-guard.sha256 &&
./loomspan-guard prepare /etc/loomspan/network.json "$(cut -d' ' -f1 loomspan-guard.sha256)"
```

Compare printed revisions across nodes. Resolve template conflicts manually and retry the same operation after interruption. Preserve the original template backup and previous trusted bundle and profile. Restart k3s or k3s-agent after preparation or changes to CNI, runtime or template. Verify the generated configuration uses the guarded handler with the host's cgroup mode. Repeat preparation whenever Flannel configuration changes.

## 2. Prepare the namespaces and inputs

Run the rest of the examples from the unpacked bundle root on the administration host. Stop on any failure. Set the absolute path to the reviewed profile in the actual installer environment for all cluster commands except `prepare`. Across sudo, pass `--network-profile /absolute/path/network.json` after each applicable subcommand instead of relying on inherited variables. The context must resolve in the same shell. For a first installation, choose a designated non-production context.

```sh
issuer=my-internal-issuer
hostname=cloud.example.com
ingress_secret=loomspan-ingress-tls
postgres_secret=loomspan-postgres
config=/path/to/installation/cloud.yaml

kubectl --context "$context" get nodes
export LOOMSPAN_NETWORK_PROFILE=/etc/loomspan/network.json
./loomspan-installer prepare --context "$context"
./loomspan-installer check --context "$context" --cluster-issuer "$issuer"
./loomspan-installer verify-nodes --context "$context"
```

Prepare applies both namespaces and the guarded RuntimeClass. The optional read-only check fails on missing prerequisites or failed inspections, including an absent RuntimeClass before Prepare. Its informational unverified lines identify separate live checks even on success.

`verify-nodes` runs control and guarded pods on each candidate. On failure or inconclusive evidence leave candidates ineligible and investigate. After success, recheck each UID against the profile and apply only the printed eligibility label with `kubectl --context "$context" label node NODE KEY=VALUE`. Never copy it to a replacement. Keep the profile available through Initialize, Reconcile and Recover.

After promotion, use your Secret provisioning process to create both inputs in `loomspan-management`:

- A `kubernetes.io/tls` Secret named by `ingress_secret`, with the public hostname certificate and matching private key.
- A Secret named by `postgres_secret`, with the exact password bytes under `password`. Use `--postgres-password-key` if you select another key. If a CA is needed, add its PEM to the Secret, select its key with `--postgres-ca-key`, and set the corresponding CA file path in the YAML.

Copy [cloud.example.yaml](../platform/deploy/k3s/cloud.example.yaml) to your installation YAML path and fill in the project and database settings from the [Supabase runbook](runbook-supabase.md#4-prepare-the-database-connection-for-k3s). Use the client-facing hostname you configured in Supabase. Save a Longhorn volume passphrase securely outside the cluster for the installer's hidden prompt.

## Network maintenance

Initialize, Reconcile and Recover repeat control and guarded probes before prompting or changing installation state. Check the identified node, sandbox events, fingerprint, DNS and fixture availability on failure. A failed control is inconclusive. Remove eligibility before altering a node. Stop affected workloads and prevent replacements during incompatible updates. Preserve direct NFS denial. For an intentional policy revision, inspect `./loomspan-installer render-egress --context "$context" > egress.json` and update the existing policy in place with `kubectl --context "$context" apply --server-side -f egress.json` under stopped service. Keep its UID. Resolve field ownership conflicts with the original administrator. Never delete the policy to clear drift.

Recheck routes, node identity, translations and DNS before making changes routable. Repeat preparation and verification before restoring eligibility, including after K3s upgrades. Reconcile and recreate the engine pod for new rules. Roll back using the matching previous files, policy, probe revision and engine image through the same procedure. Running pods keep their sandbox rules. The marker verifies startup only. V1 trusts host networking and administrators throughout operation. Rebuild replacement clusters with a fresh local inventory before recovery.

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

After interrupted bootstrap, [retry Initialize with identical inputs](../platform/deploy/k3s/README.md#initialize-from-a-cloud-checkout). For a compatible installation with completed bootstrap, use `./loomspan-installer reconcile --context "$context"` with the same image overrides if needed. The initial YAML seeds storage once. Use the [mounted settings procedure](../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface) to change it and retain the recorded volumes and credentials for retries.

For a replacement cluster, restore the matching PostgreSQL and encrypted Longhorn backups. Keep the original volume passphrase and the protected application-variable key in the restored shared filesystem. Repeat [node protection](#mandatory-engine-network-protection) and [verification and labeling](#2-prepare-the-namespaces-and-inputs) with fresh inventory and provision fresh operator Secrets. Recover requests fresh internal TLS certificates and a new Console key for the replacement cluster. Follow the [recovery procedure](../platform/deploy/k3s/README.md#failure-and-volume-recovery) before running the command below.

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
