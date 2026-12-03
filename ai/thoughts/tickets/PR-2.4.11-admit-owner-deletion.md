# Admit owner deletion and stop new work for the application

## Outcome

Once Go accepts Delete, every interface and backend worker observes one durable Deleting state and no new invocation can reach the old skills.

## Requirements

- Use the namespace and the current Owner permission. Serialize the decision to admit a management write with the decision to enter Deleting for that namespace. If a management write is pending or in progress (including uploads/staging, destination promotion, Publish, Restart, settings, access changes and integration-key writes), refuse Delete immediately. A busy app immediately returns 409 with a retry-later message and its existing operation can finish. Terminal publication receipts release their holds, including `failed` and `outcome_unknown`. Running invocations and manual trace saves/overwrites do not block Delete. Keep this coordination off the manual-save commit path.
- Persist Deleting on the existing Postgres row before acknowledging. Reserve the slug. Reject subsequent management writes before side effects. Authorized Stage, Publish and Invoke return 409 with reason `Deleting` before file work, selection warnings, allocating receipts/versions or engine dispatch. Block ordinary restore/recovery and routing across REST and MCP. Previously admitted work may finish. Keep phase-3 credentials, Caller permissions and information-disclosure rules.
- One deletion policy for all apps, including drafts. No cross-tab coordination, client creation token or freshness check. Internal cleanup and retention still select the original creation. A Go restart after acceptance leaves Deleting unfinished with slug reserved. The owner sees one state for active, failed or interrupted deletion. No V1 startup repair, deletion timestamp or attention state. Hand the admitted deletion to the background workflow in PR 2.4.13.

## Acceptance criteria

- [ ] An admitted skill-pack upload wins admission and finishes while owner Delete immediately conflicts. Reverse the ordering and verify writes, Publish receipts, new skill calls and automatic restore cannot slip through after Deleting. A terminal receipt releases its hold.
- [ ] With a skill invocation and its final trace write pending, owner Delete can persist and acknowledge. New REST and MCP calls get the Deleting conflict even if old skills remain loaded. Check denied and unverifiable access at the shared deletion entry point. PR 2.4.14 owns the public Delete routes and confirmation.
- [ ] A pending manual save or overwrite that passed its checks allows Delete admission to finish. PR 2.4.13 covers subsequent cleanup with the three permitted save outcomes. A backend restart preserves Deleting, including the create-same-slug conflict.

## Context

[Owner admission and failure policy](../future/go-backend-roadmap.md#application-permissions) · [Manual save race](../future/roadmap.md#opening-a-trace-file) · [Lifecycle and creation](PR-2.1.4-owner-applications.md) · [Receipt simplification](PR-2.3.13-simplify-publication-outcomes.md) · [Recovery](PR-2.2.9-recover-intended-publications.md). PR 2.4.14 owns the owner-facing entry points.

[Phase 4 completion evidence](../phases/go-backend-phase-4-diagnostics-and-deletion.md#completion-evidence) · [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) · [Phase 3 API conventions](../future/phase-3-api.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Admission spans authorization, durable lifecycle, existing management writers and engine dispatch.
- **Reassessment triggers:** Reassess if preceding work already delivers the production change and only bounded verification remains.

## Pipeline notes

Development checkout with no deployments. Destructive contract and storage changes are welcome. Use no compatibility shims or compatibility-version increments. Implement in numeric order on the cumulative checkout. Commit each completed ticket locally without syncing. An intermediate commit may break the build across a named handoff. Record the affected check and its downstream owner, and verify the integrated sequence at phase close.
