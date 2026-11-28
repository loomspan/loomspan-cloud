# Phase 1 Stage sample

This pack has one local skill named `echo`. Its filename is `echo-authored.yaml`. The pack uses no application variables and depends on the Java test-only `MilestoneExecutorConfiguration` under the `milestone-fixture` profile. That configuration provides the public `milestone-host:echo-release` executor. With the pack installed, `{"skill":"echo","input":{"text":"hello"}}` returns `staged/hello`.

Use the following PowerShell commands from this directory with a locally authorized Manager token. Set `$CloudBase` to the fixture listener, `$Bearer` to the signed REST-audience test issuer token, and `$Namespace` to the `namespace` returned by Create. Set `$Archive` to a new output path for the original ZIP.

```powershell
@'
from pathlib import Path
from zipfile import ZipFile, ZipInfo
import sys

namespace, destination = sys.argv[1:]
sources = (
    ("SKILL.md", "SKILL.md"),
    ("loomspan/execution.yaml", "execution.yaml"),
    ("loomspan/skills/echo-authored.yaml", "echo-authored.yaml"),
)
with ZipFile(destination, "x") as archive:
    for target, source in sources:
        content = Path(source).read_text(encoding="utf-8")
        if target == "SKILL.md":
            content = content.replace("APPLICATION_NAMESPACE", namespace, 1)
        archive.writestr(ZipInfo(f"{namespace}/{target}"), content.encode("utf-8"))
'@ | python - $Namespace $Archive

Get-FileHash -Algorithm SHA256 -LiteralPath $Archive
curl.exe --fail-with-body -H "Authorization: Bearer $Bearer" -H "Content-Type: application/zip" --data-binary "@$Archive" "$CloudBase/api/cloud/v1/applications/$Namespace/staging"
```

Keep the original ZIP and save the returned `stagedRevisionId` and SHA-256 for Publish. With the authenticated Java fixture available, Stage returns a completed, valid report containing `echo` and empty `cloudIssues` and `missingVariables` arrays. The SHA-256 also identifies the byte-for-byte file below the pack mount at `<namespace>/<sha256>.zip`.

The Go `TestStageRealJavaIntegration` builds an archive from these same sources with Go's ZIP writer, stages it through an authenticated Go listener, checks the stored bytes and the Framework report, and captures rejected and saved-result replays using the local Java access log.

`TestInvokeRealJavaIntegration` and the [deployed acceptance runner](../../../../deploy/k3s/phase1-acceptance/README.md)
use the same authored files and default runtime settings. The Java fixture also
accepts `slow`, which returns `staged/slow` after 33 seconds, and an ASCII
string of 20,971,484 `x` characters, which returns `staged/large`. Input
`fail` throws after session admission and produces a retained ONERROR trace.
Omitting `text` exercises the Framework's input validation before admission.
