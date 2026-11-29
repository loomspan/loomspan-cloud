# PR 2.2.4 — Select and observe the effective mission timeout per namespace

## Outcome

Managers can save or clear a namespace override and distinguish the saved effective duration from the timeout a serving generation actually uses.

## Requirements

- Read the operator’s default mission timeout and Framework maximum from the `startup` section of the main `cloud.yaml`, mounted in Go at `/etc/loomspan/config/cloud.yaml`. Use `60s` when the mission timeout default is omitted and `120s` when the Framework maximum is omitted. Apply each YAML override independently, then validate that both effective settings are positive durations with explicit units and default ≤ maximum. Manager edits store a namespace override in Postgres, positive and strictly below the current Framework maximum. Clearing resumes inheritance. An invalid edit preserves the saved selection.
- For Validate, Publish, Restart and restore, use the default for inheritance and the lesser of the saved override and the Framework maximum for an explicit selection. Preserve the original saved value. Framework enforces the timeout captured by the admitted mission's generation.
- In the sibling `loomspan-framework` repository, extend `NamespaceStatus` and its authenticated instance snapshot producer. Emit `missionTimeout` with an explicit unit from the same serving generation as `generationId`, `publicationVersion` and `tracePersistencePolicy`, including before the first invocation. Update the Framework instance-status fixture and the Go snapshot reader together. Go exposes the saved override or inheritance, the effective saved duration and the observed active duration separately. An unavailable fresh observation makes the active timeout unknown. [Engine observation contract](../future/execution-engine-api.md) · [Application status](../future/go-backend-roadmap.md#application-status)
- Change the wire contract in place. There are no deployments to migrate. Use the existing `consoleCompatibilityVersion` in Framework and Cloud. Regenerate `platform/framework-inputs.lock` for the selected Framework commit, materialize and verify its inputs, and build the engine from that commit. In the local acceptance test runner (`verify.py`), replace the hard-coded `FRAMEWORK_COMMIT` with the `commit` field read from the lockfile. Use that value for the preflight provenance comparison and the test run's input report. Retain verification of the materialized inputs, Framework version, wrapper JAR hash and embedded starter JAR hash. [Framework input workflow](../../../platform/README.md) · [Test runner preflight](../../../platform/deploy/k3s/phase1-acceptance/verify.py)

- Apply timeout policy through the existing startup configuration path. Invalid installation-wide values keep Go unready with the offending setting logged when identifiable. The process rereads corrected startup configuration while unready. After readiness, edits to the default and maximum take effect on the next installation restart. [Configuration lifecycle](../future/go-backend-roadmap.md#go-backend-configuration)

## Acceptance criteria

- [ ] After updating the lockfile, preflight accepts the matching engine build and reports the locked commit. An engine build whose provenance names a different commit fails preflight before the cluster starts.

- [ ] Verify the effective (default, maximum) pair with neither setting supplied (`60s`, `120s`), only default `90s` (`90s`, `120s`), only maximum `80s` (`60s`, `80s`), and equal values. A lone maximum of `45s` or a lone default of `150s` is a startup configuration error. Verify explicit-unit validation, inheritance, acceptance below the maximum, rejection at or above it, and clearing. A fresh same-generation snapshot supplies the active duration. A disconnected observation reports it unknown.
- [ ] Validate and Publish use the selected duration. Publish with an override longer than the installation default and verify the Framework snapshot reports it before the first invocation. Clear the override. Before Restart, verify Go reports the inherited default as saved and the original duration as active from a fresh snapshot. Previously admitted missions retain their captured deadlines.

- [ ] Start with an invalid installation timeout, correct the mounted file, and verify the same process becomes ready with the corrected policy.

## Context

[Phase 2 REST wire contract](../future/phase-2-rest-api.md)

Builds on the completed Phase 1 Go backend. [Mission timeout policy](../future/go-backend-roadmap.md#mission-timeout-policy) · [Authenticated instance snapshot](../future/execution-engine-api.md) · [Runtime policy](../future/java-execution-engine-roadmap.md#administrative-runtime-settings)

Use the shared Full Cloud operations in the platform module. The application ID is the exact namespace. For each management request check current Manager access (the owner qualifies), including on retries, downloads and polls. An authorized request proceeds to completion under its normal rules. Apply existing REST authentication and authorization outcomes: 401 for invalid credentials, 404 for missing or inaccessible applications, 403 for insufficient application permission and 503 when access cannot be verified. Reject management writes against Deleting before side effects. Use the signed-owner fixture for authenticated checks. Intermediate tickets may change internal or external contracts as needed to reach the documented V1 behavior. [Permissions](../future/go-backend-roadmap.md#application-permissions) · [Phase 2 scope and evidence](../phases/go-backend-phase-2-publication-lifecycle.md)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Changes persisted settings and the authenticated Java/Go snapshot contract.
- **Reassessment triggers:** Reassess if earlier tickets already deliver the production change and only bounded verification remains.

## Pipeline notes

Sized for one Sol 6.2 ticket run. The developer commits locally between tickets. Use the current checkout and local commits as the integration baseline. No push, pull, sync or remote PR is required between tickets. Run checks available for this scope. A temporary cross-ticket build break is acceptable. Record the affected check, cause and receiving ticket in the local handoff so the recipient can rerun it. [Phase closeout](PR-2.2.12-verify-phase-two-lifecycle.md) owns the integrated build and outstanding verification.
