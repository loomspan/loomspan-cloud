# PR 2.5.18 — Verify the Arm64 release candidate locally

## Outcome

The release handoff identifies which Arm64 candidate artifacts were verified and which runtime checks ran on local hardware.

## Requirements

Use the exact PR 2.5.17 candidate. Test each native path that the local setup supports. An Arm64 administration host can exercise the installer even if the cluster has no Arm nodes. A cluster with Arm64 nodes can exercise both workloads using the installer for the available administration host. Use the Arm64 installer for the full native check when both are available. Oracle testing belongs to a later phase.

## Acceptance criteria

- [ ] Verify the Arm64 bundle checksum and inspect the packaged CLI’s executable architecture. Verify the bundle references both candidate index digests and resolve the linux/arm64 child manifest for each. Record these identities and any local registry overrides.
- [ ] On an available local Arm64 host, run the packaged CLI. On available local Arm64 K3s nodes, deploy both candidate images, record node architecture, selected manifests and Ready revisions, confirm an authenticated engine Console connection, then publish a known pack and verify the expected invocation result through Go.
- [ ] Record each runtime check as passed, failed or deferred, with its evidence or missing local prerequisite. A missing local host or cluster can defer a check without blocking ticket completion or the beta. Resolve observed candidate failures before promoting the affected artifacts.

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
