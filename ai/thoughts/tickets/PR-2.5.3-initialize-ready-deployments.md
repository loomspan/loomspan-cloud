# PR 2.5.3 — Initialize a usable Full Cloud deployment

## Outcome

An operator receives the Console URL when the requested backend and engine are ready for first use.

## Requirements

Use one public hostname for the Console browser UI, REST and MCP through the Go backend. Preserve the internal engine listener, restricted engine network policy, installation credentials, retention workload and mounted settings. Application sign-in and the live invocation smoke have separate acceptance owners. An empty engine that can serve its authenticated snapshot is a valid first installation.

Readiness applies to the desired pods of both deployments. An earlier successful check is advisory because cluster conditions can change. Storage and credentials left by a timeout must permit a later Reconcile once the operator fixes the fault.

Use the immutable image references supplied by the bundle by default and accept an operator-supplied reference for each workload.

## Acceptance criteria

- [ ] Pass check, then remove a required prerequisite in a fixture. Initialize detects the changed condition. Repeat with check skipped.
- [ ] Withhold each deployment's readiness in turn and observe no success URL. Release the hold before the timeout and verify success and the configured Console URL. Let a separate run expire and verify a nonzero exit, the pending deployment name and retained state.
- [ ] Exercise the normal image-selection path with a pair of candidate default index references and again with backend and engine overrides from a reachable local registry. Verify the resulting deployments select the intended pair. PR 2.5.8 repeats this against unpacked bundles; PR 2.5.19 checks actual GHCR defaults. Neither a public image nor a signed-in session is a prerequisite for Initialize to declare both deployments Ready.

[Installer contract and existing operator procedure](../../../platform/deploy/k3s/README.md#certificate-issuance-and-cold-start-observation)

## Context

On timeout leave the installation available for the retry implemented by PR 2.5.4. Preserve the existing public browser, REST and MCP surfaces and internal engine boundary. [Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces)

Depends on [PR 2.5.2](PR-2.5.2-initialize-storage-and-credentials.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Installation and recovery procedures](../../../platform/deploy/k3s/README.md) · [Configuration and lifecycle contracts](../future/go-backend-roadmap.md) · [Engine startup contract](../future/java-execution-engine-roadmap.md#startup-and-readiness)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** First deployment coordinates multiple services, credentials and readiness contracts.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
