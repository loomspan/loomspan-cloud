# PR 2.5.5 Recover a cluster code review — cycle 2

## Scope and Repository State

Reviewed the ticket-scoped working tree on `main` against PR 2.5.4 commit `7225fb8`. The index was empty. The scope included the untracked Recover command, credential helpers, resource manifest, and command fixtures, plus the tracked CLI and bootstrap, Reconcile, backend key authentication, SQLite verification, and operator runbook changes. Reconstructed the command's behavior from the source and checked it against the ticket, Phase 5, durable-storage and variable-key contracts. Verification used local tests and builds.

## Findings

### [P1] Reject aliased writable directories before changing their ownership

- Location `platform/deploy/k3s/manifests/storage-bootstrap.yaml:19`.
- Scenario. A restored filesystem contains `engine-traces` as a symbolic link to the existing `packs` directory. The shared bootstrap runs before the installer projects the engine trace path. Linux `mkdir -p` accepts a symbolic link to a directory, and the original script ran `chown` and `chmod` on the aliased path.
- Impact. Recovery could normalize ownership on an unintended directory and accept a shared layout that lacks the required trace-only directory. The later trace projection depends on that directory boundary. The other writable directory roots have the same bootstrap behavior.
- Evidence. A WSL2 regression executes the embedded recovery shell script against an aliased trace directory. Before the fix it reached ownership normalization. After the fix it refused the named directory before invoking `chown`.
- Fix. Validate the three writable directory roots for symbolic links before normalizing any of them.

## Findings Resolved in This Context

The shared bootstrap manifest rejects aliased writable roots before modifying the filesystem. The Linux regression uses the actual embedded shell command and a temporary filesystem without privileged operations. The implementation plan records the restored storage layout decision.

## Acceptance-Criteria and Plan Conformance

| Requirement or decision | Code evidence | Local verification | Result |
| --- | --- | --- | --- |
| Validate restored volume identity and ownership, reuse safe interrupted bindings, and keep explicit empty history separate | `platform/deploy/k3s/recover.go:81` and `:165` select and verify the original volumes. `platform/deploy/k3s/bootstrap_storage.go:48` checks static prebind, then binds and verifies PVC/PV/Longhorn identities. `platform/deploy/k3s/initialize.go:87` chooses a history initializer or validator. | Recover argument, rejected storage, binding, retry and history fixtures. The backend SQLite recovery test opens old and explicitly empty databases and checks both histories. | Implemented |
| Keep restored data and key, verify the matching database and withhold workload apply on bad inputs | The shared initializer checks the durable config and protected file. `platform/deploy/k3s/recovery_credentials.go:59` verifies the original variable key through the temporary database-check Pod, and `platform/internal/cloudbackend/variables.go:131` uses an existing check in a read-only transaction. `platform/deploy/k3s/recovery_credentials.go:70` owns both temporary Pod lifecycles. | Recover credentials and database fixtures cover invalid inputs, stopped rollout progression and correction using the same recovered resources. The Linux shell regression verifies invalid layout refusal. Independent retained-pack and saved-upload restart tests passed. Real matching-database and restored-cluster evidence remain conditional. | Implemented with local evidence |
| Wait for both requested deployment revisions and print the completion, URL and Serving status direction in order, independently of application restore | `platform/deploy/k3s/recover.go:81` uses the deployment gate after recovery checks. `platform/deploy/k3s/rollout.go:43` checks the requested revisions. `platform/deploy/k3s/cli.go:160` emits the three success lines after it returns. Application status continues through the authorized Console, REST and MCP paths. | Recover readiness holds the two requested workloads in turn and exercises stale revisions. The Reconcile fixture covers a deadline, success after correction and retained binding identities. | Implemented |

## Active Project Guardrails

- The design lens has no active entries. The protected copy remains outside normal runtime mounts, the temporary Pod reads it through kubectl stdout held in the installer process, and the original key stays out of installer diagnostics and recorded state. The change preserves application data and its authorization boundaries.

## Open Questions and Assumptions

- None requiring a developer decision. A fixture indicates installer ordering and state decisions. The configured-environment rehearsal must establish actual mount, database and application-serving observations.

## Verification Results

- Expected red, then PASS — With `GOOS=linux`, `GOARCH=amd64` and `CGO_ENABLED=0`, ran `go -C platform test -c ./deploy/k3s -o $binary` and `wsl.exe --distribution Ubuntu --exec sh -c 'exec "$(wslpath -a "$1")" -test.run "^TestGoInstallerRecoverRejectsSharedDirectorySymlink$" -test.v' sh $binary`, using a unique temporary binary for each version. Before the patch the executable reported `unexpected chown`; after it the test passed.
- PASS — `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./cmd/loomspan-cloud ./internal/credentialprompt ./internal/cloudconfig -count=1 -timeout=20m` independently passed the Go and PowerShell fixture suite in the input worktree before the manifest fix. K3s took 708.594 seconds.
- PASS — `go -C platform test ./deploy/k3s -run '^(TestGoInstallerRecover(Bindings|History)|TestGoInstallerInitializeStorage|TestInstallerContract)$' -count=1 -timeout=10m` reran the directly affected Go and PowerShell bootstrap paths after the manifest fix.
- PASS — `go -C platform test ./internal/cloudbackend -run '^(TestApplicationHistoryStoreAvailabilityAndRecovery|TestSavedUploadAnalysisWorkspaceRecoversAfterRestart|TestRetainedPackRoutes|TestRetainedPackStorageDiagnostic|TestRestoredVariableKeyVerificationIntegration|TestApplicationVariableKeyIntegration|TestPublicationRecoveryRestore|TestRetainedPackHistoryIntegration|TestPostgresSavedUploadRoutesIntegration)$' -count=1 -v` with filesystem access for the Windows workspace ACL test. SQLite, retained-pack routes and saved upload restart passed. PostgreSQL-dependent cases skipped without a configured disposable loopback database.
- PASS — `go -C platform run ./cmd/loomspan-installer recover --help`.
- PASS — `go -C platform build -o $path "./cmd/$bin"` for `loomspan-installer` and `loomspan-cloud` with `GOOS=linux`, `CGO_ENABLED=0` and each of `GOARCH=amd64` and `GOARCH=arm64`.
- PASS — `git diff --check`, `git diff --cached --check`, and `git ls-files -m -o --exclude-standard -- '*.go' | ForEach-Object { gofmt -l $_ }` inspected the diff and checked formatting.
- NOT RUN — Repository-wide Go and buildtool verification in this review. The implementation testing record documents the broader run, the clean Framework-input requirements and corresponding follow-on tickets.

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns the authorized Linux and WSL2 rehearsal using actual restored encrypted filesystems, the matching Postgres backup, retained pack and upload data, and both history modes. Observe application serving status separately from both requested deployments becoming Ready. [Installer cutover](../tickets/PR-2.5.11-verify-installer-cutover.md)

## Disposition

`fixes-applied`. A fresh independent review is required after the manifest, regression and plan change.
