# Readable invocation documentation code review — Cycle 1

## Scope and Repository State

Reviewed main at 0a73e5c, the pre-ticket baseline including Issues #7 and #8. No staged changes. Reviewed the untracked ticket, schema reader and tests alongside the unstaged documentation page, styles, workspace tests, two browser fixtures and user guide. Checked the Cloud document generator, catalog validation, pinned Framework declarations, browser transport, application scope and resource freshness. No plans were expected for the Fast-Track 2-Step Pipeline — Implementation & Review.

## Findings

No actionable findings remain.

## Findings Resolved in This Context

### [P2] Preserve map values and nullable array items

At `platform/web/src/cloud/invocationSchema.ts:41` and `:59`, object-valued additionalProperties and nullable arrays lost their nested declarations. For a map of nullable arrays of records, callers could see neither the item nor its required fields. The pinned Framework compiler accepts both forms and the method schema generator emits typed maps. The new workspace regression failed before the fix. The reader now descends into both shapes under the existing depth limit, and Fields renders the map value. Partial summaries still suppress examples.

### [P2] Explain an empty role condition

At `platform/web/src/cloud/InvocationDocumentationPage.tsx:99`, an empty ROLES list directed readers to raw JSON despite representing a known policy with no matching role. Framework a46d1f65 tests this exact policy in NamespaceCatalogIntegrationTest and the Cloud catalog accepts it. Show that no role satisfies the condition. The workspace regression verifies the message alongside unrestricted and denied policies.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Caller, Manager and Owner access, publication and policy | Existing Caller authorization, scope header, Skills default and accessCondition | Workspace role, direct route, policy and version assertions | Implemented |
| Nested inputs and outputs | describeSchema and Fields | Workspace nested object, array, typed map and output assertions | Implemented |
| Reliable JSON only | Skill checks and conservative schema examples | Schema unit cases and exact copied sample body | Implemented |
| Reference without invocation | ApiReference follows invocationOpenAPI including multipart description and response schemas | Workspace reference assertions and read-only request checks | Implemented |
| Raw source and safe text | Original response text used directly in React, clipboard and Blob | Workspace markup and clipboard checks, browser file comparison | Implemented |
| Selection, refresh and errors | ApplicationScope key and fresh resource gating | Workspace switch, empty states, refresh, unavailable and removal cases | Implemented |
| Keyboard and responsive layout | Native buttons, focusable pre and wrapping CSS | Chromium exercises three views at 320 and 1280 pixels | Implemented |

## Active Project Guardrails

None recorded in the design lens. Changes remain browser-only, preserve original data and leave permission checks and the invocation boundary intact. No external schema resolution or HTML injection.

## Open Questions and Assumptions

None.

## Verification Results

Ran in Ubuntu under `/tmp/loomspan-issue9-9yoN3P/platform/web` after comparing source and browser fixtures with the checkout. Copied the three updated source and test files again for the regression run.

- PASS — `npm test -- invocationSchema CloudApplicationWorkspace` — 65 tests before edits.
- PASS — `LD_LIBRARY_PATH=/tmp/issue6.hW0WrpTX/chromium-libs/usr/lib/x86_64-linux-gnu npm run test:e2e -- cloud-applications.spec.ts` — isolated Chromium fixture on the initial build.
- FAIL then PASS — `npm test -- CloudApplicationWorkspace -t summarizes` — reproduced the missing item summary, then verified both corrections.
- PASS — `npm run typecheck` and `npm test` — 727 tests across 56 files after edits.
- PASS — `git diff --check` in the Windows checkout.
- NOT RUN — signed Phase Four fixture requires the separate Go integration harness. Workspace tests and the isolated browser fixture cover the affected browser paths.

## Residual Risks and Optional Developer Checks

The installed build and browser fixture binary predate these corrections. The orchestrator owns rebuilding and checking the installed UI. This review made no deployment, application or publication changes.

## Disposition

`fixes-applied`
