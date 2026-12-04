# Namespace Drain Implementation Plan

## Overview

- Ticket â€” [PR 2.4.12](../tickets/PR-2.4.12-verify-namespace-drain.md)
- Research â€” [Namespace drain](../research/PR-2.4.12-verify-namespace-drain.md)
- Outcome â€” The future deletion worker gets one of three internal results: pending, Framework drain, or Kubernetes-confirmed exit of the captured writer. Cloud verifies the Framework starter that actually supplies the signal.

## Current State

Cloud starts at `a747456a065f9cefa0ec79cc1ceb64c16f17f1e2`. Leave the existing untracked `platform/web/debug.log` unopened and untouched. Framework's clean owning `main` starts at `982497f6868dc3a2b5e12346116fca16b028afc0`. That exact starter is embedded in the baseline wrapper, and its authenticated namespace row lacks the drain boolean. `SkillGenerationManager` already orders capture and publication on `generationMonitor`. `FrameworkExecutionLifecycle.AdmittedRoot` releases generation owners after physical mission completion and synchronous final trace IO. Console's `ScheduledCompletionGraceRetention` can unlink a completed discarded trace after the root releases.

Go's `engineObserver` pairs watched pod and authenticated JVM, separates current sessions from disconnected snapshots, and supports a new network `RefreshEngine`. `podWatcher` keeps routing data, including a current terminated bit, and discards terminal details on `DELETED`. `bindContainer` protects an already-bound container ID when another JVM answers early. On the first probe of a newly started Go backend, a cached Kubernetes running container ID can still describe the predecessor.

## Desired End State

The authenticated Console namespace row reports a boolean scoped to the active generation, namespace and JVM. It stays false across two cutovers when earlier admitted work has yet to register, is still physically running, or may still append, rename or remove its trace. Another unrelated application's active work cannot hold the row false. Go checks a fresh authenticated response for the deletion's exact empty publication and generation, or takes the separate exit branch only after a validated Kubernetes terminated status identifies the same writer. [Engine drain and identity](../future/execution-engine-api.md#namespace-drain-observation) Â· [Framework acceptance](../future/java-execution-engine-roadmap.md#verifying-namespace-drain) Â· [Go deletion contract](../future/go-backend-roadmap.md#application-permissions).

## Scope

### In scope

- Framework production, executable lifecycle evidence, generated Console fixture, exact source and embedded starter provenance.
- Synchronized wire consumers and a reusable, in-process Go drain gate with explicit exit evidence. The shared gate is a dependency of all eventual Full Cloud deletion interfaces. Keep existing Console instance forwarding consistent in REST, MCP and browser types for both Console profiles. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces).

### Out of scope

- Background orchestration, zero-skill ZIP construction in production, terminal logging, storage removal and slug reuse are owned by [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md). Owner-facing routes and UI are owned by [PR 2.4.14](../tickets/PR-2.4.14-delete-applications-through-cloud.md).
- Installed storage, Kubernetes runtime observation in a designated environment and the integrated workflow handoff remain with [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). Routine verification uses disposable local fixtures.

## Active Project Guardrails

None recorded in the [design lens](../design-lens.md). Apply Cloud and Framework `AGENTS.md` in their respective sources. Keep `1.0.0-beta.10-SNAPSHOT` and the exact Console compatibility release. Update producer, fixture and consumers together in place under the ticket's development-only no-shim decision. Framework internals stay outside the supported Java public surface.

## Impact and Risk Analysis

- Snapshot truth must be monotonic for an installed generation with respect to earlier work. Derive it in the existing generation monitor. Distinguish runtime ownership from post-run grace mutation ownership so trace grace keeps its behavior and generation resources retire on their normal schedule. A newly superseded generation can make its successor false again.
- Container IDs in the watch are useful for placement but can describe a different JVM during Kubelet status lag. A new JVM, new pod, reused peer address, an empty LIST or a DELETED event with no terminal state cannot close the gate. A watch gap can permanently lose the necessary evidence. Pending is the safe outcome until exact evidence becomes available. The supported V1 deletion status already reserves the slug in this situation.
- Kubernetes's termination-file mechanism records an application marker in a terminated status. Upstream Kubernetes 1.34 Kubelet uses a separate bind-mounted file per container incarnation and sets file permissions to `0666`. The manifest runs Java as UID 10001 with a read-only root, so write the provided mount in place without creating or replacing it. CRI runtime status can prepend its own text to the file contents. Installed K3s behavior stays a phase-close check. [Kubernetes termination file](https://kubernetes.io/docs/tasks/debug/debug-application/determine-reason-pod-failure/#customizing-the-termination-message) Â· [Kubelet mount and status assembly](https://github.com/kubernetes/kubernetes/blob/v1.34.3/pkg/kubelet/kuberuntime/kuberuntime_container.go#L435-L565).

## Implementation Approach

Use `SkillGenerationManager` for the drain predicate and use the original captured ownership through physical work and the synchronous append/rename/immediate unlink. Add a separate per-generation, entry-namespace count for deferred trace mutation. Take it while the root still owns the entry generation and before the scheduler can mutate the path. It owns only a potential trace unlink. A registered deletion gate is tied to its captured pod UID and JVM UUID, and a fresh probe can only learn or confirm the exact unique empty-pack generation of its single dispatch. Exit evidence comes from a per-container Kubernetes termination message carrying the UUID Framework actually authenticates. This avoids requiring a clock comparison, guessing from a Kubernetes resource version, or trusting a running-container association made before status catches up.

## Phase 1 â€” Framework ownership and wire producer

### Changes

- [x] Framework `src/main/java/ai/loomspan/internal/skill/SkillGenerationManager.java`, `namespaceSnapshots` and `NamespaceSnapshot` â€” under `generationMonitor`, report false if any superseded published generation of that namespace has owners, or if any earlier generation of that namespace has a pending deferred trace mutation. Track the latter with a generation ID, entry namespace and count obtained from the existing published entry while its root retains it. Retain this accounting after removal or resource retirement and delete entries when their last mutation capability closes. Finish with an idempotent release owned by retention. The release only updates accounting and invokes no external code. Scope by namespace and installed generation identity. Opaque IDs can be compared for equality but cannot order generations by allocation.
- [x] Framework `src/main/java/ai/loomspan/internal/runtime/trace/{CompletionGraceRetention,ImmediateCompletionRetention,ScheduledCompletionGraceRetention,DefaultExecutionTraceHandle}.java`, `internal/observability/ObservabilityActivationCoordinator.java` and `internal/observability/web/ObservabilityRouteRegistrar.java` â€” pass the trace handle's existing originating generation ID into retention and bind scheduled retention to the manager's accounting at construction. Acquire a deferred mutation hold before publishing/scheduling a grace artifact and while the root lease is live. Release after actual expiry/last-reader unlink returns, or after a path loses the ability to perform future IO. Account for zero/immediate grace, rejection, duplicate destination, failed rename, expiry before publish, scheduler callback vs close, and final-reader close vs shutdown. A claimed unlink keeps its hold even when its retention state has left the lookup map. Shutdown can release an unclaimed hold only after canceling future mutation (or after its own synchronous unlink returns). An abandoned unique artifact may remain for direct namespace cleanup if the existing retention behavior leaves it. Preserve grace, ongoing readers and retention lookup/rename semantics. Update internal constructors/callers in place.
- [x] Framework `src/main/java/ai/loomspan/internal/observability/web/ObservabilityRestController.java` and `dto/ObservabilityDtos.java` â€” map the primitive boolean from the existing same-generation snapshot. Regenerate `loomspan-console-fixtures/application-rest/instance-status.json` via `ConsoleRestFixtureCorpusTest` with native LF and cover both boolean values.
- [x] Framework `src/test/java/ai/loomspan/internal/{skill/SkillGenerationManagerTest.java,core/FrameworkExecutionLifecycleTest.java,runtime/trace/ScheduledCompletionGraceRetentionTest.java,observability/web/ConsoleRestFixtureCorpusTest.java}` â€” exercise the generation accounting, physical child and scheduled expiry/reader ownership paths. Run the supported API architecture test.

### Automated verification

- [x] From the candidate Framework checkout, run `mvn -B -ntp test '-Dtest=SkillGenerationManagerTest,FrameworkExecutionLifecycleTest,ScheduledCompletionGraceRetentionTest,ConsoleRestFixtureCorpusTest,NamespacePublicationObservationIntegrationTest,LoomspanPublicSurfaceArchitectureTest' '-DfailIfNoTests=true'` and the Framework `mvn -B -ntp test` suite. Confirm the fixture generation and checking runs use the same candidate source.

### Optional developer checks

None.

## Phase 2 â€” Authenticated writer identity and Go drain gate

### Changes

- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java` and `platform/deploy/k3s/manifests/engine.yaml` â€” configure a wrapper-only mounted termination message path such as `/dev/termination-log` with explicit File policy. After existing mTLS peer authorization and before allowing a management or Console request through, freeze the activated `ObservabilityActivationCoordinator.runtime().instanceId()` into the file once per wrapper JVM. Use an exact short marker such as a newline followed by `loomspan-console-instance=<canonical UUID>` and a newline. Read the Framework ID directly, never from HTTP input. Until the runtime is activated or a configured write succeeds, fail closed before dispatch. Open the existing file with write/truncate and close it before letting traffic through. No mount configuration is needed in standalone local Java tests unless that test exercises the marker. Preserve existing readiness and authentication checks. In the fixture, configure an existing temporary file via the same property.
- [x] `platform/internal/cloudbackend/pod_watch.go` â€” extract reports from `status.containerStatuses` for the exact engine container, in `state.terminated` and `lastState.terminated`, with a nonblank container ID, valid nonzero `finishedAt`, and one complete canonical marker. Match the complete final line and tolerate the CRI prefix which precedes the marker's leading newline. Reject ambiguous/malformed markers and conflicting states. Pass positive observations from LIST and resource-version WATCH to the observer, including the terminal object on DELETED before its UID is removed. Keep these reports outside the routing map. An absent object, a plain deletion event or a transition to only a replacement contributes no report. Use no new RBAC or Kubernetes endpoint.
- [x] `platform/internal/cloudbackend/engine_observation.go` and new `namespace_drain.go` â€” define a deletion-specific gate for one worker and immutable watched writer identity. Register while the captured target is still authenticated and authoritative, before dispatch/losing the old session. Under the observer lock, latch matching exit facts by exact watched pod UID and marker JVM UUID for the lifetime of each active gate. Keep the result through disconnect, watch loss, DELETED and replacement; accept no facts from an unsynchronized update. Unregister on completion or cancellation so the observer does not accumulate unrelated dead processes. Do not use the placement `bindContainer` result as the identity proof. Leave existing placement and Console-only connection behavior intact.
- [x] `platform/internal/cloudbackend/namespace_drain.go` â€” provide a nonblocking check returning pending, matching drain or confirmed exit, using a bounded network refresh for the captured identity if available. Capture live worker/session, watched pod authority and epoch under lock. Issue `RefreshEngine` for a new authenticated response, then revalidate the same worker, session, watched peer and epoch before interpreting that exact response. Allow a subsequent check to use a freshly authenticated session for the same JVM. A refresh started on a replaced or interrupted session must not succeed. Dispatch readiness and a deletion timestamp cannot give clearance. Use the normal observer change notifications or bounded polling in the future worker to arrange retries, with no cleanup in the gate.
- [x] Freeze namespace and a newly allocated, never-reused empty-pack version with the tracked writer. After the single publication dispatch to that writer, the first fresh matching nonempty generation ID binds the expected generation, even when drain is false; the same response can clear the gate if already true. Subsequent mismatched generations cannot replace the binding. Confirmation is from a fresh probe against that exact identity and version, including when the 204 is ambiguous and the probe itself confirms installation. An unattempted version cannot bind. Carry both result branches into PR 2.4.13. PR 2.4.13 must acquire the gate from the actual old writer rather than selecting a newcomer after a gap, issue the empty pack at most once on that writer under the Deleting write exclusion, and treat lost proof as pending. The existing authenticated Publish 204 requires no response format change. The exit branch can resolve a writer that exits before empty-pack confirmation.
- [x] `platform/internal/applicationclient/instance.go`, `platform/internal/observability/dto.go`, `platform/internal/mcpadapter/instance.go` and `platform/web/src/api/contracts.ts` â€” require a boolean field at the wire decoder and preserve false through serialization, then align MCP structured schema and text output, REST's shared alias, and the browser contract. Require presence and reject null or other value types. Update all producers and fixtures located by `rg -n 'missionTimeout' platform` so current-version snapshots consistently carry the field. No legacy decoding or version bump.

### Automated verification

- [x] From `platform`, run `go test -count=1 -v ./internal/applicationclient ./internal/cloudbackend ./internal/observability ./internal/mcpadapter -run 'Test.*(Instance|Pod|EngineObservation|NamespaceDrain)'` and the focused race tests in the testing plan. Verify fresh exact match after reconnect and both distinct Kubernetes exit sources with stale first bind and unconfirmed negatives.

### Optional developer checks

- [ ] In an operator-designated phase-close environment, confirm the deployed UID 10001 Java process writes its mounted message and both supported shutdown patterns capture it in the expected Pod status. No cluster is needed for the local evidence.

## Phase 3 â€” Pin and verify the exact wrapper

### Changes

- [x] Work from a disposable local independent clone under the Cloud root's ignored `platform/build/framework-pr-2.4.12` (use `git clone --no-hardlinks --no-tags` with the owning repository's absolute local path, and verify the exact clean base before changes). Build, regenerate and test there. Create the exact-scope immutable Framework candidate Git object on a private candidate branch with the authorized ticket title `# Establish when a deleting namespace can no longer write`. The orchestrator owns the ticket commits; coordinate that one candidate commit before generating the pin. The candidate clone is authoritative for Step 4 and any Step 5 fixes, with each changed candidate requiring a new exact lock and rebuild. No external Git sync.
- [x] Generate `platform/framework-inputs.lock` with the buildtool against the exact candidate object, then materialize and verify. Keep the candidate outside `.framework-inputs` so it survives atomic replacement. If a pre-existing ignored `.framework-inputs/target` must be preserved during materialization, follow the bounded hold and restore procedure in the testing plan.
- [x] Reproduce `execution-engine/build-pinned.ps1` locally in ignored `platform/build/pr-2.4.12-pinned` with an exact Framework Git archive, checked POM/version, private seeded Maven repository and matching nested starter hash. The stock script fetches external JSLT source even on a warm Maven machine. The prepared offline Maven cache at `execution-engine/target/pr215-offline-pin/repository` and user Maven cache both already hold JSLT `0.1.15-jackson3-cf30e6d`. Keep the work offline and remove the ambient starter coordinate from the private build copy before install. Verify the candidate release against the generated lock and Console buildtool and use the resulting offline wrapper's adjacent `test-classes`. Record the precise executed recipe, inputs and hashes. A fixture update alone cannot establish provenance.
- [ ] After independent clean Step 5 review, orchestrator integrates the exact final object into the owning sibling through an approved narrow local import and fast-forward. Recheck the sibling is clean and from the expected baseline immediately before import; import a detached candidate ref from the local clone without a remote push, tracked branch modification or other working-tree changes, then use `git merge --ff-only` on existing intended main if still at the baseline. Confirm the owning repo HEAD and the lock's commit match exactly. If someone moved the owner branch or introduced changes, preserve them and report the specific blocker; cherry-picking would change the pin. Complete the Cloud commit locally with the authorized title after review and integration.

### Automated verification

- [x] Run the offline exact-archive and Maven commands in the testing plan. Require wrapper test success and exact pinned starter and wrapper hashes. This build reads the candidate clone and uses no installed services.
- [x] Run `TestNamespaceDrainRealPinnedJava` on the resulting JAR with the real pre-registration and final writer barriers, two cutovers, independent active namespace and reconnect, followed by the full safe commands in the testing plan. Require verbose evidence the opt-in packaged test ran.

### Optional developer checks

- [ ] Phase-close installed-volume locking and atomic rename, replacement retained lookup, and the separate live companion walkthrough remain named handoffs to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md).

## Test Strategy

Use deterministic lifecycle and retention unit tests for physical ownership, authenticated HTTP and Kubernetes LIST/WATCH fixtures for Go, and an exact packaged Java engine for the combined cutover/race witness. Retain PR 2.4.11's application and trace assertions at the established admission boundary. PR 2.4.13 subsequently runs the same gate through the background operation and inspects all roots and history; PR 2.4.15 verifies the integrated local stack and carries the installed checks.

## Implementation Handoff

- The immutable Framework candidate is `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, directly based on `982497f6868dc3a2b5e12346116fca16b028afc0`. The lock holds 233 inputs. Only the generated instance fixture changed. Its SHA-256 is `3fb00f5dc7499722247eb6a99192f3ed57d23579bb525890d1276f01c41fb4f0`. The release remains `1.0.0-beta.10-SNAPSHOT`.
- Framework retirement still closes generation resources when the last root owner releases. Deferred trace unlink holds survive resource retirement and namespace removal. Grace expiry and final reader close keep their holds until the claimed unlink returns, even if retention shuts down during the unlink. Shutdown cancels future mutation for unclaimed holds and preserves completed grace files under the existing shutdown behavior.
- The Go worker should acquire the gate for the authenticated writer captured for this deletion, reserve a unique empty-pack version and claim its single publication dispatch before calling the engine. A fresh matching false binds the generation, so a later different generation under the same version cannot clear the gate. The Kubernetes exit branch can clear an outstanding gate even when the empty pack was never dispatched. Both proof branches stay scoped to the captured Pod UID and authenticated JVM. [Go deletion workflow](../future/go-backend-roadmap.md#application-permissions) Â· [Writer proof](../future/execution-engine-api.md#namespace-drain-observation).
- The active gate latches only positive exit evidence from a synchronized Kubernetes LIST/WATCH. A matching terminal object remains usable after a later watch gap. The worker must treat a gap with no such observation as pending. This includes a plain Pod disappearance, empty relist and a new JVM answering while Kubelet still describes its predecessor.
- The wrapper writes the activated JVM marker in place before dispatching an authenticated request under the configured K3s mount. The Go test transport allows admitted invocation traffic to continue when it interrupts Console reads and the activity stream. The original packaged baseline was checked through its direct `java -jar` entry point so its independent first-publication result did not rely on compiled test executor classes.
- Console REST, MCP and the browser share the same namespace snapshot semantics across both profiles. The MCP tools list is 26,609 bytes and still fits the existing 26 KiB ceiling. Its range descriptions now state the existing source-byte bounds more concisely. The shared Full Cloud deletion operation consumes the same internal gate through all later interfaces. [Full Cloud interfaces](../future/roadmap.md#internal-apis-and-external-interfaces) Â· [MCP verification](../../../platform/docs/mcp-contract-verification.md).

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Consumed producer stays false across pending admission and two cutovers until all earlier work and trace IO stop, with a second app active | Generation monitor combines root and deferred trace holds; primitive authenticated row; wrapper embeds exact source | `TestNamespaceDrainRealPinnedJava` checks actual admitted, registered and final append/rename boundaries against the pinned artifact; Framework lifecycle and retention tests cover physical child and delayed unlink |
| Go rejects stale and mismatched observations, accepts same-JVM fresh true after reconnect and both positively confirmed exits | Live re-probe with identity and generation binding; watched engine terminated markers retained in active gates | Go authenticated transport and watch fixtures cover same-UID `lastState`, old-UID terminal `DELETED`, first-bind race, missing/malformed data, watch loss and reused peers; fixture validation and packaged hashes are separately reported |

## Risks and Rollback/Recovery

A version/fixture checksum disagreement or incompatible producer blocks deployment of this local sequence. Keep producer/consumer edits and pin together when reverting a failed development candidate. A fresh exact observation can recover after a disconnect. Missing terminal evidence remains pending and the downstream worker keeps the app Deleting. Existing Go restart behavior deliberately leaves interruption pending. There is no automatic recovery or new cluster permission. Record any remaining checks and their named owners in the plans before the next ticket.

## References

- [Ticket](../tickets/PR-2.4.12-verify-namespace-drain.md) Â· [Research](../research/PR-2.4.12-verify-namespace-drain.md) Â· [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)
- [Engine API and identity](../future/execution-engine-api.md#pod-and-jvm-identity) Â· [Trace finalization contract](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces) Â· [Go deletion contract](../future/go-backend-roadmap.md#application-permissions)
- [Pinned engine build](../../../execution-engine/build-pinned.ps1) Â· [Framework input lock](../../../platform/framework-inputs.lock) Â· [Previous packaged writer proof](PR-2.4.11-admit-owner-deletion-testing.md)
