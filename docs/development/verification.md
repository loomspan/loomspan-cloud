# Verification requirements

Cloud owns the required outcomes and rationale, signed-token fixtures and local MCP clients. `loomspan-cloud-test-suite` owns executable integration scenarios, procedures and run evidence, including live companion selection and configuration. Record versions, topology, commands, expected and observed results and gaps without credentials. Only executed checks count as evidence.

## Local Full Cloud

Use the [designated K3s fixture](../../platform/deploy/k3s/README.md#verification-on-the-designated-fixture) for installed infrastructure checks.

- Verify encrypted storage mounts, recovery layout, same-directory atomic rename, and visibility. On two distinct nodes, verify exclusive locking while held and acquisition after release. Single-node success cannot close cross-node acceptance.
- Replace the engine and inspect/download a retained run from its predecessor. During deletion, verify cleanup waits for old-writer drain or confirmed termination, including both JVM restart within a pod and pod replacement.
- Verify ingress bodies, long-running operations, streaming diagnostics, and large trace analysis using the actual deployed route and workspace.
- Verify readiness recovery after dependencies return, installer retries/reconciliation, and backup recovery. Installer workload readiness does not prove every application's publication has resumed serving.

## Application and companion workflow

Verify owner sign-in, application creation, role assignment, staging, validation, publication, invocation, and explanation of a retained run. A Caller can discover the application and read its invocation documentation but cannot inspect Manager-only diagnostics. Carry the application namespace and returned root session ID into the Manager's retained-run lookup.

For live companion acceptance, exercise signed-in and signed-out consent, callback, token exchange, refresh/reauthentication, discovery, and local file transfer. Confirm the companion acts with current application permissions. Verify browser, REST, and MCP under [interface intent](../product-intent.md#product-and-interface-boundaries). Exercise skill invocation through REST and MCP.

## Application variables

Use the locked Framework variable fixture corpus already consumed by the build. Compare discovered names and authored occurrences, including mapping keys, aliases, excluded fields, malformed names, and key collisions. Follow the fixture corpus for exact expected results rather than maintaining another specification here.

Identical variable names must resolve independently across private applications, even with conflicting host values. Reject host fallback. A missing required value must leave the old generation serving. Save a replacement value and Restart: new work receives it while already admitted work keeps the earlier value. Repeat after engine replacement. Include tenant Vertex credentials and variable-selected connection configuration.

## Extension security before v1

See the [blocking outbound requirements and evidence conditions](../../ai/security/network-isolation.md#release-obligations) for CLOUD-OUT-1 through CLOUD-OUT-6.

## Public release verification

Use the existing [candidate and promotion workflow](../../platform/README.md#cloud-prerelease-promotion). Public tags, pushes, and publication require explicit release authorization; this checklist does not authorize them.

- Verify Framework publication and a fresh hosted fetch of the exact pinned commit before Cloud publication. Resolve any downstream locks and public links against those actual artifacts.
- Promote the approved bytes and image digests. Rebuilding the same source is not proof of identical release bytes. Retries use the original candidate artifacts.
- Verify both image indexes anonymously, their amd64/arm64 entries, and the digests named by both installer bundles. Install using published defaults without local image overrides.
- Verify checksums for released archives, the matching bundled/installed skill, native Console startup and a known run, signed-in Full Cloud diagnostics, and a released-binary consumer path in Sidecar or support-triage.
- Verify public versions, Framework commit, prerelease labeling, disposable-data policy, and actual macOS signing/notarization status. Native Arm and macOS execution need evidence from those environments, not cross-compilation alone.
