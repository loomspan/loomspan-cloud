"""Independent authenticated exec probe using curl over a Unix-domain socket."""
from pathlib import Path
import json
import os
import signal
import subprocess as sp
import time


def instrument(source, key):
    global api_key
    api_key = key
    return source.replace('"127.0.0.1".equals(request.getRemoteAddr())',
                          'Boolean.TRUE.equals(request.getAttribute("lab.local"))')


def prepare(mode, engine, key, pid):
    global api_key, peer_pid
    api_key, peer_pid = key, pid
    Path(".").chmod(0o700)
    if mode == "sibling":
        # Same packaged check with fixture mount paths and the engine's non-loopback address.
        script = (engine/"src/main/docker/snapshot-readiness.sh").read_text()
        script = script.replace("/var/run/loomspan/engine-transport", ".").replace(
            "/var/run/loomspan/engine-readiness", "mounted").replace("127.0.0.1", "192.0.2.1")
        Path("mounted").mkdir()
        Path("mounted/..data").symlink_to("generation")
        Path("mounted/generation").mkdir()
        for ext in ("crt", "key"):
            Path("mounted/generation/tls."+ext).symlink_to("../../readiness."+ext)
        Path("probe.sh").write_text(script)
    lab = Path("Lab.java")
    lab.write_text(lab.read_text().replace('System.out.println("started");',
        'lab.LocalConnector.install(ctx, '+str(mode=="local").lower()+'); System.out.println("started");').replace(
        'if (s.equals("close")) break;', 'if (s.equals("close")) break; if (lab.LocalConnector.command(s)) continue;'))


def request(identity="readiness", key=None, suffix="", method="GET", host="execution-engine.loomspan-engine.svc", guard=False):
    cert = ["--cert", identity+".crt", "--key", identity+".key"] if identity else []
    result = sp.run(["curl", "-q", "-s", "--noproxy", "*", "--max-time", "2",
                     "-H", "X-Lab-Guard: "+("yes" if guard else "no"),
                     "--connect-timeout", "1", "--max-filesize", "65536", "--unix-socket", "probe.sock",
                     "--cacert", "ca.crt", *cert, "-X", method, "--config", "-",
                     "-o", "local-response", "-w", "%{http_code}",
                     "https://"+host+":8443/_loomspan/observability/v1/instance"+suffix],
                    input='header = "X-loomspan-Api-Key: '+(key or api_key)+'"\n', text=True, stdout=sp.PIPE)
    return "curl-"+str(result.returncode) if result.returncode else result.stdout


def scenario(process, peer, expect, wait_for):
    def command(name):
        process.stdin.write(name+"\n")
        process.stdin.flush()
        wait_for(name if name != "close" else "closing")

    marker = Path("termination")
    marker.unlink()
    marker.mkdir()
    expect("Marker write failure", request(), ["503"])
    marker.rmdir()
    marker.touch()
    expect("No backend", request(), ["200"])
    instance = json.loads(Path("local-response").read_text())["instanceId"]
    expect("JVM marker", marker.read_text().strip() == "loomspan-console-instance="+instance, [True])
    expect("Socket mode", oct(Path("probe.sock").stat().st_mode & 0o777), ["0o600"])
    expect("Wrong server DNS", request(host="invalid.example"), ["curl-60"])
    expect("Wrong key", request(key="b"*64), ["401"])
    expect("Missing certificate", request(None), ["curl-35","curl-56","curl-55"])
    expect("Wrong client", request("other"), ["403"])
    expect("Query", request(suffix="?x=1"), ["403"])
    expect("POST", request(method="POST"), ["403"])
    command("refusing")
    expect("Refusal", request(), ["403"])
    command("accepting")
    expect("Reacceptance", request(), ["200"])
    process.send_signal(signal.SIGSTOP)
    try:
        time.sleep(.1)
        expect("Frozen JVM", request(), ["curl-28"])
    finally:
        process.send_signal(signal.SIGCONT)
    expect("Resumed JVM", request(), ["200"])
    expect("Readiness identity on TCP", peer(), ["403"])
    expect("Management TCP control", peer("management"), ["200"])
    expect("Same instance", json.loads(Path("response").read_text())["instanceId"] == instance, [True])
    expect("Healthy guarded probe", request(guard=True), ["200"])
    command("wrongdns")
    expect("TCP certificate changed", peer("management"), ["curl-60"])
    expect("Guard misses TCP certificate change", request(guard=True), ["200"])
    command("server")
    expect("TCP certificate restored", peer("management"), ["200"])
    command("pause")
    expect("Paused TCP control", peer("management"), ["curl-28","curl-7","curl-35","curl-56"])
    expect("Local result while TCP paused", request(), ["200"])
    expect("Guard while paused", request(guard=True), ["503"])
    command("resume")
    expect("Recovered TCP", peer("management"), ["200"])
    command("stop")
    expect("Stopped TCP control", peer("management"), ["curl-28","curl-7","curl-35","curl-56"])
    expect("Local result while TCP stopped", request(), ["200"])
    expect("Guard while stopped", request(guard=True), ["503"])
    command("close")
    expect("Context closing", request(), ["403"])
    Path("resume-close").touch()
    process.wait(timeout=25)
    expect("After exit", request(), ["curl-7"])


def sibling(process, peer, expect, wait_for):
    # No Go backend, recurring sender or local success record. Every check is a new client.
    def ready(key=api_key):
        result = sp.run(["nsenter", "-t", str(peer_pid), "-n", "sh", "probe.sh"],
                        env=dict(os.environ, LOOMSPAN_CONSOLE_API_KEY=key), timeout=4)
        return result.returncode == 0

    def command(name):
        process.stdin.write(name+"\n")
        process.stdin.flush()
        wait_for(name if name != "close" else "closing")

    marker = Path("termination")
    marker.unlink()
    marker.mkdir()
    expect("Unwritable marker", ready(), [False])
    marker.rmdir()
    marker.touch()
    expect("Independent TCP readiness", ready(), [True])
    expect("Snapshot", peer(), ["200"])
    instance = json.loads(Path("response").read_text())["instanceId"]
    expect("JVM marker", marker.read_text().strip() == "loomspan-console-instance="+instance, [True])
    expect("Wrong key", ready("b"*64), [False])
    expect("Missing certificate", peer(None), ["curl-35","curl-56","curl-55"])
    expect("Wrong identity", peer("other"), ["403"])
    expect("Restricted query", peer(suffix="?x=1"), ["403"])
    expect("Restricted method", peer(method="POST"), ["403"])
    command("refusing")
    expect("Refusal", ready(), [False])
    command("accepting")
    expect("Reacceptance", ready(), [True])
    process.send_signal(signal.SIGSTOP)
    try:
        expect("Frozen JVM", ready(), [False])
    finally:
        process.send_signal(signal.SIGCONT)
    expect("Resumed JVM", ready(), [True])
    command("wrongdns")
    expect("Wrong live server name", ready(), [False])
    command("server")
    expect("Corrected server name", ready(), [True])
    command("pause")
    expect("Paused listener", ready(), [False])
    command("resume")
    expect("Resumed listener", ready(), [True])
    command("stop")
    expect("Stopped listener", ready(), [False])
    command("restart")
    expect("Restarted listener", ready(), [True])
    command("close")
    expect("Closing with listener live", peer(), ["403"])
    expect("Closing probe", ready(), [False])
    Path("resume-close").touch()
    process.wait(timeout=25)
    expect("After exit", ready(), [False])
