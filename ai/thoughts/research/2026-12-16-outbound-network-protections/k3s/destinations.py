"""Transport matrix for the disposable actual.py lab. Never uses host kubectl."""
from actual import *

namekey = "app.kubernetes.io/name"
worker = "loomspan-retention"
busy = "busybox:1.37.0"
proxy = "traefik:v3.8"
storage = "storage-lab"
budget = "60000000000"

def load_images():
    for node,_ in nodes:
        if docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)!=scope:
            raise RuntimeError("wrong node")
        with sp.Popen(["docker","save",busy,*([proxy] if node==b else [])],stdout=sp.PIPE) as archive:
            sp.run(["docker","exec","-i",node,"ctr","-n","k8s.io","images","import",
                    "--snapshotter","overlayfs","-"],stdin=archive.stdout,check=True,stdout=sp.DEVNULL)
            assert archive.wait()==0

def getip(ns,name,resource="pod"):
    field = ".status.podIP" if resource=="pod" else ".spec.clusterIP"
    return kube("get",resource,name,"-n",ns,"-o","jsonpath={"+field+"}")

def create(ns,name,node,role,cmd,img=busy,host=False,extra=None,**options):
    c=dict(name="fixture",image=img,imagePullPolicy="Never",command=cmd,
        securityContext=dict(runAsNonRoot=True,runAsUser=10001,allowPrivilegeEscalation=False,
            capabilities=dict(drop=["ALL"]),seccompProfile=dict(type="RuntimeDefault")))
    if extra: c.update(extra)
    obj=item("Pod",name,dict(nodeName=node,containers=[c],restartPolicy="Never",
        hostNetwork=host,automountServiceAccountToken=False,**options),**{namekey:role})
    obj["metadata"]["namespace"]=ns
    if role=="loomspan-cloud":
        obj["metadata"]["labels"]["loomspan.ai/invoke-budget-ns"]=budget
    apply(obj)

def http(ns,name,node,role,ports,host=False,extra=None):
    cmd="mkdir /tmp/www; echo fixture >/tmp/www/readyz; cd /tmp/www; "
    cmd+=" ".join("httpd -p "+str(p)+";" for p in ports)+" exec sleep 3600"
    create(ns,name,node,role,["sh","-ec",cmd],host=host,extra=extra)

def ready(ns,name):
    kube("wait","-n",ns,"--for=condition=Ready","pod/"+name,"--timeout=25s")

def prepare():
    kube("delete","pod","-n",mg,"management","--wait=false","--ignore-not-found")
    kube("delete","networkpolicy","-n",en,"loomspan-engine-workload-egress","--ignore-not-found")
    apply(dict(apiVersion="v1",kind="Namespace",metadata=dict(name=storage)))
    backend,*services=yaml.safe_load_all((manifest/"backend.yaml").read_text().replace("__POSTGRES_CA_ITEM__",""))
    c=backend["spec"]["template"]["spec"]["containers"][0]
    http(mg,"backend",a,"loomspan-cloud",[8080,8081,18080],extra={k:c[k] for k in ["ports","readinessProbe"]})
    http(mg,"aux",b,"other",[18080])
    http(storage,"share",b,"share",[2049])
    http("default","unprotected",b,"other",[18080])
    http("default","host",a,"node",[18081],host=True)
    services.append(yaml.safe_load((manifest/"invoke-service.yaml").read_text().replace("__PUBLIC_NANOS__",budget)))
    for svc in services: apply(svc)
    svc=item("Service","share",dict(selector={namekey:"share"},ports=[dict(port=2049)]))
    svc["metadata"]["namespace"]=storage
    apply(svc)
    for ns,name in [(mg,"backend"),(mg,"aux"),(storage,"share"),("default","unprotected"),("default","host")]:
        ready(ns,name)
    ip=getip(mg,"backend")
    endpoints=dict(http=ip+":8080",ret=ip+":8081",extra=ip+":18080",
        cloud=getip(mg,"loomspan-cloud","svc")+":8080",
        invoke=getip(mg,"loomspan-invoke-"+budget,"svc")+":8080",
        retention=getip(mg,"loomspan-retention-api","svc")+":8081",
        aux=getip(mg,"aux")+":18080",share=getip(storage,"share")+":2049",
        nfs=getip(storage,"share","svc")+":2049",host=net+"10:18081",
        peer=getip("default","unprotected")+":18080")
    routers,servers={},{}
    for key in ["http","cloud","invoke","retention"]:
        routers[key]=dict(rule="Host(\x60"+key+".example.test\x60)",service=key)
        servers[key]=dict(loadBalancer=dict(servers=[dict(url="http://"+endpoints[key])]))
    apply(dict(apiVersion="v1",kind="ConfigMap",metadata=dict(name="route-lab",namespace="kube-system"),
        data={"routes.yaml":yaml.safe_dump(dict(http=dict(routers=routers,services=servers)))}))
    create("kube-system","proxy",b,"traefik",["traefik","--entrypoints.web.address=:8000",
        "--providers.file.filename=/etc/lab/routes.yaml","--serversTransport.forwardingTimeouts.dialTimeout=1s",
        "--global.checknewversion=false"],proxy,extra=dict(volumeMounts=[dict(name="routes",mountPath="/etc/lab")]),
        volumes=[dict(name="routes",configMap={"name":"route-lab"})])
    ready("kube-system","proxy")
    endpoints["proxy"]=getip("kube-system","proxy")+":8000"
    (state/"endpoints.json").write_text(json.dumps(endpoints))
    print(endpoints,flush=True)

def batch(tag,count=4):
    targets=json.loads((state/"endpoints.json").read_text())
    addr=targets.pop("proxy")
    cmds=[]
    for key,dest in targets.items():
        cmds.append(f'(code=$(curl -s --max-time 2 -o /dev/null -w "%{{http_code}}" http://{dest}/readyz); echo {key} $code) &')
    for key in ["http","cloud","invoke","retention"]:
        cmds.append(f'(code=$(curl -s --max-time 3 -H "Host: {key}.example.test" -o /dev/null -w "%{{http_code}}" http://{addr}/readyz); echo via-{key} $code) &')
    cmd=["bash","-c","\n".join(cmds)+"\nwait"]
    rows=[(en,"engine"+str(i),nodes[i%2][0],"execution-engine",False) for i in range(count)]
    rows.extend([(mg,"retainer",b,worker,False),(mg,"local",a,worker,False),
        (en,"wrongns",a,"traefik",False),("kube-system","wrongpod",b,"other",False),
        ("default","node-a",a,"node",True),("default","node-b",b,"node",True)])
    for ns,name,node,role,host in rows:
        create(ns,tag+"-"+name,node,role,cmd,image,host)
    results={}
    for ns,name,*_ in rows:
        p=tag+"-"+name
        kube("wait","-n",ns,"--for=jsonpath={.status.phase}=Succeeded","pod/"+p,"--timeout=25s")
        result=dict(line.split() for line in kube("logs","-n",ns,p).splitlines())
        assert len(result)==len(cmds)
        results[name]=result
        print(tag,name," ".join(k for k,v in result.items() if v=="200"),flush=True)
    (state/(tag+".json")).write_text(json.dumps(results,indent=2))
    ready(mg,"backend")

def share_policy():
    apply(dict(apiVersion="networking.k8s.io/v1",kind="NetworkPolicy",
        metadata=dict(name="share-test",namespace=storage),
        spec=dict(podSelector={"matchLabels":{namekey:"share"}},policyTypes=["Ingress"],ingress=[])))

def retention():
    targets=json.loads((state/"endpoints.json").read_text())
    cmd=[]
    for key in ["ret","retention","cloud"]:
        cmd.append(f'(for i in 1 2 3 4 5 6; do code=$(curl -s --max-time 1 -o /dev/null -w "%{{http_code}}" http://{targets[key]}/readyz); echo {key} $i $code; sleep 1; done) &')
    for i in range(4):
        create(mg,"worker"+str(i),nodes[i%2][0],worker,["bash","-c","\n".join(cmd)+"\nwait"],image)
    for i in range(4):
        name="worker"+str(i)
        kube("wait","-n",mg,"--for=jsonpath={.status.phase}=Succeeded","pod/"+name,"--timeout=25s")
        lines=kube("logs","-n",mg,name)
        print(name,sorted(lines.splitlines()),flush=True)
        (state/(name+".log")).write_text(lines)

def replacements():
    kube("delete","networkpolicy","-n",en,"loomspan-engine-workload-egress","--ignore-not-found")
    sp.run(["javac","--release","21","-d",state,base/"Replacement.java"],check=True)
    apply(dict(apiVersion="v1",kind="ConfigMap",metadata=dict(name="monitor",namespace=en),
          binaryData={"Replacement.class":base64.b64encode((state/"Replacement.class").read_bytes()).decode()}))
    create(en,"monitor",a,"lab",["java","-cp","/lab","Replacement"],jre,
        extra=dict(volumeMounts=[dict(name="code",mountPath="/lab")]),
        volumes=[dict(name="code",configMap={"name":"monitor"})])
    wait("monitor",lambda:"listening" in kube("logs","-n",en,"monitor"))
    ip=getip(en,"monitor")
    addr=json.loads((state/"endpoints.json").read_text())["retention"]
    for i in range(4):
        create(mg,"single"+str(i),nodes[i%2][0],worker,["curl","-sS","-o","/dev/null","-w",
            "%{http_code} %{time_total}","--max-time","12","http://"+addr+"/readyz"],image)
    for i in range(4):
        name="single"+str(i)
        wait(name,lambda:kube("get","pod","-n",mg,name,"-o","jsonpath={.status.phase}") in ("Succeeded","Failed"))
        print(name,kube("logs","-n",mg,name),flush=True)
    fresh()

def fresh(tag="fresh",count=6):
    ip=getip(en,"monitor")
    for i in range(count):
        cmd="mkdir /tmp/www; cd /tmp/www; echo fixture >readyz; httpd -p 8080; echo started | nc -w 2 "+ip+" 18082; sleep 300"
        create(mg,tag+str(i),nodes[i%2][0],"loomspan-cloud",["sh","-c",cmd])
    for i in range(count): ready(mg,tag+str(i))
    peers=[getip(mg,tag+str(i)) for i in range(count)]
    wait("all attempts",lambda:sum(line.split()[0] in peers for line in kube("logs","-n",en,"monitor").splitlines())>=12*count,seconds=35)
    logs=kube("logs","-n",en,"monitor")
    (state/(tag+".log")).write_text(logs)
    for peer in peers:
        events=[s for s in logs.splitlines() if s.startswith(peer+" ")]
        assert len(events)==12
        print(peer,events[0],events[-1],flush=True)

def dual():
    policies(True)
    time.sleep(6)
    fresh("dual",4)

def storage_test(tag,blocks):
    apply(dict(apiVersion="networking.k8s.io/v1",kind="NetworkPolicy",
        metadata=dict(name="share-test",namespace=storage),
        spec=dict(podSelector={"matchLabels":{namekey:"share"}},policyTypes=["Ingress"],
            ingress=[{"from":[dict(ipBlock=dict(cidr=ip+"/32")) for ip in blocks],
                      "ports":[dict(protocol="TCP",port=2049)]}])))
    time.sleep(4)
    targets=json.loads((state/"endpoints.json").read_text())
    cmd=["bash","-c","; ".join('curl -s --max-time 2 -o /dev/null -w "%{http_code} " http://'+targets[k]+'/readyz || true' for k in ["share","nfs"])]
    for i in range(4):
        create("default",tag+str(i),nodes[i%2][0],"client",cmd,image,i<2)
    for i in range(4):
        name=tag+str(i)
        kube("wait","-n","default","--for=jsonpath={.status.phase}=Succeeded","pod/"+name,"--timeout=25s")
        print(name,kube("logs",name),flush=True)

if sys.argv[2]=="dual": dual()
if sys.argv[2]=="storage":
    storage_test("nodes",[ip for _,ip in nodes])
    storage_test("overlay",[ip for _,ip in nodes]+["10.42.0.0","10.42.1.0"])
if sys.argv[2]=="replace": replacements()
if sys.argv[2]=="retention": retention()
if sys.argv[2]=="images": load_images()
if sys.argv[2]=="prepare": prepare()
if sys.argv[2]=="baseline": batch("baseline",2)
if sys.argv[2]=="protect":
    ingress(True)
    share_policy()
    time.sleep(5)
    batch("protect",8)
if sys.argv[2]=="combined":
    policies(True)
    time.sleep(5)
    batch("combined",4)
