"""Test a newly joined node with no local setup, then provision it in isolation."""
from installer_trial import *
node=scope+"-c"
if phase=="join":
    token=docker("exec",a,"cat","/var/lib/rancher/k3s/server/node-token")
    docker("run","--pull=never","-d","--privileged","--network",scope,"--ip",net+"12",
           "--name",node,"--hostname",node,"--label",label,"--env","K3S_TOKEN="+token,
           "--entrypoint","/bin/sh",k3s,"-ec",
           'ip route add default via '+net+'1 || true; exec k3s "$@"',
           "node","agent","--server=https://"+net+"10:6443","--node-ip="+net+"12",
           "--flannel-iface=eth0","--snapshotter=overlayfs","--pause-image=docker.io/"+pause,
           "--disable-default-registry-endpoint")
    wait("agent registered",lambda:kube("get","node",node,"-o","name"))
    with sp.Popen(["docker","save",pause,image],stdout=sp.PIPE) as archive:
        sp.run(["docker","exec","-i",node,"ctr","-n","k8s.io","images","import",
                "--snapshotter","overlayfs","-"],stdin=archive.stdout,check=True,stdout=sp.DEVNULL)
        assert archive.wait()==0
    wait("node ready",lambda:kube("get","node",node,"-o",'jsonpath={.status.conditions[?(@.type=="Ready")].status}')=="True")
    sys.exit()

assert docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)==scope
if phase=="prepare-worker":
    old=serving(v1)
    pod=template_for(node,v1)
    pod["metadata"].update(name="unprepared",labels={"role":"preflight"})
    spec=pod["spec"]
    spec["volumes"]=[]
    c=spec["containers"][0]
    for key in ["env","args","readinessProbe","volumeMounts","ports"]: c.pop(key)
    c["command"]=["/bin/true"]
    kube("create","-f","-",data=json.dumps(pod))
    try:
        def failed():
            events=kube("get","events","-n",en,"--field-selector","involvedObject.name=unprepared")
            (state/"unprepared.log").write_text(events)
            return "FailedCreatePodSandBox" in events and handler in events
        wait("missing handler detected",failed,25)
    finally:
        kube("delete","pod","-n",en,"unprepared","--grace-period=1")
    assert serving(v1)==old
    # Identical clean K3s build only. Refuse to overwrite existing admin configuration.
    for path in [plugin,template,conf,"/lab-guard.nft"]:
        docker("exec",node,"test","!","-e",path)
    for path in ["agent/etc/cni/net.d/10-flannel.conflist"]:
        assert docker("exec",a,"cat",rootdir+path)==docker("exec",node,"cat",rootdir+path)
    docker("exec",node,"mkdir","-p","/lab-cni")
    for path in [plugin,conf,"/lab-guard.nft",template]:
        dest=str(state/Path(path).name)
        docker("cp",a+":"+path,dest)
        docker("cp",dest,node+":"+path)
        docker("exec",node,"chown","0:0",path)
    docker("restart","-t","4",node)
    wait("new handler",lambda:handler in docker("exec",node,"crictl","info"))
if phase in ("prepare-worker","verify-worker"):
    old=serving(v1)
    # The new worker has no route yet to the synthetic Internet fixture.
    assert probe(node,v1)==two
    print("guard present but outside route unavailable",flush=True)
    docker("network","connect","--ip","192.0.2.12",scope+"-test",node)
    assert probe(node,v1)==one
    assert serving(v1)==old
    deploy(node,v1,"recovery")
    serving(v1)
    print("restored on prepared replacement",flush=True)
