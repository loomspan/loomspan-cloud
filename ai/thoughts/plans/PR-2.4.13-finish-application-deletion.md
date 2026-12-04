# Application Deletion Cleanup Implementation Plan

## Overview

- Ticket [PR 2.4.13](../tickets/PR-2.4.13-finish-application-deletion.md)
- Research [Application deletion cleanup research](../research/PR-2.4.13-finish-application-deletion.md)
- Outcome — Owner admission launches one backend-owned deletion. A verified drain or confirmed exit clears the writing process, then Go removes the old creation's files and histories and releases its slug.

## Current State

`RuntimeState.DeleteApplication` in `platform/internal/cloudbackend/application_deletion.go` returns after committing or resolving the durable state change. The namespace gate serializes it with management admission and the durable publication slot. Recovery skips Deleting. `namespace_drain.go` registers a dispatch/session gate and matches fresh authenticated observations or Kubernetes exit, but only knows the writer selected by its caller and only receives exit events after registration. The observer can lose that session and see a different process. Ordinary engine Publish has an opaque version and returns 204 on success, and the same Java service handles Restart and Restore. `publication_store.go` commits the terminal receipt before the operations history append. `invocation.go` authorizes before body parsing, then queries the publication and selects a target by namespace. It appends routing history before the engine call.

The stores and deployed mounts are separate. `pack_store.go` uses the plain namespace under packs, `savedupload.NamespaceDirectory` supplies the confirmed-destination subdirectory under uploads, and the retained trace scanner uses the plain namespace under engine traces. Existing pack/history retention checks the creation UUID, the external trace pass pins the directory it will mutate, and usage acceptance rechecks the creation. The retained index can still retain old directory/file observations until a later scan. PostgreSQL reserves the slug and cascades dependent rows. Both SQLite tables are keyed by history UUID and both have best-effort producers.

## Desired End State

The owner disconnect can occur immediately after durable admission. The operation continues using serving lifetime and keeps all application data and the slug while proof is pending. After a matching fresh drain or matching positive writer exit, the operation drains Go history producers, removes application subtrees and both history tables' rows, then removes the original Deleting row. Logs distinguish interrupted engine work, cleanup failure, and committed completion. A re-created row is a fresh application even when the same JVM still serves the old empty pack. Acceptance is mapped below.

## Scope

### In scope

- Shared owner operation and backend worker, call admission, exact writer evidence, internal engine empty publication, direct cleanup and creation isolation.
- Development lockstep changes needed for exact internal request fencing, with the same Framework pin and Console compatibility version.
- Local actual writing JVM plus authenticated Kubernetes protocol fixtures, direct store assertions and concurrency tests.

### Out of scope

- Owner UI, REST DELETE, MCP Delete and exposed lifecycle status are the named [PR 2.4.14 handoff](../tickets/PR-2.4.14-delete-applications-through-cloud.md), using the single operation here. Integrated cross-interface deletion/reuse and subscription permission checks belong to [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md). This follows the [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).
- Startup repair, operator retry UI, deployment operations, and the external live-companion walkthrough.

## Active Project Guardrails

None recorded in the design lens. Apply the platform's development lockstep and recorded-data fidelity rules. The untracked `platform/web/debug.log` predates the ticket and must be preserved without reading. The orchestrator owns the exact-title local commit and no synchronization is authorized.

## Impact and Risk Analysis

- Another JVM can appear while the writer is disconnected, and direct Pod addresses can be reused. A new peer, namespace visibility, and ordinary Publish's 204 cannot establish that the writing process stopped. A positive fact must identify the old Pod UID and JVM marker.
- An outcome-unknown publication may activate late after Go cleared the receipt. An already authorized invocation may spend time parsing, waiting on history, or reaching Java after the cutover. Checking only namespace or checking JVM identity only within Go leaves a race. The sealed creation must prevent a late activation, and ingress that could still capture an earlier generation must have crossed its write boundary before release.
- The management admission busy check and SQLite producer lifetime have different meanings. Keeping a publication busy until a synchronous best-effort append completes would change Delete behavior. Using only SQLite's writer lock would permit a producer queued later to recreate purged history.
- Filesystem and two databases cannot commit together. A reserved Deleting row is the consistent recovery state after incomplete cleanup. Retention and manual saves can overlap under their published creation and save-time rules.

## Implementation Approach

Keep admission, proof collection, and direct cleanup independently testable, with the persisted creation identity shared by all three phases. Writer attribution belongs at publication dispatch because an internal invocation cannot install a namespace. Wrapper-side creation checks close the gap between Go's last dispatch check and actual Java admission. Framework still owns the evidence for physical drain and Kubernetes owns positive exit evidence.

## Phase 1 — Attribute writer identity and admit the worker

### Changes

- [x] `platform/internal/cloudbackend/application_deletion.go`, `startup.go`, `server.go` — after successful `deleteIdleApplication`, register exactly one job under the shared namespace admission gate before releasing it. Share the deletion service across reload snapshots. Give it serving context, a closed admission flag and a joined worker group. Cancel and join before closing SQLite/Postgres. Keep the owner/management rejection and the bounded uncertain-commit resolution. A shutdown after the durable write may leave Deleting without a worker. Startup creates no job from a Deleting row and retains recovery's existing exclusion.
- [x] `platform/internal/cloudbackend/publication.go`, `publication_store.go`, `publication_recovery.go` and `migrations/00015_application_writers.sql` — record a purpose-specific set of possible writers per creation, keyed by the exact selected Pod UID and authenticated JVM UUID, before any Manager Publish, Restart or ordinary Restore capable of loading that creation. Fold the Manager write into the dispatch marker transaction. Restore records before dispatch under its existing creation/write reservation. A failed identity write prevents dispatch. The V1 wrapper only loads an application's skills through these paths, so an already attributed JVM covers all Go Invoke traffic to that creation, including after Go restart, without an Invoke-side durable write. Keep public receipt identity unchanged. Use a creation FK/cascade. A durable migration marker for preexisting rows with a dispatch-capable receipt records that attribution is incomplete. Those rows stay reserved if the old writer cannot be proven. Empty databases and never-dispatched creations start with complete attribution. The development checkout has no deployed migration population.
- [x] `platform/internal/cloudbackend/engine_observation.go`, `pod_watch.go`, `namespace_drain.go` — retain positive canonical exit facts for known writers even if no deletion gate exists yet. Record the fact for all matching durable writer associations outside the observer lock, through a serving-owned notifier that rechecks pending facts if the DB is temporarily unavailable. Make facts visible to a gate registered after the event, and reconcile the observe-versus-register race. Exact exits can resolve writers observed before the active attempt. Loss of an event before it can be durably observed leaves proof pending. Authority remains the synchronized parser; no inference from a last disconnected observation, elapsed time, different UUID, terminating status, or replacement alone. Retain the named matching container termination evidence.
- [x] `platform/internal/cloudbackend/invocation.go`, `application_deletion.go`, `publication.go` — keep history producer refs keyed to the admitted creation, independent of management writer counts. Acquire the publication terminal producer ref before relinquishing the ordinary management hold to the durable slot, and release after all terminal persistence and append work. For signed and integration Invoke, after request parsing and before selecting/logging/dispatching, order a current active UUID recheck, its confirmed publication read, and producer acquisition under the per-namespace gate. Read the same creation's confirmed pointer and carry the checked UUID to engine dispatch. An older request that lost admission rejects before logging or dispatch. An existing holder may finish its routing history and engine exchange while Delete is admitted. Hold its history ref only through the last possible SQLite append, then release it before the engine waits for execution. Close new producer admission at durable Deleting and wait for existing refs before the purge. Existing ordinary management producers finish under their existing holds and startup classification finishes before serving. Gate scope stays short and excludes best-effort SQLite writes, body reads and Java calls.

### Automated verification

- `go test -count=1 -v ./internal/cloudbackend -run 'Test(ApplicationDeletion|NamespaceDrain|PublicationRecovery)'` from `platform` with disposable PostgreSQL for SQL integrations. Require exact old-writer, owner ordering, and held-history assertions.

### Optional developer checks

None.

## Phase 2 — Seal the namespace on the writer and prove drain

### Changes

- [x] `platform/internal/publicationpack/deletion.go` and `platform/internal/cloudbackend/application_deletion_worker.go` — generate a small in-memory ZIP with `<namespace>/SKILL.md` bearing valid namespace name, description and body, and `<namespace>/loomspan/execution.yaml` containing `loomspan: {}`. Include zero skill entries and no authored variables. Validate canonical namespace and verify the output through the current pack reader and real Java adapter. Allocate one opaque collision-resistant `crypto/rand.Text()` version for the attempt, independent of Manager request and version state, and pass a non-null empty variable map and `effectivePublicationSettings`. Use `applicationclient.Client.Publish` directly with deletion metadata. Keep no generated pack file, public staging revision, publication receipt, current pointer or Manager history event.
- [x] `platform/internal/applicationclient/publication.go`, `invocation.go`, `instance.go`, `execution-engine/src/main/java/ai/loomspan/cloud/engine/EngineClientIdentityConfiguration.java`, `PublicationMetadata.java`, `PublicationService.java` and `InvocationController.java` — bind mutating requests to the selected authenticated Framework instance UUID and reject a mismatched local instance before adaptation or invocation. Obtain wrapper-local identity from the same activation runtime used by the termination marker. Carry the immutable app creation identity and distinguish deletion in the authenticated internal Publish metadata. Carry the creation on Invoke. Apply signature/DTO changes to Manager, Restart, Restore, fixture and direct-engine integration callers in lockstep. Keep Validate non-mutating and preserve ordinary result and receipt rules.
- [x] `execution-engine/src/main/java/ai/loomspan/cloud/engine/PublicationService.java`, `InvocationService.java` and a shared namespace admission component — use a short per-namespace critical section for activation and inbound Invoke admission. Do expensive ordinary pack preparation outside it, then recheck the creation at activation. The deletion empty activation atomically seals that creation against later ordinary publication/restoration and new invocations. Requests that passed Invoke admission before seal own an ingress ref until their call completes. The empty pack can activate while those refs live. New creation activation is permitted after the old seal, while old creation requests remain rejected for that JVM lifetime. Reject use of the empty-deletion marker with a nonempty pack. Preserve ordering semantics for ordinary publications of the same active creation, including retries after outcome_unknown, and preserve same-creation Restore on a newly started or reconnected JVM. The first use of a never-published creation can be an empty deletion, including when an earlier creation left a sealed generation in the namespace.
- [x] `platform/internal/cloudbackend/namespace_drain.go`, `engine_observation.go` and the wrapper's authenticated instance filter — carry a deletion-scoped probe selector for namespace, creation UUID and empty version. Return a small response witness only once that exact sealed creation is ingress-idle. Only a fresh valid matching response with that witness and Framework's matching generation plus `priorGenerationsDrained: true` clears a live writer. The witness is monotonic for an exact sealed creation and uses the same authenticated response/session as Framework's state. Leave ordinary instance DTO, normal observation and Console compatibility version intact. Document the internal metadata and proof contract in `ai/thoughts/future/execution-engine-api.md`. The Framework pin remains `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`.
- [x] `platform/internal/cloudbackend/application_deletion_worker.go` and `namespace_drain.go` — resolve all original possible writers, including a writer disconnected when Delete was admitted. Only begin dispatch on the eligible live original writer and register the gate before claiming. Retain the gate through Console loss or overlap. Allow a same-identity reconnect before the first actual claim and for subsequent fresh probes, with at most one possibly sent deletion publish to that writer. Treat ambiguous delivery as unresolved until matching proof or exit. A fatal local failure or definitive rejection on the writer is a logged deletion failure which preserves files and row. A wrong-JVM response leaves the registered old writer pending so matching exit can still satisfy the gate. When every known writer positively exited, cleanup can proceed without publishing on an unrelated successor. When the known set is empty and complete, acquire eligible placement, publish the empty generation and require the same proof. Observe with bounded attempts and cancellable waits, using observer changes and periodic probe scheduling. Obtain the observer notification before checking its current evidence so a racing update cannot be missed. A worker may wait indefinitely without releasing any data. Log a warning with the namespace and resolved old identity when positive exit substitutes for drain.

### Automated verification

- `go test -count=1 -v ./internal/applicationclient ./internal/cloudbackend -run 'Test.*(NamespaceDrain|DeletionEmptyPack|WriterAttribution|ApplicationDeletion)'` from `platform`.
- Build the changed wrapper with the verified exact Framework starter as detailed in the testing plan. Require the new authenticated real-JVM and both positive-exit scenarios as well as existing namespace drain producer tests to pass.

### Optional developer checks

Installed Pod/volume verification is the named PR 2.4.15 handoff.

## Phase 3 — Clean the original creation and release the row last

### Changes

- [x] `platform/internal/cloudbackend/application_deletion_worker.go`, `pack_store.go`, `platform/internal/savedupload/store.go` — use validated canonical application namespace and existing configured storage roots. Use the shared saved-upload destination mapping and root confined `os.Root` recursion on one relative leaf per root. Validate the configured root and canonical directory entry; reject unsafe roots or target types and never follow a symlink into sibling data. Recursive removal covers old ZIPs and all engine trace forms, including partial/non-indexable children. Missing namespace subdirectory is success; mount/I/O/permission failures surface by phase. Check cancellation between destructive operations and before final SQL. Recheck the exact Deleting row before entering cleanup, then ensure a single worker and the reserved row protect the path until the end. Preserve shared lock files, sibling apps, config, owner mapping and unrelated volume contents. Preserve the contracted already-admitted manual-save interleavings; Save keeps its existing permissions/quota/identity semantics and does not join the history or management barrier. [Manual-save race](../future/roadmap.md#opening-a-trace-file)
- [x] `platform/internal/cloudbackend/application_history.go` — delete both catalogued history tables for the creation UUID in one transaction via the shared bounded SQLite writer. Only start after producer refs reach zero. A failed second statement or commit leaves both table deletions uncommitted, and unavailable history prevents row release. Never hold a PostgreSQL row lock while waiting on the SQLite writer. Pack retention's row/identity fence, history expiry's lock order and external retention's pinned trace handle remain the boundaries against old candidates. [Retention and reuse](../future/go-backend-roadmap.md#trace-cleanup-job)
- [x] `platform/internal/cloudbackend/retained_runs.go` and `retention_usage.go` — drop the deleted namespace from the in-memory retained indexes after removing its trace subtree. Couple scan/refresh index mutations with their current directory identity validation under the index mutation lock so a scan parked on an old handle cannot repopulate or prune the replacement index. Keep existing retained open/download file identity checks. Discard usage only for the matching creation, preserve existing acceptance recheck and UUID-keyed reads, and exercise old measurements after real reuse. Avoid global filesystem locks or a synchronous full rescan.
- [x] `platform/internal/cloudbackend/application_deletion.go`, `application_status.go`, `invocation_documentation.go` — use bounded `DELETE ... WHERE namespace = ... AND owner_id = ... AND history_id = ... AND lifecycle_state = 'Deleting'` and verify one row. PostgreSQL cascades dependent records in that final transaction; no earlier mutation releases the slug. Resolve a possibly committed final delete by bounded read of the original creation, and never retry filesystem deletion after row absence/replacement. Log completion only after commit is known. Log failures with namespace and stage/error and leave Deleting where release did not commit. Fresh status/documentation continue to use the durable current pointer before serving an engine-backed generation. A pre-publication status must use fresh creation defaults even if an old empty generation is visible. After the first new confirmed publication, ordinary routing and catalog resume.

### Automated verification

- `go test -count=1 -v ./internal/cloudbackend ./internal/savedupload -run 'Test.*(ApplicationDeletion|Retention|SavedUpload|InvocationDocumentation)'` from `platform`, including configured PostgreSQL/Java cases.
- `go test ./...` and `go run ./internal/buildtool verify` from `platform`, plus exact pin and wrapper checks described in the testing plan.

### Optional developer checks

An installation needs operator-designated evidence for cross-node lock contention/release, same-directory atomic rename and retained lookup after engine replacement. No installed cluster is available for this run. [PR 2.4.15](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)

## Test Strategy

Use independent probes and bounded barriers, actual filesystem bytes, and direct SQLite/PostgreSQL reads. Run a genuine pinned wrapper and exact final trace append, and separately exercise synchronized Kubernetes LIST/WATCH protocol fixtures against an admitted deletion. Failure injection remains in disposable local fixtures. Cover ambiguous exchanges, creation reuse, late Go producers, wrapper ingress and index races, and owner cancellation separately from backend shutdown.

## Implementation notes

- PostgreSQL keeps the positive exit fact keyed by Pod UID and JVM UUID independently of application writer associations. This lets either transaction win the order when Kubernetes observes termination as a dispatch marker commits. Deletion still looks up only its selected writer identities. Pre-instrumentation dispatch-capable receipts leave attribution incomplete.
- The wrapper returns the scoped ingress witness in a response header after the Framework Console API-key filter authenticates the request. It uses the same snapshot body and compatibility version as ordinary probes. A subsequent creation cannot activate while the preceding sealed creation still has admitted wrapper calls.
- After the wrapper observes both ingress idleness and Framework drain for the exact empty publication, it takes the replay tail directly from Framework for the same authenticated probe. The worker can finish cleanup while the active-execution listing is unavailable. It clears old replay and drops delayed activity at or before that tail without closing existing subscribers.
- The wrapper prepares and activates the zero-skill deletion update under the same namespace lock. Framework binds each prepared update to its current base generation. The lock prevents a previously dispatched ordinary Publish from changing that base while deletion prepares. Ordinary pack preparation remains outside the lock.
- Root-confined recursion is shared across the three configured roots and uses the existing saved-upload destination helper. An old pinned trace directory can report access denied on Windows after removal. Retention treats that as stale only after checking that the original directory is gone or superseded. It still surfaces access errors on the current directory.
- The real lifecycle fixtures live in `application_deletion_java_integration_test.go` and reuse the incumbent exact-pin launcher, Console proxy, and JDI driver. The local ignored receipt `platform/build/pr-2.4.13-handoff.json` records the offline build recipe, the selected JDK, and both independently checked digests.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Two populated apps, blocked final trace write and Console gap, then independent drain/same-pod exit/replacement completions | Writer attribution, sealed deletion publish, fresh drain and exact termination, file/SQL cleanup | Real packaged JVM test for A and B, direct root/DB comparisons, and two local positive Kubernetes variants with weak signals before each positive event |
| Missing trace directory and invalid quota, forced failure or Go restart reserve slug, distinct logs | Direct cleanup without retention config, service-owned worker, row-last boundary and three log paths | Root-absence and invalid quota success, induced FS and SQLite failure, actual backend shutdown/restart with JVM alive, final SQL and log assertions |
| Fresh history/defaults, stale retention candidate and report harmless, empty generation never routes fresh app, first publication enables routing and admitted Save outcomes | UUID-conditioned release, pinning/acceptance guards, active publication pointer, retained index revalidation, saved-upload mapping | Same-jvm delete/recreate and first-publication Invoke/catalog, old keepalive trace/pack/history work and stale measurement, preexisting manual Save cases plus actual cleanup interleavings |

## Risks and Rollback/Recovery

Deletion is irreversible after the first successful removal. Record the failed step with the exact namespace. An incomplete worker keeps Deleting and the slug reserved for an operator, with no startup scan or retry. Durable possible-writer evidence prevents assuming that a running JVM belongs to an older creation. An identity or terminal event that cannot be proven keeps its app reserved. On development upgrade, pre-instrumentation publication evidence is insufficient on its own; preserve such data if the writer set cannot be proven. Apply Go and wrapper internal-contract changes together. No shim or Console compatibility increment.

## References

- [Application permissions and deletion](../future/go-backend-roadmap.md#application-permissions), [Application status](../future/go-backend-roadmap.md#application-status), [Observe live engines](../future/go-backend-roadmap.md#observe-live-engines)
- [Namespace drain](../future/execution-engine-api.md#namespace-drain-observation), [Framework publication and cutover](../future/java-execution-engine-roadmap.md#publication-and-cutover), [Pack execution inputs](../future/publication-package-format.md#execution-inputs)
- [Durable execution traces](../future/roadmap.md#durable-execution-traces), [Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence), [PR 2.4.12 pinned producer evidence](PR-2.4.12-verify-namespace-drain-testing.md)
