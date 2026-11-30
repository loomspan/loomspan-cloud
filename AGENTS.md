# Go backend work

Use the [Go backend roadmap](ai/thoughts/future/go-backend-roadmap.md), its linked contracts, and the current ticket to establish intended behavior.

Apply the [Full Cloud interface contract](ai/thoughts/future/roadmap.md#internal-apis-and-external-interfaces) when planning or reviewing application features. A REST route, MCP tool, browser workflow, or fixture in a ticket describes one delivery or verification path. Carry the capability across all three interfaces and cite the governing contract for any lasting restriction.

Surface consequential product decisions that the contract leaves open.

Before raising a question during planning, ticketing, or review, check the relevant contracts in `ai/thoughts/future/`, including their stated prerequisites. When those rules determine the outcome, cite the governing passage in the ticket and carry the behavior forward. For example, [Restart republishes the current ZIP and version](ai/thoughts/future/go-backend-roadmap.md#restarting-an-application), so an application needs a first publication before it can restart.

Resolve unspecified API details in the ticket using existing conventions. Tickets and phases may introduce breaking changes during implementation. Ask for a product decision when multiple interpretations of the contracts would produce materially different user outcomes. Revisit settled behavior only when a changed requirement or conflicting contract gives a concrete reason.
