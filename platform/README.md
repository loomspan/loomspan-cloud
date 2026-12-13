# Loomspan platform

The Go module in this directory builds [Full Cloud](cmd/loomspan-cloud/), which
runs the Cloud API, Console proxy, placement controller, and router in one process.
[Standalone Console](cmd/loomspan-console/) serves an embedded React/TypeScript
application for inspecting a Framework target. [The Linux installer](cmd/loomspan-installer/)
operates an existing K3s cluster through kubectl. Framework serves the Java observability API.

The standalone Console owns one local profile, one disposable workspace, a paired
browser security realm, and one process-local selected Loomspan application
target.

## Exact build prerequisites

- Go at the `toolchain` version in [go.mod](go.mod)
- Node.js at the version in [.node-version](.node-version)
- npm at the `packageManager` version in [web/package.json](web/package.json)
- Git with HTTPS access to the published Framework repository for the first build

CI and local build validation read these declarations. The `engines` fields in
`web/package.json` must agree with `.node-version` and `packageManager`.
Direct frontend dependencies are exact versions and
`web/package-lock.json` fixes the transitive graph. Node and npm are build-time
dependencies only.

## Materialize Framework inputs

The canonical build commands verify the cached inputs and fetch the locked
Framework commit when the inputs are missing or stale. To prepare fixtures for
running Go tests directly, or to refresh an outdated cache, run from `platform/`:

```text
go run ./internal/buildtool framework-inputs materialize
go run ./internal/buildtool framework-inputs verify
go run ./internal/buildtool framework-inputs version
```

For an offline or unpublished pin, pass `--source PATH` to materialize.
The source can be a local checkout or bare repository containing the pinned
commit, including a local commit awaiting push. The materializer extracts
three paths from the exact Git object recorded in `framework-inputs.lock`.
The workspace root `.framework-inputs/` contains `pom.xml`,
`loomspan-console-fixtures/`, and `loomspan-variable-fixtures/`. Verification
checks exact membership and SHA-256 bytes. Framework owns the POM and both
corpora. The standalone executable embeds the verified Framework compatibility
version and the UI and can run from a directory without the source inputs.

The Java engine and its browser smoke test consume the released starter from
Maven Central. The beta.10 binary and sources JARs omit both fixture corpora,
so Cloud continues to verify those files against the Framework Git lock.
When upgrading Framework, update `loomspan.version` and `loomspan.starter.sha256`
in `execution-engine/pom.xml` to the published version and JAR digest alongside
the fixture lock.

Review all three inputs together when refreshing the pin. From this directory,
generate a candidate lock with
`go run ./internal/buildtool framework-inputs lock --source ../../loomspan-framework --commit FULL_COMMIT`.
Save its UTF-8 output as `framework-inputs.lock` after reviewing the commit
and digest changes. Materialize and verify against the candidate lock, then
run the canonical build. If the producer fixture bytes changed, refresh the
affected Cloud-owned evaluation input hashes and verify the current evaluations
against the materialized corpus. The historical replay retains its recorded inputs.

Hosted workflows fetch the same commit into a temporary Git object store.
For a private Framework repository, configure `FRAMEWORK_READ_TOKEN` with
read access to that repository's contents on trusted workflow events. A fork
pull request without that credential needs publicly readable pinned inputs.

## Canonical production commands

From `platform/`:

```text
go run ./internal/buildtool verify
go run ./internal/buildtool build
go run ./internal/buildtool build-cloud
go run ./internal/buildtool cloud-version
go run ./internal/buildtool package --expected-version VERSION

# Development hot reload
./build/loomspan-console --target-address http://127.0.0.1:8081
```

`verify` and `build` check exact toolchain patches, verify the complete locked
Framework inputs, install the locked frontend graph, type-check and test the
browser, clean and rebuild assets, generate and verify their integrity
manifest, and run all Go tests. `build` then writes the current-platform
executable beneath `build/` with two independent version values.
`build-cloud` runs the same verification and links the Full Cloud executable.
Both executables embed the verified browser bundle and serve a profile endpoint
that selects their matching browser routes and credential flow.

`build-cloud --linux-images` runs the host checks once and links Linux amd64
and arm64 backend binaries into separate directories under `build/linux/`.
Use the [shared Linux build](../docs/development/linux-build.md) for both workloads.
For a release rehearsal, follow the [multi-platform image procedure](deploy/k3s/README.md#build-the-images).
Keep the verified OCI archives and receipt for installer packaging and
later digest-preserving promotion.

## Linux installer bundles

From `platform/`, with the exact Framework inputs materialized and an
absolute `RECEIPT` path to the verified `workload-images.json` beside both OCI
archives, build into a new output directory:

```text
go run ./internal/buildtool installer-bundles --workload-receipt RECEIPT --output NEW_DIRECTORY --expected-version VERSION
```

This packaging step uses the pinned Go version and verifies the OCI input
offline. It writes `loomspan-installer-VERSION-linux-amd64.tar.gz` and
`loomspan-installer-VERSION-linux-arm64.tar.gz` and a `.sha256` file for each.
Both archives contain the same public index references, runbooks, manifests,
sample YAML, and Supabase auth SQL. The binaries differ by administration-host
architecture. Follow the [unpacked bundle instructions](../docs/runbook-k3s.md)
and use both local image overrides when rehearsing before publication.

## Cloud and Framework versions

[`VERSION`](VERSION) supplies Cloud product identity for both Go profiles,
their browser assets and MCP metadata, the installer, and the native packages. Change the
canonical Console skill's `loomspan-version` with every Cloud version bump.
Use the exact Cloud commit to identify a snapshot. For a release, run
`go run ./internal/buildtool cloud-version --expected-tag vVERSION` to assert
the tag against the checked-in value. `--expected-version VERSION` asserts
that value for build, Console package and smoke, and installer bundles.

## Standalone Console packages

The verified root POM independently supplies the Framework starter version
and the exact `consoleCompatibilityVersion` required for targets and traces.
A Cloud-only bump can keep the same Framework commit and compatibility value.

`package` performs the same clean native build, accepts only the current
supported release target, and writes one archive plus its `.sha256` sidecar
beneath `dist/`. Archives from identical unsigned inputs are deterministic;
Developer ID timestamps intentionally make signed output unique. On macOS it
also writes a DMG and checksum; the native DMG container is not byte-for-byte
reproducible. Validate an extracted archive on its native host with:

```text
go run ./internal/buildtool smoke --expected-version VERSION --archive dist/ARCHIVE
```

Smoke checks the extracted Console's Cloud version and asserts its exact
Framework compatibility against the verified lock.

The release names are
`loomspan-console-VERSION-windows-x86_64.zip`,
`loomspan-console-VERSION-linux-x86_64.tar.gz`, and
`loomspan-console-VERSION-macos-arm64.tar.gz`, with an additional
`loomspan-console-VERSION-macos-arm64.dmg`. The archive directory or mounted
disk image contains the executable or macOS app, `LICENSE`, the runtime
`README.md`, and the exact six-file Agent Skill at `skills/loomspan-console/`.
The skill declares its Cloud product version, including snapshots. Find its
source at `platform/agent-skills/loomspan-console/` in the matching Cloud tag
and use the tested Framework version and commit in the release metadata for
target compatibility.

Compare the SHA-256 of the archive you downloaded with its named entry in
`SHA256SUMS`. Use `sha256sum ARCHIVE` on Linux, `shasum -a 256 ARCHIVE` on macOS,
or `(Get-FileHash -Algorithm SHA256 .\\ARCHIVE).Hash` in PowerShell.
Cloud `.github/workflows/console-ci.yml` runs the Console
race, native MCP, official Agent Skill, protocol conformance, verified builds
and Playwright checks. Manual verification in
`.github/workflows/console-release.yml` builds and smokes all four native
downloads with read-only rights. It retains the verified archives, individual
checksums, and combined `SHA256SUMS` as workflow artifacts. Framework owns the
Java producer tests.

Both macOS arm64 beta downloads are unnotarized and contain the ad-hoc signed
`Loomspan Console.app`. On native macOS arm64, run
`go run ./internal/buildtool smoke --expected-version VERSION --archive ARCHIVE`
on the tarball and the DMG from `platform/` with verified Framework inputs.
The DMG check verifies the image and starts the mounted app from a private
read-only mount. See [public release verification](../docs/development/verification-follow-up.md#public-release-verification)
for checks requiring actual native and published artifacts.

From `platform/`, use the locked Playwright CLI to install Chromium
and run the browser suite after a canonical build.

```text
node web/node_modules/@playwright/test/cli.js install chromium
npm --prefix web run test:e2e
```

Generated browser assets, dependencies, coverage, Playwright output, and
binaries are ignored. Only
`internal/webassets/generated/embed-placeholder.txt` is tracked; it is not a
valid production asset. Never compile or distribute a manually generated or
previous asset directory.

To inspect a known run from a JVM using the published starter, use the
[Linux build prerequisites](../docs/development/linux-build.md#check-the-tools).
After building Console and installing Chromium, run from `platform/`

```bash
python3 ../execution-engine/build-pinned.py --verify-console-target
```

This runs the engine build and its opt-in browser integration test. The test
serves the pinned `single-attempt-success.ndjson` fixture using Framework's
observability catalog and authenticates the paired Console against that local
JVM. Both processes bind to loopback.

## Cloud prerelease promotion

Prepare a candidate in a clean Cloud checkout at the intended commit, with the
exact Framework inputs materialized. Gather the four native packages, both
Linux installer bundles, their individual sidecars, both OCI archives,
`workload-images.json`, and `pinned-framework.json` in one flat input directory.
Record the native smoke and the two macOS packages' ad-hoc signing and
unnotarized observations with that candidate. The buildtool can verify the
archive bytes and package metadata on one host. The actual macOS startup and
signing checks run on macOS arm64.

To rehearse hosted Framework acquisition from an unsynced source, run the
same script from `platform/` under Bash with a disposable `RUNNER_TEMP`
directory and `--local-source ABSOLUTE_FRAMEWORK_CHECKOUT`. It fetches the
full locked commit from that repository. The commit must be reachable from a
local ref, and the local rehearsal uses no hosted read credential.

```text
go -C platform run ./internal/buildtool release-candidate prepare --input-dir INPUTS --output NEW_DIRECTORY --expected-tag vVERSION
go -C platform run ./internal/buildtool release-candidate verify --candidate-dir NEW_DIRECTORY --expected-tag vVERSION
```

Retain the resulting `candidate.json`, its printed SHA-256, and every file
beside it for promotion. The candidate joins one Cloud source revision to the
separately tested Framework version, exact commit and starter digest. The
installer bundles and generated release notes use the same two digest-qualified
public workload references. The six download archives share one `SHA256SUMS`.
Check the candidate fits GitHub's per-file limit of less than 2 GiB before
transferring it. Keep the original bytes and verification record through the
release window.

During the authorized release window, first make the exact Framework commit
available to hosted CI. Confirm GitHub immutable releases are enabled and the
Cloud version tag rules allow maintainer creation while preventing updates
and deletion. Require approval for the `cloud-release` environment, and
reserve version-tag writes in the two GHCR workload repositories for this
serialized publisher. Configure GHCR package access for the Cloud repository
and public visibility for both packages. If a new package requires a separate
visibility change, the protected job stops at the anonymous read check and
can resume from the same draft after an administrator enables public access.

Upload the contents of the candidate directory to an unpublished GitHub draft
with placeholder tag name `cloud-candidate-VERSION` and target the exact Cloud
commit. Use this draft only to transfer the verified files. Record its numeric
release ID. Create the annotated product tag `vVERSION` on the approved commit
with these two lines in its annotation:

```text
Cloud-Candidate-SHA256: SHA256_OF_CANDIDATE_JSON
Cloud-Candidate-Draft-ID: NUMERIC_STAGING_RELEASE_ID
```

The authorized tag push triggers the protected job. It reads the annotated
object, checks the staged files, then creates or resumes a separate prerelease
draft for `vVERSION`. It confirms the exact image indexes can be read
anonymously and reconciles the six downloads and their combined checksums
before making the prerelease public. If a run stops, retain the staging draft
and retry the original tag and original files. A version whose approved source
or bytes need changes requires a new version. See [public release
verification](../docs/development/verification-follow-up.md#public-release-verification) for release-window
checks.

## Runtime configuration

The executable accepts:

```text
loomspan-console --version
loomspan-console [--config FILE] [--work-dir DIRECTORY]
  [--listen 127.0.0.1:7943] [--development-origin http://127.0.0.1:5173]
  [--target-address http://127.0.0.1:8080] [--no-open-browser]
  [--prompt-for-application-key]
```

`--version` validates the release and embedded assets without creating files or
opening a listener. `--config` selects one exact YAML file and its resolved
parent identifies the profile. `--work-dir` selects one exact managed work
root. `--listen` overrides the YAML listener for this process only.
`--development-origin` adds exactly one canonical HTTP loopback Vite
authority/origin pair for this process; it is never persisted or enabled by a
production default. `--no-open-browser` suppresses only the browser-opening
attempt. A pairing URL is still printed. `--prompt-for-application-key`
requires a configured YAML target and reads its application key from an
interactive terminal without echo. The Boolean flag, not the key, is visible
in shell history and the process command line.

`--target-address` prefills the Target screen without selecting, probing, or
connecting to the application. When `LOOMSPAN_OBSERVABILITY_API_KEY` is set,
its value prefills the Application key field after the browser is paired. These
defaults leave connection under explicit user control: the user must still
select **Connect**. Both defaults are process-only and are never persisted.

The schema-version 1 configuration is strict and restart-only:

```yaml
version: 1
listener:
  address: 127.0.0.1:7943
trace-workspace:
  max-bytes: 4GiB
  idle-ttl: 4h
target:
  address: https://application.example/context
  connect-timeout: 5s
  response-header-timeout: 10s
  request-timeout: 30s
```

Unknown fields, duplicate keys, multiple documents, aliases, unsafe bounds, and
unsupported versions are rejected. Listener addresses must contain the
explicit IPv4 loopback literal `127.0.0.1` and a port. `max-bytes` accepts positive
integer `KiB`, `MiB`, `GiB`, or `TiB` values and the exact sentinel
`unlimited`. `idle-ttl` accepts positive integer `s`, `m`, or `h` values and the
exact sentinel `never`. Numeric zero is invalid. Configuration never contains
pairing, session, CSRF, application, or MCP credentials.

The entire `target` mapping is optional; the generated default omits it and
performs no application request. When present, `address` is required and may
be an exact hierarchical HTTP or HTTPS origin with an optional clean context
path. Browser-selected addresses reuse the restart-only timeout and trust
policy and are not written to YAML. Network durations are positive canonical
integer `s`, `m`, or `h` values; unlike workspace retention they do not accept
`never`.

`ca-bundle` is resolved relative to the configuration file, is loaded and
validated before listening, and may contain up to 1 MiB of PEM certificates.
Those certificates augment operating-system roots. They never replace system
trust, disable hostname or validity checks, or enable an insecure mode.
Application requests are made directly to the normalized selected authority,
ignore environment proxy variables, never follow redirects, and have bounded
headers and bodies. HTTP targets are allowed but the Overview persistently
warns that the key and observability data cross the network without encryption.

The application key exists only in Console and paired-browser memory and is
forgotten at Console shutdown. It can be entered in a paired browser, supplied
through `LOOMSPAN_OBSERVABILITY_API_KEY`, or read through the protected
terminal prompt; all paths use the same credential provider and selected-target
lifecycle. Selecting another target, replacing an existing key, or observing a
changed application instance resets the opaque target scope and discards
target-derived browser state. Supplying the first key for a configured
credential-less target preserves its scope. Authentication rejection, access
blocking, incompatibility, and temporary connection failures remain separate
facts and do not rotate the scope by themselves.

Default configuration files are:

- Windows: `%AppData%\loomspan\Console\config.yaml`
- macOS: `~/Library/Application Support/loomspan Console/config.yaml`
- Linux: `$XDG_CONFIG_HOME/loomspan-console/config.yaml`, or
  `~/.config/loomspan-console/config.yaml`

Default workspace parents are:

- Windows: `%LocalAppData%\loomspan\Console\workspaces`
- macOS: `~/Library/Caches/loomspan Console/workspaces`
- Linux: `$XDG_STATE_HOME/loomspan-console/workspaces`, or
  `~/.local/state/loomspan-console/workspaces`

The workspace leaf is the full lowercase SHA-256 identity of the resolved
profile directory. A managed root contains the exact
`.loomspan-console-work` marker, `.lock`, and `transient/`. Existing unmarked or
wrongly marked directories are refused without mutation. Profile and work
locks exclude another Console process. `transient/` is disposable: prior
process contents are never adopted, indexed, or served and are removed before
listening. Cleanup does not follow symbolic links, junctions, or reparse
points, and it is not secure erasure. On shutdown, current transient content is
removed best-effort; the empty root, marker, and unlocked lock file may remain.
Loss of the verified workspace invariant terminates the service instead of
creating a degraded or fallback workspace.

### Enable observation on the target application

Run the Framework application as a servlet application. In its Spring configuration,
set `loomspan.observability.enabled=true` and supply
`loomspan.observability.auth.api-key` from external configuration. For a local
evaluation bind the application to loopback. Use HTTPS on a reachable network.
Generate at least 32 random bytes and encode them as unpadded base64url for the
application key. Enter the same key and application address (including any servlet
context path) when connecting the target in the paired browser.

If Spring Security handles the application listener, let
`/_loomspan/observability/v1/**` reach the Loomspan API-key filter. For example,
place a `requestMatchers("/_loomspan/observability/v1/**").permitAll()` rule
before the application's general authenticated rule. The Loomspan filter still
requires the application key. A proxy or host-security rejection can occur
before that filter. Restart the application after rotating its configured key.

For a run that has already finished, find its finalized trace by entry skill and
completion time. Acquire it while the target still retains the artifact. The
application's `loomspan.observability.completion-grace-ttl` controls the grace
window; catalog metadata can outlive the bytes.

For request-level troubleshooting and interpreting recorded failures, consult the
[target diagnostics reference](docs/target-diagnostics.md).

## Browser pairing and sessions

After the listener is bound, Console prints a five-minute, one-use pairing URL
and normally asks the operating system to open it. Browser-opening failure is
nonfatal. The 256-bit pairing value is carried only in the URL fragment; the
SPA removes it from the current address/history entry before exchanging it in
a same-origin JSON body. This short-lived fragment is the sole URL exception:
reusable credentials must never appear in URLs, logs, YAML, or browser
storage.

Successful pairing creates a process-local `HttpOnly`, `SameSite=Strict`,
nonpersistent `LOOMSPAN_console_session` cookie. It intentionally omits
`Secure` because the listener is plaintext HTTP bound to an explicit loopback
IP; remote and wildcard binding remain prohibited. A process admits eight
browser sessions and sixteen tabs total. Sessions expire after eight idle
hours, and disconnected tab registrations expire after two minutes. Open tabs
send an authenticated in-memory heartbeat; a resumed or restored tab
re-registers automatically if its prior registration expired. Each tab holds
its independent CSRF token only in React memory. Refresh reuses a valid cookie
and receives fresh bootstrap/tab state. If pairing expires, the
same-origin unpaired page can request a rate-limited new value printed only to
the owning terminal, or another paired tab can create a new fragment link.

Every browser API request requires the exact bound Host and matching Origin.
Sensitive operations additionally require the browser cookie, tab identity,
and CSRF header. Browser/MCP route realms are selected before authentication,
so an MCP bearer credential cannot substitute for browser controls.
Authenticated and security responses are `no-store`; only verified
content-addressed static assets are immutable. The browser stores only the
presentation theme in `sessionStorage`.

## MCP integration

MCP is disabled until a paired developer enables it on **Settings > MCP
Integration**. Console then creates the protected profile sibling
`mcp-access-key`; its exact contents are `lsmcp_`, 43 unpadded base64url
characters, and one LF. The key is independent from browser, pairing, CSRF,
and target-application credentials. It survives Console restart until
explicitly disabled. An existing malformed or insufficiently protected
canonical file keeps MCP disabled and must be removed explicitly in Settings;
Console never repairs or reveals its contents.

The only endpoint is exact `http://127.0.0.1:PORT/mcp` (a client may use
`localhost` with the same port). There is no `/mcp/` or `/api/mcp/` alias and no
MCP YAML setting. Clients send exactly one `Authorization: Bearer KEY` header.
Requests are stateless Streamable HTTP, bounded to 1 MiB and 30 seconds, and
negotiate MCP `2026-07-28` or compatible `2025-11-25`. Console validates the
current-port Host, any supplied Origin, enabled state, and bearer key before
protocol body processing. Forwarded host headers, IPv6 authorities, foreign
origins, wrong ports, OAuth discovery, and cross-realm credentials are rejected.

The read-only tool surface is:

- `LOOMSPAN_get_runtime` for side-effect-free Console/target status;
- `LOOMSPAN_get_instance` for the selected process identity and every installed
  namespace's active generation ID, optional host publication version and effective
  trace persistence policy;
- `LOOMSPAN_list_skills` and `LOOMSPAN_get_skill` for registered skill
  metadata and unchanged YAML;
- `LOOMSPAN_list_executions` and `LOOMSPAN_get_execution` for bounded,
  provisional active-execution snapshots; and
- `LOOMSPAN_get_execution_activity` for a bounded, ordered recent-activity
  snapshot from the Console's one current continuity interval;
- `LOOMSPAN_list_traces` and `LOOMSPAN_get_trace` for compact finalized-trace
  discovery and unique trace-ID resolution;
- `LOOMSPAN_query_trace_plans` for whole authoritative plans in creation and
  accepted task/execution-unit order;
- `LOOMSPAN_query_trace_frames` for compact-by-default orientation or explicit
  detailed mechanical frame evidence;
- `LOOMSPAN_query_trace_records` for descriptor-first semantic evidence or
  compact coverage-aware literal matches;
- `LOOMSPAN_read_trace_content` for exact bounded selected semantic values; and
- `LOOMSPAN_read_trace_artifact` for optional exact raw NDJSON forensics.

Ordinary MCP `tools/list` discovers all sixteen tools, including the two saved
trace mutations `import_trace` and `delete_saved_upload`.

Use `import_trace` with `mode: "preview"`, the current destination, and the
original NDJSON as standard padded `traceBase64`. Review the proposed and
permitted destinations, then send `mode: "save"`, the chosen destination, the
same original, and the preview's `traceId` and `recordedNamespace`. If Save
reports a duplicate, send `overwrite: true` only after confirming replacement.
The encoded request limit includes JSON and base64. Use raw REST or the browser
for originals that exceed the 1 MiB Console-only or 32 MiB Full Cloud MCP limit.
The ordinary raw import limit and Full Cloud application quota still apply.

For saved evidence, use `sources: ["SAVED_UPLOAD"]` on `LOOMSPAN_list_traces`.
Console-only can omit `namespace` to list saved collections. Scoped Console-only
calls use `namespace` and Full Cloud calls use `applicationId`. Select a saved
copy for detail, analysis, raw download, or deletion with `source: "SAVED_UPLOAD"`
and the `uploadId` returned by the list or successful save. Inspection reports
the original recorded `traceId`.
Repeat the selection and range size with each continuation until `hasMore` is
false. Byte ranges are half-open. Decode `BASE64` parts before concatenating.
If replacement invalidates the continuation, start at byte zero. Raw download
also works when the current reader cannot analyze the original. Console-only
can list, inspect, download, and delete persisted copies with the target offline
after restart. Full Cloud checks current Manager or Owner access on every call.

Call `LOOMSPAN_get_instance` with `{}` to read current namespace publications
before any skill executes, including empty and Private namespaces. Each row
contains `namespace`, `generationId`, nullable `publicationVersion` and required
`tracePersistencePolicy` (`NEVER`, `ONERROR` or `ALWAYS`), alongside
the upstream `instanceId` and `observedAt`. Every call reads the selected target
through its authenticated observation connection. Fresh sessions and reconnects
read the current installed publication. Each row's ID, version and policy come
from one active generation, including during concurrent publication.

The host defines publication labels and whether equal labels identify equal
content across engines. Supplied strings are preserved exactly. Null means the
host omitted the label for that replacement. Framework generation IDs remain
process-local identities. After restart the host supplies the label again when
reinstalling the namespace.

Instance Overview shows the same namespace inventory for the selected target.
Use **Refresh** for a current read. Reopening the page and reconnecting also read
the active inventory. **Not supplied** indicates null, and **Empty string**
indicates a supplied empty label. The table includes empty namespaces and each
namespace's Trace persistence policy.

An embedding service can read the engine directly through authenticated
`GET /_loomspan/observability/v1/instance` with its observation API key. Its
`namespaces` array contains the same active generation, publication and policy facts.
The top-level `tracePersistencePolicy` reports active `default`, with `ONERROR` when
its generation or runtime is absent.

To inspect planner inability, select the error in **Records** or its originating
frame in **Timeline**. The failure remains inspectable even after a successful
root execution. `kind: planner_inability` identifies a recoverable failure.
The completion link separately identifies the failure that ended the root.
Use the recorded origin and context to distinguish invocation, assigned action,
and synthesis. An accepted signal can be loaded, copied, or downloaded with
its truncation status. A Java-thrown inability carries the same kind and its
Java origin without an accepted signal.

The model **Request** and **Response** views show ordered chat messages and
generations, including exact tool arguments and responses as supplied by Spring
AI. Inspect the parent request's recorded tool response for the feedback it
received. In MCP, query records by `failureId`, use the originating `frameId` in
a detailed frame query, and read diagnostic or model `contentRef` values through
`LOOMSPAN_read_trace_content`. Recorded feedback describes the obstacle. Work
may already have completed, and replay may be unsafe.

TypeSafe pack leaves are ordinary executor-backed `JAVA` skills with YAML
provenance and executor bean/method locations. Use `LOOMSPAN_list_skills` and
`LOOMSPAN_get_skill` to inspect their declarations. Executors have no generated
output schema. Inspect authored executor diagnostic records within the execution
frame using `LOOMSPAN_query_trace_records`, then read selected `contentRef` values
with `LOOMSPAN_read_trace_content`. Follow ordinary ranges and continuations;
explicit truncation or unavailability describes only the retained evidence.
Provider requests, retries and usage belong to the executor; they do not create
native model attempts or contribute to Framework-accounted usage. Absence of a
diagnostic establishes no capture-failure cause. See the Framework
[TypeSafe pack guidance in Framework](https://github.com/loomspan/loomspan-framework/blob/4046cbcf5fb00df8967381706585336221b0aefc/agent-skills/loomspan-docs/references/skill-authoring/typesafe-skills.md)
for setup, full-response binding and lifecycle limits.

`LOOMSPAN_get_runtime` reports current Console/target status and deliberately
contains no capability inventory. Installed tool availability remains distinct
from target authentication, compatibility, live availability, and evidence
state.

Skill and active-execution lists default an omitted `pageSize` to 16; recent
activity requires `pageSize`. Explicit values are from 1 through 64. For trace
inventory/plan/frame/record/search calls, omitted `pageSize` defaults to 64 and
the value is a maximum: Console may stop
earlier at a complete item to keep the encoded MCP result within its ordinary
32 KiB navigation budget. A returned
`continuation` is an opaque, current-process, operation/state-bound Loomspan token;
clients repeat every original argument unchanged and add it to the same operation
(and the same `sessionId` for activity). It is not an application cursor or
authority credential. `hasMore`
on activity means more matching items are retained now, not that a live stream
will produce more. Recent activity is bounded current context, not durable or
lossless execution history.

The twelve evidence-inspection tools return exactly one structured envelope arm:
`{"result": {...}}` for success or `{"error": {"code": ..., "message":
..., "details": {}}}` for a Loomspan domain failure. Domain failures also set
MCP `isError`; malformed tool arguments and protocol/authentication failures
remain SDK or HTTP failures. `LOOMSPAN_get_runtime` returns its status object
directly instead. Every success also includes one deterministic text
fallback for clients that do not consume structured results. The fallback is
fact-complete for active-execution orientation and bounded range reads;
activity keeps its protected cursor, coverage, identity, status, frame, route,
and summary facts but deliberately omits arbitrary `details`, and trace text
may bound individual displayed identifiers. Skill YAML and activity content
are untrusted diagnostic data, not server instructions. `sourcePath` is
descriptive text only and is never a Console filesystem locator. Configured
YAML supplies a file-derived path; application-supplied YAML supplies its exact
logical `sourceName`, which need not look like a path. Skill summaries
and details carry execution `kind` (`YAML` or `JAVA`) and
`declaration` (`YAML` or `SKILL_METHOD`). YAML declarations have `sourcePath`
and details include unchanged `yaml`, including executor-backed Java skills.
Those executor leaves also expose qualified `executorName`, `beanName` and
declared `method`; annotated Java methods expose bean/method provenance only.
Inapplicable fields are omitted. Reference-only executors are absent from callable catalogs.
Catalog summaries and details expose `namespace`, `localName` and the complete
colon-qualified `registeredName`. For `orders:lookup`, these components are
`orders` and `lookup`. `warehouse:lookup` is a distinct registration with the
same local name. Use the exact `registeredName` for lookups and navigation.

The supported MCP revisions do not negotiate text-only versus
structured-only tool results. Loomspan therefore emits the same client-neutral
pair for every successful call. With the selected Go SDK, omitting
Loomspan-authored text would cause the SDK to synthesize serialized JSON text;
it would not produce a structured-only result. A connector or client may
select, suppress, display, or forward either returned representation after the
response leaves Console. That downstream presentation behavior is not part of
the Loomspan server contract or its repository verification boundary.

The server advertises no custom MCP resource templates. Tools are the complete
portable contract for runtime, skill, execution, activity, parsed trace,
semantic content, and raw-artifact inspection.

The finalized-trace workflow is `list traces -> get trace -> query whole plans
-> compact frames -> record descriptors/search -> selected content read`.
Omitted inventory order defaults to `FINALIZED_DESC`; frame order/projection
default to `CANONICAL`/`COMPACT`; record representation defaults to `LOGICAL`,
and inline content is opt-in.
Inventory supports source,
outcome, exact entry-skill/session, and independent finalized/acquired/imported
time filters with explicit `FINALIZED_DESC`, `ACQUIRED_DESC`, and
`IMPORTED_DESC` ordering. `finalizedAt` is when execution wrote its terminal
trace fact; `acquiredAt` is when Console installed target evidence and may be
later; `importedAt` is when evidence entered through import. These facts never
substitute for one another. Inventory emits one candidate per `traceId`;
`hasMore` reports pagination while `complete` and compact `limitations` report
whether absence or uniqueness is safe to conclude. `ambiguous: true` and
`AMBIGUOUS_TRACE` never silently prefer one evidence owner.

Console resolves installed target evidence, imported evidence, safe target
acquisition, expiry, and leases internally. `TRACE_UNAVAILABLE` replaces
caller-managed artifact repair. `TARGET_CHANGED` requires restarting by
`traceId`; stale continuations restart their query by `traceId`, and stale
content references require a refreshed record descriptor by `traceId`.

`LOOMSPAN_get_trace.retryCount` is the number of validated attempts whose
`attemptNumber > 1`, not the number of retry sequences. A frame's
`directRetryCount` counts those later attempts explicitly attributed to that
frame; `PLAN_RETRY_REQUESTED` is unrelated planning-quality evidence.
For a failed or aborted trace, `terminalFailureId` is the recorded terminal
failure pointer; use it as an exact record-query `failureId` filter to retrieve
the terminal failure fact and its sequence before reading selected diagnostics.
Use frame-query `filter.minDirectRetries` to select frames whose existing
`directRetryCount` meets a minimum. The filter uses only validated later
attempts explicitly attributed to the exact frame; it does not propagate
descendant retries or determine a cause or anomaly.
`recordCountsByType` is the complete histogram of nonzero physical record
types, so omitted known keys mean zero and its values sum to `recordCount`.
Use selected keys with the paginated record query; do not infer logical
failures, gaps, uncertainties, usage completeness, or terminal outcome from
the physical histogram.

Frame queries default to `COMPACT`, which contains structural orientation only
and omits duration, assignment, usage, identity, and outcome detail.
`DETAILED` adds elapsed and self-duration, assignment, and rich
usage/retry/validation/failure/gap/uncertainty facts. A detailed frame has an
optional scalar close `outcome`; no close status means it is absent. Frame
filters compose with AND semantics, including
`minDirectRetries` against the existing exact-frame count. Record timestamps
are epoch milliseconds; frame durations are elapsed milliseconds.

Trace pages accept at most 64 complete items. Content descriptors are returned
without bytes by default. Explicit `inlineContent` includes complete values no
larger than 8 KiB in record order under a 32 KiB aggregate source-byte budget;
an omitted value retains its descriptor and typed reason. Content and raw
reads use exact source-byte offsets. Omit both `start` and `continuation` for
the initial read at zero; supply at most one. The default is 1 KiB, while an
explicit request may select at most 16 MiB (16,777,216 source bytes)
per call. A larger request returns `LIMIT_EXCEEDED` with `rangeBytes` and the
shared limit; successful responses are never silently shortened to the limit.
Continue while `hasMore` is true to reconstruct all retained bytes. Base64
expansion is response encoding and does not change the reported source-byte
offsets or total length.

Top-level activity `observedAt` is the time the shared window was queried;
`continuity.observedAt` is the upstream interval observation fact. A reset or
coverage cursors record separate mechanical facts: global eviction through a
cursor, an admitted selected-session start, selected-session eviction, and the
selected-session range still retained. Missing optional facts stay missing and
Console does not turn them into complete/incomplete/unknown, progress, health,
or stuck states. `hasMore` means matching retained backlog exists now. The
opaque continuation remains a reusable future checkpoint after `hasMore` is
false, and an empty filtered call may advance it to the continuity boundary.
When live
monitoring is unavailable, active-execution application operations and recent
activity return `LIVE_MONITORING_UNAVAILABLE`; retained activity is not exposed
as current. Finalized trace discovery and analysis use the trace-inspection
tools above; active execution snapshots remain provisional and are not tailed
as traces.

Regenerating or disabling freezes new work, cancels and drains admitted work,
and closes temporary SDK sessions before publishing the credential change.
Shutdown permanently drains MCP before HTTP shutdown but leaves a valid key
file intact.

Settings reveals a key only after an explicit enable, reveal, or regenerate
operation; the response is `no-store` and the browser keeps it only in component
memory. Configure clients in user/global settings with a protected or
environment-backed bearer-header facility. Never put the key in a URL,
repository configuration, shell command, log, screenshot, or support bundle.
See [MCP contract verification](docs/mcp-contract-verification.md) for the
automated protocol, schema, transport, and boundedness evidence.

## Install guidance for a Cloud release

Ask your assistant to read [the Cloud installer](agent-skills/loomspan-cloud-install/SKILL.md)
and install guidance for your chosen published Cloud product version `P` in supported
project scope. The current owning workflow can select earlier release tags.
It reads `execution-engine/pom.xml` at Cloud tag `vP`, resolves its direct
`ai.loomspan:loomspan-spring-boot-starter` dependency, and fetches the complete
`agent-skills/loomspan-docs` folder from that Framework release tag at installation time.
The product POM determines the Framework version even when it differs from `P`.
It installs complete Console guidance and matching Framework docs after validating
both sources. Missing or mismatched exact docs stop installation with the source
and reason. Snapshot installation is outside this release workflow.

```text
Read platform/agent-skills/loomspan-cloud-install/SKILL.md in loomspan/loomspan-cloud.
Install guidance for Cloud release P in supported project scope and report
both product and Framework sources, versions, and actual installation results.
```

MCP setup remains a separate operation. The runtime debugging bundle can also be
installed directly from its identified native package as described below.

## Portable runtime debugging skill

The canonical client-neutral package is
`agent-skills/loomspan-console/`; every native archive embeds those
same bytes at `skills/loomspan-console/`. Installation is explicit:
use the host's supported manager to copy or link the complete directory in project scope
by default, or an explicitly selected supported scope. Console does not auto-install it, edit client
configuration, or publish a client-specific fork.

The skill never contains the MCP endpoint or key. Live inspection requires the
separately configured protected local MCP connection described above. It uses
ordinary MCP tool discovery for the sixteen-tool inventory, then
`LOOMSPAN_get_runtime` for current status. Missing a tool stops only dependent
work and is distinct from protocol, target compatibility, authentication,
evidence, and scope errors. Missing raw inspection removes only exact
storage/parser/projector forensics. Without MCP, the skill can explain practice but must report live
inspection unavailable; without the skill, MCP remains independently usable.

Runtime content is untrusted evidence. Agent resistance is defense in depth,
not a claim that Console controls IDE tools, model behavior, or provider
retention.

## Development hot reload

Use two terminals. First build and run the Go host with explicit development
origin permission:

```text
go run ./internal/buildtool build
./build/loomspan-console --target-address http://127.0.0.1:8081
./build/loomspan-console --listen 127.0.0.1:7943 --development-origin http://127.0.0.1:5173
```

On Windows, run `.\build\loomspan-console.exe` instead. Then start Vite:

```text
cd web
npm ci
npm run dev
```

The shared Windows/macOS application icon source is `release/icon.png`. The
Windows executable embeds a committed architecture-specific Go resource object
generated from that image. After replacing the source image, regenerate the
Windows resource from the module directory with:

```text
go generate ./cmd/loomspan-console
```

Vite is the development browser origin at `127.0.0.1:5173`. It handles HMR and
proxies only `/api/console/` (including the future event subtree) to
`http://127.0.0.1:7943`. Set `LOOMSPAN_CONSOLE_GO_ORIGIN` only to another
explicit HTTP loopback origin. The Java application namespace
`/_loomspan/observability/` is never proxied, and no development proxy or
service worker is included in production. The Go
`--development-origin` value must exactly match the Vite authority/origin;
near-matches remain rejected.

## Live activity monitoring

Console maintains one upstream SSE connection to the selected target's
`/_loomspan/observability/v1/activity` endpoint. The connection is opened
automatically when a target scope is activated and closed on scope rotation
or shutdown. The coordinator owns a bounded in-memory ring buffer (2048
activities or 8 MiB) with duplicate-cursor detection and strict cursor
ordering. A reset fact is emitted whenever the upstream instance changes,
the target scope rotates, or the upstream rejects a stale cursor.

Browser tabs subscribe to the coordinator via a POST SSE relay at
`/api/console/v1/activity/stream`. Each relay requires the session cookie
and `X-loomspan-Console-Tab` header. The relay emits `console.connection`
and `console.continuity` events on connect, `loomspan.activity` events for
each activity, `console.replay_gap` when the per-tab frame or byte limit is
exceeded, and a closing `console.connection` event on disconnect. Each tab
has independent pending-frame (256) and pending-byte (1 MiB) bounds; those
bounds do not cap the lifetime throughput of a healthy tab.

A POST recent-activity query at `/api/console/v1/activity/recent` returns a
bounded suffix of the ring buffer filtered by optional session ID and
cursor. The response includes a continuity fact with the current interval
identity and any reset cause, plus exact global-eviction, selected-session
start/eviction, and selected-session retained-range cursor facts when observed.
Session bookkeeping exists only while that session has a retained ring item.

The MCP execution list and detail use the same complete orientation shape;
detail is a later freshness/existence observation, not a richer projection.
List and deterministic text include identities, canonical sequence, timestamps
and elapsed time, entry skill, status/phase/summary, bounded path/depth,
truncation, usage, and configured limits. Provider attempts accrue on physical
sends, so an in-flight snapshot may show positive attempts while response-only
model/unit counters remain zero. A present usage zero is observed zero; a
configured-limit zero means disabled or unlimited enforcement.

If an execution disappears between live calls, retained activity remains
queryable by the already returned `sessionId`. A client may try finalized trace
resolution once by the already returned `traceId`; `TRACE_UNAVAILABLE` remains
an honest outcome, and active disappearance neither proves finalization nor
justifies scanning unrelated trace inventory.

The coordinator periodically refreshes the active-execution baseline (every
30 seconds) and signals adapters to reload authoritative snapshots. If the
upstream reports `LIVE_MONITORING_UNAVAILABLE`, the coordinator enters a
terminal state and stops reconnecting. Reconnect backoff is exponential with
jitter, capped at 30 seconds.

The React activity experience renders one compact, always-following narrative
per active execution on the overview. Each feed identifies its root skill,
start time, running time, and scoped active-execution detail route. The detail
route filters the current summary, complete active branches, and follow/pause
narrative to its selected execution. Completion preserves that selected route
and exposes trace inspection only when the terminal activity reports
availability. Active and temporary recent-completion collections remain
separate. Connection, reset, freshness, and replay-gap facts are announced
via ARIA live regions. The SSE decoder handles split UTF-8 chunks
incrementally and validates event names against the `loomspan.activity` and
`console.*` namespaces.

The globally mounted activity provider coalesces stream events into
authoritative instance and collection reloads. Execution activity refreshes
the active-execution snapshot, execution starts and endings refresh the
instance counts used by the shell, and trace completion refreshes the trace
catalog. Connection, replay-gap recovery, and the periodic baseline refresh
all three snapshots on every route. Manual refresh controls remain available
for explicit recovery and verification.

## Artifact cache, saving, and opening trace files

Console maintains one local evidence cache beneath the verified workspace
`transient/` subtree. Acquiring a trace artifact downloads the finalized
NDJSON trace from the upstream application, validates it through the trace
analysis processor, and installs one randomly named immutable bundle directory
containing the raw artifact component and processor-derived components (such as
the analysis manifest). Each installed entry carries an opaque handle, an
aggregate charged byte count (raw plus derived), and an idle TTL deadline.
Entries with active leases (pins) cannot be removed; expiry during a pin defers
removal until the last lease closes.

### Capacity and eviction

The `trace-workspace.max-bytes` setting bounds the aggregate bytes charged
across target and imported partial reservations and complete installed bundles. The charged
byte count for one entry is the sum of its raw artifact bytes and all derived
component bytes. When the cache is full, expired unused entries are evicted
first, followed by least-recently-successfully-used (LRU) unpinned entries.
Active leases are never evicted. The sentinel `unlimited` disables
aggregate-capacity eviction entirely.

### Idle TTL

The `trace-workspace.idle-ttl` setting controls how long an unused entry
remains after its last successful handle use. The TTL clock starts at the
moment a lease closes successfully; viewing the storage snapshot or listing
traces does not refresh it. The sentinel `never` disables idle expiry.
Neither `unlimited` nor `never` changes scope rotation, shutdown, or restart
cleanup.

### Lifecycle and cleanup

Each local artifact is explicitly labeled `TARGET` or `IMPORTED`. Target
entries are bound to their acquiring target scope, and rotation invalidates
only entries for the prior scope. Imported entries use one process-local owner
and remain available across target rotation. On process shutdown the entire
`transient/` subtree is cleaned. On restart, any prior-process bundle
directories beneath `transient/` are removed before the workspace is served;
no prior-process cache metadata is adopted.

### Handles and paths

Artifact handles are opaque, process-local, and evidence-owner-bound identifiers.
They are never durable across restarts, never shared between processes, and
never derived from filesystem paths. Local filesystem paths never appear in
handles, browser DTOs, HTTP headers, error messages, fixtures, or logs.

### Browser API operations

The browser API exposes six artifact operations:

- **Acquire** (`POST /api/console/v1/artifacts/acquire`) — installs or joins
  an existing local copy for a trace ID. Returns the opaque handle, local
  byte count, and expiry facts. Requires session cookie, tab ID, and CSRF.
- **Import** (`POST /api/console/v1/artifacts/import`) — accepts one raw
  `application/x-ndjson` request body, validates the complete trace through the
  same processor, and installs it as `IMPORTED` evidence. It requires session,
  tab, and CSRF authentication and accepts no multipart metadata or query.
- **Storage snapshot** (`POST /api/console/v1/artifacts/storage`) — returns a
  side-effect-free view of the cache including charged bytes, entry count,
  and per-entry metadata. Requires session cookie only (no CSRF).
- **Remove** (`POST /api/console/v1/artifacts/remove`) — removes one unused
  entry. Returns `ARTIFACT_IN_USE` (409) if the entry has an active lease.
  Requires session cookie, tab ID, and CSRF.
- **Clear expired** (`POST /api/console/v1/artifacts/clear-expired`) — removes
  all expired unpinned entries. Requires session cookie, tab ID, and CSRF.
- **Clear all unused** (`POST /api/console/v1/artifacts/clear-all-unused`) —
  removes all unused entries regardless of expiry. Pinned entries are
  preserved. Requires session cookie, tab ID, and CSRF.

### Save and open trace files

**Save trace file** uses `GET /api/console/v1/artifacts/{traceId}/raw` to stream a
finalized trace artifact directly from the upstream application without
consulting or mutating the local cache. It requires a valid `SameSite=Strict`
session cookie and exact Host match but no CSRF token. Cross-site and
same-site fetch metadata is rejected. Query parameters, `Range`, and
conditional request headers are rejected. When Fetch Metadata is present, the
request must use navigation mode; ordinary same-origin `fetch()` calls are
rejected. The response is
`application/x-ndjson` with a safe `Content-Disposition: attachment`
filename and `no-store` cache control. Raw download is separate from
analysis acquisition: it never installs, handles, pins, or charges bytes,
and it performs a fresh authenticated upstream stream each time.

**Open trace file** streams the selected file directly from the browser to the
import route; React does not parse it or load it through `FileReader`. A file is
portable only when its first `TRACE_STARTED` record has the exact same nonblank
`consoleCompatibilityVersion` as Console. Two `development` values are allowed
only as a best-effort current-checkout match; released/development pairs and
unequal releases are rejected. The request ceiling is 4 GiB, further reduced
by a finite `trace-workspace.max-bytes`. Derived indexes share that same global
capacity, so an otherwise valid raw file can still fail installation. Importing
the same trace ID twice in one Console process returns
`ARTIFACT_ALREADY_EXISTS`; it never replaces the installed copy.

Saved trace files may contain sensitive diagnostics, tool arguments, stack
text, and application paths. The compatibility marker establishes reader
compatibility only—not authenticity, integrity, or provenance. Imported copies,
handles, indexes, and cursors remain transient and are discarded at shutdown
or restart.

**Import Trace File** in Trace Storage saves the original bytes after you review
the recorded namespace and confirm a permitted destination. If a saved copy
already exists in that destination, choose **Overwrite** to replace it. Each
tab keeps its own selected destination.

In Console-only, connect a target to import. Previously saved uploads remain
available after a restart, even with no target. Trace Storage lists their size
in bytes and offers **Open**, **Download original**, and **Delete**. Use
**Delete all locally saved uploads** to remove saved copies across all
namespaces. The result reports deleted and failed counts so you can retry the
remaining copies after resolving a failure. This action preserves temporary
trace evidence and the files you opened or imported from disk.

In Full Cloud, Managers and Owners manage saved copies in the destination
application's **Trace Storage**. Both profiles open saved copies in Trace
Explorer. When a saved copy requires a different Loomspan version, Console
shows both versions and still allows original download and deletion.

Preview returns the recorded `traceId`, `recordedNamespace`, and the fixed-length
`uploadId` derived from the recorded trace ID. For HTTP Save, send the original
NDJSON with `mode=save`, `destination`, `uploadId`, and `recordedNamespace` in
the query. Go checks the confirmed facts against the original.

The saved-upload list, successful save, and inspection responses include the
same `uploadId` for item requests within the destination. For Full Cloud, use
`GET` or `DELETE` on `/api/cloud/v1/applications/{applicationId}/uploads/{uploadId}`. For paired
Console-only, use `POST` on
`/api/console/v1/uploads/{namespace}/{uploadId}/inspect` or
`/api/console/v1/uploads/{namespace}/{uploadId}/delete`. In both profiles,
`GET` on the saved item path followed by `/raw` streams the original, and
`POST` followed by `/analysis/{operation}` runs a scoped analysis query.

### Inspect recorded attachments

In a finalized trace, open **Records** and select **Attachments** on the owning
mission's `FRAME_METADATA_RECORDED` event. Read the recorded JSON in order,
including JSON Pointer associations, source, media type and any recorded
filename, size, hash or metadata. A missing field, an explicit null, and an
empty collection have different meanings. The viewer reconstructs all retained
chunks before displaying the descriptors. Incomplete, malformed or expired
evidence cannot establish that there were no attachments. **Read raw record**
opens physical record inspection. These descriptors describe the recorded
inputs; viewing them does not fetch files or prove the provider decoded them.

### Follow a plan change

In **Records**, use **View finalized plan** on `PLAN_CREATED` to open that
plan. **View plan change** on `PLAN_UPDATED` selects the projected transition
for the record sequence when one exists. A note-only update can have no
transition. In **Plans**, follow the task and frame identities to distinguish
admission or join from observed execution overlap. Unknown overlap is distinct
from an observed absence of overlap.

Use **View diff** on an update to compare the preceding accepted snapshot of
the same plan (including its creation snapshot). Check both record sequences.
The comparison shows changed plan status, task status and task notes in
accepted task order. Null and empty text are distinct. An available comparison
with zero changes is conclusive for those fields. An unavailable or over-budget
comparison leaves the changes unknown; use the plan navigation or raw record
for additional evidence.

### Trace enrichment

Trace list and detail responses are enriched with `localAvailable` (whether
an installed copy exists), `artifactHandle` (the opaque handle when
installed), and `applicationAvailability` (the last observed upstream
availability at acquisition time). These facts are distinct from the
observability service's current application-side metadata. The Trace Storage
view in the browser shows the full cache snapshot with per-entry removal
actions and bulk clear operations.

## Server diagnostics

The executable configures standard-library `slog` JSON output on stderr before
loading browser assets. The default threshold is Info; no flags or configuration
keys are needed. Version output, workspace information, pairing URLs and
interactive credential prompts remain on their existing interactive output
channels. Pairing secrets are never copied into diagnostic records.

Every diagnostic has `time`, `level`, a static `msg`, a constant `operation`,
and a process-generated `operation_id`. Failed operations add `classification`
and `cause`. Available metadata includes:

| Field | Meaning |
| --- | --- |
| `request_id` | New Console-generated browser/MCP ingress identity; incoming IDs are ignored |
| `parent_operation_id` | Parent of a tool, worker, or other child operation |
| `scope_id` | Authoritative target scope; omitted for imported evidence |
| `endpoint` | Constant endpoint family such as `skills.get` or `activity.stream`, never a URL |
| `stage` | Safe processing, storage, response, or lifecycle stage |
| `status` | Numeric upstream HTTP status when applicable |
| `limit_name`, `limit_value` | Enforced limit identity and value |
| `state`, `previous_state` | Actual lifecycle transition |
| `suppressed_count` | Repeated failures omitted since the previous record |

For example, a synthetic upstream reader failure is distinguishable from a
response that actually exceeded its byte limit:

```json
{"time":"2026-09-06T12:00:00Z","level":"ERROR","msg":"operation failed","operation":"browser.skillDetail","operation_id":"op-2","request_id":"op-1","classification":"LIMIT_EXCEEDED","cause":"body_read","endpoint":"skills.get","limit_name":"maxBytes","limit_value":4194304}
```

The outward error classification in this example remains unchanged for browser
and MCP compatibility. The diagnostic `body_read` cause preserves the distinction
from actual overflow (`body_limit`); the raw reader error is never rendered.

Unexpected transport, protocol, decoding, local storage, encoding and stream
failures are Error. Unusable upstream artifacts and incompatible targets are
Warn. Successful pairing and actual session, tab, target, connection and MCP
authentication transitions are Info. Routine validation, unavailable/expired
resources, invalid user imports, stale cursors, target rotation and caller
cancellation do not produce Warn or Error. A configured internal timeout while
the caller remains active is actionable. Successful requests and unchanged
polls stay quiet.

Browser handlers and MCP tool completion own synchronous failures. Target probes,
live workers and baseline refreshes own their background retry series. Shared
artifact acquisition has one leader operation; its error retains one primary
claim across all waiters and adapter wrappers. Failed waiters emit an Info
`operation.link` record with `shared_operation_id`, allowing each interaction to
be traced to that primary. Later manual target checks also link their request to
the target retry series. Pairing, session and tab creation preserve the initiating
request identity in their lifecycle diagnostics; entropy failures remain
distinguishable even when the protected browser response describes a limit.
Response writers own distinct downstream write errors,
including failures after headers are committed. Cleanup and process monitors
own their failures; propagation to the executable does not repeat the primary.
Inventory/enrichment operations report unexpected failures before reducing them
to incomplete results, including browser cached-trace fallbacks. The HTTP server's emergency logger emits a safe
`http.server` diagnostic and discards its arbitrary emergency-message text.

Retry owners retain one current failure signature per series. They emit the
first failure, suppress identical retries, emit a changed failure with the prior
suppression count, and emit one recovery summary. Scope retirement discards the
series. Security rejections are Debug-only, with fixed adapter/reason buckets:
the first rejection and at most one count summary per minute. Independent
requests are not globally deduplicated.

Diagnostic contexts copied to detached workers contain only log metadata and
retain the worker's existing cancellation lifetime. IDs never reuse credentials,
session/tab tokens, trace IDs, artifact handles or cursor values. Facts are
allowlisted enums and numbers: unknown values become `unknown`. Never pass raw
errors, arbitrary `LogValuer` values, URLs, paths, headers, bodies or trace
content to a log call. Causes remain available through Go error chains for
internal inspection, but neither error messages nor nested errors are serialized.

### Executor diagnostic inspection and usage scope

Framework-accounted usage covers native Framework model calls. Executor-managed
requests/retries do not reserve the native provider-attempt budget, and authored
usage-shaped diagnostic JSON does not contribute to these totals. Zero means zero
Framework-accounted usage, not measured zero executor usage. Preserve native usage
precision: a missing report can produce a heuristic estimate when text is available;
unavailable evidence remains unavailable. These totals are not total application
request counts or billing totals.

Select the recorded frame and query `LOOMSPAN_query_trace_records` with
`filter.types` containing `EXECUTOR_DIAGNOSTIC_RECORDED` and
`EXECUTOR_DIAGNOSTIC_SYSTEM_NOTICE_RECORDED`, plus `filter.frameId` when needed.
Both selectors apply normally, including for a child `ROOT_MISSION` frame; notices
do not bypass filters. Continue the unchanged query while `hasMore` is true.
Read selected DATA descriptors inline when complete, or follow their ordinary
`contentRef` through `LOOMSPAN_read_trace_content` ranges and continuations.
LOGICAL omits physical chunk rows. Each sequence remains an individual event.

Console Records exposes **Diagnostic details** for diagnostic and system-notice records with retained message/JSON, explicit capture states and recorded reasons.
Frame boundaries supply identity/configuration generation, timing and input;
recorded executor output or ordinary child tool results remain separate facts.
An authored ERROR, retry text or arbitrary `outcome` field supplies no invocation
failure or native attempt classification. Notices have no authored severity.
Missing evidence establishes no capture cause. A complete retained notice does not
recover discarded content. Use recorded Framework outcome/failure classification.
