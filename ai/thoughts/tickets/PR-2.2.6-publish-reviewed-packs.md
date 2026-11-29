# PR 2.2.6 — Revalidate and publish the exact revision a Manager reviewed

## Outcome

A Manager can finish reviewing revision A even when someone else stages B, and publish A with the destination’s current settings.

## Requirements

- Keep Phase 1 digest comparison and staging atomic under the application row lock. Identical current ZIPs keep their revision, actor and timestamp, reuse completed reports including invalid results, and share a running initial attempt. If no completed report or active attempt exists, retry. Identical bytes from an older revision produce a new staged revision when the current digest differs, reusing retained bytes.
- Explicit validation targets a named retained staged revision and runs fresh with current settings. Use the configured-name lookup for this recheck. Fresh validation within an accepted Publish uses the attempt's captured variable map as specified in [PR 2.2.3](PR-2.2.3-apply-application-variables.md). A completed result and timestamp belong to that revision even if staging changes. Later edits leave the report visible. An unavailable recheck returns no partial findings and preserves the last completed report. Keep Phase 1 archive, diagnostics and placement limits, including the inclusive 32 MiB encoded missing-variable discovery budget, 16 MiB engine report limit and 30s Validate deadline.
- After authorization and the Deleting check, no staged revision yields 409 no_staged_revision. If selected A differs from B, return 409 stale_selection naming both. Confirmation repeats the request with selected A and the warned-about B. Under the row lock recheck B is still current; if now C, return a fresh warning for A/C. Accept A only while its bytes remain. Leave the newer revision staged. After resolving confirmation, selecting the current publication's revision yields 200 already_published even if a value was removed or the engine is offline. These selections produce no engine call, request ID or new version.
- For a new publication accept and protect the selected ZIP before fresh validation and placement checks. Invalid/missing variables fail with 422, unavailable validation/placement with 503, known Java rejection preserves its status/message. Return the accepted ID. Preserve the prior publication; release the failed request's protection. A failed target never appears as a confirmed pack.
- Determine protection per namespace and digest from the current staged revision, the current publication's originating Publish, and every outstanding receipt that could still take effect. Any match protects the file, including a match through another revision. Derive this directly from those records. Admission and simulated removal take the same short application row lock. Removal rechecks all three sources while holding it. Phase 4 owns the production trimmer.

- At admission fix the reviewed revision and its ZIP reference. Before engine Publish, run fresh validation even when the staged report passed. Use separate 30-second Validate and engine Publish exchanges, each covering connect, upload, response headers and body. Recheck placement before engine Publish. A validation timeout produces a terminal 503 with the accepted ID and zero engine Publish calls. If shutdown interrupts an already dispatched engine Publish, apply the ordinary lost-reply rule. A known Java rejection keeps its status and exact diagnostic. A Publish 204 confirms the new version; commit success before responding and request a fresh observation for routing. [Dispatch eligibility](../future/go-backend-roadmap.md#dispatch-eligibility-for-validate-and-publish) · [Engine responses](../future/execution-engine-api.md#validate-and-publish-responses)

## Acceptance criteria

- [ ] Revalidate an invalid or valid cached revision after changing settings, then interrupt a recheck. Verify results, timestamps, missing-variable paths and unavailable feedback are revision-specific. Exercise duplicate and superseded uploads.
- [ ] Stage A, then B, then C between warning and confirmation. Reject stale confirmation without allocation. Confirm A against C, check fresh validation, publish A and leave C staged. Repeat with A already current and a missing variable, and with a removed historical ZIP.
- [ ] Exercise acceptance before simulated removal and removal before acceptance. Confirm protection or a 409 re-upload instruction with no receipt respectively. Fail one accepted operation while another protected revision uses the same digest and verify simulated removal still skips the shared ZIP.

- [ ] Publish A, stage B, and select A again. First return the A/B warning. Confirm against B and return already_published with no new ID, version, validation or engine Publish, even if a required value was removed.
- [ ] Between Validate and engine Publish, observe the old pod terminating alongside its replacement. Verify zero engine Publish calls to either pod, a placement failure on the accepted ID, and unchanged durable current. During a watch interruption pause new dispatches until relist, watch reestablishment and a current eligible observation. A sole nonterminating Ready=False pod with an empty authenticated namespace snapshot can receive a first publication.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Depends on [record publication operations](PR-2.2.1-record-publication-operations.md), [apply application variables](PR-2.2.3-apply-application-variables.md), [select mission timeouts](PR-2.2.4-select-mission-timeouts.md). [Reviewed publication](../future/go-backend-roadmap.md#publishing-a-reviewed-revision) · [Staging](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Retained pack contract](../future/go-backend-roadmap.md#pack-history) · [Phase 1 REST](../future/phase-1-rest-api.md#publish-and-request-lookup)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes public operations, validation caching and concurrent selection of retained bytes.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.
