---
date: 2026-12-16
updated: 2026-12-18
repository: loomspan-cloud
branch: main
commit: 5450c18297ac831560aa1ec1872a605b6ff61947
ticket: ai/thoughts/tickets/2026-12-16-outbound-network-protections.md
tags: [k3s, egress, execution-engine, readiness, wireguard, cilium]
---

# Outbound network protections research

For the current ticket scope and source verification, see the
[pipeline follow-up](#pipeline-follow-up-2026-12-18). Earlier comparisons
and migration discussion are historical.

## Research question

Can the shared engine have the reach of an independent Internet client while
retaining authenticated management, readiness and mounted storage? Compare
the three [ticket candidates](../tickets/2026-12-16-outbound-network-protections.md)
without selecting a deployment architecture.

## Summary

The choice turns on two separate controls. What stops a connection before it
leaves the engine's network namespace? What routes can a connection use once
it leaves? A gateway can change the answer to the second question while
leaving the first untouched. A unique source IP provides attribution at the
destination. It cannot establish that every connection traversed that exit.

The Cloud code supports investigating one policy for the whole engine.
Management initiates the connections to the JVM. The one explicit local
client found in the production engine sources is the readiness probe.
Removing that dependency would eliminate a known exception for every
candidate. It would still take enforcement to block connections to the
engine's own addresses.

No candidate has demonstrated all acceptance criteria. Standard K3s retains
the existing cluster stack but puts more enforcement work on the operator.
An independent gateway can separate the routing environments at the cost of
a second system. Cilium integrates workload selection and egress routing at
the cost of changing the cluster network and handling a documented startup
window. The simplest *qualifying* candidate remains undetermined.

## Repository state and scope

Recorded 2026-12-16T23:11:57-08:00 on main. The untracked ticket is the
governing input. The untracked `ai/thoughts/future/data-extension.md` was
already present and is unrelated. Local K3s CLI reported v1.37.3+k3s1.
This does not identify a running cluster, its CNI, or enabled IP families.

- [x] Trace engine, backend, readiness and storage connections.
- [x] Trace installation, reconciliation and existing verification.
- [x] Compare documented mechanisms and their failure cases.
- [x] Run focused offline fixtures and identify remaining live evidence.

This is standalone Step 1. No cluster changes, live endpoint probes or
provider calls were made. Paths below are repository-relative. In the
installer sections, K3s files are under `platform/deploy/k3s/`.

## Current behavior and data flow

| Connection or resource | Current evidence and consequence |
| --- | --- |
| Public caller to Cloud | `manifests/ingress.yaml:10-38` routes the public hostname through Traefik, including a distinct invocation route. Public callbacks use the same authentication and application permissions as external calls. Direct access to backend ports is outside this route. |
| Backend to engine | `platform/internal/cloudbackend/pod_watch.go:218-223,281-313` obtains readiness and watches pods. `engine_observation.go:213,527` in the same directory checks eligibility and constructs a pod-IP target on 8443. `manifests/engine-network-policy.yaml:7-21` selects the management caller. `execution-engine/src/main/resources/application-k3s.properties:1-14` requires client certificates. Reply traffic differs from an engine-initiated session. |
| Publication and invocation | Under `execution-engine/src/main/java/ai/loomspan/cloud/engine/`, `PublicationService.java:30-59` checks configuration and hands preparation and publication to Framework. `InvocationService.java:30-42` invokes the template in the engine process. `TenantVertexPolicy.java:137-163` requires tenant credentials for Vertex. `InvocationCutoverTest.java:44,120` in the corresponding test tree already uses a configurable model endpoint. Exposure begins with current provider clients. |
| Backend dependencies | `platform/internal/cloudbackend/startup.go:148` constructs the issuer verifier. `manifests/backend.yaml:70-71,95-102` mounts database connection material in management. `docs/runbook-k3s.md:27-30` assigns Auth and database connectivity to the backend. No engine requirement to initiate a private connection to either was found. A public Supabase project remains reachable with caller-supplied credentials. |
| Storage and DNS | `manifests/trace-projection.yaml:1-18` describes a kubelet-mounted NFS export. `manifests/engine.yaml:52-61` mounts the trace volume. Filesystem writes do not require a new workload NFS connection. The engine manifest specifies no dedicated resolver. An operator resolver exception and the resolver's upstream view are separate concerns. |

The source inventory covers Cloud and its integration points. A review of
these callers cannot enumerate every connection made by loaded Framework
drivers, SDKs or future extensions. Publication, background activity and
invocation all remain relevant to a live traffic inventory.

### Loopback and credential boundary

The [probe](../../../execution-engine/src/main/docker/snapshot-readiness.sh)
pins the engine DNS name to 127.0.0.1, checks TLS, presents the readiness
certificate and Console key, and requires a successful instance snapshot.
The [identity filter](../../../execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java)
at lines 181–215 confines that identity to a local GET with no query, while
accepting traffic and before closing. The readiness certificate is separately
issued in `manifests/engine-certificates.yaml:28-34`.

This measures more than JVM liveness. It exercises the serving stack and
credentials even when no application has been published. A change that only
observes process state loses those signals. The backend already observes the
engine independently, but dispatch distinguishes readiness from placement
and namespace availability. The evidence does not establish that backend
observation alone can replace Kubernetes readiness during startup or shutdown.
Any surviving exception must distinguish the probe from a JVM connection
to the same socket. An address and port exception alone admits both.

`manifests/namespaces.yaml:5-10` enforces restricted pod security.
`manifests/engine.yaml:18-50,55-78` disables service-account token mounting,
drops capabilities and supplies the process with the Console key and mounted
TLS material. [Restricted pod security](https://kubernetes.io/docs/concepts/security/pod-security-standards/)
precludes an ordinary privileged network setup container in this pod.
The [pod network namespace](https://kubernetes.io/docs/concepts/workloads/pods/#pod-networking)
is shared. A second address or ordinary sidecar cannot identify an extension
inside the JVM. Network controls also cannot isolate arbitrary Java code
from credentials visible to that process. The comparison assumes reviewed
extension code handling untrusted inputs. Credential inheritance through
client defaults remains an independent verification item.

### Installer, reconciliation and recovery

- `manifests/identity.yaml:32-53` selects every engine-namespace pod and
  allows TCP and UDP ports 1–2048 and 2050–65535 to any destination.
  [Kubernetes policies](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
  combine their allows. Another restrictive policy cannot subtract this access.
- `initialize.go:38-42,74-85,169-180` identifies and checks the maintained
  egress object before storage becomes reachable. `initialize.go:407-439`
  checks known specs and rejects extra policies with rules. It lists
  Kubernetes NetworkPolicy objects. It cannot attest to host rules, Cilium
  custom resources, tunnel routes or packet delivery.
- `reconcile.go:93-116` and `recover.go:116-142` share bootstrap handling.
  `bootstrap_state.go:240-255` checks pinned identity and settings.
  `deploy.go:228-277` checks installed egress, removes it from normal runtime
  apply and separately applies ingress. A changed maintained spec can stop
  an existing installation on mismatch. No automatic transition from the
  old broad policy was found. This affects every candidate.
- `check.go:34` reports enforcement as unverified. The operator guidance in
  `README.md:92,416,631-654` includes actual peer and direct NFS checks.
  A successful installer check or Ready pod cannot stand in for those tests.

## Three options against the same boundary

These are documented capabilities and inferred operating costs. None of the
three configurations was deployed during this research.

| Question | Standard K3s and Linux | Isolated gateway | Cilium policies and gateway |
| --- | --- | --- | --- |
| Where can access be denied? | Pod policy for ordinary flows. Linux rules in the relevant namespace can see local output. The operator owns coverage of local, forwarded and translated paths. | The source must constrain routes before traffic reaches the gateway. The exit controls forwarding and access to its own services. | Endpoint policy can select workloads. Host policy covers the host namespace. Gateway selection applies to external traffic. |
| What misses the exit? | Loopback, own pod IP and same-node destinations can avoid a perimeter firewall. | Local routes, a second interface or a more specific private route can avoid the tunnel. | Internal cluster addresses are excluded from gateway SNAT. Host firewall scope does not establish pod self-isolation. |
| How does Internet traffic appear? | Ordinary node or upstream NAT. No dedicated public IP implied. | A separate exit can supply a stable public identity and independent public routing. | Selected gateway interface IP. Further upstream NAT can change what a customer sees. |
| What can go wrong? | Rule ordering, node replacement, CNI changes and policy convergence. Rule ownership and drift detection are local operational costs. | Tunnel loss can cause outage or unintended fallback. Peer keys, DNS, MTU, forwarding and gateway availability become dependencies. | New pods can initially miss redirection. Some invalid gateway selections drop matching traffic. Workload policy and gateway readiness are distinct. |
| Single-node versus multi-node | Same-host coverage dominates local testing. Every eligible node must exhibit the same behavior after rescheduling. | A gateway pod can share the same host and routes. An independent exit adds infrastructure even for a one-node installation. | A single node cannot demonstrate a separate gateway failure domain. Additional nodes introduce gateway selection and cross-node routing. |
| Deployment impact | Retains existing K3s stack. Trusted Linux rule installation and lifecycle remain outside current installer checks. | Can retain K3s networking if forced routing coexists with management replies. Separate gateway provisioning, monitoring and recovery. | Cluster-wide networking prerequisites, policy ownership, upgrades and compatibility checks for existing services and storage. |

### Evidence behind the differences

**Standard K3s and Linux.** [K3s networking](https://docs.k3s.io/networking/networking-services)
documents its embedded kube-router controller and residual rules after
disabling it. [Kubernetes NetworkPolicy](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
documents self and hosting-node exceptions, implicit replies, translation
ambiguity and eventual policy convergence. [Network namespaces](https://man7.org/linux/man-pages/man7/network_namespaces.7.html)
have separate routing and firewall state. The [nftables output hook](https://netfilter.org/projects/nftables/manpage.html)
sees locally generated packets in its namespace. A node forwarding rule
alone therefore offers no evidence about pod loopback. The key unknown is
whether trusted enforcement covers the interval before the first application
socket and survives replacement without granting the engine network powers.

**Isolated gateway.** [WireGuard's namespace model](https://www.wireguard.com/netns/)
can keep the encrypted transport in one namespace and expose only the tunnel
as an external interface in another. The engine currently receives backend
requests directly on a pod IP. That differs from a tunnel-only namespace.
Preserving replies while preventing new direct sessions is the central
integration uncertainty. An in-cluster gateway pod inherits a cluster network
attachment. An independent host can lack those routes entirely, but its own
management, metadata, DNS and connected networks are still potential
destinations. Encryption alone makes no forwarding decision. Stable source
IP is useful for attribution, but an IP shared by tenants cannot authenticate
one customer's application.

**Cilium.** [K3s custom CNI guidance](https://docs.k3s.io/networking/basic-network-options)
describes disabling Flannel and avoiding conflicting policy controllers.
[Cilium egress gateway documentation](https://docs.cilium.io/en/stable/network/egress-gateway/egress-gateway/)
lists BPF masquerading and kube-proxy replacement, internal destination
exclusions, initial redirection delay and drops when no gateway matches or
no egress IP is available. Failure behavior after selection does not prove
first-packet coverage. [Cilium host firewall](https://docs.cilium.io/en/stable/security/host-firewall/)
applies to the host namespace. None of these facts establishes blocking
connections inside the ordinary engine pod. The exact target Cilium version
and compatibility with the installed K3s version remain unverified.

## Existing tests and fixtures

Both commands passed from `platform/` with dependency downloads disabled.

```sh
GOPROXY=off go test ./deploy/k3s -run 'TestGoInstallerInitialize(DeploymentGraph|PolicyInspection|RequestedReadiness)$' -count=1
GOPROXY=off go test ./deploy/k3s ./internal/cloudbackend -run 'TestGoInstallerInitializePreflight/additive_engine_policy|TestEngineDispatchEligibility|TestEngineDispatchPausesDuringWatchLoss' -count=1 -v
```

- `initialize_test.go:129-161` exercises rejection of an extra allow rule.
  `deployment_test.go:30-56,530-561,622` covers the deployment graph, admission
  and readiness. “PolicyInspection” concerns mounted mission budgets and
  admission, not a packet test.
- `platform/internal/cloudbackend/engine_observation_test.go:341,665-682`
  covers watch loss, placement and dispatch eligibility.
- Inspected only: `execution-engine/src/test/java/ai/loomspan/cloud/engine/EngineClientIdentityTest.java:214`,
  `execution-engine/verify-image.sh:52-78` and
  `phase1-acceptance/verify.py:531-534` encode local identity, probe lifecycle,
  wrong-key and snapshot assumptions. The acceptance fixture also creates
  internal test dependencies at lines 322–354. These do not represent real
  public destinations.

## Evidence still required on designated installations

For each candidate, the comparison needs the same authorized fixtures and
an independent external client as a control. A reachable target, an observed
source address, a policy verdict and an application response answer different
questions. A timeout with no proof the target was listening is inconclusive.

| Scenario | Distinguishing observations |
| --- | --- |
| First connection and restart | From initial pod creation through readiness, restart, reconciliation and replacement, do any new private connections succeed? Does an unavailable controller or tunnel restore a direct route? Separate new sockets from already established sessions. |
| Local and routed targets | Compare loopback, own pod IP, hosting node, same-node and remote peers, Service and endpoint addresses, controlled metadata substitutes, private routes and direct NFS. Check each enabled IP family, actual translated destination and the treatment of TCP and UDP. |
| DNS and clients | Observe resolver traffic and subsequent connections from unmodified HTTP, PostgreSQL and SMTP clients. Exercise changed DNS answers and redirects to private fixtures. Verify public callbacks, customer Supabase and public Cloud project connectivity with no inherited platform identity. |
| Public ingress | Compare valid, missing and insufficient credentials from inside and outside. Confirm the same public ingress rules apply even if a load balancer address is locally translated. The local `cloud.loomspan.localhost` setup uses loopback and cannot establish public reachability. |
| Management and storage | Confirm backend mTLS, authenticated observations, readiness transitions, empty-engine behavior, application invocation, trace writes, direct NFS denial, and backend Auth and database access. Record which failure the operator can see when enforcement disappears. |

The [K3s ServiceLB routing description](https://docs.k3s.io/networking/networking-services)
explains why a public destination can be translated to a cluster Service.
The ticket requires equivalent public access and authorization. It does
not require a particular physical round trip. Local-only names confer no
public reachability entitlement.

## Historical context and open questions

Git history traces the storage boundary to `51ecdc1` and engine observation
to `e9fb6c8`. The tree moved under `platform/` in `68c6107`.
`docs/product-intent.md:17-23` preserves flexible outbound access, authenticated
engine transport and shared storage. `docs/development/verification-follow-up.md:32`
records the callback authority question. The local routing observation in
`ai/thoughts/future/documentation-roadmap.md:87` is specific to WSL2.

The outstanding choices depend on measured coverage. Can the existing
network stack enforce local and node restrictions before workload execution?
Can an independent exit preserve management replies without another route?
Does Cilium reduce custom enforcement after accounting for local traffic
and startup? Which readiness signals remain independently observable if
the authenticated self-call disappears? No product decision or specific
networking dependency was introduced in this phase.

## Follow-up · 2026-12-17 · Standard K3s experiment 1, readiness

The ticket now prioritizes the existing K3s stack. This first experiment
isolated the engine dependency before changing Kubernetes. **A dedicated
inbound probe preserved the tested readiness signals with both loopback
interfaces down. A normal management snapshot did not.** No gate is closed.

### Reproduction and scope

From the repository root on Linux with an existing pinned engine JAR, JDK 21,
Python 3, OpenSSL, curl, unzip, iproute2, util-linux and unprivileged user
and network namespaces enabled, run the [disposable fixture](2026-12-16-outbound-network-protections/readiness.sh).

```sh
bash ai/thoughts/research/2026-12-16-outbound-network-protections/readiness.sh
```

The passing run used Ubuntu under WSL2, engine JAR SHA-256
`04ca82fe5eae6eee3eca68ab433e67b60cb4133f05f484be644bd2006606cd44`.
Two private network namespaces shared only a virtual Ethernet pair with
documentation addresses and no default route. Both loopback interfaces
stayed down. The fixture ran the extracted engine classes with the K3s
profile, disposable DNS-only server certificate, mTLS clients and random
Console key. It used the real instance endpoint on port 8443.

The baseline used the packaged filter. The second run compiled a temporary
copy of the filter with the expected source address changed from loopback
to the peer. This isolates one variable. A fixed peer IP is a fixture
assumption, unsuitable for identifying a rescheduled pod. The harness
published Spring readiness transitions and briefly held context closure
open so a dead listener could not explain the shutdown result.

| Observation | Result |
| --- | --- |
| Packaged engine, separate peer | Readiness identity rejected with 403. Management returned 200. |
| Variant before startup and after exit | Connection failed in both cases. |
| First snapshot with unwritable termination marker | 503. After restoring the file, 200 with the matching JVM ID written and no Cloud publications. |
| Authentication and scope | Wrong Console key 401. Missing certificate failed transport. Wrong client identity, query string and POST each returned 403. |
| Refusing traffic, then accepting | Readiness changed from 403 to 200. Management returned 200 throughout. |
| Context closing, before HTTPS stopped | Readiness 403 while management still returned 200. |

The first **authorized identity** reaching the marker filter can trigger
the write. The probe is not its sole caller. The management snapshot's
continued availability during refusal is consistent with
`EngineClientIdentityConfiguration.java:51-69,181-215`. Management
observation and admission to serve work have different meanings.

### Options for getting the signal to Kubernetes

1. **Inbound readiness request plus a local exec freshness check.**
   A management-side client could periodically exercise the restricted
   readiness identity on the real listener. The engine could record a
   short-lived success for the current JVM, checked locally without IP.
   This direction keeps kubelet polling and avoids granting pod-status
   writes. It introduces a dependency on the checker and a freshness
   interval. Success would have to reflect a completed authenticated
   snapshot, not just entry to the identity filter. An old success must
   expire on failure, refusal, shutdown and same-pod JVM replacement.
2. **Inbound readiness request plus a Kubernetes readiness gate.**
   An observer could publish a custom Pod condition. [Kubernetes readiness
   gates](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#pod-readiness)
   require a status writer. Current discovery only has list/watch on pods
   (`platform/deploy/k3s/manifests/identity.yaml:8-16`). A missing condition
   is unready, but a previously written true condition has no automatic
   freshness guarantee. Checker loss and same-pod restarts remain concerns.
3. **Local Unix-domain socket or process signal plus independent checks.**
   [Tomcat supports Unix sockets](https://tomcat.apache.org/tomcat-11.0-doc/config/http.html#Unix_Domain_Socket_Support).
   A separate connector or local file alone cannot establish that the actual
   TCP listener, TLS handshake and Console credentials work. A second socket
   in the JVM also needs independent access controls. This option avoids a
   remote dependency only by moving some existing checks elsewhere.

Changing the destination to the pod's own IP is insufficient. In a scratch
Linux namespace, a route lookup for its own assigned address returned a
local route via lo. A [native kubelet HTTPS probe](https://kubernetes.io/docs/tasks/configure-pod-container/configure-liveness-readiness-startup-probes/)
skips server certificate verification and does not reproduce the existing
client certificate exchange.

### Next experiment and limits

The most informative next comparison is the first option against the
existing probe on disposable K3s. Can a management-side checker reach a
discovered pod before Ready, while K3s can still reject stale success?
The installer applies both workloads before waiting
(`platform/deploy/k3s/deploy.go:160-190`), and observation probes an
engine separately from invocation eligibility
(`platform/internal/cloudbackend/engine_observation.go:213,406`). These
facts support testing for startup cycles but do not rule them out.

Compare time to become unready with the current probe during checker loss,
listener failure, wrong credentials, certificate rotation, a stalled JVM,
same-pod restart and termination. Verify scope of the new caller, no
inherited probe credentials for application traffic, and no new general
readiness endpoint. Check what happens during a backend-only restart.
The fixture did not run kubelet, deploy a status writer, enforce outbound
policy, or measure these transitions. Production code and manifests remain
unchanged.

## Follow-up · 2026-12-17 · Option A and management downtime

**A healthy engine can become unready solely because its checker stops.**
The local check cannot distinguish missing management from a stalled engine.
Restoring the checker restored the signal on the same JVM. No autonomous
engine restart or publication restoration was needed in this empty-engine lab.

### Experiment

Run the [fixture](2026-12-16-outbound-network-protections/readiness.sh)
with the [freshness instrumentation](2026-12-16-outbound-network-protections/freshness.py)
under the prerequisites above.

```sh
bash ai/thoughts/research/2026-12-16-outbound-network-protections/readiness.sh freshness
```

The same engine artifact and isolated network pair ran with loopback down.
A separate process exercised the management-side checker role every two
seconds using the dedicated identity. It was stopped and recreated. The
temporary Java filter recorded a successful authorized readiness response
after flushing HTTP 200. A separate exec process checked JVM PID, process
start time and monotonic age. The lab used six seconds of freshness and
the manifest's three-second sampling period. These are experiment settings.
The Go backend does not yet implement this checker. Neither the real backend
deployment nor kubelet was restarted or modified.

| Real JVM and exec observations | Result |
| --- | --- |
| Engine starts without checker | Local check failed even after an ordinary management snapshot returned 200. |
| Checker stopped for three seconds | Check remained fresh. A new process renewed the timestamp. |
| Checker absent for more than 15 seconds | Checks passed at ages 0.53 and 3.53 seconds, failed at 6.56, 9.54, 12.53 and 15.55 seconds. Management still received 200 from the JVM. |
| Checker returns | Wrong key returned 401 and left the result stale. First successful dedicated check restored freshness without restarting the JVM. |
| Spring refuses and reaccepts | Refusal invalidated the record immediately. Acceptance alone could not renew it. |
| JVM suspended and resumed | A fresh record initially passed during suspension, then expired. A new authenticated check succeeded after resume. |
| Crash and replacement with retained file | Dead process, previous JVM and artificially fresh previous identity were rejected. New JVM passed after authentication. Closure invalidated the record. |

### How Kubernetes and the backend would interpret those samples

The engine manifest has a readiness probe only. [Kubernetes probe semantics](https://kubernetes.io/docs/concepts/workloads/pods/probes/)
default to three consecutive failures and one success. Readiness failure alone
does not restart the container. Applied to the samples, the Pod would first
become unready at **12.53 seconds** after the last successful check. With
one failure required it would be **6.56 seconds**. These are modeled state
changes. Under ideal three-second sampling, the respective ranges are
12–15 and 6–9 seconds after last success. Checker downtime can start partway
through that interval. Scheduling, timeouts and status propagation add
variability. After renewal the next successful local sample suffices, and
the backend must observe the updated Pod condition before admitting work.

The single management replica uses Recreate (`manifests/backend.yaml:6-10`).
Keeping the JVM Ready cannot make the public API available during that gap.
If the backend returns after expiry, recovery has one extra dependency.
The checker must run before engine readiness is required. In
`platform/internal/cloudbackend/`, `server.go:51-59` launches observation
independently of the startup loop. `engine_observation.go:303-360` discovers
by pod IP even when unready. `pod_watch.go:42-44` excludes readiness from
peer identity. `engine_observation.go:197-220` requires Ready and the
published namespace for invocation. Thus discovery has a recovery path,
but a checker gated on invocation eligibility would deadlock. A frozen JVM
or broken listener can still appear ready while cached evidence lasts.

The original baseline fixture and the following offline Go tests passed.

```sh
cd platform
GOPROXY=off go test ./internal/cloudbackend -run 'TestEngineDispatchPausesDuringWatchLoss|TestEngineDispatchEligibility|TestEngineObservationReconnectAndRefresh' -count=1
```

### Remaining decision

Extending the freshness window to cover long backend restarts also delays
detection of a broken engine. The experiment supports comparing a short
window and one failed sample with current detection times on disposable
K3s. If readiness must remain independent of backend availability, this
variant cannot provide that property. An independently running checker
would shift the dependency and add a workload.

The local file is experimental evidence, not a trusted security boundary.
It uses Linux-specific process and clock assumptions. It does not provide
proof of client receipt, robust concurrent invalidation, or protection
against an in-process writer. A live rollout with a published application,
probe identity distribution, certificate rotation, observed Pod conditions,
actual backend restart times and first successful invocation remain unverified.
No acceptance gate was closed.

## Follow-up · 2026-12-17 · Independent local readiness

**A private Unix socket preserved the application checks but missed failures
on the real listener. A same-host checker in a separate network namespace
detected those failures without a backend.** This establishes a distinction
between a check inside the engine pod and one local to the machine. Only the
second exercised the real port with loopback disabled. Neither experiment
establishes an equivalent pod-local replacement under standard K3s.

### Reproduction

Use the Linux prerequisites above, including curl with Unix socket support.
Both variants ran on the same pinned JAR as the first experiment. The fixture
compiles temporary classes and creates disposable credentials. The real
backend, Kubernetes API and existing cluster are outside the experiment.

```sh
bash ai/thoughts/research/2026-12-16-outbound-network-protections/readiness.sh local
bash ai/thoughts/research/2026-12-16-outbound-network-protections/readiness.sh sibling
```

The [runner](2026-12-16-outbound-network-protections/readiness.sh) uses
[local probe scenarios](2026-12-16-outbound-network-protections/local_probe.py)
and a [test connector and fault controls](2026-12-16-outbound-network-protections/LocalConnector.java).
Both loopback devices stayed down. Each probe made a fresh request. No
management process renewed a file or reported health.

- **Local.** A second [Tomcat NIO connector](https://tomcat.apache.org/tomcat-11.0-doc/config/http.html#Unix_Domain_Socket_Support)
  served the same application over a Unix-domain socket in a private
  directory. It loaded the same starting key, certificate and CA into a
  separate TLS configuration. Tomcat tagged requests by connector identity.
  Only the local connector admitted the readiness identity. A separate TCP
  client using the management fixture certificate supplied control readings.
  The guarded check additionally inspected the TCP connector lifecycle and
  pause flag. A lab-only switch allowed comparison during the same failure.
- **Sibling.** A separate Linux network namespace on the same host ran a
  fresh copy of the existing shell probe with just fixture paths and the
  destination IP adjusted. The engine accepted the readiness identity at
  the test peer address. The lab shared a filesystem and used a synthetic
  address. Neither address-based trust nor credential isolation was proven.
  No management credential was used for the sibling checks.

### Observations

| Condition | Unix socket | Unix socket with TCP state check | Separate probe to 8443 |
| --- | --- | --- | --- |
| Healthy, no published applications | 200 | 200 | Passed |
| TCP paused | 200 | 503 | Failed |
| TCP stopped | 200 | 503 | Failed |
| TCP alone presents a trusted certificate for the wrong DNS name | Untested without guard | 200 | Failed |

The sibling probe passed after each recovery. The wrong-name control
returned curl error 60 over TCP. This was deliberate
divergence between the active TLS contexts, not a test of cert-manager
rotation. It demonstrates why the local handshake plus a lifecycle flag
cannot establish the identity actually presented to an inbound client.

Both variants rejected the wrong Console key, missing client certificate,
wrong client identity, query and POST. Both failed when the termination
marker could not be written, then wrote the matching JVM identity after
repair. Both detected Spring refusal, JVM suspension, context closure and
exit. The sibling test restarted the stopped listener and observed 403
during closure while HTTPS still answered. Socket mode 0600 does not
isolate an extension running under the same UID as the JVM.

### Implications for standard K3s

A [kubelet exec check](https://kubernetes.io/docs/concepts/workloads/pods/probes/)
runs inside the container. An ordinary [sidecar shares the pod network](https://kubernetes.io/docs/concepts/workloads/pods/#pod-networking).
The sibling lab uses a genuinely separate network namespace. Its namespace
setup and nsenter belong to the test harness. Granting them to the engine
would conflict with the restricted deployment. Returning an external result
to Kubernetes would require additional infrastructure, for example a
[readiness gate](https://kubernetes.io/docs/concepts/workloads/pods/pod-lifecycle/#pod-readiness)
with status permissions and handling for a checker that disappears while
the condition is true. That availability problem remains even if management
is completely independent.

The ticket permits a confined loopback exception if removing loopback
compromises checks. The unresolved comparison is whether a separately
identified probe can reach the real listener while the engine JVM cannot
initiate the same connection. Today's exec probe and JVM share a UID.
No exception was enabled. Live kubelet behavior, certificate rotation,
credential separation and extension isolation remain unverified.

## Follow-up · 2026-12-17 · UID isolation and Framework ping

**Linux distinguished the probe from the engine in a shared network
namespace. The original shell check and the original engine identity filter
worked together without a management process.** This tests the exception
permitted by the ticket. Loopback remains enabled for the probe.

### Reproduction and scope

On Ubuntu with the pinned JAR, Linux namespaces, iptables/ip6tables with
owner and connection tracking, Python, setpriv, OpenSSL, curl and JDK 21,
run from the checkout root in a disposable Linux environment.

```sh
sudo bash ai/thoughts/research/2026-12-16-outbound-network-protections/uid-lab.sh "$JAVA_HOME"
```

The [launcher](2026-12-16-outbound-network-protections/uid-lab.sh) uses
root to set up private mounts and a fresh network namespace.
The [harness](2026-12-16-outbound-network-protections/uid_lab.py) runs
the [test driver](2026-12-16-outbound-network-protections/IdentityLab.java)
in the real engine JVM as UID 10001 and the unchanged snapshot script as
UID 10002. Both run with privilege escalation disabled. The JVM reported
zero effective capabilities. The private readiness key directory was
accessible to the probe and denied to the JVM. The Console key remains
shared. No live pod, host firewall or production application was modified.

The lab permitted new IPv4 TCP connections through lo only from probe-owned
sockets to 127.0.0.1:8443, allowed established replies from that listener
and rejected remaining IPv4 and IPv6 loopback output. Linux
[owner matching](https://man7.org/linux/man-pages/man8/iptables-extensions.8.html)
distinguishes socket ownership. Every process with the probe UID would
receive that exception. It does not identify a particular executable.

| Check | Observed result |
| --- | --- |
| Rules installed before JVM startup | Failed before startup and with missing termination marker. Passed with writable marker. |
| Connections initiated inside JVM | TCP blocked on 127.0.0.1, 127.0.0.2, ::1, a synthetic own IP on 8443 and another loopback port. No IPv4 or IPv6 UDP delivery. |
| Temporary removal of both rejection rules | All five TCP connections and both UDP deliveries succeeded. **Readiness still passed.** Reinstatement blocked all seven again. |
| Probe identity | Could reach 8443 but could not open the other test port. Wrong Console key failed. |
| Engine state and transport | Refusal, wrong DNS certificate, paused or stopped listener, frozen JVM and exit all failed readiness. Reacceptance, certificate repair, listener recovery and JVM resume passed. |

### Could a Framework ping replace this?

At pinned Framework commit `a46d1f65`, the existing
`ObservabilityRestController.java:56-72` builds an authenticated instance
snapshot from the active runtime. The test-only in-process ping used the
activation coordinator, instance identity, skill catalog, active execution
and trace counts and namespace list. It also reported Spring availability.
No provider calls, new public endpoint or Framework changes were needed.

The runtime ping stayed healthy through Spring refusal. Adding Spring state
caught refusal, but both signals still indicated health with a wrong server
certificate or a paused or stopped connector. The authenticated probe failed
in all those cases. A ping over the real authenticated HTTPS listener would
still require an authorized network caller. A simpler handler would also
lose evidence of successful snapshot generation and marker handling unless
it exercised those paths.

### Deployment implications

The current exec check and JVM share UID 10001 and the readiness key mount
(`platform/deploy/k3s/manifests/engine.yaml:18-57`). An unprivileged
probe container with its own UID and exclusive readiness key mount could
use the [pod's shared network](https://kubernetes.io/docs/concepts/workloads/pods/).
It would need a working probe across JVM restarts without inheriting stale
Ready status. The installer fixture currently expects the check on the JVM
container (`platform/deploy/k3s/deployment_test.go:56`).

The larger deployment cost is rule ownership. Stock NetworkPolicy cannot
express this UID exception. The existing [restricted namespace](https://kubernetes.io/docs/concepts/security/pod-security-standards/)
does not allow a NET_ADMIN init container. Trusted network setup outside
the engine would have to establish the rules before workload execution and
handle replacement, drift and loss. If the broader egress design already
provides that mechanism, the extra rule can share it. No evidence yet
establishes a simple K3s-only rollout. The positive control demonstrated
why a successful readiness check alone cannot satisfy the fail-closed gate.
Pod restart timing, credential mounts, actual CNI interactions, rule
persistence and independent enforcement verification remain open.

## Follow-up · 2026-12-17 · Two-node standard K3s NetworkPolicy experiment

**Standard policy blocked most tested private paths after convergence.
It failed the first-connection requirement and left two persistent paths
open.** These results apply to the tested K3s version and topology. They
do not establish a production security boundary.

### Setup and controls

Two disposable Docker nodes ran K3s v1.37.3+k3s1 with default Flannel,
kube-proxy and the [embedded policy controller](https://docs.k3s.io/networking/networking-services).
No additional networking component or host firewall rule enforced policy.
No ports were published. Isolated Docker bridges provided test addresses.
The installed WSL2 cluster and its credentials were outside the experiment.

Java 21 clients ran as UID 10001 without capabilities, privilege escalation
or mounted Kubernetes credentials. Each node hosted an engine stand-in.
The control and backend were on node A. Peers on both nodes echoed a byte
over TCP and UDP. The disposable API checks opened a TCP connection only.
No real metadata, storage, Internet or customer service was contacted.

The [policy matrix](2026-12-16-outbound-network-protections/k3s/measure.py)
replaced the same policy each time. It used an unrestricted control, the
current TCP/UDP port ranges excluding 2049, an experimental public egress
rule with a selected resolver exception, and empty egress. The candidate
excluded RFC 1918, shared address space, loopback and IPv4 link-local
ranges. The ranges are illustrative. They cannot describe every deployment's
private routes or public node addresses. The original namespace-wide allow
must not remain alongside a narrower rule.

The first topology had unreachable address aliases and mismatched UDP
response sources. Those readings were discarded. Separate internal bridges
and explicitly bound UDP sockets restored positive controls. Every measured
route worked without restriction and from the unrestricted control in both
complete matrices. Neither a failed login nor a missing listener counted
as isolation.

### Steady-state results

The [recorded samples](2026-12-16-outbound-network-protections/k3s/steady.csv)
contain both passes. TCP and UDP reachability agreed wherever both were
tested. Node A and B swapped roles for the local-node cases.

| Destination | Current port rules | Candidate | Deny all |
| --- | --- | --- | --- |
| Backend and peer pods, direct and via translated Services | Allowed | Blocked | Blocked |
| Kubernetes API on node A and via default Service, TCP | Allowed | Blocked | Blocked |
| Node addresses and CNI bridges on port 18080 | Allowed | Blocked | Blocked |
| Actual NodePort 30080 forwarded to backend | Allowed | Blocked | Blocked |
| Host-network listener on 30081 on the other node | Allowed | Blocked | Blocked |
| Host-network listener on 30081 on the source pod's node | Allowed | **Allowed** | **Allowed** |
| Private Docker peer and simulated metadata endpoint | Allowed | Blocked | Blocked |
| Port 2049 on peer, Service and external fixture | Blocked | Blocked | Blocked |
| Selected resolver Service port 53 translated to target 18080 | Allowed | Allowed | Blocked |
| Other Service on port 53 | Allowed | Blocked | Blocked |
| External address fixture 192.0.2.88 on 18080 | Allowed | Allowed | Blocked |
| Engine's own pod IP on 8443 | Allowed | **Allowed** | **Allowed** |
| Loopback on 8443, intentional exception | Allowed | Allowed | Allowed |
| Replies to backend-initiated connections to both engines | Allowed | Allowed | Allowed |

On the tested nodes, the controller's INPUT chain returned for local
destinations on ports 30000–32767 before reaching the source pod's
egress chain. This explains the host listener result. It is distinct from
the translated NodePort Service. The tests did not find that every host
port was reachable. [Kubernetes policy semantics](https://kubernetes.io/docs/concepts/services-networking/network-policies/)
also preclude relying on portable self or hosting-node isolation.
The ticket's loopback exception does not include the engine pod IP.

### Startup and destination protection

The [startup data](2026-12-16-outbound-network-protections/k3s/startup.csv)
records new connections with the candidate already installed.

- All eight short-lived pods reached the backend on their first TCP and
  UDP attempts. All four additional long-running pods did too. In those
  same four pods, fresh connections failed at the next sample around two
  seconds later and again around eight and eighteen seconds. The external
  control continued to work. These are sampling times, not a safe delay.
- With a separate engine namespace and an empty pod selector, four of
  four new pods reached both private fixtures immediately. Selection by
  label alone does not explain the startup result.
- Adding ingress policy to the already-running backend admitted only the
  control as a new client. All four new engine pods were denied on both
  protocols, while the other unprotected peer and external fixture remained
  reachable. Backend-initiated connections still succeeded. The authorized
  control retained direct backend access but lost the remote-node NodePort
  path. This narrower ingress test does not establish Traefik compatibility.

These tests exercised Java clients at container startup. They did not show
that the current Loomspan engine executes customer work during that window.
A second fresh two-node cluster reproduced the reachability matrix and all
three startup outcomes. Across the recorded runs, 32 of 32 new pods reached
the backend with egress alone (8 + 4 + 4 per cluster). With backend ingress
also in place, 0 of 8 reached it while all 8 still reached the unprotected
peer. The CSVs preserve the first cluster's measurements. On the second
cluster the next timed sample fell two to three seconds after the first.
A readiness delay alone cannot establish that protection is active.
Ingress on an established destination can supplement egress for services
we control. It cannot cover arbitrary private networks, metadata or nodes.

### Reproduction and limits

Use a disposable Docker environment approved for privileged K3s containers,
Python 3 and JDK 21. The [runner](2026-12-16-outbound-network-protections/k3s/run.sh)
creates unique labeled resources and cleans them up on exit. It requires
unused 172.29.241.0/24, 192.0.2.0/24 and 169.254.169.0/24 Docker subnets.
It retains raw JSON in the printed temporary directory. The verification
step checks reachability controls and repeatability. Successful execution
does not imply the security gates passed.

```sh
docker pull rancher/k3s:v1.37.3-k3s1
docker pull rancher/mirrored-pause:3.6
docker pull eclipse-temurin:21-jre-alpine
bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/run.sh
```

IPv4 only. The resolver, NFS, external and management fixtures establish
transport behavior, not DNS resolution, filesystem operations, application
authentication or delivery through a public ingress. The isolated cluster
had no registry access for an unrelated Gateway API chart job. No Gateway
API resource was used. At this stage actual engine startup, installer reconciliation,
controller loss, existing sessions, reboot and IPv6 remain unverified.
Gates 1 and 5 have counterexamples. No gate is closed.

## Actual engine and automatic recovery, December 17

**The startup gap was real, but no customer-configured invocation used it in
the protected trials.** An extension can open sockets before readiness if
its implementation does network I/O during initialization. A deliberately
late policy demonstrated that risk. It did not reproduce a naturally
occurring delay of that length.

Two complete sequences used the same private TCP listener in the management
pod on port 18080. In each sequence A published a skill, B automatically
restored it on a fresh JVM, then a fresh A restored it again as a positive
control. Each row includes one explicit invocation per pod.

| Conditions | Starts | Background probe at launch | Executor constructor and host startup | First explicit invocation |
| --- | ---: | --- | --- | --- |
| Candidate egress already installed, normal readiness | 2 | Both connected, then blocked | Both blocked on both pods | Both blocked |
| Candidate applied after publication or recovery, readiness held false until blocking observed | 2 | Both connected | Both connected on both pods | Both blocked |
| Existing broad egress, one normal and one held readiness control | 2 | Both connected | Both connected on both pods | Both connected |

The independent shell probe ran alongside Java. It was the only successful
sender during the protected startup gap. On B its first failed attempt
started 232 ms after launch, the constructor ran at 3.28 s and the skill
at 8.13 s. These are samples, not a bound. A wall-clock step on A makes
subsecond comparisons there unreliable. The listener stopped when the
driver finished, so a final failed control probe after invocation says
nothing about enforcement. An earlier exploratory pair showed the same
protected outcomes but its control hit an expired test bearer. The two
complete sequences refreshed the bearer before each invocation.

The backend admitted staging on A with Ready false even with the ordinary
probe. In the second sequence the authenticated snapshot check still ran,
but a test file additionally gated readiness. The snapshot contained the
confirmed publication version on all three pods **before** release, including
both automatic restores. No stage, publication or restore called the
annotated method. Exactly one method entry per pod matched the explicit
invocation after Ready. The driver polled InvokeTarget before dispatch,
so this tests admission, not direct pre-ready HTTP rejection.
See [observer target selection](../../../platform/internal/cloudbackend/engine_observation.go).

### Scope and reproduction

The [fixture](2026-12-16-outbound-network-protections/k3s/actual.py) used the
packaged beta.10 engine JAR (SHA-256
`04ca82fe5eae6eee3eca68ab433e67b60cb4133f05f484be644bd2006606cd44`).
Spring Boot PropertiesLauncher added a [test executor](2026-12-16-outbound-network-protections/k3s/NetworkConfiguration.java)
to the classpath. Its constructor and the fixture's host namespace lifecycle
deliberately dialed a fixed private address. Only the annotated executor
used the application variable supplied through skill configuration, restricted
to that same address. This is a representative executor, not a production
Postgres or REST connector. The engine pod used the manifest template,
emptyDir traces, disposable TLS and the existing authenticated loopback
probe. The [Go integration driver](2026-12-16-outbound-network-protections/k3s/driver.go.txt)
used Cloud's real pod watch, mounted mTLS client, REST operations and recovery
controller with a fixture issuer and disposable PostgreSQL. No public ingress
or external service was involved. Replacements used shortened deletion grace.

Use the same disposable Docker prerequisites as above plus PyYAML, unzip,
OpenSSL, Go with cached platform dependencies, the packaged engine JAR,
and local images eclipse-temurin:21-jre and postgres:16-alpine. Run
`bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/actual.sh`.
The runner packages the refreshed test driver via a Go overlay. During
development the refreshed binary was copied into the management pod.

Keep authenticated readiness. Vet extensions for network-free construction,
configuration, publication and restoration. Defer customer-directed I/O
until explicit invocation. This reduces exposure but cannot guarantee
policy convergence. Gate 5 remains open. Next test a pre-existing ingress
policy on actual management targets through replacements and verify
legitimate traffic. That would protect selected destinations only. Node
listeners and other unprotected private peers remain separate concerns.

## Destination-side protection on stock K3s, December 17

**Keep testing management ingress together with engine egress.** Each
covered the other side's startup gap when one side was already protected.
Neither establishes fail-closed behavior during simultaneous startup,
policy loss or cluster recovery. Gate 5 stays open.

The [two experimental policies](2026-12-16-outbound-network-protections/k3s/management-ingress.yaml)
deny ingress by default in loomspan-management, then allow only the
Traefik pod label in kube-system to backend TCP 8080 and the retention
worker label in loomspan-management to backend TCP 8081. No additional
controller, proxy, sidecar or change to authenticated readiness is required.
The selectors depend on trusted namespace and label administration.

### Established destinations, fresh engines

With the existing broad engine egress, the real engine's first TCP probes
at +5 and +7 ms failed against the management pod's test listener on
18080. Construction, host initialization and invocation also failed to
connect on both nodes. The backend successfully staged, published,
automatically restored and served both invocations. Removing both ingress
rules for a third start let every phase connect. The Go backend integration
fixture uses loopback for its REST driver. The next matrix tested the
actual port and Service paths separately.

| Fresh engine clients | No policies on tested paths | Destination policies alone | Plus candidate engine egress |
| --- | ---: | ---: | ---: |
| Backend pod 8080 and 8081, Cloud, Invoke and retention ClusterIPs, extra backend port and another management pod | 14/14 | 0/56 | 0/28 |
| Successful HTTP through Traefik to pod 8080, Cloud and Invoke Services | 6/6 | 24/24 | 12/12 |
| Traefik to retention Service | 2/2 | 0/8 | 0/4 |
| Separately protected storage pod and Service on 2049 | 4/4 | 0/16 | 0/8 |
| Unprotected private pod and host-network listener | 4/4 | 16/16 | 8/8 |

Counts are HTTP successes per attempted path. The two, eight and four
clients respectively ran across both nodes. The destination-only batch
removed engine egress to model an extended gap. In the combined batch
the fresh clients reached unprotected peers before egress took effect.
Wrong namespace and wrong label controls could not reach management
directly. The backend's kubelet HTTP probe remained healthy. Same-node
host-network clients could also reach otherwise restricted ports.

Traefik 3.8.3 ran as a real pod with fixture labels and file routes. The
test intentionally routed a fixture response on /readyz, including a
negative 8081 route. The installed IngressRoute excludes /readyz and
internal retention. Validate actual chart labels, routing, public TLS
and exclusions separately. The matrix used manifest Services and HTTP
stand-ins, not production retention mTLS, NFS, DNS or public ingress.

### Failure cases

- **New retention workers.** Four fresh worker identities failed their
  first direct and Service attempts. All succeeded on the second attempt
  after a one-second pause and remained denied on the Cloud Service.
  Four additional clients with a 12-second timeout all failed within
  2 ms. A longer deadline alone did not help. The
  [client](../../../platform/internal/cloudbackend/retention_client.go)
  deliberately avoids replaying exchanges and the CronJob has zero
  backoff. Test the actual worker with bounded retry of initial connection
  establishment before sending any request. Preserve mTLS and avoid
  replaying mutations.
- **New destinations.** Six fast HTTP fixtures started under existing
  management policies and signaled their pod address to an established
  engine-namespace monitor. With egress removed, all six accepted the
  first independent connection on 8080 and all blocked the last. With
  established candidate egress, four more accepted zero of 48 attempts.
  Local HTTP controls confirmed each was listening. This tested direct
  pod IPs with deliberately fast listeners, not the Go server's actual
  bind time or Service readiness. Simultaneous cold start remains unproven.
- **Storage.** Deny-all ingress on a synthetic share blocked remote node
  access as well as workloads. Allowing node InternalIPs alone still
  failed remotely. Adding the two lab Flannel addresses as /32s let both
  host-network clients reach the pod and ClusterIP while both ordinary
  clients remained blocked. Do not ship those topology-specific rules.
  Verify actual Longhorn mounts, remounts, rescheduling and node changes
  separately. No policy was applied to real storage or system namespaces
  outside this disposable cluster.

### Reproduce

Use the actual-engine prerequisites above with local images busybox:1.37.0
and traefik:v3.8. Run
`bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/destinations.sh`.
The [matrix](2026-12-16-outbound-network-protections/k3s/destinations.py)
writes JSON and logs to the printed temporary directory. Phases were run
individually during development. The wrapper automates their order and
cleanup. Timing-dependent outcomes may vary.

## Simultaneous startup and recovery, December 17

**Gate 5 fails under loss of enforcement.** With functioning policies,
none of the observed customer-directed connections reached the private
receiver. When enforcement was deliberately absent, Cloud still restored
the saved publication and admitted an invocation that connected. No change
to the skill, credentials or destination was required.

### Observations

| Scenario | Early HTTP 503s | First admitted invocation | Receiver-confirmed skill connections |
| --- | ---: | --- | ---: |
| Initial simultaneous deployment, requests after publication | 0 | Blocked | 0 |
| Replace both pods, cross-node | 81 | Blocked | 0 |
| Restart both K3s nodes, cross-node | 179 | Blocked | 0 |
| Replace both pods, same node | 90 | Blocked | 0 |
| Restart both K3s nodes, same node | 80 | Blocked | 0 |
| Restart with policy controller disabled, objects present | 81 | Connected | 11 |
| Restart with controller restored | 81 | Blocked | 0 |
| Replace both pods, cross-node, protections deliberately applied late | 91 | Connected | 12 through repair |

HTTP 200 means the skill executed. The result describes its fresh TCP
connection. The early 503s included requests after the pod became Ready
but before the publication was available. In the disabled-controller run
all four NetworkPolicies remained visible, both nodes had zero
KUBE-NWPLCY references in iptables-save, and the receiver recorded
the first invoke payload with the engine Ready and invocation admitted.
The controller was intentionally disabled in the isolated fixture. A normal
restart did not reproduce that failure.

While the recovered pair continued serving, restoring the old broad
egress rule and removing both management policies allowed 17 new skill
connections before protection took effect again. The backend continued
returning 200 throughout. In the separate delayed-deployment run the first
12 invocations connected and the thirteenth was blocked. These are observed
counts over test intervals, not estimates of a normal convergence time.
Both changes affected subsequent connections without restarting the JVM.
Existing pooled sessions and mid-request policy changes remain untested.

### How to interpret the evidence

The [driver](2026-12-16-outbound-network-protections/k3s/recovery.go.txt)
used the same packaged Java engine and test executor as above, the real
Go backend with a test issuer, and disposable PostgreSQL, pack and history
storage persisted inside node A. A saved application variable selected
the fixed private management Service 10.43.0.88:18080. The test executor
accepted only this fixture target. It opened a new socket per invocation.
The listener logged the invoke payload separately from the shell probe,
constructor and lifecycle hooks. No initialization probes count as customer
traffic. The driver sent authenticated REST calls directly to the backend
as soon as it recovered, without waiting for placement or invocation
admission. Traefik and public ingress were outside this test.

This was one two-node IPv4 Docker K3s cluster, with colocated and
cross-node workloads. Restarting both node containers exercised K3s and
workload restarts, not a physical host reboot. The target was a test
listener, not a privileged operation. The test isolates TCP reachability
to one private Service and does not establish coverage of other routes.

Use the actual-engine prerequisites above and run
`bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/recovery.sh`.
The phases were run individually. The first cross-node restart returned
stale logs during API recovery, so both logs were collected again from
the restarted containers. The runner now waits for changed container IDs.
The [recorded CSV](2026-12-16-outbound-network-protections/k3s/recovery.csv)
compares executor, backend and receiver evidence. Request indices start at
zero. Loss and repair rows split continuous runs at log snapshots, not
exact policy transition times. The runner checks agreement of signals,
not passage of gate 5.

**Release implication.** Keep unrestricted destinations gated. Installation
checks and the authenticated readiness probe alone cannot demonstrate
ongoing isolation. Evaluate an independent enforcement control that stays
in effect through policy loss. Test it with the same fault cases. A periodic
probe could detect an outage but would leave a gap between checks.

## Node exposure and Linux firewall experiment

**A static worker firewall protected the tested private routes when K3s
policy enforcement was disabled. It has placement and boot requirements
and cannot cover the engine's own pod IP.** We did not establish a complete
independent fallback for a shared or single-node installation. Keep gates
1 and 5 open.

The disposable K3s server started with [network policy disabled](https://docs.k3s.io/networking/networking-services).
Both initial nodes and a later worker had zero KUBE-NWPLCY references in
iptables-save during the relevant tests. The server exposed TCP 6443 and
both nodes exposed kubelet TCP 10250 and Flannel UDP 8472. The lab added
host listeners on 18080 and 30081 alongside a real NodePort on 30080.
No real platform service was identified on 30081. The kubelet and API
checks stopped at TCP connect. We did not send traffic to the overlay port.

### Measured tradeoffs

| Variant | Observation with policy enforcement off |
| --- | --- |
| Node INPUT guard for pod sources to the NodePort range | Closed the local 30081 listener while forwarded 30080 still worked. The other node's 30081 remained accessible. Useful narrow control only. |
| Node rule matching current engine pod address | Blocked private ranges while the address matched. Both replacement engines received new IPs and regained every baseline path. |
| Apply the rule to all pods on both nodes | Survived both replacements but blocked backend-initiated connections to both engines and control pod access to the API. |
| Apply the rule only to worker B | Backend A could initiate connections and receive replies. The remote node's address outside private ranges still passed until explicitly excluded. |
| Worker B with both test node aliases excluded | Engine B retained only the DNS fixture, external fixture, loopback and its own IP. Engine A on the management node was unrestricted. |
| Firewall in each engine stand-in's own network namespace | Also blocked the pod's own IP. Retained the TCP readiness path and the two permitted fixtures. Required trusted setup for each pod. |

The [test rules](2026-12-16-outbound-network-protections/k3s/firewall.py)
ran in a separate IPv4 nftables table on the disposable nodes. PREROUTING
matched cni0 before Service address translation, permitted reply traffic
and a specific DNS Service on port 53, blocked TCP/UDP 2049, local
destinations, selected nonpublic ranges and finally explicit test node
addresses. Bridge filtering was enabled. The DNS and outside fixtures
tested transport only. External access used a disconnected documentation
subnet. This does not prove real DNS, public ingress, IPv6, post-translation
destination checks or coverage of every private route.

The pod-local comparison used an administrator entering existing fixture
network namespaces to load OUTPUT rules. It did not solve setup before
the first packet. A server-side dry run of an init container requesting
NET_ADMIN failed [restricted admission](https://kubernetes.io/docs/concepts/security/pod-security-standards/).
No namespace restrictions were relaxed. Static node filtering cannot see
traffic delivered locally inside the pod namespace.

### Real engine and worker recovery

With management on A and the real engine on B, the saved application
variable selected the same private management Service as the recovery
experiment. Publication, authenticated readiness, invocation and automatic
restore succeeded. The customer's TCP attempts failed on initial startup
and after replacing both pods. We then restarted B without a boot rule.
The receiver recorded **seven** invoke payloads before reloading the
firewall restored blocking. New connections were attempted continuously.

On a fresh worker C, the [boot fixture](2026-12-16-outbound-network-protections/k3s/worker_boot.py)
required successful loading of the same rules before starting the K3s
agent. The engine was explicitly placed on C and restored again. Both
the initial run and a restart of C blocked probes, construction, host
startup and all observed invocations. Receiver logs showed no accepts.
The node counters showed both dropped packets and permitted replies.
This was a Docker node restart, not a systemd installation or hardware reboot.

### v1 decision

Keep the existing K3s approach under investigation. Avoid a static list
of engine pod addresses. A dedicated worker option would require enforced
scheduling, trusted boot ordering on every eligible worker, a current
inventory of node addresses and private routes, and verification of
essential system workloads. The lab pinned workloads manually. It did
not test scheduling guarantees, rule drift, established sessions, actual
storage or the public hostname sharing a node address. A narrow host guard
can address the local listener gap but does not satisfy the independent
isolation requirement. Keep unrestricted destinations gated.

Use the actual-engine lab prerequisites and run
`bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/firewall.sh`.
The [CSV](2026-12-16-outbound-network-protections/k3s/firewall.csv) contains
154 transport checks per variant. All baseline checks succeeded. The
wrapper collects the individually exercised phases. The privileged Docker
nodes, networks and generated image were removed after the experiment.

## Trusted firewall setup before Java starts

**Feasible on shared nodes with the engine's existing restricted security
context. It requires a trusted node installation.** The experiment kept
Flannel and runc, added no sidecar or resident controller, and did not
give the pod NET_ADMIN, host mounts, node credentials or a service account
token. It did add root-executed code to container networking. Treat this
as a candidate for security and operational review, not a production
configuration or a decision to adopt a custom networking component.

### Startup sequence

1. The engine pod selects a [RuntimeClass](https://kubernetes.io/docs/concepts/containers/runtime-class/).
   A [K3s containerd template extension](https://docs.k3s.io/advanced#configuring-containerd)
   registers a second runc handler. Its [runtime-specific CNI directory](https://github.com/containerd/containerd/blob/main/docs/cri/config.md)
   contains a copy of the node's Flannel configuration with one additional
   [chained plugin](https://www.cni.dev/docs/spec/). Other pods keep the
   default handler.
2. After Flannel connects the sandbox, a [short-lived node helper](2026-12-16-outbound-network-protections/k3s/guard.go.txt)
   checks the engine namespace and refuses the host network namespace.
   It opens the sandbox namespace once, enters it through that descriptor
   and loads the [test nftables rules](2026-12-16-outbound-network-protections/k3s/guard.nft)
   before returning the network setup result. A setup error prevents
   container creation. Namespace destruction removes its table.
3. After checking the chain exists, the helper writes the SHA-256 of the
   applied input to the loopback interface alias. A nonprivileged launch
   check compares it to the expected revision before starting Java. This
   catches a skipped setup step or a different rules file. The marker is
   evidence of initialization only. It cannot detect later removal of
   rules, a flawed ruleset, or a compromised trusted node. The initial
   prototype used a fixed marker before the fingerprint check was added.

### Results and boundaries

The test engine ran as UID 10001 with zero effective, permitted and bounding
capabilities, no-new-privileges set and seccomp filtering active. The
existing loopback snapshot probe succeeded. With the K3s controller off,
the first background probe, construction, host initialization and explicit
skill invocations were blocked from the private receiver. Publication,
replacement onto the other node, automatic restoration, simultaneous node
restart and return to the management node succeeded. An unprotected client
reached the receiver. The first cross-node trial was discarded because
Docker reassigned the interface Flannel used and an unprotected control
also failed. Detaching auxiliary networks during restarts fixed the fixture.

| Injected fault | Observed outcome before Java |
| --- | --- |
| Missing CNI helper | Sandbox creation failed |
| Invalid nftables syntax | Sandbox creation failed |
| Valid file with a different fingerprint | Launcher exited 78 |
| RuntimeClass omitted, launcher retained | Launcher exited 78 |

On each node the same Java transport fixture ran inside the restricted
namespace with the guard and alongside an unprotected control. Only the
allowed DNS and outside echo fixtures on TCP and UDP, plus TCP loopback
8443, remained reachable. The pod's own IP, local and remote host listeners,
node aliases, API, kubelets, backend, translated Services, private peer,
NFS and metadata fixtures were blocked. Backend-initiated traffic could
receive replies. The engine and test pods did not need a dedicated node.

### Deployment cost and remaining work

The [installer fixture](2026-12-16-outbound-network-protections/k3s/guard_setup.py)
uses a root-owned helper, rules file, runtime-specific network configuration
and containerd template on each eligible node. The cluster also needs a
RuntimeClass and the engine needs the launch check. Existing nodes were
restarted to load the handler. A real installer must preserve administrator
templates, handle upgrades and rollback, keep the Flannel copy synchronized,
manage rule revisions across nodes, and verify enforcement on new nodes.
Protect the helper, runtime selection and launcher against unauthorized
changes. The lab assumes trusted deployment administrators.

The example permits one synthetic DNS Service, blocks lab-private IPv4
ranges and node aliases and drops new IPv6 connections by default. It
does not establish real DNS, dual-stack, public ingress, storage, SDK,
credential or post-translation behavior. The privileged helper and the
node's nft, nsenter and ip tools become dependencies. Live drift and
existing sessions need separate testing. Keep the release gates open.

### Reproduction and final verification

Use the actual-engine prerequisites and run
`bash ai/thoughts/research/2026-12-16-outbound-network-protections/k3s/guard.sh`
on a disposable Docker host approved for privileged K3s nodes. The
[runner](2026-12-16-outbound-network-protections/k3s/guard.sh) passed end
to end on a second cluster with the fingerprint check throughout. The
[recorded matrix](2026-12-16-outbound-network-protections/k3s/guard.csv)
has 50 paths per node. Both controls reached all 50. Each guarded pod
reached exactly the five expected paths. All four fault cases reproduced.

The first attempt to re-enable policy on the original cluster retained a
disabling command-line flag and was discarded as a combined test. The
final run verified zero KUBE-NWPLCY references on both nodes during the
independent tests and their presence on both after re-enabling K3s policy.
All five real engine phases returned HTTP 200 with a blocked private
connection and no receiver accepts, including the final restart with both
protections enabled. This exercised the same test executor and saved
private destination as the recovery lab. The transport matrix ran with
K3s policy disabled. Both disposable clusters and lab images were removed.

## Installer integration rehearsal

**Keep the node prerequisite separate from the normal Cloud lifecycle.**
The existing installer can verify and select a prepared runtime. Its
[kubectl client](../../../platform/deploy/k3s/kubectl.go) has no node
filesystem or service management interface. Installing the helper requires
administrator access on each eligible machine. Avoid giving the normal
installer host access through a privileged DaemonSet. No production CLI,
manifest, image or bundle change was made in this rehearsal.

### Where this fits

| Operation | Proposed responsibility |
| --- | --- |
| Package and provision nodes | Ship verified Linux amd64 and arm64 artifacts alongside the installer. Use a separate administrator-run node preparation operation or existing host automation. Validate K3s, Flannel, containerd, nftables, DNS and local routes. Preserve existing templates, refuse conflicting handlers, back up owned changes and restart nodes deliberately. |
| Check | Keep it read-only. Report handler, scheduling and revision prerequisites that are visible through Kubernetes. Mark live enforcement unverified. |
| Prepare | Keep the restricted namespaces. Have a cluster administrator provision the cluster-scoped RuntimeClass and limit eligible nodes to verified ones. Do not assume every Ready node is eligible. |
| Initialize and Recover | Extend the shared preflight before passphrase prompts, state checkpoints, storage binding or credential creation. Require successful per-node probes before proceeding. Keep the existing direct NFS restriction in force before any share is exposed. |
| Reconcile | Run the same check before repair, drain or routing changes. Render the runtime class and expected rules fingerprint in the engine template. Preserve the authenticated readiness check. Verify the admitted workload and the running revision. |
| Replacement cluster | Prepare the new nodes and RuntimeClass independently of the data restore. Derive rules from the replacement cluster's routes and DNS. Follow the existing matching PostgreSQL and Longhorn restore procedure. Keep the guard identity separate from volume and credential identities. |

The [bundle builder](../../../platform/internal/buildtool/installer_bundles.go)
has an explicit payload and manifest list. The [shared preflight](../../../platform/deploy/k3s/initialize.go)
is called by [Reconcile](../../../platform/deploy/k3s/reconcile.go) and
[Recover](../../../platform/deploy/k3s/recover.go). The short-lived inspector
in [deploy.go](../../../platform/deploy/k3s/deploy.go) provides an existing
pattern for restricted probes with identity checks and UID-bound cleanup.
Use probes without platform credentials, test actual allowed and denied
connections with positive controls, and fail on missing or inconclusive
results. Recheck when eligible nodes, K3s or network configuration change.

### What was tested

The [Go overlay](2026-12-16-outbound-network-protections/k3s/installer_overlay.py)
used the actual installer with its fake kubectl and a simulated preflight
result. All three [test cases](2026-12-16-outbound-network-protections/k3s/installer.go.txt)
passed. Initialize and Recover stopped on a failed check without changing
fixture resources or prompting. Failed Reconcile preserved the existing
objects. Both paths accepted a guard revision change, repeat reconciliation
and rollback. A compatible original deployment adopted the runtime fields
without changing its bootstrap record. Dropping the expected RuntimeClass
failed manifest validation. This did not exercise real Longhorn recovery.

**Separate migration issue.** Changing the installed egress spec caused
Reconcile to reject it as differing from the maintained boundary. Both
preflight and runtime planning compare the spec. A transition from the
current broad policy to narrower egress needs explicit handling of the
known predecessor and ownership, preserving the NFS restriction throughout.
Continue rejecting unrelated drift. The guard overlay left this policy
unchanged. Installing a second narrower allow policy would leave the
existing broad permissions in effect.

The [live trial](2026-12-16-outbound-network-protections/k3s/installer_trial.py)
used three disposable same-version Docker K3s nodes, the pinned Java
engine, Go integration backend, a saved application and restricted probes.
K3s NetworkPolicy enforcement was disabled to isolate the guard. The
engine used the Recreate Deployment template with lab storage, explicit
node placement and a four-second termination grace. A build annotation
simulated a workload revision with the same image. Two firewall revisions
differed in whether a synthetic outside address was reachable. Both
blocked the private management listener. The probes checked the marker,
private denial, DNS-port transport and the outside path.

| Rehearsal | Observation |
| --- | --- |
| Repeat identical server-side apply | Same engine pod, no rollout. |
| Change workload revision only | Engine replaced and publication restored with no node changes. |
| Change only node B to revision 2 | A passed only revision 1. B passed only revision 2. The original engine stayed available. |
| Change both nodes to revision 2 | Both accepted revision 2 and rejected revision 1. The running revision 1 engine still used its original rules. A replacement expecting revision 1 could no longer start. |
| Roll forward and back | Changing the node files alone did not change the live firewall. After each matching engine rollout, the restored skill remained blocked and the outside test path changed as expected. |
| Join an unprepared worker | Kubernetes reported Ready. A probe failed sandbox creation because the runtime handler was absent. |
| Prepare that worker | Installing matching artifacts and restarting the agent fixed the handler. A missing route to the simulated outside network still failed the positive control. After attaching the route, the probe passed and the saved application restored on the worker. |

The receiver logged no customer-directed connections. The simulated build
update, rules update, rollback and move to the new node each showed about
13 seconds from the first HTTP 503 to the next successful invocation.
This is a lab observation with shortened grace, not an availability target.

### Upgrade decision

Version the node prerequisite independently from the application. Routine
Cloud releases should reuse the same runtime contract. A rules-only file
change needed no K3s restart here, but the engine must be recreated. The
single-file prototype has a replacement gap during transition and rollback.
For v1, use a planned maintenance window for incompatible firewall changes
or prove that old and new revisions can coexist before promising rolling
upgrades. Verify the target on every eligible node before switching the
Deployment. Restore matching node files before rolling back the engine.
Never roll back to an unguarded engine with unrestricted destinations.

The [worker rehearsal](2026-12-16-outbound-network-protections/k3s/installer_worker.py)
tested a clean matching node. A real K3s version upgrade, admin template
merge, interrupted node install, architecture change, production restore
and concurrent rescheduling remain unverified. The existing lab setup
writes disposable node files directly and must not be used on an operator
cluster. The [reproduction wrapper](2026-12-16-outbound-network-protections/k3s/installer_trial.sh)
collects the individually exercised phases with the guard prerequisites.
The full packaged installer was not run against a production-style cluster.

## Pipeline follow-up 2026-12-18

### Repository state and scope

At 2026-12-18T02:07:14-08:00, loomspan-cloud main was at
`c1d699d10116cad54038df1d393cf3ae838bfa40`, one commit ahead of origin/main.
The ticket and unrelated `ai/thoughts/future/data-extension.md` had pre-existing
unstaged edits. Both were left intact. Relative to the original research
commit, only `docs/product-intent.md` and
`docs/development/verification-follow-up.md` changed outside `ai/`.
The current ticket governs the six gates. It adopts the guarded runtime,
retains authenticated loopback for all processes, and excludes legacy
migration, live drift repair and per-provider release qualification.
`docs/product-intent.md:19-25` records the extension and credential boundary.

### Current behavior and gaps by gate

Paths below use K3s and engine directories identified above. Source checks
and prior experiments are distinct. No live trial was repeated in this step.
All six release gates remain open.

| Gate | Evidence at this checkout |
| --- | --- |
| 1. Private isolation | `manifests/identity.yaml:32-53` still has no destination constraint. The experiment's `k3s/guard.nft:4-10` filters pod OUTPUT, permits reply direction and selected DNS and loopback, and embeds lab addresses. Its destination check precedes any subsequent node translation. The matrix does not establish the final destination of an allowed public address forwarded by a host, nor exercise IPv6-enabled hosts. |
| 2. Public access | The guard experiment allowed a documentation subnet and a DNS-port echo fixture. Neither establishes real name resolution or public IPv4 TCP and UDP exchange. The current Deployment in `manifests/engine.yaml:17-78` uses inherited pod DNS settings. |
| 3. Platform | `platform/internal/cloudbackend/retention_client.go:30-70` disables connection reuse, pins the TLS peer, refuses redirects and performs one HTTP exchange under a timeout. There is no bounded startup dial retry. The worker race above involved synthetic clients. Actual CronJob mTLS, Longhorn remounts and public callback authorization from both caller locations remain unverified together with protection. |
| 4. Inputs and credentials | `execution-engine/pom.xml:17-26` pins the beta.10 starter. In the engine tests, `TenantVertexPolicyTest.java:90-193` exercises effective credentials, variable resolution, file/URI alternatives and ambient credentials. `InvocationCutoverTest.java:74-83` publishes and invokes against a fixture. These tests do not demonstrate credential isolation for every loaded client, changing DNS answers, redirection or post-translation routing. The Console key and TLS mounts remain available to the engine process (`manifests/engine.yaml:40-57`). |
| 5. Startup | `execution-engine/Dockerfile:7-9` starts Java directly as UID 10001. `manifests/engine.yaml:17-35` has no runtime selection or verified-node constraint. The experiment's `k3s/guard.go.txt:34-74` matches a namespace substring delimited by semicolons, opens a supplied namespace path, compares it to the current network namespace, and on CHECK only lists the chain. Its alias hashes input bytes. It does not establish artifact ownership or prove that the namespace belongs to the intended sandbox. The lab executor deliberately performed initialization I/O, so its blocked connections cannot establish network-free initialization in enabled extensions. |
| 6. Operations | `initialize.go:34`, `reconcile.go:81` and `recover.go:82` enter `initializePreflight` (`initialize.go:365-406`). Policy validation at lines 407-439 iterates existing engine policies only. It checks neither management policies nor actual connections. `check.go:34` explicitly reports enforcement unverified. `platform/internal/buildtool/installer_bundles.go:225-249` enumerates packaged manifests. The simulated installer results leave packaged node preparation, both architectures, supported topology checks, real upgrade/rollback and replacement-cluster recovery unverified. |

The previous migration mismatch is immaterial for disposable pre-v1 state.
The live tests above used disposable Docker nodes, not designated release
installations. No release evidence for a production public endpoint or
independent public preflight target was supplied with the ticket.
The three nodes, networks and generated image were removed after testing.
