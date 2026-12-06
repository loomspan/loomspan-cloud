# Multi-platform Full Cloud images testing plan

## Change Summary

Verify the two Linux builds of the Full Cloud backend and the Java engine assembled from the exact pinned Framework starter. Build the two actual image indexes, retain their OCI archives, and pull each index for amd64 and arm64 to verify the four selected payloads. Retain the immutable references and child mapping for PR 2.5.8. [Ticket](../tickets/PR-2.5.7-build-multiarch-images.md) · [Implementation plan](PR-2.5.7-build-multiarch-images.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Host and target build | Global GOOS or GOARCH leaks into Go test execution, or the image receives the wrong native binary | Pipeline-order and command-environment tests, both real Linux ELF headers and post-pull binary hashes |
| Browser assets and version values | A binary prints the right version but carries absent or invalid assets or the wrong Framework compatibility | Both pulled backend children pass offline asset hash checks and report the exact product and compatibility values |
| Engine provenance | Correct version string with stale commit, wrong wrapper or stale embedded starter | Negative proof fixtures, exact Framework receipt and bytes of the JAR extracted from both image children |
| Image index integrity | Single-platform, incomplete, or wrong-architecture child, or a registry representation that differs from the saved bytes | Descriptor and config fixtures, four actual digest pulls, and byte/size and child closure verification |
| Artifact and registry scope | A partial run leaves a reusable receipt, a rebuilt tag substitutes for verified bytes, or the build targets a remote registry | Isolated resource names and loopback registry, new output directory, absence of receipt on failures, publication paths reserved for later tickets |

## Existing Coverage and Environment Constraints

- The build tool already tests Full Cloud phase ordering, exact Framework materialization, and verified assets before linking. Build on those seams. The Phase 1 K3s test fixture imports its own amd64 images and does not exercise the maintained multi-platform recipes. [Pipeline tests](../../../platform/internal/buildtool/pipeline_test.go) · [Framework input tests](../../../platform/internal/buildtool/frameworkinputs_test.go) · [Fixture image assembly](../../../platform/deploy/k3s/phase1-acceptance/verify.py)
- Prepare a clean snapshot from local Cloud Git and current ticket changes. Materialize the exact Framework commit from the sibling local checkout. The user's generated `.framework-inputs/target` and the older default engine receipt remain in the primary checkout. PR 2.5.6's isolated exact-pin wrapper can be reused if the lock and engine build sources still agree, the matching wrapper and receipt files are available, and their bytes verify. Otherwise run the exact pinned build in the clean snapshot. The current proof target is Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, POM version `1.0.0-beta.10-SNAPSHOT`. [Previous executable proof](PR-2.5.6-version-cloud-independently-testing.md#implementation-verification)
- Use Go 1.26.5 and temporarily put the checksum-verified Node 24.18.0 and npm 12.0.2 directory from research on this process's PATH. Run Windows tests with the filesystem access required to protect their test workspaces. The canonical build runs the full Go suite and the web build phases, including the long K3s fixtures. Run it once for both Linux targets. [Tool evidence](../research/PR-2.5.7-build-multiarch-images.md#dependencies-and-operational-constraints)
- The local Docker Desktop Linux daemon is reachable with escalated named-pipe access. Its advertised platforms include amd64 and arm64. Confirm actual local export, pulls and arm64 emulation in this run. The two Dockerfiles resolve base images and runtime packages through the configured build dependency path. Read-only dependency pulls and local registry writes are part of verification. No existing container, registry, builder or kubeconfig context is a test fixture by default.

## Failing Test First

- Name: Image assembly command is missing.
- Type: CLI smoke.
- Location: `platform/internal/buildtool/main.go`.
- Arrange/Act/Assert: Run `go -C platform run ./internal/buildtool workload-images --help` before changes. The first implementation should recognize the command and its required assembly arguments, with no Docker invocation for help. Pair with the host-only target-planning test in `runner_test.go` proving the two final links use different architectures.
- Expected pre-fix failure: The command returns the main buildtool usage without a workload images command. No two-architecture build mode or verified receipt exists.

## Tests to Add or Update

### 1. Build targets and offline backend verification

- Type: Go pipeline and CLI unit tests plus executable verification.
- Location: `platform/internal/buildtool/pipeline_test.go`, `runner_test.go`, and `platform/cmd/loomspan-cloud/main_test.go`.
- Proves: `build-cloud --linux-images` runs the native toolchain, web, manifest and Go checks once, then builds only amd64 and arm64 target binaries with static target settings. The output layout drives the Dockerfile copy. Normal Cloud build and standalone package/link behavior still work.
- Inputs and isolation: Assert the planned command, environment overrides, release linker flag values, output destinations and phase order with existing phase doubles. Verify the offline command delegates to the normal asset checks with a valid generated manifest and rejects missing, wrong product version and modified asset bytes before emitting version metadata.
- Edge cases: Flag refused outside `build-cloud`, distinct Cloud and Framework version strings, Windows host output names, cancellation or failure of either final link prevents successful build.

### 2. Candidate source and CLI validation

- Type: Go unit tests.
- Location: new `platform/internal/buildtool/workload_images_test.go`.
- Proves: Preflight requires the current source version and exact verified Framework lock. Engine receipt matches the actual lock commit, verified POM, single expected ZIP starter entry and independent byte hashes. Go binaries match their specified ELF architectures. Existing destination and nonloopback registry inputs fail before Docker.
- Inputs and isolation: Synthetic ELF headers, small wrapper ZIP, lock and expected fixture proof values, temp output paths, command-spy interface or isolated argument functions.
- Edge cases: Same Framework version from a different commit, uppercase/malformed digest as appropriate for the existing receipt, missing or duplicate starter, tampered wrapper or nested starter, two amd64 inputs, non-ELF and 32-bit input, incorrect Cloud version, registry with path or credentials, failed second workload and no completed receipt.

### 3. Registry and OCI archive consistency

- Type: Go validation tests.
- Location: `platform/internal/buildtool/workload_images_test.go` and optional companion file if the implementation separates archive concerns.
- Proves: Actual index descriptor and config objects express the two intended Linux variants, and retained content matches registry bytes. The receipt keeps index, child and config values distinct.
- Inputs and isolation: Byte-hashed synthetic OCI index, child manifests, configs, and layer blobs, a tar layout whose outer index references the intended candidate index, and either an isolated loopback HTTP fixture or injected byte reader. Compare exact hashes, not pretty-printed JSON.
- Edge cases: Single-platform root, repeated/missing platform, unsupported OS or extra descriptor, arm64 mapped to amd64 config, malformed descriptor or size, child digest naming a non-image manifest, archive missing either child or layer, wrong hash or size, and a valid but different raw index.

### 4. Actual candidate assembly and pulls

- Type: Local Docker integration and artifact acceptance.
- Location: `platform/internal/buildtool` command path and the documented assembly procedure in `platform/deploy/k3s/README.md`.
- Proves: Both maintained recipes produce indexes. For each of the four combinations, the selected local pull config matches the child manifest from the immutable registry index. The backend child contains the correct ELF binary by content hash, reports Cloud product separately from Framework compatibility, and validates its own embedded browser assets. The Java child has the verified wrapper, commit label and byte-identical embedded starter.
- Setup: Create a unique registry container backed by a unique Docker volume, with its published port bound to host `127.0.0.1`. Use an unused or daemon-assigned port. On Docker Desktop use a dedicated `docker-container` builder with its explicit name and a network path to the same registry listener. A builder on the daemon host network can use a BuildKit configuration entry `[registry."127.0.0.1:<port>"]` with `http = true` for that exact fixture endpoint. If the Desktop networking model differs, verify the actual builder-to-registry route with a local-only two-platform scratch export before the real build. Keep Docker daemon trust settings unchanged. Check the archive and push exporters are available on the chosen builder and prove a tiny exported index agrees on both outputs by digest. Use only scoped registry tags and resources.
- Evidence: Retain both raw OCI archives and hashes, the locally pulled repository/index strings, each platform's manifest and config digest, backend binary SHA-256 and verified version values, and engine receipt and hash observations. Verify that registry and archive expose the same bytes. Capture actual source status separately when building a precommit working tree. A fixture or archive inventory alone cannot stand in for real pulls.
- Recovery: If a build or probe fails, retain its diagnosis and the earlier successful candidate if present. Clean disposable test containers by ID. Keep the verified archives in the stable ignored handoff directory and record whether the dedicated local registry remains live or can be restored from retained bytes and its named volume. PR 2.5.11 will resolve node access to the verified image contents and PR 2.5.17 will bind final release bytes to their committed source.

## Safe Verification Commands

- Red: `go -C platform run ./internal/buildtool workload-images --help`.
- Focused: `go -C platform test ./internal/buildtool -run '^(TestWorkloadImage|TestBackendLinux|TestFullCloudBuildVerifiesAssetsBeforeLinking)' -count=1`.
- Related: In the clean snapshot run `go -C platform test ./internal/buildtool ./cmd/loomspan-cloud ./internal/webassets -count=1` and `git diff --check` in the actual checkout. Use the Go package names regardless of the host binary suffix.
- Full safe suite: In the clean snapshot run `go -C platform run ./internal/buildtool framework-inputs materialize --source $frameworkSource` from a verified local checkout, then `go -C platform run ./internal/buildtool build-cloud --expected-version $cloudVersion --linux-images`. The latter includes exact toolchain checks, web coverage, and the full Go suite with its existing package timeout before linking. Verify the current pinned wrapper with its receipt or run `pwsh -NoProfile -File ./execution-engine/build-pinned.ps1 -FrameworkSource $frameworkSource` in the clean snapshot.
- Real rehearsal: Use the isolated local Docker configuration described above and run `go -C platform run ./internal/buildtool workload-images --builder $builder --registry $registry --output $candidateDir --expected-version $cloudVersion` from the prepared snapshot. Use a fresh, stable absolute `$candidateDir` outside the temporary snapshot. Independently compare the receipt with `docker pull --platform $platform $reference` and `docker image inspect --platform $platform --format '{{.Id}} {{.Os}} {{.Architecture}}' $reference` for each combination. Use the existing engine probe with an already pulled amd64 candidate if its local dependencies are present. Capture test failures and deferred receiving tickets explicitly.

## Optional Developer Checks

- Native Arm64 runtime evidence, actual K3s pulls and authenticated engine readiness, and public registry promotion belong to PRs 2.5.18, 2.5.11, and 2.5.19 respectively. Record an emulated or local Docker observation with that qualification.

## Exit Criteria

- [x] The red command demonstrates the missing behavior, and related Go and combined build verification pass.
- [x] One real backend index and one real engine index each include exactly the two required Linux platform manifests. Four digest pulls verify the correct config, payload, and platform relationship.
- [x] Both pulled Go payloads pass offline embedded browser asset verification and report the expected product and compatibility identities. Both pulled Java payloads independently match the pinned wrapper and embedded starter proof.
- [x] Saved archives and verified receipt are available outside temporary build cleanup with exact registry and child mappings. Later packaging can consume the same pair unchanged on both installer-host architectures.
- [x] Unit checks have no cluster or registry side effects. All real assembly operations use the dedicated loopback fixture. Any failure or unexecuted check is recorded with its evidence and receiving ticket.

## Implementation Verification

- `go -C platform run ./internal/buildtool workload-images --help` initially returned the main usage and exit 1. The same command now prints its local builder, registry, output, and version options and exits successfully without Docker.
- `go -C platform test ./internal/buildtool ./cmd/loomspan-cloud -run '^(TestWorkloadImage|TestBackendLinux|TestFullCloudBuildVerifiesAssetsBeforeLinking|TestPrintVerifiedAssetVersions)' -count=1` passed. In the isolated source tree, `go -C platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` extracted 233 entries from local Git and `go -C platform test ./internal/buildtool ./cmd/loomspan-cloud ./internal/webassets -count=1` passed.
- `go -C platform run ./internal/buildtool build-cloud --expected-version 1.0.0-beta.10-SNAPSHOT --linux-images` passed using the pinned Node and npm directory in the clean snapshot. All 691 frontend tests and the full Go suite passed, including the 739-second installer fixture package. While the native Go suite ran, the same Go build commands linked from its verified assets so image assembly could proceed. The canonical outputs later matched the pulled backend bytes exactly. The amd64 SHA-256 was `dbce60db2807f1f7a8cb448230311e36f2203bd9e4663bed8ea24eafc9777335` and the arm64 SHA-256 was `ba62a1f0eb8f7f723423315dff90a4e23aef2710881bcfe7f85c19289b0f1974`.
- A scratch export initially failed because BuildKit's host network on Docker Desktop could not reach the Windows-published loopback listener. The dedicated builder sharing the registry container's network namespace exported the same scratch index to both destinations. A subsequent scratch test exposed Docker's classic store refusal to overwrite a digest with a second platform. The real assembly uses a fresh candidate namespace for each invocation and removes only its own temporary Arm cache reference before pulling amd64. Both pulls address the unchanged registry index.
- From the isolated snapshot, `go -C platform run ./internal/buildtool workload-images --builder loomspan-pr257-88d0c72f-shared --registry 127.0.0.1:60255 --output C:/opendev/code/loomspan-cloud/platform/dist/workload-images/pr-2.5.7 --expected-version 1.0.0-beta.10-SNAPSHOT` passed. All four digest pulls matched their config and platform descriptors. Both Go executables matched their linked inputs and passed the offline version and embedded-asset checks, including amd64-host Arm emulation. The copied JARs both matched wrapper SHA-256 `f41d0d26d7062d84192e4caa0be3a7626bebd79c7f03f47a8412f2ea728ee211` and nested starter SHA-256 `98ffc574cf0e24b0f4ef49701887316d284a03b2d87a0e462efb991caf47af2f`. The wrapper receipt is for Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`, version `1.0.0-beta.10-SNAPSHOT`. This is the locally verified PR 2.5.6 wrapper; the older ignored original checkout artifact was left intact. The Cloud source was clean Git commit `82bf7ea` plus PR 2.5.7's installer image-build changes.
- Independent `Get-FileHash -Algorithm SHA256` and `tar -xOf` checks matched both saved archives, both index descriptors, and all four child manifests and config descriptors against the receipt.
- A second `docker pull --platform $platform $reference` for each of the four combinations passed. `docker image inspect --platform $platform --format '{{.Id}} {{.Os}}/{{.Architecture}}' $reference` independently matched all four recorded config digests and platform strings.
- `pwsh -NoProfile -File ./execution-engine/verify-image.ps1 -Image $images.engine.reference -FrameworkVersion $images.frameworkVersion` passed on the registry-pulled amd64 engine. The probe observed readiness before startup, while accepting authenticated traffic, and after termination, and rejected the wrong key. The authenticated management fixture reported the pinned compatibility version and zero Cloud publications.
- The Linux link subprocess explicitly applies `GOAMD64=v1` or `GOARM64=v8.0`. The backend inspection regression rejects higher tuning or missing Go build settings. Both pulled candidate executables passed the updated inspector with their existing receipt hashes. `go version -m` independently confirmed the baseline settings, so the retained indexes and archives need no replacement.

### Local candidate handoff

Read the exact references from `platform/dist/workload-images/pr-2.5.7/workload-images.json`. The directory also retains both OCI archives, their hashes in the receipt, and `pinned-framework.json`. The running container and retained volume are both named `loomspan-pr257-88d0c72f-registry`. PR 2.5.8 can use the two receipt references unchanged for both bundle architectures. PRs 2.5.10 and 2.5.17 can verify their archive contents independently of the local registry. A K3s-accessible registry and native Arm evidence remain with PRs 2.5.11 and 2.5.18.

The two repositories are beneath `127.0.0.1:60255/candidate-zc4yfvxbbtqvpx3tlhk2ervzev/`.

| Repository | Index SHA-256 | Saved OCI tar SHA-256 |
| --- | --- | --- |
| `loomspan-management-backend` | `00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` | `1f8d1779c0f71f21bf36a572625daa0d5de02733bf91b1e41b1a299298f544f4` |
| `loomspan-execution-engine` | `95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a` | `02096eaf6424abe6a63ff0ae586effd8f01f7bf12e796fa43ff210d0fdc9ea59` |

| Workload | Platform | Manifest SHA-256 | Config SHA-256 |
| --- | --- | --- | --- |
| Backend | `linux/amd64` | `c6e8148dfbbca58758cb36e6587dfcf1e500e078777a06dc0f4f8983cb3cdf9b` | `704504328a20748e8dc36a98e416912f3d33a29416482d192778ef43aaef8c6e` |
| Backend | `linux/arm64` | `670999e7e68654d65c8dd8815698ad78598d2e96b35edd80f10aa1e3a68babc4` | `9cf982d964ab2467c29cde194a4890f827fd0f9034f94d10af923e6d86393e20` |
| Engine | `linux/amd64` | `2dd0025295b1d9f67e643e6a074ae47b369891406e77523ce4134903fd15cb9a` | `006e2134d1c65e497dc0378bc5df760440f00ba13c6c270bfebc5945b57f7b5e` |
| Engine | `linux/arm64` | `d7e5609ce076d9d32f6ba4e7e0e8d6aa82e9f12fb291b3866c6decdc1bf8e37d` | `21310569358b6b934a69bc2c234e5677e73f722dee889d6f861839bd0d2e75ff` |
