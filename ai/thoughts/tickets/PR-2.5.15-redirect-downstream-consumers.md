# PR 2.5.15 — Use Cloud Console from active downstream repositories

## Outcome

Users following Sidecar, extension, demo or website instructions reach the maintained Console and matching skill.

## Requirements

Sidecar's docs/console-setup.md and related upgrade guidance must retain Java instrumentation/authentication details. For Console downloads show where to compare the tested Framework version with Sidecar's bundled Framework; use the installed Console version for separate skill setup. Regenerate the Sidecar test suite’s skills-lock.json and managed copy/hash using the actual skill source.

In Extensions update the support-triage README and executable verification example. Check the venue-demo walkthrough's pinned old README and the website's public Console link. Preserve valid Java fixture references in travel-demo and engine credential references in cloud-test-suite.

Switch local consumers directly and preserve the existing component identities when regenerating lockfiles.

## Acceptance criteria

- [ ] Resolve the Sidecar skill in a clean checkout and compare its bytes with Cloud. Run the Extensions support-triage example using the Cloud executable and check its documented build/version provenance.
- [ ] Verify each active website, Sidecar and demo reference lands on the intended source, install guide or download. Record final-tag URLs and regenerated lock entries that require the published candidate so PR 2.5.19 can close them.

## Context

Verify the named active entry points: `loomspan-sidecar/docs/console-setup.md`, `loomspan-sidecar-test-suite/skills-lock.json`, `loomspan-extensions/extensions/decisions/examples/support-triage/README.md`, `loomspan-venue-demo/docs/demo-walkthrough.md`, and `loomspan-website/public/index.html`. Resolve the final public link and lock values in PR 2.5.19 if the unsynced checkout cannot verify them yet.

Depends on [PR 2.5.9](PR-2.5.9-package-native-console.md), [PR 2.5.13](PR-2.5.13-resolve-console-skill.md), [PR 2.5.14](PR-2.5.14-retire-framework-console.md). [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Console deployment profiles and compatibility](../future/roadmap.md#console-deployment-profiles)

## Execution profile

- **Recommended:** Fast-Track 2-Step Pipeline — Implementation & Review
- **Confidence:** high
- **Rationale:** The affected mappings are known but require coordinated edits and independent consumer verification.
- **Reassessment triggers:** Use the full route if verification exposes a required change to a production contract or release mechanism.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
