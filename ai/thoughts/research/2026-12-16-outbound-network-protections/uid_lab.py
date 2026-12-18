"""Only run via uid-lab.sh. No changes to the host network or engine artifacts."""
from pathlib import Path
import os
import secrets
import shutil
import signal
import socket
import subprocess as sp
import sys
import time

lab = Path(__file__).resolve().parent
engine = lab.parents[3] / "execution-engine"
jdk = Path(sys.argv[1])
if any(os.path.samefile(f"/proc/self/ns/{ns}", f"/proc/1/ns/{ns}") for ns in ("net", "mnt")):
    raise SystemExit("Missing private namespaces")
if sp.check_output(["ip", "-o", "link"]).count(b"\n") != 1:
    raise SystemExit("Expected a fresh, disconnected network namespace")
for mount in ("/run", "/tmp"):
    if sp.check_output(["stat", "-f", "-c", "%T", mount]).strip() != b"tmpfs" or os.listdir(mount):
        raise SystemExit(f"Expected an empty private tmpfs at {mount}")

def run(*args, **options):
    return sp.run(args, check=True, **options)

def as_uid(uid, *cmd):
    return ["setpriv", "--reuid", str(uid), "--regid", str(uid), "--clear-groups",
            "--no-new-privs", *cmd]

def check(label, result, expected):
    if result != expected:
        raise RuntimeError(f"{label}: got {result}, expected {expected}")
    print(label, result, flush=True)

def private(path, uid):
    path.mkdir(mode=0o700)
    os.chown(path, uid, uid)

os.chdir("/run")
run("ip", "link", "set", "lo", "up")
run("ip", "link", "add", "engine0", "type", "dummy")
run("ip", "addr", "add", "192.0.2.1/32", "dev", "engine0")
run("ip", "link", "set", "engine0", "up")
uid, probe_uid, builder = 10001, 10002, 10003
private(Path("build"), builder)
private(Path("jvm"), uid)
Path("loomspan").mkdir()
transport = Path("loomspan/engine-transport")
transport.mkdir()
identity = Path("loomspan/engine-readiness")
private(identity, probe_uid)
(identity/"generation").mkdir()
(identity/"..data").symlink_to("generation")
env = {"PATH": "/usr/bin:/bin", "HOME": "/tmp", "LANG": "C.UTF-8"}
recipe = (engine/"verify-image.sh").read_text()
recipe = recipe[recipe.index("mkdir -m 755 shared"):recipe.index("cat >shared/smoke.sh")]
run(*as_uid(builder, "bash", "-eu", "-c", recipe+"\nissue wrongdns serverAuth DNS:invalid.example 15\n"),
    cwd="build", env=env, stderr=sp.DEVNULL)
for ext in ("crt", "key"):
    shutil.copyfile("build/shared/readiness."+ext, identity/"generation"/("tls."+ext))
    for name in ("server", "wrongdns"):
        dest = Path("jvm")/(name+"."+ext)
        shutil.copyfile("build/shared/"+dest.name, dest)
        os.chown(dest, uid, uid)
for dest in (transport/"ca.crt", "jvm/ca.crt"):
    shutil.copyfile("build/shared/ca.crt", dest)
shutil.copyfile(engine/"src/main/docker/snapshot-readiness.sh", "probe.sh")
jar = engine/"target/loomspan-cloud-execution-engine-0.1.0-SNAPSHOT.jar"
cp = ".:BOOT-INF/classes:BOOT-INF/lib/*"
run(*as_uid(uid, "unzip", "-q", jar, "BOOT-INF/classes/*", "BOOT-INF/lib/*"), cwd="jvm", env=env)
run(*as_uid(uid, jdk/"bin/javac", "-proc:none", "-cp", cp, "-d", ".", lab/"IdentityLab.java",
            lab/"LocalConnector.java"), cwd="jvm", env=env)
key = secrets.token_hex(32)
env["LOOMSPAN_CONSOLE_API_KEY"] = key

def ready(secret=key):
    return sp.run(as_uid(probe_uid, "sh", "/run/probe.sh"), timeout=4,
                  env=dict(env, LOOMSPAN_CONSOLE_API_KEY=secret)).returncode == 0

def rules():
    # Only the probe can initiate loopback. Let the engine send replies on that connection.
    run("iptables", "-A", "OUTPUT", "-o", "lo", "-d", "127.0.0.1", "-p", "tcp",
        "--dport", "8443", "-m", "owner", "--uid-owner", str(probe_uid),
        "-m", "conntrack", "--ctdir", "ORIGINAL", "-j", "ACCEPT")
    run("iptables", "-A", "OUTPUT", "-o", "lo", "-s", "127.0.0.1", "-d", "127.0.0.1",
        "-p", "tcp", "--sport", "8443", "-m", "conntrack", "--ctdir", "REPLY",
        "--ctstate", "ESTABLISHED", "-j", "ACCEPT")
    deny_local("-A")

def deny_local(operation):
    for tool in ("iptables", "ip6tables"):
        run(tool, operation, "OUTPUT", "-o", "lo", "-j", "REJECT")

tcp = socket.socket()
tcp.bind(("127.0.0.1", 18080))
tcp.listen()
udp = []
for family, addr in [(socket.AF_INET, "127.0.0.1"), (socket.AF_INET6, "::1")]:
    sock = socket.socket(family, socket.SOCK_DGRAM)
    sock.bind((addr, 18081))
    sock.settimeout(.4)
    udp.append(sock)

rules()
check("Before startup", ready(), False)
log = Path("log")
with log.open("w") as out:
    proc = sp.Popen(as_uid(uid, jdk/"bin/java", "-cp", cp, "IdentityLab",
        "--spring.profiles.active=k3s", "--loomspan-cloud.engine.termination-message-path=/run/jvm/marker",
        "--loomspan.execution-trace.directory=/run/jvm/traces"), cwd="jvm",
        env=dict(env, LOOMSPAN_ENGINE_CERTIFICATE="file:/run/jvm/server.crt",
                 LOOMSPAN_ENGINE_PRIVATE_KEY="file:/run/jvm/server.key",
                 LOOMSPAN_ENGINE_TRUST_CERTIFICATE="file:/run/jvm/ca.crt"),
        stdin=sp.PIPE, stdout=out, stderr=sp.STDOUT, text=True)

def command(cmd=None):
    offset = log.stat().st_size if cmd else 0
    if cmd:
        proc.stdin.write(cmd+"\n")
        proc.stdin.flush()
    for _ in range(800):
        for line in log.read_bytes()[offset:].splitlines(keepends=True):
            if line.startswith(b"LAB ") and line.endswith(b"\n"):
                return line[4:].decode().strip()
        if proc.poll() is not None:
            break
        time.sleep(.05)
    raise RuntimeError(f"JVM command failed: {cmd}\n"+log.read_text()[-1500:])

def sockets(allowed):
    check("JVM TCP 127.0.0.1, alias, IPv6, own IP, other port", command("sockets"), "YYYYY" if allowed else "NNNNN")
    for receiver in udp:
        try:
            delivered = receiver.recv(1) == b"*"
        except socket.timeout:
            delivered = False
        check("UDP delivery "+receiver.getsockname()[0], delivered, allowed)

try:
    check("Boot", command(), "started")
    print([row for row in Path(f"/proc/{proc.pid}/status").read_text().splitlines()
           if row.startswith(("Uid:", "CapEff:", "NoNewPrivs:"))], flush=True)
    check("JVM probe key access", command("key"), "denied")
    check("Marker unavailable", ready(), False)
    Path("jvm/marker").touch()
    os.chown("jvm/marker", uid, uid)
    check("Ready with protection at startup", ready(), True)
    sockets(False)
    # Controlled loss only inside the disconnected test namespace.
    deny_local("-D")
    check("Still ready during loss of protection", ready(), True)
    sockets(True)
    deny_local("-A")
    sockets(False)
    check("Protected readiness", ready(), True)
    check("Wrong Console key", ready("b"*64), False)
    check("Probe to other port", sp.run(as_uid(probe_uid, "python3", "-I", "-c",
          'import socket; s=socket.socket(); s.settimeout(.8); print(s.connect_ex(("127.0.0.1",18080)) == 0)'),
          env=env, capture_output=True, text=True, check=True, timeout=3).stdout.strip(), "False")
    for action, expected in [("refuse",False),("accept",True),("wrongdns",False),("server",True),
                             ("pause",False),("resume",True),("stop",False),("restart",True)]:
        check("Action", command(action), action)
        print(command("ping"), flush=True)
        check("Authenticated readiness", ready(), expected)
    proc.send_signal(signal.SIGSTOP)
    try:
        check("Frozen JVM", ready(), False)
    finally:
        proc.send_signal(signal.SIGCONT)
    check("Resumed JVM", ready(), True)
    sockets(False)
    for tool in ("iptables", "ip6tables"):
        run(tool, "-nvL", "OUTPUT")
    proc.stdin.write("close\n")
    proc.stdin.flush()
    check("Clean shutdown", proc.wait(timeout=25), 0)
    check("After exit", ready(), False)
finally:
    if proc.poll() is None:
        proc.kill()
        proc.wait()
