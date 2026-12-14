# Manage application variables in the Full Cloud browser

## Outcome

An application owner or manager can supply credentials and configuration directly in the Console before publishing a pack. A companion can verify which names are configured and continue the publication workflow without receiving the values.

## Requirements

- Give Owners and Managers a Variables view for the selected application, including before its first publication. Use the same authorized operations as REST and MCP. Callers have no variable management access.
- List configured names and allow adding, replacing and removing individual values. Confirm removal with the variable name and application. Preserve case-sensitive names and literal values, including multiline JSON.
- Treat every value as write-only. Keep input local to the current edit. Never request a saved value, echo it in feedback or retain it across cancellation, successful submission, application changes or sign-out.
- Use available staged validation feedback to identify missing names and offer direct entry for them. Distinguish a revision's validation result from current saved status. Saving a value does not establish that the pack is valid.
- Explain that changes take effect on the next successful publication or restart. Saving must never trigger either action. Show failed saves and refresh status after reconnect without replaying edits.

## Acceptance criteria

- [x] An Owner or Manager can configure a new application, replace a multiline value and cancel or confirm removal. The browser and MCP agree on the resulting configured names. Another application with the same variable name is unaffected.
- [x] Callers cannot view or change variables. No saved value appears in management reads or feedback, and abandoned or completed inputs do not reappear in another session or application.
- [x] A missing name from staged validation can be filled directly. The view reflects the saved state without presenting a fresh validation result or claiming the running application changed.
- [x] Rejected edits are visible. Reconnection refreshes the list without repeating a write. No variable edit publishes or restarts the application.

## Context

Issue #5 comes before [Issue #6](06-2026-12-13-publish-and-restart-applications.md). It must work independently of browser publication controls. See [product intent](../../../docs/product-intent.md) and [publication packs](../../../docs/publication-packs.md).

This is a single development installation in beta. Prefer the smallest complete workflow. Use the existing variable store and permissions. Avoid a separate secrets service or credential classification. If a contract must change, update its consumers together without compatibility shims.

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** The browser can use existing write-only operations and access rules. Focused verification and independent review should cover input handling, permission boundaries and application switching.
- **Reassessment triggers:** Use the full pipeline if the work requires changing authorization, storage, shared contracts or the semantics of validation or publication.

## Pipeline notes

- Work on main in Ubuntu under WSL2. Verify in Linux. Batch the installed UI check with Issue #6 through the existing K3s reconciliation workflow. Preserve the installation, database, credentials and volumes. Leave changes uncommitted unless explicitly requested.

## Execution notes

- Developer approved the Fast-Track 2-Step Pipeline — Implementation & Review on main at 893ff45. Both ticket files were untracked at entry. Preserve Issue #6 and unrelated baseline differences reported by WSL Git outside the browser work.
- The Variables page uses the current staged revision's saved validation report. It groups repeated missing names and compares them with a separate read of configured names. Saving refreshes only the names. The edit form closes on submission, including rejected and uncertain writes, so retry requires new input.
- Ubuntu verification used the main workspace with an isolated Linux copy of the web source and matching installed Linux dependencies to preserve the Windows node_modules. Keep the installed UI check paired with Issue #6.
