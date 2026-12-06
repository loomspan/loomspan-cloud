# PR 2.5.18 — Verify the release candidate on native Arm64

## Outcome

An Arm operator can install the exact candidate with the Arm64 CLI and run an application on native Arm64 K3s nodes.

## Requirements

There are two independent architecture claims: the installer must execute on a native Arm64 administration host, and both K3s workloads must actually run on native Arm64 nodes. Use the candidate local registry overrides if needed. Preserve the candidate index digests when changing registry location and resolve each selected child manifest to its parent index. The same case can run on local hardware or any eligible provider.

Both requested deployments must be Ready and the Go backend must observe an authenticated engine Console connection. The application acceptance is a real publish and invoke through Go, with the expected response, using a known pack.

This check must pass before Cloud is publicly tagged. Local or hosted native Arm hardware is sufficient.

## Acceptance criteria

- [ ] Record the Arm host and workload node architectures, candidate bundle checksum, both index and selected platform identities, and actual deployed revisions. Connect those identities to PR 2.5.17's candidate.
- [ ] Verify one end-to-end publish and expected invocation result, including evidence of engine observation. Unavailable hardware or a failed run leaves this pre-publication gate outstanding; Oracle-specific sizing remains deferred.

## Context

Public tags and registries are unnecessary for the candidate rehearsal. Record the exact local registry overrides if used so PR 2.5.19 can compare release-default digests with the exact pair tested on Arm.

Depends on [PR 2.5.17](PR-2.5.17-pin-cloud-beta-candidate.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** Bounded acceptance uses established behavior and needs independent verification of real deployment evidence.
- **Reassessment triggers:** Use the full route if verification exposes a required change to a production contract or release mechanism.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
