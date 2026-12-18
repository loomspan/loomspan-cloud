from cluster import *
import base64

def apply(obj):
    kube("apply","-f","-",data=json.dumps(obj))

def item(kind,name,spec,**labels):
    return dict(apiVersion="v1",kind=kind,metadata=dict(name=name,labels=labels),spec=spec)

def service(name,selector,port,target):
    apply(item("Service",name,dict(selector={"role":selector},ports=[
        dict(name=p.lower(),protocol=p,port=port,targetPort=target) for p in ("TCP","UDP")])))

def pod(name,node,role,host=False):
    ports = ["18080","30081"] if host else ["18080","8443","2049"]
    container = dict(name="fixture",image=jre,imagePullPolicy="Never",
        command=["java","-Xmx32m","-cp","/lab","Probe","serve",*ports],
        volumeMounts=[dict(name="lab",mountPath="/lab",readOnly=True)],
        securityContext=dict(runAsNonRoot=True,runAsUser=10001,allowPrivilegeEscalation=False,
          capabilities=dict(drop=["ALL"]),seccompProfile=dict(type="RuntimeDefault")))
    apply(item("Pod",name,dict(nodeName=node,hostNetwork=host,automountServiceAccountToken=False,
        enableServiceLinks=False,containers=[container],volumes=[dict(name="lab",configMap=dict(name="probe"))]),role=role))

def fixtures():
    run = sp.run
    run(["javac","--release","21","-d",state,base/"Probe.java"],check=True)
    bytecode = (state/"Probe.class").read_bytes()
    apply(dict(apiVersion="v1",kind="ConfigMap",metadata={"name":"probe"},
               binaryData={"Probe.class":base64.b64encode(bytecode).decode()}))
    for name,node,role in [("engine",a,"engine"),("control",a,"control"),("backend",a,"backend"),
                           ("remote",b,"remote"),("dns",b,"dns"),("engine-b",b,"engine")]:
        pod(name,node,role)
    pod("node-a",a,"node-a",True)
    pod("node-b",b,"node-b",True)
    service("backend","backend",8080,18080)
    service("remote","remote",443,18080)
    service("nfs","remote",2049,2049)
    service("dns","dns",53,18080)
    service("other53","backend",53,18080)
    # Isolated Docker bridges model three address ranges outside Kubernetes.
    docker("run","-d","--pull=never","--name",outside,"--label",label,"--network",scope,
           "--ip",net+"20","--user","10001:10001","--entrypoint","sh",jre,
           "-ec","while [ ! -f /tmp/Probe.class ]; do sleep 1; done; exec java -cp /tmp Probe serve 18080 2049")
    for suffix,prefix,last in [("-test","192.0.2.","88"),("-meta","169.254.169.","254")]:
        docker("network","create","--internal","--label",label,"--subnet",prefix+"0/24",scope+suffix)
        for node,ip in [(outside,last),(a,"10"),(b,"11")]:
            docker("network","connect","--ip",prefix+ip,scope+suffix,node)
    docker("cp",str(state/"Probe.class"),outside+":/tmp/Probe.class")
    apply(item("Service","nodeport",dict(type="NodePort",selector={"role":"backend"},ports=[
        dict(name=p.lower(),protocol=p,port=18080,targetPort=18080,nodePort=30080) for p in ("TCP","UDP")])))
    wait("Pods ready",lambda: len([p for p in json.loads(kube("get","pods","-o","json"))["items"]
         if any(c.get("ready") for c in p["status"].get("containerStatuses",[]))])==8)
    print(kube("get","pods","-o","wide"))
    print(kube("get","svc"))

if __name__=="__main__":
    fixtures()
