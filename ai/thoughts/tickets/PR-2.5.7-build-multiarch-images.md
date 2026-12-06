# PR 2.5.7 — Build verified backend and engine images for both Linux architectures

## Outcome

The same two release image references work on Intel/AMD and Arm64 K3s nodes.

## Requirements

One index represents the Go backend and another represents the Java engine. Each index must identify both linux/amd64 and linux/arm64 platform manifests. A digest for one architecture cannot serve as the common installer default. Distinguish the version of Cloud, including its embedded UI, from the Framework starter embedded in the engine. Use the existing image recipes and exact pinned-source proof as the build baseline.

PR 2.5.8 consumes the index digests, PR 2.5.10 owns their release publication, and PR 2.5.18 verifies the Arm manifests and exercises them on native Arm nodes when available locally. Local candidate registries must support the unsynced rehearsal.

Build both image candidates locally and make their exact contents available for the later release window.

## Acceptance criteria

- [ ] For all four workload/platform combinations, relate the candidate reference and platform manifest to the appropriate index. Verify the Go binary and embedded browser assets and record the engine wrapper's embedded starter proof.
- [ ] Hand off the registry locations and exact index digests in a form both installer bundles can consume unchanged across host architectures.
- [ ] Pull both workloads from the local candidate registry by index digest. Capture the verified backend product version and the digest of the pinned starter embedded in the engine.

## Context

Give PR 2.5.10 the two candidate index digests and their architecture mappings. Publishing under GHCR must preserve those identities so the released manifests can be matched to the native acceptance evidence.

Depends on [PR 2.5.6](PR-2.5.6-version-cloud-independently.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Cross-architecture builds must agree on provenance and the installable image identities.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
