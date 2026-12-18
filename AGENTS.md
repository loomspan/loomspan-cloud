# Working on Loomspan Cloud

For standalone and pipeline work, use the [design lens](ai/design-lens.md) to select decisions by effect. Reassess as dependencies emerge and apply its revision guidance when lasting knowledge changes.

Use the current task, implementation, and relevant tests to establish behavior. Read [product intent](docs/product-intent.md) for consequential decisions that should not be inferred from implementation details alone.

Full Cloud application capabilities belong across REST, MCP, and the browser through the same authorized operation. Apply the documented release deferrals and credential boundaries; an example using one interface does not restrict the others.

Resolve routine implementation details using existing code conventions. Ask for a product decision when a requirement conflicts with preserved intent or when plausible interpretations would produce materially different user outcomes. Do not reopen settled decisions without a concrete reason.

Keep documentation focused on tasks and lasting intent. Do not recreate route, DTO, or internal-call specifications that duplicate code and tests. Update relevant task guidance when behavior changes.
