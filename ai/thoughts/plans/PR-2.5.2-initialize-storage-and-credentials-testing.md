# PR 2.5.2 storage and credential bootstrap testing plan

## Change Summary

Test Go Initialize from the checkout at its CLI and kubectl boundaries. It must validate current prerequisites, seed separate encrypted storage and establish installation credentials, then expose the verified bootstrap state. Tests exercise interruption both before and after committed API writes. [Ticket](../tickets/PR-2.5.2-initialize-storage-and-credentials.md) · [Implementation plan](PR-2.5.2-initialize-storage-and-credentials.md)

## Impacted Areas and Risks

| Area | Risk | Planned evidence |
| --- | --- | --- |
| CLI and preflight | Wrong context, stale inspection, invalid TLS or a foreign/additive policy permits writes | Check the new invocation and live prerequisite reads against the exact context. Inject changed results, invalid input and inspection errors. Verify committed resources and prompt counts. |
| Longhorn and trace mounts | Retained volumes or encryption linkage are replaced or misidentified. A broader share reaches the engine. | Check PVC/PV/Longhorn/Service identities, crypto references, retained modes and exact trace subpath. Check workload mount templates and verify bad bindings stop before jobs or credentials. |
| Filesystem initialization | A signal or wait error causes SQLite reinitialization or seed overwrite | Resume from the same Job and binding. Verify existing records survive with real SQLite. Confirm shared Job seed and recovery-copy behavior on the fixture boundary. |
| Secrets and Certificates | A retry changes the passphrase or either independent key, or uses the wrong issuer or usages | Check immutable shape, original identities, copy equality, protected-key mount and Certificate request spec with synthetic bytes kept out of events. |
| Progress record | An orphan/foreign object or missing record is mistaken for resumable state | Inject lost response, resourceVersion conflict, foreign descendants and missing or replaced recorded resources. Verify recovery diagnostics and absent dependent writes. |

## Existing Coverage and Environment Constraints

`platform/deploy/k3s/installer_test.go` runs the repository's fake kubectl as a separate process, validates the explicit context, and supports a persistent state fixture and safe event records. Reuse `setupKubectlFixture`, `runFakeKube`, and the existing PowerShell operator-contract tests. Extend the fake with realistic create/apply JSON, versioned replace/UID preconditions, Job condition results, and per-call failures needed by the new cases. Preserve existing PowerShell behavior and fixture API outputs. Keep input fixture Secrets synthetic and record only attributes needed to compare format and equality.

`platform/internal/cloudbackend/application_history_test.go` exercises real SQLite initialization, recovery validation and both tables. `platform/internal/credentialprompt/prompt_test.go` confirms both a terminal requirement and no echo. No test assumes a live K3s cluster, registry, working WSL2 kubectl or test database.

PR 2.5.1 recorded pre-existing Windows DACL failures in standalone Console tests. It also recorded buildtool Verify stopping at an extra ignored Framework `target` directory and the wrong pinned Node version in an isolated retry. Check availability without fetching or editing the dependencies. Report blocked or failing commands separately from the required installer checks. [Prior verification](PR-2.5.1-check-and-prepare-cluster-testing.md#implementation-verification)

## Failing Test First

- Name — `TestGoInstallerInitializeStorage`
- Type — normal CLI path with the local fake kubectl
- Location — `platform/deploy/k3s/initialize_test.go`
- Arrange prepared namespaces, healthy prerequisites and valid operator inputs with an exact seed file and a synthetic prompt. Invoke Initialize. Assert a bootstrap-complete result, a finalized record and successful history and shared initialization.
- Before the implementation the CLI reports `Unknown command "initialize"`. Capture this intended failure before adding the new implementation.

## Tests to Add or Update

### 1. `TestGoInstallerInitializePreflight`

- Location — `platform/deploy/k3s/initialize_test.go` with CLI argument coverage kept beside the existing cases in `platform/deploy/k3s/cli_test.go`.
- Require the explicit context, issuer, hostname and input files/Secret selectors. Help and invalid arguments avoid kubectl. An invalid or unavailable interactive prompt on a fresh cluster stops without storage writes or echoed input.
- Remove a required cluster read after a successful Check, then try with Check skipped. Independently use an unready/stale ClusterIssuer and a Forbidden inspection. Give the fixture missing or terminating namespaces, invalid ingress hostname/key/currentness, missing selected Postgres key, server dry-run denial and an extra engine policy that could reopen the boundary. Require a named diagnosis, no committed provisioning writes, and no prompt for cluster or input faults. Confirm operator inputs remain unchanged.

### 2. `TestGoInstallerInitializeStorage`

- Location — `platform/deploy/k3s/initialize_test.go` using the existing fake subprocess and local test prompt.
- Assert the passphrase Secret appears before both StorageClasses. Compare both classes and PV Secret references to the same immutable name/UID and verify regular encrypted Longhorn RWX and RWO, retained PV semantics and independent identities. Check the history Job's exclusive mount and `--initialize-history`, the shared Job's data/seed/key mounts, invocation order and completion, keepalive mount, and engine PV/PVC exact NFS path and options. Confirm the normal workload templates still mount only their approved subpaths and Go's separate history claim.
- The synthetic fixture observes exact seed bytes on the shared Job's input, a valid variable key projected to the Job, and one matching protected key copy in fixture storage. Check the shared Job's maintained command keeps the root-owned, permission-constrained copy and seeds only the intended configuration. Distinguish manifest and simulation checks from filesystem evidence.
- Verify both namespace-local Console copies are immutable and equal, the variable key stays separate, and all five Certificate requests carry the selected issuer plus intended SANs/usages and Secret targets. Compare credential properties in memory with boolean assertions. Ensure no key bytes in test diagnostics, fixture events, CLI arguments, progress data or UI output.
- Assert the final record pins both claims/PVs/volumes, the share Service, trace PV/PVC and Secret identities. Assert no initialization success URL, no backend/engine Deployment or retention CronJob, and seed removed only after final record. Test that `initialize` completed rerun returns verified bootstrap state without new storage resources, rerunning Jobs or asking for the passphrase.

### 3. `TestGoInstallerInitializeStorageRetry`

- Location — `platform/deploy/k3s/initialize_test.go`.
- Inject a successful create with a lost response before the checkpoint and an interrupted history or shared Job wait. Rerun against the same local fixture, verify reuse of the recorded Secret/Class/Claim/PV/Longhorn and Job UIDs, and confirm no bootstrap Job is recreated once recorded. Check that the pending phase resumes with the original seed, variable key, distinct volumes and stored contents.
- Simulate a version conflict on the progress record and allow a later invocation to read the version and persisted winner. Simulate interrupted seed cleanup after finalization. Require the next run to leave all durable IDs and credentials stable and delete only the original seed.
- Use the fake's success/failure/request traces and explicit identity assertions, including prompt count and original input byte equality, rather than inferring reuse from an exit code.

### 4. `TestGoInstallerInitializeCredentialRetry`

- Location — `platform/deploy/k3s/initialize_test.go`.
- Interrupt the engine Console copy creation after the management copy succeeds. Verify the retry uses the original key in both namespaces. With a complete marker, remove one copy and check the valid survivor repairs the pair, then remove both and require named recovery without generating a new key. Exercise disagreement, malformed shape and a new valid-looking key that does not match the marker. Verify missing recorded passphrase or variable key requires recovery without prompting or writing replacements. Ensure credential fault messages contain only resource and requirement details.

### 5. `TestGoInstallerInitializeStateFault`

- Location — `platform/deploy/k3s/initialize_test.go`.
- Test a missing record with retained PV or managed objects, a foreign unrecorded resource, checkpoint identity mismatch, recorded claim/backend volume replacement, substitute seed, failed or missing known Job and invalid share path or spec. Use realistic Kube defaulted values and controller-created bindings. Record the fault by resource and assert no use of the affected Job, storage mount or credential downstream. For drift already present on entry, require no dependent committed writes.
- Include at least one partial projection case where a trace PV is recorded and the trace PVC is pending, so recovery checks distinguish an expected prefix from an orphan.

### 6. Sqlite and terminal regressions

- Location — `platform/internal/cloudbackend/application_history_test.go` and `platform/internal/credentialprompt/prompt_test.go`.
- Reuse `TestApplicationHistoryStoreAvailabilityAndRecovery` to verify both tables with actual SQLite files. It checks that validating an absent database creates nothing, that exclusive initialization refuses a prior file, and that invocation and operations records remain readable after moving a valid database. Extend prompt coverage for the passphrase and its labels as needed, preserving existing Console prompt behavior. Verify neither prompt renders the supplied value.
- `TestGoInstallerInitializeRejectsChangedHistoryJob` checks admission results that override the history initializer or shift its mount away from the volume root. `TestVolumePassphraseInterrupt` uses a Linux pseudoterminal to verify Ctrl+C and SIGTERM exit the prompt, restore terminal settings, and discard partial input.

## Safe Verification Commands

Run Go commands from `platform`.

- Failing test first — `go test ./deploy/k3s -run '^TestGoInstallerInitializeStorage$' -count=1`.
- Focused — `go test ./deploy/k3s -run '^TestGoInstallerInitialize' -count=1` and `go test ./internal/cloudbackend -run '^TestApplicationHistoryStoreAvailabilityAndRecovery$' -count=1`.
- Related Go and PowerShell fixture coverage — `go test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1`. `pwsh` enables the PowerShell contract fixtures. No fixture uses an operator context.
- CLI help — `go run ./cmd/loomspan-installer initialize --help`. Assert the operation flags and no cluster calls.
- Linux native target builds for each architecture. In separate child shells set `GOOS=linux`, `GOARCH=amd64` or `GOARCH=arm64`, and `CGO_ENABLED=0`, then run `go build -o <writable temp path for target> ./cmd/loomspan-installer`. Record exact commands and outcomes. Build tests do not prove Linux or WSL2 runtime access.
- Full safe Go suite — `go test ./...`. Record actual package results. The earlier broad buildtool blockers apply if the same dependencies are still present. This ticket changes no combined-platform build logic. Confirm local prerequisites before attempting `go run ./internal/buildtool verify`; if unavailable, keep that verification deferred to PRs 2.5.6 and 2.5.17 and say which prerequisites are missing.
- From the repository root, run `git diff --check` and `git diff --cached --check`. Include the new untracked artifacts in the verification inventory.

## Optional Developer Checks

- PR 2.5.11 records the actual prepared namespace and RBAC, encrypted attachment and filesystem mounts, seeded YAML and both histories, explicit retained binding identities, Linux and WSL2 lifecycle, and the cross-node lock and rename proof. Use a disposable authorized cluster and the existing runbook evidence boundaries. Public verification belongs to PR 2.5.19.
- PR 2.5.3 verifies that the resulting state enables backend and engine readiness, including the installation's Certificate usage. PR 2.5.4 adds Reconcile of a stalled rollout and PR 2.5.5 adds verified recovery from retained data.

## Implementation verification

- The failing test first run of `go -C platform test ./deploy/k3s -run '^TestGoInstallerInitializeStorage$' -count=1` returned `Unknown command "initialize"` as intended.
- `go -C platform test ./deploy/k3s -run '^TestGoInstaller(Arguments|Initialize)' -count=1` and `go -C platform test ./internal/cloudbackend -run '^TestApplicationHistoryStoreAvailabilityAndRecovery$' -count=1` passed. The fixture verified fresh prerequisites, restart and conflict paths, recorded identities, seed and protected-key relationships, no early success URL, and no dependent writes after a fault. The SQLite test exercised the real history database.
- `go -C platform test ./deploy/k3s ./cmd/loomspan-installer ./internal/credentialprompt ./cmd/loomspan-console -count=1` passed, including the existing PowerShell fixture suite.
- `go -C platform run ./cmd/loomspan-installer initialize --help`, `git diff --check`, and `git diff --cached --check` passed.
- For each `$bootstrapArch` in `amd64` and `arm64`, set `$env:GOOS = 'linux'`, `$env:GOARCH = $bootstrapArch`, and `$env:CGO_ENABLED = '0'` in a child PowerShell session. `go -C platform build -o (Join-Path ([System.IO.Path]::GetTempPath()) "loomspan-installer-252-$bootstrapArch") ./cmd/loomspan-installer` passed for both targets.
- The installed kubectl sent the seed cleanup DELETE with the expected UID precondition to a loopback HTTP fixture using an isolated kubeconfig. Physical storage, actual RBAC and cluster admission remain part of PR 2.5.11.
- The host reports Node.js 24.22.1 and the combined build requires 24.18.0. Combined build verification remains deferred to PRs 2.5.6 and 2.5.17.
- `go -C platform test ./...` passed the K3s package and failed in existing Windows profile and workspace suites. Representative failures in `internal/agenteval`, artifact storage, `internal/traceanalysis`, and `internal/workspace` reported `path DACL is not protected`; the workspace lock helper exited before readiness. These match the Windows sandbox limitation recorded in PR 2.5.1. Run the complete suite on a host that supports the ACL tests during PRs 2.5.6 and 2.5.17.

## Exit Criteria

- [x] The intended missing-command failure was reproduced before implementation.
- [x] The installer and relevant SQLite and terminal tests pass. The related suite, help and both cross-builds pass, and broad environment failures are identified precisely.
- [x] Both documented acceptance criteria have executable evidence, including recovery rejection before dependent writes and absence of any success URL.
- [x] Credential comparisons record format, equality and resource relationships without reporting bytes.
- [x] Tests use only local fixtures, disposable test files and isolated builds. Live-cluster evidence is marked deferred.
