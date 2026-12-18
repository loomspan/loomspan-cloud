package k3s

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"go.yaml.in/yaml/v4"
)

const (
	fakeContext    = "explicit-fixture-context"
	fakePassphrase = "synthetic fixture passphrase 🔐"
	managementNS   = "loomspan-management"
	engineNS       = "loomspan-engine"
	longhornNS     = "longhorn-system"
	consoleSecret  = "loomspan-console-api-key"
	variableSecret = "loomspan-variable-encryption-key"
	historyClaim   = "loomspan-history"
	historyClass   = "loomspan-encrypted-history-rwo"
	historyHandle  = "history-fixture"
)

type document = map[string]any

type fixture struct {
	Objects                   map[string]document
	Devices                   map[string]document
	Forbid                    string
	Malformed                 string
	Fail                      string
	EngineEnforcementOverride string
	RecoveryKey               string
	PolicyJSON                string
	PolicyError               string
	Lingering                 int
	Bootstrap                 bool
	NextBootstrapUID          int
	SeededConfig              string
	HoldRollout               map[string]int
	RolloutReadsBeforeBlock   map[string]int
	DrainPodReads             map[string]int
	ScaleOwnsReplicas         map[string]bool
}

type kubeEvent struct {
	Args      []string
	Documents []document
}

func TestMain(m *testing.M) {
	name := strings.TrimSuffix(filepath.Base(os.Args[0]), ".exe")
	if name == "kubectl" && os.Getenv("LOOMSPAN_KUBE_FIXTURE") != "" {
		os.Exit(fakeKube(os.Getenv("LOOMSPAN_KUBE_FIXTURE"), os.Args[1:]))
	}
	os.Exit(m.Run())
}

func assertHistoryMount(t *testing.T, installed fixture, operation string) {
	t.Helper()
	job := installed.Objects["job/"+managementNS+"/loomspan-history-bootstrap"]
	pod := child(child(child(job, "spec"), "template"), "spec")
	container := pod["containers"].([]any)[0].(map[string]any)
	if !equalStrings(container["args"], operation) ||
		child(pod["volumes"].([]any)[0].(map[string]any), "persistentVolumeClaim")["claimName"] != historyClaim ||
		child(pod, "securityContext")["runAsUser"] != float64(10001) ||
		child(pod, "securityContext")["fsGroup"] != float64(10001) {
		t.Fatal("history bootstrap must use its explicit operation and scoped volume")
	}
	bound := installed.Objects["pvc/"+managementNS+"/"+historyClaim]
	if !equalStrings(child(bound, "spec")["accessModes"], "ReadWriteOnce") ||
		child(bound, "spec")["storageClassName"] != historyClass {
		t.Fatal("history claim must be a dedicated RWO claim")
	}
}

func assertIngressManifest(t *testing.T, obj document) {
	t.Helper()
	spec := child(obj, "spec")
	if !equalStrings(spec["entryPoints"], "websecure") || child(spec, "tls")["secretName"] != "fixture-ingress" {
		t.Fatal("unexpected HTTPS entrypoint or certificate")
	}
	routes := spec["routes"].([]any)
	if len(routes) != 4 {
		t.Fatal("expected exactly four routes")
	}
	for i, want := range []struct {
		readBudget  any
		writeBudget string
		rule        string
		priority    float64
	}{
		{"210s", "210s", "Method(`POST`) && PathRegexp(`^/api/cloud/v1/applications/[^/]+/(publish|restart)$`)", 300},
		{"210s", "210s", "Method(`POST`) && Path(`/mcp`)", 250},
		{"150s", "150s", "Method(`POST`) && PathRegexp(`^/api/cloud/v1/applications/[^/]+/invoke$`)", 200},
		{nil, "0s", "!Path(`/readyz`) && !Path(`/internal/v1/retention`) && !PathPrefix(`/internal/v1/retention/`) && !(Method(`POST`) && PathRegexp(`^/api/cloud/v1/applications/[^/]+/invoke$`))", 100},
	} {
		route := routes[i].(map[string]any)
		service := route["services"].([]any)[0].(map[string]any)
		timeouts := child(route, "respondingTimeouts")
		serviceName := "loomspan-cloud"
		var nativeLB any
		if want.priority == 200 || want.priority == 250 {
			serviceName, nativeLB = "loomspan-invoke-150000000000", true
		}
		if route["match"] != "Host(`cloud.fixture.invalid`) && "+want.rule || route["priority"] != want.priority ||
			timeouts["readTimeout"] != want.readBudget || timeouts["writeTimeout"] != want.writeBudget || route["middlewares"] != nil ||
			service["name"] != serviceName || service["nativeLB"] != nativeLB || service["port"] != float64(8080) {
			t.Fatalf("unexpected ingress route %d", i)
		}
	}
}

func child(obj document, key string) document {
	value, _ := obj[key].(map[string]any)
	return value
}

func equalStrings(value any, expect ...string) bool {
	list, ok := value.([]any)
	if !ok || len(list) != len(expect) {
		return false
	}
	for i, item := range list {
		if item != expect[i] {
			return false
		}
	}
	return true
}

type installerFixture struct {
	dir string
}

func setupKubectlFixture(t *testing.T) installerFixture {
	t.Helper()
	dir := t.TempDir()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	name := "kubectl"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	code, err := os.ReadFile(executable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), code, 0700); err != nil {
		t.Fatal(err)
	}
	test := installerFixture{dir: dir}
	test.write(t, newFixture(t))
	return test
}

func (test installerFixture) fixture(t *testing.T) fixture {
	t.Helper()
	f, err := readFixture(test.dir)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (test installerFixture) write(t *testing.T, f fixture) {
	t.Helper()
	if err := writeFixture(test.dir, f); err != nil {
		t.Fatal(err)
	}
}

func readFixture(dir string) (fixture, error) {
	var f fixture
	raw, err := os.ReadFile(filepath.Join(dir, "cluster.json"))
	if err != nil {
		return f, err
	}
	return f, json.Unmarshal(raw, &f)
}

func writeFixture(dir string, f fixture) error {
	raw, err := json.Marshal(f)
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "cluster.json"), raw, 0600)
}

func readEvents(t *testing.T, dir string) []kubeEvent {
	t.Helper()
	file, err := os.Open(filepath.Join(dir, "events.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	decoder := json.NewDecoder(file)
	var events []kubeEvent
	for decoder.More() {
		var event kubeEvent
		if err := decoder.Decode(&event); err != nil {
			t.Fatal(err)
		}
		if len(event.Args) < 3 || event.Args[0] != "--context" || event.Args[1] != fakeContext {
			t.Fatal("kubectl command did not select the explicit context")
		}
		events = append(events, event)
	}
	return events
}

func fakeKube(dir string, args []string) int {
	if err := runFakeKube(dir, args); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

func runFakeKube(dir string, args []string) error {
	if len(args) < 3 || args[0] != "--context" || args[1] != fakeContext {
		return fmt.Errorf("missing explicit fixture context")
	}
	raw, err := io.ReadAll(os.Stdin)
	if err != nil {
		return err
	}
	event := kubeEvent{Args: args}
	var rawConsoleKey string
	var rawVariableKey string
	var rawPassphrase string
	decoder := yaml.NewDecoder(strings.NewReader(string(raw)))
	for {
		var obj document
		if err := decoder.Decode(&obj); err != nil {
			if err == io.EOF {
				break
			}
			return err
		}
		if obj["kind"] == "Secret" && child(obj, "metadata")["name"] == consoleSecret {
			data := child(obj, "stringData")
			rawConsoleKey, _ = data["api-key"].(string)
			data["api-key"] = len(rawConsoleKey) == 64
		} else if obj["kind"] == "Secret" && child(obj, "metadata")["name"] == variableSecret {
			data := child(obj, "stringData")
			rawVariableKey, _ = data["key"].(string)
			decoded, err := base64.StdEncoding.Strict().DecodeString(rawVariableKey)
			data["key"] = err == nil && len(decoded) == 32 && base64.StdEncoding.EncodeToString(decoded) == rawVariableKey
		} else if obj["kind"] == "Secret" {
			data := child(obj, "stringData")
			rawPassphrase, _ = data["CRYPTO_KEY_VALUE"].(string)
			data["CRYPTO_KEY_VALUE"] = data["CRYPTO_KEY_VALUE"] == fakePassphrase
		}
		event.Documents = append(event.Documents, obj)
	}
	file, err := os.OpenFile(filepath.Join(dir, "events.jsonl"), os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0600)
	if err != nil {
		return err
	}
	err = json.NewEncoder(file).Encode(event)
	file.Close()
	if err != nil {
		return err
	}
	f, err := readFixture(dir)
	if err != nil {
		return err
	}
	action := args[2]
	if f.Bootstrap {
		if handled, err := runFakeDeployment(dir, &f, event); handled {
			return err
		}
		handled, err := runFakeBootstrap(dir, &f, event, rawConsoleKey, rawVariableKey, rawPassphrase)
		if handled {
			return err
		}
	}
	switch action {
	case "get":
		kind, name, namespace := args[3], "", ""
		if kind == "services" && slices.Contains(args, "--all-namespaces") {
			var items []document
			for key, svc := range f.Objects {
				if strings.HasPrefix(key, "service/") {
					items = append(items, svc)
				}
			}
			return json.NewEncoder(os.Stdout).Encode(document{"items": items})
		}
		if kind == "pods" {
			kind = "pod"
		}
		if !strings.HasPrefix(args[4], "-") {
			name = args[4]
		}
		if i := slices.Index(args, "-n"); i >= 0 {
			namespace = args[i+1]
		}
		key := kind + "/" + namespace + "/" + name
		if f.Forbid == key {
			return fmt.Errorf("Forbidden")
		}
		if f.Malformed == key {
			_, err := io.WriteString(os.Stdout, "{malformed")
			return err
		}
		if name == "" {
			items := []document{}
			if kind == "pod" && f.Lingering > 0 {
				f.Lingering--
				if err := writeFixture(dir, f); err != nil {
					return err
				}
				return json.NewEncoder(os.Stdout).Encode(document{"items": []document{{"metadata": document{"deletionTimestamp": "synthetic"}}}})
			}
			for key, obj := range f.Objects {
				if strings.HasPrefix(key, kind+"/"+namespace+"/") {
					items = append(items, obj)
				}
			}
			return json.NewEncoder(os.Stdout).Encode(document{"items": items})
		}
		if obj := f.Objects[key]; obj != nil {
			return json.NewEncoder(os.Stdout).Encode(obj)
		}
		return nil
	case "create":
		kinds := map[string]string{"Secret": "secret", "ConfigMap": "configmap", "StorageClass": "storageclass",
			"PersistentVolumeClaim": "pvc", "PersistentVolume": "pv", "Job": "job", "Pod": "pod"}
		for _, obj := range event.Documents {
			meta := child(obj, "metadata")
			namespace, _ := meta["namespace"].(string)
			name := meta["name"].(string)
			key := kinds[obj["kind"].(string)] + "/" + namespace + "/" + name
			if f.Objects[key] != nil {
				return fmt.Errorf("AlreadyExists")
			}
			f.Objects[key] = obj
			if strings.HasPrefix(name, "loomspan-timeout-inspector-") {
				phase := "Succeeded"
				if f.PolicyError != "" {
					phase = "Failed"
				}
				obj["status"] = document{"phase": phase}
			}
			if name == consoleSecret {
				if f.Fail == key {
					return fmt.Errorf("Conflict")
				}
				delete(obj, "stringData")
				obj["data"] = document{"api-key": base64.StdEncoding.EncodeToString([]byte(rawConsoleKey))}
			}
			if name == variableSecret {
				delete(obj, "stringData")
				obj["data"] = document{"key": base64.StdEncoding.EncodeToString([]byte(rawVariableKey))}
			}
			if device := f.Devices[key]; device != nil && name != "loomspan-storage-state" {
				f.Objects[key] = device
			}
			if name == "loomspan-data" {
				for _, related := range []string{"pv//pvc-fixture", "volumes.longhorn.io/" + longhornNS + "/pvc-fixture", "service/" + longhornNS + "/pvc-fixture"} {
					f.Objects[related] = f.Devices[related]
				}
			}
			if name == historyClaim {
				pv := "pv//" + child(f.Objects[key], "spec")["volumeName"].(string)
				f.Objects[pv] = f.Devices[pv]
				volume := "volumes.longhorn.io/" + longhornNS + "/" + historyHandle
				f.Objects[volume] = f.Devices[volume]
			}
		}
	case "delete":
		delete(f.Objects, args[3]+"/"+args[6]+"/"+args[4])
	case "logs":
		if !strings.HasPrefix(args[3], "loomspan-timeout-inspector-") {
			return fmt.Errorf("unsupported fixture logs")
		}
		output := f.PolicyJSON
		if f.PolicyError != "" {
			output = f.PolicyError
		} else if output == "" {
			output = `{"default":"60s","maximum":"120s","engine":"135s","public":"150s","publicNanoseconds":"150000000000"}`
		}
		_, err := fmt.Fprintln(os.Stdout, output)
		return err
	case "scale":
		name := strings.TrimPrefix(args[3], "deployment/")
		if f.Fail == "scale/"+name {
			return fmt.Errorf("Conflict")
		}
		deploy := f.Objects["deployment/"+args[6]+"/"+name]
		if deploy == nil || args[4] != "--replicas=0" {
			return fmt.Errorf("invalid fixture scale")
		}
		child(deploy, "spec")["replicas"] = 0
		if child(deploy, "metadata") == nil {
			deploy["metadata"] = document{}
		}
		child(deploy, "metadata")["generation"] = 2
		deploy["status"] = document{"replicas": 0, "observedGeneration": 2}
	case "exec":
		pod := f.Objects["pod/"+args[4]+"/"+args[5]]
		if pod == nil || f.RecoveryKey == "" {
			return fmt.Errorf("NotFound")
		}
		_, err := io.WriteString(os.Stdout, f.RecoveryKey)
		return err
	case "apply":
		if f.Fail != "" && slices.Contains(args, f.Fail) {
			return fmt.Errorf("Conflict")
		}
		if f.Fail == "ingress-dry-run" && slices.Contains(args, "--dry-run=server") &&
			slices.ContainsFunc(event.Documents, func(obj document) bool { return obj["kind"] == "IngressRoute" }) {
			return fmt.Errorf("Conflict")
		}
		if !slices.Contains(args, "--dry-run=server") {
			var appliedNamespaces []document
			for _, obj := range event.Documents {
				if obj["kind"] == "RuntimeClass" {
					appliedNamespaces = append(appliedNamespaces, obj)
					continue
				}
				if obj["kind"] == "Namespace" {
					meta := child(obj, "metadata")
					key := fmt.Sprintf("namespace//%s", meta["name"])
					if existing := f.Objects[key]; existing != nil {
						existingMeta := child(existing, "metadata")
						if existingMeta == nil {
							existingMeta = document{}
							existing["metadata"] = existingMeta
						}
						if incoming := child(meta, "labels"); len(incoming) != 0 {
							labels := child(existingMeta, "labels")
							if labels == nil {
								labels = document{}
								existingMeta["labels"] = labels
							}
							for name, value := range incoming {
								labels[name] = value
							}
						}
					} else {
						f.Objects[key] = obj
					}
					if key == "namespace//"+engineNS && f.EngineEnforcementOverride != "" {
						labels := child(child(f.Objects[key], "metadata"), "labels")
						labels["pod-security.kubernetes.io/enforce"] = f.EngineEnforcementOverride
					}
					appliedNamespaces = append(appliedNamespaces, f.Objects[key])
					continue
				}
				kinds := map[string]string{"Deployment": "deployment", "NetworkPolicy": "networkpolicy", "Certificate": "certificate", "CronJob": "cronjob",
					"Service": "service", "IngressRoute": "ingressroute"}
				kind := kinds[obj["kind"].(string)]
				if kind != "" {
					meta := child(obj, "metadata")
					f.Objects[fmt.Sprintf("%s/%s/%s", kind, meta["namespace"], meta["name"])] = obj
				}
			}
			if slices.Contains(args, "json") && len(appliedNamespaces) != 0 {
				if err := json.NewEncoder(os.Stdout).Encode(document{"kind": "List", "apiVersion": "v1", "items": appliedNamespaces}); err != nil {
					return err
				}
			}
		}
	case "wait":
		if slices.Contains(args, "job/loomspan-history-bootstrap") && f.Fail == "history-bootstrap" {
			return fmt.Errorf("fixture history check failed")
		}
		if slices.Contains(args, "job/loomspan-storage-bootstrap") {
			key := f.Objects["secret/"+managementNS+"/"+variableSecret]
			if key != nil {
				encoded, _ := child(key, "data")["key"].(string)
				data, err := base64.StdEncoding.DecodeString(encoded)
				if err != nil || len(data) != 44 {
					return fmt.Errorf("invalid variable key projection")
				}
				f.RecoveryKey = string(data)
			} else if f.RecoveryKey == "" {
				return fmt.Errorf("missing protected variable key")
			}
		}
	case "rollout":
	default:
		return fmt.Errorf("unsupported fixture command")
	}
	return writeFixture(dir, f)
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	certificate := &x509.Certificate{SerialNumber: big.NewInt(1), DNSNames: []string{"cloud.fixture.invalid"},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	der, err := x509.CreateCertificate(rand.Reader, certificate, certificate, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	encodePEM := func(name string, value []byte) string {
		return base64.StdEncoding.EncodeToString(pem.EncodeToMemory(&pem.Block{Type: name, Bytes: value}))
	}
	timeouts := document{"readTimeout": document{"type": "string"}, "writeTimeout": document{"type": "string"}}
	routeSchema := document{"properties": document{"respondingTimeouts": document{"properties": timeouts}}}
	routeProps := document{"properties": document{"spec": document{"properties": document{"routes": document{"items": routeSchema}}}}}
	objects := map[string]document{
		"deployment/kube-system/traefik": {"spec": document{"template": document{"spec": document{"containers": []document{
			{"name": "traefik", "image": "traefik:v3.8.0", "args": []string{"--entrypoints.websecure.address=:8443/tcp", "--providers.kubernetescrd"}},
		}}}}, "status": document{"availableReplicas": 1}},
		"crd//ingressroutes.traefik.io": {"spec": document{"versions": []document{
			{"name": "v1alpha1", "served": true, "schema": document{"openAPIV3Schema": routeProps}},
		}}},
		"csidriver//driver.longhorn.io":     {"kind": "CSIDriver"},
		"crd//volumes.longhorn.io":          {"kind": "CustomResourceDefinition"},
		"crd//certificates.cert-manager.io": {"spec": document{"versions": []document{{"name": "v1", "served": true}}}},
		"clusterissuer//fixture-issuer":     {"status": document{"conditions": []document{{"type": "Ready", "status": "True"}}}},
		"daemonset/" + longhornNS + "/longhorn-manager": {"spec": document{"template": document{"spec": document{"containers": []document{
			{"name": "longhorn-manager", "image": "longhorn/longhorn-manager:v1.13.0"},
		}}}}, "status": document{"numberReady": 1}},
		"namespace//" + engineNS: {"apiVersion": "v1", "kind": "Namespace", "metadata": document{
			"name": engineNS, "labels": document{"pod-security.kubernetes.io/enforce": "restricted"},
		}},
		"secret/" + managementNS + "/fixture-ingress": {"type": "kubernetes.io/tls", "data": document{
			"tls.crt": encodePEM("CERTIFICATE", der), "tls.key": encodePEM("PRIVATE KEY", private),
		}},
		"secret/" + managementNS + "/fixture-postgres": {"type": "Opaque", "data": document{"password": "dGVzdA=="}},
	}
	meta := func(name, uid string) document { return document{"name": name, "uid": uid} }
	claimRef := func(namespace, name, uid string) document {
		return document{"name": name, "namespace": namespace, "uid": uid}
	}
	ref := document{"name": "loomspan-volume-passphrase", "namespace": managementNS}
	params := document{"encrypted": "true", "migratable": "false", "fsType": "ext4"}
	for _, operation := range []string{"node-stage", "node-publish", "node-expand"} {
		params["csi.storage.k8s.io/"+operation+"-secret-name"] = ref["name"]
		params["csi.storage.k8s.io/"+operation+"-secret-namespace"] = ref["namespace"]
	}
	binding := document{"phase": "Bound"}
	devices := map[string]document{
		"secret/" + managementNS + "/loomspan-volume-passphrase": {"type": "Opaque", "immutable": true,
			"metadata": meta("loomspan-volume-passphrase", "secret-fixture"),
			"data":     document{"CRYPTO_KEY_PROVIDER": "c2VjcmV0", "CRYPTO_KEY_VALUE": "dGVzdA=="},
		},
		"storageclass//loomspan-encrypted-rwx": {"metadata": meta("loomspan-encrypted-rwx", "class-fixture"),
			"provisioner": "driver.longhorn.io", "reclaimPolicy": "Retain", "volumeBindingMode": "Immediate", "parameters": params},
		"storageclass//" + historyClass: {"metadata": meta(historyClass, "history-class-fixture"),
			"provisioner": "driver.longhorn.io", "reclaimPolicy": "Retain", "volumeBindingMode": "Immediate", "parameters": params},
		"pvc/" + managementNS + "/" + historyClaim: {"metadata": meta(historyClaim, "history-claim-fixture"),
			"status": binding, "spec": document{"volumeName": historyHandle, "storageClassName": historyClass,
				"volumeMode": "Filesystem", "accessModes": []string{"ReadWriteOnce"}}},
		"pv//" + historyHandle: {"metadata": meta(historyHandle, "history-pv-fixture"), "status": binding,
			"spec": document{"storageClassName": historyClass, "volumeMode": "Filesystem", "accessModes": []string{"ReadWriteOnce"},
				"capacity": document{"storage": "10Gi"}, "persistentVolumeReclaimPolicy": "Retain",
				"claimRef": claimRef(managementNS, historyClaim, "history-claim-fixture"),
				"csi": document{"driver": "driver.longhorn.io", "fsType": "ext4", "volumeHandle": historyHandle,
					"nodeStageSecretRef": ref, "nodePublishSecretRef": ref, "nodeExpandSecretRef": ref}}},
		"volumes.longhorn.io/" + longhornNS + "/" + historyHandle: {"metadata": meta(historyHandle, "history-volume-fixture"),
			"spec": document{"encrypted": true, "accessMode": "rwo", "migratable": false}},
		"pvc/" + managementNS + "/loomspan-data": {"metadata": meta("loomspan-data", "claim-fixture"),
			"status": binding, "spec": document{"volumeName": "pvc-fixture", "storageClassName": "loomspan-encrypted-rwx",
				"volumeMode": "Filesystem", "accessModes": []string{"ReadWriteMany"}}},
		"pv//pvc-fixture": {"metadata": meta("pvc-fixture", "pv-fixture"), "status": binding,
			"spec": document{"storageClassName": "loomspan-encrypted-rwx", "volumeMode": "Filesystem", "accessModes": []string{"ReadWriteMany"},
				"capacity": document{"storage": "10Gi"}, "persistentVolumeReclaimPolicy": "Retain",
				"claimRef": claimRef(managementNS, "loomspan-data", "claim-fixture"),
				"csi": document{"driver": "driver.longhorn.io", "fsType": "ext4", "volumeHandle": "pvc-fixture",
					"nodeStageSecretRef": ref, "nodePublishSecretRef": ref, "nodeExpandSecretRef": ref}}},
		"volumes.longhorn.io/" + longhornNS + "/pvc-fixture": {"metadata": meta("pvc-fixture", "volume-fixture"),
			"spec": document{"encrypted": true, "accessMode": "rwx", "migratable": false}, "status": document{"shareEndpoint": "nfs://10.43.3.1/pvc-fixture"}},
		"service/" + longhornNS + "/pvc-fixture": {"metadata": meta("pvc-fixture", "share-fixture"),
			"spec": document{"type": "ClusterIP", "clusterIP": "10.43.3.1", "ports": []document{{"port": 2049, "protocol": "TCP"}}}},
		"pv//loomspan-engine-traces": {"metadata": meta("loomspan-engine-traces", "trace-pv-fixture"), "status": binding,
			// The typed Kubernetes API omits an empty PV storageClassName. The PVC below retains its explicit empty field.
			"spec": document{"persistentVolumeReclaimPolicy": "Retain", "volumeMode": "Filesystem", "accessModes": []string{"ReadWriteMany"},
				"capacity": document{"storage": "10Gi"}, "claimRef": claimRef(engineNS, "loomspan-engine-traces", "trace-claim-fixture"),
				"nfs":          document{"server": "10.43.3.1", "path": "/pvc-fixture/engine-traces"},
				"mountOptions": []string{"nfsvers=4.1", "hard", "noresvport", "proto=tcp"}}},
		"pvc/" + engineNS + "/loomspan-engine-traces": {"metadata": meta("loomspan-engine-traces", "trace-claim-fixture"), "status": binding,
			"spec": document{"volumeName": "loomspan-engine-traces", "storageClassName": "", "volumeMode": "Filesystem", "accessModes": []string{"ReadWriteMany"}}},
		"configmap/" + managementNS + "/loomspan-storage-state": {"immutable": true, "data": document{
			"secretUID": "secret-fixture", "storageClassUID": "class-fixture", "claimUID": "claim-fixture", "pvName": "pvc-fixture",
			"pvUID": "pv-fixture", "volumeHandle": "pvc-fixture", "volumeUID": "volume-fixture", "capacity": "10Gi",
			"shareHost": "10.43.3.1", "sharePath": "/pvc-fixture/engine-traces", "shareServiceUID": "share-fixture",
			"traceClaimUID": "trace-claim-fixture", "tracePVUID": "trace-pv-fixture",
			"historyStorageClassUID": "history-class-fixture",
			"historyClaimUID":        "history-claim-fixture", "historyPvName": historyHandle, "historyPvUID": "history-pv-fixture",
			"historyVolumeHandle": historyHandle, "historyVolumeUID": "history-volume-fixture", "historyCapacity": "10Gi",
		}},
	}
	return fixture{Objects: objects, Devices: devices}
}
