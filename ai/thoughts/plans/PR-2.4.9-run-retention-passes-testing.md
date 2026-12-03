# Full Cloud Retention Pass Testing Plan

## Change Summary

Prove the installed, mutually authenticated five-minute worker against real disk and disposable backend owners. Test the snapshot and retention behavior without invoking installed services. Verify file and report isolation at both namespace-reuse race windows. [Implementation plan](PR-2.4.9-run-retention-passes.md) · [Ticket](../tickets/PR-2.4.9-run-retention-passes.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Admission | Concurrent passes or incomplete startup data permit cleanup | Snapshot wire tests, competing real pass locks, installer schedule fixture |
| Scope | Invalid override, reload or one application's I/O error influences other apps or later stages | Real config reload and DB fixture, deterministic failure matrix, direct filesystem and database assertions |
| Files | Wrong order or eligibility, unused file identity, reopened replacement directory | Controlled trace timestamps and canonical names, late candidate and open-handle lifecycle races |
| Storage and evidence | Wrong pack count, rollback or stale report, missing partial audit | Real Go pack/SQLite operations over worker HTTP, captured log records, fixed clocks |
| Installation | Workload mounts other data, mutable PVC, accepts another credential or shares public ingress | Rendered Kubectl action assertions, exact TLS identity tests, public listener denial |

## Existing Coverage and Environment Constraints

- `retained_runs_test.go` and `traceanalysis/retained_summary_test.go` cover canonical discovery, malformed records and bounded evidence. Reuse existing trace fixture writers and direct content comparisons. Active and policy-grace traces should be represented by actual finalized or active names and real terminal policy/error evidence.
- `application_retention_integration_test.go`, `pack_store_test.go` and `application_history_test.go` cover protection changes, concurrent publication, identity rechecks, both histories and transactional expiry. Run them alongside pass integration. Use temporary roots and the existing creation/history clock seams. Real PostgreSQL fixture setup in `database_integration_test.go` requires a disposable loopback fixture and creates short-lived databases. Use `t.Cleanup` and bounded channels for gates.
- `installer_test.go` uses a local fake kubectl, Powershell and a test Kubernetes context. Inspect rendered events from the existing fixture. Do not run installer or workload commands against the active kubeconfig. Test TLS with generated ephemeral keys and a loopback listener and never persist production secrets.
- Use Go 1.26.5, Node 24.18.0 and npm 12.0.2. The project's existing pinned local Java engine suite can exercise the real producer. This change introduces no producer, fixture or frontend wire changes. Prior retained-run producer verification is available in [PR 2.4.7](PR-2.4.7-inspect-retained-runs-testing.md). Existing hosted issuer and required-live checks stay opt-in.

## Failing Test First

- Name: `TestInstallerRetention`
- Type: Installer render and operation contract
- Location: `platform/deploy/k3s/installer_test.go`
- Arrange/Act/Assert: Run the established Initialize fixture with the fake kubectl. Assert a CronJob called `loomspan-retention` is applied after the validated backend wiring and check schedule, mounts and identity.
- Expected pre-fix failure: No CronJob is rendered. Capture the failing fixture before adding the manifest so missing implementation is distinguished from an unavailable fixture tool.

## Tests to Add or Update

### 1. `TestRetentionConfigSnapshot` and `TestRetentionAPI`

- Type and location: Config and transport tests in `platform/internal/cloudconfig/config_test.go` and `platform/internal/cloudbackend/retention_api_test.go`.
- Proves: An already captured projection retains both exact quota defaults, accepted effective overrides including zero and valid absent namespaces, and canonical skips through reload. Mutating exported containers does not change live config. Missing required JSON fields including zero-capable values, null sections, omission, truncation or trailing data, duplicate or invalid creation identifiers, invalid quotas and contradictory names reject the entire snapshot before worker side effects. A complete empty snapshot is accepted. With no runtime, or if inventory cannot complete, the authenticated snapshot request returns unavailable and the caller makes no app requests. Force an inventory error through a temporary DB with a missing table or connection; include a validation failure after one valid row/entry to prove a partial list cannot escape.
- Inputs and isolation: Short-lived test CA, correct server name and retention client URI, a trusted same-issuer certificate for the wrong peer, an unrelated CA, and real TLS exchange on loopback. Missing/wrong client certificates, wrong server name, application or Console bearer credentials, invalid JSON/body bounds and wrong HTTP methods cannot call owner operations. Inspect the production public handler with a browser handler installed and assert there is no internal response, including on the internal prefix. Verify the HTTP client's redirect rejection without touching any non-fixture endpoint.

### 2. `TestRetentionPassOverlap` and `TestRetentionCommand`

- Type and location: Local kernel/file and command tests in `platform/internal/cloudbackend/retention_pass_test.go` and `platform/cmd/loomspan-cloud/retention_test.go`.
- Proves: Hold the first pass after acquiring the actual lock, run a second instance on the same temporary trace root and observe immediate overlap skip with zero snapshot calls and zero mutations. Release normally and on a canceled/failed pass, then prove a fresh instance takes the same inode and repeats a fresh scan. Verify a replaced/symlink/nonregular lock path fails closed. A local two-process lock probe can reuse the Go test binary, following the existing self-spawn pattern in `publication_dispatch_integration_test.go`. It does not establish deployed cross-node semantics.
- Command boundary: Verify the `--run-retention-pass` mode invokes only the one-shot peer and never opens public/startup dependencies. Use an injected clock and delay to show a pass ending before a tick exits immediately, a pass finishing just after crossing a tick keeps its Job active past that tick's 10-second creation deadline, an already-late finish exits immediately, and a contending worker does not wait. Verify skip disposition and graceful termination through the binary dispatch. Use temp roots and test TLS credentials. Assert configuration and lock initialization failures cannot reach cleanup.

### 3. `TestRetentionTraces` and `TestRetentionTracesPinnedDirectory`

- Type and location: Real temporary filesystem, `platform/internal/cloudbackend/retention_traces_test.go`.
- Proves: Canonical durable ALWAYS traces, ONERROR failures, active and abandoned writes, successful ONERROR and NEVER grace files even with finalized suffix, unsupported/malformed terminal evidence, noncanonical names, symlinks and unrelated files. Set mtimes opposite to terminal timestamps and use tied completion times to prove deterministic chronological trimming and exact-fit behavior. Zero removes all and only eligible files. A fresh complete scan reports exact bytes and count, counts newly finalized eligible runs, measures zero for a missing app directory, and fails for unreadable/unsafe scope. Include an already missing selected file and a file replaced in the same directory before the identity recheck. Directly compare bytes for all retained inputs and other applications.
- Pinned-directory race: Pause after the production helper opens the selected namespace and gets a valid Go eligibility result. Move the old directory aside, create a new directory under the same namespace and write new trace bytes at the identical path. Resume original unlink against its handle. Verify the replacement bytes survive, irrespective of the fate of the old candidate. Also cover true disappearance of a handled old file. Use real filesystem operations and release the gate in cleanup. Require the Windows/local supported-platform race fixture to execute. Keep the real owner deletion variant under PR 2.4.13.

### 4. `TestPostgresRetentionPassPartialFailure` and `TestPostgresRetentionUsage`

- Type and location: Pass orchestration and receiver integration in `platform/internal/cloudbackend/retention_pass_test.go` and `retention_pass_integration_test.go`.
- Proves: Across separate cases inject failure after the first engine unlink, during final engine scan, after a successful pack unlink, at history expiry and before Go accepts the report. Every case asserts the call sequence, namespace and step diagnostic, correct count/bytes for only successful removals, preservation of the last successful pair, and successful processing of another namespace. Include a real Go pack test that returns an error after one successful unlink, logs accurately on the Go side and distinguishes missing/replaced candidates from removals. Clear the failure and verify the next pass sees only remaining files and measures correctly without a continuation token. A lost acknowledgment after successful acceptance keeps the report already recorded by Go.
- Report receiver: Prove zero as a measured value, separate fixed timestamps and byte counts, rejection of invalid/missing times, no change from delayed older report, rejection of mismatched creation/Deleting states, preservation across runtime reload and empty usage after a new backend starts. Inspect the internal getter by exact creation. Expiry errors leave both tables as they were before the failed SQLite transaction.
- Doubles: Inject failures immediately around irreversible boundaries so successful unlinks and the actual reporting and expiry code are still checked in applicable cases. A synthetic stale report can deliberately bypass worker failure handling and exercise the real receiver.

### 5. `TestPostgresRetentionPass` and `TestPostgresRetentionPassReuse`

- Type and location: Production-path HTTP/mTLS, PostgreSQL, SQLite and filesystem integration in `platform/internal/cloudbackend/retention_pass_integration_test.go`.
- Main pass: Create eligible apps, a skipped namespace with a valid namespace and invalid override, a sole Deleting app and a namespace with an explicit zero override. Seed different-sized traced files, protected and eligible packs, persistent uploads and both histories. Pause after fetching the snapshot and reload different valid limits plus a corrected override, and make a previously valid namespace invalid. Resume and assert the old overrides/defaults/skips apply to every remaining app in the current pass. A later pass sees the correction and the newly invalid namespace without affecting the rest. Confirm direct raw files, SQLite rows before/at/after cutoff and independent reported sizes and observation times. Prove each app calls Go trim once and both histories through one expiry call. Use existing Stage/Publish helpers to set protected digests. In another pass transition a selected app to Deleting before its next cleanup step; the live check rejects it without disabling the other apps.
- Reuse: Pause after selection with the exact candidate fingerprint and before the fresh creation check. Use fixture SQL to enter Deleting, remove the old trace and pack directories before releasing the row, and recreate the same namespace and slug. Write different data at identical filenames, then resume the isolated worker and post the original creation report to the actual authenticated receiver. Verify new trace, pack, history and existing usage are byte-for-byte intact. Exercise a valid new pass to distinguish protection from a fixture that cannot trim. Real owner deletion and coexistence with live diagnostics are verified by PR 2.4.13 and PR 2.4.15 respectively.

### 6. `TestInstallerRetention`

- Type and location: Fake Kubernetes installer integration, `platform/deploy/k3s/installer_test.go`.
- Proves: Prepare does not deploy retention. Initialize, Reconcile and Recover apply one named CronJob only after prerequisites, storage validation and backend apply. A storage or identity prerequisite failure keeps the new workload unapplied. The rendered CronJob has the agreed schedule, overlap and retry controls, same image, rootless security and token-disabled pod. Assert the precise writable trace subPath and read-only client cert projection with no other data mounts. The backend keeps public 8080 plus separate TLS 8081 and certificates. Only the dedicated internal ClusterIP targets TLS. Check both Certificate identities, usages and Secret isolation, existing engine egress trust behavior and absence of Traefik forwarding. Assert reserved Secret name validation and no manual Job creation on reruns. Reuse recovery fixtures to check trace data mounts on restored storage and no change to Go-only history ownership.

## Safe Verification Commands

Run these commands from `platform/`. For PostgreSQL, set the established disposable fixture variables `LOOMSPAN_TEST_PGPORT`, `LOOMSPAN_TEST_PGUSER`, `LOOMSPAN_TEST_PGDB` (a dedicated `loomspan_test_*` database), and `LOOMSPAN_TEST_PGPASSWORD_FILE` (absolute password file). The tests use only loopback and the fixture role must be able to create isolated databases. Do not print credential values. Confirm the new Go and installer tests show `RUN` rather than `SKIP` in verbose results.

- Red: `go test -p 1 -count=1 -v ./deploy/k3s -run '^TestInstallerRetention$'` before adding the manifest.
- Focused: `go test -p 1 -count=1 -v ./internal/cloudconfig ./internal/cloudbackend ./cmd/loomspan-cloud ./deploy/k3s -run 'Test(Retention|PostgresRetention|PostgresPackRetention|PackRetentionInventory|ApplicationHistory.*Expir|InstallerRetention)'`
- Related: `go test -p 1 -count=1 -v ./internal/cloudbackend ./internal/cloudconfig ./internal/traceanalysis ./cmd/loomspan-cloud ./deploy/k3s`
- Race: Set `$env:PATH = 'C:\msys64\mingw64\bin;' + $env:PATH` and `$env:CGO_ENABLED = '1'` in the same shell, then run `go test -race -p 1 -count=1 -v ./internal/cloudbackend -run 'Test(Retention|PostgresRetention|PostgresPackRetention)'`. Repeat required local loopback, DACL or rename checks with narrow host execution if the sandbox produces the already observed access failure. Keep the same temp roots and commands.
- Full safe suite: `go test -p 1 -count=1 ./...`, `go run ./internal/buildtool framework-inputs verify`, and `go run ./internal/buildtool verify` with the target handling below. The canonical buildtool gate checks exact Go and frontend pins, typechecks and tests the locked frontend, builds assets, and tests Go packages. Use the local locked npm cache and prepared pinned Framework inputs as in the preceding ticket.
- Source checks: `git diff --check b6c1d7c` and `gofmt -l` with the changed Go paths, expecting empty output. Verify the pre-existing untracked log remains unopened.

### Strict Framework input handling

The pre-existing ignored root directory `.framework-inputs/target` is outside the strict manifest. If present, use one PowerShell session. Resolve the workspace root, the `.framework-inputs` parent and the exact child directory, and check the directory and parent are physical directories with no reparse point within the workspace and that `git check-ignore -- .framework-inputs/target` identifies exactly that path from the workspace root. Verify an absent unique sibling hold path at the workspace root, outside `.framework-inputs`. With literal absolute paths move exactly that directory inside a `try`, verify it is absent at the source and present at the hold path, and run the strict Framework, canonical build and full Go gates while held. In `finally`, restore the same directory and verify the original presence and hold absence. Preserve both directories and report the issue if an unexpected replacement appears. Use the ordinary commands directly when there is no target directory. [Previous successful procedure](PR-2.4.8-trim-packs-and-expire-history-testing.md#safe-verification-commands)

## Optional Developer Checks

In an operator-designated non-production installation, PR 2.4.15 records deployed scheduling and job logs, cross-node lock contention/release, same-directory atomic rename, mount isolation, and retained lookup after an engine replacement. These checks are deferred until that environment is provided. PR 2.4.13 owns the required actual owner-deletion overlap test in the local stack.

## Implementation Verification

- The initial `go test -p 1 -count=1 -v ./deploy/k3s -run '^TestInstallerRetention$'` failed at the missing CronJob before the manifest was added. The completed fixture passed and verified the schedule, both TLS certificates, trace-only storage scope, ordering and Reconcile. The recovery and broader installer fixtures passed with new identity and workload resources on the restored trace mount.
- The focused command passed against disposable PostgreSQL and SQLite, including the actual private TLS listener and worker, two-process lock contention and release, live configuration reload, both pathname race windows, stale report rejection, and all six failure and retry cases. The Windows sandbox blocked loopback PostgreSQL and lacked native filesystem privileges used by the fixtures. The scoped host rerun exercised those checks.
- The related package command and focused race command passed. `go build -p 1 ./cmd/loomspan-cloud ./internal/cloudbackend` passed with `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`.
- With the retention worker projection confirmed absent and a deliberately invalid public origin, `go run ./cmd/loomspan-cloud --run-retention-pass` exited at private TLS initialization as expected. The command reached its one-shot path before the public origin check or browser asset startup.
- The strict Framework input check passed all 233 locked files. The canonical gate passed with the pinned Go, Node and npm versions, the cached offline install, frontend typechecking, all 677 frontend tests, the production asset build and Go tests. The fresh full Go suite passed with the same disposable database fixture. The PowerShell session restored the original ignored Framework target and confirmed the hold path was absent.

## Exit Criteria

- [x] The initial installer fixture fails on the missing CronJob before implementation and passes after.
- [x] Focused filesystem, mTLS, worker, PostgreSQL, SQLite and installer checks pass with required local fixtures. Both deterministic race windows execute and preserve the replacement creation.
- [x] Positive and zero quotas, skips and correction, true byte and time reports, protected packs, physical expiry in both tables, durable upload survival, partial audits and fresh retry have direct executable assertions.
- [x] Related, full safe, strict pinned-input, canonical build and focused race checks pass, or any genuinely unavailable gate has a concrete disposition and named owner under the preapproved handoff.
- [x] Tests leave the pre-existing Framework target and unrelated developer file in place and use only temporary data and explicitly scoped local services.
- [x] Phase-close installation observations and owner-deletion proof retain their named handoffs and are recorded separately from completed local verification.
