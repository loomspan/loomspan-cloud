package k3s

import (
	"bytes"
	"context"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/release"
)

const fixtureIssuer = "fixture-issuer"

func fixtureProfile(t *testing.T) engineguard.Profile {
	p, e := engineguard.Read("network.example.json")
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func setupGoInstaller(t *testing.T) installerFixture {
	t.Helper()
	test := setupKubectlFixture(t)
	path, err := filepath.Abs("network.example.json")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("LOOMSPAN_NETWORK_PROFILE", path)
	f := test.fixture(t)
	p := fixtureProfile(t)
	f.Objects["runtimeclass//loomspan-guard"] = document{"kind": "RuntimeClass", "apiVersion": "node.k8s.io/v1", "metadata": document{"name": "loomspan-guard", "uid": "runtime"}, "handler": "loomspan-guard"}
	f.Objects["node//worker"] = document{"kind": "Node", "metadata": document{"name": "worker", "uid": "replace-node-uid", "labels": document{engineguard.Label: p.Selector()}}, "spec": document{"podCIDR": "10.42.0.0/24", "podCIDRs": []string{"10.42.0.0/24"}}, "status": document{"addresses": []document{{"type": "InternalIP", "address": "192.168.1.2"}}, "conditions": []document{{"type": "Ready", "status": "True"}}}}
	f.Objects["servicecidrs.networking.k8s.io//kubernetes"] = document{"metadata": document{"name": "kubernetes"}, "spec": document{"cidrs": []string{"10.43.0.0/16"}}}
	f.Objects["service/kube-system/kube-dns"] = document{"apiVersion": "v1", "kind": "Service", "metadata": document{"namespace": "kube-system", "name": "kube-dns", "uid": "dns"}, "spec": document{"clusterIP": "10.43.0.10", "selector": document{"k8s-app": "kube-dns"}}}
	test.write(t, f)
	t.Setenv("LOOMSPAN_KUBE_FIXTURE", test.dir)
	t.Setenv("KUBECONFIG", filepath.Join(test.dir, "never-read-kubeconfig"))
	t.Setenv("PATH", test.dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return test
}

func runGoInstaller(args ...string) (int, string, string) {
	var stdout, stderr bytes.Buffer
	code := Run(context.Background(), args, &stdout, &stderr, DeploymentImages{})
	return code, stdout.String(), stderr.String()
}

func checkFixtureArgs() []string {
	return []string{"check", "--context", fakeContext, "--cluster-issuer", fixtureIssuer}
}

func requireText(t *testing.T, output string, want ...string) {
	t.Helper()
	for _, part := range want {
		if !strings.Contains(output, part) {
			t.Errorf("output missing %q in:\n%s", part, output)
		}
	}
}

func freshCluster(f *fixture) {
	delete(f.Objects, "namespace//"+managementNS)
	delete(f.Objects, "namespace//"+engineNS)
	delete(f.Objects, "secret/"+managementNS+"/fixture-ingress")
	delete(f.Objects, "secret/"+managementNS+"/fixture-postgres")
	f.Devices = nil
}

func TestGoInstallerArguments(t *testing.T) {
	test := setupGoInstaller(t)
	t.Run("--version", func(t *testing.T) {
		code, stdout, stderr := runGoInstaller("--version")
		if code != 0 || stdout != release.ProductVersion()+"\n" || stderr != "" {
			t.Fatalf("version output: exit %d, stdout %q, stderr %q", code, stdout, stderr)
		}
	})
	for _, tc := range []struct {
		args []string
		code int
		want string
	}{
		{nil, 2, "Usage:"},
		{[]string{"--help"}, 0, "loomspan-installer prepare"},
		{[]string{"--version", "extra"}, 2, "--version accepts no arguments"},
		{[]string{"check", "--help"}, 0, "-cluster-issuer"},
		{[]string{"prepare", "--help"}, 0, "-context"},
		{[]string{"initialize", "--help"}, 0, "-backend-image"},
		{[]string{"initialize", "--context", fakeContext}, 2, "--cluster-issuer is required"},
		{[]string{"initialize", "--context", fakeContext, "--cluster-issuer", fixtureIssuer}, 2, "--hostname"},
		{[]string{"initialize", "--context", fakeContext, "--cluster-issuer", fixtureIssuer, "--hostname", "example.test",
			"--ingress-tls-secret", "owned-tls", "--postgres-secret", "owned-postgres", "--backend-image", "bad image", "--initial-config", "sample.yaml"},
			2, "--backend-image"},
		{[]string{"initialize", "--context", fakeContext, "--cluster-issuer", fixtureIssuer, "--hostname", "example.test",
			"--ingress-tls-secret", "owned-tls", "--postgres-secret", "owned-postgres", "--backend-image", "cloud:v1",
			"--initial-config", "sample.yaml", "--history-capacity", "999999999999999Ti"}, 2, "capacities"},
		{[]string{"other"}, 2, "Unknown command"},
		{[]string{"prepare"}, 2, "--context is required"},
		{[]string{"prepare", "--context", " "}, 2, "--context is required"},
		{[]string{"check", "--cluster-issuer", fixtureIssuer}, 2, "--context is required"},
		{[]string{"check", "--context", " ", "--cluster-issuer", fixtureIssuer}, 2, "--context is required"},
		{[]string{"check", "--context", fakeContext}, 2, "--cluster-issuer is required"},
		{[]string{"check", "--context", fakeContext, "--cluster-issuer=-o"}, 2, "valid Kubernetes object name"},
		{[]string{"check", "--context", fakeContext, "--cluster-issuer", "invalid..name"}, 2, "valid Kubernetes object name"},
		{[]string{"prepare", "--context", fakeContext, "extra"}, 2, "Unexpected positional argument"},
		{append(checkFixtureArgs(), "extra"), 2, "Unexpected positional argument"},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			code, stdout, stderr := runGoInstaller(tc.args...)
			if code != tc.code {
				t.Fatalf("exit %d, want %d: %s%s", code, tc.code, stdout, stderr)
			}
			requireText(t, stdout+stderr, tc.want)
		})
	}
	if _, err := os.Stat(filepath.Join(test.dir, "events.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("help or invalid arguments invoked kubectl: %v", err)
	}
}

func TestGoInstallerCheckBeforePrepare(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*fixture)
		code int
		want []string
	}{
		{"ready", func(*fixture) {}, 0, []string{"verified  Longhorn CSI driver", "verified  cert-manager Certificate API"}},
		{"missing prerequisite", func(f *fixture) { delete(f.Objects, "csidriver//driver.longhorn.io") }, 1,
			[]string{"missing  Longhorn CSI driver (csidriver/driver.longhorn.io)", "resource not found"}},
		{"forbidden", func(f *fixture) { f.Forbid = "crd//certificates.cert-manager.io" }, 1,
			[]string{"\nunverified  cert-manager Certificate API (crd/certificates.cert-manager.io)", "Forbidden"}},
		{"malformed", func(f *fixture) { f.Malformed = "crd//certificates.cert-manager.io" }, 1,
			[]string{"\nunverified  cert-manager Certificate API (crd/certificates.cert-manager.io)", "invalid resource JSON"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupGoInstaller(t)
			before := test.fixture(t)
			freshCluster(&before)
			tc.edit(&before)
			test.write(t, before)

			code, stdout, stderr := runGoInstaller(checkFixtureArgs()...)
			if code != tc.code || stderr != "" {
				t.Fatalf("check returned %d, want %d: %s\n%s", code, tc.code, stderr, stdout)
			}
			requireText(t, stdout, "Context: "+fakeContext, "\nverified  Traefik deployment",
				"\nverified  Traefik route timeouts", "\nverified  Longhorn Volume API", "\nverified  Longhorn manager",
				"\nverified  cert-manager ClusterIssuer "+fixtureIssuer,
				"unverified  Cross-node RWX locking and atomic rename", "live two-node probe",
				"ingress TLS and database Secrets after prepare")
			requireText(t, stdout, tc.want...)
			assertCheckEvents(t, readEvents(t, test.dir))
			if after := test.fixture(t); !reflect.DeepEqual(after, before) {
				t.Fatal("check changed the fixture")
			}
		})
	}
}

func TestGoInstallerCheckCapabilities(t *testing.T) {
	const (
		traefik = "deployment/kube-system/traefik"
		route   = "crd//ingressroutes.traefik.io"
		manager = "daemonset/" + longhornNS + "/longhorn-manager"
		cert    = "crd//certificates.cert-manager.io"
		issuer  = "clusterissuer//" + fixtureIssuer
	)
	containers := func(obj document) []any {
		return child(child(child(obj, "spec"), "template"), "spec")["containers"].([]any)
	}
	setImage := func(obj document, image string) {
		containers(obj)[0].(document)["image"] = image
	}
	setArgs := func(obj document, args ...string) {
		containers(obj)[0].(document)["args"] = args
	}
	version := func(obj document) document {
		return child(obj, "spec")["versions"].([]any)[0].(document)
	}
	ready := func(obj document) document {
		return child(obj, "status")["conditions"].([]any)[0].(document)
	}

	for _, tc := range []struct {
		name, key, want string
		edit            func(document)
	}{
		{"old Traefik", traefik, "requires a stable image tag at version 3.8.0", func(obj document) {
			setImage(obj, "registry.example:5000/traefik:v3.7.9")
		}},
		{"prerelease Traefik", traefik, "requires a stable image tag at version 3.8.0", func(obj document) {
			setImage(obj, "traefik:4.0.0-rc.1")
		}},
		{"unavailable Traefik", traefik, "no available replica", func(obj document) {
			child(obj, "status")["availableReplicas"] = 0
		}},
		{"no websecure address", traefik, "configure a websecure entrypoint address", func(obj document) {
			setArgs(obj, "--entrypoints.websecure.address=", "--providers.kubernetescrd=true")
		}},
		{"provider disabled", traefik, "enable the Kubernetes CRD provider", func(obj document) {
			setArgs(obj, "--entrypoints.websecure.address=:8443/tcp", "--providers.kubernetescrd=false")
		}},
		{"inherited middleware", traefik, "remove inherited middleware", func(obj document) {
			setArgs(obj, "--entrypoints.websecure.address=:8443", "--providers.kubernetescrd", "--entryPoints.websecure.http.middlewares=middleware")
		}},
		{"missing timeout property", route, "must support readTimeout and writeTimeout", func(obj document) {
			schema := child(child(version(obj), "schema"), "openAPIV3Schema")
			spec := child(child(schema, "properties"), "spec")
			routes := child(child(spec, "properties"), "routes")
			timeouts := child(child(child(routes, "items"), "properties"), "respondingTimeouts")
			delete(child(timeouts, "properties"), "writeTimeout")
		}},
		{"unserved route", route, "Traefik must serve IngressRoute v1alpha1", func(obj document) {
			version(obj)["served"] = false
		}},
		{"old Longhorn", manager, "requires a stable image tag at version 1.13.0", func(obj document) {
			setImage(obj, "longhorn/longhorn-manager:v1.9.9")
		}},
		{"untagged Longhorn", manager, "requires a stable image tag at version 1.13.0", func(obj document) {
			setImage(obj, "longhorn/longhorn-manager:latest")
		}},
		{"no ready Longhorn", manager, "no ready instance", func(obj document) {
			child(obj, "status")["numberReady"] = 0
		}},
		{"unserved Certificate v1", cert, "cert-manager must serve Certificate v1", func(obj document) {
			version(obj)["served"] = false
		}},
		{"absent issuer", issuer, "resource not found", nil},
		{"issuer not Ready", issuer, "requires a Ready=True condition", func(obj document) {
			ready(obj)["status"] = "False"
		}},
		{"stale issuer Ready", issuer, "observed generation does not match", func(obj document) {
			obj["metadata"] = document{"generation": 3}
			ready(obj)["observedGeneration"] = 2
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupGoInstaller(t)
			before := test.fixture(t)
			freshCluster(&before)
			if tc.edit == nil {
				delete(before.Objects, tc.key)
			} else {
				tc.edit(before.Objects[tc.key])
			}
			test.write(t, before)
			code, stdout, stderr := runGoInstaller(checkFixtureArgs()...)
			if code != 1 || stderr != "" {
				t.Fatalf("check returned %d: %s\n%s", code, stderr, stdout)
			}
			for _, line := range strings.Split(stdout, "\n") {
				if strings.HasPrefix(line, "missing  ") && strings.Contains(line, tc.want) {
					return
				}
			}
			t.Errorf("missing capability %q not diagnosed:\n%s", tc.want, stdout)
		})
	}

	t.Run("newer versions and current issuer", func(t *testing.T) {
		test := setupGoInstaller(t)
		before := test.fixture(t)
		freshCluster(&before)
		setImage(before.Objects[traefik], "registry.example:5000/traefik:v3.10.0@sha256:abcd")
		setImage(before.Objects[manager], "longhorn/longhorn-manager:1.14.0")
		before.Objects[issuer]["metadata"] = document{"generation": 3}
		ready(before.Objects[issuer])["observedGeneration"] = 3
		test.write(t, before)
		code, stdout, stderr := runGoInstaller(checkFixtureArgs()...)
		if code != 0 || stderr != "" {
			t.Fatalf("check returned %d: %s\n%s", code, stderr, stdout)
		}
		requireText(t, stdout, "verified  Traefik deployment", "verified  Longhorn manager",
			"verified  cert-manager ClusterIssuer "+fixtureIssuer)
	})
}

func TestGoInstallerPrepareRepeat(t *testing.T) {
	test := setupGoInstaller(t)
	before := test.fixture(t)
	ingressKey := "secret/" + managementNS + "/fixture-ingress"
	postgresKey := "secret/" + managementNS + "/fixture-postgres"
	ingress, postgres := before.Objects[ingressKey], before.Objects[postgresKey]
	freshCluster(&before)
	test.write(t, before)

	prepareArgs := []string{"prepare", "--context", fakeContext}
	for index := range 2 {
		code, stdout, stderr := runGoInstaller(prepareArgs...)
		if code != 0 || stderr != "" {
			t.Fatalf("prepare returned %d: %s\n%s", code, stderr, stdout)
		}
		requireText(t, stdout, "Context: "+fakeContext, "Prepared namespaces loomspan-management and loomspan-engine")
		events := readEvents(t, test.dir)
		if len(events) != index+1 {
			t.Fatalf("prepare %d should make exactly one kubectl call, got %d total", index+1, len(events))
		}
		assertPrepareEvent(t, events[index])
		after := test.fixture(t)
		if after.Objects["namespace//"+managementNS] == nil {
			t.Fatal("management namespace is unavailable for operator inputs")
		}
		labels := child(child(after.Objects["namespace//"+engineNS], "metadata"), "labels")
		if labels["pod-security.kubernetes.io/enforce"] != "restricted" {
			t.Fatal("engine namespace is missing restricted Pod Security enforcement")
		}
		if index == 0 {
			if after.Objects[ingressKey] != nil || after.Objects[postgresKey] != nil {
				t.Fatal("prepare created input Secrets")
			}
			after.Objects[ingressKey], after.Objects[postgresKey] = ingress, postgres
			labels["pod-security.kubernetes.io/enforce-version"] = "v1.32"
			labels["pod-security.kubernetes.io/audit"] = "restricted"
			labels["operator.example/custom"] = "keep"
			test.write(t, after)
			before = after
		} else if !reflect.DeepEqual(after, before) {
			t.Fatal("repeat prepare changed stored input Secrets or namespace state")
		}
	}

	code, stdout, stderr := runGoInstaller(checkFixtureArgs()...)
	if code != 0 || stderr != "" {
		t.Fatalf("check after prepare returned %d: %s\n%s", code, stderr, stdout)
	}
	assertCheckEvents(t, readEvents(t, test.dir)[2:])
	if after := test.fixture(t); !reflect.DeepEqual(after, before) {
		t.Fatal("check after prepare changed the fixture")
	}
}

func TestGoInstallerPrepareApplyFailure(t *testing.T) {
	test := setupGoInstaller(t)
	before := test.fixture(t)
	freshCluster(&before)
	before.Fail = "--server-side"
	test.write(t, before)

	args := []string{"prepare", "--context", fakeContext}
	code, stdout, stderr := runGoInstaller(args...)
	if code != 1 || strings.Contains(stdout, "Prepared namespaces") {
		t.Fatalf("prepare returned %d: %s\n%s", code, stderr, stdout)
	}
	requireText(t, stdout, "Context: "+fakeContext)
	requireText(t, stderr, "apply Loomspan namespaces", "Conflict")
	events := readEvents(t, test.dir)
	if len(events) != 1 {
		t.Fatalf("failed apply made %d kubectl calls", len(events))
	}
	assertPrepareEvent(t, events[0])
	if after := test.fixture(t); !reflect.DeepEqual(after, before) {
		t.Fatal("failed apply changed the fixture")
	}
	before.Fail = ""
	test.write(t, before)

	code, stdout, stderr = runGoInstaller(args...)
	if code != 0 || stderr != "" {
		t.Fatalf("prepare retry returned %d: %s\n%s", code, stderr, stdout)
	}
	events = readEvents(t, test.dir)
	if len(events) != 2 {
		t.Fatalf("explicit retry produced %d total kubectl calls", len(events))
	}
	assertPrepareEvent(t, events[1])
}

func TestGoInstallerPrepareTerminatingNamespace(t *testing.T) {
	for _, name := range []string{managementNS, engineNS} {
		t.Run(name, func(t *testing.T) {
			test := setupGoInstaller(t)
			before := test.fixture(t)
			freshCluster(&before)
			before.Objects["namespace//"+name] = document{
				"apiVersion": "v1", "kind": "Namespace",
				"metadata": document{"name": name, "deletionTimestamp": "2026-01-01T00:00:00Z"},
			}
			test.write(t, before)

			code, stdout, stderr := runGoInstaller("prepare", "--context", fakeContext)
			if code != 1 || strings.Contains(stdout, "Prepared namespaces") {
				t.Fatalf("prepare returned %d: %s\n%s", code, stderr, stdout)
			}
			requireText(t, stdout, "Context: "+fakeContext)
			requireText(t, stderr, "namespace "+name+" is terminating")
			events := readEvents(t, test.dir)
			if len(events) != 1 {
				t.Fatalf("prepare made %d kubectl calls, want a single apply", len(events))
			}
			assertPrepareEvent(t, events[0])
		})
	}
}

func TestGoInstallerPrepareWeakenedEngineNamespace(t *testing.T) {
	test := setupGoInstaller(t)
	before := test.fixture(t)
	freshCluster(&before)
	before.EngineEnforcementOverride = "baseline"
	test.write(t, before)

	code, stdout, stderr := runGoInstaller("prepare", "--context", fakeContext)
	if code != 1 || strings.Contains(stdout, "Prepared namespaces") {
		t.Fatalf("prepare returned %d: %s\n%s", code, stderr, stdout)
	}
	requireText(t, stdout, "Context: "+fakeContext)
	requireText(t, stderr, "namespace "+engineNS+" requires restricted Pod Security enforcement")
	events := readEvents(t, test.dir)
	if len(events) != 1 {
		t.Fatalf("prepare made %d kubectl calls, want a single apply", len(events))
	}
	assertPrepareEvent(t, events[0])
}

func assertPrepareEvent(t *testing.T, event kubeEvent) {
	t.Helper()
	want := []string{"--context", fakeContext, "apply", "--server-side", "--field-manager=loomspan-installer", "-f", "-", "-o", "json", "--request-timeout=10s"}
	if !slices.Equal(event.Args, want) {
		t.Errorf("prepare called kubectl with %v, want %v", event.Args, want)
	}
	expected := map[string]document{
		"loomspan-guard": {"apiVersion": "node.k8s.io/v1", "kind": "RuntimeClass", "metadata": document{"name": "loomspan-guard"}, "handler": "loomspan-guard"},
		managementNS:     {"apiVersion": "v1", "kind": "Namespace", "metadata": document{"name": managementNS}},
		engineNS: {"apiVersion": "v1", "kind": "Namespace", "metadata": document{
			"name": engineNS, "labels": document{"pod-security.kubernetes.io/enforce": "restricted"},
		}},
	}
	if len(event.Documents) != len(expected) {
		t.Fatalf("prepare submitted %d documents, want two namespaces", len(event.Documents))
	}
	for _, obj := range event.Documents {
		name, _ := child(obj, "metadata")["name"].(string)
		if !reflect.DeepEqual(obj, expected[name]) {
			t.Errorf("unexpected namespace document %v", obj)
		}
		delete(expected, name)
	}
}

func assertCheckEvents(t *testing.T, events []kubeEvent) {
	t.Helper()
	expected := [][]string{
		{"deployment", "traefik", "--ignore-not-found", "-n", "kube-system"},
		{"crd", "ingressroutes.traefik.io", "--ignore-not-found"},
		{"csidriver", "driver.longhorn.io", "--ignore-not-found"},
		{"crd", "volumes.longhorn.io", "--ignore-not-found"},
		{"daemonset", "longhorn-manager", "--ignore-not-found", "-n", longhornNS},
		{"crd", "certificates.cert-manager.io", "--ignore-not-found"},
		{"clusterissuer", fixtureIssuer, "--ignore-not-found"},
		{"runtimeclass", "loomspan-guard", "--ignore-not-found"}, {"service", "kube-dns", "--ignore-not-found", "-n", "kube-system"}, {"servicecidrs.networking.k8s.io"}, {"services", "--all-namespaces"}, {"node"},
	}
	if len(events) != len(expected) {
		t.Fatalf("got %d kubectl calls, want %d named reads", len(events), len(expected))
	}
	for index, event := range events {
		want := append([]string{"--context", fakeContext, "get"}, expected[index]...)
		want = append(want, "-o", "json", "--request-timeout=10s")
		if !slices.Equal(event.Args, want) || len(event.Documents) != 0 {
			t.Errorf("expected read %v with empty stdin, got %+v", want, event)
		}
	}
}
