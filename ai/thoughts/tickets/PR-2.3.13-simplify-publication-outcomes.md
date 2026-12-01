# PR 2.3.13 — Confirm Restart on Java acknowledgement and simplify publication outcomes

## Outcome

A Manager who restarts an application receives success as soon as Java acknowledges the restart and Go commits the receipt. The same publication version continues to identify the pack. Go decides the outcome once, and one durable marker is enough to explain an unfinished attempt after a crash.

## Requirements

1. **Keep one durable dispatch marker.** Commit `dispatch_possible` on the accepted Publish or Restart receipt immediately before the outbound engine Publish call. Retire publication-specific durable pod, JVM, container, container-observation time and pre-Restart generation evidence, together with historical exit bookkeeping used solely to reconcile old attempts. Retain live engine identity and eligibility checks and the evidence required by catalog, automatic restore and deletion contracts.
2. **Let execution decide the final outcome.** Keep the engine client and its wire dispositions as they are. Execution handles pre-dispatch failures and interprets an engine result exactly once. It passes a single final Cloud outcome to persistence, which records the receipt and applicable current-publication update. Known-unsent and rejected requests keep their failure diagnostics. An ambiguous exchange remains terminal `outcome_unknown`.
3. **Accept Java’s authenticated 204 for Restart.** Restart still requires Manager access and a first confirmed publication. Republish the current ZIP with the same version and current saved variables and settings. Remove the Restart-specific pre-dispatch generation capture, post-acknowledgement generation check and confirmation timer. Record the acknowledgement as success before returning it. Serving status continues to reflect live observations independently.

## Acceptance criteria

- [x] For an interrupted pending receipt, startup records failure with “Interrupted before dispatch” if the marker is absent and terminal `outcome_unknown` if it is present. This includes a crash after the marker commits but before sending any bytes. Later observations do not revise the receipt or trigger replay.
- [x] The marker alone supplies durable dispatch evidence. Production code and acceptance fixtures no longer store or require publication-specific historical engine identities or generation observations. Ordinary dispatch eligibility, catalog identity, restore of the last confirmed publication and deletion safeguards retain their governing contracts.
- [x] A known-unsent call, a definitive rejection, an ambiguous exchange and an authenticated acknowledgement each produce one final outcome at execution. Persistence records that outcome without interpreting a second engine result. A successful new Publish commits its receipt and current publication together.
- [x] An eligible same-version Restart succeeds on authenticated 204 even if Console disconnects immediately after the acknowledgement or has yet to observe the replacement generation. The success receipt carries the existing target version and confirmation time. No Restart-specific generation probe or polling delay is required. A lost engine reply still returns terminal unknown.
- [x] REST, MCP and existing browser status reads agree on the durable outcome. A confirmed Restart can appear alongside temporarily unavailable serving status. The shared per-application slot, busy response, staging and validation behavior from PR 2.3.12 still apply.

## Context

Follows [PR 2.3.12](PR-2.3.12-simplify-publication-attempts.md) and supersedes its acknowledged-Restart generation check. The [publication attempt contract](../future/go-backend-roadmap.md#publication-attempts), [Restart contract](../future/go-backend-roadmap.md#restarting-an-application) and [engine integration contract](../future/execution-engine-api.md#integration-contracts) govern the lifecycle. The [Full Cloud interface contract](../future/roadmap.md#internal-apis-and-external-interfaces) applies to the shared operation. Browser management controls retain their administration UI milestone.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** The change revises durable crash evidence and the user-visible success condition for Restart across interfaces.
- **Reassessment triggers:** None.
