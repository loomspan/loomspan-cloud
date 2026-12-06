# Run Loomspan Full Cloud on K3s

The installer deploys the Go backend (Console UI, REST and MCP), the Java execution engine, and scheduled trace retention into an existing K3s cluster. Users reach all three public interfaces through one HTTPS hostname. The engine stays internal. For a first installation, use a designated non-production context.

## 1. Prepare the cluster and its dependencies

| You provide | What the installation needs |
| --- | --- |
| K3s and operator access | Linux nodes, a named kubeconfig context, `kubectl`, PowerShell 7.4 or newer, and permission to provision namespaces, storage and workloads. Use two distinct eligible nodes to verify cross-node locking. |
| DNS, TLS and ingress | A dedicated hostname routed to Traefik 3.8 or newer in `kube-system`, the `websecure` entrypoint, Kubernetes CRD provider and compatible IngressRoute CRD. Supply a public-facing TLS certificate and key for the hostname. |
| Network | A CNI that enforces NetworkPolicy port ranges for TCP and UDP, including Service and endpoint traffic. Support restricted pod security in `loomspan-engine`. The backend needs network access to the configured PostgreSQL and Auth endpoints. |
| Storage | Healthy Longhorn 1.13 or newer in `longhorn-system`, CSI provisioning, encrypted RWO and RWX volumes, and nodes with NFSv4.1 clients and dm-crypt/cryptsetup. The kubelet must reach the RWX share through its IPv4 ClusterIP. |
| Internal certificates | cert-manager and a Ready `ClusterIssuer` that issues client and server certificates with DNS and URI SANs and supplies the trust bundle in `ca.crt`. |
| Auth and Postgres | Complete the [hosted Supabase runbook](runbook-supabase.md) and prepare the installation YAML and password. |
| Workload images | Build the Linux Cloud and Java engine images for the nodes' architecture from the same pinned Framework inputs. Publish or preload both references on every eligible node. Follow the [image build and verification commands](../platform/deploy/k3s/README.md#build-the-images). |

Check any load balancer or proxy in front of Traefik as well. Publish and Restart need 210 seconds, Invoke needs the configured maximum plus 30 seconds, and live diagnostics need streaming. Allow the 32 MiB MCP envelope through each hop and let Cloud enforce its own Invoke upload limit. The [cluster prerequisites](../platform/deploy/k3s/README.md#cluster-and-database-prerequisites) and [ingress verification](../platform/deploy/k3s/README.md#ingress-response-and-body-verification) give the exact requirements and boundary checks.

## 2. Prepare the namespaces and inputs

Run these examples in PowerShell **from the repository root**. Replace the sample context, hostname, image references, issuer, Secret names and YAML path with your installation values. Use the same hostname you configured in Supabase.

```powershell
$install = @{
    Context          = 'my-k3s-context'
    Hostname         = 'cloud.example.com'
    Image            = 'registry.example.com/loomspan-cloud:my-build'
    EngineImage      = 'registry.example.com/loomspan-engine:my-build'
    ClusterIssuer    = 'my-internal-issuer'
    IngressTlsSecret = 'loomspan-ingress-tls'
    PostgresSecret   = 'loomspan-postgres'
}
$installer = './platform/deploy/k3s/install.ps1'
$initialConfig = '/path/to/installation/cloud.yaml'
kubectl --context $install.Context get nodes
kubectl --context $install.Context get clusterissuer $install.ClusterIssuer
& $installer -Mode Prepare -Context $install.Context
```

`Prepare` creates the installation namespaces. Use your Secret provisioning process to create these two inputs in **`loomspan-management`**:

- A `kubernetes.io/tls` Secret named by `IngressTlsSecret`, containing the hostname certificate and its matching private key.
- A Secret named by `PostgresSecret` with the exact database password bytes under `password` (avoid an extra newline). For another key name, add `$install.PostgresPasswordKey = 'your-key'`. If the backend needs a database CA, include its PEM in the Secret, add `$install.PostgresCaKey = 'ca.crt'`, and set the matching CA path in the YAML.

Review your copy of [cloud.example.yaml](../platform/deploy/k3s/cloud.example.yaml), including its quota overrides. Generate a Longhorn encryption passphrase and save it securely outside the cluster. You will enter it at the installer's hidden prompt. [First-install inputs and recovery requirements](../platform/deploy/k3s/README.md#first-installation-and-ordinary-updates)

## 3. Initialize the installation

```powershell
& $installer @install -Mode Initialize -InitialConfig $initialConfig
```

The installer seeds the durable configuration, provisions encrypted storage for packs, traces and uploads plus a separate SQLite history volume, requests internal certificates, and creates the installation credentials. It deploys the backend, engine, retention job, Services and ingress. Both data and history claims default to 10 GiB. Set `-Capacity` and `-HistoryCapacity` at initialization if needed. When Go starts, it uses the mounted database password and applies its PostgreSQL migrations.

For ordinary updates, reuse the same installation parameters with `& $installer @install -Mode Reconcile`. The initial YAML seeds storage once. For later configuration changes, use the [mounted settings procedure](../platform/deploy/k3s/README.md#mounted-settings-and-engine-interface). For a cluster replacement, use the [recovery procedure](../platform/deploy/k3s/README.md#failure-and-volume-recovery).

## 4. Verify the first start

```powershell
$ctx = $install.Context
kubectl --context $ctx -n loomspan-management get pvc,certificate
kubectl --context $ctx -n loomspan-engine get pvc,certificate
kubectl --context $ctx -n loomspan-management rollout status deployment/loomspan-cloud --timeout=5m
kubectl --context $ctx -n loomspan-engine rollout status deployment/execution-engine --timeout=5m
kubectl --context $ctx -n loomspan-management get cronjob loomspan-retention
kubectl --context $ctx -n loomspan-management logs deployment/loomspan-cloud --tail=100
```

Expect bound claims, Ready certificates and available deployments. In the Go logs, look for `Engine Pod discovery changed` followed by `Engine Console connected` for the running engine. Zero publications is normal on first start. If Go stalls before readiness, check the mounted configuration and the database endpoint, CA and password. For a pending engine pod, inspect its events, claim and certificate conditions. [Cold-start checks](../platform/deploy/k3s/README.md#certificate-issuance-and-cold-start-observation)

Open `https://<installation-host>` and sign in with an email code. Fetch `https://<installation-host>/.well-known/oauth-protected-resource/mcp` and confirm it identifies the installed MCP endpoint and configured authorization server. Complete the browser and companion checks in the [Supabase runbook](runbook-supabase.md#verify-after-cloud-starts). For installation acceptance, also run the [cross-node storage probes](../platform/deploy/k3s/README.md#shared-trace-visibility-rename-and-locking) and [ingress checks](../platform/deploy/k3s/README.md#ingress-response-and-body-verification).
