---
name: loomspan-cloud-install
description: Install guidance for one published Loomspan Cloud release and the exact Framework starter it uses.
license: Apache-2.0
compatibility: Requires a host that can inspect immutable Git sources and install complete Agent Skill folders.
metadata:
  loomspan-component: cloud
  loomspan-version: "1.0.0-beta.10"
---

# Install Cloud guidance

Use this workflow when installation or update is requested. Read these instructions
from the owning repository or invoke this installed skill. The workflow can select
an earlier product release that predates this installer. Fetch all selected product
files from that release, and fetch Framework docs during this installation.

## Select one release

Accept one published Cloud release `P`. If omitted, ask for it. Reject
snapshot targets. Use `https://github.com/loomspan/loomspan-cloud` tag `vP`,
resolve it once to an immutable commit, and retain that commit for every product
read and installation. Report an unavailable tag with its source and reason.
Choose project scope by default, or the user's explicitly requested supported scope.
Confirm the host can inspect exact sources and install complete directories.
Use the host's existing authorization and update-consent rules. If a capability
or scope is unavailable, explain the concrete limitation before any write.

## Resolve the Framework dependency

Read `execution-engine/pom.xml` at the resolved product commit. Also read `platform/VERSION` there and require it to equal `P`.

Locate exactly one direct dependency under the project's top-level `dependencies`
whose group is `ai.loomspan` and artifact is `loomspan-spring-boot-starter`.
Respect the XML namespace. Read that dependency's `version`.
Accept a literal version `X` or a single `${property}` whose unique literal value
is declared in the same POM's top-level `properties`. Trim surrounding XML whitespace.
Reject absent or duplicate dependencies, missing versions/properties, chained or
unresolved expressions, inherited/BOM/profile-only resolution, version ranges,
`LATEST`, `RELEASE`, branch names, and snapshots. Require one exact published release tag `vX`; interpret the
literal as a Maven release version. Report the POM source, field and reason.
The POM is authoritative even when `P` differs from `X`. Do not ask the user for
another product or a Framework version, and do not substitute a guessed version.

## Preflight the complete set

Resolve Framework tag `vX` in `https://github.com/loomspan/loomspan-framework`
once to an immutable commit. Read `agent-skills/loomspan-docs/SKILL.md` there.
Require exactly `name: loomspan-docs`, `loomspan-component: framework`, and
`loomspan-version: X` in its frontmatter. Enumerate the complete docs directory,
verify every bundled resource and local relative link remains inside it and exists,
and retain the complete source folder for installation.

Read `platform/agent-skills/loomspan-console/SKILL.md` from the chosen product commit.
Require its name to equal `loomspan-console`, component `console`,
and product marker `loomspan-version: P`.

Enumerate its complete directory and verify all bundled references, examples and
client resources exist, with local links contained within that directory. Preserve
all files. Reject linked or escaping resources. Do not require the installer itself
to exist at the selected historical tag.

Finish preflight of both folders before any installation. For a missing or
mismatched Framework skill, report repository, tag, resolved commit if available,
path, expected value, observed value or missing file, and reason. Stop with zero
install calls. Never substitute a branch, newer release, snapshot, or user-guessed
docs version. A live product instance, MCP connection, and runtime compatibility
discovery are unnecessary for guidance installation.

## Install and report

Use the host's supported skill manager to install the complete
`platform/agent-skills/loomspan-console` folder from the retained product commit and the complete
`agent-skills/loomspan-docs` folder from the retained Framework commit in the
selected scope. Installing this installer skill is optional. Do not install the
retired Framework router or universal installer. Keep host update consent intact.

Report actual installed names, product version `P`, starter/docs version `X`,
both source tags and commits, scope, and each host operation result. If a host
operation fails after an earlier success, report the actual partial state and
failure. Do not claim rollback or full success. Installing guidance and configuring
runtime access are separate actions. Follow the owning product setup when requested.
