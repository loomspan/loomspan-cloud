# Consolidate and prune Loomspan Cloud engineering knowledge for AI-assisted development

## Outcome

A development agent starting from a fresh checkout can find the decisions,
constraints and procedures needed to change, build, deploy and verify Cloud V1
without reading unrelated material, recovering a conversation or relying on
temporary work. Preserve the knowledge whose loss would cause plausible
engineering mistakes or expensive rediscovery.

## Requirements

### Give each subject one authoritative home

- Review permanent guidance across `ai/`, `docs/` and related repository
  instructions and operational references. Determine what to retain,
  consolidate, relocate, correct or remove based on independent engineering
  value. Let the evidence determine the file structure. Avoid cosmetic moves.
- Keep the [design lens](../../design-lens.md) focused on engineering decisions
  and selective discovery. Use `docs/` for concise engineering reference and
  demonstrated procedures. Make its entry point route a developer by task.
  Link to authoritative guidance rather than repeating it. Keep a local
  warning only when its absence at the point of action invites a concrete error.
- Reconcile [product intent](../../../docs/product-intent.md) with
  [security decisions](../../security/). Preserve substantive differences,
  especially the reasons, constraints and exceptions behind a rule. Decide
  whether moving product intent under `ai/` improves ownership and discovery.
  A move is optional. Preserve references, stable requirement IDs and meaning.
- Apply the repository inclusion threshold. Exclude marginal material by
  default, including historical progress, speculative documentation plans,
  generic technology explanations and prose restating inspectable code or
  tests. Keep non-obvious prerequisites, sequencing, failure modes, accepted
  limitations, operational safeguards and applicable experimental findings.
  Preserve consequential detail when in doubt. No size or reduction targets.

### Make permanent knowledge independent of temporary work

- Audit the repository for permanent references to individual artifacts in
  `ai/thoughts/`, including links, prose, prompts, comments, fixtures and
  tests. Extract the lasting knowledge and remove the dependency. Workflow
  commands can describe how to locate and create temporary artifacts.
  Transient artifacts may refer to each other and to permanent sources.
- Retire [the documentation roadmap](../future/documentation-roadmap.md).
  Read the current working copy before removal. Extract useful knowledge
  such as the conditions behind WSL2 mount propagation and Longhorn recovery
  failures. Distinguish demonstrated remedies from machine-specific observations.
  Preserve genuine outstanding work in transient tracking when still needed.
  Delete the roadmap after extraction. Leave unrelated active work intact.
- Reconcile [verification follow-up](../../../docs/development/verification-follow-up.md)
  with the permanent release obligations. Cloud owns required outcomes and
  rationale. `loomspan-cloud-test-suite` owns integration scenarios, procedures
  and run evidence. Preserve remaining release obligations and their discovery
  without copying the suite or converting temporary progress into policy.

### Correct the engineering workflows

- Align the local setup guide, Linux build instructions, embedded prompts and
  runbooks with current supported behavior. Use one authoritative procedure
  for shared steps and isolate environment-specific differences. Remove
  redundant prompts after retaining any unique authority checks, secret
  handling, side effects, stop conditions or recovery constraints.
- Resolve the known mismatch between the [local installation guide](../../../docs/deployment/local.md),
  [Linux preflight](../../../docs/development/linux-build.md) and
  [mandatory protection](../../../docs/runbook-k3s.md#mandatory-engine-network-protection).
  Account for node preparation, a reviewed network profile available to the
  actual installer process including through `sudo`, candidate verification
  and eligibility before scheduling. Preserve protection on local installations
  without requiring public callbacks to a local-only hostname.
- Reconcile conflicting WSL2 claims. An earlier sign-in page demonstration
  predates mandatory network protection. Distinguish prerequisites, current
  implementation, observed results and outstanding proof. Never infer current
  release qualification from old rehearsals, installer preflight or offline tests.
- Preserve both packaged runbooks and working references for source and bundle
  users. Check dependencies before pruning or relocating files. Keep the
  existing bundle paths unless a supported documentation-only change can
  preserve that contract.

## Acceptance criteria

- [ ] With `ai/thoughts/` treated as absent, permanent guidance and references
  remain usable. A repository-wide check finds no permanent citations of or
  dependencies on individual transient artifacts. Verify without deleting
  unrelated work. The roadmap is removed and its consequential knowledge survives.
- [ ] A fresh reader can locate the governing product and security decisions,
  including `CLOUD-OUT-1` through `CLOUD-OUT-6`, and distinguish Cloud's
  requirements from test-suite evidence. No duplicate source of authority,
  lost exception or unapproved change to intent results from consolidation.
- [ ] Walk through a development task involving extension credentials, a fresh
  local source installation, a bundled installation and diagnosis of an RWX
  remount failure. Each path reaches the necessary guidance without historical
  artifacts, conflicting instructions or assumptions of prior validation.
- [ ] Local examples and surviving prompts agree with installer inputs and
  workflow ordering. Links, section anchors and packaged runbook references
  resolve in their intended contexts. Identify any unverified live behavior.
- [ ] Independent review checks both for low-value material retained and for
  consequential knowledge lost. Record evidence in the pipeline artifacts,
  without adding a permanent cleanup report.

## Context

This work supports engineering through V1. Defer customer documentation,
adoption material, companion onboarding, user guides, public security summaries
and extension-specific usage guides. These may ultimately belong elsewhere.
Keep existing high-value engineering instructions even when a human can use
them directly.

No production behavior changes, new documentation framework, mandatory
templates, expanded design-lens purpose or edits to the test-suite repository.
Do not reopen settled decisions without new evidence. Surface material
conflicts for agreement before changing intent. This ticket authorizes
documentation work only and grants no permission for live operations.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Ownership and dependencies require discovery across engineering
  decisions, temporary evidence, deployment workflows and packaged references.
  Independent review must catch both omissions and unnecessary duplication.
- **Reassessment triggers:** A discrepancy requiring a product decision,
  production change or change to the installer distribution contract.
