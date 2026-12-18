"""IPv4 firewall experiments exclusively inside labeled, disposable K3s nodes."""
from measure import *
import csv

phase=sys.argv[2]
targets.update(apiKubeletA=(net+"10",10250),apiKubeletB=(net+"11",10250),
               apiAliasA=("192.0.2.10",30081),apiAliasB=("192.0.2.11",30081))
for node,_ in nodes:
    assert docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)==scope
    assert "KUBE-NWPLCY" not in docker("exec",node,"iptables-save")
    (state/(node+".listeners")).write_text(docker("exec",node,"netstat","-lntu"))

def install(node,source=None,local=False,remove=False):
    cmd=["exec","-i",node]
    if local:
        name="engine" if node==a else "engine-b"
        sandbox=docker("exec",node,"crictl","pods","--name","^"+name+"$","--state","Ready","-q")
        data=json.loads(docker("exec",node,"crictl","inspectp",sandbox))
        assert data["status"]["network"]["ip"]==pods[name]
        cmd+=["nsenter","-t",str(data["info"]["pid"]),"-n"]
        if remove:
            docker(*cmd,"nft","delete","table","ip","lab_guard")
            return
    rules="""table ip lab_guard
flush table ip lab_guard
table ip lab_guard {
 chain protect {
  ct direction reply counter return
  ip daddr DNS meta l4proto { tcp, udp } th dport 53 counter return
  meta l4proto { tcp, udp } th dport 2049 counter drop
  LOCAL
  ALIASES
  ip daddr { 10.0.0.0/8, 172.16.0.0/12, 192.168.0.0/16, 100.64.0.0/10, 169.254.0.0/16, 127.0.0.0/8 } counter drop
 }
 chain early {
  type filter hook HOOK priority -150; policy accept;
  MATCH jump protect
 }
}
"""
    rules=rules.replace("DNS",svc["dns"]).replace("HOOK","output" if local else "prerouting")
    rules=rules.replace("ALIASES","ip daddr { 192.0.2.10, 192.0.2.11 } counter drop" if phase in ("worker-fixed","local") else "")
    rules=rules.replace("LOCAL","ip daddr 127.0.0.1 tcp dport 8443 return" if local else "fib daddr type local counter drop")
    rules=rules.replace("MATCH","" if local else 'iifname "cni0"'+(" ip saddr "+source if source else ""))
    (state/(phase+node+".nft")).write_text(rules)
    docker(*cmd,"nft","-f","-",data=rules)

def clear(node):
    if "table ip lab_guard" in docker("exec",node,"nft","list","tables"):
        docker("exec",node,"nft","delete","table","ip","lab_guard")

def replace():
    for name,node in [("engine",a),("engine-b",b)]:
        kube("delete","pod",name,"--grace-period=2")
        pod(name,node,"engine")
        kube("wait","--for=condition=Ready","pod/"+name,"--timeout=25s")
        wait("listener ready",lambda:"listening" in kube("logs",name))
        ip=kube("get","pod",name,"-o","jsonpath={.status.podIP}")
        print(name,pods[name],"->",ip,flush=True)
        assert ip!=pods[name]
        pods[name]=ip

if phase=="base":
    for node,_ in nodes: clear(node)
elif phase=="ip":
    install(a,pods["engine"])
    install(b,pods["engine-b"])
elif phase in ("stale","repeat"):
    replace()
elif phase=="all":
    for node,_ in nodes: install(node)
elif phase in ("worker","worker-fixed"):
    clear(a)
    install(b)
elif phase=="local":
    for node,_ in nodes:
        clear(node)
        install(node,local=True)
elif phase=="unlocal":
    for node,_ in nodes: install(node,local=True,remove=True)
    sys.exit()
elif phase=="host-only":
    for node,_ in nodes:
        clear(node)
        docker("exec","-i",node,"nft","-f","-",data="""table ip lab_guard {
 chain host {
  type filter hook input priority -10; policy accept;
  ip saddr 10.42.0.0/16 ct direction original meta l4proto { tcp, udp } th dport 30000-32767 counter drop
 }
}
""")
elif phase=="clear":
    for node,_ in nodes: clear(node)
    sys.exit()
else: raise ValueError(phase)

res=sample("fw-"+phase)
with (state/(phase+".csv")).open("w") as f:
    writer=csv.writer(f,lineterminator="\n")
    for name,results in res.items():
        for route,status in sorted(results.items()):
            writer.writerow([phase,name,route,status])
for node,_ in nodes:
    if "table ip lab_guard" in docker("exec",node,"nft","list","tables"):
        (state/(phase+node+".rules")).write_text(docker("exec",node,"nft","list","table","ip","lab_guard"))
