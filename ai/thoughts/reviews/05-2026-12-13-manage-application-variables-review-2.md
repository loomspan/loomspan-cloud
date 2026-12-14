# Manage application variables in the Full Cloud browser — Code Review — Cycle 2

## Scope and Repository State

Reviewed main at 893ff45. Its commit ahead of origin/main predates this change. The index was empty. The unstaged changes cover Cloud navigation, routing, application API types, styles, workspace tests, a REST/MCP test and publication guidance. The new Variables page and Issue #5 ticket are untracked. Excluded Issue #6, review records and unrelated line-ending differences. The Fast-Track 2-Step Pipeline — Implementation & Review remains appropriate because the UI consumes existing operations, validation data and permissions. No plans were required.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Pre-publication setup, replacement, confirmation and isolation | ApplicationVariablesPage sends literal form strings to the selected application and encodes removal names separately. The store keys edits by namespace and name. | Workspace tests check exact multiline PUT bodies, case, line breaks, cancelled and confirmed removal, application switching and the full set of writes. TestApplicationVariablesREST compares the resulting REST and MCP lists. | Implemented |
| Access and value lifetime | Cloud routing gates Variables on discovery. The shared operations in application_operations.go require Manager. The form is unmounted on submission and cancellation. The workspace resets on application, role or session changes. Requests have session and view cancellation, with fixed error copy. | Caller deep link, permission loss, cancellation, sign-out and return, rejected input, and REST status-only schema tests. | Implemented |
| Staged feedback and saved status | The page groups occurrences from the current retained report and compares with the separate name list. A write refreshes only names. The preparation guide explains the two states and explicit validation. | Manager test fills a repeated missing name alongside a differently cased variable and checks the original revision and timestamp. | Implemented |
| Rejection, reconnect and activation | Browser recovery reissues reads. Writes require an explicit action and cannot call Publish or Restart. | Workspace tests simulate a rejected write and lost response, assert refreshed status and count requests. | Implemented |

## Active Project Guardrails

None recorded in the design lens. Console-only routing is unchanged. No content classification, compatibility layer or backend production change was introduced.

## Open Questions and Assumptions

None.

## Verification Results

Ubuntu WSL2 on main. The web checks used a Linux copy of the current web source with matching lockfile and Linux dependencies. Go checks ran from platform.

- PASS — `npm test -- src/cloud/CloudApplicationWorkspace.test.tsx` — 38 tests.
- FAIL — `npm run typecheck` — the initial temporary copy lacked the sibling browser and Framework fixtures.
- PASS — `npm run typecheck` — repeated with both fixture directories in their repository layout.
- PASS — `npm run build:web` — Vite reported a chunk size warning.
- PASS — `npm test` — 700 tests across 55 files.
- PASS — `go test -count=1 -run Variable ./internal/cloudbackend` — includes the REST/MCP comparison.
- PASS — `go test ./...` — full default platform suite.
- PASS — `git diff --check -- platform/web/src platform/internal/cloudbackend/variables_rest_test.go docs/publication-packs.md` — tracked changes.

## Residual Risks and Optional Developer Checks

The browser suite uses simulated responses. The parity test uses a local backend and a fixture variable store. The installed UI and live persistence check remain paired with Issue #6 under the ticket's K3s instructions. No deployment or live data changes.

## Disposition

`clean`
