# PR 2.5.8 — Package the Go installer for Linux amd64 and arm64

## Outcome

An administrator can unpack a release bundle and operate an existing K3s cluster with kubectl.

## Requirements

Package one native installer per administration-host architecture. Both bundles carry both multi-platform workload index references. The operator can run an amd64 installer against an Arm cluster or the arm64 installer on an Arm host. A WSL2 operator uses the matching Linux executable and a kubectl context reachable from that shell. Native Windows Console is a separate download.

Ship the same inspectable manifests, sample configuration and runbooks in both bundles, plus the inputs required to follow them from an unpacked archive, including `cloud.example.yaml` and `supabase-cloud-auth.sql`. Provide a checksum for each archive. Document what the operator supplies, including ingress TLS, Postgres password/CA, issuer and publishable key. Use examples with placeholders for credentials and keep operator secret values out of release assets.

Report the Cloud product version from both CLI executables.

## Acceptance criteria

- [ ] Compare unpacked bundles. Verify the host executables differ by architecture, both report the Cloud version, and the shared payloads carry identical workload index references. Confirm each archive is covered by its own checksum.
- [ ] From outside a source checkout, read the shipped instructions and run the packaged CLI. Follow the setup links to the sample YAML and Supabase auth SQL from the unpacked runbooks. The operator applies the auth SQL and configures the hosted project; the backend applies its application migrations. Verify default image selection and the same entry point with overrides for both workloads.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#first-installation-and-ordinary-updates)

## Context

Give the release workflow a checksum for each final bundle. PR 2.5.11 owns the final operator instructions and real WSL2 verification; repack those current instructions before the final beta candidate.

Depends on [PR 2.5.5](PR-2.5.5-recover-cluster.md), [PR 2.5.6](PR-2.5.6-version-cloud-independently.md), [PR 2.5.7](PR-2.5.7-build-multiarch-images.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Standalone packaging crosses runtime file layout, deployment inputs and platform architecture.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
