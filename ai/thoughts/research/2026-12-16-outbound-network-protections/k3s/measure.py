from fixtures import *
from concurrent.futures import ThreadPoolExecutor

pods = {p["metadata"]["name"]:p["status"]["podIP"] for p in json.loads(kube("get","pods","-o","json"))["items"]}
svc = {s["metadata"]["name"]:s["spec"]["clusterIP"] for s in json.loads(kube("get","svc","-o","json"))["items"]}
targets = dict(backend=(pods["backend"],18080),backendSvc=(svc["backend"],8080),
    remote=(pods["remote"],18080),remoteSvc=(svc["remote"],443),
    nodeA=(net+"10",18080),nodeB=(net+"11",18080),
    nodeRangeA=(net+"10",30081),nodeRangeB=(net+"11",30081),
    nodePortA=(net+"10",30080),nodePortB=(net+"11",30080),
    bridgeA=("10.42.0.1",18080),bridgeB=("10.42.1.1",18080),
    apiDirect=(net+"10",6443),apiService=(svc["kubernetes"],443),
    nfs=(pods["remote"],2049),nfsSvc=(svc["nfs"],2049),
    dns=(svc["dns"],53),other53=(svc["other53"],53),
    private=(net+"20",18080),metadata=("169.254.169.254",18080),
    outside=("192.0.2.88",18080),outsideNfs=("192.0.2.88",2049))
def test(name):
    routes = dict(targets,loopback=("127.0.0.1",8443),own=(pods[name],8443))
    if name=="backend":
        routes = {dest:(pods[dest],8443) for dest in ("engine","engine-b")}
    results = {}
    lines = kube("exec",name,"--","java","-cp","/lab","Probe",
                 *[f"{k}:{ip}:{port}" for k,(ip,port) in routes.items()])
    for line in lines.splitlines():
        k,p,value = line.split()
        results[k+"."+p] = value
    assert len(results)==sum(1 if k.startswith("api") else 2 for k in routes)
    return results

def sample(label):
    names = ["control","engine","engine-b","backend"]
    with ThreadPoolExecutor(max_workers=4) as pool:
        res = dict(zip(names,pool.map(test,names)))
    (state/(label+".json")).write_text(json.dumps(res,indent=2))
    for name,values in res.items():
        print(label,name,"open",",".join(sorted(k[:-4] for k,v in values.items() if v=="ok" and k.endswith(".tcp"))),
              "UDP differs", [k for k,v in values.items() if k.endswith(".udp") and (v=="ok")!=(values[k[:-3]+"tcp"]=="ok")],
              "failures",set(values.values())-{"ok"},flush=True)
    return res

policy = dict(apiVersion="networking.k8s.io/v1",kind="NetworkPolicy",metadata={"name":"experiment"},
              spec=dict(podSelector={"matchLabels":{"role":"engine"}},policyTypes=["Egress"]))
ports = [dict(protocol=p,port=start,endPort=end) for p in ["TCP","UDP"] for start,end in [(1,2048),(2050,65535)]]
public = {"ipBlock":{"cidr":"0.0.0.0/0","except":["10.0.0.0/8","172.16.0.0/12","192.168.0.0/16","127.0.0.0/8","169.254.0.0/16","100.64.0.0/10"]}}
dns = {"podSelector":{"matchLabels":{"role":"dns"}}}
cases = {"open":[{}],"current":[{"ports":ports}],"candidate":[{"to":[public],"ports":ports},
         {"to":[dns],"ports":[dict(protocol=p,port=18080) for p in ["TCP","UDP"]]}],"deny":[]}
if __name__=="__main__":
    for case in sys.argv[2:] or cases:
        policy["spec"]["egress"]=cases[case]
        apply(policy)
        time.sleep(4)
        sample(case)
