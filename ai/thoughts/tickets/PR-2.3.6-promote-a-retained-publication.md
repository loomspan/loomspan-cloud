# PR 2.3.6 — Promote a retained publication into destination staging

## Outcome

A Manager of two applications can prepare a tested publication for review in the destination while its current publication keeps serving.

## Requirements

- Deliver a shared promotion operation with REST and MCP entry points. At admission check both permission to read the source publication and permission to stage at the destination before side effects. Read the selected immutable publication through the same retained-pack operation as download. Import through ordinary destination staging. The later administration UI calls the same operation.
- When namespaces differ, deterministically rewrite the ZIP root to the destination namespace, SKILL.md frontmatter name and optional loomspan.executor-config owner key. Preserve instructions, skill definitions, nested config and explicit external references. Reuse original bytes if no changes are needed. Destination package checks apply, including qualified-name length, limits and destination variable validation. Never copy source administrative settings or secret values.
- Compare transformed ZIP bytes by the ordinary atomic staging digest rule. A retry matching current staging preserves its actor/time/report, including invalid completed reports. An older identical digest becomes a new revision if a different revision is current. An unavailable validation leaves the new pack staged. A new revision gets an ordinary destination push entry, with optional generic promotion note and no persisted source-app/version reference. Publish requires separate review and action.

- The caller chooses both namespaces and the retained source publication version. Apply Manager permission separately to the source and destination, even across different owners. Reuse the admitted identities when calling download and staging internally. Preserve the source ZIP and its history. No special QA/production direction, promotion receipt or source-to-destination tracking record is needed.
- Validate the transformed archive using the ordinary destination inspection, including the qualified skill name limit (destination namespace + two separators + local name ≤ 64 ASCII characters). An invalid archive is rejected before staging. Missing destination variable values instead produce validation findings on the newly staged revision. Concurrent identical imports converge under the existing staging rules.

## Acceptance criteria

- [ ] Promote the same retained publication twice through shared REST/MCP behavior. Compare resulting ZIP bytes, revised names and untouched assets/refs. Verify original actor/time/completed report survive the retry. Stage a different ZIP and repeat promotion to obtain a new revision. Serving and operations counts show no automatic Publish.
- [ ] Exercise source-only and destination-only Manager access, unknown/unretained selection, and a source pack invalid for the destination namespace. Rejections preserve destination files, staging and history. Exercise a missing destination variable and verify ordinary destination feedback and current publication.

- [ ] Verify the source version still downloads byte for byte after promotion. When no namespace edit is needed, the destination receives the original bytes. An identical retry creates no extra push entry; a newly staged transformed ZIP records the promoting Manager and destination time. A longer destination namespace that exceeds the qualified-name limit preserves the former destination revision and report.

## Context

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [manage publications through mcp](PR-2.3.5-manage-publications-through-mcp.md). [Promotion](../future/go-backend-roadmap.md#publication-promotion) · [Staging](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Package format](../future/publication-package-format.md) · [Operations log](../future/go-backend-roadmap.md#application-operations-log) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Two-application authorization, byte-level transformation and staging concurrency affect publication correctness.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
