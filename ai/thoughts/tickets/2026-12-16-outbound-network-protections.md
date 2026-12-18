# Isolate extensions from private infrastructure while preserving public Internet access

## Development status

**Loomspan Cloud is still in development. There are no existing installations
to migrate. Breaking and destructive changes are welcome.** Replace obsolete
manifests, installer assumptions, fixtures and development state directly.
Rebuild disposable development installations as needed. Do not build
migrations, compatibility shims, legacy policy transitions or support for
pre-v1 firewall revisions. The protected architecture is the first release
baseline. This supersedes the earlier migration discussion in the research.

## v1 outcome and release decision

Only extensions that Loomspan vets and explicitly enables can run in Full
Cloud. Customers can configure them but cannot deploy extension code. Trust
the reviewed implementation and treat application-controlled inputs as
untrusted, including skills, variables, configuration and model output.

Give application-directed connections ordinary public Internet access while
blocking private infrastructure centrally for the execution engine. Preserve
the authenticated engine loopback listener as a narrow exception. Reaching
that listener grants no authority.

**Network protection is mandatory for every Full Cloud installation.**
Release v1 only when all six gates pass. If preflight cannot verify
protection, stop Initialize, Reconcile or Recover and preserve any working
deployment. V1 has no fallback mode with reduced extension capabilities.

No customer-controlled configuration, skill, variable, input, invocation
or model output may cause a private connection before protection takes
effect or during supported operation, including a K3s NetworkPolicy
controller outage.

**Local development uses the same installer and protections as production.**
Require outbound public connectivity everywhere. Production deployments
must support callbacks through public HTTPS ingress. A local installation
can use a hostname such as `cloud.loomspan.localhost` for clients on the
developer's machine. Engine callbacks to that loopback HTTPS address
remain blocked. Do not add a development flag or firewall exception.

**Trusted infrastructure.** V1 trusts the node administrator and host
networking stack to preserve the firewall once installed in a pod's network
namespace. Manual removal or unexpected loss or corruption of those live
rules is out of scope. V1 requires no continuous monitoring or automatic
repair of the firewall. Supported installation, upgrade and recovery
procedures must preserve isolation or stop affected work before changing
its protection. Customer inputs must never be able to alter or bypass it.

The v1 boundary covers what customers can cause through vetted code. A
packet from a diagnostic probe during startup is evidence of a network
gap. Assess whether customer-directed work can use that gap. V1 does not
require isolating arbitrary customer code or every packet from process
launch. Neither normal JVM startup timing nor Pod readiness proves safety.

## Scope for planning, implementation and review

The simplifications below are deliberate v1 decisions. Use this ticket's
requirements and six gates to define the work. Earlier research explains
the decisions. Its experiments, alternatives and open questions do not
create additional deliverables or release blockers.

- Trust the installed firewall as described above. Do not add live drift
  monitoring, automatic repair, connection revocation or exhaustive startup
  race testing.
- Qualify public connectivity at the protocol level. Leave provider and
  client integration tests to extension qualification. Keep the public
  Loomspan ingress and authorization check in Gate 3.
- Use representative input paths and existing regression and recovery
  evidence. Do not repeat the full isolation suite in installer preflight
  or create a separate disaster recovery exercise for this ticket.

Resolve routine implementation details directly. If concrete evidence
shows a requirement or gate cannot be met within this scope, document the
affected path and propose the smallest change for discussion before
expanding scope. Keep the affected gate open until resolved.

## v1 requirements

- Apply the boundary centrally in the Full Cloud K3s deployment to all
  application-directed engine traffic, including HTTP and native database
  connections. Keep Cloud topology and policy out of Framework and individual
  extensions. Cover existing workloads as well as future REST and PostgreSQL
  extensions without waiting for those extensions to ship.
- Require network-free extension initialization for application-directed
  work. Constructors, startup hooks, configuration validation, publication
  and restoration must never initiate customer-directed connections,
  including through SDK defaults or connection pools. Defer those operations
  until explicit invocation. Review and test each extension before enabling
  it, including with adversarial configuration and destinations.
- Block application-directed access to the engine's pod IP, internal backend
  endpoints, cluster workloads and Services, nodes, control plane,
  private networks reachable from the deployment,
  storage, and infrastructure metadata. Preserve the existing direct NFS
  restriction. Keep essential infrastructure access such as DNS narrowly
  scoped and under operator control.
- Allow public Internet destinations by default, including customer APIs,
  mail servers, databases, and cloud providers. Require no per-destination
  approvals, provider allowlists, or Supabase IP restrictions.
- Allow extensions to invoke hosted applications through Loomspan's public
  HTTPS endpoint under the same authentication and authorization rules as
  external callers. Apply the same principle to publicly reachable Supabase
  Auth and PostgreSQL endpoints, including the installation's own project.
  Keep private deployments and internal routes protected.
- Preserve the existing [readiness probe](../../../execution-engine/src/main/docker/snapshot-readiness.sh)
  on `127.0.0.1:8443` and its [identity checks](../../../execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java).
  Permit connection attempts from extensions to that listener. Keep mutual
  TLS, the Console API key and the readiness identity's local snapshot scope.
  Keep this check local and independent of management backend availability.
  Do not add a Framework ping, checker service or process-specific loopback
  isolation for v1.
- Applications may supply their own credentials. During extension review,
  verify that supported configuration and client defaults cannot expose or
  use platform keys, certificates or credentials on an application's behalf.
  Preserve normal inbound requests and authorized backend connectivity.
- Support IPv4-only K3s networking in v1. Reject dual-stack and IPv6-only
  cluster configurations during preflight. Prevent application-directed
  IPv6 connections even on hosts with IPv6 enabled.
- Enforce the boundary on actual connections, including after DNS changes
  and redirects. A public hostname must not provide a route around private
  network restrictions.
- Integrate enforcement into the supported installation and reconciliation
  workflow. Document required operator inputs, how to verify protection,
  and any limitations. Make missing enforcement visible to the operator.

## Preferred v1 architecture

Use **standard K3s NetworkPolicies plus a trusted firewall in the engine
pod's network namespace**. Support shared nodes and single-node installs.
Keep Flannel, runc, the restricted engine namespace and the existing
authenticated readiness check.

1. **Cluster policies.** Replace broad engine egress with public-by-default
   access, private route exclusions, direct NFS denial and a narrow DNS
   exception. Remove the broad allow rule because Kubernetes combines
   permissions across policies. Preserve backend-initiated engine mTLS on
   TCP 8443. Deny management ingress by default. Allow Traefik in
   `kube-system` to reach backend TCP 8080 and the retention worker in
   `loomspan-management` to reach backend TCP 8081. Match both namespace
   and workload identity. Restrict who can assign trusted labels.
2. **Before Java starts.** Select an engine-specific Kubernetes RuntimeClass.
   A containerd handler uses the normal Flannel chain with one additional
   short-lived, trusted CNI helper. After Flannel creates the network
   namespace, the helper installs nftables OUTPUT rules inside it. Enforce
   the private boundary independently of the K3s policy controller, including
   the pod's own IP. Allow authorized replies, approved DNS, authenticated
   loopback transport and public traffic. Fail sandbox setup on errors.
3. **Unprivileged launch.** Check the expected ruleset fingerprint before
   Java or any extension starts. Refuse to launch if setup was skipped or
   the revision differs. Keep the helper and its privileges on the node.
   Preserve non-root execution, dropped capabilities, no privilege
   escalation, seccomp and a read-only root filesystem. Give the engine
   no NET_ADMIN, host mounts or service account token.
   A startup fingerprint cannot detect subsequent rule removal.

Keep the networking change limited to the short-lived helper. Avoid
per-extension rules, sidecars, dedicated nodes or outbound IPs, proxies,
tunnels, replacement CNIs and persistent privileged controllers. Revisit
those alternatives only for a demonstrated gap that simpler controls cannot
close. Customer-supplied code would require a separate security design.

Ordinary node or upstream NAT is acceptable. A dedicated outbound IP
identifies traffic at the exit but cannot protect local routes that bypass
it. An isolated gateway adds routing and recovery work. Cilium policies
and an egress gateway would change cluster networking and still require
separate checks for internal paths and startup. Both remain fallback
options evaluated in research only.

## Findings behind the decisions

The [research report](../research/2026-12-16-outbound-network-protections.md)
contains the experiments, controls and limitations. These observations
guide implementation. All six release gates still require verification.

- **Readiness and invocation are separate.** A backend-driven check expired
  during management downtime. An in-process ping missed connector and TLS
  failures. Staging, publication and automatic restoration could proceed
  while the pod was unready. They did not invoke the test executor. Its
  constructor could connect when enforcement was deliberately delayed.
  This is why extension review must cover startup as well as invocation.
- **Protect both ends.** With egress alone, 32 of 32 fresh diagnostic pods
  reached the backend. With established backend ingress, zero of eight did,
  though all eight reached an unprotected peer. In the reverse test, six
  fast-starting destination fixtures accepted an initial connection without
  engine egress. Established egress blocked all 48 attempts against four
  new fixtures. These were transport probes, not customer invocations.
- **Policy presence cannot prove enforcement.** In the [recovery tests](../research/2026-12-16-outbound-network-protections/k3s/recovery.csv),
  ordinary simultaneous restarts blocked the private connection. With all
  four policies present but the controller disabled, the first admitted
  customer-configured invocation connected. Removing both protections
  during service allowed 17 new connections before enforcement resumed.
  In a separate delayed deployment, the first 12 invocations connected
  and the thirteenth was blocked. These counts describe the test runs.
  They establish no safe startup delay.
- **Node rules have limits.** A local host listener in the NodePort range
  and the engine's own pod IP remained reachable under deny-all policy.
  Static pod IP rules missed replacements. Node-wide rules blocked backend
  traffic on shared nodes. A dedicated worker required firewall setup
  before K3s and still missed the pod's own IP. Restricted admission
  rejected a NET_ADMIN init container.
- **The guarded runtime worked in the lab.** On each node, unprotected
  controls reached all 50 [transport paths](../research/2026-12-16-outbound-network-protections/k3s/guard.csv).
  Guarded pods reached only DNS and simulated Internet fixtures over TCP
  and UDP, plus TCP loopback 8443. All five real engine phases blocked the
  test executor's private connection, including recovery with the controller
  disabled and a restart with both protections enabled. Missing helper,
  invalid syntax, stale fingerprint and omitted RuntimeClass each stopped
  Java from starting. The [prototype](../research/2026-12-16-outbound-network-protections/k3s/guard.sh)
  uses lab addresses and disposable node configuration. Do not ship them.
- **Storage and retention need separate checks.** Restricting a synthetic
  share to node InternalIPs blocked the remote node. The lab needed Flannel
  addresses too. Newly started retention clients initially failed even
  with a longer timeout. A second connection attempt succeeded. Verify
  real mounts and mTLS before adopting either workaround.
- **Installer evidence has limits.** The Go installer used simulated
  Kubernetes responses. Live K3s trials separately exercised deployment,
  rollback and a new worker. Identical apply kept the pod. A simulated
  build change restored the publication without changing node files. A
  Ready worker lacked the runtime, then passed the fingerprint check while
  still missing the outside route. Live probes caught both failures.

## Installer and operations

Ship the networking prerequisite and Cloud installer together. Version them
independently so routine application releases can reuse prepared nodes.

- **Node preparation.** Provide an administrator-run operation for every
  eligible Linux amd64 or arm64 node. Verify the artifacts and host tools,
  derive rules from the installation's DNS, addresses and routes, and
  install the root-owned helper, rules, runtime-specific CNI configuration
  and K3s containerd template extension. Preserve unrelated administrator
  settings and report conflicts. Protect artifacts and configuration from
  unauthorized changes. Make retries safe, keep the runtime-specific
  Flannel configuration synchronized and document when a K3s restart is
  required. Keep host administration out of the kubectl installer.
- **Check and Prepare.** Keep Check read-only and distinguish verified,
  missing and unverified prerequisites. Preserve restricted namespaces.
  Provision the cluster-scoped RuntimeClass with administrator authority.
  Restrict engine scheduling to verified nodes. Kubernetes Ready alone
  does not establish eligibility. Document how operators verify enforcement
  and recheck eligibility after node, route, DNS, runtime or K3s changes
  before returning affected nodes to service.
- **Initialize, Reconcile and Recover.** Extend the shared preflight with
  short-lived, credential-free probes using the intended runtime on every
  eligible node. Verify the revision, actual private denial and required
  connectivity with reachable controls. Use an independent public target
  so preflight never requires public reachability of the installation's
  own hostname. Fail before prompting, altering
  durable state, draining workloads or changing routing. Identify the
  affected node and failed check. Render and verify the RuntimeClass and
  expected fingerprint on the engine Deployment. Keep the backend and
  retention worker on the default runtime. Preserve direct NFS denial
  before exposing the shared volume. Keep the firewall revision separate
  from durable storage and credential identities.
- **Updates and rollback.** Keep ordinary application updates on Reconcile.
  For incompatible firewall changes, use a planned maintenance window.
  A running pod retains its old rules, but a replacement can fail as soon
  as node files change. Verify matching node configuration before deploying
  or rolling back the engine. Recreate the pod to apply new rules. Never
  fall back to an unguarded engine.
- **Recovery.** Prepare and verify replacement nodes before scheduling.
  On a replacement cluster, establish the runtime and derive local rules
  afresh before restoring service. Preserve v1 backup and recovery semantics
  for PostgreSQL, Longhorn, credentials and published applications.

## Remaining v1 work

- [ ] **Harden enforcement.** Review privileged helper inputs, artifact
  integrity and namespace selection. Protect runtime and launcher selection.
  Test firewall setup failures, controller outages and cluster recovery.
- [ ] **Prove real network behavior.** Validate IPv4 enforcement, IPv6 denial,
  translated destinations, node aliases, DNS changes, redirects, actual
  public services and public ingress sharing a node address. Verify the
  boundary with vetted extensions and untrusted configuration.
- [ ] **Verify storage and retention.** Test Longhorn mounts, remounts,
  node changes and direct NFS denial. Add storage-specific ingress rules
  only if needed. Exercise the actual retention CronJob with mTLS. Verify
  bounded connection retries resolve the observed worker startup race
  without replaying requests or broadening permissions.
- [ ] **Deliver and rehearse the installer.** Implement packaging, node
  preparation, preflight, scheduling restrictions, diagnostics and runbooks.
  Exercise both architectures, interrupted setup, conflicting templates,
  K3s upgrades, mixed revisions, rollback and new workers. Include network
  checks in the existing recovery rehearsal. Verify failed preflight
  leaves a working deployment intact.

## v1 acceptance criteria

All six gates are open. Before release, record the tested
topology, enabled IP families, observations and remaining gaps for each gate.
Use authorized fixtures on designated installations. Mark missing evidence
as unverified. A single-node result cannot establish cross-node behavior.

Use representative tests for equivalent paths. Reuse applicable automated
tests and deployment evidence. Cover distinct enforcement mechanisms,
trust boundaries and supported topologies without repeating every
combination of provider, input source, protocol and lifecycle event.

- [ ] **1. Private network isolation.** Verify denial for the engine's own
  pod IP, direct backend access, same-node and remote pods,
  Services and their endpoints, hosting and remote nodes, the Kubernetes
  API, private networks, metadata fixtures, storage and direct NFS. Cover
  TCP and UDP over IPv4 and verify IPv6 cannot bypass the boundary.
  Confirm target reachability from
  an authorized control and distinguish network denial from a rejected login.
- [ ] **2. Public Internet connectivity.** Verify approved DNS resolution
  and exchange data with public IPv4 TCP and UDP endpoints without
  provider-specific policy changes. Include a TCP port
  outside HTTP and HTTPS and a UDP port outside DNS. Test individual
  clients and providers when qualifying their extensions.
- [ ] **3. Platform behavior.** Verify backend-initiated mTLS and replies,
  real Traefik routing, backend readiness, mounted trace storage and
  retention completion. Deny unintended callers and ports. Smoke-test
  publication and invocation. Use existing regression tests for broader
  platform behavior.

  For release qualification, use a deployment with publicly reachable
  HTTPS ingress. Invoke a hosted application through that ingress
  from both an extension and an external client. Verify identical access
  decisions with valid, missing and insufficient credentials.
  Verify authenticated loopback readiness independently of backend
  availability. Confirm extensions without platform credentials fail
  authentication and the readiness identity cannot perform management
  operations.
- [ ] **4. Consistent enforcement.** Exercise representative customer inputs
  including configuration, variables, skill inputs and model-selected
  targets. Test literal addresses, HTTP redirects and changing DNS answers.
  Observe the actual destination after translation. For each enabled
  extension, verify that inputs and client or SDK defaults cannot select
  or expose platform credentials. Demonstrate that a newly vetted extension
  inherits protection without Cloud-specific code or policy edits.
- [ ] **5. Fail closed at engine startup.** Verify that the private network
  boundary is established before Java or any extension starts. Missing
  helpers, missing or invalid rules, incorrect fingerprints and omitted
  runtime selection must prevent startup.

  Confirm that protection remains effective during normal operation, pod
  replacement, rescheduling, node restart and cluster recovery, including
  when the Kubernetes NetworkPolicy controller is unavailable. Verify
  private denial on the first invocation after startup and restoration.

  Verify through extension review and lifecycle tests that initialization,
  validation, publication and restoration do not initiate customer-directed
  connections. Temporary loss of outbound connectivity is acceptable.
- [ ] **6. Operability.** Automate preflight on every eligible node. Verify
  the runtime and firewall revision, denial of a reachable private target
  and direct NFS, approved DNS and public connectivity. Failed or inconclusive
  checks must identify the node and path, stop the operation and preserve
  the working revision. Verify preflight rejects unsupported cluster IP
  configurations and permits a protected local installation with a
  local-only hostname.

  Qualify single-node and multi-node deployments. Demonstrate fresh
  installation, unchanged Reconcile without a rollout, engine replacement,
  a guarded firewall update and rollback. Keep the engine unprivileged.
  Verify a new worker cannot receive engine work before passing checks.

  Verify Recover enforces the same network prerequisites as Initialize
  and stops if protection is missing. Use a replacement-cluster recovery
  rehearsal to confirm that locally derived rules protect a restored
  application's invocation.

## Context

The [product intent](../../../docs/product-intent.md) calls for flexible
outbound connectivity. The [current engine egress policy](../../../platform/deploy/k3s/manifests/identity.yaml)
restricts direct NFS access while broadly permitting other outbound traffic.
Treat effective isolation as a prerequisite for exposing arbitrary destinations
to untrusted users. The preferred architecture must pass the gates above.

## Pipeline notes

Use the [existing research](../research/2026-12-16-outbound-network-protections.md)
and its linked experiments as the starting point for Step 1. Check the
findings against the current checkout and investigate remaining gaps.
Repeat experiments or revisit settled decisions only when concrete evidence
warrants it. Keep planning and verification within this ticket's scope.
Map the testing plan to all six gates and distinguish installer preflight
from live release qualification.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** This changes a shared security boundary and requires evidence
  from a running deployment.
- **Reassessment triggers:** A customer-reachable private path that simple
  controls cannot close, or a change to who may supply extension code.
