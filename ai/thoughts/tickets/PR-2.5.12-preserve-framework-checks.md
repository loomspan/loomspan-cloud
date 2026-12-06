# PR 2.5.12 — Make Framework verification independent of Console’s tree

## Outcome

Framework maintainers can verify and version the Java producer and its own skills without the legacy Console module.

## Requirements

Framework owns the root POM, loomspan-console-fixtures/, loomspan-variable-fixtures/ and their producer-side tests. Move the Java/JSLT setup and producer checks currently invoked by Console CI to a Framework-owned job. Retain validation of loomspan, loomspan-docs and loomspan-install and the Framework authoring assertions embedded in the old Console Go build-tool tests. The validator and its pinned tooling must run independently of the old module.

Keep .github/workflows/publish.yml and its version checks functional. scripts/loomspan_version.py still owns the root POM, Framework skill metadata and byte-derived fixture metadata such as the artifact response length. Cloud owns the Console skill marker and evaluation hashes. PR 2.5.14 performs the directory and legacy publisher deletion.

Keep Maven Central preflight and tag validation usable in the cleaned Framework checkout.

## Acceptance criteria

- [ ] Demonstrate Java trace, REST, SSE and variable fixture comparisons and root skill/authoring checks are actually executed by Framework-owned verification. Account for each retained check from the legacy CI jobs.
- [ ] In a local version-change rehearsal verify the generated fixture body/metadata remain consistent, the Framework version checks pass and no Console skill or evaluation manifest is required. Hand PR 2.5.14 the replacement checks and Maven preflight evidence.

## Context

The fixture corpus tests include the Java trace, REST and SSE producers plus variable-marker tests. Inventory the retained Console CI jobs and the Framework-specific assertions in `loomspan-console/internal/buildtool/projectdeclarations_test.go` so PR 2.5.14 can verify their new locations.

Can start from the current local checkouts. [Phase 5 scope and completion evidence](../phases/go-backend-phase-5-console-cutover-and-distribution.md) · [Framework inputs and platform builds](../../../platform/README.md#materialize-framework-inputs)

## Execution profile

- **Recommended:** Full 5-Step Pipeline
- **Confidence:** high
- **Rationale:** Removing hidden release dependencies spans multiple toolchains and CI contracts.
- **Reassessment triggers:** Reassess scope if a dependency changes the agreed ownership or acceptance boundary.

## Pipeline notes

Target model: Sol 6.2. The developer commits locally after each completed ticket. Work from the current local checkouts and Git objects. Do not push, open a remote PR, create a public tag or publish during the unsynced ticket sequence. Make the breaking change directly without compatibility shims. An intermediate build may be broken at a dependency boundary. Run the checks available now and record the specific failure, cause and receiving ticket for each deferred check. PR 2.5.19 owns final public-path verification.
