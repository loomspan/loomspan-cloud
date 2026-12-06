# PR 2.5.1 — Inspect a K3s cluster and prepare its namespaces

## Outcome

An operator can identify missing prerequisites before making changes, then prepare a selected cluster for installation.

## Requirements

The operator runs this Go CLI on a Linux administration host against an existing, explicitly selected kubectl context. The Windows path uses that same CLI inside WSL2. Cluster provisioning and Supabase project setup remain operator tasks. A fresh cluster can be checked before either Loomspan namespace or its input Secrets exist.

Report which prerequisite is missing or could not be inspected. Traefik ingress support, Longhorn storage and the designated cert-manager issuer can be inspected. Demonstrating cross-node file locking requires a live probe later. The check must not create namespaces, submit manifests, or launch probe pods. Prepare owns the two namespaces, `loomspan-management` and `loomspan-engine`; Initialize owns storage and workloads.

Keep `prepare` safe to repeat. Preserve restricted pod security in the engine namespace.

## Acceptance criteria

- [ ] Run check before Prepare, including against a fixture missing a prerequisite. Its output distinguishes verified, missing and unverified conditions. Observe zero writes on both the success and failure paths.
- [ ] After Prepare, the operator can provision the management namespace input Secrets. Repeating Prepare preserves them and the engine namespace security settings.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#cluster-and-database-prerequisites)

## Context

Use the runbook’s version and capability requirements for Traefik, Longhorn and cert-manager. Print the selected context even when a dependency is missing. Hand PR 2.5.2 the prepared namespaces and distinguish absent pre-install inputs from failed cluster prerequisites.

Can start from the current local checkouts. [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** A new operator interface spans cluster discovery, authorization and namespace setup.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
