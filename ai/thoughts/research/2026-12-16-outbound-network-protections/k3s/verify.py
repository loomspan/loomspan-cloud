"""Repeat the matrix and check initial traffic from newly scheduled Java pods."""
from measure import *

def verify():
    for case in ["open","current","deny","candidate"]:
        policy["spec"]["egress"] = cases[case]
        apply(policy)
        time.sleep(5)
        row = sample(case+"-repeat")
        first = json.loads((state/(case+".json")).read_text())
        for src, attempts in row.items():
            allowed = {k for k,v in attempts.items() if v=="ok"}
            before = {k for k,v in first[src].items() if v=="ok"}
            if allowed != before:
                raise RuntimeError(f"{case} {src}: inconsistent {allowed ^ before}")
            if (case=="open" or src in ("control","backend")) and len(allowed)!=len(attempts):
                raise RuntimeError(f"Unreachable control {src} {case}")
    print("Control and repeat matrices agree",flush=True)

def startup():
    template = json.loads(kube("get","pod","engine","-o","json"))["spec"]["containers"][0]
    pods_to_check = {}
    for i in range(8):
        name = "first-"+str(i)
        command = ["java","-Xmx32m","-cp","/lab","Probe",
                   "backend:"+pods["backend"]+":18080","external:192.0.2.88:18080"]
        c = {k:template[k] for k in ("name","image","securityContext","volumeMounts","imagePullPolicy")}
        c["command"]=command
        pods_to_check[name] = item("Pod",name,dict(nodeName=nodes[i%2][0],restartPolicy="Never",
              automountServiceAccountToken=False,containers=[c],
              volumes=[dict(name="lab",configMap=dict(name="probe"))]),role="engine",test="startup")
    apply(dict(apiVersion="v1",kind="List",items=list(pods_to_check.values())))
    def done():
        rows = json.loads(kube("get","pods","-l","test=startup","-o","json"))["items"]
        return len(rows)==8 and all(r["status"]["phase"]=="Succeeded" for r in rows)
    wait("Eight startup pods finished",done)
    data = {p:kube("logs",p) for p in pods_to_check}
    print(data,flush=True)
    (state/"startup.json").write_text(json.dumps(data,indent=2))

if __name__=="__main__":
    verify()
    startup()
