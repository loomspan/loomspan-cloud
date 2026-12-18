package k3s

import (
	"bytes"
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const restoredSharedHandle = "fixture-restored-data"
const restoredHistoryHandle = "fixture-restored-history"

func setupRecover(t *testing.T) *initializedFixture {
	t.Helper()
	test := setupInitialize(t)
	for _, flag := range []string{"--initial-config", "--capacity"} {
		i := slices.Index(test.args, flag)
		test.args = slices.Delete(test.args, i, i+2)
	}
	test.args[0] = "recover"
	test.args = append(test.args, "--recovered-volume", restoredSharedHandle, "--recovered-history-volume", restoredHistoryHandle)
	f := test.fixture(t)
	f.SeededConfig = "# Restored fixture config\nmissionTimeouts: {}\n"
	f.RecoveryKey = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{0xca}, 32))
	for _, volume := range []struct{ name, mode, size string }{
		{restoredSharedHandle, "rwx", "21474836480"}, {restoredHistoryHandle, "rwo", "10737418240"},
	} {
		f.Objects["volumes.longhorn.io/"+longhornNS+"/"+volume.name] = document{
			"apiVersion": "longhorn.io/v1beta2", "kind": "Volume",
			"metadata": document{"name": volume.name, "namespace": longhornNS, "uid": volume.name + "-uid"},
			"spec":     document{"accessMode": volume.mode, "size": volume.size, "encrypted": true, "migratable": false},
			"status":   document{"state": "detached", "restoreRequired": false},
		}
	}
	test.write(t, f)
	return test
}

func TestGoInstallerRecoverBindings(t *testing.T) {
	test := setupRecover(t)
	const sharedBytes = 125 << 30
	test.edit(t, func(f *fixture) {
		child(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+restoredSharedHandle], "spec")["size"] = "134217728000"
	})
	before := test.fixture(t)
	test.recover(t, "")
	f := test.fixture(t)
	events := readEvents(t, test.dir)
	for _, entry := range []struct {
		pv       kubeResource
		layout   storageLayout
		handle   string
		capacity int64
	}{
		{sharedRecoveryPV, sharedStorage, restoredSharedHandle, sharedBytes},
		{historyRecoveryPV, historyStorage, restoredHistoryHandle, 10 << 30},
	} {
		pv := kubeObject(f.Objects[fixtureResourceKey(entry.pv)])
		claim := kubeObject(f.Objects[fixtureResourceKey(entry.layout.claimResource())])
		key := "volumes.longhorn.io/" + longhornNS + "/" + entry.handle
		source := kubeObject(f.Objects[key])
		if pv.uid() == "" || claim.uid() == "" || source.uid() != kubeObject(before.Objects[key]).uid() ||
			pv.string("spec", "csi", "volumeHandle") != entry.handle || !matchesPVClaim(pv.object("spec"), claim) ||
			quantityBytes(pv.string("spec", "capacity", "storage")) != entry.capacity ||
			claim.string("spec", "volumeName") != entry.pv.name ||
			!reflect.DeepEqual(claim.value("spec", "accessModes"), []any{entry.layout.accessMode}) {
			t.Fatalf("%s did not bind the retained original source with its expected capacity and mode", entry.pv)
		}
		for _, reference := range []string{"nodeStageSecretRef", "nodePublishSecretRef", "nodeExpandSecretRef"} {
			if pv.string("spec", "csi", reference, "name") != passphraseResource.name ||
				pv.string("spec", "csi", reference, "namespace") != managementNS {
				t.Fatal("static binding does not use the saved passphrase Secret")
			}
		}
		if p, c := bootstrapWriteIndex(events, "create", entry.pv), bootstrapWriteIndex(events, "create", entry.layout.claimResource()); p < 0 || c <= p {
			t.Fatal("static PV was not created before its recovery claim")
		}
	}
	if kubeObject(f.Objects[fixtureResourceKey(sharedRecoveryPV)]).string("spec", "capacity", "storage") != "134217728k" {
		t.Fatal("fixture did not return the API's DecimalSI storage quantity")
	}
	projection := kubeObject(f.Objects[fixtureResourceKey(tracePVResource)])
	if projection.string("spec", "nfs", "path") != "/"+restoredSharedHandle+"/engine-traces" ||
		f.SeededConfig != before.SeededConfig || f.RecoveryKey != before.RecoveryKey {
		t.Fatal("recovery replaced existing data or projected the wrong NFS subpath")
	}
}

func (test *initializedFixture) recover(t *testing.T, want string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(context.Background(), test.args, observedOutput{destination: &stdout, observe: test.onOutput}, &stderr, test.defaults, func() ([]byte, error) {
		test.prompts++
		return []byte(fakePassphrase), test.promptError
	})
	out := stdout.String() + stderr.String()
	recoveryKey := test.fixture(t).RecoveryKey
	if strings.Contains(out, fakePassphrase) || recoveryKey != "" && strings.Contains(out, recoveryKey) {
		t.Fatal("recovery output contains credential material")
	}
	success := "Cluster recovery complete\nConsole URL: https://cloud.fixture.invalid\nOpen the Console and verify each application's Serving status.\n"
	if want == "" {
		if code != 0 || stdout.String() != "Context: "+fakeContext+"\n"+success || stderr.Len() != 0 {
			t.Fatalf("expected the ordered recovery result, got %d: %s", code, out)
		}
	} else if code != 1 || !strings.Contains(stderr.String(), want) ||
		strings.Contains(stdout.String(), "Cluster recovery complete") || strings.Contains(stdout.String(), "Console URL:") {
		t.Fatalf("expected recovery failure containing %q, got %d: %s", want, code, out)
	}
	return out
}

func (test *initializedFixture) useEmptyHistory() {
	i := slices.Index(test.args, "--recovered-history-volume")
	test.args = append(slices.Delete(test.args, i, i+2), "--empty-history", "--history-capacity", "12Gi")
}

func TestGoInstallerRecoverArguments(t *testing.T) {
	test := setupRecover(t)
	for _, entry := range []struct {
		args []string
		code int
		want string
	}{
		{[]string{"recover", "--help"}, 0, "-recovered-history-volume"},
		{[]string{"recover"}, 2, "--context is required"},
		{[]string{"recover", "--context", fakeContext}, 2, "--cluster-issuer is required"},
		{test.args[:len(test.args)-2], 2, "exactly one"},
		{append(slices.Clone(test.args), "--empty-history"), 2, "exactly one"},
		{append(slices.Clone(test.args), "--recovered-volume", "invalid;name"), 2, "valid Longhorn volume handle"},
		{append(slices.Clone(test.args), "--recovered-history-volume", restoredSharedHandle), 2, "distinct"},
		{append(slices.Clone(test.args), "--history-capacity", "5Gi"), 2, "--history-capacity requires --empty-history"},
	} {
		code, stdout, stderr := runGoInstaller(entry.args...)
		if code != entry.code {
			t.Fatalf("argument validation returned %d: %s%s", code, stdout, stderr)
		}
		requireText(t, stdout+stderr, entry.want)
	}
	if size, err := os.Stat(filepath.Join(test.dir, "events.jsonl")); err != nil || size.Size() != 0 {
		t.Fatal("help or invalid arguments contacted kubectl")
	}
}

func TestGoInstallerRecoverRejectsStorage(t *testing.T) {
	const shared = "volumes.longhorn.io/" + longhornNS + "/" + restoredSharedHandle
	for _, entry := range []struct {
		name, want string
		edit       func(*fixture)
	}{
		{"attached", "expected a detached volume", func(f *fixture) { child(f.Objects[shared], "status")["state"] = "attached" }},
		{"unfinished", "completed restoration", func(f *fixture) { child(f.Objects[shared], "status")["restoreRequired"] = true }},
		{"unencrypted", "expected an encrypted", func(f *fixture) { child(f.Objects[shared], "spec")["encrypted"] = false }},
		{"wrong mode", "rwx volume", func(f *fixture) { child(f.Objects[shared], "spec")["accessMode"] = "rwo" }},
		{"foreign handle reference", "references a selected restored volume", func(f *fixture) {
			f.Objects["pv//foreign-name"] = document{"kind": "PersistentVolume", "metadata": document{"name": "foreign-name"},
				"spec": document{"storageClassName": "unrelated", "csi": document{"driver": "driver.longhorn.io", "volumeHandle": restoredSharedHandle}}}
		}},
		{"duplicate UID", "volume identities changed", func(f *fixture) {
			child(f.Objects[shared], "metadata")["uid"] = restoredHistoryHandle + "-uid"
		}},
		{"missing namespace", "namespace/" + engineNS, func(f *fixture) { delete(f.Objects, "namespace//"+engineNS) }},
		{"foreign workload", "workload exists before", func(f *fixture) {
			f.Objects[backendDeploymentKey] = document{
				"kind": "Deployment", "metadata": document{"name": backendDeployment.name, "namespace": managementNS, "uid": "foreign"},
			}
		}},
		{"unexpected old seed", "no initialization seed", func(f *fixture) {
			f.Objects[fixtureResourceKey(seedResource)] = document{
				"kind": "ConfigMap", "metadata": document{"name": seedResource.name, "namespace": managementNS, "uid": "foreign"},
			}
		}},
	} {
		t.Run(entry.name, func(t *testing.T) {
			test := setupRecover(t)
			test.edit(t, entry.edit)
			test.recover(t, entry.want)
			assertRecoveryUnchangedBeforePrompt(t, test, 0)
		})
	}
}

func assertRecoveryUnchangedBeforePrompt(t *testing.T, test *initializedFixture, offset int) {
	t.Helper()
	if test.prompts != 0 {
		t.Fatal("refused recovery read the passphrase")
	}
	for _, event := range readEvents(t, test.dir)[offset:] {
		if guardProbeEvent(event) {
			continue
		}
		if event.Args[2] != "get" && !(event.Args[2] == "apply" && slices.Contains(event.Args, "--dry-run=server")) {
			t.Fatalf("refused recovery made a live %s request", event.Args[2])
		}
	}
}

func TestGoInstallerRecoverBindingRetry(t *testing.T) {
	test := setupRecover(t)
	key := fixtureResourceKey(historyRecoveryPV)
	test.edit(t, func(f *fixture) { f.Fail = "lost:" + key })
	test.recover(t, "timeout")
	before := test.fixture(t)
	if kubeObject(before.Objects[key]).uid() == "" || before.Objects[fixtureResourceKey(historyStorage.claimResource())] != nil {
		t.Fatal("expected an owned prebind and no dependent claim at interruption")
	}
	test.edit(t, func(f *fixture) {
		f.Fail = ""
		child(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+restoredSharedHandle], "metadata")["uid"] = "changed"
	})
	offset := len(readEvents(t, test.dir))
	test.recover(t, "volume identities changed")
	if len(provisioningWrites(readEvents(t, test.dir)[offset:])) != 0 || test.prompts != 1 {
		t.Fatal("a replaced volume caused another prompt or write")
	}
	test.edit(t, func(f *fixture) {
		child(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+restoredSharedHandle], "metadata")["uid"] = restoredSharedHandle + "-uid"
		child(f.Objects[key], "spec")["accessModes"] = []string{"ReadWriteMany"}
	})
	test.recover(t, "unexpected recovery volume identity, geometry or claim relationship")
	test.edit(t, func(f *fixture) { f.Objects[key] = before.Objects[key] })
	test.recover(t, "")
	after := test.fixture(t)
	if kubeObject(after.Objects[key]).uid() != kubeObject(before.Objects[key]).uid() || test.prompts != 1 {
		t.Fatal("retry replaced the already-created static prebind or re-prompted")
	}
	test.edit(t, func(f *fixture) {
		delete(f.Objects, fixtureResourceKey(stateResource))
		for _, handle := range []string{restoredSharedHandle, restoredHistoryHandle} {
			child(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+handle], "status")["state"] = "detached"
		}
	})
	test.recover(t, "outside the recorded bootstrap sequence")
}

func TestGoInstallerRecoverHistory(t *testing.T) {
	for _, empty := range []bool{false, true} {
		name, operation := "restored", "--check-history"
		if empty {
			name, operation = "explicit empty", "--initialize-history"
		}
		t.Run(name, func(t *testing.T) {
			test := setupRecover(t)
			if empty {
				test.useEmptyHistory()
			}
			test.recover(t, "")
			installed := test.fixture(t)
			job := kubeObject(installed.Objects[fixtureResourceKey(historyJobResource)])
			container := kubeObject(job.value("spec", "template", "spec", "containers").([]any)[0].(map[string]any))
			mount := kubeObject(container.value("volumeMounts").([]any)[0].(map[string]any))
			if !reflect.DeepEqual(container.value("args"), []any{operation}) || mount.string("mountPath") != "/var/lib/loomspan/application-history" ||
				mount.string("subPath") != "" || (installed.Objects[fixtureResourceKey(historyRecoveryPV)] == nil) != empty {
				t.Fatal("history initializer did not use the selected operation on the correct mounted root")
			}
			if empty {
				claim := kubeObject(installed.Objects[fixtureResourceKey(historyStorage.claimResource())])
				if claim.string("spec", "volumeName") == historyRecoveryPV.name ||
					quantityBytes(claim.string("spec", "resources", "requests", "storage")) != 12<<30 {
					t.Fatal("explicit empty history did not use the requested new RWO claim")
				}
			}
			if installed.Objects[fixtureResourceKey(seedResource)] != nil {
				t.Fatal("Recover created an initialization seed")
			}
			offset := len(readEvents(t, test.dir))
			test.recover(t, "")
			if !reflect.DeepEqual(job, kubeObject(test.fixture(t).Objects[fixtureResourceKey(historyJobResource)])) ||
				len(provisioningWrites(readEvents(t, test.dir)[offset:])) != 0 || test.prompts != 1 {
				t.Fatal("retry reinitialized existing history")
			}
		})
	}
	t.Run("unusable history", func(t *testing.T) {
		test := setupRecover(t)
		test.edit(t, func(f *fixture) { f.Fail = "fail-job:" + historyJobResource.name })
		test.recover(t, "durable")
		assertNoRecoveryRuntime(t, test)
	})
	t.Run("missing shared config", func(t *testing.T) {
		test := setupRecover(t)
		test.edit(t, func(f *fixture) {
			f.SeededConfig = ""
			f.Fail = "fail-job:" + sharedJobResource.name
		})
		test.recover(t, sharedJobResource.name)
		assertNoRecoveryRuntime(t, test)
	})
}

func TestGoInstallerRecoverCredentials(t *testing.T) {
	test := setupRecover(t)
	test.edit(t, func(f *fixture) { f.Fail = "lost:" + fixtureResourceKey(variableKeyResource) })
	test.recover(t, "timeout")
	before := test.fixture(t)
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.recover(t, "")
	f := test.fixture(t)
	variable := kubeObject(f.Objects[fixtureResourceKey(variableKeyResource)])
	if !matchesVariableKey(variable, []byte(f.RecoveryKey)) || variable.uid() != kubeObject(before.Objects[fixtureResourceKey(variableKeyResource)]).uid() {
		t.Fatal("compatible retry did not recover the exact original variable key Secret")
	}
	management := secretBytes(f.Objects[fixtureResourceKey(consoleResource(managementNS))], "api-key")
	engine := secretBytes(f.Objects[fixtureResourceKey(consoleResource(engineNS))], "api-key")
	if !consoleHex.Match(management) || !bytes.Equal(management, engine) || bytes.Equal(management, []byte(f.RecoveryKey)) {
		t.Fatal("replacement cluster Console keys are missing or inconsistent")
	}
	for _, event := range readEvents(t, test.dir) {
		for _, obj := range event.Documents {
			pod := kubeObject(obj)
			if !strings.HasPrefix(pod.resource().name, "loomspan-variable-key-recovery-") {
				continue
			}
			spec := pod.object("spec")
			mounts := namedContainer(spec, "recovery").value("volumeMounts").([]any)
			mount := kubeObject(mounts[0].(map[string]any))
			if len(mounts) != 1 || mount.string("subPath") != "operator-recovery" || mount.value("readOnly") != true ||
				spec.value("automountServiceAccountToken") != false || lenList(spec.value("volumes")) != 1 {
				t.Fatal("protected copy Pod has unexpected credential or mount access")
			}
		}
	}
	assertRecoveryPodsClean(t, test, true)
	raw, err := os.ReadFile(filepath.Join(test.dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(f.RecoveryKey)) || bytes.Contains(raw, []byte(fakePassphrase)) ||
		bytes.Contains(raw, management) || strings.Contains(kubeObject(f.Objects[fixtureResourceKey(stateResource)]).string("data", "bootstrap.json"), f.RecoveryKey) {
		t.Fatal("recover event or checkpoint includes a secret value")
	}
	for _, failure := range []struct{ fault, want string }{
		{"admit-recovery-pod", "required recovery Pod template"},
		{"replace-recovery-pod", "UID or recovery Pod template changed"},
		{"invalid-key", "canonical 32-byte variable key"},
		{"lost-recovery-pod", "timeout"},
	} {
		t.Run(failure.fault, func(t *testing.T) {
			refused := setupRecover(t)
			refused.edit(t, func(f *fixture) {
				f.Fail = failure.fault
				if failure.fault == "invalid-key" {
					f.RecoveryKey = "invalid fixture key"
				}
			})
			refused.recover(t, failure.want)
			assertNoRecoveryRuntime(t, refused)
			if refused.fixture(t).Objects[fixtureResourceKey(variableKeyResource)] != nil {
				t.Fatal("invalid protected copy initiated a variable key write")
			}
			assertRecoveryPodsClean(t, refused, failure.fault != "replace-recovery-pod")
		})
	}
}

func assertRecoveryPodsClean(t *testing.T, test *initializedFixture, wantClean bool) {
	t.Helper()
	events := readEvents(t, test.dir)
	pods, cleanup := 0, 0
	for _, event := range events {
		if guardProbeEvent(event) {
			continue
		}
		if event.Args[2] == "create" && slices.ContainsFunc(event.Documents, func(obj document) bool {
			name := kubeObject(obj).resource().name
			return strings.HasPrefix(name, "loomspan-variable-key-recovery-") || strings.HasPrefix(name, "loomspan-recovery-key-check-")
		}) {
			pods++
		}
		if event.Args[2] == "delete" && strings.Contains(strings.Join(event.Args, " "), "/pods/loomspan-") &&
			!strings.Contains(strings.Join(event.Args, " "), inspectorPrefix) {
			if len(event.Documents) != 1 || kubeObject(event.Documents[0]).string("preconditions", "uid") == "" {
				t.Fatal("recovery Pod cleanup omitted a UID precondition")
			}
			cleanup++
		}
	}
	if pods == 0 || pods != cleanup {
		t.Fatal("every created recovery Pod must have a guarded cleanup attempt")
	}
	f := test.fixture(t)
	remaining := false
	for name := range f.Objects {
		remaining = remaining || strings.HasPrefix(name, "pod/"+managementNS+"/loomspan-")
	}
	if remaining == wantClean {
		t.Fatal("recovery cleanup did not preserve only a replacement Pod")
	}
}

func assertNoRecoveryRuntime(t *testing.T, test *initializedFixture) {
	t.Helper()
	f := test.fixture(t)
	for _, key := range []string{engineDeploymentKey, backendDeploymentKey, "cronjob/" + managementNS + "/loomspan-retention"} {
		if f.Objects[key] != nil {
			t.Fatalf("failed recovery applied workload %s", key)
		}
	}
}

func TestGoInstallerRecoverDatabaseCheck(t *testing.T) {
	test := setupRecover(t)
	test.args = append(test.args, "--postgres-password-key", "restored-password", "--postgres-ca-key", "restored-ca")
	test.edit(t, func(f *fixture) {
		data := child(f.Objects["secret/"+managementNS+"/fixture-postgres"], "data")
		data["restored-password"] = data["password"]
		data["restored-ca"] = child(f.Objects["secret/"+managementNS+"/fixture-ingress"], "data")["tls.crt"]
		f.Fail = "recovery-database"
	})
	test.recover(t, "failed before Succeeded")
	assertNoRecoveryRuntime(t, test)
	assertRecoveryPodsClean(t, test, true)
	before := test.fixture(t)
	state := kubeObject(before.Objects[fixtureResourceKey(stateResource)])
	if state.value("immutable") == true {
		t.Fatal("failed database check completed the immutable recovery checkpoint")
	}
	test.reconcile(t, "finish Recover with the original inputs", originalImages)
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.recover(t, "")
	f := test.fixture(t)
	for _, resource := range []kubeResource{sharedRecoveryPV, historyRecoveryPV, variableKeyResource, passphraseResource, historyJobResource} {
		key := fixtureResourceKey(resource)
		if !reflect.DeepEqual(f.Objects[key], before.Objects[key]) {
			t.Fatalf("database correction replaced %s", resource)
		}
	}
	if f.RecoveryKey != before.RecoveryKey || f.SeededConfig != before.SeededConfig || test.prompts != 1 ||
		kubeObject(f.Objects[fixtureResourceKey(stateResource)]).value("immutable") != true {
		t.Fatal("database correction did not finish the same recovered data")
	}
	pods := 0
	for _, event := range readEvents(t, test.dir) {
		for _, obj := range event.Documents {
			pod := kubeObject(obj)
			if !strings.HasPrefix(pod.resource().name, "loomspan-recovery-key-check-") {
				continue
			}
			pods++
			spec := pod.object("spec")
			container := namedContainer(spec, "key-check")
			mounts := container.value("volumeMounts").([]any)
			volumes := spec.value("volumes").([]any)
			if !reflect.DeepEqual(container.value("args"), []any{"--check-restored-variable-key"}) ||
				spec.value("automountServiceAccountToken") != false || len(mounts) != 3 || len(volumes) != 3 {
				t.Fatal("database check did not use the short-lived isolated entry point")
			}
			config := kubeObject(mounts[0].(map[string]any))
			postgres := kubeObject(volumes[1].(map[string]any)).object("secret")
			variable := kubeObject(volumes[2].(map[string]any)).object("secret")
			if config.string("subPath") != "config" || config.value("readOnly") != true ||
				postgres.string("secretName") != "fixture-postgres" || variable.string("secretName") != variableKeyResource.name ||
				!reflect.DeepEqual(postgres.value("items"), []any{
					map[string]any{"key": "restored-password", "path": "password"},
					map[string]any{"key": "restored-ca", "path": "ca.crt"},
				}) {
				t.Fatal("database check did not project the selected inputs and read-only config")
			}
		}
	}
	if pods != 2 {
		t.Fatal("failed and corrected attempts did not each run a database check")
	}
}

func TestGoInstallerRecoverReadiness(t *testing.T) {
	for _, held := range []string{engineDeploymentKey, backendDeploymentKey} {
		t.Run(held, func(t *testing.T) {
			test := setupRecover(t)
			test.args = append(test.args, "--rollout-timeout", "12s")
			test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{held: 2} })
			emitted := false
			test.onOutput = func(line string) {
				if strings.Contains(line, "Cluster recovery complete") {
					emitted = true
					if rolloutReadCount(readEvents(t, test.dir), held) < 3 {
						t.Error("Recover completed while an earlier replica of the held deployment remained Ready")
					}
				}
			}
			test.recover(t, "")
			if !emitted || test.fixture(t).HoldRollout[held] != 0 {
				t.Fatal("Recover did not pass both held readiness observations")
			}
		})
	}
}

func TestGoInstallerRecoverReconcile(t *testing.T) {
	for _, empty := range []bool{false, true} {
		name := "restored timed out"
		if empty {
			name = "explicit empty"
		}
		t.Run(name, func(t *testing.T) {
			test := setupRecover(t)
			if empty {
				test.useEmptyHistory()
				test.recover(t, "")
			} else {
				test.args = append(test.args, "--rollout-timeout", "2s")
				test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{engineDeploymentKey: -1} })
				test.recover(t, engineDeployment.String())
				test.edit(t, func(f *fixture) { f.HoldRollout = nil })
			}
			before := test.fixture(t)
			offset := len(readEvents(t, test.dir))
			test.reconcile(t, "", originalImages)
			if !reflect.DeepEqual(test.fixture(t).Objects, before.Objects) || test.prompts != 1 {
				t.Fatal("ordinary Reconcile changed the recovered volume or credential identities")
			}
			for _, event := range readEvents(t, test.dir)[offset:] {
				if event.Args[2] == "exec" || strings.Contains(strings.Join(event.Args, " "), "/pods/loomspan-recovery-key-check-") {
					t.Fatal("ordinary Reconcile re-read the protected copy or checked recovery database")
				}
			}
			oldPV := kubeObject(before.Objects[fixtureResourceKey(sharedRecoveryPV)])
			test.edit(t, func(f *fixture) {
				child(f.Objects[fixtureResourceKey(sharedRecoveryPV)], "metadata")["uid"] = "changed"
			})
			offset = len(readEvents(t, test.dir))
			test.reconcile(t, "exact tracked recovery binding", originalImages)
			if len(provisioningWrites(readEvents(t, test.dir)[offset:])) != 0 || oldPV.uid() == "" {
				t.Fatal("Reconcile mutated recovered state after an identity change")
			}
		})
	}
}
