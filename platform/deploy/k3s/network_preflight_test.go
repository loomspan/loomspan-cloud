package k3s

import (
	"encoding/json"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"net/netip"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGuardPreflight(t *testing.T) {
	for _, path := range []string{"private", "NFS", "DNS", "public HTTPS", "revision", "stale"} {
		t.Run(path, func(t *testing.T) {
			test := setupInitialize(t)
			test.edit(t, func(f *fixture) { f.Fail = "probe:" + path })
			before := test.fixture(t)
			test.initialize(t, "node worker")
			if test.prompts != 0 || !reflect.DeepEqual(test.fixture(t).Objects, before.Objects) || len(bootstrapWrites(readEvents(t, test.dir))) > 0 {
				t.Fatal("failed preflight altered installation")
			}
		})
	}
	for _, path := range []string{"UID", "family", "label", "Service", "translation", "additive"} {
		t.Run(path, func(t *testing.T) {
			test := setupRecover(t)
			want := "node worker"
			test.edit(t, func(f *fixture) {
				n := kubeObject(f.Objects["node//worker"])
				switch path {
				case "UID":
					n.object("metadata")["uid"] = "new"
				case "family":
					n.object("spec")["podCIDRs"] = []string{"10.42.0.0/24", "fd00::/64"}
				case "label":
					delete(n.object("metadata", "labels"), engineguard.Label)
				case "Service":
					want = "Service CIDR"
					child(f.Objects["servicecidrs.networking.k8s.io//kubernetes"], "spec")["cidrs"] = []string{"fd00::/64"}
				case "translation":
					want = "external address"
					child(f.Objects["service/kube-system/kube-dns"], "spec")["externalIPs"] = []string{"8.8.8.8"}
				case "additive":
					want = "review networkpolicy"
					f.Objects["networkpolicy/"+managementNS+"/extra"] = resourceObject("networking.k8s.io/v1", "NetworkPolicy", "extra", managementNS, kubeObject{"spec": document{"ingress": []document{{}}}})
				}
			})
			test.recover(t, want)
			assertRecoveryUnchangedBeforePrompt(t, test, 0)
		})
	}
	test := setupInitialize(t)
	test.initialize(t, "")
	test.edit(t, func(f *fixture) { f.Fail = "probe:NFS" })
	before := test.fixture(t)
	test.reconcile(t, "node worker", originalImages)
	if !reflect.DeepEqual(before.Objects, test.fixture(t).Objects) {
		t.Fatal("reconcile changed installation")
	}
}
func TestGuardRevisionMaintenance(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	original := fixtureProfile(t)
	next := original
	next.Ingress = netip.MustParseAddr("8.8.8.8")
	next.Routes = append(next.Routes, netip.MustParsePrefix("8.8.8.8/32"))
	path := filepath.Join(test.dir, "network.json")
	t.Setenv("LOOMSPAN_NETWORK_PROFILE", path)
	for _, profile := range []engineguard.Profile{next, original} {
		data, err := json.Marshal(profile)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		code, rendered, stderr := runGoInstaller("render-egress", "--context", fakeContext)
		var policy kubeObject
		if code != 0 || json.Unmarshal([]byte(rendered), &policy) != nil {
			t.Fatal(rendered, stderr)
		}
		test.edit(t, func(f *fixture) {
			f.Objects[fixtureResourceKey(policy.resource())]["spec"] = policy["spec"]
		})
		before := test.fixture(t)
		test.reconcile(t, "guard eligibility", originalImages)
		if !reflect.DeepEqual(test.fixture(t).Objects, before.Objects) {
			t.Fatal("mixed revision changed installation")
		}
		test.edit(t, func(f *fixture) {
			child(f.Objects["node//worker"], "metadata")["labels"] = document{engineguard.Label: profile.Selector()}
		})
		before = test.fixture(t)
		test.reconcile(t, "", originalImages)
		after := test.fixture(t)
		assertReconcileDurableState(t, before, after)
		spec := kubeObject(after.Objects[engineDeploymentKey]).object("spec", "template", "spec")
		env := namedContainer(spec, "execution-engine").value("env")
		if namedMember(env, "LOOMSPAN_GUARD").string("value") != profile.Revision() {
			t.Fatal("wrong engine revision")
		}
	}
}

func TestGuardCandidatePromotion(t *testing.T) {
	test := setupInitialize(t)
	profile := fixtureProfile(t)
	profile.Nodes["new-worker"] = "second-uid"
	path := filepath.Join(test.dir, "network.json")
	b, err := json.Marshal(profile)
	if err != nil {
		t.Fatal(err)
	}
	if err = os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOMSPAN_NETWORK_PROFILE", path)
	test.edit(t, func(f *fixture) {
		raw, _ := json.Marshal(f.Objects["node//worker"])
		var node document
		if err = json.Unmarshal(raw, &node); err != nil {
			t.Fatal(err)
		}
		node["metadata"] = document{"name": "new-worker", "uid": "second-uid"}
		node["spec"] = document{"podCIDR": "10.42.1.0/24", "podCIDRs": []string{"10.42.1.0/24"}}
		f.Objects["node//new-worker"] = node
	})
	test.initialize(t, "new-worker")
	if test.prompts != 0 {
		t.Fatal("unverified worker prompted")
	}
	if code, out, stderr := runGoInstaller("verify-nodes", "--context", fakeContext); code != 0 || !strings.Contains(out, profile.Selector()) {
		t.Fatal(out, stderr)
	}
	roles := map[string]int{}
	for _, event := range readEvents(t, test.dir) {
		if !guardProbeEvent(event) || event.Args[2] != "create" || strings.Contains(strings.Join(event.Args, " "), "dry-run") {
			continue
		}
		spec := kubeObject(event.Documents[0]).object("spec")
		if spec.value("volumes") != nil || spec.value("automountServiceAccountToken") != false {
			t.Fatal("credentialed probe")
		}
		roles[spec.string("nodeName")+"/"+spec.string("runtimeClassName")]++
	}
	if len(roles) != 4 {
		t.Fatal(roles)
	}
	test.edit(t, func(f *fixture) {
		child(f.Objects["node//new-worker"], "metadata")["labels"] = document{engineguard.Label: profile.Selector()}
	})
	test.initialize(t, "")
}
func TestGuardedRuntimeAdmission(t *testing.T) {
	p := fixtureProfile(t)
	objs, e := renderManifest("engine", "__ENGINE_IMAGE__", fixtureEngine, "__DNS__", p.DNS.String(), "__REVISION__", p.Revision(), "__SELECTOR__", p.Selector())
	if e != nil {
		t.Fatal(e)
	}
	spec := objs[0].object("spec", "template", "spec")
	if spec.string("runtimeClassName") != engineguard.Handler || spec.string("nodeSelector", engineguard.Label) != p.Selector() || !matchesPodSpec(spec, spec) {
		t.Fatal("missing guard")
	}
	for _, key := range []string{"command", "image", "env", "securityContext"} {
		data, _ := json.Marshal(spec)
		var copy kubeObject
		if err := json.Unmarshal(data, &copy); err != nil {
			t.Fatal(err)
		}
		namedContainer(copy, "execution-engine")[key] = nil
		if matchesPodSpec(copy, spec) {
			t.Fatal(key)
		}
	}
	for _, key := range []string{"runtimeClassName", "nodeSelector", "dnsConfig", "containers", "securityContext"} {
		old := spec[key]
		delete(spec, key)
		if matchesPodSpec(spec, kubeObject{key: old}) {
			t.Fatal(key)
		}
		spec[key] = old
	}
}
func TestGuardLauncher(t *testing.T) {
	script, e := os.ReadFile("../../../execution-engine/src/main/docker/guard-launch.sh")
	if e != nil {
		t.Fatal(e)
	}
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker")
	if e = os.WriteFile(filepath.Join(dir, "java"), []byte("#!/bin/sh\nexit 42\n"), 0700); e != nil {
		t.Fatal(e)
	}
	rev := strings.Repeat("a", 64)
	for _, v := range []string{"", "bad", strings.Repeat("b", 64), rev} {
		if e = os.WriteFile(marker, []byte(v+"\n"), 0600); e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command("/bin/sh", "-c", strings.ReplaceAll(string(script), "/sys/class/net/lo/ifalias", marker))
		cmd.Env = []string{"PATH=" + dir, "LOOMSPAN_GUARD=" + rev}
		_ = cmd.Run()
		want := 78
		if v == rev {
			want = 42
		}
		if cmd.ProcessState.ExitCode() != want {
			t.Fatal(v, cmd.ProcessState)
		}
	}
}
