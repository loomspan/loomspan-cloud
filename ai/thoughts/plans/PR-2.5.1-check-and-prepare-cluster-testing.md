# K3s cluster check and namespace preparation testing plan

## Change Summary

Verify the Go installer against a local kubectl process fixture before either namespace exists and again after Prepare. Prove the verb and manifest boundaries of both commands and confirm that operator-managed input Secrets and engine Pod Security settings survive a repeat run.

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Explicit targeting | A default or wrong kubeconfig context receives the call. | Check each recorded argument vector and require zero process calls on invalid invocation. |
| Read-only and diagnosis | A manifest, dry run or probe reaches the API, or a Forbidden read looks like an absent component. | Named `get` allowlist, empty stdin documents, full fixture-state equality, and distinct status assertions on success and failures. |
| Capability detection | Volume APIs, route timeout schema or issuer conditions yield a false success. | Mutate one known-good prerequisite at a time and verify its specific failure and aggregate check exit. |
| Namespace ownership | Prepare modifies other resources, drops Secrets or relaxes restricted policy. | Inspect both applies and compare namespaces, policy settings, and operator input Secret fixtures before and after the second call. |
| Cluster reachability | A command fails before reporting its target, or Prepare reports completion after a failed apply. | A fixture that refuses an API read or namespace apply must show an actionable failure and the selected context. |

## Existing Coverage and Environment Constraints

`platform/deploy/k3s/installer_test.go` uses `TestMain` to dispatch a copied Go test executable as kubectl. It records argument vectors and manifests, stores JSON fixture state and models Forbidden and apply conflict. Reuse this executable and fixture state for `cli_test.go`. Extract PowerShell-independent fixture setup from `setupInstaller`, leaving the existing PowerShell runner to resolve `pwsh` separately. Ensure the Go tests run without PowerShell. Use the current fake context, a temp fixture path and unusable sentinel kubeconfig. The existing PowerShell scenarios need `pwsh` 7.4 or newer. [Fixture harness](../../../platform/deploy/k3s/installer_test.go)

The fake models submission and selected resource state. Kubernetes field-manager conflicts, admission behavior, real network reachability and storage behavior require a configured disposable environment. Routine local commands use no live kubeconfig, cluster or Postgres service.

## Failing Test First

- Name `TestGoInstallerCheckBeforePrepare`.
- Type local command and subprocess contract.
- Location `platform/deploy/k3s/cli_test.go`.
- Arrange a healthy fixture containing only the prerequisite resources. Run `check` with the fixture's explicit context and issuer. Require success, the selected context, verified API observations, an unverified cross-node probe, no pre-install input error and exactly the intended named read events.
- With the command scaffold in place, capture its failure to produce a verified check and read events before implementing checks. Continue with missing and unreadable cases after the first test demonstrates the gap.

## Tests to Add or Update

### 1. `TestGoInstallerArguments`

- Type CLI contract in `platform/deploy/k3s/cli_test.go`.
- Cover `--help`, missing or blank context for both commands, missing or invalid issuer for `check`, unknown commands and stray arguments. Assert invalid invocation diagnostics and zero kubectl events. Help succeeds with no events.

### 2. `TestGoInstallerCheckBeforePrepare`

- Type CLI and fake kubectl subprocess in `platform/deploy/k3s/cli_test.go`.
- Require named `get` calls for the deployment, CRDs, CSIDriver, manager and designated ClusterIssuer. Match appropriate namespaces, the explicit context, JSON output, `--ignore-not-found` and timeout. Require no manifest documents and snapshot fixture state before and after. Assert status and the unverified reason for cross-node locking and distinguish the operator inputs from blockers.
- In a missing-prerequisite subtest, remove a resource such as the Longhorn CSIDriver. Require nonzero status, selected context, a resource-specific `missing` observation, independent verified observations and the same read-only boundary.
- In an inspection failure subtest, make one resource Forbidden. Require nonzero status and `unverified` for that resource, with context and the inspection reason. Require the same read-only boundary and state equality. Include a malformed JSON case for the read decoder or its CLI path to verify unreadable output cannot masquerade as an absent resource.

### 3. `TestGoInstallerCheckCapabilities`

- Type table-driven component or subprocess tests in `platform/deploy/k3s/cli_test.go` or `platform/deploy/k3s/check_test.go`.
- Include Traefik and Longhorn older or non-stable image tags, versions above minimum with numeric comparison, unready workloads, Traefik missing entrypoint/provider or carrying inherited middleware, absent route timeout fields or unserved version, unserved Certificate `v1`, and a missing, not Ready or stale issuer. Retain a positive case for the expected versions and a matching observed generation. Include the existing fixture's Ready issuer without observed generation.

### 4. `TestGoInstallerPrepareRepeat`

- Type CLI and fake kubectl subprocess in `platform/deploy/k3s/cli_test.go`.
- Clear installation namespaces and Secrets, then call Prepare with only its explicit context. Require a single server-side apply using the existing field manager and stdin, with exactly the two expected Namespace documents and the engine `restricted` enforcement label. Verify both namespaces in fixture state. Check that the command never adds a force-conflicts flag.
- Write the two synthetic operator input Secrets to fixture state after management namespace creation. Seed engine `enforce-version`, `audit` or `warn` and unrelated operator namespace labels. Run Prepare again. Assert the same apply target set, equality of both stored Secrets, correct engine restriction, and preservation of the additional settings. Use fixture event slices for each command so operator fixture seeding cannot be mistaken for an installer write.
- Run Check against the prepared fixture, require success and compare fixture state and events to show the same read-only scope before and after preparation.

### 5. `TestGoInstallerPrepareApplyFailure`

- Type CLI and fake kubectl subprocess in `platform/deploy/k3s/cli_test.go`.
- Configure the fixture to refuse the namespace apply. Require nonzero status, context and apply error without a success message or a second mutating operation. Verify no implementation retry or force applies implicitly. Clear the fixture error and show that an explicit rerun succeeds.

### 6. `TestGoInstallerPrepareTerminatingNamespace`

- Type CLI and fake kubectl subprocess in `platform/deploy/k3s/cli_test.go`.
- Return a successful JSON apply response in which either namespace has a deletion timestamp. Require nonzero status, a namespace-specific diagnostic and a single kubectl apply.

### 7. `TestGoInstallerPrepareWeakenedEngineNamespace`

- Type CLI and fake kubectl subprocess in `platform/deploy/k3s/cli_test.go`.
- Model namespace admission replacing the submitted `restricted` enforcement level with `baseline`. Require nonzero status, a diagnostic naming the required engine policy, and a single kubectl apply submitting the original restricted policy.

## Safe Verification Commands

Run these from `platform`.

- Focused `go test ./deploy/k3s -run '^TestGoInstaller' -count=1`.
- Related `go test ./deploy/k3s ./cmd/loomspan-installer -count=1`, which includes the existing local PowerShell fixture suite when `pwsh` is installed.
- CLI smoke `go run ./cmd/loomspan-installer --help`. This path must avoid kubectl entirely.
- Broad Go suite `go test ./...`. Check the actual outcome and record any unrelated local dependency failure explicitly.
- Linux build smoke `GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -o /tmp/loomspan-installer-amd64 ./cmd/loomspan-installer` and the equivalent arm64 build with its own output, from a POSIX shell. On Windows set the same variables only in a child PowerShell process, use temp output paths, and report exact commands used. Compiling proves the target builds, while Linux and WSL2 runtime checks belong to PR 2.5.11.
- Platform build verification `go run ./internal/buildtool verify` with npm offline for this local pipeline sequence. The command requires its configured Go, Node and npm toolchains, Framework inputs and cached frontend dependencies. If prerequisites are unavailable, record the actual failure and continue the self-contained installer checks. [Platform verification policy](../../../platform/AGENTS.md#verification-commands) · [Build phases](../../../platform/internal/buildtool/pipeline.go)

## Optional Developer Checks

- PR 2.5.11 verifies read-only inspection and actual namespace state on disposable K3s, Linux lifecycle, first installation from WSL2, and cross-node locking and atomic rename. These checks do not run implicitly in the ticket fixture. [Installer rehearsal ticket](../tickets/PR-2.5.11-verify-installer-cutover.md)
- PR 2.5.19 owns released bundle and public-path verification. [Public beta ticket](../tickets/PR-2.5.19-verify-public-beta.md)

## Exit Criteria

- [x] Record the initial failing test result before the implementation supplies the missing behavior.
- [x] Run the new Go installer cases without a live kubeconfig and require both acceptance criteria to be demonstrated by fixture results.
- [x] Run the related fixture suite, CLI help and broad safe local Go checks. Record any environmental blockers and whether a later ticket owns the deferred check.
- [x] Record successful and failed `check` paths with the explicit context, distinct statuses, no writes or submitted manifests, and unchanged fixture data.
- [x] Prove repeat Prepare applies only two Namespace documents and preserves cluster fixture inputs and engine security settings.
- [x] Identify pending live checks by their receiving ticket and distinguish them from executed tests.

## Implementation Verification

- The scaffold test failed as expected with `check is not implemented` from `go test ./deploy/k3s -run '^TestGoInstallerCheckBeforePrepare$' -count=1`. The current `go test ./deploy/k3s -run '^TestGoInstaller' -count=1` passes, including the missing, forbidden and malformed prerequisite paths, the repeat Prepare and explicit retry cases, and the prepared-cluster check.
- `go test ./deploy/k3s ./cmd/loomspan-installer -count=1` passes, including the existing PowerShell fixture tests. `go run ./cmd/loomspan-installer --help` succeeds. Both Linux architectures compile with `GOOS=linux` and `CGO_ENABLED=0`. Runtime and storage verification on Linux, WSL2 and disposable K3s is assigned to PR 2.5.11.
- `go test ./...` passed the installer and K3s packages. Unchanged standalone Console packages failed to protect Windows test workspaces and profiles in this sandbox, reporting `path DACL is not protected`. Retrying `go test ./internal/workspace -run '^TestOpenWorkspaceCreatesExactProtectedLayout$' -count=1` with a separate workspace temp directory returned `protect work directory: Access is denied.` Run the combined-platform suite on a host that supports the Windows ACL tests during the independent-version rehearsal for PR 2.5.6 and candidate verification for PR 2.5.17.
- Offline `go run ./internal/buildtool verify` stopped at the existing ignored `.framework-inputs/target` directory, which falls outside the locked inputs for commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. A verification-only temporary copy built from the local Git tree and installer edits successfully materialized the lock's 233 files from local Framework objects. In that copy, verify stopped at the toolchain check because it requires Node.js 24.18.0 and the host supplied 24.22.1. Run the combined-platform build with clean materialized inputs and the pinned tools in PR 2.5.6 and PR 2.5.17.
