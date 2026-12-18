package k3s

import (
	"bytes"
	"context"
	"encoding/base64"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

const initialFixtureYAML = "# initial seed\r\nmissionTimeouts: {}\r\n"

func TestEngineEgressHasNoUnrestrictedDestination(t *testing.T) {
	policy, err := engineEgressManifest(fixtureProfile(t))
	if err != nil {
		t.Fatal(err)
	}
	rules := policy.value("spec", "egress").([]any)
	if len(rules) == 0 {
		t.Fatal("missing public access")
	}
	for _, rule := range rules {
		peers, _ := rule.(map[string]any)["to"].([]any)
		if len(peers) == 0 {
			t.Fatal("unrestricted destination")
		}
		for _, raw := range peers {
			peer := kubeObject(raw.(map[string]any))
			if len(peer) == 0 || (peer.string("ipBlock", "cidr") == "0.0.0.0/0" && peer.value("ipBlock", "except") == nil) {
				t.Fatal("unrestricted peer")
			}
		}
	}
}

const fixtureBackend = "registry.fixture.invalid/cloud:bootstrap"
const fixtureEngine = "registry.fixture.invalid/engine:fixture"

type initializedFixture struct {
	installerFixture
	args        []string
	prompts     int
	promptError error
	defaults    DeploymentImages
	onOutput    func(string)
}

func setupInitialize(t *testing.T) *initializedFixture {
	t.Helper()
	test := setupGoInstaller(t)
	f := test.fixture(t)
	f.Bootstrap = true
	f.Objects["namespace//"+managementNS] = document{"kind": "Namespace", "apiVersion": "v1"}
	for _, namespace := range []string{managementNS, engineNS} {
		f.Objects["namespace//"+namespace]["status"] = document{"phase": "Active"}
	}
	for _, objects := range []map[string]document{f.Objects, f.Devices} {
		for key, object := range objects {
			parts := strings.Split(key, "/")
			meta := child(object, "metadata")
			if meta == nil {
				meta = document{}
				object["metadata"] = meta
			}
			meta["name"] = parts[2]
			if parts[1] != "" {
				meta["namespace"] = parts[1]
			}
			if meta["uid"] == nil {
				meta["uid"] = "fixture-" + strings.ReplaceAll(key, "/", "-")
			}
		}
	}
	test.write(t, f)
	if err := os.WriteFile(filepath.Join(test.dir, "events.jsonl"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(test.dir, "initial.yaml")
	if err := os.WriteFile(path, []byte(initialFixtureYAML), 0600); err != nil {
		t.Fatal(err)
	}
	return &initializedFixture{installerFixture: test, args: []string{
		"initialize", "--context", fakeContext, "--cluster-issuer", fixtureIssuer,
		"--hostname", "cloud.fixture.invalid", "--backend-image", fixtureBackend, "--engine-image", fixtureEngine,
		"--initial-config", path, "--ingress-tls-secret", "fixture-ingress", "--postgres-secret", "fixture-postgres",
		"--capacity", "20Gi",
	}}
}

func (test *initializedFixture) initialize(t *testing.T, wantError string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	out := observedOutput{destination: &stdout, observe: test.onOutput}
	code := run(context.Background(), test.args, out, &stderr, test.defaults, func() ([]byte, error) {
		test.prompts++
		if test.promptError != nil {
			return nil, test.promptError
		}
		return []byte(fakePassphrase), nil
	})
	output := stdout.String() + stderr.String()
	if strings.Contains(output, fakePassphrase) {
		t.Fatal("output contains the volume passphrase")
	}
	if wantError == "" {
		if code != 0 {
			t.Fatalf("initialize exited %d: %s", code, output)
		}
		requireText(t, stdout.String(), "Context: "+fakeContext, "Full Cloud is ready. Console URL: https://cloud.fixture.invalid")
	} else if code != 1 || !strings.Contains(stderr.String(), wantError) || strings.Contains(stdout.String(), "Console URL") {
		t.Fatalf("initialize exited %d, expected failure containing %q: %s", code, wantError, output)
	}
	return output
}

type observedOutput struct {
	destination *bytes.Buffer
	observe     func(string)
}

func (o observedOutput) Write(p []byte) (int, error) {
	if o.observe != nil {
		o.observe(string(p))
	}
	return o.destination.Write(p)
}

func (test *initializedFixture) edit(t *testing.T, apply func(*fixture)) {
	t.Helper()
	f := test.fixture(t)
	apply(&f)
	test.write(t, f)
}

func guardProbeEvent(event kubeEvent) bool {
	return event.Args[2] == "delete" && strings.Contains(strings.Join(event.Args, " "), "/pods/loomspan-probe-") || event.Args[2] == "create" && len(event.Documents) == 1 && kubeObject(event.Documents[0]).resource().kind == "pod" && strings.HasPrefix(kubeObject(event.Documents[0]).resource().name, "loomspan-probe-")
}
func bootstrapWrites(events []kubeEvent) []kubeEvent {
	var writes []kubeEvent
	for _, event := range events {
		if guardProbeEvent(event) {
			continue
		}
		switch event.Args[2] {
		case "create", "replace", "delete", "apply":
			if !slices.Contains(event.Args, "--dry-run=server") {
				writes = append(writes, event)
			}
		}
	}
	return writes
}

func TestGoInstallerInitializePreflight(t *testing.T) {
	for _, tc := range []struct {
		name, expected string
		edit           func(*fixture)
	}{
		{"stale Check", "Longhorn CSI driver", func(f *fixture) { delete(f.Objects, "csidriver//driver.longhorn.io") }},
		{"skipped Check", "Longhorn CSI driver", func(f *fixture) { delete(f.Objects, "csidriver//driver.longhorn.io") }},
		{"forbidden", "Forbidden", func(f *fixture) { f.Forbid = "crd//certificates.cert-manager.io" }},
		{"issuer not current", "ClusterIssuer", func(f *fixture) {
			issuer := kubeObject(f.Objects["clusterissuer//fixture-issuer"])
			issuer.object("metadata")["generation"] = 2
			issuer["status"] = document{"conditions": []document{{"type": "Ready", "status": "True", "observedGeneration": 1}}}
		}},
		{"namespace missing", managementNS, func(f *fixture) { delete(f.Objects, "namespace//"+managementNS) }},
		{"namespace terminating", engineNS, func(f *fixture) {
			kubeObject(f.Objects["namespace//"+engineNS]).object("metadata")["deletionTimestamp"] = "now"
		}},
		{"wrong TLS cert", "current certificate", func(f *fixture) {
			kubeObject(f.Objects["secret/"+managementNS+"/fixture-ingress"]).object("data")["tls.key"] = "YWJj"
		}},
		{"missing password", "selected password", func(f *fixture) {
			delete(kubeObject(f.Objects["secret/"+managementNS+"/fixture-postgres"]).object("data"), "password")
		}},
		{"admission denied", "Forbidden", func(f *fixture) { f.Fail = "dry-run" }},
		{"additive engine policy", "unsafe-policy", func(f *fixture) {
			f.Objects["networkpolicy/"+engineNS+"/unsafe-policy"] = document{
				"metadata": document{"name": "unsafe-policy", "namespace": engineNS},
				"spec":     document{"policyTypes": []string{"Egress"}, "egress": []document{{}}},
			}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupInitialize(t)
			if tc.name == "stale Check" {
				if code, _, _ := runGoInstaller(checkFixtureArgs()...); code != 0 {
					t.Fatal("initial read-only check did not pass")
				}
			}
			test.edit(t, tc.edit)
			test.initialize(t, tc.expected)
			if test.prompts != 0 || len(bootstrapWrites(readEvents(t, test.dir))) != 0 {
				t.Fatal("a preflight fault triggered a provisioning write or prompt")
			}
		})
	}

	t.Run("prompt unavailable", func(t *testing.T) {
		test := setupInitialize(t)
		test.promptError = errors.New("passphrase prompt requires an interactive terminal")
		test.initialize(t, "requires an interactive terminal")
		if test.prompts != 1 || len(bootstrapWrites(readEvents(t, test.dir))) != 0 {
			t.Fatal("a rejected prompt made a provisioning write")
		}
	})

	t.Run("duplicate configuration section", func(t *testing.T) {
		test := setupInitialize(t)
		seed := filepath.Join(test.dir, "initial.yaml")
		if err := os.WriteFile(seed, []byte("startup: {}\nstartup: {}\n"), 0600); err != nil {
			t.Fatal(err)
		}
		test.initialize(t, "unique string fields")
		if test.prompts != 0 || len(readEvents(t, test.dir)) != 0 {
			t.Fatal("ambiguous seed triggered cluster calls or a prompt")
		}
	})
}

func TestGoInstallerInitializeStorage(t *testing.T) {
	test := setupInitialize(t)
	test.initialize(t, "")
	f := test.fixture(t)
	key := func(r kubeResource) kubeObject { return f.Objects[fixtureResourceKey(r)] }
	state := key(stateResource)
	if state.value("immutable") != true || key(seedResource) != nil || f.SeededConfig != initialFixtureYAML {
		t.Fatal("bootstrap did not seed and finalize durable storage")
	}
	passphrase := key(passphraseResource)
	if !validPassphrase(passphrase) {
		t.Fatal("missing immutable volume passphrase")
	}
	for _, layout := range []storageLayout{historyStorage, sharedStorage} {
		claim := key(layout.claimResource())
		pv := kubeObject(f.Objects["pv//"+claim.string("spec", "volumeName")])
		volume := kubeObject(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+pv.string("spec", "csi", "volumeHandle")])
		for _, operation := range []struct{ parameter, reference string }{
			{"node-stage", "nodeStageSecretRef"}, {"node-publish", "nodePublishSecretRef"}, {"node-expand", "nodeExpandSecretRef"},
		} {
			prefix := "csi.storage.k8s.io/" + operation.parameter + "-secret-"
			class := key(layout.classResource())
			if class.string("parameters", prefix+"name") != passphraseResource.name ||
				class.string("parameters", prefix+"namespace") != managementNS ||
				pv.string("spec", "csi", operation.reference, "name") != passphraseResource.name ||
				pv.string("spec", "csi", operation.reference, "namespace") != managementNS {
				t.Fatal("encryption passphrase reference drift")
			}
		}
		if !jobCondition(key(historyJobResource), "Complete") || volume.value("spec", "encrypted") != true ||
			volume.string("spec", "accessMode") != layout.longhornMode || pv.string("spec", "claimRef", "uid") != claim.uid() {
			t.Fatalf("invalid durable %s binding", layout.accessMode)
		}
	}
	history := key(historyStorage.claimResource())
	shared := key(sharedStorage.claimResource())
	if history.uid() == shared.uid() || history.string("spec", "volumeName") == shared.string("spec", "volumeName") ||
		history.string("spec", "resources", "requests", "storage") == shared.string("spec", "resources", "requests", "storage") {
		t.Fatal("history and shared storage must be separate")
	}
	assertHistoryMount(t, f, "--initialize-history")
	trace := key(tracePVResource)
	if trace.string("spec", "nfs", "path") != "/pvc-fixture/engine-traces" ||
		!equalStrings(trace.value("spec", "mountOptions"), "nfsvers=4.1", "hard", "noresvport", "proto=tcp") ||
		trace.string("spec", "claimRef", "uid") != key(traceClaimResource).uid() {
		t.Fatal("invalid trace-only projection")
	}
	if !jobCondition(key(sharedJobResource), "Complete") || !keepaliveReady(key(keepaliveResource)) {
		t.Fatal("shared initializer or keepalive did not become ready")
	}
	assertBootstrapPodMounts(t, key(sharedJobResource), key(keepaliveResource))
	variable := secretBytes(key(variableKeyResource), "key")
	manager := secretBytes(key(consoleResource(managementNS)), "api-key")
	engine := secretBytes(key(consoleResource(engineNS)), "api-key")
	if len(variable) != 44 || !consoleHex.Match(manager) || !bytes.Equal(manager, engine) ||
		!bytes.Equal(variable, []byte(f.RecoveryKey)) || bytes.Equal(variable, manager) {
		t.Fatal("invalid credential relationships")
	}
	for _, value := range [][]byte{variable, manager, []byte(fakePassphrase)} {
		if strings.Contains(state.string("data", "bootstrap.json"), string(value)) {
			t.Fatal("bootstrap record carries credential bytes")
		}
	}
	certificates, err := installationCertificates(fixtureIssuer)
	if err != nil || len(certificates) != 5 {
		t.Fatal("expected all five certificate requests")
	}
	egress, err := engineEgressManifest(fixtureProfile(t))
	if err != nil || key(egress.resource()) == nil {
		t.Fatal("engine egress protection was not established")
	}
	record, err := decodeBootstrapState(state, bootstrapStages(certificates, egress, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, pair := range []struct{ stage, handle, uid string }{
		{"history binding", historyHandle, history.uid()}, {"shared binding", "pvc-fixture", shared.uid()},
	} {
		entry, _ := record.entry(pair.stage)
		if entry.Facts["volumeHandle"] != pair.handle || entry.Facts["claimUID"] != pair.uid ||
			entry.Facts["volumeUID"] == "" || entry.Facts["pvUID"] == "" {
			t.Errorf("final record is missing %s proof", pair.stage)
		}
	}
	for _, cert := range certificates {
		if !reflect.DeepEqual(key(cert.resource()).value("spec"), cert.value("spec")) {
			t.Fatalf("%s does not have the maintained certificate identity", cert.resource())
		}
	}
	events := readEvents(t, test.dir)
	writes := provisioningWrites(events)
	passphraseIndex := bootstrapWriteIndex(writes, "create", passphraseResource)
	egressIndex := bootstrapWriteIndex(writes, "create", egress.resource())
	historyIndex := bootstrapWriteIndex(writes, "create", historyStorage.classResource())
	sharedIndex := bootstrapWriteIndex(writes, "create", sharedStorage.classResource())
	if passphraseIndex < 0 || egressIndex < 0 || historyIndex <= passphraseIndex || sharedIndex <= historyIndex ||
		egressIndex >= sharedIndex || len(writes) < 2 || writes[len(writes)-2].Args[2] != "replace" || writes[len(writes)-1].Args[2] != "delete" {
		t.Fatal("invalid provisioning sequence")
	}
	if test.prompts != 1 {
		t.Fatalf("expected first passphrase prompt, got %d", test.prompts)
	}
	test.initialize(t, "")
	if test.prompts != 1 || len(provisioningWrites(readEvents(t, test.dir)[len(events):])) != 0 {
		t.Fatal("completed retry prompted or repeated provisioning writes")
	}
}

func provisioningWrites(events []kubeEvent) []kubeEvent {
	writes := bootstrapWrites(events)
	return slices.DeleteFunc(writes, func(event kubeEvent) bool {
		return event.Args[2] == "apply" ||
			(event.Args[2] == "create" && len(event.Documents) == 1 && event.Documents[0]["kind"] == "Pod") ||
			(event.Args[2] == "delete" && strings.Contains(event.Args[4], "/pods/"))
	})
}

func assertBootstrapPodMounts(t *testing.T, bootstrap, keepalive kubeObject) {
	t.Helper()
	pod := bootstrap.object("spec", "template", "spec")
	volumes, _ := pod.value("volumes").([]any)
	if len(volumes) != 3 {
		t.Fatal("shared Job needs exactly its data, seed and variable key volumes")
	}
	expectedVolume := map[string]string{"data": sharedStorage.claim, "initial-config": seedResource.name, "variable-key": variableKeyResource.name}
	for _, item := range volumes {
		volume, _ := item.(map[string]any)
		volumeObject := kubeObject(volume)
		name := volumeObject.string("name")
		want := expectedVolume[name]
		if want == "" || (volumeObject.string("persistentVolumeClaim", "claimName") != want &&
			volumeObject.string("configMap", "name") != want && volumeObject.string("secret", "secretName") != want) {
			t.Fatal("shared Job mounted an unexpected resource")
		}
		delete(expectedVolume, name)
	}
	containers := pod.value("containers").([]any)
	cmd := kubeObject(containers[0].(map[string]any)).value("command").([]any)[2].(string)
	requireText(t, cmd, "install -m 0400 -o 0 -g 0", "chmod 0700", "cmp -s /variable-key/key", "cmp -s /initial/cloud.yaml")
	mounts := kubeObject(keepalive.value("spec", "template", "spec", "containers").([]any)[0].(map[string]any)).value("volumeMounts").([]any)
	if len(mounts) != 1 || kubeObject(mounts[0].(map[string]any)).string("subPath") != "engine-traces" ||
		kubeObject(mounts[0].(map[string]any)).value("readOnly") != true {
		t.Fatal("keepalive must mount the trace subpath read-only")
	}
}

func bootstrapWriteIndex(events []kubeEvent, verb string, r kubeResource) int {
	return slices.IndexFunc(events, func(event kubeEvent) bool {
		return event.Args[2] == verb && len(event.Documents) == 1 && kubeObject(event.Documents[0]).resource() == r
	})
}

func TestGoInstallerInitializeStorageRetry(t *testing.T) {
	test := setupInitialize(t)
	test.edit(t, func(f *fixture) { f.Fail = "replace" })
	test.initialize(t, "Conflict")
	test.edit(t, func(f *fixture) { f.Fail = "lost:" + fixtureResourceKey(historyStorage.claimResource()) })
	test.initialize(t, "timeout")
	history := kubeObject(test.fixture(t).Objects[fixtureResourceKey(historyStorage.claimResource())]).uid()
	test.edit(t, func(f *fixture) { f.Fail = "wait:" + historyJobResource.name })
	test.initialize(t, historyJobResource.name)
	job := kubeObject(test.fixture(t).Objects[fixtureResourceKey(historyJobResource)]).uid()
	test.edit(t, func(f *fixture) { f.Fail = "cleanup" })
	test.initialize(t, "clean up")
	before := test.fixture(t)
	events := readEvents(t, test.dir)
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.initialize(t, "")
	after := test.fixture(t)
	if test.prompts != 2 { // First attempt stopped before the passphrase Secret; later retries reuse it.
		t.Fatalf("retry unexpectedly requested a passphrase %d times", test.prompts)
	}
	if after.SeededConfig != initialFixtureYAML || after.RecoveryKey != before.RecoveryKey {
		t.Fatal("retry changed the recorded shared data")
	}
	if kubeObject(after.Objects[fixtureResourceKey(historyStorage.claimResource())]).uid() != history ||
		kubeObject(after.Objects[fixtureResourceKey(historyJobResource)]).uid() != job {
		t.Fatal("retry replaced history identity or initializer Job")
	}
	seedKey := fixtureResourceKey(seedResource)
	if after.Objects[seedKey] != nil {
		t.Fatal("finalized retry retained the temporary seed")
	}
	for key, object := range before.Objects {
		if key != seedKey && !reflect.DeepEqual(object, after.Objects[key]) {
			t.Errorf("finalized retry changed recorded resource %s", key)
		}
	}
	writes := provisioningWrites(readEvents(t, test.dir)[len(events):])
	if len(writes) != 1 || writes[0].Args[2] != "delete" {
		t.Fatal("bootstrap retry should only remove its own seed before deploying workloads")
	}
}

func TestGoInstallerInitializeCredentialRetry(t *testing.T) {
	test := setupInitialize(t)
	management := fixtureResourceKey(consoleResource(managementNS))
	engine := fixtureResourceKey(consoleResource(engineNS))
	test.edit(t, func(f *fixture) { f.Fail = engine })
	test.initialize(t, consoleSecret)
	first := secretBytes(test.fixture(t).Objects[management], "api-key")
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.initialize(t, "")
	complete := test.fixture(t)
	if !bytes.Equal(first, secretBytes(complete.Objects[engine], "api-key")) {
		t.Fatal("retry replaced the already generated Console key")
	}
	test.edit(t, func(f *fixture) { delete(f.Objects, engine) })
	test.initialize(t, "")
	repaired := test.fixture(t)
	if !bytes.Equal(first, secretBytes(repaired.Objects[engine], "api-key")) {
		t.Fatal("validated survivor did not repair the missing copy")
	}

	for _, tc := range []struct {
		name, expected string
		edit           func(*fixture)
	}{
		{"both missing", consoleMarkerResource.name, func(f *fixture) { delete(f.Objects, management); delete(f.Objects, engine) }},
		{"key mismatch", "disagree", func(f *fixture) {
			kubeObject(f.Objects[engine]).object("data")["api-key"] = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("b"), 64))
		}},
		{"malformed key", "one immutable installation Console key", func(f *fixture) {
			kubeObject(f.Objects[engine]).object("data")["api-key"] = "c2hvcnQ="
		}},
		{"marker mismatch", consoleMarkerResource.name, func(f *fixture) {
			delete(f.Objects, management)
			kubeObject(f.Objects[engine]).object("data")["api-key"] = base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("b"), 64))
		}},
		{"passphrase missing", passphraseResource.name, func(f *fixture) { delete(f.Objects, fixtureResourceKey(passphraseResource)) }},
		{"variable key missing", variableKeyResource.name, func(f *fixture) { delete(f.Objects, fixtureResourceKey(variableKeyResource)) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test.write(t, repaired)
			test.edit(t, tc.edit)
			offset := len(readEvents(t, test.dir))
			test.initialize(t, tc.expected)
			if test.prompts != 1 || len(bootstrapWrites(readEvents(t, test.dir)[offset:])) != 0 {
				t.Fatal("credential inconsistency triggered replacement")
			}
		})
	}
}

func TestGoInstallerInitializeStateFault(t *testing.T) {
	test := setupInitialize(t)
	fresh := test.fixture(t)
	for _, tc := range []struct {
		name, expected string
		edit           func(*fixture)
	}{
		{"retained PV", "retained or foreign volume", func(f *fixture) { f.Objects["pv//pvc-fixture"] = f.Devices["pv//pvc-fixture"] }},
		{"foreign seed", seedResource.name, func(f *fixture) {
			f.Objects[fixtureResourceKey(seedResource)] = document{"metadata": document{"uid": "foreign", "name": seedResource.name, "namespace": managementNS}}
		}},
		{"existing retention", "workload exists before installation bootstrap completed", func(f *fixture) {
			f.Objects["cronjob/"+managementNS+"/loomspan-retention"] = document{"metadata": document{
				"uid": "foreign", "name": "loomspan-retention", "namespace": managementNS,
			}}
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test.write(t, fresh)
			test.edit(t, tc.edit)
			offset := len(readEvents(t, test.dir))
			test.initialize(t, tc.expected)
			if test.prompts != 0 || len(bootstrapWrites(readEvents(t, test.dir)[offset:])) != 0 {
				t.Fatal("unrecorded storage triggered a provisioning write")
			}
		})
	}

	test.write(t, fresh)
	test.edit(t, func(f *fixture) { f.Fail = "wait:" + sharedJobResource.name })
	test.initialize(t, sharedJobResource.name)
	partial := test.fixture(t)
	for _, tc := range []struct {
		name, expected string
		edit           func(*fixture)
	}{
		{"missing Job", sharedJobResource.name, func(f *fixture) { delete(f.Objects, fixtureResourceKey(sharedJobResource)) }},
		{"failed Job", sharedJobResource.name, func(f *fixture) {
			f.Objects[fixtureResourceKey(sharedJobResource)]["status"] = document{"conditions": []document{{"type": "Failed", "status": "True"}}}
		}},
		{"foreign volume identity", "shared binding", func(f *fixture) {
			child(f.Objects["volumes.longhorn.io/"+longhornNS+"/pvc-fixture"], "metadata")["uid"] = "replacement"
		}},
		{"seed changed", seedResource.name, func(f *fixture) {
			child(f.Objects[fixtureResourceKey(seedResource)], "data")["cloud.yaml"] = "foreign: true"
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test.write(t, partial)
			test.edit(t, tc.edit)
			offset := len(readEvents(t, test.dir))
			test.initialize(t, tc.expected)
			if len(bootstrapWrites(readEvents(t, test.dir)[offset:])) != 0 {
				t.Fatal("recorded state fault triggered a provisioning write")
			}
		})
	}
	test.write(t, partial)
	test.edit(t, func(f *fixture) { f.Fail = fixtureResourceKey(traceClaimResource) })
	test.initialize(t, traceClaimResource.name)
	pv := kubeObject(test.fixture(t).Objects[fixtureResourceKey(tracePVResource)]).uid()
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.initialize(t, "")
	if kubeObject(test.fixture(t).Objects[fixtureResourceKey(tracePVResource)]).uid() != pv {
		t.Fatal("trace PVC retry replaced its recorded static PV")
	}
	test.edit(t, func(f *fixture) {
		child(f.Objects["volumes.longhorn.io/"+longhornNS+"/pvc-fixture"], "status")["shareEndpoint"] = "nfs://10.43.3.1/wrong-export"
	})
	offset := len(readEvents(t, test.dir))
	test.initialize(t, "regular IPv4 NFS share endpoint")
	if len(bootstrapWrites(readEvents(t, test.dir)[offset:])) != 0 {
		t.Fatal("share endpoint drift triggered a write")
	}
}

func TestGoInstallerInitializeJobFailsDuringWait(t *testing.T) {
	test := setupInitialize(t)
	test.edit(t, func(f *fixture) { f.Fail = "fail-job:" + historyJobResource.name })
	test.initialize(t, "initializer Job failed; verify its durable filesystem")
	failed := test.fixture(t)
	job := kubeObject(failed.Objects[fixtureResourceKey(historyJobResource)])
	if !jobCondition(job, "Failed") || failed.Objects[fixtureResourceKey(sharedStorage.claimResource())] != nil {
		t.Fatal("terminal history initializer did not stop subsequent bootstrap steps")
	}
	offset := len(readEvents(t, test.dir))
	test.edit(t, func(f *fixture) { f.Fail = "" })
	test.initialize(t, "initializer Job failed; verify its durable filesystem")
	if len(bootstrapWrites(readEvents(t, test.dir)[offset:])) != 0 {
		t.Fatal("retry wrote bootstrap resources despite a terminal initializer")
	}
}

func TestGoInstallerInitializeRejectsChangedHistoryJob(t *testing.T) {
	for _, mutation := range []string{"admit-history-command", "admit-history-subpath"} {
		t.Run(mutation, func(t *testing.T) {
			test := setupInitialize(t)
			test.edit(t, func(f *fixture) { f.Fail = mutation })
			test.initialize(t, historyJobResource.name+": resource identity or required settings do not match bootstrap")
			for _, event := range readEvents(t, test.dir) {
				if event.Args[2] == "wait" && slices.Contains(event.Args, "job/"+historyJobResource.name) {
					t.Fatal("installer waited for a job with a changed operation or mount")
				}
			}
			if f := test.fixture(t); f.Objects[fixtureResourceKey(sharedStorage.claimResource())] != nil {
				t.Fatal("installer provisioned shared storage after rejecting the changed history job")
			}
		})
	}
}
