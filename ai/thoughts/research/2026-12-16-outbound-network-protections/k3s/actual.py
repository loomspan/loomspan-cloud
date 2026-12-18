"""Run with a fresh cluster.py fixture only."""
from fixtures import *
import os, shutil, tempfile, yaml

root = base.parents[4]
platform = root/"platform"
manifest = platform/"deploy/k3s/manifests"
engine = root/"execution-engine"
image = scope+"-lab:local"
pg = "postgres:16-alpine"
mg, en = "loomspan-management", "loomspan-engine"
late = sys.argv[2]=="late"
destination = sys.argv[2]=="destination"
out = state/"late" if late else state

def build():
    with tempfile.TemporaryDirectory() as work:
        tmp = Path(work)
        app = tmp/"app"
        app.mkdir()
        overlay = tmp/"overlay.json"
        backend = platform/"internal/cloudbackend"
        overlay.write_text(json.dumps({"Replace":{str(backend/"network_lab_test.go"):str(base/"driver.go.txt"),
            str(backend/"network_recovery_test.go"):str(base/"recovery.go.txt")}}))
        sp.run(["go","test","-c","-overlay",overlay,"-o",app/"driver","./internal/cloudbackend"],
            check=True,cwd=platform,env=dict(os.environ,CGO_ENABLED="0",GOPROXY="off"))
        shutil.copy(backend/"testdata/staging/echo-authored.yaml",app)
        jar, = (engine/"target").glob("*SNAPSHOT.jar")
        shutil.copy(jar,app/"engine.jar")
        sp.run(["unzip","-q",jar,"BOOT-INF/classes/*","BOOT-INF/lib/*"],cwd=tmp,check=True)
        sp.run(["javac","-proc:none","--release","21","-cp","BOOT-INF/classes:BOOT-INF/lib/*",
            "-d",app/"extension",base/"NetworkConfiguration.java"],cwd=tmp,check=True)
        shutil.copy(base/"engine.sh",app)
        shutil.copy(engine/"src/main/docker/snapshot-readiness.sh",app)
        (app/"snapshot-readiness.sh").chmod(0o555)
        (tmp/"Dockerfile").write_text("FROM eclipse-temurin:21-jre\nCOPY app /app/\nUSER 10001:10001\n")
        print(docker("build","--network=none","-q","-t",image,"-f",str(tmp/"Dockerfile"),str(tmp),timeout=180))
        for node,_ in nodes:
            if docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)!=scope:
                raise RuntimeError("wrong node")
            with sp.Popen(["docker","save",image,*([pg] if node==a else [])],stdout=sp.PIPE) as save:
                sp.run(["docker","exec","-i",node,"ctr","-n","k8s.io","images","import",
                        "--snapshotter","overlayfs","-"],stdin=save.stdout,check=True,stdout=sp.DEVNULL)
                assert save.wait()==0

def policies(protect):
    for obj in yaml.safe_load_all((manifest/"identity.yaml").read_text()):
        if protect and obj["kind"]=="NetworkPolicy":
            obj["spec"]["egress"][0]["to"]=[{"ipBlock":{"cidr":"0.0.0.0/0","except":[
                "10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","127.0.0.0/8","169.254.0.0/16","100.64.0.0/10"]}}]
        apply(obj)

def setup(template_only=False):
    for f in ["namespaces","engine-network-policy"]:
        for obj in yaml.safe_load_all((manifest/(f+".yaml")).read_text()): apply(obj)
    policies(True)
    def secret(ns,name,entries):
        apply(dict(apiVersion="v1",kind="Secret",metadata=dict(namespace=ns,name=name),
            data={k:base64.b64encode(v).decode() for k,v in entries.items()}))
    key = secrets.token_hex(32).encode()
    for ns in [mg,en]: secret(ns,"loomspan-console-api-key",{"api-key":key})
    secret(mg,"lab-password",{"password":secrets.token_hex(24).encode()})
    with tempfile.TemporaryDirectory() as tmp:
        script=(engine/"verify-image.sh").read_text()
        recipe=script[script.index("mkdir -m 755 shared"):script.index("cat >shared/smoke.sh")]
        sp.run(["bash","-eu","-c",recipe],cwd=tmp,check=True,stderr=sp.DEVNULL)
        for role in ["server","readiness","management"]:
            secret(mg if role=="management" else en,"loomspan-engine-"+role+"-tls",
                {k:(Path(tmp)/"shared"/v).read_bytes() for k,v in
                 {"ca.crt":"ca.crt","tls.crt":role+".crt","tls.key":role+".key"}.items()})
    mounts={"engine-tls":"loomspan-engine-management-tls","console":"loomspan-console-api-key","pg":"lab-password"}
    cloud=dict(name="cloud",image=image,imagePullPolicy="Never",command=["sleep","infinity"],
        volumeMounts=[dict(name=k,mountPath="/etc/loomspan/"+k,readOnly=True) for k in mounts],
        env=[dict(name="POD_IP",valueFrom=dict(fieldRef=dict(fieldPath="status.podIP")))] +
            [dict(name="LOOMSPAN_TEST_PG"+k,value=v) for k,v in dict(PORT="5432",USER="postgres",
              DB="loomspan_test_base",PASSWORD_FILE="/etc/loomspan/pg/password").items()])
    db=dict(name="db",image=pg,imagePullPolicy="Never",args=["-c","listen_addresses=127.0.0.1"],
        env=[dict(name="POSTGRES_DB",value="loomspan_test_base"),
            dict(name="POSTGRES_PASSWORD",valueFrom=dict(secretKeyRef=dict(name="lab-password",key="password")))])
    pod=item("Pod","management",dict(nodeName=a,serviceAccountName="loomspan-cloud",containers=[cloud,db],
        volumes=[dict(name=k,secret=dict(secretName=v)) for k,v in mounts.items()]),
        **{"app.kubernetes.io/name":"loomspan-cloud"})
    pod["metadata"]["namespace"]=mg
    if template_only: return pod
    apply(pod)
    wait("DB ready",lambda:"accepting" in kube("exec","-n",mg,"management","-c","db","--","pg_isready","-h","127.0.0.1","-U","postgres"))

def launch(i,target=None):
    template=yaml.safe_load((manifest/"engine.yaml").read_text())["spec"]["template"]
    spec=template["spec"]
    spec["nodeName"]=[a,b,a][i]
    spec["volumes"][0]=dict(name="traces",emptyDir={})
    c=spec["containers"][0]
    c.update(image=image,imagePullPolicy="Never",command=["/bin/bash","/app/engine.sh"])
    if late:
        c["readinessProbe"]["exec"]["command"]=["sh","-c","/app/snapshot-readiness.sh && test -f /tmp/release"]
    c["env"].append(dict(name="TARGET",value=target or kube("get","pod","management","-n",mg,"-o","jsonpath={.status.podIP}")))
    pod=item("Pod","execution-engine",spec,**template["metadata"]["labels"])
    pod["metadata"]["namespace"]=en
    if target: return pod
    apply(pod)

def hold(i,path):
    def inside(*args):
        return kube("exec","-n",en,"execution-engine","--",*args)
    wait("placement while unready",lambda:path.read_text().count(" ready=false")>i)
    wait("published",lambda:" published " in path.read_text())
    version=path.read_text().split(" published ")[1].split()[0]
    script=(engine/"src/main/docker/snapshot-readiness.sh").read_text()
    script=script.split("status=$(")[1].split('instance")')[0]+'instance"'
    script=script.replace("--output /dev/null","").replace("--write-out '%{http_code}'","")
    snapshot='transport=/var/run/loomspan/engine-transport; readiness=/var/run/loomspan/engine-readiness; host=execution-engine.loomspan-engine.svc; '+script
    wait("confirmed version",lambda:version in inside("sh","-ec",snapshot))
    assert " done "+str(i)+" " not in path.read_text()
    print("snapshot confirmed while unready",i,time.time_ns()//1000000,flush=True)
    if i<2:
        policies(True)
        wait("blocked",lambda:"canary blocked" in kube("logs","-n",en,"execution-engine"))
    inside("touch","/tmp/release")

def ingress(enabled):
    for obj in yaml.safe_load_all((base/"management-ingress.yaml").read_text()):
        if enabled:
            apply(obj)
        else:
            kube("delete","networkpolicy","-n",mg,obj["metadata"]["name"])

def run():
    kube("get","pod","management","-n",mg)
    out.mkdir(exist_ok=True)
    path=out/"driver.log"
    with path.open("w") as log:
        driver=sp.Popen(["docker","exec",a,"kubectl","exec","-n",mg,"management","-c","cloud","--",
            "/app/driver","-test.run=^TestNetworkLab$","-test.v"],stdout=log,stderr=sp.STDOUT)
        def saw(msg):
            if msg in path.read_text(): return True
            if driver.poll()!=None: raise ValueError(path.read_text()[-1200:])
        wait("driver ready",lambda:saw(" waiting"))
        for i in range(3):
            if late or i==2:
                if destination:
                    ingress(False)
                policies(False)
                time.sleep(4)
            launch(i)
            if late: hold(i,path)
            wait("invocation "+str(i),lambda:saw(" done "+str(i)+" "))
            logs=kube("logs","-n",en,"execution-engine")
            (out/("engine%d.log"%i)).write_text(logs)
            events=[line.split()[2:] for line in logs.splitlines() if line.startswith("LAB ")]
            print("executor events",[e for e in events if e[0] in ("constructor","host-start","invoke")])
            assert sum(e[0]=="invoke" for e in events)==1
            assert ["invoke","connected" if i==2 else "blocked"] in events
            print(*[line for line in logs.splitlines() if line.startswith("LAB")],sep="\n",flush=True)
            kube("delete","pod","-n",en,"execution-engine","--grace-period=3","--wait=false")
            wait("deleted",lambda:not kube("get","pod","-n",en,"execution-engine","--ignore-not-found"))
        assert driver.wait(timeout=10)==0
        print(*[line for line in path.read_text().splitlines() if "accepted" not in line or "canary" not in line],sep="\n")

if sys.argv[2]=="setup": setup()
if sys.argv[2]=="run": policies(True)
if destination:
    policies(False)
    ingress(True)
    time.sleep(5)
if sys.argv[2] in ("run","late","destination"): run()

if sys.argv[2]=="build": build()
