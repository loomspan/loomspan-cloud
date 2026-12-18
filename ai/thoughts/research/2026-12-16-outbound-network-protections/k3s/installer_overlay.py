"""Exercise the real installer state machine using its fake kubectl. No source changes."""
from actual import *
pkg=platform/"deploy/k3s"
with tempfile.TemporaryDirectory() as d:
    tmp=Path(d)
    files={str(pkg/"guard_lab_test.go"):str(base/"installer.go.txt")}
    for name,anchor,addition in [
        ("initialize.go","if err := checkOperatorSecrets(ctx, kube, o); err != nil {",
         "if err := labPreflight(); err != nil {return nil,nil,err}\n"),
        ("deploy.go",'retention, err := renderManifest("retention",',
         'if labRevision!="" {pod:=engine[0].object("spec","template","spec"); pod["runtimeClassName"]="guard-lab"; namedContainer(pod,"execution-engine")["command"]=[]any{"/app/guard",labRevision}}\n')]:
        original=(pkg/name).read_text()
        assert original.count(anchor)==1
        (tmp/name).write_text(original.replace(anchor,addition+anchor))
        files[str(pkg/name)]=str(tmp/name)
    (tmp/"overlay.json").write_text(json.dumps({"Replace":files}))
    sp.run(["go","test","-count=1","-overlay",tmp/"overlay.json","-run","^TestGuardInstallerLab$","-v",
            "./deploy/k3s"],cwd=platform,check=True,env=dict(os.environ,GOPROXY="off"))
