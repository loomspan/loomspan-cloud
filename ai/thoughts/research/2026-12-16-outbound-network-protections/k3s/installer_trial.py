"""Exercise node checks and Recreate in the isolated guard lab only."""
from guard_setup import *
from concurrent.futures import ThreadPoolExecutor

for node,_ in nodes: check(node)
service="10.43.0.88"
v1=rules()
v2=v1.replace("192.0.2.11,", "192.0.2.11, 192.0.2.88,")
assert v1!=v2
def digest(data): return hashlib.sha256(data.encode()).hexdigest()

def update(node,data):
    check(node)
    put(node,"/lab-guard.next",data)
    docker("exec",node,"mv","/lab-guard.next","/lab-guard.nft")

def template_for(node,data):
    pod=protect(launch(int(node==b),target=service))
    pod["spec"]["nodeName"]=node
    command=pod["spec"]["containers"][0]["command"]
    command[2]=command[2].replace(digest(v1),digest(data))
    return pod

def probe(node,data):
    name="guard-inspect-"+node[-1]
    obj=template_for(node,data)
    obj["metadata"].update(name=name,labels={"role":"guard-inspector"})
    spec=obj["spec"]
    spec.update(volumes=[],restartPolicy="Never",terminationGracePeriodSeconds=1)
    c=spec["containers"][0]
    for key in ["env","args","readinessProbe","volumeMounts","ports"]: c.pop(key)
    c["command"][2]=c["command"][2].split("exec /bin/bash")[0]+"""
        opens() { timeout 1 bash -c 'echo inspector >/dev/tcp/'"$1"'/'"$2" 2>/dev/null; }
        if opens 10.43.0.88 18080; then exit 10; fi
        opens """+kube("get","svc","dns","-o","jsonpath={.spec.clusterIP}")+""" 53 || exit 11
        if opens 192.0.2.88 18080; then echo open; else echo closed; fi"""
    kube("create","-f","-",data=json.dumps(obj))
    try:
        wait(name,lambda:kube("get","pod",name,"-n",en,"-o","jsonpath={.status.phase}") in ("Failed","Succeeded"),25)
        return kube("logs","-n",en,name).replace("\n"," ")
    finally:
        kube("delete","pod",name,"-n",en,"--wait=true")

def preflight(data,expected):
    # The unguarded backend must reach both the private and outside listeners.
    kube("exec","-n",mg,"management","-c","cloud","--","bash","-ec",
         "echo control >/dev/tcp/10.43.0.88/18080; echo control >/dev/tcp/192.0.2.88/18080")
    with ThreadPoolExecutor(2) as pool:
        results=list(pool.map(lambda pair:probe(pair[0],data),nodes))
    print("preflight",("v1" if data==v1 else "v2"),results,flush=True)
    assert results==expected

def deploy(node,data,version):
    pod=template_for(node,data)
    spec=pod["spec"]
    spec["terminationGracePeriodSeconds"]=4
    dep=yaml.safe_load((manifest/"engine.yaml").read_text())
    dep["spec"]["template"]["spec"]=spec
    dep["spec"]["template"]["metadata"]["annotations"]={"lab.loomspan.ai/build":version}
    kube("apply","--server-side","--field-manager=loomspan-installer","-f","-",data=json.dumps(dep))
    wait("rollout",lambda:"successfully rolled out" in kube("rollout","status","-n",en,"deployment/execution-engine","--timeout=5s"),110)

def serving(data):
    name=kube("get","pods","-n",en,"-l","app.kubernetes.io/name=execution-engine","-o","jsonpath={.items[0].metadata.name}")
    wait("restored",lambda:"invoke blocked" in kube("logs","-n",en,name))
    logs=kube("logs","-n",en,name)
    assert " connected" not in logs
    def inside(cmd):
        return kube("exec","-n",en,name,"--","bash","-ec",cmd)
    assert inside("cat /sys/class/net/lo/ifalias")=="loomspan-lab-"+digest(data)
    result=inside("if timeout 1 bash -c 'echo live >/dev/tcp/192.0.2.88/18080' 2>/dev/null; then echo open; else echo closed; fi")
    assert result==("open" if data==v1 else "closed")
    print("serving",name,result,flush=True)
    return name

one="guard-present open"
two="guard-present closed"
miss="guard-missing"
phase=sys.argv[2]
if phase=="before":
    preflight(v1,[one,one])
    serving(v1)
    kube("delete","pod","-n",en,"execution-engine","--grace-period=4")
    deploy(a,v1,"one")
    before=serving(v1)
    deploy(a,v1,"one")
    assert serving(v1)==before
    deploy(a,v1,"two")
    assert serving(v1)!=before
if phase=="upgrade":
    old=serving(v1)
    update(b,v2)
    preflight(v2,[miss,two])
    preflight(v1,[one,miss])
    assert serving(v1)==old
    update(a,v2)
    preflight(v2,[two,two])
    preflight(v1,[miss,miss])
    assert serving(v1)==old
    deploy(b,v2,"three")
    serving(v2)
if phase=="rollback":
    old=serving(v2)
    for node,_ in nodes: update(node,v1)
    preflight(v1,[one,one])
    assert serving(v2)==old
    deploy(a,v1,"two")
    serving(v1)
    cloud=kube("logs","-n",mg,"management","-c","cloud")
    assert "200/connected" not in cloud and not any(s.endswith(" invoke") for s in cloud.splitlines())
    (state/"installer-cloud.log").write_text(cloud)
