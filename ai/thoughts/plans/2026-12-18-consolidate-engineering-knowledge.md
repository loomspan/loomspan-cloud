# Engineering knowledge consolidation implementation plan

## Overview
- Ticket: `ai/thoughts/tickets/2026-12-18-consolidate-engineering-knowledge.md`
- Research: `ai/thoughts/research/2026-12-18-consolidate-engineering-knowledge.md`
- Outcome: Fresh checkouts and offline bundles lead to accurate V1 decisions, procedures and evidence limits without temporary files.

## Current State

The three docs indexes advertise future work and route through obsolete prompts. Product intent repeats listener, trust and network decisions. The verification page mixes scenarios with obligations. The local guide and Linux check omit required protection inputs. In platform/deploy/k3s/cli.go every operation except prepare reads the network profile. platform/scripts/local-installer.sh forwards arguments and pins the cluster tools. The installerPayload function in platform/internal/buildtool/installer_bundles.go packages both runbooks and the K3s README without the source guides. Phase-one fixture guidance references missing handoffs.

## Desired End State

One discovery path per task, stable security requirements and release responsibilities, accurate local and bundled ordering, and recoverable WSL2 diagnostics. Preserve product, artifact and authorization contracts. See the five criteria below.

## Scope
### In scope
- Permanent engineering guidance, its inbound references, roadmap extraction and transient residual tasks.
### Out of scope
- Runtime, tests, build or bundle changes, new documentation systems, companion/user guides, suite edits and live operations. Preserve the unrelated mode change on ai/thoughts/future/data-extension.md.

## Active Project Guardrails

Use ai/design-lens.md for selective discovery and revision. Preserve docs/product-intent.md interface deferrals, credential and diagnostic boundaries including platform/AGENTS.md journal exception. Preserve ai/security trust assumptions, client lifecycle, identity constraints and CLOUD-OUT-1 through CLOUD-OUT-6 including startup limitations. Escalate any necessary intent revision. No proof of deployed safety follows from documentation checks.

## Impact and Risk Analysis

Pruning can hide distinct exceptions, operator consent, failure evidence or pending work. An incorrect sudo environment or early label can mislead administrators. Bundle-only readers cannot follow checkout links. Compare old and new meanings, check each distribution separately and preserve specific evidence limits.

## Implementation Approach

Keep product intent in docs because AGENTS.md, the lens and security references already discover it. Keep the existing verification page and public release anchor used by platform/README.md. Keep shared procedures inside the packaged runbooks with source-only substitutions in local.md. Review related READMEs, prompts, scripts and fixture references for dependencies. Leave unique operational guidance and historical test inputs intact where independent of temporary material.

## Phase 1: Decisions and release evidence

### Changes
- [x] docs/product-intent.md — retain product promises and exceptions, link detailed rules to ai/security/{trust-model,credentials,extension-security,network-isolation}.md. Remove historical commentary while preserving actual non-goals. Keep design lens selective.
- [x] ai/security/network-isolation.md — keep all six IDs and outcomes, consolidate open release blockers, topology, proof and safety requirements at Release obligations. Preserve distinctions between actual receivers and original destinations, startup and continuous protection, invocation silence and transport denial.
- [x] docs/development/verification-follow-up.md — link the gates and retain required installed recovery, retained runs, permission/OAuth, variables, ingress and promotion outcomes and rationale. Distinguish local clients and signed fixtures from suite-owned integration scenarios, procedures and receipts. Preserve authorization stops and native/public proof requirements.
- [x] platform/deploy/k3s/phase1-acceptance/README.md — replace missing evidence and handoff references with fixture limits and durable installed checks.

### Automated verification
- [x] `rg -n "^### CLOUD-OUT-[1-6]$|public-release-verification|Release obligations" ai/security docs platform/README.md` — six distinct headings and discoverable references. Check targets per testing plan.

### Optional developer checks
- None.

## Phase 2: Local installation, recovery and discovery

### Changes
- [x] Read the entire current ai/thoughts/future/documentation-roadmap.md before removal. Extract demonstrated host findings into docs/deployment/local.md, build findings into docs/development/linux-build.md and applicable Auth/database findings into docs/runbook-supabase.md. Preserve unresolved host actions including SMTP rotation/retest and certificate expiry plus unfinished validation in ai/thoughts/future/local-validation.md. Keep machine details out of general requirements.
- [x] docs/deployment/local.md — replace repeated prompts with authoritative steps retaining target, restart, spend, project access, credential hygiene, destructive boundaries and failure stops. Include host capacity, kernel iSCSI, 9p parser diagnosis, conditional service-specific mount isolation, shared kubelet propagation before startup and read-only remount proof after reboot. Separate historical sign-in from protected installation, native and cross-node proof.
- [x] docs/development/linux-build.md — retain tooling, build, import and stale digest stops. Hand off before preflight to local.md. Specify local wrapper, context, explicit absolute --network-profile after each applicable subcommand through sudo, image digests for initialize/reconcile/recover and applicable CA key in one location.
- [x] docs/runbook-k3s.md and platform/deploy/k3s/README.md — align shared procedure and examples. Distinguish source installer from trusted matching guard bundle. Review route union, translations, candidate UIDs, independent public and private/NFS controls, probe digest, quarantine, guard verification and restart, then prepare, optional check, verify-nodes, UID recheck and printed label before scheduling. Resolve failed prerequisites, keep local callbacks blocked, preserve secret handling, maintenance and interrupted bootstrap recovery. Keep both runbooks self-contained within existing payload.
- [x] docs/{README,deployment/README,development/README}.md — replace speculative and user material with concise routes to decisions, installation, diagnostics, build and release obligations. Remove stale prompt links. After extraction delete only ai/thoughts/future/documentation-roadmap.md. Audit all permanent files including non-Markdown content and fix remaining citations.

### Automated verification
- [x] `go -C platform test ./internal/buildtool -run '^TestInstallerBundleRunbookLinks$' -count=1` — extracted paths and anchors resolve.
- [x] `git diff --check` and testing plan repository scans — clean edits and independent guidance.

### Optional developer checks
- None. No installation authorized.

## Test Strategy

Use offline payload tests, repository-wide searches and a source link check plus four evidence-based walkthroughs. Independent review compares removed and retained knowledge to the ticket and working roadmap.

## Acceptance-Criteria Traceability
| Acceptance criterion | Planned code evidence | Planned test evidence |
| --- | --- | --- |
| 1 Independence | Roadmap extraction and fixture corrections | Permanent tree audit and deletion check |
| 2 Authority | Intent, security and verification links | ID comparison and credential walkthrough |
| 3 Discovery | Task indexes, local diagnostics and runbooks | Four walkthroughs |
| 4 Correct procedures | Source substitutions and shared protection sequence | CLI comparison, link check and archive test |
| 5 Independent scrutiny | Transient review record only | Fresh reviewer checks omissions and surplus |

## Risks and Rollback/Recovery

If knowledge or links are lost, recover specific text from the pre-edit working copy or Git after verifying equivalence, correct its authoritative home and rerun checks. Avoid wholesale restores over unrelated changes.

## References
- Ticket and research above, platform/deploy/k3s/{cli,check,network_preflight}.go and platform/internal/buildtool/installer_bundles_test.go.
