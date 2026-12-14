# Publish reviewed packs and restart applications in the Full Cloud browser

## Outcome

An Owner or Manager can take a staged skill pack through its first successful publication in the Console, then apply saved configuration changes by restarting the confirmed publication. The user can tell what is serving and whether the operation succeeded before invoking a skill through MCP.

## Requirements

- Extend application management using the same authorized publication and restart operations as REST and MCP. Only Owners and Managers can perform them. Keep the canonical namespace visible.
- Make the reviewed revision and its validation feedback clear before publishing. If a newer staged revision exists, identify both revisions and require explicit confirmation before publishing the older one. A further change invalidates that confirmation. Preserve newer staged work.
- Enable restart only after a confirmed publication. Explain that restart uses the confirmed ZIP and version with saved variables and runtime settings. Never substitute a newer staged pack.
- Distinguish operation progress and outcome from serving status. Prevent duplicate submissions while pending. Report validation problems, missing variables and failures with a clear next step. Link missing configuration to the application's Variables view.
- On interrupted or uncertain requests, refresh authoritative state without replaying the mutation. Preserve the last confirmed publication on candidate failure. Never infer success from connectivity or readiness alone.

## Acceptance criteria

- [x] An Owner or Manager can stage, review and publish a first pack in the browser. Restart is unavailable beforehand. A Caller cannot publish or restart.
- [x] A missing variable can be supplied through Variables and the reviewed pack retried. A failed candidate leaves the prior working version serving.
- [x] If another client stages newer work, the browser cannot silently publish the wrong revision. Canceling has no effect. Confirming an older revision preserves the newer staged work, and another intervening stage requires renewed confirmation.
- [x] Restart applies saved edits to the confirmed version even when a newer pack is staged. Pending, failed and uncertain outcomes are distinguishable, and reconnecting never issues a second publish or restart.
- [x] A small deterministic pack published through the browser can be invoked through MCP. Its result, Run History entry and retained trace can be inspected for the same application and run.

## Context

Issue #6 follows [Issue #5](05-2026-12-13-manage-application-variables.md). See [product intent](../../../docs/product-intent.md) and [publication packs](../../../docs/publication-packs.md). The goal is a full development round trip using a simple pack with no external dependencies. Browser invocation remains deferred.

This is a single development installation in beta. Reuse the existing publication lifecycle. Avoid new orchestration, automatic retries or rollback machinery. If a contract must change, update its consumers together without compatibility shims.

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Publishing and restarting affect live execution. The browser must preserve revision selection, concurrent staging and uncertain outcomes across disconnections.
- **Reassessment triggers:** Reassess if the checkout already implements these lifecycle transitions in the browser and the remaining changes are only presentation.

## Pipeline notes

- Work on main in Ubuntu under WSL2. Build and test in Linux. Reconcile Issues #5 and #6 together on the existing local K3s installation, preserving the database, credentials and persistent volumes. Use an agreed test application and non-secret sample values for the installed round trip. Leave changes uncommitted unless explicitly requested.

## Execution notes

- Developer selected the Full 5-Step Pipeline and agreed to create a dedicated local K3s application named issue-6-roundtrip for installed verification. Use non-secret samples only.
- The shared main checkout at /mnt/c/opendev/code/loomspan-cloud includes Issue #5 at 72650e3. The separate Ubuntu checkout at ~/src/loomspan-cloud was behind at 893ff45. Preserve that checkout and use the shared source for Linux builds and verification.
- Developer approved a temporary cluster-local OpenAI Responses stub for the installed MCP test. Use it with non-secret sample configuration and remove its resources after verification. Rerunning the sample requires recreating the stub.

### Installed evidence, December 13, 2026

- Ubuntu WSL2, single-node `default` context on `loomspan-wsl`. Reconciled both issues with backend `loomspan.local/backend@sha256:7e7ba909a2a9f5c790da3b0c7ede671d8f0a857a93d0a4a7085f4963216ef738` and engine `loomspan.local/execution-engine@sha256:2cfa7704af6353229f991a1b2cecbb50ecc8e9a4635a49f28cd09257beb672ed`. Both pods matched, Ready with zero restarts. Original encrypted data and history claims remained bound to the same healthy volumes. No initialization, credential replacement or edits to other applications.
- Created only `u1-issue-6-roundtrip` and set its saved trace policy to ALWAYS. In Chrome, added a disposable sample, replaced it with multiline text, canceled removal, confirmed removal and checked the empty list. Restart was disabled before publication. Used the native file picker because Chrome extension file URL access was off.
- Uploaded `FBZX3RJKE234UMNPEB5V23ADUO` in Management. Validation flagged `app.region`. Followed Variables, supplied the sample west marker, returned and reran validation successfully. MCP listed only that configured name. Browser Publish request `ZCJT2XQBLEIAUB4CKX3KM66NBS` confirmed version `Q2Z7FUBGEYR5IGS6ZBLGY2D3E6`. Serving was observed separately.
- Staged `GRWQONXC5DBHSZSWOABDYS2XJT` requiring `app.missing`. Browser Publish request `O42NMVCT54BIELYLQDYVDWWDWP` failed fresh validation for target `WJNGD5IDH3W7NZ2FUIDU222SY5`. The original confirmed version remained serving. After saving east, browser Restart request `AITYWWZERTHO5FNES2UYIF4K7T` succeeded on the original version. MCP confirmed the newer candidate remained staged and the original publication remained current.
- Three explicit MCP calls to `sample` with empty arguments matched expectations. Initial `sample-one` session `76c79768-f70b-4f2c-baa5-e7d58efb18af`, after saving the edit and before restarting `sample-one` session `eaa35618-06f5-480e-abca-f4baf9177c51`, after restarting `sample-two` session `f7942b55-07c9-45a8-9482-6c43081e06af`. Browser Run History showed all three as SUCCEEDED. MCP retained listing and [browser run](https://cloud.loomspan.localhost/applications/u1-issue-6-roundtrip/runs/f7942b55-07c9-45a8-9482-6c43081e06af) matched trace `cceb405e-1fb4-44f5-846c-a3a729e2fbe0`, two frames and nine records. The model response in record 6 contained `sample-two`.
- Removed the dedicated fixture namespace `issue6-hw0wrptx` and verified absence by name and label. Kept the application and retained evidence. New calls require recreating the cluster-only Responses fixture at `http://responses.issue6-hw0wrptx.svc.cluster.local:8080/v1/responses` with the X-Region west/east mapping above. The failed candidate intentionally remains staged.
- Developer reaffirmed beta and V1 simplicity during review. Weigh the actual user impact of engine-loss edge cases before adding complexity. Keep uncertainty handling simple and reuse existing lifecycle behavior.
