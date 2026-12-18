"""Simultaneous recovery in the private Docker fixture. Never uses host kubectl."""
from actual import *
from concurrent.futures import ThreadPoolExecutor

phase=sys.argv[2]
service="10.43.0.88"
parts=[(mg,"management","cloud"),(en,"execution-engine","execution-engine")]

def check_nodes():
    for node,_ in nodes:
        if docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)!=scope:
            raise RuntimeError("wrong node")

def bootstrap(idx=0):
    management=setup(template_only=True)
    ingress(True)
    svc=item("Service","lab-receiver",dict(clusterIP=service,
        selector={"app.kubernetes.io/name":"loomspan-cloud"},ports=[dict(port=18080)]))
    svc["metadata"]["namespace"]=mg
    apply(svc)
    spec=management["spec"]
    cloud,db=spec["containers"]
    cloud["command"]=["/app/driver","-test.v","-test.run=^TestNetworkRecovery$","-test.timeout=25m"]
    docker("exec",a,"mkdir","-p","/lab-store/packs","/lab-pg")
    docker("exec",a,"chown","-R","10001:10001","/lab-store")
    db["volumeMounts"]=[]
    for container,key,mount in [(cloud,"store","/store"),(db,"pgdata","/var/lib/postgresql/data")]:
        spec["volumes"].append(dict(name=key,hostPath=dict(path="/lab-"+("pg" if key=="pgdata" else "store"),type="Directory")))
        container["volumeMounts"].append(dict(name=key,mountPath=mount))
    (state/"management.json").write_text(json.dumps(management))
    start_pair(idx)

def start_pair(idx):
    pod=launch(idx,target=service)
    if phase.startswith("guard-"):
        from guard_setup import protect
        protect(pod)
    apply(dict(apiVersion="v1",kind="List",items=[json.loads((state/"management.json").read_text()),pod]))

def stop_pair():
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda p:kube("delete","pod","-n",p[0],p[1],"--grace-period=4","--ignore-not-found"),parts))

def logs(p):
    ns,name,c=p
    return kube("logs","-n",ns,name,"-c",c)

def sample(tag):
    def got_request():
        log=logs(parts[0])
        if "FAIL" in log: raise ValueError(log[-600:])
        return "200/" in log
    wait("invocation",got_request,150)
    time.sleep(2)
    save(tag)

def save(tag):
    for p in parts:
        log=logs(p)
        (state/(tag+"-"+p[2]+".log")).write_text(log)
        print(*[s for s in log.splitlines() if s.startswith("LAB ") and "canary" not in s][:16],sep="\n",flush=True)

def restart(disable):
    def identities():
        return [kube("get","pod","-n",ns,name,"-o","jsonpath={.status.containerStatuses[0].containerID}") for ns,name,c in parts]
    old=identities()
    # Change only the disposable K3s server's configuration.
    docker("exec",a,"mkdir","-p","/etc/rancher/k3s")
    docker("exec","-i",a,"sh","-c","cat >/etc/rancher/k3s/config.yaml",
           data="disable-network-policy: "+str(disable).lower()+"\n")
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda node:docker("stop","-t","5",node),[a,b]))
    docker("start",a,b)
    wait("API restored",lambda:kube("get","node",a,"-o","name"))
    wait("new containers",lambda:all(new and new!=prev for new,prev in zip(identities(),old)))
    wait("fresh engine logs",lambda:" launch" in logs(parts[1]))
    print(kube("get","networkpolicy","-A"),flush=True)

check_nodes()
if phase in ("initial","guard-initial"): bootstrap()
elif phase in ("guard-cross","guard-same"):
    stop_pair()
    start_pair(1 if phase=="guard-cross" else 0)
elif phase=="guard-restart": restart(True)
elif phase=="guard-combined": restart(False)
elif phase=="worker-start": bootstrap(1)
elif phase in ("restart","cross-reboot","disabled","recover"): restart(phase=="disabled")
elif phase in ("cross","same","delayed"):
    stop_pair()
    if phase=="delayed":
        policies(False)
        ingress(False)
    start_pair(0 if phase=="same" else 1)
elif phase=="snapshot":
    save(sys.argv[3])
    sys.exit()
elif phase=="loss":
    policies(False)
    ingress(False)
    time.sleep(5)
    save("loss")
    sys.exit()
elif phase=="repair":
    policies(True)
    ingress(True)
    time.sleep(5)
    save(sys.argv[3] if len(sys.argv)>3 else "repair")
    sys.exit()
else: raise ValueError(phase)
sample(phase)
for node,_ in nodes:
    count=docker("exec",node,"iptables-save").count("KUBE-NWPLCY")
    print(node,"policy references",count,flush=True)
    if phase=="guard-combined":
        wait("policy enforcement on "+node,lambda:"KUBE-NWPLCY" in docker("exec",node,"iptables-save"),35)
    elif phase.startswith("guard-"):
        assert count==0
