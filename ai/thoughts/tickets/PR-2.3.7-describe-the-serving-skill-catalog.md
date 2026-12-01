# PR 2.3.7 — Describe only the generation observed by Console

## Outcome

A Caller gets a full, version-identified invocation document for the selected application and can tell when authoritative documentation is unavailable.

## Requirements

- Deliver the stable authenticated per-app OpenAPI URL returned by discovery and the read-only MCP tool `get_invocation_documentation(applicationId)`. The REST endpoint, MCP tool and Phase 3 browser use one shared operation with a fresh Caller access check on every request. The URL must exactly match discovery from PR 2.3.1. Include every published entry point, descriptions and schemas regardless of the caller’s skill roles. Framework evaluates those roles at invocation. User credentials are required.
- For a catalog with published skills, document one Invoke operation at `POST /api/cloud/v1/applications/{applicationId}/invoke`. Under its JSON request body, use `oneOf` with one variant per skill. Each variant requires `skill` and `input`, fixes `skill` to the local wire name (for example, `leaf` for catalog entry `fixture:leaf`), and uses that skill’s parsed input schema for `input`. Include the skill description and expose the catalog’s structured `accessPolicy` as `x-loomspan-access-policy` on the variant. Include any available output schema as skill metadata. The HTTP success envelope retains its string `result`. Document Phase 3 multipart invocation on the same operation. [REST Invoke contract](../future/phase-1-rest-api.md#invoke) · [Caller visibility](../future/go-backend-roadmap.md#invocation-documentation)
- Framework PR 38 delivered the engine route and its protocol fixture in commit `b2c2865658c174017aef09e012d49e3bbe963f9d`. Adopt that commit through Cloud’s [Framework input lock](../../../platform/framework-inputs.lock), or retain a newer pin that already includes it. Use the same pin for the engine build and fixture corpus. This ticket owns the Cloud consumer.
- Through the Full Cloud Console proxy, call `GET /_loomspan/observability/v1/namespaces/{namespace}/catalog` over the authenticated Console connection. The response identifies the captured generation with `namespace`, `instanceId`, `generationId` and nullable `publicationVersion`. Decode each entry’s qualified name, description and JSON-text schemas, including a null output schema. Preserve the effective entry-point policy: every `accessPolicy.allOf` clause must pass, with alternative roles within each `ROLES` clause. A staged ZIP, a receipt or a stale snapshot cannot establish what is active.
- Keep the lightweight observation in memory. Use the existing `/var/lib/loomspan/catalogs` mount (the shared volume’s `catalogs/` directory) as the sole durable catalog cache, with one complete replaceable file per application. Reuse only against a fresh authenticated observation with matching identity and version. Refresh on miss/change, recheck returned identity against the serving observation and atomically rename within the directory. Interrupted or racing refresh cannot mislabel or serve a stale generation.
- After authorization, Console unavailability always means retryable REST 503 or equivalent MCP tool error, including with cached data, on Go restart, and before first publication. Connected before first publication (including staged-only) returns 200 with valid empty paths, an explanatory description and no version. Return unavailable when the matching current catalog cannot be obtained.

- The saved file is shared across callers of the same namespace, irrespective of skill roles. A matching complete file and fresh observation avoid a Java refetch. An instance change or generation change requires refresh even for a same-version Restart. Confirm the returned namespace, instance, generation and publication before serving or replacing a file. Published-app documentation cannot fall back to empty paths while its first matching catalog is unavailable.

## Acceptance criteria

- [ ] Using the two-skill Framework fixture, verify that `paths` contains exactly the existing Invoke path and its POST operation. Assert that its JSON request schema has two variants, one for `leaf` and one for `model`. Each requires the local skill name and input and carries the matching description, input schema and structured policy. Verify that `leaf` retains both policy clauses and its available output schema, and that `model` carries its unrestricted policy. Read the document through REST and MCP as two Callers with different skill roles, including one who lacks the roles for `leaf`. All four reads return the same complete document.
- [ ] Use a lightweight Console fixture. With A serving and B staged with a different schema, both interfaces return the same A document for Caller and Manager. Only fresh observation of B plus its matching catalog changes the document. Exercise a stale refresh racing a publish and reuse of a matching saved file.
- [ ] Disconnect with a saved catalog, restart Go while offline, and disconnect before first publication. Verify unavailable on both interfaces. Reconnect with fresh matching identity to resume reads. Connected before first publication returns the contracted empty document. Inaccessible users and integration keys cannot read docs.
- [ ] Exercise the Go client against the materialized Framework fixture `loomspan-console-fixtures/application-rest/namespace-catalog.json`. Verify the request uses the contracted route and that the client reads its identity, nullable fields, schemas and policy clauses. Distinguish a successful active catalog with zero entries from an engine 404 for an absent namespace. Verify the configured catalog mount. A partial or failed refresh preserves complete bytes and cannot expose another app’s catalog.

- [ ] Exercise same-version Restart on the same JVM: keep `instanceId` and `publicationVersion` fixed, change `generationId`, and verify the proxy fetches the new catalog before serving it. Also exercise a matching cache hit and a confirmed first publication whose catalog has never been saved while Console is unavailable. Check matching cache reuse and retryable unavailability in the appropriate cases. After access is revoked even a previously cached document is inaccessible.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md). [Invocation documentation](../future/go-backend-roadmap.md#invocation-documentation) · [Proxy cache](../future/go-backend-roadmap.md#namespace-skill-catalog) · [Engine integration contracts](../future/execution-engine-api.md#integration-contracts) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Adds a cross-repository protocol dependency and persisted, generation-sensitive data.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
