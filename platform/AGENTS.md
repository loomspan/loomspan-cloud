# Loomspan Console — Agent Notes

## Prompt and data fidelity

Console and Framework must not classify data as sensitive or mask, redact, or
sanitize prompts or data. They cannot determine sensitivity or safely alter
content without affecting user requests or diagnostic fidelity. Preserve
recorded content, and enforce authentication, authorization, and explicit
access boundaries. Do not add or recommend sensitivity heuristics, secret
scanners, or masking in implementation, tests, reviews, or documentation.
Size limits and explicit truncation remain resource controls, not redaction.

The Framework's existing `ExecutionJournalProjector` field-name redaction is a
known, supported exception for its derived journal and `SkillTemplate` observer
events only. It does not authorize redaction of canonical traces, model prompts,
tool execution inputs, skill results, or Console content. Preserve this narrow
exception; do not broaden it without an explicit product decision.

## Development stage

This project is pre-release and under active development. There are no external
consumers to preserve, so **breaking internal changes are welcome and preferred
over compatibility shims**. When a contract needs to change:

- Change record/struct/DTO signatures in place and update every construction
  site atomically in the same change.
- Do not add overloads, aliases, legacy readers, fallbacks, bridges, or dual
  behavior. The roadmap's cross-cutting invariants already forbid these absent
  an identified protected contract.
- Java, Go, TypeScript, fixtures, and semantic tests move together. The console
  rejects any application whose `consoleCompatibilityVersion` differs from the
  exact version in the verified Framework pin. Cloud product releases can
  advance independently of that pin.
- The trace catalog is in-memory and begins empty after restart, so cataloged
  trace metadata never needs backfilling or migration.

This concerns source and wire contracts. It is not license for destructive
operations on a developer's machine or data (file deletion, history rewrites)
without asking.

## Verification commands

### Standard (no race detector)
```text
go test ./...
go run ./internal/buildtool verify
```

### Race detector (requires gcc/cgo)
The `-race` flag requires `CGO_ENABLED=1` and a C compiler. On this Windows machine, gcc is available via MSYS2 but is not on the default PATH. Prefix the command with the mingw64 bin directory:

```powershell
$env:PATH = "C:\msys64\mingw64\bin;" + $env:PATH
$env:CGO_ENABLED = "1"
go test -race ./...
```

### Java fixture corpus
The fixture corpus test in the Framework root project validates that the Go trace-analysis processor matches the Java reference implementation byte for byte. Run the producer commands from the Framework checkout.

```powershell
.\mvnw.cmd test -Dtest=ConsoleTraceFixtureCorpusTest -DfailIfNoTests=false
```

To regenerate committed fixtures (after intentionally changing the corpus):

```powershell
.\mvnw.cmd test -Dtest=ConsoleTraceFixtureCorpusTest -Dloomspan.console.fixtures.regenerate=true -DfailIfNoTests=false
```

## Line endings

Framework's committed fixture files and this module's `README.md` use LF. The Cloud materializer preserves the bytes from Git under `.framework-inputs/loomspan-console-fixtures/`. The Java test's `writeExpected` and `writeInvalid` helpers normalize to LF explicitly to avoid CRLF on Windows.
