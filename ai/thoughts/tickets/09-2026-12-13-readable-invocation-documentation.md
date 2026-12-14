# Help users understand and call published skills from the Documentation tab

## Outcome

Someone with Caller access can discover what an application offers, understand a skill's inputs and access requirements, and prepare a request without reading raw JSON. Developers can still inspect and reuse the exact OpenAPI document for the serving publication.

## Requirements

- Give the Full Cloud Documentation page three views. Open **Skills** by default. Keep the selected application namespace, publication version when available, and refresh action easy to find.
- **Skills** lists all documented skills with their published names, descriptions and access policies. Distinguish skill roles from application permissions. An unrestricted skill still requires an authorized application caller. Do not infer the viewer's effective access.
- Present declared input fields with names, types, descriptions and required or optional status. Preserve nesting, array item types and requiredness at each level. Show declared output information when available. Distinguish an open object with no declared fields from a skill that takes no input.
- Show a copyable JSON request when the document supports a valid example. Use the published skill name and an input that satisfies its schema. For an unconstrained object, an empty object is sufficient. If a reliable example cannot be derived, omit it and explain how to inspect the schema. Never invent descriptions, role grants, credentials or outputs.
- **API Reference** explains the documented HTTP method and endpoint, authentication choices, when caller identity and roles are required, JSON and multipart requests, file constraints, success responses and errors. Keep technical details consistent with the selected publication.
- **Raw OpenAPI** lets users inspect, copy and download the original document without losing fields or rewriting the source. Keep unfamiliar schema constructs accessible here even when the readable view cannot summarize them.
- Use the existing authorized document for the serving generation as the only source. Preserve loading, refresh, retry and access-loss behavior. Distinguish an unpublished application from a publication with no callable skills. Never show a previous application's documentation after switching applications.
- Treat application-authored text as data. Preserve its content without executing markup or fetching external references. Keep all three views keyboard accessible and readable on narrow screens.

## Acceptance criteria

- [x] A Caller, Manager or Owner can open Documentation and immediately identify the selected application, available skills, publication version when supplied and declared access requirements. No management permission is needed.
- [x] A multi-skill document shows the correct fields, nested objects, arrays, required flags and available outputs for each skill. Unsupported or incomplete schemas remain inspectable without misleading claims or a page failure.
- [x] A skill named `sample` accepting an unconstrained object can show `{"skill":"sample","input":{}}`. Copied examples are valid JSON consistent with the documented request. No fabricated sample appears for an unsupported schema.
- [x] The API reference explains both authentication choices, caller assertions, file uploads, limits and response handling. Viewing or copying documentation never invokes a skill.
- [x] Copying and downloading the raw document preserves the original response text, including unfamiliar extensions. Markup in descriptions displays as text.
- [x] Switching applications or refreshing after publication updates all three views. Unpublished, no callable skills, unavailable and denied states are distinguishable without exposing stale content.
- [x] Keyboard users can reach every view and action. Long names, schemas and examples stay usable at phone and desktop widths without horizontal page overflow.

## Context

Issue #9 follows the active navigation and application creation changes in Issues #7 and #8. Keep the existing Documentation route and active menu treatment. This is a bounded browser presentation change for Loomspan-generated OpenAPI. Keep REST, MCP, authorization and publication behavior unchanged. Avoid a general-purpose renderer, Swagger UI, a separate documentation store or a browser invocation playground. See [product intent](../../../docs/product-intent.md).

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** The views and data source are settled. Independent review should check schema fidelity, access descriptions, safe rendering and fallback behavior.
- **Reassessment triggers:** Reassess if the existing document cannot support the required views without changing the published contract, authorization boundaries or publication lifecycle.

## Pipeline notes

- Work on main and use the Ubuntu Linux build workflow. Batch Issues #7–9 into one update through the existing K3s reconciliation process. Preserve the installation, database, credentials and volumes. Verify the installed UI against an existing published application such as `u1-issue-6-roundtrip` without invoking or republishing it. Leave changes uncommitted unless explicitly requested.

## Execution notes

The developer approved the Fast-Track 2-Step Pipeline — Implementation & Review. At triage, Issues #7 and #8 were already in main at 0a73e5c. The untracked Issue #9 ticket was the only working tree change.

- The browser uses the existing document and its original response text. The Skills view shows all policy conditions and the roles that satisfy each one. Examples target signed-in users. Unsupported constraints, undeclared required fields and nesting beyond 16 levels suppress the example and point to Raw OpenAPI. The browser does not resolve references.
- Built from a temporary Ubuntu copy of main at 0a73e5c with the changed web files overlaid. The separate older Ubuntu checkout and Windows dependencies remain intact. The browser fixture used the local Chromium libraries from the earlier Issue #6 rehearsal.
- Reconciled Issues #7–9 together on the existing Ubuntu K3s node `loomspan-wsl` in context `default`. Both workloads were Ready with zero restarts on `loomspan.local/backend@sha256:c1395270bf6a4e0ec890816f1725c7fdedc84445866f4044abfb84b7738f5f3e` and `loomspan.local/execution-engine@sha256:9b15adae01cb5c8a2315c97f1b67718cd50eadaa012b6d4d2e802e5c36996589`. The original data and history claims stayed bound to the same healthy encrypted volumes. No initialization or database or credential replacement.
- Chrome showed active Documentation, Skills by default, the open-object `sample` request, API Reference and original document before and after refreshing Raw OpenAPI. Version `Q2Z7FUBGEYR5IGS6ZBLGY2D3E6` remained unchanged on `u1-issue-6-roundtrip`. Opened and canceled the Applications creation form. No application was created, invoked or republished. Copy and download fidelity were exercised with isolated browser fixtures.
