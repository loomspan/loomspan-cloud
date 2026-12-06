# Loomspan Console runtime package

This archive is self-contained for its named operating system and architecture. It needs no JVM, Node.js, npm, database, separate web server, or shared Loomspan application filesystem.

Run `loomspan-console --version` (`.\\loomspan-console.exe --version` on Windows, or `"./Loomspan Console.app/Contents/MacOS/loomspan-console" --version` on macOS) to verify the Cloud product version. Start with `loomspan-console --no-open-browser`, open the printed loopback pairing URL, and connect to a supported Loomspan Spring Boot target with its application key. The target must advertise exactly the Framework compatibility version recorded for this build. Use the tested Framework version in the Cloud release metadata or, for a snapshot, inspect the verified Framework POM associated with its Cloud commit.

Configuration defaults to the operating-system profile location and the disposable analysis workspace defaults to the operating-system application state/cache location. Use `--config FILE` and `--work-dir DIRECTORY` for isolated locations. Target keys and custom trust roots are process-local inputs: protect the key, use a verified `ca-bundle` when required, and never place credentials in URLs or workspace files.

MCP is disabled by default and is managed from the paired browser under Settings. Enabling it creates the protected `mcp-access-key` beside the profile configuration. That key persists across Console restarts, is accepted only at the exact loopback `/mcp` endpoint, and is separate from Target keys and browser credentials. Reveal it only for protected user/global client configuration. Regeneration invalidates every old client configuration; disabling removes the key after active MCP work drains.

On shutdown the current transient workspace is removed best-effort, but an enabled MCP key remains in the profile. To remove remaining state, first disable MCP in Settings when possible, stop the Console, then delete only the profile and marked workspace directories you deliberately selected. See the repository `platform/README.md` for exact locations, configuration, security boundaries, and troubleshooting.

Release archives are named `loomspan-console-VERSION-windows-x86_64.zip`,
`loomspan-console-VERSION-linux-x86_64.tar.gz`, and
`loomspan-console-VERSION-macos-arm64.tar.gz`. The macOS tarball and
`loomspan-console-VERSION-macos-arm64.dmg` both contain the ad-hoc signed
`Loomspan Console.app` and are unnotarized for the beta. The native smoke
checks the tarball after extraction and the DMG after a read-only mount.
Compare your download with its named entry in `SHA256SUMS` using
`sha256sum ARCHIVE` on Linux, `shasum -a 256 ARCHIVE` on macOS, or
`(Get-FileHash -Algorithm SHA256 .\\ARCHIVE).Hash` in PowerShell.

Each Console download also contains `skills/loomspan-console/`, with one
`SKILL.md` and five focused `references/*.md` files. Find the canonical
source at `platform/agent-skills/loomspan-console/` in the exact Cloud tag of
the installed Console. The skill is packaged atomically with that Cloud
version, including development snapshots. To opt in, use the host's supported manager to copy or link that complete directory
in project scope by default, or an explicitly selected supported scope.
There is no automatic installer or client-specific package. Configure the
loopback MCP endpoint and bearer header separately through the client's
protected mechanism; neither value belongs in the skill.

The client discovers the exact thirteen installed MCP tools with ordinary tool
discovery; `LOOMSPAN_get_runtime` reports current runtime/target status and is
not a capability inventory. Without the raw-read tool parsed debugging
continues, while exact storage/parser/projector forensics is unavailable. A
missing tool is not protocol or target incompatibility. Without MCP the skill
can provide only general practice; MCP remains independently usable without the skill. Hosted clients
that cannot reach the local loopback listener are out of scope.

## Full Cloud release assembly

From a Cloud source checkout, follow `platform/deploy/k3s/README.md` to build
the Full Cloud workload images locally. Retain the backend and engine OCI
archives, `workload-images.json`, and `pinned-framework.json` together. Any
registry promotion must preserve the verified index and platform manifest
digests recorded in the receipt.

From the Cloud repository root, use that receipt to build the Full Cloud
installer bundles for Linux amd64 and arm64:

```text
go -C platform run ./internal/buildtool installer-bundles --workload-receipt RECEIPT --output NEW_DIRECTORY --expected-version VERSION
```

Keep each bundle and its checksum. Both bundles record the same two public
references in `workload-images.json`, with the index digests verified in the
local rehearsal.

For maintainers preparing the prerelease, the [Cloud prerelease promotion
procedure](https://github.com/loomspan/loomspan-cloud/blob/main/platform/README.md#cloud-prerelease-promotion)
explains how to verify and transfer the exact approved files. The prerelease
lists the tested Framework version and commit, both workload index digests,
and the unnotarized status of both macOS files. Before v1, upgrades can require
a fresh installation and carry no migration or data-preservation guarantee.
