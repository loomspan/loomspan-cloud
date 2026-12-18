"""Disposable Option A experiment. Invoked by readiness.sh freshness."""
import multiprocessing as mp
import os
from pathlib import Path
import signal
import subprocess
import sys
import time

stamp = Path("snapshot-success")
period = 3
ttl = 6


def instrument(source):
    # Only in the extracted lab copy. The outer filter sees auth failures too.
    anchor = '            chain.doFilter(request, response);\n        };\n        return registration("LoomspanCloudReadinessLeafScopeFilter"'
    if source.count(anchor) != 1:
        raise RuntimeError("Review readiness filter changes")
    hook = """
            if (hasIdentity(http, READINESS_CLIENT_IDENTITY) &&
                    ((HttpServletResponse) response).getStatus() == 200 &&
                    isLocalSnapshot(http, availability)) {
                response.flushBuffer();
                var temp = Files.createTempFile(Path.of("."), "success", ".tmp");
                Files.writeString(temp, ProcessHandle.current().pid() + " " +
                    Files.readString(Path.of("/proc/self/stat")).split(" ")[21] + " " + System.nanoTime());
                Files.move(temp, Path.of("snapshot-success"),
                    java.nio.file.StandardCopyOption.ATOMIC_MOVE);
            }"""
    source = source.replace(anchor, anchor.replace("response);", "response);" + hook))
    return source.replace("    @EventListener\n    void stopReadiness", """
    @EventListener
    void invalidate(org.springframework.boot.availability.AvailabilityChangeEvent<?> event)
            throws IOException {
        if (event.getState() == ReadinessState.REFUSING_TRAFFIC)
            Files.deleteIfExists(Path.of("snapshot-success"));
    }

    @EventListener
    void stopReadiness""").replace("closing.set(true);",
        'closing.set(true); new java.io.File("snapshot-success").delete();')


def check(pid):
    # Independent exec probe. Linux lab assumes HotSpot nanoTime uses CLOCK_MONOTONIC.
    try:
        owner, start, at = stamp.read_text().split()
        fields = Path(f"/proc/{pid}/stat").read_text().split()
        age = (time.monotonic_ns() - int(at)) / 1e9
        return owner == pid and fields[21] == start and fields[2] != "Z" and 0 <= age < ttl
    except (OSError, ValueError, IndexError):
        return False


def local(process):
    result = subprocess.run([sys.executable, __file__, str(process.pid)])
    if result.returncode not in (0, 1):
        raise RuntimeError("Probe execution failed")
    return result.returncode == 0


def poll(probe, ok):
    while True:
        if probe() != "200":
            raise RuntimeError("Checker failed")
        ok.set()
        time.sleep(2)


def outage(process, probe, expect, wait_for):
    ctx = mp.get_context("fork")
    checker = None

    def start():
        nonlocal checker
        ok = ctx.Event()
        checker = ctx.Process(target=poll, args=(probe, ok))
        checker.start()
        if not ok.wait(5):
            raise RuntimeError("No successful authenticated check")
        until = time.monotonic() + 1
        while not local(process):
            if time.monotonic() > until:
                raise RuntimeError("Success did not reach local probe")

    def stop():
        checker.terminate()
        checker.join(3)
        if checker.is_alive():
            raise RuntimeError("Checker did not stop")

    def event(name):
        process.stdin.write(name + "\n")
        process.stdin.flush()
        wait_for(name)

    try:
        expect("No checker at startup", local(process), [False])
        expect("Ordinary control", probe("management"), ["200"])
        expect("Control cannot grant readiness", local(process), [False])
        start()
        time.sleep(2.5)
        stop()
        last = int(stamp.read_text().split()[2]) / 1e9
        time.sleep(3)
        expect("Short checker stop, still fresh", local(process), [True])
        start()
        stop()
        now = int(stamp.read_text().split()[2]) / 1e9
        expect("Restart renewed same engine", now > last, [True])
        # Model consecutive failure thresholds on the same real exec samples.
        failures = 0
        for index in range(6):
            time.sleep(max(0, now + index * period + .5 - time.monotonic()))
            fresh = local(process)
            failures = 0 if fresh else failures + 1
            print(f"Age {time.monotonic()-now:.2f}s exec={fresh} "
                  f"modeledReady(1)={failures < 1} modeledReady(3)={failures < 3}", flush=True)
            expect("Freshness", fresh, [index < 2])
        expect("JVM still serving", probe("management"), ["200"])
        expect("Bad key on return", probe(api_key="b"*64), ["401"])
        expect("Still stale", local(process), [False])
        start()
        stop()
        expect("Recovery", local(process), [True])
        event("refusing")
        expect("Refusing invalidates success", local(process), [False])
        event("accepting")
        expect("Reacceptance needs new check", local(process), [False])
        start()
        stop()
        process.send_signal(signal.SIGSTOP)
        try:
            expect("Stalled JVM initially fresh", local(process), [True])
            time.sleep(ttl + .2)
            expect("Stalled JVM expires", local(process), [False])
        finally:
            process.send_signal(signal.SIGCONT)
        start()
        stop()
        process.kill()
        process.wait()
        expect("Crash leaves marker", stamp.exists(), [True])
        expect("Dead JVM rejected", local(process), [False])
    finally:
        if checker and checker.is_alive():
            stop()


def replacement(process, probe, expect, wait_for):
    expect("Previous JVM marker", local(process), [False])
    owner, start, _ = stamp.read_text().split()
    stamp.write_text(f"{owner} {start} {time.monotonic_ns()}")
    expect("Even fresh previous identity rejected", local(process), [False])
    expect("Replacement authenticated", probe(), ["200"])
    time.sleep(.2)
    expect("Replacement fresh", local(process), [True])
    process.stdin.write("close\n")
    process.stdin.flush()
    wait_for("closing")
    expect("Context closing", local(process), [False])
    Path("resume-close").touch()
    process.wait(timeout=25)


if __name__ == "__main__":
    sys.exit(0 if check(sys.argv[1]) else 1)
