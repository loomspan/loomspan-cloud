#!/usr/bin/env bash
# Linux lab only. Two private network namespaces, no default routes or loopback.
set -euo pipefail
root=$(cd "$(dirname "$0")/../../../.." && pwd)
engine=$root/execution-engine
jar=$engine/target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar
test -r "$jar" || { echo "Build the pinned engine first." >&2; exit 1; }
exec unshare -Urn python3 - "$engine" "$jar" "$root/ai/thoughts/research/2026-12-16-outbound-network-protections" "${1:-baseline}" <<'PY'
import hashlib, json, os, pathlib, secrets, subprocess as sp, sys, tempfile, time

Path = pathlib.Path
engine, jar, lab = map(Path, sys.argv[1:4])
mode = sys.argv[4]
if mode not in ("baseline", "freshness", "local", "sibling"):
    raise SystemExit("Expected baseline, freshness, local or sibling")
if mode != "baseline":
    sys.path.insert(0, str(lab))
    sys.dont_write_bytecode = True
    if mode in ("local", "sibling"):
        import local_probe
    else:
        import freshness
host = "execution-engine.loomspan-engine.svc"
path = "/_loomspan/observability/v1/instance"
key = secrets.token_hex(32)

def run(*args, **kw):
    return sp.run(args, check=True, **kw)

def probe(identity="readiness", api_key=key, suffix="", method="GET"):
    cert = ["--cert", identity+".crt", "--key", identity+".key"] if identity else []
    result = sp.run(["nsenter", "-t", str(peer.pid), "-n", "curl", "-q", "-s",
                     "--noproxy", "*", "--max-time", "2", "--resolve", host+":8443:192.0.2.1",
                     "--cacert", "ca.crt", *cert, "-X", method, "--config", "-",
                     "-o", "response", "-w", "%{http_code}", "https://"+host+":8443"+path+suffix],
                    input='header = "X-loomspan-Api-Key: '+api_key+'"\n', text=True, stdout=sp.PIPE)
    if result.returncode:
        return "curl-"+str(result.returncode)
    return result.stdout

def expect(label, actual, allowed):
    if actual not in allowed:
        raise RuntimeError(f"{label}: {actual}, expected {allowed}")
    print(label, actual, flush=True)

def experiment(modified, scenario=None):
    print("Lab variant: "+mode if modified else "Original engine", flush=True)
    marker = Path("termination")
    if modified and scenario is None:
        marker.unlink()
        marker.mkdir()
    else:
        marker.write_text("")
    expect("Before start", local_probe.request() if mode == "local" else probe(), ["curl-7"])
    with open("engine.log", "w") as log:
        process = sp.Popen(["java", "-cp", ("variant:" if modified else "")+cp, "Lab",
                            "--spring.profiles.active=k3s", "--server.address=192.0.2.1",
                            "--loomspan-cloud.engine.termination-message-path="+str(marker.absolute()),
                            "--loomspan.execution-trace.directory="+str(Path("traces").absolute())],
                           env=dict(os.environ, LOOMSPAN_CONSOLE_API_KEY=key,
                                    LOOMSPAN_ENGINE_CERTIFICATE=Path("server.crt").absolute().as_uri(),
                                    LOOMSPAN_ENGINE_PRIVATE_KEY=Path("server.key").absolute().as_uri(),
                                    LOOMSPAN_ENGINE_TRUST_CERTIFICATE=Path("ca.crt").absolute().as_uri()),
                           stdin=sp.PIPE, stdout=log, stderr=sp.STDOUT, text=True)
        try:
            def wait_for(event):
                for _ in range(300):
                    lines = Path("engine.log").read_text().splitlines()
                    if event in lines:
                        return
                    if event == "started" and "closing" in lines:
                        print([line for line in lines if "Exception" in line or "Caused by" in line])
                        break
                    if process.poll() is not None:
                        break
                    time.sleep(.1)
                raise RuntimeError("Missing lifecycle event "+event)
            wait_for("started")
            if scenario:
                scenario(process, probe, expect, wait_for)
                return
            if modified:
                expect("Unwritable termination marker", probe(), ["503"])
                marker.rmdir()
                marker.write_text("")
            expect("Readiness", probe(), ["200" if modified else "403"])
            if modified:
                snapshot = json.loads(Path("response").read_text())
                if not snapshot["instanceId"] or any(n.get("publicationVersion") for n in snapshot["namespaces"]):
                    raise RuntimeError("Expected a fresh instance without Cloud publications")
                expect("Readiness wrote matching marker", marker.read_text().strip() ==
                       "loomspan-console-instance="+snapshot["instanceId"], [True])
                expect("Wrong key", probe(api_key="b"*64), ["401"])
                expect("Missing certificate", probe(None), ["curl-35","curl-56","curl-55"])
                expect("Wrong identity", probe("other"), ["403"])
                expect("Query", probe(suffix="?x=1"), ["403"])
                expect("POST", probe(method="POST"), ["403"])
            expect("Management snapshot", probe("management"), ["200"])
            for event in ["refusing", "accepting"]:
                process.stdin.write(event+"\n")
                process.stdin.flush()
                wait_for(event)
                expect(event+" readiness", probe(), ["200" if modified and event=="accepting" else "403"])
                expect(event+" management", probe("management"), ["200"])
            if modified:
                process.stdin.write("close\n")
                process.stdin.flush()
                wait_for("closing")
                expect("Closing readiness", probe(), ["403"])
                expect("Closing management control", probe("management"), ["200"])
                Path("resume-close").touch()
            else:
                process.terminate()
            process.wait(timeout=25)
            expect("After exit", probe(), ["curl-7"])
        except Exception:
            print(Path("engine.log").read_text()[-2000:], file=sys.stderr)
            raise
        finally:
            if process.poll() is None:
                process.kill()
                process.wait()

with tempfile.TemporaryDirectory() as work:
    os.chdir(work)
    print("Engine SHA256", hashlib.sha256(jar.read_bytes()).hexdigest(), flush=True)
    run("ip","link","add","engine0","type","veth","peer","name","probe0")
    peer = sp.Popen(["unshare","-n","sh","-c","touch peer-ready; exec sleep 180"])
    try:
        for _ in range(100):
            if Path("peer-ready").exists():
                break
            time.sleep(.02)
        else:
            raise RuntimeError("Peer namespace unavailable")
        run("ip","link","set","probe0","netns",str(peer.pid))
        for prefix, dev, addr in [([], "engine0", "192.0.2.1/30"),
                                  (["nsenter","-t",str(peer.pid),"-n"],"probe0","192.0.2.2/30")]:
            run(*prefix,"ip","addr","add",addr,"dev",dev)
            run(*prefix,"ip","link","set",dev,"up")
            run(*prefix,"ip","-br","link","show","lo")
            run(*prefix,"ip","route")
        fixture = (engine/"verify-image.sh").read_text()
        # Use the same disposable certificate recipe as the release smoke test.
        recipe = fixture[fixture.index("mkdir -m 755 shared"):fixture.index("cat >shared/smoke.sh")]
        run("bash","-eu","-c",recipe+"\nissue other clientAuth URI:spiffe://loomspan-cloud/other 14\n"
            + ("issue wrongdns serverAuth DNS:invalid.example 15\n" if mode in ("local", "sibling") else ""),
            stderr=sp.DEVNULL)
        os.chdir("shared")
        run("unzip","-q",jar,"BOOT-INF/classes/*","BOOT-INF/lib/*")
        cp = ".:BOOT-INF/classes:BOOT-INF/lib/*"
        name = "EngineClientIdentityConfiguration.java"
        source = (engine/"src/main/java/ai/loomspan/cloud/engine"/name).read_text()
        if source.count('"127.0.0.1"') != 1:
            raise RuntimeError("Revisit lab address substitution")
        # Test-only peer address, never a production trust rule.
        if mode == "local":
            source = local_probe.instrument(source, key)
        else:
            source = source.replace('"127.0.0.1"', '"192.0.2.2"')
        Path(name).write_text(freshness.instrument(source) if mode == "freshness" else source)
        Path("Lab.java").write_text("""
import org.springframework.boot.SpringApplication;
import org.springframework.boot.availability.*;
import org.springframework.context.event.ContextClosedEvent;
import org.springframework.context.ApplicationListener;
import org.springframework.core.Ordered;
import ai.loomspan.cloud.engine.ExecutionEngineApplication;
class Lab {
    static class HoldClose implements ApplicationListener<ContextClosedEvent>, Ordered {
        public int getOrder() { return Ordered.LOWEST_PRECEDENCE; }
        public void onApplicationEvent(ContextClosedEvent event) {
            System.out.println("closing");
            for (int i=0; i<200 && !new java.io.File("resume-close").exists(); i++) {
                try { Thread.sleep(50); } catch (InterruptedException e) { return; }
            }
        }
    }
    public static void main(String[] args) throws Exception {
        try (var ctx = SpringApplication.run(ExecutionEngineApplication.class, args)) {
            ctx.addApplicationListener(new HoldClose());
            System.out.println("started");
            var input = new java.io.BufferedReader(new java.io.InputStreamReader(System.in));
            for (String s; (s=input.readLine()) != null;) {
                if (s.equals("close")) break;
                AvailabilityChangeEvent.publish(ctx, s.equals("accepting")
                    ? ReadinessState.ACCEPTING_TRAFFIC : ReadinessState.REFUSING_TRAFFIC);
                System.out.println(s);
            }
        }
    }
}
""")
        if mode in ("local", "sibling"):
            local_probe.prepare(mode, engine, key, peer.pid)
            run("javac","-proc:none","-cp",cp,"-d","variant",name,"Lab.java",lab/"LocalConnector.java")
            experiment(True, local_probe.scenario if mode == "local" else local_probe.sibling)
        else:
            run("javac","-proc:none","-cp",cp,"Lab.java")
            run("javac","-proc:none","-cp",cp,"-d","variant",name)
            if mode == "freshness":
                experiment(True, freshness.outage)
                experiment(True, freshness.replacement)
            else:
                experiment(False)
                experiment(True)
    finally:
        peer.terminate()
        peer.wait()
PY
