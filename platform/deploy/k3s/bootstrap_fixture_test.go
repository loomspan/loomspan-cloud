package k3s

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
)

func runFakeBootstrap(dir string, f *fixture, event kubeEvent, consoleKey, variableKey, passphrase string) (bool, error) {
	args := event.Args
	switch args[2] {
	case "create", "replace", "apply":
		if len(event.Documents) != 1 {
			return true, errors.New("expected one bootstrap object")
		}
		obj := kubeObject(event.Documents[0])
		r := obj.resource()
		key := fixtureResourceKey(r)
		if args[2] == "apply" {
			if !slices.Contains(args, "--dry-run=server") || r.kind != "certificate" {
				return true, errors.New("unexpected bootstrap apply")
			}
			if f.Fail == "dry-run" {
				return true, errors.New("Forbidden")
			}
			return true, json.NewEncoder(os.Stdout).Encode(obj)
		}
		old := kubeObject(f.Objects[key])
		if f.Fail == key || (args[2] == "replace" && f.Fail == "replace") {
			return true, errors.New("Conflict")
		}
		meta := obj.object("metadata")
		f.NextBootstrapUID++
		if args[2] == "create" {
			if old != nil {
				return true, errors.New("AlreadyExists")
			}
			meta["uid"] = "go-fixture-" + strconv.Itoa(f.NextBootstrapUID)
		} else {
			if old == nil || old.value("immutable") == true || old.uid() != obj.uid() ||
				old.string("metadata", "resourceVersion") != obj.string("metadata", "resourceVersion") {
				return true, errors.New("Conflict")
			}
		}
		meta["resourceVersion"] = strconv.Itoa(f.NextBootstrapUID)
		if r.kind == "pv" {
			canonicalizeFixtureStorage(obj.object("spec", "capacity"))
		}
		if r.kind == "pvc" {
			canonicalizeFixtureStorage(obj.object("spec", "resources", "requests"))
		}
		switch r {
		case passphraseResource:
			obj["data"] = document{"CRYPTO_KEY_PROVIDER": "c2VjcmV0", "CRYPTO_KEY_VALUE": base64.StdEncoding.EncodeToString([]byte(passphrase))}
			delete(obj, "stringData")
		case variableKeyResource:
			obj["data"] = document{"key": base64.StdEncoding.EncodeToString([]byte(variableKey))}
			delete(obj, "stringData")
		case historyJobResource:
			containers := obj.value("spec", "template", "spec", "containers").([]any)
			container := kubeObject(containers[0].(map[string]any))
			switch f.Fail {
			case "admit-history-command":
				container["command"] = []string{"/bin/true"}
			case "admit-history-subpath":
				mounts := container.value("volumeMounts").([]any)
				mounts[0].(map[string]any)["subPath"] = "alternate"
			}
		case consoleResource(managementNS), consoleResource(engineNS):
			obj["data"] = document{"api-key": base64.StdEncoding.EncodeToString([]byte(consoleKey))}
			delete(obj, "stringData")
		case historyStorage.claimResource(), sharedStorage.claimResource():
			bindFakeLonghorn(f, obj)
		case historyRecoveryPV, sharedRecoveryPV:
			obj["status"] = document{"phase": "Available"}
		case traceClaimResource:
			pv := kubeObject(f.Objects[fixtureResourceKey(tracePVResource)])
			if pv == nil {
				return true, errors.New("trace PV missing")
			}
			pv.object("spec", "claimRef")["uid"] = obj.uid()
			pv["status"] = document{"phase": "Bound"}
			obj["status"] = document{"phase": "Bound"}
		case tracePVResource:
			// The API omits an empty PV storageClassName when storing JSON.
			delete(obj.object("spec"), "storageClassName")
			obj["status"] = document{"phase": "Available"}
		case keepaliveResource:
			obj.object("metadata")["generation"] = 1
			obj["status"] = document{"observedGeneration": 1, "availableReplicas": 1, "updatedReplicas": 1}
		}
		if r.kind == "pod" && strings.HasPrefix(r.name, "loomspan-variable-key-recovery-") {
			obj["status"] = document{"phase": "Running", "conditions": []document{{"type": "Ready", "status": "True"}}}
			if f.Fail == "admit-recovery-pod" {
				obj.object("spec")["automountServiceAccountToken"] = true
			}
		}
		if r.kind == "pod" && strings.HasPrefix(r.name, "loomspan-recovery-key-check-") {
			phase := "Succeeded"
			if f.Fail == "recovery-database" {
				phase = "Failed"
			}
			obj["status"] = document{"phase": phase}
		}
		f.Objects[key] = obj
		if err := writeFixture(dir, *f); err != nil {
			return true, err
		}
		if f.Fail == "lost:"+key || f.Fail == "lost-recovery-pod" && r.kind == "pod" && strings.HasPrefix(r.name, "loomspan-variable-key-recovery-") {
			return true, errors.New("timeout")
		}
		return true, json.NewEncoder(os.Stdout).Encode(obj)
	case "wait":
		for _, r := range []kubeResource{historyJobResource, sharedJobResource} {
			if !slices.Contains(args, "job/"+r.name) {
				continue
			}
			if f.Fail == "wait:"+r.name {
				return true, errors.New("timeout")
			}
			object := kubeObject(f.Objects[fixtureResourceKey(r)])
			if object == nil {
				return true, errors.New("NotFound")
			}
			if f.Fail == "fail-job:"+r.name {
				object["status"] = document{"conditions": []document{{"type": "Failed", "status": "True"}}}
				if err := writeFixture(dir, *f); err != nil {
					return true, err
				}
				return true, errors.New("timeout")
			}
			object["status"] = document{"conditions": []document{{"type": "Complete", "status": "True"}}}
			if r == sharedJobResource {
				pod := object.object("spec", "template", "spec")
				command := namedContainer(pod, "bootstrap").value("command").([]any)
				if strings.Contains(command[2].(string), `[ "true" = "false" ]`) {
					if f.SeededConfig == "" || f.RecoveryKey == "" {
						return true, errors.New("expected an existing restored config and key copy")
					}
					return true, writeFixture(dir, *f)
				}
				seed := kubeObject(f.Objects[fixtureResourceKey(seedResource)]).string("data", "cloud.yaml")
				key := secretBytes(f.Objects[fixtureResourceKey(variableKeyResource)], "key")
				if seed == "" || len(key) != 44 {
					return true, errors.New("missing fixture seed or variable key")
				}
				f.SeededConfig, f.RecoveryKey = seed, string(key)
			}
			return true, writeFixture(dir, *f)
		}
		return true, errors.New("unexpected wait")
	case "delete":
		if len(args) < 5 || args[3] != "--raw" || len(event.Documents) != 1 {
			return true, errors.New("expected UID-guarded raw delete")
		}
		if f.Fail == "cleanup" {
			return true, errors.New("Forbidden")
		}
		key := fixtureResourceKey(seedResource)
		if _, name, ok := strings.Cut(args[4], "/pods/"); ok && (strings.HasPrefix(name, "loomspan-variable-key-recovery-") ||
			strings.HasPrefix(name, "loomspan-recovery-key-check-")) {
			key = "pod/" + managementNS + "/" + name
		} else if !strings.HasSuffix(args[4], "/configmaps/"+seedResource.name) {
			return true, errors.New("unexpected raw delete")
		}
		obj := kubeObject(f.Objects[key])
		if obj == nil {
			return true, errors.New("NotFound")
		}
		if kubeObject(event.Documents[0]).string("preconditions", "uid") != obj.uid() {
			return true, errors.New("Conflict")
		}
		delete(f.Objects, key)
		return true, writeFixture(dir, *f)
	case "exec":
		if !strings.HasPrefix(args[3], "loomspan-variable-key-recovery-") {
			return false, nil
		}
		key := "pod/" + managementNS + "/" + args[3]
		if f.Objects[key] == nil || !slices.Contains(args, "recovery") || !slices.Contains(args, readRecoveredKey) {
			return true, errors.New("invalid protected copy exec")
		}
		if f.Fail == "replace-recovery-pod" {
			child(f.Objects[key], "metadata")["uid"] = "replacement-pod"
			if err := writeFixture(dir, *f); err != nil {
				return true, err
			}
		}
		_, err := fmt.Fprint(os.Stdout, f.RecoveryKey)
		return true, err
	default:
		return false, nil
	}
}

// Model the API's DecimalSI serialization for exact fixture capacities, such
// as the byte count read from a restored Longhorn volume.
func canonicalizeFixtureStorage(quantity kubeObject) {
	value, err := strconv.ParseInt(quantity.string("storage"), 10, 64)
	if err == nil && value > 0 && value%1000 == 0 {
		quantity["storage"] = strconv.FormatInt(value/1000, 10) + "k"
	}
}

func fixtureResourceKey(r kubeResource) string {
	return fmt.Sprintf("%s/%s/%s", r.kind, r.namespace, r.name)
}

func bindFakeLonghorn(f *fixture, claim kubeObject) {
	r := claim.resource()
	if prebind := claim.string("spec", "volumeName"); prebind != "" {
		pv := kubeObject(f.Objects["pv//"+prebind])
		pv.object("spec", "claimRef")["uid"] = claim.uid()
		pv["status"] = document{"phase": "Bound"}
		claim["status"] = document{"phase": "Bound"}
		handle := pv.string("spec", "csi", "volumeHandle")
		volume := kubeObject(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+handle])
		volume.object("status")["state"] = "attached"
		if r == sharedStorage.claimResource() {
			volume.object("status")["shareEndpoint"] = "nfs://10.43.70.5/" + handle
			f.Objects["service/"+longhornNS+"/"+handle] = document{
				"kind": "Service", "apiVersion": "v1",
				"metadata": document{"name": handle, "namespace": longhornNS, "uid": handle + "-service"},
				"spec": document{"type": "ClusterIP", "clusterIP": "10.43.70.5",
					"ports": []document{{"port": 2049, "protocol": "TCP"}}},
			}
		}
		return
	}
	device := kubeObject(f.Devices[fixtureResourceKey(r)])
	name := device.string("spec", "volumeName")
	claim.object("spec")["volumeName"] = name
	claim["status"] = document{"phase": "Bound"}
	pv := kubeObject(f.Devices["pv//"+name])
	pv.object("spec", "claimRef")["uid"] = claim.uid()
	pv.object("spec", "capacity")["storage"] = claim.string("spec", "resources", "requests", "storage")
	f.Objects["pv//"+name] = pv
	for _, kind := range []string{"volumes.longhorn.io", "service"} {
		key := fixtureResourceKey(kubeResource{kind: kind, namespace: longhornNS, name: name})
		if obj := f.Devices[key]; obj != nil {
			f.Objects[key] = obj
		}
	}
}
