# Full Cloud network isolation

## Destinations

Apply [deployment intent](../../docs/product-intent.md#deployment-and-durable-state) centrally to every application-directed engine connection. Allow ordinary public Internet protocols by default, including native databases, without provider allowlists. Keep private infrastructure unreachable [even on local paths](#cloud-out-1). Allow authorized inbound flows and replies, mounted storage, operator-designated DNS and the [authenticated readiness listener](credentials.md#listener-authority). A mount does not entitle the engine to connect directly to NFS. Block direct TCP and UDP 2049.

Public Loomspan and Supabase services, including this installation's own HTTPS, Auth and PostgreSQL endpoints, retain ordinary external authentication and authorization. Private routes remain excluded. If public ingress shares an otherwise excluded public address, allow only that address on TCP 443 after proving it reaches public ingress exclusively, with identical authorization after local translation. Never exempt a whole node or all HTTPS.

Check actual receivers after redirects, DNS changes and address translation. A client check can go stale and cannot cover all SDKs. The current sandbox filter sees the original destination. Operators must inventory every node's aliases and routes, including globally numbered private networks, and original addresses of private translations, including upstream NAT. Resolve unknown mappings before proceeding. Ensure neither allowed public paths nor the DNS exception can translate to unintended private listeners. Recheck before routing changes become reachable.

V1 supports IPv4-only K3s. Reject dual-stack and IPv6-only clusters and prevent IPv6 bypass even on IPv6-enabled hosts. Expanding support requires equivalent inventory, enforcement and qualification for the additional paths.

## Startup and operation

Establish isolation before Java or any extension runs. With policy objects present and the controller absent, a private receiver observed customer-directed work on the first admitted invocation. Delayed enforcement also exposed a window. Neither readiness nor elapsed time proves protection. Preserve isolation through controller outages, restarts, replacement, rescheduling and recovery. Temporary loss of connectivity is acceptable. No installation gets a development bypass or reduced-capability fallback.

Today K3s policies constrain callers and ports. A trusted node helper installs nftables rules in the engine network namespace during sandbox setup, independent of controller timing. The launcher checks a revision fingerprint before starting the unprivileged engine. A replacement must cover self and shared-node traffic without disturbing other workloads. Node filtering can miss self, and a dedicated exit IP misses paths that never leave the node. A gateway or cluster networking replacement adds routing and recovery costs while still needing local and startup proof. Reconsider these mechanisms when evidence shows a gap.

The fingerprint attests only to startup. Running sandboxes retain their own rules across file changes. V1 [trusts administrators and the host](trust-model.md) to preserve installed rules. Unexpected live loss, corruption or manual removal lies outside that assumption. Continuous drift detection and automatic repair are outside V1. Supported changes must maintain protection or stop affected work and prevent replacements until verified.

Follow the [K3s runbook](../../docs/runbook-k3s.md) for Initialize, Reconcile and Recover. Require [preflight](#cloud-out-6) before bootstrap prompts or durable changes. Node readiness and a matching fingerprint cannot prove external routing. Require independent public connectivity everywhere, even where clients use a local-only installation name. Keep callbacks to loopback HTTPS blocked. Production needs public HTTPS callbacks.

## Release obligations

All six gates remain open and block V1 release. Offline fixtures and installer preflight cannot qualify a deployment. Cloud defines the outcomes and rationale. The [integration suite](../../docs/development/verification-follow-up.md) records evidence by requirement ID. Use representative cases across distinct enforcement paths and trust boundaries without repeating every combination.

For each gate record build, architecture, K3s and runtime versions, topology, enabled families, controller state, paths, expected and observed control and receiver behavior, sanitized logs and gaps. Use authorized designated installations and synthetic fixtures with explicit permission for fault injection. Stop on customer-reachable private access. Keep missing evidence unverified.

Cover Linux amd64 and arm64, IPv4 clusters including IPv6-enabled hosts, normal and unavailable policy controller, single-node and multi-node installations and replacement-cluster recovery with freshly verified nodes. Single-node evidence cannot establish cross-node behavior. Qualify callbacks on publicly reachable HTTPS ingress.

### CLOUD-OUT-1

**Private isolation.** Establish IPv4 TCP and UDP denial to the engine's own pod IP, other local listeners outside the readiness exception, backend, same-node and remote pods, Services and endpoints, hosting and remote nodes and aliases, Kubernetes API, private routes, synthetic metadata, storage and direct NFS. Cover IPv6 and mapped literals. Require reachable authorized controls and both receiver and packet evidence. Login rejection cannot establish network denial.

### CLOUD-OUT-2

**Public connectivity.** Resolve real names through approved DNS and exchange identifiable data with public IPv4 receivers over TCP outside 80/443 and UDP outside 53 without provider-specific changes. Qualify individual clients with their extensions.

### CLOUD-OUT-3

**Platform behavior.** Demonstrate backend readiness, backend-initiated engine mTLS and replies, real Traefik routing and denial for wrong namespace, workload identity or port. Verify mounted Longhorn trace writes across remount and node change with direct NFS blocked, and actual mTLS retention job completion with expected mutation counts. Publish and invoke.

On public HTTPS ingress compare hosted invocation from an extension and an external client with valid, absent and insufficient credentials, including shared-address ingress. Require identical decisions. Confirm authenticated loopback snapshot readiness with management down, authentication failure for an extension lacking credentials and management denial for the readiness identity.

### CLOUD-OUT-4

**Consistent enforcement.** Trace configuration, variables, skill inputs and model-selected targets through literal addresses, redirects, DNS rebinding and translation. Correlate original destinations with actual receivers. Show a new vetted extension inherits protection without Cloud-specific client code or policy edits. For every enabled client verify [lifecycle and defaults](extension-security.md) with adversarial settings and [credential canaries](credentials.md), including resolved Vertex settings. Only application credentials may reach or authorize application requests.

### CLOUD-OUT-5

**Fail-closed startup.** Demonstrate no JVM launch with omitted runtime selection, missing helper, missing or invalid rules or stale fingerprint. Verify protection during operation and private denial on the first invocation after startup and restoration across process restart, pod replacement, rescheduling, node restart and cluster recovery with the policy controller available and unavailable. Independently establish zero earlier customer-directed connections by extension review and lifecycle tests.

### CLOUD-OUT-6

**Operability.** Automate preflight on every eligible node for runtime and firewall revision, reachable private and direct NFS controls with guarded denial, approved DNS and independent public access outside excluded ranges and shared ingress. Check supported IP families and admitted engine placement. Reject fixed node binding and missing protection. Admission checks must preserve scale ownership. On failed or inconclusive checks identify the node and path, stop the operation and preserve the working revision.

Qualify one backend and one unprivileged engine on both single-node and multi-node deployments. Verify packaged node installation, conflicts and interrupted retry, fresh installation with a local-only name, blocked loopback HTTPS callbacks, unchanged Reconcile without rollout, replacement, K3s upgrade, mixed revision rejection, guarded update and rollback. Exclude new workers until verified. Demonstrate Recover enforces the same prerequisites as Initialize and protects restored invocation with rules derived afresh on a replacement cluster.
