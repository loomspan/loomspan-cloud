# Verification follow-up

This page preserves useful acceptance work from the retired implementation plans. It is not a completion report. Reconcile each item with current evidence before marking it complete; old automated results do not establish that a particular installed environment or public release works.

## Local Full Cloud

Start with the [documentation roadmap and WSL2 validation plan](../../ai/thoughts/future/documentation-roadmap.md). Use the [K3s verification procedures](../../platform/deploy/k3s/README.md#verification-on-the-designated-fixture) for the installed checks. Record source/image versions, topology, commands, expected/observed results, and pending items.

In addition to ordinary first-run smoke checks, carry forward these installed-environment checks:

- Verify encrypted storage mounts, recovery layout, same-directory atomic rename, and visibility. On two distinct nodes, verify exclusive locking while held and acquisition after release. Single-node success cannot close cross-node acceptance.
- Replace the engine and inspect/download a retained run from its predecessor. During deletion, verify cleanup waits for old-writer drain or confirmed termination, including both JVM restart within a pod and pod replacement.
- Verify ingress bodies, long-running operations, streaming diagnostics, and large trace analysis using the actual deployed route and workspace.
- Verify readiness recovery after dependencies return, installer retries/reconciliation, and backup recovery. Installer workload readiness does not prove every application's publication has resumed serving.

## Application and companion workflow

Repository-owned verification uses signed-token fixtures and local MCP clients. `loomspan-cloud-test-suite` owns selection, configuration, and execution of live AI companion tests.

Use a small application to verify the complete user journey: owner sign-in, application creation, role assignment, staging, validation, publication, invocation, and explanation of a retained run. A Caller can discover the application and read its invocation documentation but cannot inspect Manager-only diagnostics. Carry the application namespace and returned root session ID into the Manager's retained-run lookup.

For live companion acceptance, exercise signed-in and signed-out consent, callback, token exchange, refresh/reauthentication, discovery, and local file transfer. Confirm the companion acts with current application permissions. Verify browser, REST, and MCP under [interface intent](../product-intent.md#product-and-interface-boundaries), including the explicit browser invocation deferral.

## Application variables

Use the locked Framework variable fixture corpus already consumed by the build. Compare discovered names and authored occurrences, including mapping keys, aliases, excluded fields, malformed names, and key collisions. Follow the fixture corpus for exact expected results rather than maintaining another specification here.

For integration coverage, publish the same variable names with different values in two private applications, with a third value on the engine host. Verify application isolation and no host fallback. A missing required value must leave the old generation serving. Save a replacement value and Restart: new work receives it while already admitted work keeps the earlier value. Repeat after engine replacement. Include tenant Vertex credentials and variable-selected connection configuration.

## Extension security before v1

All six [outbound release gates](../../ai/thoughts/plans/2026-12-16-outbound-network-protections-testing.md#installer-preflight-and-release-qualification) remain open. For each designated topology record versions, architecture, enabled families, controller state, positive control and receiver evidence, and gaps. Repeat the recovery procedure with freshly verified nodes. Installer probes cover only minimum paths.

The beta.10 starter's SpringAiProviderIntegration constructs OpenAI Responses and Anthropic clients using the supplied API keys, and Gemini using an API key or Vertex service-account JSON. TenantVertexPolicy checks resolved Vertex settings before preparation. Keep ambient SDK variables, provider profiles and application-default credentials out of the engine image and pod. For each enabled client, verify variable-selected endpoints, invalid settings and credential canaries through construction, validation, publication, restoration and explicit invocation. Review any new factories, connection pools, SDK defaults or startup hooks before enabling them. Require zero customer-directed connections before invocation and only application credentials at the fixture.

Exercise vetted extensions with untrusted destinations. Verify that public Loomspan callbacks have only the caller's authority, private infrastructure is unreachable, and requests to the engine's loopback listener cannot inherit platform credentials or gain authority from local origin. Confirm that the authenticated readiness probe still works and that [new providers require no K3s policy changes](../product-intent.md#deployment-and-durable-state).

## Public release verification

Use the existing [candidate and promotion workflow](../../platform/README.md#cloud-prerelease-promotion). Public tags, pushes, and publication require explicit release authorization; this checklist does not authorize them.

- Verify Framework publication and a fresh hosted fetch of the exact pinned commit before Cloud publication. Resolve any downstream locks and public links against those actual artifacts.
- Promote the approved bytes and image digests. Rebuilding the same source is not proof of identical release bytes. Retries use the original candidate artifacts.
- Verify both image indexes anonymously, their amd64/arm64 entries, and the digests named by both installer bundles. Install using published defaults without local image overrides.
- Verify checksums for released archives, the matching bundled/installed skill, native Console startup and a known run, signed-in Full Cloud diagnostics, and a released-binary consumer path in Sidecar or support-triage.
- Verify public versions, Framework commit, prerelease labeling, disposable-data policy, and actual macOS signing/notarization status. Native Arm and macOS execution need evidence from those environments, not cross-compilation alone.

Keep unexecuted external checks pending. This page intentionally drops historical ticket sequencing and candidate-specific identifiers; use the candidate under review and its actual receipts.
