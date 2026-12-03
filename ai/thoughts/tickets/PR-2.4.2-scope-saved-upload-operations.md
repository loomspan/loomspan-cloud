# Authorize and serve saved uploads in both profiles

## Outcome

REST clients and the browser backend can import into the correct destination, inspect saved evidence and manage disk use through the shared store.

## Requirements

- Full Cloud uses the signed-in user’s credential on public and internal installations. Standalone keeps loopback listeners, local pairing for the browser and its own MCP credential. For streamed trace uploads preserve Console’s applicable trace-import limits. The smaller pack/invocation limits belong to those operations. Use Full Cloud routes under `/api/cloud/v1/applications/{applicationId}/uploads`: POST for import, GET for listing, GET and DELETE on `/{traceId}` for inspection and removal, GET `/{traceId}/raw` for streaming original bytes. Reuse Console analysis operations for detailed views. Provide corresponding authenticated loopback Console operations. Include `sizeBytes` for each entry. PRs 2.4.3 and 2.4.4 expose these operations in MCP and the browser.
- Before saving, validate the file, show recorded and proposed destination namespaces, and require destination confirmation. Prefer the recorded namespace among permitted destinations, otherwise propose the current one. Users may choose any permitted destination. Confirm an observed duplicate separately. Reuse the shared processor to obtain recorded facts for the preview. Preview can be stateless: the client may resubmit the bytes and confirmed destination to Save. Perform the write checks on that request. A preview creates no persistent upload or management hold. Subsequent reads authorize the stored destination.
- In Full Cloud check current diagnostic (Manager or Owner) permission per request. Save checks application existence and write eligibility, including Deleting, before side effects. Invalid or missing credentials return 401. Missing/inaccessible returns 404, insufficient role 403, unavailable lookup 503. An admitted save takes no management-write hold. If deletion overlaps, it may be saved then removed, fail when its directory disappears, or land under the recreated namespace. Preserve these V1 outcomes.
- Consume PR 2.1.2 effective manual byte limits at save time. Sum current saved original bytes, counting the incoming size less the observed replaced size. Allow neutral/decreasing writes when already over quota. Reject an increase that would exceed or keep usage above quota with current usage, effective limit and excess bytes. An invalid namespace override yields 503 for save/overwrite without mutation. No quota previews or special quota success responses. Concurrent saves can overshoot. No reservation, serialization or commit-time recheck.
- Console-only uses target credentials to discover permitted destinations for a new import or overwrite. With local Console authentication, list stored namespaces, inspect, stream raw bytes and delete saved copies offline, including after restart. Namespace collections span targets exposing the same namespace. Console-only has no manual-upload quota. For the local Trace Storage screen, apply the shared individual deletion routine across local collections after one confirmation. Continue past failures and report deleted and failed counts. A rollback, recovery journal or new Cloud bulk-delete operation is outside scope. Keep transient open-from-disk separate from Save.

## Acceptance criteria

- [ ] Exercise the route family with signed tokens for owner, Manager, Caller and inaccessible applications. Confirm destination mismatch handling, writable state and separate namespace collections. Listing an incompatible upload succeeds, inspection returns the existing version diagnostic, raw streams the original, and removal affects only the saved copy.
- [ ] Quota rejection preserves existing data and returns the three contracted byte values. A quota reduction preserves files. An already-over-limit neutral or smaller overwrite succeeds. Two independently accepted increases can finish above limit. A malformed override skips that namespace until corrected, while another namespace continues.
- [ ] In Console-only restart offline with saved namespaces. Existing reads and deletion succeed locally, while a new save needs a connected target. Switching between two targets that expose default sees the same collection. Offline bulk deletion attempts all files and supports retrying survivors.

## Context

[PR 2.4.4](PR-2.4.4-manage-uploads-in-console.md#developer-decision) supersedes the recorded trace ID in the saved item routes with the destination-scoped `uploadId`.

Builds on [PR 2.4.1](PR-2.4.1-persist-manual-traces.md). [Profile and import contract](../future/roadmap.md#opening-a-trace-file) · [Save-time quota](../future/go-backend-roadmap.md#manual-trace-upload-quota) · [Reloadable settings](PR-2.1.2-backend-readiness.md) · [Membership checks](PR-2.3.1-share-applications-with-members.md). PR 2.4.11 verifies overlap with real Delete admission.

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Profile-specific authorization, REST contracts and quota races require independent review.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.
