# Living design lens and Cloud security decisions Implementation Plan

## Overview
- Ticket: `ai/thoughts/tickets/2026-12-18-living-design-lens-and-security-decisions.md`
- Research: `ai/thoughts/research/2026-12-18-living-design-lens-and-security-decisions.md`
- Outcome: Make current decisions discoverable by effect and keep their rationale and release obligations usable after ticket cleanup.

## Current State

Before activation and relocation to `ai/design-lens.md`, the lens was a placeholder. `docs/product-intent.md` owns deployment and identity promises. The K3s runbook covers operator duties. Verification follow-up and the PostgreSQL proposal still depend on deleted outbound work. Steps 2–5 reference the lens but earlier entry points miss it and Step 3 assumes a plan located the right obligations.

## Desired End State

A fresh reader can follow the lens to just the relevant sections, separate required outcomes from mechanisms and evidence, and carry decisions through any supported route. All six release obligations remain open. Walkthroughs below test that preserving intent stays inexpensive and genuine conflicts get considered.

## Scope
### In scope
Permanent Markdown, command guidance, two stale references and temporary walkthrough evidence.
### Out of scope
Runtime or policy changes, suite edits, qualification, historical restoration, unrelated backfill and pipeline routing changes.

## Active Project Guardrails

None recorded in the starting lens. Preserve product intent and the settled boundaries in the ticket.

## Impact and Risk Analysis

A mistaken reading of current firewall behavior could freeze a technology choice or overstate isolation. A generic security checklist could miss credential exercise through a legitimate public request. A temporary handoff could disappear on cleanup. Keep authority, transport and lifecycle reasoning connected, with a permanent evidence contract independent of test execution.

## Implementation Approach

Keep product intent authoritative for existing promises. Use topic documents for reasons, limits and exceptions, and group proof obligations under stable headings CLOUD-OUT-1 through CLOUD-OUT-6 in network isolation, in historical order. Link to the other owners for details. This keeps follow-up focused on outstanding work and provides a single location for suite references. Preserve ID semantics and navigability when moving content.

## Phase 1: Recover durable decisions

### Changes
- [x] `ai/design-lens.md` — keep admission criteria, remove inactive status and template, route by direct and indirect effects, revisit selection as evidence changes. Protect lens and security files during cleanup. Explain when to split, retain reasons and revisit alternatives without budgets. Compare original reason, changed evidence, benefits, costs, guarantees and verification, recommend and secure agreement for changed intent. Honor existing agreements, reconcile code discrepancies and remove stale rules together with updates.
- [x] `ai/security/trust-model.md` — link product boundaries, distinguish vetted execution, customer direction through untrusted data including responses, diagnostics versus customer-caused work, operator trust and the redesign required for arbitrary code.
- [x] `ai/security/network-isolation.md` — explain public protocol freedom, private exclusions, permitted replies, mounts and DNS, actual receivers after translation, route inventory, public authorization including own services, narrow shared ingress, IPv4 limits and loopback readiness. Recover controller outage evidence and reasons delays, client checks and exit IP alone fail. Separate replaceable startup enforcement from trusted live state. Cover all installation and recovery paths, independent preflight, local names and failed checks preserving service. Extract proof outcomes from historical final ticket v1 acceptance criteria and testing plan, including platform, topology and lifecycle distinctions.
- [x] `ai/security/extension-security.md` — require pre-invocation silence through restoration, assess hooks, factories, pools and defaults for each enabled client, cross-link trust, network and credential requirements.
- [x] `ai/security/credentials.md` — separate application credentials from ambient authority, use and disclosure, resolved Vertex settings, local mTLS, Console checks and snapshot-only identity.
- [x] `docs/development/verification-follow-up.md` — replace Extension security before v1 duplication with durable references, open status, suite ownership and limits of existing evidence.
- [x] `ai/thoughts/future/data-extension.md` — repair outbound link while preserving exposure condition and unrelated executable mode (100755).

### Automated verification
- [x] `test -s ai/security/network-isolation.md` and run the testing plan's cleanup check for six unique, reachable obligations and valid links.

### Optional developer checks
None.

## Phase 2: Integrate each entry path

### Changes
- [x] `AGENTS.md` — route standalone work through lens selection and maintenance.
- [x] `ai/commands/write_ticket.md` and `ai/commands/0_run_pipeline.md` — recognize relevant decisions, conflicts and document impact within existing ticket and read-only triage limits.
- [x] `ai/commands/1_research_codebase.md` — distinguish observed evidence from governing intent and flag discrepancies without proposing solutions.
- [x] `ai/commands/2_create_plan.md` and `ai/commands/3_testing_plan.md` — use guardrail handoff for affected guarantees, owners, documentation impact and proof obligations. Reassess against actual scope.
- [x] `ai/commands/4_implement_plan.md` — include ticket-led routes in assessment and maintenance of agreed decisions and verification. Leave unchanged knowledge alone. Complete this even without review.
- [x] `ai/commands/5_code_review.md` — verify actual diff against current decisions, omissions, drift, unauthorized changes and proof coverage.
- [x] `ai/commands/shared/automation-protocol.md` — distinguish temporary handoffs from lasting decisions in Artifacts Carry Context without altering escalation or review mechanics.
- [x] Record observed walkthroughs in the companion testing plan during implementation. Keep examples out of permanent guidance.

### Automated verification
- [x] `rg -l design-lens AGENTS.md ai/commands/*.md` — root and all seven command entries.
- [x] `git diff --check HEAD` and rerun cleanup check including workflow links.

### Optional developer checks
None.

## Test Strategy

Use local link, heading and scope checks plus source-based walkthroughs from the permanent entry points. Compare evidence with final historical corrections and current product intent.

## Acceptance-Criteria Traceability
| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| Fresh discovery and revision | Lens, root guidance | Cleanup check and route walkthroughs |
| Four decision domains | Security files | Boundary comparison |
| Six open obligations | Stable headings and repaired links | Cleanup and historical comparison |
| Workflow parity | Root and command changes | Entry scan and profile trace |
| Six tasks | Conditional index and linked reasoning | Recorded walkthrough results |

## Risks and Rollback/Recovery

Repair broken references at their owners. If a change must be withdrawn, restore only affected ticket hunks and matching links together, preserving existing file mode and unrelated edits. No deployed state changes.

## References

See Overview, `docs/runbook-k3s.md`, and the outbound ticket, testing plan and reviews at `82ac7d0` identified in research.
