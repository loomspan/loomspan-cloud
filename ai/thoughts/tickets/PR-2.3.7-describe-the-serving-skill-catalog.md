# PR 2.3.7 — Describe only the generation observed by Console

## Outcome

A Caller gets a full, version-identified invocation document for the selected application and can tell when authoritative documentation is unavailable.

## Requirements

- Deliver the stable authenticated per-app OpenAPI URL returned by discovery and one read-only MCP tool taking namespace. The REST endpoint, MCP tool and Phase 3 browser use one shared operation with a fresh Caller access check on every request. The URL must exactly match discovery from PR 2.3.1. Include every published entry point, descriptions and schemas regardless of the caller’s skill roles. Framework evaluates those roles at invocation. User credentials are required.
- Implement or integrate the contracted authenticated namespace catalog read through the Full Cloud Console proxy. Verify the Framework input used by Cloud supplies a complete catalog from one active generation, including names, descriptions, input schemas, available output schemas and effective entry-point access policies, tagged with namespace, instanceId, generationId and publicationVersion. A staged ZIP, a receipt or a stale snapshot cannot establish what is active.
- Keep lightweight observation in memory and one complete replaceable file per application on the Go-owned shared-volume catalog mount. Use a single durable cache location. The installer already provisions and mounts `/var/lib/loomspan/catalogs`; reconcile that location with the roadmap’s `skill-catalogs/` name in this ticket. Keep the installer, Go and documentation consistent without duplicate caches or migration shims. Reuse only against a fresh authenticated observation with matching identity and version. Refresh on miss/change, recheck returned identity against the serving observation and atomically rename within the directory. Interrupted or racing refresh cannot mislabel or serve a stale generation.
- After authorization, Console unavailability always means retryable REST 503 or equivalent MCP tool error, including with cached data, on Go restart, and before first publication. Connected before first publication (including staged-only) returns 200 with valid empty paths, an explanatory description and no version. Return unavailable when the matching current catalog cannot be obtained.

- The saved file is shared across callers of the same namespace, irrespective of skill roles. A matching complete file and fresh observation avoid a Java refetch. An instance change or generation change requires refresh even for a same-version Restart. Confirm the returned namespace, instance, generation and publication before serving or replacing a file. Published-app documentation cannot fall back to empty paths while its first matching catalog is unavailable.

## Acceptance criteria

- [ ] Use a lightweight Console fixture. With A serving and B staged with a different schema, both interfaces return the same A document for Caller and Manager. Only fresh observation of B plus its matching catalog changes the document. Exercise a stale refresh racing a publish and reuse of a matching saved file.
- [ ] Disconnect with a saved catalog, restart Go while offline, and disconnect before first publication. Verify unavailable on both interfaces. Reconnect with fresh matching identity to resume reads. Connected before first publication returns the contracted empty document. Inaccessible users and integration keys cannot read docs.
- [ ] Verify the configured catalog mount and generation-scoped provider contract agree with the implementation. A partial or failed refresh preserves complete bytes and cannot expose another app’s catalog.

- [ ] Exercise same-version Restart with a new generation, a matching cache hit, and a confirmed first publication whose catalog has never been saved while Console is unavailable. Check matching cache reuse and retryable unavailability in the appropriate cases. After access is revoked even a previously cached document is inaccessible.

## Context

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md). [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation) · [Proxy cache](../future/go-backend-roadmap.md#namespace-skill-catalog) · [Engine integration contracts](../future/execution-engine-api.md#integration-contracts) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Adds a cross-repository protocol dependency and persisted, generation-sensitive data.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
