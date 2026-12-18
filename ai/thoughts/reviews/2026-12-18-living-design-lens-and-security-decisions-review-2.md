# Living design lens and security decisions Code Review — Cycle 2

## Scope and Repository State

Reviewed main at ad6619c, aligned with origin/main, with no staged changes. Inspected the unstaged Markdown diff, four untracked security documents and supplied ticket, research and plans. Excluded review records and the unrelated 100644 to 100755 change on data-extension.md. Its link repair preserves the exposure prerequisite. The Full 5-Step Pipeline covers the historical reconciliation. No production or test-suite changes.

## Findings

No actionable findings.

## Findings Resolved in This Context

None.

## Acceptance-Criteria and Plan Conformance

| Criterion/decision | Code evidence | Test evidence | Result |
| --- | --- | --- | --- |
| Durable discovery and revision | AGENTS.md and design-lens.md route by effect, preserve decisions through cleanup and require agreement for changed intent | Checked local links and fragments excluding temporary targets. Reassessment includes new dependencies and honors agreed changes. | Implemented |
| Security rationale and limits | trust-model.md separates customer causation from diagnostics. extension-security.md requires lifecycle silence. credentials.md covers implicit authority. network-isolation.md separates startup from live drift. | Checked against product intent, K3s runbook, engineguard rules, launcher, TenantVertexPolicy and installer admission order. | Implemented |
| Six open obligations | CLOUD-OUT-1 through CLOUD-OUT-6, verification follow-up and data extension | Compared final outbound ticket and testing matrix at 82ac7d0. Private controls, public exchanges, platform and callback parity, actual receivers and identity, first invocation, maintenance and recovery retain distinct proof. | Implemented |
| All work paths | Seven commands, shared automation protocol and root instructions | Traced standalone and ticket writing, bounded triage, research through review, and both ticket-led routes. Step 4 verifies unchanged or revised intent even when review is skipped. | Implemented |
| Representative decisions | Lens index and linked owners | Independently traced styling to early exit, PostgreSQL to all four topics, IPv6 to family qualification, arbitrary code to trust redesign, firewall replacement to equivalent startup and recovery evidence, private databases to alternatives and agreement. Matches testing plan walkthroughs. | Implemented |

## Active Project Guardrails

Product intent retains vetted execution, credential limits and public versus private access. The new guidance preserves readiness authority, operator trust and isolation through controller outages without making nftables permanent. Cloud preserves obligations and the suite owns live integration evidence. No security-sensitive values or live actions entered this change.

## Open Questions and Assumptions

None.

## Verification Results

- PASS — `git ls-tree HEAD ai/security/` showed no prior owner. `test -s ai/security/network-isolation.md` now succeeds.
- PASS — `sed -n "/^import re$/,/^print(/p" ai/thoughts/plans/*-testing.md | python3` checked 16 files and six distinct ordered headings.
- PASS — `rg -l design-lens AGENTS.md ai/commands/*.md` found all eight entry points.
- PASS — `git diff --check HEAD`, `git diff --summary HEAD` and `git status --short -uall` confirmed scope and preserved mode.
- PASS — `git grep -n 2026-12-16-outbound-network-protections -- AGENTS.md ai/commands ai/thoughts/future docs` exited 1 as expected.

## Residual Risks and Optional Developer Checks

Source walkthroughs establish guidance and navigation. No application builds or installed checks were needed for these Markdown changes. All six live gates still block v1.

## Disposition

clean
