# Living design lens and Cloud security decisions Testing Plan

## Change Summary

Check durable navigation, decision fidelity and workflow behavior using the working tree alone for discovery. Use history separately as a correctness oracle.

## Impacted Areas and Risks
| Category | Risk | Planned evidence |
| --- | --- | --- |
| Cleanup | Broken destinations or ID drift | Local link and heading assertions |
| Security | Mechanism mistaken for guarantee, premature qualification | Compare all six obligations and four topic owners |
| Workflow | Skipped planning or review loses decisions | Entry scan, route trace and task walkthroughs |

## Existing Coverage and Environment Constraints

Ubuntu provides Git, rg and Python 3. No dedicated workflow Markdown test found. Console CI, Linux TestGuardRules and engine invocation fixtures cannot prove guidance quality or live deployment behavior. No build, sibling repository, credentials, services or network needed. Keep checks here, without a permanent test harness.

## Failing Test First
- Name: permanentNetworkOwner
- Type: local filesystem assertion
- Location: `ai/security/network-isolation.md`
- Arrange/Act/Assert: From repository root run `test -s ai/security/network-isolation.md` before writing the file and again after.
- Expected pre-fix failure: exit 1 because cleanup left no durable owner.

## Tests to Add or Update

### 1. Cleanup and navigation
Run this read-only check in Ubuntu from the project root. It excludes temporary destinations logically, covers new untracked files and checks simple Markdown heading fragments. Inspect any more complex anchors directly.

```bash
python3 - <<'PY'
import re
from pathlib import Path
root = Path.cwd()
lens = Path("ai/design-lens.md")
security = lens.parent / "security"
network = security / "network-isolation.md"
files = [lens, Path("AGENTS.md"), Path("docs/development/verification-follow-up.md"),
         lens.parent / "thoughts/future/data-extension.md", *Path("ai/commands").rglob("*.md")]
for name in ("trust-model", "network-isolation", "extension-security", "credentials"):
    doc = security / (name + ".md")
    assert doc.name in lens.read_text() and doc.read_text().strip(), doc
    files.append(doc)
for page in files:
    body = page.read_text()
    assert "2026-12-16-outbound-network-protections" not in body, page
    assert all(line == line.rstrip() for line in body.splitlines()), page
    for url in re.findall(r"\]\(([^)\s]+)\)", body):
        if "://" in url:
            continue
        path, _, fragment = url.partition("#")
        target = (page.parent / path if path else page).resolve()
        local = target.relative_to(root)
        assert target.exists() and not re.match(r"ai/thoughts/(tickets|research|plans|reviews)/", str(local)), (page,url)
        if fragment:
            titles = re.findall(r"^#+ +(.+)$", target.read_text(), re.M)
            assert fragment in [re.sub(r"[^\w -]", "", h.lower()).replace(" ", "-") for h in titles], (page,url)
ids = re.findall(r"^#+ +(CLOUD-OUT-\d+)\b", network.read_text(), re.M)
assert ids == [f"CLOUD-OUT-{i}" for i in range(1,7)], ids
print("Checked", len(files), "files and", ids)
PY
```

### 2. Boundary comparison
Compare `ai/security/network-isolation.md` and its three companion files with `docs/product-intent.md`, the ticket and final historical ticket v1 criteria, testing plan and review corrections cited in research. Require the following distinctions in the permanent sources.

1. Private TCP/UDP denial, reachable controls, self, same and remote node paths, storage, routes, metadata and IPv6 bypass. Login rejection alone proves nothing about transport.
2. DNS and actual public data exchange outside web and DNS ports without provider policy changes.
3. Authorized platform flows, ingress, storage and retention, forbidden callers, publication and invocation, external callback parity for valid, absent and insufficient credentials, independent readiness and restricted identity.
4. Actual receivers across inputs, redirects, rebinding and translation, new client inheritance, per-client defaults and credential canaries including Vertex.
5. Before-execution enforcement despite failed setup or omitted selection, controller loss, restart and restoration, first invocation and zero earlier customer connections. Distinguish startup evidence from live drift assumptions.
6. Every eligible node, independent outbound checks, failure preserving working revision, local names, topology and architecture limits, placement, unprivileged engine, unchanged reconcile, updates, rollback and replacement recovery.

Check `docs/development/verification-follow-up.md` retains six open gates, release evidence scope and suite responsibility. No offline result or installer probe qualifies an installation.

### 3. Route and task walkthroughs
Start at `AGENTS.md` and `ai/design-lens.md`. Trace `ai/commands/write_ticket.md`, standalone commands and the full route through `ai/commands/0_run_pipeline.md`. Also follow 0→4→5 and 0→4 with no plans. Check read-only triage, profile confirmation, escalation, handoffs and independent review rules remain intact. Confirm an agreed revision updates governing guidance and evidence without asking twice, an unchanged decision needs no edit, and a newly discovered dependency prompts reassessment.

Record actual paths, reasons and outcomes here during Step 4 for each hypothetical task. Use no temporary references to derive the answer.

| Task | Expected result |
| --- | --- |
| Console styling only | Stop at index |
| PostgreSQL extension | Reach all four topics, apply existing requirements and avoid gratuitous edits |
| IPv6 | Revisit IPv4 scope and qualify changed paths |
| Customer code | Identify broken trust assumption and redesign need |
| Replace nftables | Compare equivalent protections and failure behavior |
| Private databases | Investigate safe alternatives and obtain agreement before changing isolation |

### Step 4 evidence

From AGENTS.md → ai/design-lens.md I followed these permanent links under ai/security/ without consulting pipeline material for the answers.

| Task | Observed route and judgment |
| --- | --- |
| Console styling | Stopped at Select by effect. Spacing alone changes no access or diagnostic behavior. |
| PostgreSQL | extension-security.md → trust-model.md, network-isolation.md CLOUD-OUT-4 and credentials.md. Customer configuration can trigger eager pools or ambient logins. Require silence until invocation, application credentials and inherited private denial with public native TCP. Existing rules suffice without edits. |
| IPv6 | network-isolation.md Destinations and CLOUD-OUT-1/2/6. Current preflight rejects dual-stack. Seek agreement before extending support, then update inventory, preflight, public exchanges and private denial evidence together across address families. |
| Customer code | trust-model.md → product deployment intent. Arbitrary code defeats reliance on reviewed clients in a shared process. Redesign execution, secret and storage isolation before enablement. |
| Replace nftables | network-isolation.md Startup and operation → CLOUD-OUT-5/6. Compare coverage of self and shared nodes, refusal before launch, controller loss, first restored invocation and rollback. Equivalent enforcement is possible in principle. Keep guarantees and correct any stale mechanism description. |
| Private databases | network-isolation.md Destinations → product deployment intent and credentials.md. Credentials do not make a private route safe. Investigate a customer-operated authenticated public service first. Compare exposure, operational cost and tenant isolation against an isolated connector design. Obtain agreement before altering the boundary and require actual receiver proof. |

I traced write_ticket.md through bounded read-only Step 0. Known conflicts enter the ticket without code research. Auto still waits for selection and an explicit safe profile proceeds. Standalone commands retain their input and edit limits. On the full route research distinguishes observations, planning identifies owners, test planning carries IDs, Step 4 maintains decisions and Step 5 independently checks the diff. For 0→4→5 and 0→4, Step 4 assesses the ticket and records handoff in Execution notes without plans. Only the former receives fresh review after implementation and fixes. Direct ends with Step 4 verification and reduced assurance.

An already agreed revision passes through implementation to the governing source and proof without another intent decision. A newly discovered SDK fallback reopens credential assessment and, if it changes the security boundary, triggers a light-route upgrade before affected work. Comparison against product intent and the final historical criteria, test matrix and review corrections preserved all six open gates including admission before writes, placement and independent probes.

## Safe Verification Commands
- Focused: `test -s ai/security/network-isolation.md`
- Related suite: run the Python block above and `rg -l design-lens AGENTS.md ai/commands/*.md` (expect eight paths).
- Full safe suite: rerun the above, `git diff --check HEAD`, `git diff --summary HEAD`, `git status --short -uall` and `git grep -n 2026-12-16-outbound-network-protections -- AGENTS.md ai/commands ai/thoughts/future docs` (expect grep exit 1). Confirm only intended Markdown changes and the pre-existing mode change. No application suite exercises these instructions.

## Optional Developer Checks
None.

## Exit Criteria
- [x] Missing owner fails before edits and passes afterward.
- [x] Cleanup, workflow entry and diff checks meet expectations.
- [x] Four topic comparisons and six open obligations preserve security distinctions.
- [x] Profile traces and six recorded outcomes cover every acceptance criterion.
- [x] No destructive or live execution, implied qualification or unrelated mode change reversal.
