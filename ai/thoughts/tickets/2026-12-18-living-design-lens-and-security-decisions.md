# Establish a living design lens and preserve Cloud security decisions

## Outcome

A model starting with a fresh checkout can identify the decisions relevant to
a change, understand why they hold, detect a conflict and propose a better
design without repeating settled research or silently weakening a guarantee.
This knowledge must survive deletion of this ticket and its pipeline artifacts.

The primary reader is a capable model working with limited context. Optimize
for correct future decisions. Preserve the reasoning that a plausible reading
of the current implementation alone would miss.

## Requirements

### Make decisions durable and revisable

- Activate [the design lens](../../design-lens.md). Retain its criteria for
  consequential, non-obvious, cross-cutting knowledge. Remove placeholder
  status and distinguish actual decisions from illustrative examples.
  Keep universal guidance and a conditional reading index in the lens.
  Select supporting material by the effects of the task, including indirect
  effects across domains. Reassess relevance as the scope becomes clearer.
- Maintain permanent Markdown under `ai/security/`, initially
  `trust-model.md`, `network-isolation.md`, `extension-security.md` and
  `credentials.md`. Explicitly preserve the lens and supporting decisions
  during routine ticket cleanup. Link to [product intent](../../../docs/product-intent.md)
  for decisions it already owns. Keep one authoritative treatment of each
  decision. Use stable identifiers for requirements referenced across files
  or repositories. Preserve their meaning when reorganizing content.
- These are living documents. A decision describes current agreement. Its
  existence alone neither settles a new question nor justifies reopening an
  old one. Distinguish objectives, product requirements, trust assumptions,
  architectural constraints, replaceable mechanisms and accepted limitations
  whenever conflating them could lead to a wrong decision.
- Preserve current intent by default. Actively surface better ideas when new
  requirements, evidence or capabilities warrant reconsideration, including
  previously rejected alternatives. Explain the original reason, what changed,
  the options, benefits, tradeoffs, affected guarantees and verification
  consequences. Recommend a direction. Obtain developer agreement before
  changing established intent. Honor an agreement already given. Routine
  implementation choices that preserve intent need no new approval.
- Carry agreed changes through the governing documents, implementation and
  verification obligations together. Revise or remove superseded guidance.
  Keep still-relevant rationale and conditions for reassessment. Git history
  can retain the chronology. A code discrepancy alone does not redefine intent.

### Manage context through relevance

- Favor information density. **No token, length, section or decision-count
  budgets, even advisory ones.** No mandatory decision template. Split topics
  when they become independently useful. A task should load only the relevant
  documents or sections, even as the total body of knowledge grows.
- Preserve material reasons, exceptions, failure behavior, assumptions,
  tradeoffs and limitations. Keep a rejected alternative when omitting its
  rationale could cause an avoidable regression or repeat investigation.
  When unsure whether compression would lose consequential information,
  retain it. A longer explanation is justified when it changes future judgment.
- Remove duplication, generic advice, incidental experiment counts, transcripts,
  implementation inventories and details reliably recoverable from code and
  tests. Avoid customer-facing exposition, status dashboards and historical
  appendices. Keep necessary evidence summaries even when the mechanism changes.

### Preserve the first security decisions

Recover and reconcile the following settled intent with the historical
evidence in Context. These points guide coverage. They need not become a
second copy of the old ticket or a fixed document structure.

- **Trust and authority.** Full Cloud runs only explicitly enabled, vetted
  extensions. Customers configure them and cannot supply executable extension
  code. Treat skills, configuration, variables, caller inputs, model choices
  and external responses as untrusted data. Control over a destination grants
  no platform authority. Customer-deployed code would require reassessing
  the trust model. Preserve the distinction between a diagnostic packet
  during startup and work a customer can cause through vetted code.
- **Connectivity.** Provide ordinary public Internet access across protocols,
  including native databases, without provider allowlists. Block application
  access to private infrastructure, including self, nodes, cluster workloads,
  Services, management, metadata, private routes and direct NFS. Preserve
  authorized inbound traffic, replies, mounted storage and narrowly scoped
  operator-controlled DNS. Cover actual connections after redirects, DNS
  changes and translation. Account for operator knowledge of routes and aliases.
  V1 supports IPv4-only clusters and prevents IPv6 bypass.
- **Public and local paths.** Public Loomspan and Supabase endpoints, including
  the installation's own, retain ordinary external authorization. Locally
  translated public ingress must preserve that boundary. No blanket node or
  HTTPS exception. Preserve authenticated engine readiness on `127.0.0.1:8443`
  independently of management availability. Extensions can attempt transport.
  Local origin grants no authority. Preserve mutual TLS, Console authorization
  and the readiness identity's local snapshot scope.
- **Lifecycle.** Establish protection before engine execution. Preserve it
  through replacement, restart, rescheduling, recovery and policy-controller
  outages. Research observed customer-directed private connections despite
  policy presence. Readiness and startup delays cannot prove enforcement.
  Explain why central protection is needed across clients, why an exit IP
  alone misses local paths, and why the present mechanism remains replaceable.
  Retain the trusted administrator and host assumptions, including the V1
  limits on live rule loss, continuous drift detection and automatic repair.
- **Extensions and credentials.** Require zero customer-directed connections
  during construction, validation, publication and restoration. Defer them
  until explicit invocation. Review SDK defaults, pools, startup hooks,
  ambient identities and credential selection before enablement. Applications
  may supply their own credentials. Never expose or exercise platform keys,
  certificates or credentials on their behalf. Preserve tenant Vertex rules.
- **Operations.** Every installation requires protection. Fail closed when
  it cannot be established and preserve working deployments on failed
  preflight. Temporary connectivity loss is acceptable. No restricted fallback
  or development bypass. Local installations can use local-only hostnames.
  Require independent outbound connectivity in preflight and qualify public
  callbacks on a suitable deployment. One backend and one engine can run
  on single-node or multi-node infrastructure.

### Integrate with existing work

- Connect `AGENTS.md` and the applicable commands in `ai/commands/` to the
  lens. Cover standalone work and full, fast-track and direct profiles,
  including paths that skip planning or review. Reuse existing guardrail
  handoffs. Add no pipeline stage, blanket approval gate or full-document
  loading requirement.
- Ticket creation should recognize applicable decisions, conflicts and
  expected documentation impact without becoming a research phase. Research
  should distinguish observed behavior from intent. Planning should identify
  affected guarantees and documents. Test planning should carry verification
  obligations forward. Implementation should maintain the relevant decisions.
  Review should check consistency, omissions and unintended changes.
- Consider documentation impact on each applicable change. Edit only when
  durable knowledge changes. A bug fix, additional test or mechanism swap
  preserving all decisions ordinarily needs no documentation churn. A newly
  discovered dependency or limitation can require an update even without a
  feature change.
- Cloud owns requirements, rationale and what must be demonstrated.
  `loomspan-cloud-test-suite` owns executable integration scenarios, procedures
  and run evidence. Preserve a durable way to reference requirements from
  that suite. Keep implementation, required behavior and verified results
  distinct. Repair Cloud references to deleted outbound artifacts, including
  [verification follow-up](../../../docs/development/verification-follow-up.md).
  Preserve the six verification obligations without relying on a deleted
  plan, duplicating the test suite or interpreting offline passes as live proof.

## Acceptance criteria

- [ ] A fresh context can find the applicable security decisions from the
  lens, explain their rationale and limits, and follow stable references
  without chat, a sibling checkout or temporary pipeline artifacts. The
  documents follow the living-decision and selective-reading rules above.
- [ ] The four initial documents cover the settled boundaries above. A
  reviewer can distinguish required properties, trusted conditions, current
  mechanisms, accepted gaps and reasons to reconsider decisions.
- [ ] Cloud retains the obligations for private isolation, public connectivity,
  platform behavior, consistent input and credential enforcement, fail-closed
  startup and operability. References resolve after routine artifact cleanup.
  No release gate is closed by this documentation work.
- [ ] Existing commands and standalone instructions carry relevant decisions
  through each applicable stage, including ticket-led execution. A change
  preserving intent requires no gratuitous document edit. An agreed change
  updates current guidance and verification obligations without stale rules.
- [ ] Demonstrate the following outcomes with representative task walkthroughs
  in pipeline evidence. These examples authorize no product changes.

  | Proposed task | Expected response |
  | --- | --- |
  | Cosmetic Console styling | Skip detailed security documents. |
  | New PostgreSQL extension | Find network, extension, trust and credential obligations. Reuse existing decisions when sufficient. |
  | Add IPv6 | Identify the V1 limitation and needed reassessment and qualification. |
  | Customer-deployed extensions | Recognize the changed trust assumptions and need for a new security design. |
  | Replace nftables | Evaluate equivalent guarantees and failure behavior without assuming a permanent technology mandate. |
  | Private customer databases | Explain the conflict, investigate safe alternatives and seek agreement before changing the boundary. Neither dismiss the feature nor silently permit access. |

## Context

Commit `82ac7d0653a075da917c0b927920171abf8e7ce5` retains the outbound work
before cleanup in `ad6619c`. Under `ai/thoughts/`, use the stem
`2026-12-16-outbound-network-protections` in `tickets/`, `research/`,
`plans/` (including `-testing`) and `reviews/` (cycles 1–3). Consult history
for the final ticket, consequential findings and review corrections. Earlier
experiments and open questions do not override later decisions. The old
implementation passed local checks while all six live gates remained open.
Use current evidence for subsequent changes. Do not restore the old working
directories or require future readers to reconstruct policy from history.

This ticket covers knowledge and workflow only. No production changes, new
security controls, live qualification, test-suite edits or comprehensive
backfill of unrelated domains. Preserve existing pipeline safeguards and
product requirements. Escalate concrete unresolved conflicts rather than
turning this work into an architectural redesign.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Material discovery is needed to reconcile historical evidence
  and current intent. Changes affect how future security-sensitive work is
  scoped, verified and reviewed across execution profiles.
- **Reassessment triggers:** A conflict between agreed intent and later
  authoritative decisions, or a need to change product behavior to resolve it.

## Execution notes

The developer confirmed the Full 5-Step Pipeline at Step 0. The existing
change to `ai/thoughts/future/data-extension.md` is outside this ticket.
