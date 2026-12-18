"""Install a test runtime handler into labeled throwaway nodes only."""
from actual import *
import hashlib
from concurrent.futures import ThreadPoolExecutor

handler="guard-lab"
rootdir="/var/lib/rancher/k3s/"
plugin=rootdir+"data/cni/"+handler
conf="/lab-cni/10-flannel.conflist"
template=rootdir+"agent/etc/containerd/config-v3.toml.tmpl"
def check(node):
    if node not in (a,b) or docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',node)!=scope:
        raise RuntimeError("not a lab node")

def put(node,path,contents):
    check(node)
    docker("exec","-i",node,"sh","-ec",'cat >"$1"',"lab",path,data=contents)

def rules():
    dns=kube("get","svc","dns","-o","jsonpath={.spec.clusterIP}")
    return (base/"guard.nft").read_text().replace("DNS",dns)

def extra_networks(attach):
    # Avoid Docker renumbering the Flannel interface during a node restart.
    for i,(node,_) in enumerate(nodes):
        check(node)
        for suffix,prefix in [("-test","192.0.2."),("-meta","169.254.169.")]:
            if attach:
                docker("network","connect","--ip",prefix+str(10+i),scope+suffix,node)
            else:
                docker("network","disconnect",scope+suffix,node)

def binary():
    shutil.copy(base/"guard.go.txt",state/"main.go")
    sp.run(["go","build","-o",state/handler,state/"main.go"],check=True,env=dict(os.environ,CGO_ENABLED="0"))
    for node,_ in nodes:
        check(node)
        docker("cp",str(state/handler),node+":"+plugin+".new")
        docker("exec",node,"chown","0:0",plugin+".new")
        docker("exec",node,"mv",plugin+".new",plugin)

def install():
    binary()
    check(a)
    docker("exec",a,"mkdir","-p","/etc/rancher/k3s")
    put(a,"/etc/rancher/k3s/config.yaml","disable-network-policy: true\n")
    for node,_ in nodes:
        check(node)
        cfg=json.loads(docker("exec",node,"cat",rootdir+"agent/etc/cni/net.d/10-flannel.conflist"))
        assert cfg["cniVersion"]=="1.0.0"
        cfg["plugins"].append({"type":handler})
        docker("exec",node,"mkdir","-p","/lab-cni")
        put(node,conf,json.dumps(cfg))
        put(node,"/lab-guard.nft",rules())
        put(node,template,"""{{ template "base" . }}
[plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.'guard-lab']
  runtime_type = "io.containerd.runc.v2"
  cni_conf_dir = "/lab-cni"
[plugins.'io.containerd.cri.v1.runtime'.containerd.runtimes.'guard-lab'.options]
  SystemdCgroup = false
""")
    with ThreadPoolExecutor(2) as pool:
        list(pool.map(lambda node:docker("stop","-t","4",node),[a,b]))
    docker("start",a,b)
    wait("API available",lambda:kube("get","node",a))
    apply(dict(apiVersion="node.k8s.io/v1",kind="RuntimeClass",metadata=dict(name=handler),handler=handler))
    for node,_ in nodes:
        wait(node+" runtime",lambda:handler in docker("exec",node,"crictl","info"))

def protect(pod):
    pod["spec"]["runtimeClassName"]=handler
    c=pod["spec"]["containers"][0]
    marker="loomspan-lab-"+hashlib.sha256(rules().encode()).hexdigest()
    c["command"]=["/bin/bash","-ec", 'test "$(cat /sys/class/net/lo/ifalias)" = '+marker+' || { echo guard-missing; exit 78; }; echo guard-present; exec /bin/bash /app/engine.sh "$@"',"guard"]
    return pod

if __name__=="__main__":
    if sys.argv[2]=="attach": extra_networks(True)
    elif sys.argv[2]=="install":
        extra_networks(False)
        install()
