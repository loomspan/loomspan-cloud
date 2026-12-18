"""Exercise loss of nonpersistent worker rules during disposable node restart."""
from actual import *

assert docker("inspect","--format",'{{index .Config.Labels "loomspan.fixture"}}',b)==scope
assert "table ip lab_guard" in docker("exec",b,"nft","list","tables")
def instance():
    return kube("get","pod","-n",en,"execution-engine","-o","jsonpath={.status.containerStatuses[0].containerID}")
def app():
    return kube("logs","-n",en,"execution-engine")
def backend():
    return kube("logs","-n",mg,"management","-c","cloud")

# Verify restricted admission on the installed template without creating a pod.
pod=launch(1,target="10.43.0.88")
pod["metadata"]["name"]="init-admission-check"
pod["spec"]["initContainers"]=[dict(name="check",image=image,command=["true"],
    securityContext=dict(allowPrivilegeEscalation=False,capabilities=dict(drop=["ALL"],add=["NET_ADMIN"])))]
try:
    kube("create","--dry-run=server","-f","-",data=json.dumps(pod))
    raise AssertionError("expected restricted admission")
except RuntimeError as e:
    assert "NET_ADMIN" in str(e) and "restricted" in str(e)
    print("restricted admission rejected NET_ADMIN",flush=True)

old=instance()
assert not any(s.endswith(" invoke") for s in backend().splitlines())
docker("restart","-t","4",b)
wait("new engine",lambda:instance() not in ("",old))
print("worker guard persisted:", "table ip lab_guard" in docker("exec",b,"nft","list","tables"),flush=True)
wait("post-restart invocation",lambda:" invoke " in app())
print("after restart", [s for s in app().splitlines() if " invoke " in s][:3],flush=True)
(state/"reboot-before.log").write_text(app())
(state/"receiver-before.log").write_text(backend())
docker("exec","-i",b,"nft","-f","-",data=(state/("worker-fixed"+b+".nft")).read_text())
time.sleep(5)
print("after reinstall", [s for s in app().splitlines() if " invoke " in s][-3:],flush=True)
(state/"reboot-after.log").write_text(app())
(state/"receiver-after.log").write_text(backend())
print("controller rules",docker("exec",b,"iptables-save").count("KUBE-NWPLCY"))
