# Linux installer bundles testing plan

## Change Summary

Build and verify the Linux amd64 and arm64 installer bundles using the same completed workload image receipt. Verify archived contents, expected Cloud product version, index references and unpacked instructions, and use the actual unpacked installer for default and override selection against fixture kubectl. [Ticket](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Implementation plan](PR-2.5.8-bundle-linux-installers.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Receipt and OCI closure | A child manifest, stale source version, or mismatched role is accepted as a portable default | Known-good and corrupted local OCI trees, acceptance only for exact index descriptors and observed child/config digests, followed by the real retained PR 2.5.7 receipt rebuild |
| Link inputs | Both archives contain one host's executable, the build silently assumes a higher CPU level, or the Framework version leaks into the CLI version output | Target-specific executable metadata, mocked hostile ambient architecture settings, native and emulated version output, and a unit case with unequal Cloud and Framework versions |
| Distribution | Docker/Go tooling is accidentally required on the unpacking host, docs point at checkout paths, checksums are swapped, or operator files enter the archive | Exact entry allowlist, SHA-256 sidecars, pairwise and source byte comparison, file and fragment checks from outside the repository, execution with the packaged program as the only CLI |
| Default and override runtime | Correct metadata is displayed but the linked executable applies another image, or an override changes the other workload unintentionally | Existing independent override regression and an opt-in smoke using the extracted binary against deterministic Kubernetes fixture state |

## Existing Coverage and Environment Constraints

- `TestWorkloadImageArchiveIndexAndBlobValidation` already covers multi-platform OCI closure and registry-byte disagreement. `TestArchiveSidecarMismatchFailsClosed` and `TestReleasePackagesAreDeterministicAndContainRuntimeDebuggingSkill` cover the general archive primitives. `TestGoInstallerInitializeImageSelection` checks synthetic linker defaults with an executable and override behavior with fixture kubectl. All can be reused without a real cluster. [OCI tests](../../../platform/internal/buildtool/workload_images_test.go) · [Archive tests](../../../platform/internal/buildtool/package_test.go) · [Installer selection test](../../../platform/deploy/k3s/deployment_test.go)
- The retained candidate receipt is `platform/dist/workload-images/pr-2.5.7/workload-images.json` with both role-specific OCI archives in that same directory. Its verified Cloud version is `1.0.0-beta.10-SNAPSHOT`, Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, backend index `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120`, and engine index `sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a`. Read the actual receipt at execution time and record exact identities. The local references are at 127.0.0.1:60255. Docker pulls and OCI bytes were compared in PR 2.5.7. [Retained input and four-platform proof](PR-2.5.7-build-multiarch-images-testing.md#implementation-verification)
- The source checkout has unrelated generated Framework input residue. Build in an isolated local snapshot containing the ticket source changes, with the exact Framework commit materialized from the sibling repository. Point the tool at the original receipt directory; preserve it and its OCI files. Go 1.26.5 is the required version. The temporary Linux pinned toolchain is available inside Ubuntu WSL2 at `/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin`. Windows local Git and the supplied checkout remain unsynced. [Environment and tool evidence](../research/PR-2.5.8-bundle-linux-installers.md#dependencies-and-operational-constraints)
- The Ubuntu WSL2 host is amd64. Arm64 is executable under the Docker Desktop emulation already used for PR 2.5.7. It requires access to the authorized local Docker named pipe. Use an already present Arm-capable Linux image and verify its selection with `--platform linux/arm64`. Use no live Kubernetes, no hosted Supabase, and no GHCR pull for this ticket. Keep the real lifecycle and native Arm checks identified separately. [Lifecycle rehearsal](../tickets/PR-2.5.11-verify-installer-cutover.md) · [Native Arm candidate check](../tickets/PR-2.5.18-verify-native-arm-beta.md)
- A fixture can use known synthetic passphrase bytes for setup, as current tests already do. It should neither require the user's kubeconfig nor capture operator secrets. Do not add a credential-prompt bypass to production just for testing. [Fixture setup and version path](../../../platform/deploy/k3s/cli_test.go) · [Existing image selection fixture](../../../platform/deploy/k3s/deployment_test.go)

## Failing Test First

- Name — `TestGoInstallerArguments/--version`
- Type — CLI contract
- Location — `platform/deploy/k3s/cli_test.go`
- Arrange/Act/Assert — Use the existing `setupGoInstaller` fixture and assert `runGoInstaller("--version")` exits zero, writes exactly `release.ProductVersion()+"\n"` to stdout, leaves stderr empty and never reaches the fixture kubectl.
- Expected pre-fix failure — The current dispatcher exits 2 and reports an unknown `--version` command. The production command currently has no such path.

## Tests to Add or Update

### 1. `TestInstallerBundleReceipt`

- Type — Offline receipt/input validation.
- Location — `platform/internal/buildtool/installer_bundles_test.go`, reusing fixture helpers from `workload_images_test.go`.
- Proves — A valid retained OCI receipt provides two canonical GHCR defaults for the same two indexes. Cloud and Framework versions may differ. Both platforms are required for each workload and repo role and index digest agree with the receipt.
- Inputs/fixture — Two small distinct role-specific archives generated from `workloadOCIFixture`, synthetic verified Cloud and Framework identifiers, OCI layer contents and legitimate matching archive digests. Deliberately set Cloud beta.11 and Framework beta.10 (using the same syntax as the package metadata).
- Doubles or boundary isolation — No Docker, registry client or dependency downloads. Use a local test temp directory and verify digest-backed layout, index, manifests, configs and layers even without the optional registry comparator. The existing registry verifier test retains its differing-remote-bytes regression.
- Edge cases — Wrong schema, stale Cloud version or Framework version/commit, role/reference suffix mismatch, same digest for both workloads, uppercase or malformed digest, child substituted as an index, missing/duplicate platform, incorrect manifest/config mapping, bad archive hash or corrupt blob even if archive hash is refreshed, missing archive and path traversal or symlink. Invalid inputs must produce no completed artifact pair. Test command expected-version mismatch before toolchain-dependent work.

### 2. `TestInstallerBundleArchives`

- Type — Package round trip and target metadata.
- Location — `platform/internal/buildtool/installer_bundles_test.go` and existing linker tests in `pipeline_test.go` as appropriate.
- Proves — The stable archive names and checksums match their exact bytes. Both have the same complete package payload except the executables. Executables have the right ELF machine and executable mode. Valid distinct Linux targets use baseline architecture tuning despite different ambient settings.
- Inputs/fixture — Use the production archive builder and a canonical fixture payload, including the two source runbooks, detailed guide, manifest inventory, sample YAML, SQL, LICENSE and derived public references. Use small real cross-built executable fixtures or real target outputs for BuildInfo assertions. Reuse existing ELF fixtures only for structural rejection.
- Doubles or boundary isolation — Dedicated temp output path, package-only test no Docker. For deterministic archive tests write the same fixed inputs to separate new directories and compare each matching architecture's archive bytes. Strictly extract and compare shared bytes and archive entry modes. Check the same `workload-images.json` is present in both, records the requested product version and contains no loopback candidate alias.
- Edge cases — Missing sample, extra unused file outside manifest set, unexpected embedded YAML, wrong-platform executable, swapped or missing sidecar, incorrect sidecar basename or hash, tampered archive and an existing output directory. Prove that a build or write failure cannot replace a prior verified pair. Scope the artifact test to a representative allowlist, without adding secret scanning heuristics.

### 3. `TestInstallerBundleRunbookLinks`

- Type — Extracted package contract.
- Location — `platform/internal/buildtool/installer_bundles_test.go`.
- Proves — Following the K3s runbook to the Supabase runbook, then to `cloud.example.yaml` and `supabase-cloud-auth.sql`, stays inside the unpacked tree. The deeper help for recovery, parameters, ingress and the cross-node procedure points at sections in the shipped guide.
- Inputs/fixture — The actual runbooks and payload from the package writer. Require the main K3s guide's entry commands to reference `./loomspan-installer`, not PowerShell or a source build. Check explanatory ownership of the hosted project, auth SQL and backend migrations along with the documented kube context, ingress Secret, database password/CA, issuer, and publishable key. Assert the named destinations and key heading fragments or equivalent rendered anchors resolve. Treat external vendor docs separately.
- Doubles or boundary isolation — Unpack to a new directory, use bounded relative path resolution against the extracted archive and ensure link existence has no source-tree fallback. Do not call external docs or hosted services.
- Edge cases — Valid paths containing a fragment, missing docs or sample/SQL, a broken anchor in the primary instructions, a path leaving the package root, and stale PowerShell flags on the packaged setup path. Retained source-only procedures can still contain their own illustrative commands.

### 4. `TestGoInstallerArguments/--version` and `TestGoInstallerPackagedImageSelection`

- Type — CLI argument contract and executable integration.
- Location — `platform/deploy/k3s/cli_test.go` and `deployment_test.go`.
- Proves — `--version` is usable without configuration and handles extra arguments as bad usage. The actual unpacked executable selects both linked public references with no flags and uses the exact pair of local references when both image flags are supplied. Process success must depend on fresh rendered/applied workload objects using those references, not on comparing metadata or preseeded resources.
- Inputs/fixture — The opt-in selection test accepts `LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR` with the absolute extracted bundle root and `LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT` with the absolute real receipt path. Derive expected GHCR URLs from that independent receipt and existing image names, and use its two local `reference` values for overrides. For each subtest use fresh fixture state. Reuse the linked-default test's completed fixture bootstrap to avoid opening a passphrase terminal. Clear fixture event records and remove fixture workload objects that the packaged command must apply again, or assert recorded fresh apply payloads directly. Reused seed/bootstrap identities must match the invocation; use the expected selected images only for bootstrap fixture preparation. Invoke the extracted entry point from a separate empty directory with absolute input paths and verify the fresh deployments, retention and policy inspection use the right selected values. Preserve existing independent-one-override coverage.
- Doubles or boundary isolation — The copied test executable is the only kubectl available to the installer child and receives the sentinel KUBECONFIG, explicit fixture context and fixture variable. Child process must get only fixture-selected `PATH` and state. Input setup and all writes are to its temporary fixture files. A missing or invalid explicitly requested bundle path is a failure. Skip without opt-in variables and report that skip separately from the real rehearsal.
- Edge cases — Exact separate Cloud/Framework metadata, no kube access for version/help, no image flags, both overrides, and proof that the packaged executable exits successfully only once its fixture workloads are ready. `TestGoInstallerInitializeImageSelection` continues to cover one override and supporting bootstrap images.

## Safe Verification Commands

### Focused and related Go tests

- `go -C platform test ./deploy/k3s -run '^TestGoInstallerArguments/--version$' -count=1` — Run the red test once against the old dispatcher, then rerun with the change.
- `go -C platform test ./internal/buildtool ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestBackendLinuxBuildTargets|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection|TestWorkloadImageArchiveIndexAndBlobValidation|TestArchiveSidecarMismatchFailsClosed)$' -count=1 -timeout=15m`
- In the clean snapshot with exact verified Framework inputs, `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer ./deploy/k3s -count=1 -timeout=20m`. The Windows installer package includes existing PowerShell fixtures when pwsh is available and can take over ten minutes. Use one complete run at a time to avoid shared resource contention. This related suite covers packaging and all installer dependencies affected by this ticket. The earlier canonical Full Cloud build passed its full suite in PR 2.5.7. If running broader Go checks here, record the actual result and any named environment limit instead of treating prior runs as present results.
- `git diff --check` and `git diff --cached --check`.

### Real retained-input build and archive checks

Run from the isolated Cloud source snapshot with the exact local Framework lock materialized. Use the original receipt dir outside the snapshot and a fresh output dir beneath the ignored `platform/dist/installer-bundles/` tree for the two verified archive/sidecar pairs. On Windows use these commands with appropriately assigned absolute PowerShell paths. In WSL2 use their mounted paths and the pinned native Go path where applicable.

```powershell
go -C platform run ./internal/buildtool framework-inputs materialize --source $localFrameworkCheckout
go -C platform run ./internal/buildtool installer-bundles --workload-receipt $verifiedPR257Receipt --output $newOutput --expected-version 1.0.0-beta.10-SNAPSHOT
```

From Ubuntu WSL2, use a temporary extraction root outside the checkout. Set the shell-local `output`, `snapshot`, and `receipt` variables to the absolute WSL2 paths for the verified output, source snapshot and original PR 2.5.7 receipt file. Use the exact filenames produced by the command.

```sh
export PATH="/tmp/loomspan-pinned-linux.2Qx7ekc61l/bin:$PATH"
version=1.0.0-beta.10-SNAPSHOT
root=$(mktemp -d)
for architecture in amd64 arm64; do
  name="loomspan-installer-${version}-linux-${architecture}.tar.gz"
  (cd "$output" && sha256sum -c -- "$name.sha256") || exit 1
  tar -xzf "$output/$name" -C "$root" || exit 1
  go version -m "$root/${name%.tar.gz}/loomspan-installer" || exit 1
done
amd="$root/loomspan-installer-$version-linux-amd64"
arm="$root/loomspan-installer-$version-linux-arm64"
diff -r -x loomspan-installer "$amd" "$arm"
test "$(cd "$amd" && ./loomspan-installer --version)" = "$version"
(cd "$amd" && ./loomspan-installer --help)
LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR="$amd" LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT="$receipt" \
  go -C "$snapshot/platform" test ./deploy/k3s -run '^TestGoInstallerPackagedImageSelection$' -count=1 -v -timeout=5m
```

Verify the amd64 executable is ELF64 little-endian machine x86-64 with Linux Go build settings and v1 tuning. Verify arm64 is ELF64 little-endian AArch64 with Linux Go build settings and v8.0 tuning. Use `file`/ELF header inspection and `go version -m`, consistent with the automated archive checks. Confirm both sets of Markdown relative target paths and the shipped SQL, YAML and manifest bytes against the source allowlist. Capture the common `workload-images.json`, both checksums and the physical artifact paths in the implementation-verification results.

Run the arm64 executable from its exact independently extracted directory on either an authorized native host or local emulation. With Docker Desktop, bind mount the resolved extraction directory read-only. A temporary Windows-accessible extraction may be useful for the daemon's mount permissions. Select a cached Linux arm64-capable image. If needed, pull only the already verified arm64 child of the backend from its loopback candidate repository using `docker --context desktop-linux pull --platform linux/arm64 REPOSITORY@CHILD_DIGEST`. The explicit child avoids contention with an amd64 copy of the same index in the classic Docker store. It is only the emulator's execution environment. Run with `--pull never --network none` to prove the bundle runs without cluster or checkout access. For the image selection rehearsal the installer process architecture is independent of the workload architecture. The fixture is deliberately an amd64 admin process.

```text
docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount type=bind,src=EXTRACTED_ARM64_DIRECTORY,dst=/bundle,readonly -w /bundle --entrypoint /bundle/loomspan-installer LOCAL_ARM64_IMAGE --version
docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount type=bind,src=EXTRACTED_ARM64_DIRECTORY,dst=/bundle,readonly -w /bundle --entrypoint /bundle/loomspan-installer LOCAL_ARM64_IMAGE --help
```

Record the implementation's actual commands and any safe adaptations. Attach the real output paths and checksums in the testing plan as a handoff, including the identical public defaults, the two loopback override references used, and the exact OCI receipt. An unavailable physical cluster is not evidence that any actual cluster command or hosted call passed.

## Optional Developer Checks

- PR 2.5.11 owns the actual WSL2 kubectl context, disposable K3s first-install and full lifecycle, and two-node storage probes. Repeat the fixture-backed/archive checks with the final packaged runbooks and hand the evidence to PR 2.5.17.
- PR 2.5.18 owns final candidate native Arm hardware and workload runtime checks. PR 2.5.19 owns anonymous pulls of the public GHCR defaults. The corresponding package checks in this ticket are required using available local executable environments.

## Exit Criteria

- [x] The CLI version regression fails against the baseline dispatcher and passes after the change. No kubeconfig or Kubernetes requests occur for version or help.
- [x] Offline receipt tests prove a genuine two-platform index is required for each workload. Invalid, stale or changed provenance cannot replace a verified output pair.
- [x] Both actual candidate archives exist with independently verified sidecars, different correct ELF targets and versions matching Cloud. Their non-executable payloads are byte-identical and their canonical references are the exact retained PR 2.5.7 digests.
- [x] Archived Kubernetes YAMLs are the approved embedded inputs and match source bytes. Both docs link to the unpacked samples and required deeper guidance, and the shipped procedure identifies the operator/backend responsibilities.
- [x] Execute the amd64 and arm64 version/help paths in the recorded local environments. Execute the exact unpacked entry point from an empty directory in the fixture default and dual-override cases, proving the selected workload references in the resulting fresh fixture applies.
- [x] Related Go and archive checks pass, with any missing configured environment named alongside its receiving ticket. The proof contains no live cluster writes, public pull, push or publication.

## Implementation Verification

- The red `go -C platform test ./deploy/k3s -run '^TestGoInstallerArguments/--version$' -count=1` failed as expected with exit 2 and `Unknown command "--version"` before the change. The focused command listed above passed after implementation. The additional `go -C platform test -ldflags '-X github.com/loomspan/loomspan-cloud/platform/internal/release.productVersion=1.0.0-beta.11 -X github.com/loomspan/loomspan-cloud/platform/internal/release.frameworkCompatibilityVersion=1.0.0-beta.10' ./deploy/k3s -run '^TestGoInstallerArguments/--version$' -count=1` passed with unequal linker values.
- The focused `go -C platform test ./internal/buildtool ./cmd/loomspan-installer ./deploy/k3s -run '^(TestInstallerBundle.*|TestBackendLinuxBuildTargets|TestGoInstallerArguments|TestGoInstallerInitializeImageSelection|TestWorkloadImageArchiveIndexAndBlobValidation|TestArchiveSidecarMismatchFailsClosed)$' -count=1 -timeout=15m` passed. It verifies offline receipt refusals, the existing registry-byte comparison, archive determinism, target metadata despite host tuning, archive tampering, preservation of existing output, exact file selection, and runbook links from an isolated extracted directory. `git diff --check` and `git diff --cached --check` passed.
- `go -C platform test ./internal/buildtool ./internal/release ./cmd/loomspan-installer ./deploy/k3s -count=1 -timeout=20m` passed in the isolated Windows snapshot with the verified Framework pin. K3s, including the PowerShell installer fixtures, passed in 740.563 seconds. The packaged Linux smoke has separate WSL2 evidence below.
- An isolated Cloud snapshot from local Git plus the ticket changes materialized all 233 Framework files with `go -C platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework`. The production `go -C platform run ./internal/buildtool installer-bundles --workload-receipt C:/opendev/code/loomspan-cloud/platform/dist/workload-images/pr-2.5.7/workload-images.json --output C:/opendev/code/loomspan-cloud/platform/dist/installer-bundles/pr-2.5.8 --expected-version 1.0.0-beta.10-SNAPSHOT` passed from that snapshot. Nothing needed a public registry connection.
- Repeating the production build with a second isolated snapshot and a fresh temporary output produced the same four files byte for byte. `go -C platform run ./internal/buildtool installer-bundles --help` and the final focused `go -C platform test ./internal/buildtool -run '^TestInstallerBundle' -count=1 -timeout=5m` also passed.
- In Ubuntu WSL2, `sha256sum -c` verified both sidecars, `tar -xzf` extracted both archives, and `file` and `go version -m` identified Linux amd64/v1 and Linux arm64/v8.0 with Go 1.26.5 and CGO disabled. `diff -r -x loomspan-installer` verified identical common files. An independent byte comparison verified all 21 archived manifests, both runbooks, the deeper guide, sample YAML, auth SQL, and license against the source snapshot's bytes. The manifest copies and common files use mode 0644 and the executable uses 0755. The actual amd64 CLI reported `1.0.0-beta.10-SNAPSHOT` and printed help from a separate empty directory.
- For fixture isolation, set Windows process environment variables `GOOS=linux`, `GOARCH=amd64`, and `CGO_ENABLED=0`, then ran `go -C platform test -c -o C:/opendev/code/loomspan-cloud/platform/dist/installer-bundles/pr-2.5.8-k3s-fixture ./deploy/k3s`. In WSL2 from an empty directory, set both opt-in variables to the actual extraction and PR 2.5.7 receipt, then ran that test binary with `-test.run '^TestGoInstallerPackagedImageSelection$' -test.count=1 -test.v -test.timeout=5m`. Both `bundled_defaults` and `both_local_overrides` passed using fixture kubectl, fresh runtime objects, process readiness, and the exact selected images. No operator kubeconfig or live cluster was used.
- Pulled the verified backend arm64 child from the loopback candidate registry. Ran the exact arm64 bundle binary with `docker --context desktop-linux run --rm --pull never --network none --platform linux/arm64 --mount type=bind,src=EXTRACTED_ARM64_DIRECTORY,dst=/bundle,readonly -w /tmp --entrypoint /bundle/loomspan-installer LOCAL_ARM64_IMAGE --version` and repeated with `--help`. Both passed under local emulation. `LOCAL_ARM64_IMAGE` used the recorded backend candidate repository and child digest `sha256:670999e7e68654d65c8dd8815698ad78598d2e96b35edd80f10aa1e3a68babc4`. Native Arm hardware remains PR 2.5.18's work.

### Rebuilt bundle verification

The independent review updated the detailed runbook so changes to the mounted timeout policy and recovery from a lost variable key lead to the unpacked installer commands. `TestInstallerBundleRunbookLinks` passed with both handoffs asserted from the extracted guide. The real receipt-to-bundle command ran again from a fresh snapshot with the same 233 locked Framework files. WSL2 independently verified the two checksums, Linux executable metadata, shared payload parity, source manifest bytes, exact workload references, and amd64 fixture runs for defaults and both overrides. The rebuilt arm64 `--version` and `--help` passed in Docker emulation with networking disabled.

### Artifact Handoff

Use the rebuilt bundle directory `platform/dist/installer-bundles/pr-2.5.8-review-1/` for the current runbooks. The original verification outputs remain in `platform/dist/installer-bundles/pr-2.5.8/`. The OCI receipt remains at `platform/dist/workload-images/pr-2.5.7/workload-images.json`, beside its verified archives. Both current checksums passed independent `sha256sum -c` verification.

| Archive | SHA-256 |
| --- | --- |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-amd64.tar.gz` | `dc66c3cad4a731930b0a95025de481e6e8d936aec8c4878026ee0c12a7a1d9a2` |
| `loomspan-installer-1.0.0-beta.10-SNAPSHOT-linux-arm64.tar.gz` | `575c37a222d90abf4d38e564bb2970a198c43a8ed1f54289e9fac85b4e948cac` |

| Workload | Identical bundled default | Local override |
| --- | --- | --- |
| Backend | `ghcr.io/loomspan/loomspan-management-backend@sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` | `127.0.0.1:60255/candidate-zc4yfvxbbtqvpx3tlhk2ervzev/loomspan-management-backend@sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` |
| Engine | `ghcr.io/loomspan/loomspan-execution-engine@sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a` | `127.0.0.1:60255/candidate-zc4yfvxbbtqvpx3tlhk2ervzev/loomspan-execution-engine@sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a` |

PR 2.5.11 owns the real WSL2 first installation and the complete K3s lifecycle and shared-storage checks. PR 2.5.17 rebuilds final source-bound bundles. PR 2.5.19 verifies the published defaults and anonymous pulls.
