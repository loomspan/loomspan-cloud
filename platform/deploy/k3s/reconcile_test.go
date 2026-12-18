package k3s

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func (test *initializedFixture) reconcile(t *testing.T, wantError string, images DeploymentImages, extra ...string) string {
	t.Helper()
	args := append([]string{"reconcile", "--context", fakeContext}, extra...)
	if images.Backend != "" {
		args = append(args, "--backend-image", images.Backend)
	}
	if images.Engine != "" {
		args = append(args, "--engine-image", images.Engine)
	}
	var stdout, stderr bytes.Buffer
	out := observedOutput{destination: &stdout, observe: test.onOutput}
	code := run(context.Background(), args, out, &stderr, test.defaults, func() ([]byte, error) {
		t.Fatal("Reconcile attempted to prompt")
		return nil, nil
	})
	if wantError == "" {
		if code != 0 {
			t.Fatalf("reconcile exited %d: %s", code, stderr.String())
		}
		requireText(t, stdout.String(), "Context: "+fakeContext, "Full Cloud is ready. Console URL: https://cloud.fixture.invalid")
	} else if code != 1 || !strings.Contains(stderr.String(), wantError) || strings.Contains(stdout.String(), "Console URL") {
		t.Fatalf("reconcile exited %d, expected failure containing %q: %s%s", code, wantError, stdout.String(), stderr.String())
	}
	return stdout.String() + stderr.String()
}

var originalImages = DeploymentImages{Backend: fixtureBackend, Engine: fixtureEngine}

func TestGoInstallerReconcileNoOp(t *testing.T) {
	test := setupInitialize(t)
	test.args = append(test.args, "--history-capacity", "12Gi", "--postgres-password-key", "custom-password", "--postgres-ca-key", "custom-ca")
	test.edit(t, func(f *fixture) {
		secret := f.Objects["secret/"+managementNS+"/fixture-postgres"]
		data := child(secret, "data")
		data["custom-password"] = data["password"]
		data["custom-ca"] = child(f.Objects["secret/"+managementNS+"/fixture-ingress"], "data")["tls.crt"]
	})
	test.initialize(t, "")
	seed := test.args[slices.Index(test.args, "--initial-config")+1]
	if err := os.Remove(seed); err != nil {
		t.Fatal(err)
	}
	before := test.fixture(t)
	offset := len(readEvents(t, test.dir))
	test.reconcile(t, "", originalImages)
	after := test.fixture(t)
	if !reflect.DeepEqual(before.Objects, after.Objects) {
		t.Fatal("Reconcile changed the installed objects or their identities")
	}
	if before.SeededConfig != after.SeededConfig {
		t.Fatal("Reconcile changed the mounted configuration")
	}
	events := readEvents(t, test.dir)[offset:]
	applyIndex := bootstrapWriteIndex(events, "apply", backendDeployment)
	readsAfterApply := 0
	for i, event := range events {
		if event.Args[2] == "scale" {
			t.Fatal("healthy no-op scaled a deployment")
		}
		if i > applyIndex && event.Args[2] == "get" && event.Args[3] == "deployment" {
			readsAfterApply++
		}
	}
	if applyIndex < 0 || readsAfterApply != 2 || len(provisioningWrites(events)) != 0 {
		t.Fatal("no-op wrote to bootstrap or did not finish in the first readiness pass")
	}

	command := exec.Command("go", "run", "./cmd/loomspan-installer", "reconcile", "--context", fakeContext,
		"--backend-image", originalImages.Backend, "--engine-image", originalImages.Engine)
	command.Dir = "../.."
	// An executable with nil stdin gets the null device, not a terminal.
	if output, err := command.CombinedOutput(); err != nil || !bytes.Contains(output, []byte("Console URL: "+runtimeOrigin)) {
		t.Fatalf("Reconcile with closed stdin failed: %v\n%s", err, output)
	}
}

func TestGoInstallerReconcileArguments(t *testing.T) {
	test := setupInitialize(t)
	for _, tc := range []struct {
		flags []string
		code  int
		want  string
	}{
		{[]string{"--help"}, 0, "-rollout-timeout"},
		{nil, 2, "--context is required"},
		{[]string{"--context", fakeContext, "--rollout-timeout", "0s"}, 2, "--rollout-timeout"},
		{[]string{"--context", fakeContext, "--backend-image", "bad image"}, 2, "--backend-image"},
		{[]string{"--context", fakeContext, "--backend-image", fixtureBackend}, 2, "no valid bundled digest for --engine-image"},
		{[]string{"--context", fakeContext, "--initial-config", "cloud.yaml"}, 2, "flag provided but not defined"},
		{[]string{"--context", fakeContext, "cloud.yaml"}, 2, "Unexpected positional argument"},
	} {
		code, stdout, stderr := runGoInstaller(append([]string{"reconcile"}, tc.flags...)...)
		if code != tc.code {
			t.Errorf("reconcile %v exited %d, want %d", tc.flags, code, tc.code)
		}
		requireText(t, stdout+stderr, tc.want)
	}
	if len(readEvents(t, test.dir)) != 0 {
		t.Fatal("argument errors or help accessed Kubernetes")
	}
}

func TestGoInstallerReconcileRequestedRevisions(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	original := test.fixture(t)
	test.defaults = defaultFixtureImages
	for _, held := range []string{engineDeploymentKey, backendDeploymentKey} {
		t.Run(held, func(t *testing.T) {
			test.write(t, original)
			test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{held: 3} })
			offset := len(readEvents(t, test.dir))
			emitted := false
			test.onOutput = func(line string) {
				if strings.Contains(line, "Console URL") {
					emitted = true
					if rolloutReadCount(readEvents(t, test.dir)[offset:], held) < 3 {
						t.Error("Reconcile printed the URL before the held desired revision was Ready")
					}
				}
			}
			overrides := DeploymentImages{Backend: "registry.fixture.invalid/cloud:requested"}
			test.reconcile(t, "", overrides, "--rollout-timeout", "15s")
			f := test.fixture(t)
			for _, want := range []struct{ key, container, image string }{
				{backendDeploymentKey, "cloud", overrides.Backend},
				{engineDeploymentKey, "execution-engine", defaultFixtureImages.Engine},
			} {
				current, old := kubeObject(f.Objects[want.key]), kubeObject(original.Objects[want.key])
				if namedContainer(current.object("spec", "template", "spec"), want.container).string("image") != want.image ||
					current.uid() != old.uid() || current.value("metadata", "generation") == old.value("metadata", "generation") {
					t.Errorf("%s did not retain its UID and reach the requested new image revision", want.key)
				}
			}
			if !emitted || f.HoldRollout[held] != 0 {
				t.Fatal("Reconcile did not wait through the old Ready replicas")
			}
			for _, event := range readEvents(t, test.dir)[offset:] {
				if event.Args[2] == "scale" {
					t.Fatal("image-only update scaled a deployment")
				}
			}
			assertReconcileDurableState(t, original, f)
		})
	}
}

func assertReconcileDurableState(t *testing.T, before, after fixture) {
	t.Helper()
	for key, object := range before.Objects {
		if strings.HasPrefix(key, "deployment/") || strings.HasPrefix(key, "ingressroute/") ||
			strings.HasPrefix(key, "cronjob/") || strings.HasPrefix(key, "service/"+managementNS+"/") {
			continue
		}
		if !reflect.DeepEqual(object, after.Objects[key]) {
			t.Errorf("Reconcile changed retained resource %s", key)
		}
	}
	if before.SeededConfig != after.SeededConfig || before.RecoveryKey != after.RecoveryKey {
		t.Fatal("Reconcile replaced the durable configuration or protected key")
	}
}

func TestGoInstallerReconcileRejectsIncompatibleState(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	original := test.fixture(t)
	state := fixtureResourceKey(stateResource)
	engineKey := fixtureResourceKey(consoleResource(engineNamespace))
	for _, tc := range []struct {
		name, diagnostic string
		edit             func(*fixture)
	}{
		{"state missing", stateResource.name, func(f *fixture) { delete(f.Objects, state) }},
		{"state incomplete", "bootstrap is incomplete", func(f *fixture) {
			object := f.Objects[state]
			data := child(object, "data")
			data["bootstrap.json"] = strings.ReplaceAll(data["bootstrap.json"].(string), `"Complete":true`, `"Complete":false`)
			object["immutable"] = false
		}},
		{"state malformed", "invalid Go bootstrap state record", func(f *fixture) {
			child(f.Objects[state], "data")["bootstrap.json"] = "{"
		}},
		{"namespace replaced", "recorded namespace identity changed", func(f *fixture) {
			child(f.Objects["namespace//"+engineNS], "metadata")["uid"] = "replacement"
		}},
		{"history replaced", "pv/" + historyHandle, func(f *fixture) {
			child(f.Objects[fixtureResourceKey(historyStorage.claimResource())], "metadata")["uid"] = "replacement"
		}},
		{"shared replaced", "pv/pvc-fixture", func(f *fixture) {
			child(f.Objects[fixtureResourceKey(sharedStorage.claimResource())], "metadata")["uid"] = "replacement"
		}},
		{"trace projection missing", traceClaimResource.name, func(f *fixture) {
			delete(f.Objects, fixtureResourceKey(traceClaimResource))
		}},
		{"passphrase missing", passphraseResource.name, func(f *fixture) {
			delete(f.Objects, fixtureResourceKey(passphraseResource))
		}},
		{"variable key missing", variableKeyResource.name, func(f *fixture) {
			delete(f.Objects, fixtureResourceKey(variableKeyResource))
		}},
		{"Console key invalid", consoleSecret, func(f *fixture) {
			child(f.Objects[engineKey], "data")["api-key"] = "invalid"
		}},
		{"missing projection and Console copy", traceClaimResource.name, func(f *fixture) {
			delete(f.Objects, fixtureResourceKey(traceClaimResource))
			delete(f.Objects, engineKey)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test.write(t, original)
			test.edit(t, tc.edit)
			offset := len(readEvents(t, test.dir))
			test.reconcile(t, tc.diagnostic, originalImages)
			for _, event := range readEvents(t, test.dir)[offset:] {
				switch event.Args[2] {
				case "apply":
					if slices.Contains(event.Args, "--dry-run=server") {
						continue
					}
					t.Fatal("incompatible record allowed live apply")
				case "create", "replace", "delete", "scale":
					if guardProbeEvent(event) {
						continue
					}
					t.Fatalf("incompatible record allowed %s", event.Args[2])
				}
			}
		})
	}
	test.write(t, original)
	test.edit(t, func(f *fixture) { delete(f.Objects, engineKey) })
	offset := len(readEvents(t, test.dir))
	test.reconcile(t, "", originalImages)
	repaired := test.fixture(t)
	repairWrites := provisioningWrites(readEvents(t, test.dir)[offset:])
	if len(repairWrites) != 1 || repairWrites[0].Args[2] != "create" ||
		!reflect.DeepEqual(child(repaired.Objects[engineKey], "data"), child(original.Objects[engineKey], "data")) {
		t.Fatal("Reconcile did not copy only the marker-bound original Console key")
	}
	offset = len(readEvents(t, test.dir))
	test.reconcile(t, "", originalImages)
	if len(provisioningWrites(readEvents(t, test.dir)[offset:])) != 0 {
		t.Fatal("Reconcile replaced a valid repaired copy")
	}
}

func TestGoInstallerReconcileMissionTimeout(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	original := test.fixture(t)
	for _, tc := range []struct {
		name, policy, budget, public, mcp string
	}{
		{"over MCP floor", `{"default":"45s","maximum":"190s","engine":"205s","public":"220s","publicNanoseconds":"220000000000"}`,
			"220000000000", "220s", "220s"},
		{"under MCP floor", `{"default":"30s","maximum":"60s","engine":"75s","public":"90s","publicNanoseconds":"90000000000"}`,
			"90000000000", "90s", "210s"},
		{"default only", `{"default":"30s","maximum":"120s","engine":"135s","public":"150s","publicNanoseconds":"150000000000"}`,
			"150000000000", "150s", "210s"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test.write(t, original)
			test.edit(t, func(f *fixture) {
				f.PolicyJSON = tc.policy
				f.DrainPodReads = map[string]int{engineDeploymentKey: 1, backendDeploymentKey: 1}
				addFixtureInvokeService(f, "loomspan-invoke-999", true)
				addFixtureInvokeService(f, "loomspan-invoke-099", true)
				addFixtureInvokeService(f, "loomspan-invoke-998", false)
				addFixtureInvokeService(f, "unrelated", true)
			})
			before := test.fixture(t)
			offset := len(readEvents(t, test.dir))
			test.reconcile(t, "", originalImages)
			f := test.fixture(t)
			assertReconcileDurableState(t, before, f)
			budgets, err := parseInvokeBudgets([]byte(tc.policy))
			if err != nil {
				t.Fatal(err)
			}
			backend := kubeObject(f.Objects[backendDeploymentKey])
			args := namedContainer(backend.object("spec", "template", "spec"), "cloud").value("args")
			name := "loomspan-invoke-" + tc.budget
			service := kubeObject(f.Objects["service/"+managementNS+"/"+name])
			if !reflect.DeepEqual(args, budgets.backendArguments()) ||
				backend.string("spec", "template", "metadata", "labels", "loomspan.ai/invoke-budget-ns") != tc.budget ||
				service.string("spec", "selector", "loomspan.ai/invoke-budget-ns") != tc.budget {
				t.Fatal("backend and Invoke service did not use the mounted budget")
			}
			ingress := kubeObject(f.Objects[ingressKey])
			routes, _ := ingress.value("spec", "routes").([]any)
			if len(routes) != 4 {
				t.Fatal("expected Publish/Restart, MCP, REST Invoke and default routes")
			}
			for i, want := range []struct{ path, read, write, service string }{
				{"(publish|restart)", "210s", "210s", "loomspan-cloud"},
				{"/mcp", tc.mcp, tc.mcp, name},
				{"/invoke$", tc.public, tc.public, name},
				{"!Path(`/readyz`)", "", "0s", "loomspan-cloud"},
			} {
				route := kubeObject(routes[i].(map[string]any))
				services, _ := route.value("services").([]any)
				match := route.string("match")
				if len(services) != 1 || kubeObject(services[0].(map[string]any)).string("name") != want.service ||
					route.string("respondingTimeouts", "readTimeout") != want.read ||
					route.string("respondingTimeouts", "writeTimeout") != want.write ||
					!strings.Contains(match, "Host(`cloud.fixture.invalid`)") || !strings.Contains(match, want.path) {
					t.Errorf("route %d did not preserve its hostname, action, timeout and service", i)
				}
			}
			events := readEvents(t, test.dir)[offset:]
			engineStop := scaleEventIndex(events, engineDeployment.name, 0)
			backendStop := scaleEventIndex(events, backendDeployment.name, 0)
			engineStart := scaleEventIndex(events, engineDeployment.name, 1)
			backendStart := scaleEventIndex(events, backendDeployment.name, 1)
			serviceApply := runtimeEventIndex(events, "apply", "service", name)
			routeApply := runtimeEventIndex(events, "apply", "ingressroute", "loomspan-cloud")
			staleDelete := slices.IndexFunc(events, func(e kubeEvent) bool {
				return e.Args[2] == "delete" && strings.HasSuffix(e.Args[4], "/services/loomspan-invoke-999") &&
					kubeObject(e.Documents[0]).string("preconditions", "uid") == "fixture-loomspan-invoke-999"
			})
			ingressCheck := slices.IndexFunc(events, func(e kubeEvent) bool {
				return e.Args[2] == "apply" && slices.Contains(e.Args, "--dry-run=server") &&
					kubeObject(e.Documents[0]).resource().kind == "ingressroute"
			})
			engineApply := runtimeEventIndex(events, "apply", "deployment", engineDeployment.name)
			backendApply := runtimeEventIndex(events, "apply", "deployment", backendDeployment.name)
			order := []int{ingressCheck, engineStop, backendStop, serviceApply, routeApply, staleDelete, engineApply, backendApply, engineStart, backendStart}
			for i, index := range order {
				if index < 0 || (i > 0 && order[i-1] >= index) {
					t.Fatalf("timeout policy was applied out of order: %v", order)
				}
			}
			for _, stopped := range []struct {
				start, end int
				name       string
			}{{engineStop, backendStop, engineDeployment.name}, {backendStop, serviceApply, backendDeployment.name}} {
				reads := 0
				for _, e := range events[stopped.start:stopped.end] {
					if e.Args[2] == "get" && e.Args[3] == "pods" && slices.Contains(e.Args, "app.kubernetes.io/name="+stopped.name) {
						reads++
					}
				}
				if reads != 2 {
					t.Errorf("%s was not observed until its selected old Pod disappeared", stopped.name)
				}
			}
			for _, serviceName := range []string{name, "loomspan-invoke-099", "loomspan-invoke-998", "unrelated"} {
				if f.Objects["service/"+managementNS+"/"+serviceName] == nil {
					t.Errorf("cleanup removed protected Service %s", serviceName)
				}
			}
			if f.Objects["service/"+managementNS+"/loomspan-invoke-999"] != nil ||
				(tc.name != "default only" && f.Objects["service/"+managementNS+"/loomspan-invoke-150000000000"] != nil) {
				t.Error("obsolete owned Invoke Service was not removed")
			}
		})
	}
	for _, tc := range []struct{ failure, policy, error string }{
		{"admit:" + ingressKey, `{"default":"45s","maximum":"190s","engine":"205s","public":"220s","publicNanoseconds":"220000000000"}`, "required runtime manifest"},
		{"", "{invalid", "invalid JSON"},
	} {
		test.write(t, original)
		test.edit(t, func(f *fixture) { f.Fail, f.PolicyJSON = tc.failure, tc.policy })
		offset := len(readEvents(t, test.dir))
		test.reconcile(t, tc.error, originalImages)
		for _, event := range readEvents(t, test.dir)[offset:] {
			if event.Args[2] == "scale" || (event.Args[2] == "apply" && !slices.Contains(event.Args, "--dry-run=server")) {
				t.Fatal("failed timeout preflight changed live routing or workloads")
			}
		}
	}
}

func addFixtureInvokeService(f *fixture, name string, owned bool) {
	labels := map[string]any{}
	if owned {
		labels["app.kubernetes.io/managed-by"], labels["app.kubernetes.io/component"] = "loomspan-installer", "invoke"
	}
	// Kubernetes list items may omit TypeMeta.
	f.Objects["service/"+managementNS+"/"+name] = document{"metadata": document{
		"name": name, "namespace": managementNS, "uid": "fixture-" + name, "labels": labels,
	}}
}

func scaleEventIndex(events []kubeEvent, name string, replicas int) int {
	return slices.IndexFunc(events, func(event kubeEvent) bool {
		return event.Args[2] == "scale" && event.Args[3] == "deployment/"+name &&
			slices.Contains(event.Args, "--replicas="+strconv.Itoa(replicas))
	})
}

func TestGoInstallerReconcileRetry(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	original := test.fixture(t)
	updated := DeploymentImages{Backend: "registry.fixture.invalid/cloud:new", Engine: "registry.fixture.invalid/engine:new"}
	t.Run("rollout timeout", func(t *testing.T) {
		test.write(t, original)
		test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{backendDeploymentKey: -1} })
		output := test.reconcile(t, "timed out waiting for requested deployments", updated, "--rollout-timeout", "5s")
		requireText(t, output, backendDeployment.String())
		timedOut := test.fixture(t)
		test.edit(t, func(f *fixture) { f.HoldRollout = nil })
		test.reconcile(t, "", updated)
		after := test.fixture(t)
		for _, key := range []string{engineDeploymentKey, backendDeploymentKey} {
			if !reflect.DeepEqual(timedOut.Objects[key], after.Objects[key]) {
				t.Errorf("same image retry replaced the requested revision for %s", key)
			}
		}
		assertReconcileDurableState(t, original, after)
	})
	t.Run("bootstrap complete without workloads", func(t *testing.T) {
		test.write(t, original)
		test.edit(t, func(f *fixture) {
			delete(f.Objects, engineDeploymentKey)
			delete(f.Objects, backendDeploymentKey)
		})
		test.reconcile(t, "", originalImages)
		assertReconcileDurableState(t, original, test.fixture(t))
	})
	for _, failure := range []string{"scale/" + backendDeployment.name, "start/" + backendDeployment.name} {
		t.Run(failure, func(t *testing.T) {
			test.write(t, original)
			test.edit(t, func(f *fixture) {
				f.PolicyJSON = `{"default":"45s","maximum":"190s","engine":"205s","public":"220s","publicNanoseconds":"220000000000"}`
				f.Fail = failure
			})
			test.reconcile(t, "scale "+backendDeployment.String(), updated)
			stalled := test.fixture(t)
			assertReconcileDurableState(t, original, stalled)
			if failure == "scale/"+backendDeployment.name && kubeObject(stalled.Objects[engineDeploymentKey]).value("spec", "replicas") != float64(0) {
				t.Fatal("partial drain did not retain the stopped engine")
			}
			test.edit(t, func(f *fixture) { f.Fail = "" })
			test.reconcile(t, "", updated)
			after := test.fixture(t)
			assertReconcileDurableState(t, original, after)
			if after.Objects["service/"+managementNS+"/loomspan-invoke-150000000000"] != nil {
				t.Error("retry did not clean up the old Invoke service")
			}
		})
	}
}
