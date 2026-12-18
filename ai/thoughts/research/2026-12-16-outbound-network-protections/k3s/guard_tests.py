"""Fault injection on disposable node A, transport checks on both nodes."""
from guard_setup import *

def check_failure(mode):
    check(a)
    name="fault-"+mode
    pod=protect(launch(0,target="10.43.0.88"))
    pod["metadata"].update(name=name,labels={"role":"guard-test"})
    spec=pod["spec"]
    spec["restartPolicy"]="Never"
    spec["containers"][0].pop("readinessProbe")
    if mode=="omitted":
        spec.pop("runtimeClassName")
    if mode=="stale":
        put(a,"/lab-guard.nft",rules()+"\n# previous revision\n")
    if mode=="invalid":
        put(a,"/lab-guard.nft","invalid syntax\n")
    if mode=="missing":
        docker("exec",a,"mv",plugin,plugin+".off")
    try:
        apply(pod)
        def failure():
            obj=json.loads(kube("get","pod",name,"-n",en,"-o","json"))
            status=obj["status"]
            if status["phase"]=="Running" or status["phase"]=="Succeeded":
                raise ValueError("unexpected launch: "+name)
            if mode in ("stale","omitted"):
                if status["phase"]!="Failed": return False
                logs=kube("logs",name,"-n",en)
                assert logs=="guard-missing" and status["containerStatuses"][0]["state"]["terminated"]["exitCode"]==78
                return logs
            events=kube("get","events","-n",en,"--field-selector","involvedObject.uid="+obj["metadata"]["uid"])
            (state/(name+".events")).write_text(events)
            assert not any(c.get("containerID") for c in status.get("containerStatuses",[]))
            return "FailedCreatePodSandBox" in events and handler in events
        wait(name+" stopped before Java",failure,35)
    finally:
        if mode=="missing":
            docker("exec",a,"mv",plugin+".off",plugin)
        if mode in ("invalid","stale"): put(a,"/lab-guard.nft",rules())
        kube("delete","pod",name,"-n",en,"--ignore-not-found","--grace-period=1")

def matrix():
    from measure import targets, pods, test
    targets.update(apiKubeletA=(net+"10",10250),apiKubeletB=(net+"11",10250),
                   apiAliasA=("192.0.2.10",30081),apiAliasB=("192.0.2.11",30081))
    cm=json.loads(kube("get","configmap","probe","-o","json"))
    apply(dict(apiVersion="v1",kind="ConfigMap",metadata=dict(namespace=en,name="probe"),binaryData=cm["binaryData"]))
    results={}
    for name,node,control in [("guard-a",a,"engine"),("guard-b",b,"engine-b")]:
        baseline=test(control)
        results[control]=baseline
        print(control,"unreachable",[k for k,v in baseline.items() if v!="ok"],flush=True)
        pod=protect(launch(0,target="10.43.0.88"))
        pod["metadata"].update(name=name,labels={"role":"guard-test"})
        spec=pod["spec"]
        spec["nodeName"]=node
        spec["volumes"]=[dict(name="code",configMap=dict(name="probe"))]
        c=spec["containers"][0]
        c.pop("readinessProbe")
        c["volumeMounts"]=[dict(name="code",mountPath="/lab",readOnly=True)]
        c["command"][2]=c["command"][2].split("exec /bin/bash")[0]+"exec java -cp /lab Probe serve 8443"
        c["args"]=[]
        apply(pod)
        wait(name,lambda:"listening" in kube("logs",name,"-n",en))
        own=kube("get","pod",name,"-n",en,"-o","jsonpath={.status.podIP}")
        routes=dict(targets,own=(own,8443),loopback=("127.0.0.1",8443))
        lines=kube("exec","-n",en,name,"--","java","-cp","/lab","Probe",*[f"{k}:{ip}:{port}" for k,(ip,port) in routes.items()])
        row={k+"."+p:v for k,p,v in (s.split() for s in lines.splitlines())}
        results[name]=row
        print(name,"reachable",[k for k,v in row.items() if v=="ok"],flush=True)
        assert row.keys()==baseline.keys()
        assert {k for k,v in row.items() if v=="ok"}=={"dns.tcp","dns.udp","outside.tcp","outside.udp","loopback.tcp"}
        assert "ok" in kube("exec","backend","--","java","-cp","/lab","Probe","engine:"+own+":8443")
    (state/"guard-matrix.json").write_text(json.dumps(results,indent=2))
    assert all(v=="ok" for name in ("engine","engine-b") for v in results[name].values())

if sys.argv[2]=="faults":
    for mode in ("invalid","stale","omitted","missing"): check_failure(mode)
if sys.argv[2]=="matrix": matrix()
