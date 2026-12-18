# Product intent

These decisions describe intended Cloud behavior and deliberate tradeoffs. Use code and tests for implementation details, runbooks for operations, and [verification follow-up](development/verification-follow-up.md) for checks still requiring evidence.

## Product and interface boundaries

People should be able to create, operate, and investigate applications through their own AI companions or directly through the browser. Full Cloud exposes application capabilities through REST, MCP, and the web UI using the same authorized operations. An interface omitted from an example is not a lasting restriction. V1 invocation is available through REST and MCP; the browser invocation playground remains a later feature.

Keep Framework independent of its host: embedded applications, Sidecar, and Cloud all remain valid uses. Prefer the simplest implementation that meets an agreed requirement; add capacity and availability machinery when a concrete need justifies it.

Full Cloud and standalone Console share diagnostic behavior. Full Cloud checks application access; standalone Console uses local pairing and target credentials, listens on loopback, and may connect to a remote authenticated HTTPS target. Standalone diagnostic access is independent of Cloud ownership. Keep shared diagnostic navigation recognizable and omit Cloud management modules entirely from Console-only.

## Deployment and durable state

Use Linux as the primary environment for Full Cloud development, source builds, testing and deployment. Windows developers use WSL2 for the same workflow. Keep Windows-specific steps limited to host integration such as certificate trust. Developers can use their preferred browser and editor on either host.

Development, QA, and production use K3s. Full Cloud exposes one HTTPS hostname for browser, REST, and MCP; the Java engine stays internal. Internal engine transport and Console access are authenticated. A local deployment is not necessarily offline or entirely self-hosted.

Only extensions that Loomspan vets and explicitly enables may run in Full Cloud. Customers can configure those extensions but cannot deploy their own extension code. Treat skills, configuration, variables, caller inputs and model-selected destinations as untrusted. Vetted extensions must keep platform credentials out of application-directed requests.

Restrict inbound access to the intended callers for each service. Give application-directed connections the same access to public Internet services as an external client, including public Loomspan and Supabase endpoints. Keep K3s policy independent of individual providers. Block access to private infrastructure, including direct NFS access from engine workloads.

Preserve the engine's authenticated HTTPS readiness check over loopback, independent of the management backend. Extensions may reach that listener. Local origin grants no authority. Require the existing client identity and authorization checks, and limit the readiness identity to the local instance snapshot.

The operator supplies a dedicated Supabase Auth issuer and PostgreSQL endpoint. Hosted and operator-managed services are valid arrangements; internally operated authentication includes email-code delivery. Keep the database's native connection separate from browser authentication.

V1 has one Go backend and one engine. Engine restarts and replacements may interrupt service; continuous availability, failover, and a durable invocation queue are not V1 promises. The backend restores the last durably confirmed publication after engine replacement. Pod readiness, per-application serving status, and recorded publication outcome are separate facts.

The deployment uses encrypted Longhorn shared RWX storage for packs, traces, uploads, and configuration, plus separate encrypted RWO history storage. Shared storage must support visibility, atomic rename, and exclusive locking across nodes. Recovery preserves matching database/filesystem state and the installation's variable-encryption key. A replacement cluster gets fresh internal credentials. Follow the [K3s runbook](runbook-k3s.md) and [storage/recovery procedures](../platform/deploy/k3s/README.md); do not substitute storage merely to make a development setup easier.

## Identity and permission

People and their companions use one Cloud identity and current per-application permissions. Verified email identifies membership; owners may grant access before first sign-in. Companion connection uses browser sign-in and OAuth, without a second account, manual credential copying, or separate companion roles.

Each application has one owner. Owner includes Manager permissions; Manager includes Caller permissions. Only the owner manages access, integration keys, and application deletion. Managers manage publications, variables, settings, and diagnostics. Callers discover applications, read invocation documentation, and invoke skills. Skill roles are separate from Cloud roles and apply even to owners and Managers.

Removing membership clears its skill-role grants; re-adding the member does not restore them. Changing an existing Cloud role preserves skill-role grants. Recreating a deleted skill role starts with no grants.

Ordinary operations check access when admitted and may finish after access changes; subsequent requests check again. Live subscriptions periodically recheck permission and close if access cannot be verified. A namespace subscription may continue across deletion and recreation if those checks pass. Inaccessible and nonexistent applications are indistinguishable to an otherwise authenticated user.

Integration keys authorize a calling backend to invoke one application's skills through REST and assert its end-user identity and skill roles. They do not authorize management, documentation, pack access, or MCP. This is an intentional credential boundary, not a general exception to interface parity. Tenant Vertex connections must supply their own effective service-account credentials rather than use the shared engine's Application Default Credentials.

## Publication and execution

Staging, validation, publication, and serving are distinct. A failed candidate leaves the previous generation serving. Publishing a reviewed older revision requires confirmation when newer staged work exists; it must not discard that newer work. Promotion stages a source publication in the destination and uses destination variables and settings; it does not publish automatically.

Saved variables are write-only through management interfaces: readers see names and configuration status, not values. Saved variables and runtime settings take effect on the next successful publication. Restart republishes the current ZIP and version with saved edits and requires a first confirmed publication. Each prepared generation captures its own values and settings; previously admitted work retains its generation.

Disabling requests rejects new invocations while allowing admitted work to finish and management work to continue. It persists across publication and restarts until explicitly re-enabled. A fresh application, including one recreated at an old namespace, cannot invoke before its first publication.

An invocation uses the generation active when Framework accepts it. The caller disconnecting does not cancel running work. V1 does not automatically retry an invocation whose result is lost after possible dispatch: it may have produced side effects. Distinguish confirmed rejection before execution from an unknown outcome.

Publish and Restart also retain unknown outcomes after a lost definitive reply. Observing a version later does not retroactively prove that request succeeded. Backend startup finalizes interrupted attempts rather than replaying them. Recovery uses the last durable confirmation, which may differ from what a still-running JVM activated before its reply was lost.

Lifecycle, current serving availability, and latest Publish/Restart outcome must remain separate in the UI and diagnostics. An invocation-history entry that an engine was selected is routing evidence, not execution success. Histories are best-effort records, not a complete audit or a substitute for publication receipts.

## Deletion

Deletion requires owner access and conflicts with pending management writes. Once admitted, it blocks new application work, reserves the slug, and continues independently of the requesting connection. Previously admitted invocations may drain.

Before removing data, establish that every relevant old writer has drained or terminated. Empty active-execution lists, a disconnect, or observing a replacement engine do not prove that old work can no longer write. Release the slug only after cleanup succeeds; recreation is a fresh application, not restoration of its old history or memberships.

V1 deliberately permits failed or interrupted cleanup to remain in `Deleting` indefinitely until operator intervention. There is no automatic startup repair or separate user-visible failure state. Do not silently expand this guarantee during routine maintenance.

## Diagnostics and saved traces

Preserve application content and diagnostic fidelity; do not infer sensitivity and rewrite prompts, results, or traces. Apply access boundaries and explicit resource limits. The narrowly scoped Framework derived-journal exception is documented in [platform agent instructions](../platform/AGENTS.md).

An administrator controls whether invokers receive execution views and failure diagnostics for their own calls, independently of trace retention; the setting defaults off. It grants no access to live monitoring or retained traces. A returned session ID can be given to a Manager to locate a retained run; having the ID does not grant permission or guarantee a trace exists.

Retained-run history covers retained traces, not every invocation. Its index can be incomplete during startup or briefly stale after cleanup. Report loading, missing, unavailable, and unreadable evidence distinctly; do not fabricate certainty. Reconnecting diagnostics refresh current state and never replay user mutations automatically.

Saved manual uploads preserve original bytes and recorded metadata; their confirmed destination controls visibility. Validate replacements before changing the saved file. Incompatible saved uploads remain listable, downloadable, and deletable after upgrades even when the current reader cannot inspect them. Saved uploads are separate from engine-retained traces and persist until explicit deletion or destination-application deletion.

The following deliberately simple V1 tradeoffs remain intentional:

- Concurrent saves use atomic replacement; the last successful save wins. Independently admitted saves can both succeed without an additional duplicate prompt. Do not add save locks, version tokens, or commit-time duplicate checks without a changed requirement.
- Manual-upload quotas are checked at save time and can be exceeded by concurrent saves. Lowering a quota preserves existing files; over-quota overwrites may keep or reduce usage. Do not add reservations or serialization to enforce a strict ceiling. Retained-engine-trace quotas are also soft and enforced by cleanup.
- A Full Cloud save admitted before deletion may complete, fail as its directory disappears, or land in a recreated application at the same namespace. V1 accepts those outcomes.
- Console-only saved uploads are grouped by namespace, so identically named namespaces on different targets share that local collection. Existing uploads remain available offline; a new save requires a connected target. Bulk deletion may partially succeed and reports failures without rolling back successes.
- MCP downloads use bounded ranges of original bytes; imports use one base64 request with transport overhead. Browser/REST transfer is the alternative for files beyond that MCP transport limit. Do not infer a smaller underlying product capability from the transport choice.

## Scope boundaries

The old plans mentioned ownership transfer, a browser invocation playground, multi-runtime Console support, continuous engine availability, capacity controls, durable queues, automatic deletion repair, upgrade/rollback orchestration, client-only packs for invited users, visual authoring, billing, and richer dashboards. These are not commitments to implement them in this documentation cleanup. Establish a concrete requirement before opening a new workstream.
