# Loomspan Cloud V1 prototype brief

A user can set up an application, invoke its first skill through REST or their AI companion over MCP, and explain the result. The companion acts with the user's permissions throughout.

## Manage an application and its users

A user signs in with a one-time email code and can create an application. The application maps to a Framework namespace. Its sole owner can grant Manager or Caller access and assign separate skill roles by email before a user first signs in. Once the user verifies that address with the code, they gain the assigned access to that application. [Go application permissions](go-backend-roadmap.md#application-permissions)

Users can work with their AI companion through MCP using the same Cloud identity and application permissions as in the web UI. The companion receives its own tokens and can reconnect across sessions with the user’s current permissions. It refreshes silently while the installation’s Supabase session policy permits renewal and returns to the browser connection flow when reauthentication is required. [Companion sign-in](go-backend-roadmap.md#companion-sign-in)

## Prepare and publish skills

With Manager access, a user or their companion can configure a shared executor once for the application. Every skill in the application that uses that executor can reuse those settings.

Users with Manager access can change trace persistence, view the Cloud-managed session limits, and see which settings are active or pending. Saved changes to variables and settings take effect together on the next successful publication. [Runtime settings and defaults](java-execution-engine-roadmap.md#administrative-runtime-settings)

Users with Manager access can choose **Restart application** to apply saved edits using the current published pack.

With Manager access, users and their companions can prepare skills and runtime configuration, see how the skills fit together, distinguish staged work from the published version, and publish an update. Before publishing, they can ask Framework to validate the staged pack and review any issues while the current version keeps serving. If publication fails, the user can see the failure.

The first V1 authoring milestone is upload and download of the portable skill pack as one [publication ZIP](publication-package-format.md). With Manager access, a user or their companion can download a staged or published pack. [Go upload checks](go-backend-roadmap.md#zip-checks-before-staging)

The owner can review one staging revision while a Manager uploads another. Either can publish. Publishing the reviewed revision requires confirmation when a newer revision is staged. The newer work stays available. [Staging and publication workflow](go-backend-roadmap.md#upload-and-staged-validation)

A user with Manager access to both applications can promote a tested QA publication to production through any Full Cloud interface, review the staged pack, and download the original QA publication. [Promotion workflow](go-backend-roadmap.md#publication-promotion)

The companion should have access to Framework's skill definitions and authoring guidance. A visual skill editor is a possible later addition.

## Invoke a published skill

V1 users invoke through REST or MCP. The V2 playground adds browser invocation under the same [application access rules](go-backend-roadmap.md#application-permissions). An application administrator controls whether each invoker automatically receives the available execution view on success or failure. The same switch controls whether the invoker receives debug output and structured diagnosis on failure. It defaults to off for new applications. [Invocation response visibility](go-backend-roadmap.md#invocation-response-visibility)

## Inspect the application and its runs

Through REST, the web UI, or MCP, authorized users can inspect published skills and their version. Cloud run history covers invocations with a retained trace. Only application administrators and companions acting with their permissions can inspect live sessions and events, browse retained runs, or review and download their traces, including after engine replacement. Cloud applies the [V1 storage quota and cleanup policy for retained engine traces](go-backend-roadmap.md#trace-cleanup-job). Longer-term error summaries, timing statistics, and dashboards are possible additions.

## Proposed V1 demonstration

An owner signs in, connects a companion, creates an application, and grants a second user a role that permits skill invocation. The owner and companion stage a skill pack and publish it.

- **Application permissions.** The second user can discover the application and read invocation documentation through all three interfaces. They invoke the published skill through REST or their companion over MCP. Invocation permission alone grants neither caller access to live events or retained traces, even when the administrator enables execution views.
- **Inspect a run.** With tracing enabled, several users invoke the same skill. An application administrator asks their companion to find the retained trace for a particular invocation and explain the result.
