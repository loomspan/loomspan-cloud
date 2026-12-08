# Cloud installation replay

Sources here are reduced synthetic release fixtures. They establish source selection
and host operations. Complete published-source verification is recorded separately.
The host exposes exact source reads and byte-preserving directory installation.
It has no starter resolver or expected-answer input. The executing assistant reads
the candidate instructions and decides source selection and preflight results.

Run the owning test suite to verify fixture integrity and host mechanics.
For actual replay, use `fixture_host.py` with operations `init`, `resolve`,
`read`, `list`, `install`, and `report`. Each operation requires `--state` pointing
to a fresh temporary directory. Initialize using `--fixtures` for this directory,
`--case literal` (or another cases.json key), and `--candidate` for the current
installer SKILL.md (Framework uses the docs manifest).
For reads and installation supply `--source repository/vVERSION` and `--path`.
Resolve the product release, read its POM and guidance, resolve the derived Framework
release and read its docs, inspect all resources, then install only after full
preflight. Record a source-specific failure through `report --observation`.
Read expected.json only after recording observed results. Review transcript.jsonl
and installed file hashes. Fresh Step 5 repeats this against the candidate.

Example operation forms, with paths replaced by actual fixture state locations.

```text
python fixture_host.py init --fixtures FIXTURES --case literal --candidate SKILL --state NEW_STATE
python fixture_host.py read --state STATE --source framework/v4.5.0 --path agent-skills/loomspan-docs/SKILL.md
python fixture_host.py list --state STATE --source framework/v4.5.0 --path agent-skills/loomspan-docs
python fixture_host.py install --state STATE --source framework/v4.5.0 --path agent-skills/loomspan-docs
python fixture_host.py report --state STATE --observation RESULT
```
