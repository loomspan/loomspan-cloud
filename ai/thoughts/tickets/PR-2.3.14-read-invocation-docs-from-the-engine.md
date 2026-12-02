# PR 2.3.14 — Serve invocation docs from one live engine catalog read

## Outcome

A Caller gets invocation documentation for the generation Java returned during the request. Go fetches the catalog on demand so V1 can serve docs without maintaining catalog files or retaining a catalog in memory for every namespace. A concurrent Publish or Restart can complete while the caller is reading docs.

## Requirements

- Keep one shared Go documentation operation for the browser, the stable REST documentation URL and the existing MCP tool. Check the signed-in user’s current Caller access on every request. Preserve the full OpenAPI document, including skill schemas and access policies visible to all authorized callers.
- For a published application, fetch the namespace catalog once over the live authenticated Console connection. Validate the response for the requested namespace using the existing engine protocol. Build the document from that single response, including its publication version. A successful fetch completes the read even if a different generation becomes active before Go responds. Omit generation-agreement checks against a separate serving observation, post-fetch snapshot refreshes and cutover retries.
- Preserve the connected-before-first-publication empty document and the existing unavailable outcomes. A failed or invalid catalog read for a published application cannot establish that it has zero skills.
- Keep catalog data only for the lifetime of the request. Remove Go’s durable catalog store and catalog-specific configuration, provisioning, deployment references and fixture expectations. Keep the shared volume and lightweight live engine observations used by other capabilities. Align the governing roadmap, engine contract and phase acceptance text with the new behavior.

## Acceptance criteria

- [ ] Two successive authorized reads of the same published application each fetch one catalog. Browser, REST and MCP expose the same document for the same engine response. Staging a different ZIP has no effect. A revoked user or integration key cannot fetch docs.
- [ ] Java returns catalog A and B becomes active before Go finishes. The caller receives A’s schemas and A’s publication version after one fetch, with no post-fetch observation or retry. The same rule applies across a Restart that preserves the publication version. A subsequent request uses the catalog Java returns on that read.
- [ ] With Console connected before first publication, including a staged-only application, the document has empty `paths`, the existing explanation and no publication version. A valid published catalog with zero entries retains its publication version. When Console is unavailable before a valid read, REST returns retryable 503, MCP returns the equivalent tool error, and the browser reports unavailability. An absent, invalid or wrong-namespace catalog for a published application also yields unavailability.
- [ ] Full Cloud can install and serve docs without a catalog directory or mount. Reads create no catalog files or cross-request memory cache. The updated contracts and fixtures express the single-read and cutover behavior.

## Context

This decision supersedes the persistent-cache and generation-recheck requirements in [PR 2.3.7](PR-2.3.7-describe-the-serving-skill-catalog.md) and the [namespace skill catalog roadmap](../future/go-backend-roadmap.md#namespace-skill-catalog). The [invocation documentation contract](../future/go-backend-roadmap.md#invocation-documentation) governs access, document contents and pre-publication behavior. The [engine integration contract](../future/execution-engine-api.md#integration-contracts) defines the generation-scoped response. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) governs delivery through the shared operation.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** The ticket changes observable behavior during concurrent publication and removes a persisted storage dependency across the backend and installer.
- **Reassessment triggers:** None.
