# Full Cloud Retention Pass Implementation Plan

## Overview

- Ticket: [PR 2.4.9](../tickets/PR-2.4.9-run-retention-passes.md)
- Research: [Full Cloud retention pass research](../research/PR-2.4.9-run-retention-passes.md)
- Outcome: The installer schedules a one-shot authenticated worker every five minutes. It applies one complete configuration and creation snapshot, isolates failures by application, and sends Go independently measured post-cleanup usage for successful applications.

## Current State

`b6c1d7c` supplies `applicationRetention.trimPacks`, `expireHistory`, and the creation-aware `withRetentionCreation` guard in `platform/internal/cloudbackend/application_retention.go`. Pack protection and row locks already coordinate with Stage, Publish, and Restart. The post-cleanup pack result currently has only eligible bytes and measurement time. Physical expiry commits both SQLite tables together. `startupLoop.run` publishes immutable `Reloadable` settings via the runtime pointer and preserves old settings on invalid global reload.

`retained_runs.go` already canonicalizes names, identifies scoped directory/file handles, and reads bounded first and terminal records. Its catalog is asynchronous and advisory. The pinned engine uses the same finalized filename for durable and completed grace files. The terminal recorded persistence policy and explicit error outcome identify durable runs.

`platform/deploy/k3s/install.ps1` renders an encrypted RWX trace mount, a backend-only SQLite volume, engine TLS, public ingress and separate Go/engine pods. It has no retention workload or inbound workload identity. Preserve the unrelated untracked `platform/web/debug.log` unopened.

## Desired End State

- A scheduled job takes one nonblocking pass lock, gets a complete snapshot once, then processes active, non-skipped creations using the captured limits. An unavailable snapshot or concurrent holder produces a logged skip with no cleanup. A complete empty snapshot succeeds as a no-op.
- Each application gets engine trim and measurement, one Go pack-trim call, one Go history-expiry call for both tables, and one combined success report. The first failed step prevents later work for that application and preserves prior usage. Successful deletions before an error remain auditable. Each new job observes the remaining disk and metadata.
- The known races include lifecycle change before selection, after selection, and after the final eligibility check before unlink. Old engine and pack selections and delayed reports cannot affect a recreated namespace.
- PR 2.4.10 consumes Go's creation-scoped observations. It owns the shared Manager read through REST, MCP, and browser. The scheduled workload is an internal peer under the [interface contract](../future/roadmap.md#internal-apis-and-external-interfaces).

## Scope

### In scope

- Installed job, internal API and credentials, snapshot, confined trace trimming, partial audits, post-cleanup measurements and operator installation/recovery guidance.
- Local, production-path fixtures for pass behavior, installer and lifecycle isolation.

### Out of scope

- Manager quota UI and public read (PR 2.4.10), owner deletion implementation and real owner deletion overlap (PR 2.4.13), and deployed volume and phase-wide checks (PR 2.4.15).
- Manual uploads, transient cache, abandoned writes, engine trace age expiry, monitoring service, public telemetry and dashboard.

## Active Project Guardrails

The design lens records none. Root and platform agent instructions apply. Use the governing phase and contracts for behavior, preserve trace content and existing interface permissions, and change pre-release internal contracts in place without compatibility code or a version increment. The orchestrator owns the local ticket-title commit. The run has no sync or installed-service activity.

## Impact and Risk Analysis

- A namespace is reusable. A live database check against the old creation alone has a window before filesystem removal. A file identity recheck followed by removal through a reopened namespace path has the same flaw. The unlink must use a retained handle to the already-inspected directory.
- Discovery and usage are soft-quota disk observations while ordinary engine writes continue. A stat race on a vanished candidate is expected. A real I/O error in one namespace is a failed application step, including during the final scan, and publishes no measurement. A failure to open the shared trace root before processing is pass-wide.
- Snapshot errors must be all-or-nothing. Failures after work starts should be attributed to the narrowest application possible. Neither configuration reload nor a successful per-app step can partially update the report.
- Credential distribution, installer reruns and certificate rotation must avoid public route reachability, user-token substitution, and accidental coupling to the existing Console or engine peer credentials.

## Implementation Approach

Use a dedicated internal HTTPS listener and normal Kubernetes certificate projections. The same release binary provides the backend and job modes. It shares retained-file interpretation with the Go scanner while the worker inventories the mounted root itself. Config remains owned by Go. The job is trusted to submit the limits from the snapshot it fetched. Later calls recheck creation eligibility, with quota validity determined by the snapshot.

**Filesystem ordering invariant.** Start with a snapshot creation and confined top-level trace root. Inventory the canonical namespace and record its physical directory identity and each eligible file fingerprint. Before each unlink, open the namespace through that root, compare its identity to selection, and keep that exact handle open. Then ask Go to check the original namespace/creation UUID and Active state. Once authorized, use only handle-relative Lstat and Remove against the checked directory. Compare canonical name, regular file, identity, size and mtime to the selected candidate. Neither Remove nor any part of its path should look up the namespace again. Directory or file disappearance and selected-file replacement are safe no-ops. A fresh canonical directory cannot pass a check for the old creation once the old namespace is released. If recreation happens after the check, the handle still addresses the old directory. An already-admitted unlink can finish against the old directory. The engine's finalized, per-run path is published once by same-directory move, so it does not overwrite an existing durable candidate as routine activity. Deliberately paused tests must exercise both sides of the live check. [Engine file contract](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces) · [Deletion contract](../future/go-backend-roadmap.md#application-permissions)

**Downstream invariant.** PR 2.4.13 waits for drainage or confirmed old-writer exit and removes the whole old engine directory before releasing the application row, including when the path has already disappeared. Treat concurrent disappearance of old descendants as benign and keep the slug reserved on genuine removal failure. Preserve `os.Root` descriptor-relative access in both the worker and the test seam. No cross-process lease or long-lived database row lock spans the engine scan, worker runtime or HTTP exchange. Go continues to hold its original row lock during individual pack removals, the history commit and the usage acceptance critical section. [Durable mounts](../future/roadmap.md#durable-execution-traces)

## Phase 1: Snapshot, storage owners and internal API

### Changes

- [x] `platform/internal/cloudconfig/config.go` and `config_test.go` — expose a copied cleanup projection of loaded trace and pack defaults, accepted effective override pairs, and skipped canonical namespaces. Retain configured absent namespaces and explicit zeros. Out-of-contract invalid YAML keys stay in operator diagnostics and cannot serve as namespace names. Do not export mutable map references or include operator errors, manual limits or credentials in the cleanup payload.
- [x] `platform/internal/cloudbackend/retention_api.go` — use one loaded runtime pointer and one bounded Postgres statement to read all Active namespace/history UUID pairs (no caller role, engine availability or publication condition). Exclude namespaces in the captured skip set from eligible creations. Iterate to completion, check scan/rows errors and validate the result before emitting JSON. Transport explicitly includes defaults, overrides, skips and creations, even when empty. Validate all required fields including quota zero, nonnegative integers, canonical names and creation UUIDs, mutually exclusive override/skip membership, duplicate creation IDs or namespaces and consistency with eligible rows. Worker rejects truncation, invalid shapes and trailing data before attempting an application.
- [x] `platform/internal/cloudbackend/retention_api.go`, `startup.go`, `server.go` and `browser.go` — define private endpoints `GET /internal/v1/retention/snapshot`, and `POST /internal/v1/retention/{check,trim-packs,expire-history,report}` on a dedicated mux. Requests carry namespace and original creation UUID, an explicit captured pack quota for trim, and separate byte/time values for report. Return 503 for unready or unavailable snapshot, 409 for missing/Deleting/changed creations and stable errors for malformed and failed requests. Validate bounded mutation payloads, avoid retries within the client and serve a public 404 for the prefix even with the browser fallback. The check can use a bounded current row read of namespace, UUID and Active status. Middleware and response logs should avoid request bodies and credential material.
- [x] `platform/internal/cloudbackend/retention_tls.go`, `server.go` and `platform/cmd/loomspan-cloud/main.go` — serve the internal mux on port 8081 at installation with TLS 1.2 or newer. Set `LOOMSPAN_RETENTION_LISTEN_ADDRESS=:8081` on the backend pod and keep the installer-owned mission-timeout argument order. Verify client chain and the exact leaf URI `spiffe://loomspan-cloud/management/retention`. Use only projected installation CA roots. The worker validates the server name `loomspan-retention-api.loomspan-management.svc`, supplies its own dedicated client certificate, and uses a private transport that refuses redirects and environment proxies. Define shared address, identity and projection path constants. Read current server TLS projection for new connections with fail-closed errors so routine same-issuer certificate renewal needs no Go restart. Share process shutdown with the public listener and keep test startup available with an injected or unset internal listener. A TLS projection or peer failure cannot grant access on port 8080.
- [x] `platform/internal/cloudbackend/application_retention.go`, `pack_store.go` and `pack_store_test.go` — return whether the confined pack unlink actually succeeded and carry removed count/bytes out of the trimmer even when a later check or rescan fails. Decrement the old in-pass inventory for disappeared or changed candidates without counting them as deleted. Keep the protected-set, scan/row-lock ordering and post-trim measurement path. Emit a single pack audit for actual removals on the Go side even when the client loses the response. History failures preserve the existing transactional behavior.
- [x] `platform/internal/cloudbackend/retention_usage.go` and `startup.go` — initialize a shared in-memory usage holder once per backend startup, retained by atomic configuration swaps. Accept both observations atomically after validating fields and while the same Active creation is guarded by its Postgres row. Keep the original separate timestamps, allow definite zero with a present timestamp, and prevent a report with either older observation from replacing a newer pair. Store namespace with its UUID and have the internal getter require both. PR 2.4.10 uses the getter for the authorized current creation. PR 2.4.13 clears only the matching entry during final deletion if present. Failed cleanup and rejected reports preserve the prior pair. A lost response after Go accepts an otherwise successful report cannot undo it. Backend startup initializes an empty holder.

### Automated verification

- [x] `go test -p 1 -count=1 -v ./internal/cloudconfig ./internal/cloudbackend -run 'Test(Retention|PostgresRetention|PostgresPackRetention|PackRetentionInventory)'` from `platform/` with the disposable loopback database. Verify complete snapshot behavior, internal listener auth and public rejection, both storage owners and creation-scoped usage.

### Optional developer checks

None at this phase.

## Phase 2: Trace worker and pass orchestration

### Changes

- [x] `platform/internal/cloudbackend/retention_pass.go` and `retention_traces.go` — build the pass from a single validated snapshot. Use deterministic namespace order, skip Deleting and skipped names, check live creation before the engine step and before each actual unlink, and recheck before report at the receiving end. Scan direct canonical regular files via the retained scanner's parsing, confined paths and boundary inspection. Extract shared code from `retained_runs.go` where necessary, keeping current index calls and tests intact. Distinguish malformed terminal evidence, ineligible terminal policy and real I/O errors. Leave unknown/malformed candidates on disk with an operator diagnostic. Treat active, abandoned, grace-only, symlink and unrelated entries as outside the eligible set.
- [x] `platform/internal/cloudbackend/retention_traces.go` — sort by validated completion time (`StartedAt.Add(Elapsed)`) then canonical name, sum exact file bytes, trim to limit (including zero), and check each identity using the handle invariant above. Inventory and narrow failure handling for each namespace are independent of other namespaces. Re-enumerate each successful application for remaining eligible count and bytes, capture a UTC timestamp after the complete measurement, and include any newly finalized eligible file found in that scan. A genuinely absent namespace directory can measure zero. An unsafe or unreadable directory produces an application failure.
- [x] `platform/internal/cloudbackend/retention_pass.go` and `retention_client.go` — follow engine → Go packs → Go histories → report per successful application. Apply independent bounds and cancellation for network stages, with no automatic retry or failure-driven restart of a pod. A namespace error logs namespace, step and cause, records already successful engine removals once through a deferred audit, and proceeds to the next namespace. Keep counts separate from bytes freed and from the post-trim measurement. Log successful retained engine count/bytes/time so operators can observe trends. Let shutdown stop issuing new work and release the pass lock on every outcome. The next process starts from fresh snapshot and disk.
- [x] `platform/internal/cloudbackend/retention_lock_unix.go`, `retention_lock_windows.go` and `platform/cmd/loomspan-cloud/main.go` — implement a kernel-backed, nonblocking exclusive lock on a reserved stable regular file at the root of the engine trace mount, outside all namespaces. Use `flock` on installed Linux and the existing Windows `LockFileEx` pattern for local verification, confined and verified by file identity. Never unlink/recreate the lock inode during normal operation. Unsupported lock or unexpected storage failure fails closed. `--run-retention-pass` handles termination signals, runs the one-shot client before browser asset or app startup, and connects only to the dedicated peer. Ineligible application, unready/invalid snapshot and overlap are distinct log dispositions.
- [x] `platform/cmd/loomspan-cloud/main.go` — before a scheduled command that acquired the pass lock exits, leave the Job active through the current slot's creation deadline if its finish lands within that deadline. Compute the most recent five-minute UTC boundary and use a 15-second end of window against the 10-second Kubernetes creation deadline. The padding is bounded and still runs after a graceful cancellation. This closes the normal timing case where a pass spans a tick, finishes a few seconds later and Kubernetes otherwise dispatches the still-eligible missed tick. It needs no scheduling record or cleanup checkpoint. A contender that cannot take the lock exits immediately. A hard process or node loss can bypass graceful delay, but the lock prevents concurrent destructive passes and a fresh start keeps no cleanup progress.

### Automated verification

- [x] `go test -p 1 -count=1 -v ./cmd/loomspan-cloud ./internal/cloudbackend -run 'Test(Retention|PostgresRetentionPass)'` from `platform/` proves selection, file identity, report ordering, partial progress and retry in local fixtures.

### Optional developer checks

None at this phase.

## Phase 3: Installer and recovery

### Changes

- [x] `platform/deploy/k3s/manifests/retention.yaml` — add `batch/v1` CronJob `loomspan-retention` in `loomspan-management` using the same deployed image with `--run-retention-pass`. Use `*/5 * * * *` in `Etc/UTC`, `concurrencyPolicy: Forbid`, `startingDeadlineSeconds: 10`, a single pod per Job, `restartPolicy: Never`, and `backoffLimit: 0`. Keep normal Kubernetes termination grace for the command exit window described above. An admitted pass can exceed five minutes. Mount the existing RWX `engine-traces` subPath read-write and the worker TLS projection read-only. Use UID/GID 10001 and existing restricted pod conventions, with service-account automount disabled. The CronJob and its exit window drop overlapping scheduled ticks. The lock guards duplicate Job/Pod delivery and independent starts. [Kubernetes CronJob timing](https://kubernetes.io/docs/concepts/workloads/controllers/cron-jobs/#job-creation)
- [x] `platform/deploy/k3s/manifests/retention-certificates.yaml` and `backend.yaml` — add separate cert-manager server and worker Certificate resources from the existing ClusterIssuer, rotation policy Always, separate Secret references, correct DNS/URI SAN, `server auth` and `client auth` usages, and projected cert/key/CA. Add a separately named ClusterIP service exposing only retention TLS port 8081. Existing public and invoke services still offer 8080 and Traefik routes point to public services only. Explicitly exclude the retention prefix from the public catch-all in `ingress.yaml`; it has no HTTP route even if requests bypass Traefik to 8080. Do not add broad Go ingress rules that would isolate existing service traffic.
- [x] `platform/deploy/k3s/install.ps1` — reserve new owned Secret names, dry-run certificates and job definitions with the validated context, reconcile the certificate resources before applying the backend and then the CronJob. Use the common Initialize, Reconcile and Recover workload path. Use existing cert-manager provisioning and storage drift checks. No retention resources for Prepare. Reruns keep one CronJob and the restored shared volume, and do not run an immediate cleanup. Recovery creates new workload certificates from the replacement issuer and uses the backed-up trace mount and matching Postgres. `installer_test.go` uses the fake kubectl path to verify ordering, mounts, security, credentials and the public routing boundary.
- [x] `platform/deploy/k3s/README.md` — document workload mounts, peers, verification against the installed schedule and jobs, follow-up for certificate/scan errors, suspension and waiting for running Jobs before backup, volume switches and recovery, and resumption by schedule. Existing encrypted-shared-volume checks supply cross-node lock and same-directory rename evidence. Provide metadata-only `kubectl` job/log and read-only `df` trace-mount checks, and identify successful retained counts/bytes and removal audit records for trend observations. Keep prior credentials out of evidence.

### Automated verification

- [x] `go test -p 1 -count=1 -v ./deploy/k3s -run 'TestInstaller'` and `go run ./internal/buildtool verify` from `platform/`, with fixture and strict-input handling in the testing plan. Verify installer rendering, policy, recovery, package and browser regressions.

### Optional developer checks

PR 2.4.15 carries forward installed scheduling and mount confirmation, the expected jobs and operator logs, actual two-node kernel lock contention/release, same-directory rename, and retained lookup after engine replacement. Local installer tests and disposable services provide the ticket's executable evidence.

## Test Strategy

Use an actual mutual TLS exchange with short-lived generated test certificates, real bounded trace parsing and temporary roots, an in-process fixture installing the production handlers and posting through the retention client, and the existing disposable Postgres and SQLite setup. Deterministic channel seams stop selection and removal at the relevant race windows. Add failure injection at the smallest filesystem or storage boundary that can prove partial audit and preserve real owner calls. Reuse installer fixture interception and retain existing retained, pack, and history regressions.

## Acceptance-Criteria Traceability

| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Unready/incomplete snapshot, overlap, configuration reload and correction, invalid and Deleting isolation, installed schedule/mount/auth | Snapshot projection and authenticated handler, one-shot pass lock, installer and TLS wiring | `TestRetentionAPI`, `TestRetentionClientSnapshotValidation`, `TestPostgresRetentionSnapshotFailure`, `TestRetentionPassOverlap`, `TestPostgresRetentionPass`, `TestInstallerRetention` |
| Oldest-first, zero, active/grace, protected packs, both histories, untouched uploads, distinct usage and times, accurate partial failure and disk retry | Trace inventory and worker sequence, existing protected pack and expiry operations, usage holder, engine and pack audit | `TestRetentionTraces`, `TestPostgresRetentionPassPartialFailure`, `TestPostgresRetentionPass`, `TestPostgresRetentionUsage`, existing pack protection and history tests |
| Reuse after selection and during unlink plus stale delayed report | Pinned native directory handle, creation-aware pack/expiry operations, guarded report, deletion-order handoff | `TestPostgresRetentionPassReuse` and `TestRetentionTracesPinnedDirectory`; real owner-deletion proof in PR 2.4.13, cited by PR 2.4.15 |

## Risks and Rollback/Recovery

Suspend new Jobs and wait for active Jobs to finish before incident intervention, shared-volume migration, or a coordinated backup. Genuine scan and database failures stop the affected work, preserve successful usage and return to the disk on the next pass. Process interruption releases the OS lock and leaves no resumable work item. An operator must preserve the stable lock inode for live contenders. A rollback can suspend/remove the CronJob and revert the dedicated service/certificate/Go wiring. Files already removed under the observed quota require the existing storage backup recovery if restoration is necessary.

Fresh Initialize and Recover treat an existing retention CronJob as a partial
installation, alongside the existing storage and workload checks. Reconcile
continues to update the named CronJob without manually starting a Job.

The private snapshot, trim and report routes serve only the installed workload.
PR 2.4.10 uses `RuntimeState.retentionUsage.get` with the current namespace and
history UUID for the Manager read across REST, MCP and the browser.

## References

- [Cleanup pass and measurement contract](../future/go-backend-roadmap.md#trace-cleanup-job) · [Pack protections](../future/go-backend-roadmap.md#pack-history) · [Quota visibility](../future/go-backend-roadmap.md#quota-visibility)
- [Retained-file producer](../future/java-execution-engine-roadmap.md#application-diagnostics-and-retained-traces) · [Phase completion](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence)
- [Quota handoff](../tickets/PR-2.4.10-show-application-quotas.md) · [Deletion handoff](../tickets/PR-2.4.13-finish-application-deletion.md) · [Phase-close handoff](../tickets/PR-2.4.15-verify-phase-four-diagnostics-and-deletion.md)
