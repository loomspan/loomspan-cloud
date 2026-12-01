# PR 2.3.5 — Manage applications and transfer retained packs through MCP

## Outcome

A signed-in companion can create an application, configure it, operate its publication lifecycle, and administer access with exactly the user’s permissions.

## Requirements

- Expose Phase 1–2 operations through the Full Cloud HTTP MCP endpoint by calling the shared services. Cover repeatable owner/slug creation, discovery, status/latest operation, by-ID receipt, pack history, upload, download, explicit validation, reviewed Publish, Restart, variable list/set/remove, mission timeout, trace policy, requests enabled and operations-log read. Preserve Phase 2 REST behavior, checks, actor and namespace scoping. Browser management screens beyond Phase 3 staging/status belong to the administration UI workstream.
- Expose owner-only membership, role definition/grant and named integration/key administration from earlier tickets through MCP. Credential verification is per interface. Each operation checks the user’s current permission once. Preserve 404/403 distinction and actionable equivalent MCP errors. Variable reads return only names and configuration status. Only issuance returns a key secret. The operations log excludes key secrets and saved application variable values.
- Use contracted MCP tool names and inputs: upload_pack(applicationId, zipBase64), list_packs(applicationId, includeValidation=false), download_pack with exactly one staged-revision or publication-version selector, validate_pack with explicit revision, and publish_pack with the reviewed revision and stale-selection confirmation when needed. Return original ZIP bytes as base64 and SHA-256 of original bytes. ZIP limit is 1,000,000 bytes inclusive after decoding. The standalone adapter’s 1 MiB cap would reject the required 1,333,336 base64 bytes for a maximum-size pack before JSON framing. Size Full Cloud HTTP admission for the encoded payload and framing. PR 2.3.8 owns the final cap for larger file calls.
- Full Cloud `publish_pack` waits for the shared Publish operation and returns its caller-visible outcome as soon as it is available. The MCP handler, Go HTTP server and ingress must accommodate the [210-second Publish response budget](../future/phase-1-rest-api.md#publish-and-request-lookup). Receipt creation alone keeps the call open. Return `pending` only if the accepted request is still queued 90 seconds after it first entered the queue. If it becomes eligible at the exact deadline, continue waiting for the ordinary Publish outcome. The MCP adapter observes the shared operation’s deadlines and outcomes.
- Return the stable request ID for an accepted Publish, with the confirmed version on success or the diagnostic on known failure. Reconfirm the warned-about current revision if staging changes again. Restart needs a first publication, preserves version and gets a new request ID. An uncertain outcome can be polled by ID after a newer request. No automatic resubmission.

- A successful upload returns the staged revision ID and revision-specific validation feedback. Identical current bytes reuse the same revision, actor, timestamp and completed report (including invalid reports). An explicit validation attempt targets the requested revision. If unavailable, the last completed report remains visible. Pack listing works offline. By default omit validation; when requested, return the last completed report and time or null. Staged and confirmed publication entries carry their own provenance and independent current markers.
- For reviewed Publish, if A was selected and B is now staged, return both IDs before allocating a receipt. A confirmation of A against B while C is current must return a fresh warning. If B is still current, publish retained A after fresh validation and leave B staged. Missing retained bytes prompt re-upload. Already-published and no-staged-revision outcomes allocate no request ID and make no Java call. If the engine reply is lost after dispatch and the [30-second confirmation window](../future/go-backend-roadmap.md#unconfirmed-publications) expires without confirmation, return `unconfirmed` with the original ID and explain that publication may still complete.
- Preserve the Phase 2 settings contract. Variable reads expose saved names only. Trace policy and timeout have saved and observed active values. A cleared timeout inherits the installation default. Disabling requests immediately gates new invocations while admitted work may finish. The existing execution-view switch is exposed separately in PR 2.3.8.

## Acceptance criteria

- [ ] Through the Full Cloud HTTP MCP endpoint, hold an accepted Publish in the queue past 30 seconds, then release it before the 90-second queue deadline and confirm publication. Verify that the original `publish_pack` call stays open and returns success, its original request ID and the confirmed version. Verify exactly one engine Publish dispatch for that request.
- [ ] Through the Full Cloud HTTP MCP endpoint with a local client and one authenticated session, upload a valid 1,000,000-byte ZIP from disk. Download the returned revision to a second file and compare bytes and SHA-256. Exercise invalid encoding/oversize, selector errors, optional validation listing, published selection and wrong-app denial.
- [ ] With a signed non-owner Manager, verify settings and write-only variables, stage/validate, stale-selection warning and confirmation, independent current markers, Publish/Restart receipts, latest/by-ID status and actual actor in operations history. Exercise unpublished Restart and durable receipt lookup after a newer request.
- [ ] Verify repeat creation returns the same namespace. Exercise owner access and key-management tools and representative denials. A Caller can discover the app but cannot manage it. Confirm MCP operations use the same service outcomes as REST. Promotion, docs, Invoke, view setting and invocation history have dedicated tickets.

- [ ] With a local MCP client, confirm A against an outdated B and observe the fresh warning for C with no accepted Publish. Then confirm A against C and verify the original revision is published while C stays staged. With Console offline, read retained pack history and a prior receipt by ID. Restart before a first publication yields `not_yet_published` with zero accepted requests.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [grant application skill roles](PR-2.3.2-grant-application-skill-roles.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md), [invoke with rotatable integration keys](PR-2.3.4-invoke-with-rotatable-integration-keys.md). [REST lifecycle and settings](../future/phase-2-rest-api.md) · [Creation](../future/go-backend-roadmap.md#application-creation) · [Pack tools and transfer CI](../future/go-backend-roadmap.md#pack-history) · [Reviewed Publish](../future/go-backend-roadmap.md#publishing-a-reviewed-revision) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Exposes public tools spanning credential and publication lifecycle contracts.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
