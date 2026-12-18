"""Two disposable K3s nodes. No host kubeconfig, published ports or host network."""
import json, secrets, subprocess as sp, sys, time
from pathlib import Path

base = Path(__file__).resolve().parent
k3s = "rancher/k3s:v1.37.3-k3s1"
pause = "rancher/mirrored-pause:3.6"
jre = "eclipse-temurin:21-jre-alpine"
state = Path(sys.argv[1]).resolve()
scope = state.name
if not scope.startswith("ls-net-") or not scope.replace("-", "").isalnum() or state.parent != Path("/tmp"):
    raise ValueError("Use a unique /tmp/ls-net-... working directory")
a, b, outside = (scope+"-"+s for s in ("a","b","outside"))
label = "loomspan.fixture="+scope
net = "172.29.241."
nodes = [(a, net+"10"), (b, net+"11")]

def docker(*args, data=None, timeout=60):
    cmd = ["docker",*args]
    result = sp.run(cmd, input=data, capture_output=True, text=True, timeout=timeout)
    if result.returncode:
        raise RuntimeError(result.stderr[-1500:]+result.stdout[-500:])
    return result.stdout.strip()

def kube(*args, data=None, timeout=60):
    if docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',a)!=scope:
        raise RuntimeError("Fixture label mismatch")
    return docker("exec","-i",a,"kubectl","--request-timeout=30s",*args,data=data,timeout=timeout)

def wait(description, test, seconds=120):
    until = time.monotonic()+seconds
    last = ""
    while time.monotonic() < until:
        try:
            if test():
                print(description, flush=True)
                return
        except RuntimeError as error:
            last = str(error)
        time.sleep(2)
    raise RuntimeError(description+" timed out "+last)

def cleanup():
    for cid in docker("ps","-aq","--filter","label="+label).splitlines():
        docker("rm","-fv",cid)
    for name in docker("network","ls","--filter","label="+label,"--format","{{.Name}}").splitlines():
        if name in (scope, scope+"-test", scope+"-meta"):
            docker("network","rm",name)

def start(*server_flags):
    state.mkdir(mode=0o700)
    docker("network","create","--internal","--label",label,"--subnet",net+"0/24",scope)
    # The private bridge has no uplink. K3s still expects a default interface.
    token = secrets.token_hex(24)
    for node, addr in nodes:
        flags = (["server","--disable=traefik,servicelb,coredns,metrics-server,local-storage",*server_flags] if node==a else
                 ["agent","--server=https://"+net+"10:6443"])
        docker("run","--pull=never","-d","--privileged","--network",scope,"--ip",addr,
               "--name",node,"--hostname",node,"--label",label,"--env","K3S_TOKEN="+token,
               "--entrypoint","/bin/sh", k3s,"-ec",
               'ip route add default via '+net+'1 || true; exec k3s "$@"',"node",*flags,
               "--node-ip="+addr,"--flannel-iface=eth0","--snapshotter=overlayfs",
               "--pause-image=docker.io/"+pause,"--disable-default-registry-endpoint")
        wait(node+" registered",lambda: kube("get","node",node,"-o","name"))
        with sp.Popen(["docker","save",pause,jre],stdout=sp.PIPE) as archive:
            sp.run(["docker","exec","-i",node,"ctr","-n","k8s.io","images","import","--snapshotter","overlayfs","-"],
                   stdin=archive.stdout,check=True,stdout=sp.DEVNULL,timeout=120)
            if archive.wait(timeout=30):
                raise RuntimeError("Image export failed")
        wait(node+" ready",lambda: kube("get","node",node,"-o","jsonpath={.status.conditions[?(@.type==\"Ready\")].status}")=="True")
    print(kube("get","nodes","-o","wide"),flush=True)

if __name__=="__main__":
    if sys.argv[2] in ("up","firewall"):
        try:
            if sys.argv[2]=="firewall":
                start("--disable-network-policy")
            else:
                start()
        except BaseException:
            for node,_ in nodes:
                if node in docker("ps","-a","--filter","label="+label,"--format","{{.Names}}").splitlines():
                    print(docker("logs","--tail","8",node)[-900:])
            cleanup()
            raise
    elif sys.argv[2]=="down":
        cleanup()
