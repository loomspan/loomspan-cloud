"""Check namespace-wide egress, then add a separate ingress policy to the backend."""
from measure import *
from copy import deepcopy

ns = "engine-lab"
kube("create","namespace",ns)
cm = json.loads(kube("get","configmap","probe","-o","json"))
apply(dict(apiVersion="v1",kind="ConfigMap",metadata={"name":"probe","namespace":ns},binaryData=cm["binaryData"]))
p = deepcopy(policy)
p["metadata"]["namespace"]=ns
p["spec"]["podSelector"]={}
p["spec"]["egress"]=deepcopy(cases["candidate"])
p["spec"]["egress"][1]["to"][0]["namespaceSelector"]={"matchLabels":{"kubernetes.io/metadata.name":"default"}}
apply(p)

def batch(tag):
    time.sleep(5)
    control = test("control")
    print("Control exceptions", {k:v for k,v in control.items() if v!="ok"},flush=True)
    assert all(control[endpoint+"."+proto]=="ok"
               for endpoint in ("backend","remote","outside") for proto in ("tcp","udp"))
    names = [tag+str(i) for i in range(4)]
    rows = []
    for i,name in enumerate(names):
        c = dict(name="fixture",image=jre,imagePullPolicy="Never",
            command=["java","-Xmx32m","-cp","/lab","Probe","backend:"+pods["backend"]+":18080",
                     "remote:"+pods["remote"]+":18080","external:192.0.2.88:18080"],
            volumeMounts=[dict(name="lab",mountPath="/lab",readOnly=True)],
            securityContext=dict(runAsNonRoot=True,runAsUser=10001,allowPrivilegeEscalation=False,
              capabilities=dict(drop=["ALL"]),seccompProfile=dict(type="RuntimeDefault")))
        row = item("Pod",name,dict(nodeName=nodes[i%2][0],restartPolicy="Never",
            automountServiceAccountToken=False,containers=[c],volumes=[dict(name="lab",configMap=dict(name="probe"))]),trial=tag)
        row["metadata"]["namespace"]=ns
        rows.append(row)
    apply(dict(apiVersion="v1",kind="List",items=rows))
    def done():
        items = json.loads(kube("-n",ns,"get","pods","-l","trial="+tag,"-o","json"))["items"]
        return len(items)==4 and all(row["status"]["phase"]=="Succeeded" for row in items)
    wait(tag+" completed",done)
    data = {name:kube("-n",ns,"logs",name) for name in names}
    print(data,flush=True)
    (state/(tag+".json")).write_text(json.dumps(data,indent=2))

batch("namespace")
apply(dict(apiVersion="networking.k8s.io/v1",kind="NetworkPolicy",metadata={"name":"backend-ingress"},
    spec={"podSelector":{"matchLabels":{"role":"backend"}},"policyTypes":["Ingress"],
          "ingress":[{"from":[{"podSelector":{"matchLabels":{"role":"control"}}}]}]}))
batch("ingress")
check = test("backend")
print("Management replies",check)
assert all(v=="ok" for v in check.values())
