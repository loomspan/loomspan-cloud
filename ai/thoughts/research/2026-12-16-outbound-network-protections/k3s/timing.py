"""Repeat connections from fresh JVMs in each of four long-running pods."""
from measure import *

if json.loads(kube("get","networkpolicy","experiment","-o","json"))["spec"] != dict(policy["spec"],egress=cases["candidate"]):
    raise RuntimeError("Expected candidate installed before startup")
rows = []
for i in range(4):
    name = "timed-"+str(i)
    cmd = ("java -Xmx32m -cp /lab Probe backend:"+pods["backend"]+":18080 external:192.0.2.88:18080")
    script = "set -e; for delay in 0 2 6 10; do sleep $delay; date +%s; "+cmd+"; done; sleep 300"
    container = dict(name="fixture",image=jre,imagePullPolicy="Never",command=["sh","-c",script],
        volumeMounts=[dict(name="lab",mountPath="/lab",readOnly=True)],
        securityContext=dict(runAsNonRoot=True,runAsUser=10001,allowPrivilegeEscalation=False,
          capabilities=dict(drop=["ALL"]),seccompProfile=dict(type="RuntimeDefault")))
    rows.append(item("Pod",name,dict(nodeName=nodes[i%2][0],restartPolicy="Never",
        automountServiceAccountToken=False,containers=[container],volumes=[dict(name="lab",configMap=dict(name="probe"))]),
        role="engine",test="timed"))
apply(dict(apiVersion="v1",kind="List",items=rows))
def finished():
    return all(kube("logs",row["metadata"]["name"]).count("external tcp")==4 for row in rows)
wait("Same-pod trials complete",finished,90)
result = {}
for row in rows:
    name = row["metadata"]["name"]
    result[name] = kube("logs",name)
    print(name,result[name],flush=True)
(state/"timing.json").write_text(json.dumps(result,indent=2))
