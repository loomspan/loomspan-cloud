# Manage application variables in the Full Cloud browser Code Review — Cycle 1

## Scope and Repository State

Reviewed main at 893ff45 with no staged changes. Issue #5 includes the untracked ticket and Variables page, Cloud navigation and routing, client types, styles, workspace tests, the REST/MCP test and publication guidance. Excluded the existing local commit, Issue #6 and unrelated WSL checkout differences. The Fast-Track 2-Step Pipeline — Implementation & Review remains appropriate because authorization, persistence, wire contracts and publication behavior stay unchanged.

## Findings

No open findings after re-review.

## Findings Resolved in This Context

### [P2] Preserve internal line breaks in variable names

- Location: `platform/web/src/cloud/ApplicationVariablesPage.tsx:119`
- Scenario: Add a name containing a line break between App and Region when AppRegion already exists.
- Impact: The single-line input silently joined the two parts and the PUT would replace AppRegion.
- Evidence: `platform/internal/publicationpack/variables.go:261` permits internal line breaks. The new workspace test observed AppRegion in the outgoing request before the fix.
- Fix: Use a one-row textarea for the name, remove its unused input selector and assert the exact name submitted.

## Acceptance-Criteria and Plan Conformance

| Criterion | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Owner and Manager edits before publication, application isolation and parity | Variables sends scoped PUT and encoded DELETE through the existing authorized REST operations. Removal names the application and variable. | Workspace tests check literal multiline replacement, exact requests, cancellation, second application and case. TestApplicationVariablesREST compares MCP with REST after edits. | Implemented |
| Permissions and write-only inputs | Workspace keys the view by application and role. Sign-out unmounts it. Variable operations require Manager permission and return names and status only. | Caller deep link, downgrade, cancelled and submitted input, session change, rejected payload and backend response assertions | Implemented |
| Missing names and saved state | Current staged validation supplies a dated set of names. A separate read supplies current configuration. | Manager test uses repeated missing names and a differently cased configured name, then checks the unchanged revision and date. | Implemented |
| Failure, reconnect and no publication | Static feedback, one in-flight write, recovery through read hooks only. Publication guidance explains activation. | Lost reply and rejection test counts writes and refreshed reads. Successful edit tests check mutating requests. | Implemented |

No separate plans were supplied.

## Active Project Guardrails

No active design-lens entries. The page is Full Cloud only, uses the existing session and Manager authorization, and introduces no data classification, compatibility shim or saved value read.

## Open Questions and Assumptions

None.

## Verification Results

Ubuntu under WSL2. Go ran from platform. Web checks used an isolated Linux copy of the current web source with matching lockfile and installed dependencies.

- PASS — `go test ./internal/cloudbackend -run Variable -count=1`
- PASS — `go test ./internal/cloudbackend -count=1`
- FAIL — `npm run typecheck` in the first temporary copy lacked sibling test fixtures. Restored the repository layout and linked both fixture directories.
- FAIL — `npm test -- CloudApplicationWorkspace.test.tsx -t preserves.internal` reproduced the name collision before the fix.
- PASS — `npm test -- CloudApplicationWorkspace.test.tsx` passed all 38 tests after the fix.
- PASS — `npm run typecheck` with fixtures available.
- PASS — `npm test` passed 700 tests across 55 files.
- PASS — `npm run build:web` with a chunk size warning.

## Residual Risks and Optional Developer Checks

The installed browser check remains paired with Issue #6 per ticket. Tests used simulated browser requests and local backend fixtures. No deployment or commit.

## Disposition

fixes-applied
