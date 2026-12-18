# Design Lens

## Select by effect

Start with the effects of the task, including what another caller, dependency or recovery path could do as a result. Read only the relevant sections below. Stop here if none apply. Revisit selection as scope or evidence changes.

| Affected decision | Where to look |
| --- | --- |
| Product behavior, deployment promises, permissions, publication, recovery or diagnostics | [Product intent](../docs/product-intent.md) |
| Who supplies code, controls data or administers the platform | [Trust model](security/trust-model.md) |
| Destinations, DNS, ingress, runtime startup, node eligibility or release evidence | [Network isolation](security/network-isolation.md) |
| Extension enablement, SDK changes or when work can initiate I/O | [Extension security](security/extension-security.md) |
| Identity selection, secret use, public callbacks or local readiness | [Credentials](security/credentials.md) |

## Reconsider with evidence

Preserve current agreement by default. Investigate discrepancies between intent and implementation before deciding what to correct. Code alone cannot revise intent. When a new requirement, capability or finding changes the case, revisit even rejected options. Explain the original reason, what changed, benefits and costs of the alternatives, guarantees at stake and how proof would change. Recommend a direction and secure developer agreement before changing intent. Honor existing agreement. Routine choices preserving intent proceed directly.

## Maintain lasting knowledge

An entry belongs here only when all of the following are true:

- it is specific to this app rather than general software-engineering advice;
- it applies across multiple tickets or feature areas;
- it is expected to remain valid long enough to guide future work;
- violating it could produce a plausible but incorrect implementation; and
- the rule cannot be reliably reconstructed from the checked-out code and tests alone.

Do not add repository architecture summaries, coding conventions visible in the source, ticket-specific requirements, temporary implementation notes, or generic reminders such as testing, authorization, validation, and error handling. Put those in the relevant code, tests, ticket, plan, or command instead.

Consider document impact each time. Leave unchanged decisions alone. A new dependency or limitation may change durable knowledge even in a bug fix. Update the governing source, implementation and verification obligations together. Remove superseded guidance and leave chronology to Git.

Keep one authoritative treatment per decision. Link to it and split independently useful topics. Distinguish objectives and requirements from assumptions, constraints, mechanisms and accepted gaps where confusion matters. Retain consequential reasons, evidence, exceptions, failure behavior and conditions for reconsideration, including why tempting alternatives failed. When compression risks losing those distinctions, keep the detail.

Preserve this lens and supporting decisions including `security/` during ticket cleanup. Keep permanent guidance independent of pipeline artifacts. Give cross-file or cross-repository requirements stable identifiers and preserve their meaning and references through moves.
