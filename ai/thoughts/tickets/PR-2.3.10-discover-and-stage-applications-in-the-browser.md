# PR 2.3.10 — Discover applications and stage a reviewed pack candidate in the browser

## Outcome

A Caller can find their applications and open authoritative invocation docs. A Manager can see serving status, upload a ZIP, and review validation for the returned revision.

## Requirements

- Extend the shared Console profile/module selection so Full Cloud navigation and routes appear together under browser Cloud sign-in. Keep Console-only loopback pairing, local MCP credentials and diagnostics. In Full Cloud every tab has its own selected namespace. Another tab or REST/MCP operation cannot change it. Use shared discovery of all apps where the user has at least Caller access.
- Allow Caller, Manager and Owner to read the shared docs from the picker or direct link. Connected staged-only apps show no published skills; unavailable Console makes docs unavailable, even when cached. Caller has no management/diagnostic access; hide management controls and enforce direct links through the shared operation. A new poll/retry sees revocation or downgrade.
- For Managers display existing Phase 2 serving status and latest Publish/Restart outcome/target, including last confirmation as defined in status. Label a pending operation’s version as its target. Omit a dedicated active-publication-version field in the status API and screen. Upload via ordinary staging, show returned staged revision, feedback and unavailability, and rerun validation for that exact revision. An unavailable recheck preserves the last completed report and timestamp. A completed invalid report is new feedback for that revision and replaces the previous completed result.
- When the browser loses its connection to Go, show **Disconnected**. When the browser reconnects to Go, reload the current view in that tab. Repeat a write only on user action.
- Phase 3 browser delivery ends with discovery, documentation, status, staging and validation. Browser reviewed Publish, Restart, promotion, access/settings/history management go to the administration UI workstream. V1 Invoke is REST and MCP; the V2 playground owns browser execution with the same permission. Preserve interface parity and these delivery dates.

- Keep staging revision, serving status and latest receipt distinct. Read the existing `servingStatus`, `latestOperation` (possibly null), and `lastConfirmation` (time and operation, possibly null). A fresh application can have a staged revision and validation report while status remains Not yet published. For a published application with requests enabled, if Go loses its Console connection to the engine while the browser can still reach Go, show **Temporarily unavailable** as the serving status. The latest Publish or Restart receipt remains readable. Documentation still requires a fresh Console observation.

## Acceptance criteria

- [ ] With browser components and lightweight service fixtures, select one owned app and another Caller-only app in different tabs, open docs by direct link, and verify each tab retains its choice across other-interface calls. Caller can read docs but cannot open a management link. Revocation removes discovery and direct access. Exercise empty and unavailable docs.
- [ ] As a non-owner Manager upload a ZIP and read feedback naming the returned revision, rerun validation and see unavailable feedback alongside a saved completed report. Validate that staging creates no Publish and the previous publication keeps serving. With A serving and Publish B pending, show Serving and B labeled as the pending target.
- [ ] Verify Full Cloud menus and routes agree with permissions and profile. Standalone exposes only its diagnostic modules and local credentials. No Phase 3 acceptance step invokes a skill from the browser.
- [ ] Disconnect the browser from Go during an upload. Verify the tab shows **Disconnected** and reloads its current view on reconnection. Verify only one upload was submitted.
- [ ] Keep the browser connected to Go and disconnect only the engine for a published application with requests enabled. Verify the Manager sees **Temporarily unavailable** alongside the latest Publish or Restart receipt and the browser stays connected.

- [ ] Stage a new pack before first publication and show the returned revision alongside Not yet published. Exercise both a completed invalid recheck and an unavailable recheck after a prior completed report. After Manager-to-Caller downgrade a new status read is forbidden while discovery and invocation documentation remain available. After removal the next scoped read has the same outcome as a missing application.

## Context

[Phase 3 REST and MCP wire contract](../future/phase-3-api.md)

Depends on [share applications with members](PR-2.3.1-share-applications-with-members.md), [connect cloud users and companions](PR-2.3.3-connect-cloud-users-and-companions.md), [describe the serving skill catalog](PR-2.3.7-describe-the-serving-skill-catalog.md). [Profile navigation and reload](../future/roadmap.md#console-navigation-and-modules) · [Status](../future/go-backend-roadmap.md#application-status) · [Revision validation](../future/go-backend-roadmap.md#staging-revisions-and-validation) · [Phase 3 scope and completion evidence](../phases/go-backend-phase-3-access-and-companions.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Crosses browser identity, per-tab scoping and authorized access to multiple application workflows.
- **Reassessment triggers:** Reassess if prior local commits already deliver the cross-component behavior and only bounded verification remains.

## Pipeline notes

One Sol 6.2 run. Use the local checkout and commits between tickets. Prefer direct breaking schema, API, and fixture changes when simpler. There are no deployments to migrate and no compatibility shims to maintain. Use unit and lightweight integration tests here. Live companion testing belongs to `loomspan-cloud-test-suite`. An intermediate commit may break the build. Record the affected check and receiving ticket for local closeout. No remote sync or PR is required.
