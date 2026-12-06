# Cloud Console downstream consumer cutover testing plan

## Change Summary

Verify the direct migration of the support-triage example using exact local Framework and Cloud identities, including actual Console diagnostics against a trace the migrated example emits. Verify the new Sidecar skill acquisition and the downstream link inventory. Prove the ticket-only Extensions patch passes on its own and that the combined worktree preserves the developer's independently pending changes. [Implementation plan](PR-2.5.15-redirect-downstream-consumers.md) · [Ticket](../tickets/PR-2.5.15-redirect-downstream-consumers.md)

## Impacted Areas and Risks

| Category | Risk | Planned evidence |
| --- | --- | --- |
| Real starter API and publication | Old Java calling forms or rejected connection fields fail before diagnostics | Current-object Maven install, example invocation, namespace and local arguments, planner authorization header via explicit variable resolution |
| Trace fidelity | A fixture changes an identity in the wrong protocol or edits the emitted trace | Current provider response encoding and planner task fixture, exact retained bytes imported in the ordinary Console flow, browser and MCP comparisons |
| Version identity | The snapshot string could identify different producer bytes or the product version is inferred from Framework | Exact object and installed starter hash, canonical Go executable hash and metadata, explicit expected Cloud product and Framework checks |
| Overlapping changes | Tested outputs or staged source inadvertently include the developer's additions | Test the candidate and combined copies separately, fingerprint both, and verify the staged projection of the clean patch before commit |
| Consumer distribution | Link reverts to retired Framework tree, Windows line endings alter the skill, or unrelated identities change | Separate skill add and frozen restore from the current Cloud object, Git-blob comparisons and full lock comparison except the Console entry, exact local URLs checked |

## Existing Coverage and Environment Constraints

- Existing Maven `console` profile starts `ConsoleProcess` through `ConsoleConsumerTest`. Read the actual Surefire report; ordinary Maven skips that class by design. Existing regular tests exercise `TypeSafeConsumerTest`, `CompositionConsumerTest`, `PublicationConsumerTest`, `LifecycleConsumerTest`, `AccountingConsumerTest`, and `DiagnosticFaultConsumerTest`. Actual regenerated NDJSON stays under disposable `target/traces`. [Profile](../../../../loomspan-extensions/extensions/decisions/examples/support-triage/pom.xml) · [Test sources](../../../../loomspan-extensions/extensions/decisions/examples/support-triage/src/test/java/ai/loomspan/examples/triage/)
- Use Windows native Java 21, the exact local Framework object `83824c22a4e3ced276299ff2421ba8f8594c6b2d`, and a disposable local Maven repository seeded from already available dependencies, such as the prior `platform/dist/p2515/m2`. That cache was used for multiple Framework variants whose versions coincide. Reinstall from the exact clean checkout before either consumer run, verify the installed JAR and do not use the real sibling's moving worktree or global Maven state.
- The real Windows Console is `platform/dist/p2514-handoff/loomspan-console.exe`, SHA-256 `00e0437dca45adb8edb6ec801a306c1f009929f434a874b261d3490e93fe1c5d`. Its canonical Go command is `github.com/loomspan/loomspan-cloud/platform/cmd/loomspan-console`. The example's disposable profile must use the Windows `TEMP` location where it can satisfy owner/DACL protection. Loopback listeners, native process start, or protected profile operations may need scoped host execution under the active sandbox. Use approved local access for those exact commands if needed and record the observed result.
- The baseline proof and tool evidence live in `platform/dist/p2515` and the ticket. The first test run of the scenario must stay local, with deterministic provider stubs, fixture keys and no real hosted provider, account access, sync, publishing, or public tag. Validate repository-owned contracts using actual original data without editing recorded trace metadata or applying a compatibility path.

## Failing Test First

- Name — Existing `ConsoleConsumerTest.actualConsoleInspectsUnmodifiedPackTracesThroughExistingBrowserAndMcpTools` through the optional `console` profile.
- Type and location — Installed-JAR consumer integration at `extensions/decisions/examples/support-triage/src/test/java/ai/loomspan/examples/triage/ConsoleConsumerTest.java`.
- Arrange and act — Use a clean Extensions archive from `a6de3966e771a27683d9f6d8f4f91ba0006c3844` with the first-pass six-path patch, the exact cleaned Framework starter, the installed Decisions pack, and the verified Cloud executable with explicit product version.
- Expected pre-fix failure — The already-observed current-starter run fails compilation at the old three-argument Java invocation and return type in `TriageApplication`, before Console can run. Retain the exact current-source red log or reproduce this command in the disposable tree if the earlier log is unavailable. The two historic repros separately demonstrate the rejected dash trace and obsolete configuration; neither is evidence of current acceptance.

## Tests to Add or Update

### 1. Existing sample entry, invocation and policy

- Type — Existing CLI and installed pack integration.
- Location — `TriageApplication.java`, `TypeSafeConsumerTest.java`, and `ConsumerHarness.java` under the existing support-triage module.
- Proves — The published default namespace and local skill name produce the accepted business result and actual trace session. The namespace-scoped catalog finds local name `decision`. The existing caller role, direct/transform equivalence, local rejection before send, complete result, and diagnostics remain testable.
- Inputs and isolation — Real Framework and installed Decisions JARs, authenticated fixture caller as the current helpers provide, and the demo's explicit no-argument loopback stub. For the CLI, assert process output includes a nonempty trace session, native JSON result and the existing illustrative priority route. If the existing Maven exec plugin is unavailable offline, run the same no-argument main using the actual compiled executable classpath and record the equivalent observed run.
- Edge cases — Keep expected authorization and invalid-input/no-provider-call cases from the current suite. Existing application policy and startup cleanup continue to run.

### 2. Published settings, identity layers, and pending shared namespace work

- Type — Existing actual HTTP stub and Framework generation integration.
- Location — `ConsumerHarness.java`, `AccountingConsumerTest.java`, `CompositionConsumerTest.java`, `LifecycleConsumerTest.java` and `PublicationConsumerTest.java`.
- Proves — Current published `api-key: { $var: planner-key }` resolves via the existing supplied map and the provider receives the expected fixture header. Structured task identities bind actual child results, while the provider function fixture dispatches its actual tool name. Root and retained invocations use the correct namespace and preserve generation-bound runtime and authorization behavior.
- Inputs — Required default fixtures plus the existing combined worktree's owner, billing, other and support test. Preserve original request bytes, retry count and headers, owner and consumer isolation, rotated versus retained settings, previous endpoint/key, omitted setting behavior, and refusal before HTTP when configuration is missing or forbidden.
- Doubles and edges — Retain MockWebServer, the existing temporary trace directory, and the original deadline/cancellation cases. Do not weaken assertions for old keys to make setup pass. In the ticket-only suite the developer-added qualification is absent by design. In the combined suite require `foreignLeavesAndParentUseConsumerKeysWithRetainedPublicationCapture` to execute; its content and dependent pack edits remain unstaged. Report any pre-existing combined-only failure at its observed boundary and resolve a necessary sample adaptation before carrying the result forward. A genuine product-contract change outside the approved sample work requires escalation.

### 3. Actual Cloud Console profile

- Type — Native Windows end-to-end consumer integration over loopback.
- Location — `ConsoleConsumerTest.java`, `ConsoleProcess.java`, and `pom.xml` under support-triage.
- Proves — Exact executable version through native CLI, browser bootstrap and MCP initialization, normal pairing, and all five named diagnostic tools. The example produces a current colon-qualified `TRACE_STARTED` and imports the actual NDJSON file. The existing normal, oversized/notice, provider failure and mixed mission cases expose consistent identities, outcome, usage, frames, records, pagination, content and byte ranges through browser and MCP. Keep the current test's prior metadata assertions and zero-execution-failure expectation for an authored diagnostic on a successful run.
- Inputs and isolation — Verified existing Cloud binary, new temporary profiles and local endpoint each run, fixture pairing and MCP auth, isolated target outputs and no nonlocal network operations.
- Edge cases — Missed optional-profile enablement is a verification failure. Check the Surefire XML for a non-skipped pass. Run the retained missing/mismatched product-version controls as separate focused invocations and require failures at the explicit version boundary if the relevant code or setup changes. Exact Framework compatibility and successful unaltered trace import supply the distinct compatibility evidence.

### 4. Replays, links, and exact scope

- Type — Reproducible distribution and Git verification.
- Location — Sidecar test suite `skills-lock.json`, `.gitattributes`, managed `.agents/skills/loomspan-console/`, Sidecar setup/upgrade docs, Extensions recipe/tested-builds docs, Venue walkthrough, and website index.
- Proves — Skill add and frozen restore each yield all six canonical source files byte for byte with the recorded Console lock hash. The active paths point to the intended Cloud download, source or guide. Sidecar Java instrumentation/authentication remain intact, Venue's tested Framework-version guard still fits its own starter, and Travel's fixture paths and the Cloud test suite engine credentials remain valid. Compare lock entries other than Console field by field.
- Isolation — Use immutable Cloud `26f8c9e` or its byte-identical source for all six files and separate clean Sidecar test suite exports. Use local Git path and anchor checks for links and record hosted-only checks for PR 2.5.19.
- Scope and exit — SHA-256 the HEAD-to-ticket binary patch. Validate it against a pristine Extensions HEAD and confirm the real index is unchanged before review. Compare combined post-patch hunks with the starting snapshots. All out-of-scope bytes and changes remain unchanged. In overlapping files verify the shared namespace test body and behavior remain present while excluded from the ticket candidate, and the retained author edits in shared README sections remain unstaged. After review, compare the actual staged patch with the independently tested candidate before commit and confirm the unrelated diff is still in the real working tree.

## Safe Verification Commands

From each disposable Windows source root. Define `$mavenRepo` as the absolute ticket-owned cache, `$console` as the absolute verified binary, and `$expectedCloudVersion = '1.0.0-beta.10-SNAPSHOT'`. Use explicit argument quoting under PowerShell. Record command exits and relevant Surefire files for each variant.

```powershell
Get-FileHash -LiteralPath $console -Algorithm SHA256
go version -m $console
& $console --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT
```

Archive Framework from the exact local Git ID. Install it first, irrespective of the cached coordinate. Confirm the target and installed JAR hashes and embedded Maven coordinate. Then install the Decisions JAR from the selected exact source tree. For serial testing with one scratch Maven cache, reinstall the Decisions JAR and confirm its hash before each variant to avoid testing the other tree's pack. Each source tree owns its Surefire reports and profile scratch. If a dependency is missing offline, use the existing authorized local pinned dependency source before rerunning; report actual commands without sourcing an arbitrary snapshot.

```powershell
./mvnw.cmd -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -DskipTests install
# Run the remaining commands from the selected disposable Extensions root.
mvn -o -B "-Dmaven.repo.local=$mavenRepo" validate
mvn -o -B "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/pom.xml clean install
mvn -o -B "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml clean test -Pconsole '-Dtest=ConsoleConsumerTest' '-Dsurefire.failIfNoSpecifiedTests=true' "-Dloomspan.console.executable=$console" "-Dloomspan.console.version=$expectedCloudVersion"
mvn -o -B "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml clean verify -Pconsole "-Dloomspan.console.executable=$console" "-Dloomspan.console.version=$expectedCloudVersion"
mvn -o -B "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml -DskipTests compile exec:java
```

Use `git archive` and verified scoped paths to create disposable copies. Recheck that the ordinary suite and genuine Console test both appear in the combined and clean reports, including the combined-only publication qualification. Keep final logs and durable outcome until independent review. For distribution run the established commands from separate clean exports with the canonical Cloud checkout beside each suite:

```powershell
skills add ../loomspan-cloud/platform/agent-skills/loomspan-console --skill loomspan-console --agent codex --copy --yes
skills experimental_install --frozen-lockfile
```

Use the prior `platform/dist/p2515/verify-cutover.py` evidence and logic for unchanged consumers and canonical blobs. Update the recorded comparison inputs in disposable scratch if hard-coded expected Extensions scope assumes the old six-path patch. Validate the new patch with `git -C $extensions apply --cached --check $ticketPatch` before review, inspect ordinary and cached diff summaries in each affected checkout, and run `git diff --check` for those worktrees and isolated patch. Leave the real index untouched during implementation. The orchestrator stages reviewed changes only.

## Optional Developer Checks

None. The released executable and public source/lock checks remain mandatory under PR 2.5.19.

## Observed local results

Native Windows Java 21 with Maven offline used the isolated `platform/dist/p2515/m2` cache. `./mvnw.cmd -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -DskipTests clean install` ran from the exact Framework `83824c22a4e3ced276299ff2421ba8f8594c6b2d` export. Before the sample migration, the exact same starter coordinate exposed the earlier three-argument `SkillTemplate.invoke` call at `TriageApplication.java:56`, as retained in `support-triage-verify.log`. The historical dash-identity and retired-connection failures are recorded separately in the ticket.

| Verified artifact | SHA-256 |
| --- | --- |
| Framework starter JAR, target and installed | `7d7c6618fadc3083ff9a2de3275a4fc2c7e1e2af780a792634b90a04070dd10f` |
| Ticket-only Decisions JAR, target and installed | `4487ae8e48bbb961f0324fd5b102a1c9969b7fa9d52b94a22c9e1a991989ee40` |
| Combined Decisions JAR, target and installed | `9e82eef6003850670b22e5b7dda3255c5032a6518045e7abd735c68051aabf45` |
| PR 2.5.14 native Windows handoff executable | `00e0437dca45adb8edb6ec801a306c1f009929f434a874b261d3490e93fe1c5d` |
| Extensions HEAD-to-ticket patch | `aed7f1cc87c3ddc4b41a79ce5d46eac9e2bc11bad5d9ebaba0c84460cbf526eb` |

`go version -m $console` identified Go 1.26.5 and the canonical Cloud command. `$console --version --expected-framework-compatibility-version 1.0.0-beta.10-SNAPSHOT` reported that product version and exited successfully. The executable's separate Cloud base and temporary verified Framework input lock are in the [PR 2.5.14 Windows handoff](PR-2.5.14-retire-framework-console-testing.md#cloud-canonical-builds-and-executable-handoff). The example recipe pins the clean starter by its own source object. Cloud's Console product version, its tested Framework marker and the starter source are checked independently.

Each variant installed its own Decisions pack using `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/pom.xml clean install`. The ticket-only run passed 84 tests and the combined run passed 86. Both variants passed `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml clean verify -Pconsole "-Dloomspan.console.executable=$console" "-Dloomspan.console.version=$expectedCloudVersion"` with 20 and 21 tests respectively, zero failures or skips. The combined Surefire report includes `foreignLeavesAndParentUseConsumerKeysWithRetainedPublicationCapture`. The test preserves the existing foreign publication, credential, retry and retained-capture assertions. The additional developer-only body and dependent Decisions pack edits are absent from the ticket-only patch.

The focused Console command from this plan also passed. Pairing, browser bootstrap and MCP initialization reported the expected product version. The test imported the actual retained NDJSON, checked `default:decision` and the result/observer session ID, and verified the local planner received its configured bearer value. Success, truncation/notice, provider failure and mixed mission traces returned matching browser and MCP results. The two focused invocations with the product version omitted and with `-Dloomspan.console.version=wrong-version` both failed as intended at their explicit version assertions. The sample's ticket-only `mvn -o -B --no-transfer-progress "-Dmaven.repo.local=$mavenRepo" -f extensions/decisions/examples/support-triage/pom.xml -DskipTests compile exec:java` returned a nonempty trace session ID, complete native JSON and `Illustrative policy: route to returns; priority review`.

The clean Sidecar test suite add and a separate frozen restore replayed the Console entry offline with Skills CLI `1.7.6`. They both produced the same six files as Cloud `26f8c9e`. The complete lock from the add matched the real suite, including the independent entries. The frozen restore isolated the local Console lock entry. Its computed hash is `2bd0cf0b077253c60ffe041cd77991585787fe53c2c2249024098aade924d2bb`. The local link audit and `git diff --check` passed across Cloud and seven downstream checkouts with their real indexes empty. Travel had no diff and the Cloud test suite's pending guidance retained its original bytes.

The thirteen-path patch took the first-pass six paths and added `TriageApplication.java`, `AccountingConsumerTest.java`, `CompositionConsumerTest.java`, `ConsumerHarness.java`, `LifecycleConsumerTest.java`, `PublicationConsumerTest.java` and `TypeSafeConsumerTest.java`. It passed `git apply --cached --check` at the untouched real Extensions index. The real sample files match the separately tested combined tree. The audit confirmed the pending shared-namespace docs and publication test stayed in the working tree and the nonoverlapping developer files retained their starting bytes. Review and staging still need this exact patch and the verification logs under `platform/dist/p2515`.

## Exit Criteria

- [x] The current-object pre-fix compiler failure is observed or tied to the exact retained red evidence. The ticket-only repository runs a real Console profile with a non-skipped passing report and the full Decisions pack and support-triage suite.
- [x] The exact Framework object, installed starter and pack, Windows executable marker/hash, native trace import, and browser/MCP evidence are recorded separately from the historical probes.
- [x] The combined verification preserves the developer's pending semantics and includes the additional publication test. The verified commit patch contains only ticket work, and checks demonstrate the separate contributor changes remain unstaged.
- [x] Clean skill add/restore, six byte comparisons, lock/hash, local link destinations, and preservation of unrelated consumer references are verified.
- [x] All acceptance results identify local evidence, and public URL/lock follow-up remains explicitly pending in PR 2.5.19.
- [ ] Temporary processes, inputs and source trees stay under verified local scratch and are removed after review when unused. Retain the exact commit patch through staging, the Cloud executable handoff for any planned downstream use, and durable evidence.
