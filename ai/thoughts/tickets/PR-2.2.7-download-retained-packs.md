# PR 2.2.7 — List and download retained packs by exact selector

## Outcome

A Manager can inspect retained history offline, download original bytes by revision or version, and use an older ZIP in the ordinary staging workflow.

## Requirements

- List downloadable staged revisions with original actor/time and confirmed retained versions with original publisher/first confirmation; mark current staged and durably published independently. Include selectors. Omit validation by default; on request include the last completed report, diagnostics and timestamp or null. List offline. Download by exactly one revision ID or publication version, scoped to the authorized application, returning exact original bytes and SHA-256. Rollback uses download, stage, Publish. REST and shared operations here underpin Phase 3 MCP transfer/promotion.
- Build the published list from successful originating Publish receipts whose ZIPs are retained. Project `publishedBy` from `actor` and `firstConfirmedAt` from `confirmed_at`. Mark the row current when its request ID matches the application's current pointer. A Restart creates no additional published-pack entry and preserves the originating Publish’s actor and first confirmation time. Listing and download establish no durable protection.

- Confirmed history includes a late-confirmed version even if newer acceptances prevented it from ever becoming durably current. Use the original requester and first confirmation time for the retained version. Preserve the upload timestamp on the filesystem for retention and count a shared physical ZIP once when reasoning about its protection. [Pack history](../future/go-backend-roadmap.md#pack-history)

## Acceptance criteria

- [ ] Offline, verify original actor/time, published provenance, independent current markers, optional completed validation or null, and omission of unavailable ZIPs. A Restart preserves original publication provenance.
- [ ] Verify exact bytes and SHA-256 under both selectors, reject ambiguous or absent selectors and cross-namespace access, and download an older version to stage and publish it as a new publication.

- [ ] A loses its reply, B and C succeed, then A confirms late. While their ZIPs remain, list and download all three versions. A shows its original publisher and late confirmation time, B retains its successful receipt, and only C has the current-publication marker.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [publish reviewed packs](PR-2.2.6-publish-reviewed-packs.md). [Reviewed publication](../future/go-backend-roadmap.md#publishing-a-reviewed-revision) · [Staging](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Retained pack contract](../future/go-backend-roadmap.md#pack-history) · [Phase 1 REST](../future/phase-1-rest-api.md#publish-and-request-lookup)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Introduces an authorized download and history contract over retained files.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.
