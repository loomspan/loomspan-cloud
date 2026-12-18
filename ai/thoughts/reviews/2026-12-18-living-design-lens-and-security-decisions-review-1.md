# Living design lens and security decisions Code Review — Cycle 1

## Scope and Repository State

Reviewed main at ad6619c, matching origin/main, with no staged changes. Inspected all unstaged Markdown and untracked decision files, ticket, research and plans. The link repair in data-extension.md shares a file with an unrelated executable mode change preserved throughout. No runtime, configuration, stored data, dependency or external service changes.

## Findings

### [P2] Preserve both sources of private isolation evidence

- Location: `ai/security/network-isolation.md:29`
- Scenario: A suite using CLOUD-OUT-1 could rely on a reachable control and no logged request without observing packets. A connection rejected before request logging could be mistaken for blocked transport.
- Impact: The gate allowed less proof than the release qualification it replaces.
- Evidence: `82ac7d0:ai/thoughts/plans/2026-12-16-outbound-network-protections-testing.md:75` requires receiver and packet evidence. The new text allowed either. The follow-up page did not restore that requirement.
- Fix: Require both forms of evidence under the existing ID.

## Findings Resolved in This Context

Corrected CLOUD-OUT-1 and checked the resulting requirement against the historical matrix. No remaining actionable findings after re-review.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Fresh discovery and revision | AGENTS.md and lens selection, revision and maintenance sections | Navigation check excludes temporary sources and verifies headings. Existing agreement permits routine work. | implemented |
| Four boundaries | Security topics link trust, client lifecycle, identity and isolation | Compared product intent, K3s runbook, guard rules and historical ticket. Checked loopback exception, translation, controller outage and startup-only fingerprint. | implemented |
| Six open gates | Network release obligations, follow-up and data proposal | Compared historical v1 criteria and testing matrix with IDs 1–6. Verified private proof correction, public protocols, platform parity, client canaries, first invocation and recovery evidence. | implemented |
| All workflows | Seven command entries and shared handoff protocol | Traced read-only triage through research, guardrail planning, implementation and independent review. Ticket-led Step 4 handles maintenance and verification even without Step 5. | implemented |
| Six walkthroughs | Lens index and topic links | Reproduced the testing plan judgments. Styling stops at the index. PostgreSQL reaches all four topics. IPv6 requires qualification, customer code requires new trust design, nftables replacement requires equivalent coverage, and private databases require alternatives and agreement. | implemented |

## Active Project Guardrails

Preserved product intent and protected permanent sources from cleanup. The documents distinguish deployment obligations from replaceable mechanisms and live evidence. The confirmed Full 5-Step Pipeline remains appropriate. No credential values or live operations entered the change.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `test -s ai/security/network-isolation.md`
- FAIL before correction, PASS afterward — `grep -n "receiver and packet" ai/security/network-isolation.md`
- PASS — `sed -n "/^import re/,/^print(/p" ai/thoughts/plans/*-testing.md | python3 -` checked 16 files and six stable IDs.
- PASS — `rg -l design-lens AGENTS.md ai/commands/*.md` returned eight paths.
- PASS — `git diff --check HEAD`, `git diff --summary HEAD`, `git status --short -uall` showed the expected scope.
- PASS — `git grep -n 2026-12-16-outbound-network-protections -- AGENTS.md ai/commands ai/thoughts/future docs` returned expected exit 1 with no stale references.

## Residual Risks and Optional Developer Checks

All six live gates remain open. This documentation review establishes no installed behavior. No optional checks.

## Disposition

`fixes-applied`
