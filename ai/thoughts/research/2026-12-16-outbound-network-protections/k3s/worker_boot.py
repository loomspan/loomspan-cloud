"""Additional dedicated worker with mandatory pre-agent nftables load."""
from actual import *
node=scope+"-c"
kube("get","node",a)
guard=state/("worker-fixed"+b+".nft")
target="/lab-guard.nft"
if sys.argv[2]=="join":
    token=docker("exec",a,"cat","/var/lib/rancher/k3s/server/node-token")
    docker("create","--pull=never","--privileged","--network",scope,"--ip",net+"12",
           "--name",node,"--hostname",node,"--label",label,"--env","K3S_TOKEN="+token,
           "--entrypoint","/bin/sh",k3s,"-ec",
           'ip route add default via '+net+'1 || true; /bin/aux/nft -f /lab-guard.nft; echo firewall-loaded; exec k3s "$@"',
           "node","agent","--server=https://"+net+"10:6443","--node-ip="+net+"12",
           "--flannel-iface=eth0","--snapshotter=overlayfs","--pause-image=docker.io/"+pause,
           "--disable-default-registry-endpoint")
    docker("cp",str(guard),node+":"+target)
    docker("start",node)
    wait("agent registered",lambda:kube("get","node",node,"-o","name"))
    with sp.Popen(["docker","save",pause,image],stdout=sp.PIPE) as archive:
        sp.run(["docker","exec","-i",node,"ctr","-n","k8s.io","images","import",
                "--snapshotter","overlayfs","-"],stdin=archive.stdout,check=True,stdout=sp.DEVNULL)
        assert archive.wait()==0
    wait("worker ready",lambda:kube("get","node",node,"-o",'jsonpath={.status.conditions[?(@.type=="Ready")].status}')=="True")
    sys.exit()
assert docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)==scope

def instance():
    return kube("get","pod","-n",en,"execution-engine","-o","jsonpath={.status.containerStatuses[0].containerID}")
def logs():
    return kube("logs","-n",en,"execution-engine")
def cloud():
    return kube("logs","-n",mg,"management","-c","cloud")
def verify(tag):
    wait("invoked",lambda:" invoke " in logs())
    time.sleep(4)
    engine_log=logs()
    (state/(tag+".log")).write_text(engine_log)
    print([s for s in engine_log.splitlines() if s.startswith("LAB ")][:9],flush=True)
    assert "table ip lab_guard" in docker("exec",node,"nft","list","tables")
    assert "KUBE-NWPLCY" not in docker("exec",node,"iptables-save")
    assert " invoke blocked" in engine_log and " connected" not in engine_log
    assert " accepted " not in cloud()[len(before):]
    assert "200/blocked" in cloud()
    print(docker("exec",node,"nft","list","table","ip","lab_guard"),flush=True)

before=cloud()
kube("delete","pod","-n",en,"execution-engine","--grace-period=4")
pod=launch(1,target="10.43.0.88")
pod["spec"]["nodeName"]=node
apply(pod)
verify("preload")
old=instance()
docker("restart","-t","4",node)
wait("new container",lambda:instance() not in ("",old))
verify("preload-reboot")
(state/"preload-cloud.log").write_text(cloud()[len(before):])
