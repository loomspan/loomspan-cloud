# PR 2.5.7 Code Review — Cycle 2

## Scope and Repository State

Reviewed the ticket-scoped working tree against local commit `82bf7ea`. The index was empty. Scope included the untracked image assembly code and tests, the backend linker and asset check, the maintained Dockerfiles and their callers, and the registry and archive handoff. Independently inspected the retained ignored candidate files and the dedicated loopback registry. No candidate or source file was modified by this review.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion or decision | Code evidence | Independent evidence | Result |
| --- | --- | --- | --- |
| Relate all four workload/platform combinations to their indexes and verify their payloads | `backendLinuxBuild` sets per-target architecture, static linking and CPU baseline. `verifyImageArchive` compares exact registry and archive manifest bytes. `verifyPulledImage` checks selected config identity before extraction. [Linker](../../../platform/internal/buildtool/runner.go#L86) · [OCI verification](../../../platform/internal/buildtool/workload_oci.go#L157) · [Image pull](../../../platform/internal/buildtool/workload_images.go#L378) | Both retained archives matched their receipt SHA-256 values. Both index manifests and all four child manifests matched their raw registry representations. All referenced config and layer blobs matched their descriptors. Each pulled backend binary had the expected ELF architecture, baseline Go setting and SHA-256, and its offline version and embedded-asset checks passed. Both engines matched the pinned wrapper, commit label and nested starter SHA-256. | Implemented |
| Hand off portable image indexes to both installer bundles | `assembleWorkloadImages` verifies both workloads before writing the receipt. An exclusive output directory protects prior receipts, and `writeWorkloadReceipt` publishes a complete JSON document by rename. [Assembly](../../../platform/internal/buildtool/workload_images.go#L116) · [Receipt](../../../platform/internal/buildtool/workload_images.go#L189) | The receipt under `platform/dist/workload-images/pr-2.5.7/` matched the Cloud version and Framework lock. Both workload references contain the index digest shared by their two child manifests. The index pair and archive filenames are recorded in the handoff for PR 2.5.8. [Handoff](../plans/PR-2.5.7-build-multiarch-images-testing.md#local-candidate-handoff) | Implemented |
| Pull both indexes from the local registry and observe the product and starter identities | `assembleImage` uses a unique registry repository namespace, and `verifyPulledBackend` runs both version and asset checks without a network. [Registry assembly](../../../platform/internal/buildtool/workload_images.go#L310) · [Backend checks](../../../platform/internal/buildtool/workload_images.go#L432) | Repulled both indexes for both architectures and compared selected image config and payload hashes to the receipt. Backend probes reported Cloud `1.0.0-beta.10-SNAPSHOT` and the exact Framework pin. Each engine's embedded starter SHA-256 was `98ffc574cf0e24b0f4ef49701887316d284a03b2d87a0e462efb991caf47af2f`. | Implemented |

## Active Project Guardrails

- No active design-lens guardrails. The backend image still serves the existing Full Cloud browser, REST and MCP interfaces. The separate engine image retains the internal engine boundary and the exact locked Framework compatibility value. [Design lens](../design-lens.md) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)
- Candidate Docker pulls, registry requests and container probes used the existing local fixture. The review used local Git objects for Framework source and did not pull from or publish to a remote release registry.

## Open Questions and Assumptions

None. The Docker Desktop runtime emulates Arm64 on the available amd64 host. Both retained registry cache mappings were preserved. The Arm64 verification used the existing `localhost:60255` alias for the same loopback listener, repository path and immutable index digest so it could coexist with the amd64 cache mapping.

## Verification Results

- PASS — `go -C $snapshot/platform run ./internal/buildtool framework-inputs materialize --source C:/opendev/code/loomspan-framework` extracted 233 exact inputs from Framework commit `35dadbf879b303bb38d6d7e196b5f9660b56bb3f`. The isolated snapshot was created by `git archive --format=tar --output=$zip 82bf7ea`, extraction, and copying the ticket's tracked and untracked platform changes over the baseline.
- PASS — `go -C $snapshot/platform test ./internal/buildtool ./cmd/loomspan-cloud ./internal/webassets -count=1`. This includes the target-link settings, unsafe registry and output validation, nested starter proof, malformed index and blob rejection, and offline backend asset tests.
- PASS — `go -C platform run ./internal/buildtool workload-images --help` and `go -C platform run ./internal/buildtool build-cloud --help`.
- PASS — A local Python verification streamed the two archive checksums, walked the OCI layout entry and exact index closure with `tarfile`, and fetched each index and child manifest from `http://127.0.0.1:60255/v2/<repository>/manifests/<digest>` with the corresponding OCI `Accept` header and proxies disabled. Backend index `sha256:00b94ede728c1b36c591f142e7e8663a21daf6d2ffdc745d930b3896bd1cb120` and engine index `sha256:95adbc97e9dad3d58230a3f57b60b8142721f496fad9cf3ed197165833a72d0a` matched the receipt and archive bytes.
- PASS — For all four pairs, `docker --context desktop-linux pull --platform $platform $reference`, followed by `docker --context desktop-linux image inspect --platform $platform --format $format $reference`, `docker --context desktop-linux create --pull=never --network=none --platform $platform $reference`, and `docker --context desktop-linux cp $containerPayload $temporaryFile`. The image ID matched the child config digest. The same probe confirmed `GOAMD64=v1` and `GOARM64=v8.0` from `go version -m`, ran both backend flags with `docker --context desktop-linux run --pull=never --rm --network=none --platform $platform $reference`, and extracted and hashed the engine starter with Python's `zipfile`. The temporary probe containers were removed by their returned IDs.
- PASS — With `DOCKER_CONTEXT=desktop-linux`, `pwsh -NoProfile -File ./execution-engine/verify-image.ps1 -Image $images.engine.reference -FrameworkVersion $images.frameworkVersion` verified the packaged amd64 engine snapshot probe before startup, during authenticated mTLS, after SIGTERM and with a wrong key.
- PASS — `git diff --check`, `git diff --cached --check`, and `gofmt -l` on the changed Go files.
- NOT RUN — The canonical frontend and full Go build were not repeated in this review. The retained exact images, independent related Go packages, raw archive verification, offline backend asset checks, and all four digest pulls establish the affected requirements. [Implementation build evidence](../plans/PR-2.5.7-build-multiarch-images-testing.md#implementation-verification)

## Residual Risks and Optional Developer Checks

- PR 2.5.11 owns reachability from K3s and workload readiness. PR 2.5.18 owns native Arm observations. PR 2.5.19 owns public registry verification. The retained registry fixture is host loopback, and local Docker emulation provides no native Arm evidence.

## Disposition

`clean`. All three acceptance criteria passed independent executable verification. The review found no actionable issues and made no implementation changes.
