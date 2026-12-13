# Phase 1 local acceptance

The runner takes a fresh application through the production Full Cloud REST
routes, the repository IngressRoute, native PostgreSQL and the pinned Java
wrapper. It compares Cloud and Java responses for the same calls and verifies
that a finalized ONERROR trace remains readable after the engine Pod changes.

## Prerequisites

- Linux or WSL2 with Python 3.13, OpenSSL and the
  [shared source build](../../../../docs/development/linux-build.md#build-and-test).
  Repeat the build after source changes. The fixture packages the shared Linux
  amd64 backend, engine JAR and Maven test classes. It checks the embedded
  browser assets and versions before starting the node.
- A local Linux Docker daemon that can run a privileged disposable K3s node
  with overlayfs and enough space for imported layers. The runner checks the
  local Docker context named `default`. Pass `--context NAME` for another local
  daemon or `--openssl PATH` to select the OpenSSL executable.
- Cached `rancher/k3s:v1.34.13-k3s1`, `traefik:v3.8.0`,
  `postgres:17-alpine` and `eclipse-temurin:21-jre`, all matching the digest
  asserted by the runner. Supply the Traefik v3.8.0 Kubernetes CRD and RBAC
  manifests with `--crds` and `--rbac` or place them under
  `platform/build/pr216-fixture/` as `traefik-crd.yaml` and `traefik-rbac.yaml`.
  The runner checks each file's SHA-256. It reads the default wrapper from
  `execution-engine/target/`. Use `--engine-jar PATH` to override it. Keep the
  matching `pinned-framework.json` and test classes beside the wrapper.

From `platform/`, obtain the two manifests if missing. The runner checks their
hashes before using them. For a build check without a privileged test node,
use `--images-only`. It removes its temporary images on exit.

```bash
mkdir -p build/pr216-fixture
base=https://raw.githubusercontent.com/traefik/traefik/v3.8.0/docs/content/reference/dynamic-configuration
curl -fsSL "$base/kubernetes-crd-definition-v1.yml" -o build/pr216-fixture/traefik-crd.yaml
curl -fsSL "$base/kubernetes-crd-rbac.yml" -o build/pr216-fixture/traefik-rbac.yaml
python3.13 -I ./deploy/k3s/phase1-acceptance/verify.py --images-only
```

For the complete disposable cluster walkthrough, run the following command.
Run one mode at a time. All examples use the default input paths.

```bash
python3.13 -I ./deploy/k3s/phase1-acceptance/verify.py
```

Run the installation timeout rollout with `--mission-timeout-rollout`. It uses
two signed private applications and the existing 33s `echo` call.

```bash
python3.13 -I ./deploy/k3s/phase1-acceptance/verify.py --mission-timeout-rollout
```

The rollout records live Traefik read and write budgets, an edit that leaves
the serving startup policy in effect, replacement Go and JVM identities,
and the disappearance of ready endpoints from the previous Invoke Service.
Fresh publications verify active timeouts after both installation restarts.
The reduction keeps the saved override and caps the new generation. The
combined closeout below verifies capping on automatic restoration and an
application Restart with a mission in flight.

Run the combined Phase 2 verification with `--phase-two-lifecycle`.

```bash
python3.13 -I ./deploy/k3s/phase1-acceptance/verify.py --phase-two-lifecycle
```

The closeout uses the same isolated node, signed REST, PostgreSQL and pinned
Java. It records the saved and active timeouts around Restart, shows how the
old generation finishes an admitted request, and checks both namespaces
after an installation restart under a lower maximum. It also verifies
reviewed selection, lost caller and Java replies, disabled admission,
operations history, and exact offline downloads. See the
[Phase 2 evidence](../../../../ai/thoughts/implementation/PR-2.2.12-verify-phase-two-lifecycle.md).

For the worked variable pack, this mode imports a test executor and inspects
the real OpenAI connection prepared in each Java generation. It binds the
worked corpus to the assigned namespace and qualifies its executor reference
to the fixture's public import. The fixture compares captured settings
before and after Restart and JVM replacement without contacting an external
provider.

Run the publication recovery checks with `--publication-recovery`. This mode
requires the compiled `MilestonePublicationEvidence` test class next to the
pinned wrapper. The mode controls one Java exchange at a time. It verifies the
exact disposable Pod and container identity before interrupting Go or Java
from inside its K3s node.

```bash
python3.13 -I ./deploy/k3s/phase1-acceptance/verify.py --publication-recovery
```

The output identifies the original receipt, latest acceptance, durable
current version and authenticated serving version at each interruption.
The mode checks that a Go interruption before the dispatch marker records a
failure, a marked interruption records `outcome_unknown`, and overlapping
Publish and Restart calls report the active receipt ID. It also interrupts Java
after it installs a candidate and before it returns a reply. The replacement JVM
restores the last durably confirmed version and the candidate's receipt stays
`outcome_unknown`. The normal walkthrough checks that the original publication
serves on the replacement engine with its retained trace intact.

## Fixture topology and evidence

The runner creates a uniquely named bridge and a new node. It invokes
Kubernetes only through `docker exec <fixture-node> kubectl --context default`
and imports cached images through that node's private containerd. The only
published port is a fresh loopback HTTPS port. Statically assigned ClusterIP
Services connect Go to the private PostgreSQL and HTTPS test issuer. The
issuer's private CA stays scoped to the fixture Cloud process. Go watches the
actual engine Pod with the repository ServiceAccount and RBAC, and authenticates
its Console observation with the fixture management leaf and API key.

The Linux Full Cloud binary is linked at the verified Framework version and
packaged with a local Linux shell for fixture inspection. The Java image uses
the pinned Temurin runtime, current wrapper and only the milestone fixture
classes. Production certificate authentication, the K3s profile and the
production readiness script run unchanged. The local node uses an imported
fixture pause image and disables its bundled ingress, DNS and storage add-ons.
Two prebound local PVs project the same node data root across the production
workload mount paths. Management sees packs and engine traces, while Java's
data mount is the engine-traces subdirectory.

The structured output records the artifact digests, active priority-200
Invoke router and its 90-second read and write budgets, original ZIP digest,
confirmed publication and authenticated Java generation. It compares the
same Java and REST session identity on success and a started failure, checks
pre-session validation, proves the inclusive limit with both Content-Length
and chunked transfer, and transfers an exact-size request at 300 KiB/s. The
delayed response and delayed-reply loss exercise the real Java process. The
trace observation records the digest from both mounts and again after
replacement. The runner verifies all assertions and removes its node,
storage, network, generated credentials and fixture image tags on exit.

The operator-designated Phase 1 checks are recorded in the
[readiness](../../../../ai/thoughts/implementation/PR-2.1.2-backend-readiness.md#pending-authorized-environment-verification)
and [engine observation](../../../../ai/thoughts/implementation/PR-2.1.3-engine-observation.md#pending-designated-environment-verification)
handoffs. They cover the installed Longhorn, cert-manager, topology, recovery
and ingress obligations.
