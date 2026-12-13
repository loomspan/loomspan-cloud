#!/usr/bin/env python3
"""Build the Linux development engine from the locked Framework inputs."""
import argparse
import hashlib
import json
import os
from pathlib import Path
import re
import subprocess
import tempfile
import xml.etree.ElementTree as ET
import zipfile

ENGINE = Path(__file__).resolve().parent
PLATFORM = ENGINE.parent / "platform"
BUILD = ["go", "run", "./internal/buildtool", "framework-inputs"]


def output(*args, cwd):
    return subprocess.check_output(args, cwd=cwd, text=True).strip()


def run(*args, cwd):
    subprocess.run(args, cwd=cwd, check=True)


def install_jslt(source, commit, work, maven):
    # Read the SCM pin from the same Framework revision as the fixtures.
    pom = work / "jslt.xml"
    pom.write_bytes(subprocess.check_output([
        "git", "--no-replace-objects", "show", commit + ":third-party/jslt/pom.xml"
    ], cwd=source))
    scm = ET.parse(pom).find("{*}scm")
    revision = scm.findtext("{*}tag", "")
    if (scm.findtext("{*}url") != "https://github.com/schibsted/jslt"
            or not re.fullmatch("[a-f0-9]{40}", revision)):
        raise SystemExit("Unexpected JSLT source or commit in Framework POM")
    repo = work / "jslt"
    run("git", "init", "--quiet", repo, cwd=work)
    run("git", "fetch", "--depth=1", "https://github.com/schibsted/jslt.git", revision, cwd=repo)
    run("git", "checkout", "--quiet", "--detach", revision, cwd=repo)
    run("bash", "gradlew", "--no-daemon", ":core:test", ":core:jar", cwd=repo)
    jar = repo / "core/build/libs/core-0.1.15.jar"
    run(*maven, "org.apache.maven.plugins:maven-install-plugin:3.1.4:install-file",
        f"-Dfile={jar}", f"-DpomFile={pom}", cwd=work)


def build(source, work, verify_console):
    if verify_console:
        web = PLATFORM / "web"
        if not ((PLATFORM / "build/loomspan-console").is_file()
                and (web / "node_modules/@playwright/test/cli.js").is_file()):
            raise SystemExit("Build Console and install Playwright Chromium before the Framework smoke")
    commit = json.loads((PLATFORM / "framework-inputs.lock").read_text())["commit"]
    if source is None:
        source = work / "framework.git"
        run(*BUILD, "fetch", source, cwd=PLATFORM)
    run(*BUILD, "materialize", "--source", source, cwd=PLATFORM)
    version = output(*BUILD, "version", cwd=PLATFORM)
    pom = ET.parse(ENGINE / "pom.xml")
    props = pom.find("{*}properties")
    if props.findtext("{*}loomspan.version") != version:
        raise SystemExit("Engine and verified Framework versions differ")
    maven = ["mvn", "--batch-mode", "--no-transfer-progress", "--no-snapshot-updates",
             f"-Dmaven.repo.local={work / 'repository'}"]
    install_jslt(source, commit, work, maven)
    run(*maven, "clean", "verify", cwd=ENGINE)
    if verify_console:
        subprocess.run([*maven, "-Dtest=ConsoleKnownRunSmokeIT", "test"], cwd=ENGINE,
                       env=dict(os.environ, LOOMSPAN_CONSOLE_SMOKE_WEB=str(web)), check=True)

    wrapper = ENGINE / "target" / (pom.findtext("{*}artifactId") + "-" +
                                   pom.findtext("{*}version") + ".jar")
    prefix = "BOOT-INF/lib/loomspan-spring-boot-starter-"
    with zipfile.ZipFile(wrapper) as jar:
        entries = [n for n in jar.namelist() if n.startswith(prefix) and n.endswith(".jar")]
        if entries != [prefix + version + ".jar"]:
            raise SystemExit("Expected exactly one locked Framework starter")
        digest = hashlib.sha256(jar.read(entries[0])).hexdigest()
    if digest != props.findtext("{*}loomspan.starter.sha256").lower():
        raise SystemExit("Embedded Framework starter checksum mismatch")
    proof = dict(frameworkCommit=commit, frameworkVersion=version, starterSha256=digest,
                 wrapperSha256=hashlib.sha256(wrapper.read_bytes()).hexdigest())
    (wrapper.parent / "pinned-framework.json").write_text(json.dumps(proof, indent=2) + "\n")
    print(json.dumps(proof))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--framework-source", type=Path, help="Local Framework Git checkout")
    parser.add_argument("--verify-console-target", action="store_true",
                        help="Run the opt-in Console browser test against the packaged Framework")
    args = parser.parse_args()
    with tempfile.TemporaryDirectory(prefix="loomspan-engine-") as directory:
        build(args.framework_source.resolve() if args.framework_source else None,
              Path(directory), args.verify_console_target)
