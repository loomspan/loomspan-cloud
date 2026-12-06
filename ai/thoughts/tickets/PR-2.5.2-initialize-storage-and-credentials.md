# PR 2.5.2 — Bootstrap a new installation’s storage and credentials

## Outcome

An operator can initialize durable installation state before the workloads start.

## Requirements

The operator supplies the initial YAML, database password Secret (and optional CA), ingress TLS Secret, and an externally saved encryption passphrase entered at a hidden prompt. Preserve the existing encrypted RWX volume for configuration, packs, uploads and engine traces, the engine's trace-only projection, and the separate encrypted RWO SQLite history volume. Seed the durable configuration and invocation/operations history once.

Preserve the distinction between the volume passphrase, the recoverable application-variable encryption key, and the Console key shared across the engine and management namespaces. A compatible retry must preserve valid existing identities. Conflicting or missing recorded state must identify the fault before dependent workload writes. This is the storage and credential portion of the existing `initialize` command. A successful bootstrap alone does not report installation success or print a Console URL. PR 2.5.3 completes that command by bringing both deployments to Ready.

Recheck prerequisites during Initialize even when check was skipped or stale.

## Acceptance criteria

- [ ] Verify both volume identities, their distinct mounts, the seeded YAML and both history tables. Verify the required credential relationships without recording secret bytes.
- [ ] Interrupt during credential or storage setup. Show which state a retry reuses, which inconsistency requires recovery, and that the retry neither rekeys a valid installation nor replaces its durable data.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#first-installation-and-ordinary-updates)

## Context

Give PR 2.5.3 the initialized state and its validated identities. Verify the durable config, separate read/write history mount and engine trace-only projection according to the [storage contract](../future/roadmap.md#durable-execution-traces).

Depends on [PR 2.5.1](PR-2.5.1-check-and-prepare-cluster.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Encrypted persisted state and partial provisioning require lifecycle and security review.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
