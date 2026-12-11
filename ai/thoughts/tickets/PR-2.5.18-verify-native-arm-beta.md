# PR 2.5.18 — Verify the Arm64 release candidate locally

## Outcome

The release handoff identifies which Arm64 candidate artifacts were verified and which runtime checks ran on local hardware.

## Requirements

Use the exact PR 2.5.17 candidate. Test each native path that the local setup supports. An Arm64 administration host can exercise the installer even if the cluster has no Arm nodes. A cluster with Arm64 nodes can exercise both workloads using the installer for the available administration host. Use the Arm64 installer for the full native check when both are available. Oracle testing belongs to a later phase.

## Acceptance criteria

- [x] Verify the Arm64 bundle checksum and inspect the packaged CLI’s executable architecture. Verify the bundle references both candidate index digests and resolve the linux/arm64 child manifest for each. Record these identities and any local registry overrides.
- [ ] On an available local Arm64 host, run the packaged CLI. On available local Arm64 K3s nodes, deploy both candidate images, record node architecture, selected manifests and Ready revisions, confirm an authenticated engine Console connection, then publish a known pack and verify the expected invocation result through Go.
- [x] Record each runtime check as passed, failed or deferred, with its evidence or missing local prerequisite. A missing local host or cluster can defer a check without blocking ticket completion or the beta. Resolve observed candidate failures before promoting the affected artifacts.

## Context

Pass the candidate identities and local results to PR 2.5.19 for comparison with the published artifacts.

Depends on [PR 2.5.17](PR-2.5.17-pin-cloud-beta-candidate.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** Bounded acceptance uses established behavior and needs independent verification of candidate identities and available local runtime evidence.
- **Reassessment triggers:** Use the full route if verification exposes a required change to a production contract or release mechanism.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.

## Execution notes

Static verification passed on the rebuilt beta.10 artifacts under `platform/dist/p2517-final/{installer,oci}`. The installer `loomspan-installer-1.0.0-beta.10-linux-arm64.tar.gz` matched its SHA-256 sidecar (`4cee2394ff142dde8eab16533fa57de93429f704d39d984d7b1021ffed5c9a4d`). The packaged CLI has execute permissions and is a Linux ELF64 AArch64 binary. The CLI and the Linux Arm64 backend binary both report clean Git revision `980a1593f9f763367f57fd16318ad20de40d6404`. The workload receipt and engine proof identify Framework commit `a46d1f65a5f4d0f5683fd444845e18db976a7927` at beta.10, matching the lock from that Cloud revision. These rebuilt artifacts supersede the preliminary rehearsal bytes.

Both OCI archive hashes match the workload receipt. The bundled `ghcr.io/loomspan/` defaults match the digests computed from the two OCI index blobs. For each Arm64 manifest, verification covered the manifest and config blob digests and the executable or wrapper extracted from the image layer. The engine wrapper and embedded beta.10 starter match the pinned build proof.

| Image | Bundled index digest | Linux Arm64 manifest digest |
| --- | --- | --- |
| `loomspan-management-backend` | `sha256:8b31bcb410aec2723b23cec1a22d2d12bf9eedffbb6f5e62eae9d8082dcaa84c` | `sha256:7b8980105f6134d7d2c5195fb0626a96a6e02e9d4890d2c22771b4b14b21d80c` |
| `loomspan-execution-engine` | `sha256:d1997f9ac24406e42fe14d77fa10787e62d169726e5f90c89e7d1641821b9539` | `sha256:7b8d8f2f001660b564ff24b4691f7dd3cc6f29807cd55ceaa8aec05716d91d4a` |

The local overrides replace `ghcr.io/loomspan/` with `127.0.0.1:60255/candidate-h3zvgd27p5s3azi6hdrhmbfi5f/` and preserve both index digests. A read-only request to the loopback registry returned HTTP 200 and the requested digest for each index and Arm64 child manifest.

- **Arm64 installer runtime deferred.** Windows reported `X64`, and Ubuntu WSL and Docker reported `x86_64`. No local native Arm64 administration host was available.
- **Arm64 workload runtime deferred.** No local Arm64 K3s nodes were available. Deployment and Ready revisions, authenticated engine Console connection, and the known-pack publication and Go invocation remain untested on Arm64.
- **Final candidate comparison passed.** PR 2.5.17 verified the six-archive candidate in `platform/dist/p2517-final/approved-candidate`. The receipt SHA-256 is `eb9a9ec09830ba8bc73aef7ba1dd1b6f3ab6889e3ea98054245e6c8d785e11b9`. The Arm64 installer checksum, both workload indexes and both Linux Arm64 child manifests match the records above. All six archive hashes match `SHA256SUMS`. The two hardware-dependent checks remain deferred under this ticket's acceptance criteria. PR 2.5.19 receives the verified receipt and these exact identities. [Candidate verification](https://github.com/loomspan/loomspan-cloud/blob/acb41bc3cb225b8b5a82de86f3eecf45288f3abd/ai/thoughts/plans/PR-2.5.17-pin-cloud-beta-candidate-testing.md#hosted-verification-and-final-receipt)
