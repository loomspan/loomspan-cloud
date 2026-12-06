# PR 2.5.7 Code Review — Cycle 1

## Scope and Repository State

Reviewed the ticket changes against local commit `82bf7ea`. The scope includes the staged, unstaged and untracked work for the two-target Cloud linker, the backend offline asset probe, both maintained image recipes and their callers, the loopback assembly and OCI verification, the related tests and runbooks, and the ignored candidate files at `platform/dist/workload-images/pr-2.5.7`. The index was empty. Verified the actual retained candidate independently against the running dedicated loopback registry. No Kubernetes context or external publication was used. [Ticket](../tickets/PR-2.5.7-build-multiarch-images.md) · [Implementation plan](../plans/PR-2.5.7-build-multiarch-images.md) · [Testing plan](../plans/PR-2.5.7-build-multiarch-images-testing.md)

## Findings

### [P1] Keep Linux backend artifacts on their advertised baseline CPU levels

- Location `platform/internal/buildtool/runner.go:85` and `platform/internal/buildtool/workload_images.go:261`.
- Scenario. Start the supported build command with `GOAMD64=v3` or `GOARM64=v9.0` in the environment or the saved Go environment. The target process previously replaced the operating system and architecture but inherited these tuning values. Buildx still advertised general amd64 and arm64 platforms.
- Impact. An optimized binary can be selected for a K3s node without its required CPU features. ELF architecture, build version and the browser manifest remain unchanged by the tuning difference, so a successful check on a compatible build host does not ensure that the same platform manifest works on a baseline node.
- Evidence. The previous target setup failed the regression asserting explicit baseline flags. An isolated Go build using the prior subprocess settings produced `GOAMD64=v3` and `GOARM64=v9.0` in `go version -m` metadata. The two retained candidate payloads already had `GOAMD64=v1` and `GOARM64=v8.0` respectively.
- Fix. Declare the baseline in each final target subprocess and validate the Go build setting from the same input used for the ELF and byte checks. Apply that check again to the extracted image payload. The real candidate binaries passed with their existing hashes. [Phase 5 image architecture contract](../phases/go-backend-phase-5-console-cutover-and-distribution.md#what-belongs-here)

## Findings Resolved in This Context

The Linux link and payload checks use the same architecture-level mapping. Tests cover both target environments, accepted baseline settings, rejected narrower settings, and refusal when metadata is missing. Both candidate executables passed the final verifier with the exact retained hashes. The image recipes, compiled runtime source, index bytes, and receipt format did not change in this review.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Relate all four platform combinations to both indexes. Verify the Go executable, assets, and engine starter. | The target linker and backend Dockerfile align architecture, the offline probe verifies asset hashes and both version values, and OCI parsing validates each child and config. | Independently compared both archives and raw registry JSON. Identified all four exact configs, copied and hashed each payload, ran both Go offline probes, and inspected both nested starter entries. | Implemented |
| Hand off the registry and exact unchanged index pair. | The assembler writes its receipt only after both images pass, with references, archive checksums, and platform entries. | The receipt's two index references resolve to the verified bytes and the same mapping in both archives. The receipt and archives remain available under the dedicated ignored output. | Implemented |
| Pull both workloads by index digest and capture actual backend and Framework provenance. | The assembler uses an explicit platform and a digest-addressed pull, then checks payloads from temporary containers scoped to the selected config. | Re-pulled all four workload and architecture combinations. Used `localhost` for Arm pulls as a second address for the same loopback port and repository to retain both platform entries in Docker's classic local cache. Verified each selected config, Cloud version, exact Framework label, wrapper and starter digests. Ran the packaged engine mTLS probe against the original amd64 reference. | Implemented |

## Active Project Guardrails

- The design lens records no active project-specific guardrails.
- The offline probe reuses the same `webassets.Verify` path as normal startup. The image build and verification changes introduce no application API or authorization behavior across browser, REST, and MCP. [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- The fixture used synthetic mTLS material through the repository's packaged probe. No runtime payloads or test credentials were printed. No production or public registry operation ran.

## Open Questions and Assumptions

The local amd64 Docker engine ran the Arm backend under emulation. A local digest pull does not establish native Arm or real K3s behavior. The candidate registry is bound to loopback; a later K3s rehearsal needs a node-reachable endpoint serving the same content digests.

## Verification Results

- FAIL before the fix as expected, then PASS in the focused suite — `go -C platform test ./internal/buildtool -run '^TestBackendLinuxBuildTargets$' -count=1`. Confirmed that the former environment omitted the required tuning overrides.
- PASS — `go -C platform test ./internal/buildtool ./cmd/loomspan-cloud -run '^(TestWorkloadImage|TestBackendLinux|TestFullCloudBuildVerifiesAssetsBeforeLinking|TestPrintVerifiedAssetVersions)' -count=1`.
- PASS — In a clean local snapshot, `go -C $snapshotPlatform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` and `go -C $snapshotPlatform test ./internal/buildtool ./cmd/loomspan-cloud ./internal/webassets -count=1 -v`. Materialized all 233 locked inputs. A review-only test fed both exact retained binaries to `inspectBackendBinary` and matched `dbce60db2807f1f7a8cb448230311e36f2203bd9e4663bed8ea24eafc9777335` and `ba62a1f0eb8f7f723423315dff90a4e23aef2710881bcfe7f85c19289b0f1974`.
- PASS — `python -` with an independent `tarfile`, SHA-256 and loopback HTTP comparison script. Hashed both OCI archives and all reachable layers, and compared exact index and child bytes with the registry. Indexes were `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` for backend and `sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a` for engine. Both child mappings agreed with the receipt.
- PASS — Four `docker --context desktop-linux pull --platform $platform $reference` and `docker --context desktop-linux image inspect --platform $platform --format '{{.Id}} {{.Os}}/{{.Architecture}}' $reference` invocations. Used `docker create --pull=never --network=none --platform $platform $reference` and `docker cp` for independent filesystem checks. Both `docker --context desktop-linux run --rm --pull=never --network=none --platform $platform $reference --version` and the matching `--verify-assets` commands passed on each backend. `go -C platform version -m $copy` confirmed each CPU setting. Both engine images had the exact Framework commit label and contained the same wrapper and nested starter, whose SHA-256 was `98ffc574cf0e24b0f4ef49701887316d284a03b2d87a0e462efb991caf47af2f`.
- PASS — `pwsh -NoProfile -File ./execution-engine/verify-image.ps1 -Image $receipt.engine.reference -FrameworkVersion $receipt.frameworkVersion`. The packaged amd64 engine exposed the expected version to a valid management certificate, withstood the wrong-key check, and reported zero publications.
- PASS — `git diff --check`, `git diff --cached --check`, and formatting of the modified Go files.
- NOT RUN — A fresh full frontend and Go build or replacement image assembly in this review. Step 4 already built the actual candidate. This fix pins the two levels already present in those binaries, preserves runtime code and recipes, and revalidates the exact retained outputs and index bytes independently.

## Residual Risks and Optional Developer Checks

- PR 2.5.8 can consume `platform/dist/workload-images/pr-2.5.7/workload-images.json` for both installer host architectures. PR 2.5.11 owns real K3s registry reachability and lifecycle evidence. PR 2.5.18 owns native Arm and PR 2.5.19 owns public registry evidence. [Installer bundle](../tickets/PR-2.5.8-bundle-linux-installers.md) · [Native Arm](../tickets/PR-2.5.18-verify-native-arm-beta.md)

## Disposition

`fixes-applied`. A fresh review must verify the build-target and input-validation changes before commit.
