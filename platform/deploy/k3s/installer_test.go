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
	"os/exec"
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

func TestInstallerRetention(t *testing.T) {
	test := setupInstaller(t)
	test.run(t, "Prepare", "")
	if test.fixture(t).Objects["cronjob/"+managementNS+"/loomspan-retention"] != nil {
		t.Fatal("Prepare installed retention")
	}
	test.run(t, "Initialize", "")
	if test.fixture(t).Objects["cronjob/"+managementNS+"/loomspan-retention"] == nil {
		t.Fatal("Initialize did not install the retention CronJob")
	}
	assertRetentionInstallation(t, test, 0)
	offset := len(readEvents(t, test.dir))
	test.run(t, "Reconcile", "")
	assertRetentionInstallation(t, test, offset)
	t.Run("existing retention prevents fresh installation", func(t *testing.T) {
		fresh := setupInstaller(t)
		const key = "cronjob/" + managementNS + "/loomspan-retention"
		existing := fresh.fixture(t)
		existing.Objects[key] = test.fixture(t).Objects[key]
		fresh.write(t, existing)
		fresh.run(t, "Initialize", "Found cronjob/loomspan-retention")
		if fresh.fixture(t).Objects["deployment/"+managementNS+"/loomspan-cloud"] != nil {
			t.Fatal("existing retention allowed fresh storage provisioning")
		}
	})
}

func assertRetentionInstallation(t *testing.T, test installerFixture, offset int) {
	t.Helper()
	installed := test.fixture(t)
	cron := installed.Objects["cronjob/"+managementNS+"/loomspan-retention"]
	if cron == nil {
		t.Fatal("missing installed retention CronJob")
	}
	spec := child(cron, "spec")
	job := child(child(spec, "jobTemplate"), "spec")
	pod := child(child(job, "template"), "spec")
	container := pod["containers"].([]any)[0].(map[string]any)
	security := child(pod, "securityContext")
	containerSecurity := child(container, "securityContext")
	if cron["apiVersion"] != "batch/v1" || child(cron, "metadata")["namespace"] != managementNS ||
		spec["schedule"] != "*/5 * * * *" || spec["timeZone"] != "Etc/UTC" ||
		spec["concurrencyPolicy"] != "Forbid" || spec["startingDeadlineSeconds"] != float64(10) ||
		job["parallelism"] != float64(1) || job["completions"] != float64(1) || job["backoffLimit"] != float64(0) ||
		pod["restartPolicy"] != "Never" || pod["automountServiceAccountToken"] != false ||
		security["runAsUser"] != float64(10001) || security["runAsGroup"] != float64(10001) || security["runAsNonRoot"] != true ||
		child(security, "seccompProfile")["type"] != "RuntimeDefault" ||
		containerSecurity["allowPrivilegeEscalation"] != false || containerSecurity["readOnlyRootFilesystem"] != true ||
		!equalStrings(child(containerSecurity, "capabilities")["drop"], "ALL") ||
		container["image"] != "example.invalid/loomspan:fixture" || !equalStrings(container["args"], "--run-retention-pass") {
		t.Fatal("unexpected retention schedule, pod security or image")
	}
	mounts := container["volumeMounts"].([]any)
	volumes := pod["volumes"].([]any)
	if len(mounts) != 2 || len(volumes) != 2 {
		t.Fatal("retention should have exactly the trace and TLS mounts")
	}
	data, tlsMount := mounts[0].(map[string]any), mounts[1].(map[string]any)
	if data["name"] != "data" || data["subPath"] != "engine-traces" || data["readOnly"] == true ||
		data["mountPath"] != "/var/lib/loomspan/engine-traces" ||
		child(volumes[0].(map[string]any), "persistentVolumeClaim")["claimName"] != "loomspan-data" ||
		tlsMount["name"] != "retention-tls" || tlsMount["readOnly"] != true ||
		tlsMount["mountPath"] != "/etc/loomspan/retention-worker-tls" ||
		child(volumes[1].(map[string]any), "secret")["secretName"] != "loomspan-retention-worker-tls" {
		t.Fatal("retention mount scope or identity changed")
	}
	service := child(installed.Objects["service/"+managementNS+"/loomspan-retention-api"], "spec")
	ports := service["ports"].([]any)
	if len(ports) != 1 || service["type"] != "ClusterIP" ||
		child(service, "selector")["app.kubernetes.io/name"] != "loomspan-cloud" ||
		ports[0].(map[string]any)["port"] != float64(8081) || ports[0].(map[string]any)["targetPort"] != "retention-tls" {
		t.Fatal("unexpected private Service")
	}
	for _, name := range []string{"loomspan-retention-server-tls", "loomspan-retention-worker-tls"} {
		cert := child(installed.Objects["certificate/"+managementNS+"/"+name], "spec")
		if cert["secretName"] != name || child(cert, "issuerRef")["name"] != "fixture-issuer" ||
			child(cert, "issuerRef")["kind"] != "ClusterIssuer" || child(cert, "privateKey")["rotationPolicy"] != "Always" {
			t.Fatal("retention identity does not use the selected installation issuer")
		}
		if name == "loomspan-retention-server-tls" {
			if !equalStrings(cert["dnsNames"], "loomspan-retention-api.loomspan-management.svc") ||
				!equalStrings(cert["usages"], "digital signature", "server auth") || cert["uris"] != nil {
				t.Fatal("retention server identity changed")
			}
		} else if !equalStrings(cert["uris"], "spiffe://loomspan-cloud/management/retention") ||
			!equalStrings(cert["usages"], "digital signature", "client auth") || cert["dnsNames"] != nil {
			t.Fatal("retention worker identity changed")
		}
	}
	certs, backend, applied, dryRun := -1, -1, -1, -1
	for i, event := range readEvents(t, test.dir)[offset:] {
		for _, obj := range event.Documents {
			name := child(obj, "metadata")["name"]
			switch obj["kind"] {
			case "CronJob":
				if name != "loomspan-retention" || event.Args[2] != "apply" {
					t.Fatal("unexpected retention Job reconciliation")
				}
				if slices.Contains(event.Args, "--dry-run=server") {
					dryRun = i
				} else {
					if applied >= 0 {
						t.Fatal("retention CronJob applied twice")
					}
					applied = i
				}
			case "Certificate":
				if name == "loomspan-retention-server-tls" && !slices.Contains(event.Args, "--dry-run=server") {
					certs = i
				}
			case "Deployment":
				if name == "loomspan-cloud" {
					backend = i
				}
			case "Job":
				if name == "loomspan-retention" {
					t.Fatal("installer manually ran retention")
				}
			}
		}
	}
	if !(0 <= dryRun && dryRun < certs && certs < backend && backend < applied) {
		t.Fatalf("retention validation and apply order: dry run=%d certificates=%d backend=%d CronJob=%d", dryRun, certs, backend, applied)
	}
}

func TestInstallerContract(t *testing.T) {
	test := setupInstaller(t)
	test.run(t, "Prepare", "")
	test.run(t, "Initialize", "")
	events := readEvents(t, test.dir)
	namespaces, secret, storage, state, backend, policy, engine := -1, -1, -1, -1, -1, -1, -1
	certificates := map[string]bool{}
	for i, event := range events {
		for _, obj := range event.Documents {
			meta := child(obj, "metadata")
			name := meta["name"]
			switch name {
			case managementNS:
				if obj["kind"] == "Namespace" && namespaces < 0 {
					namespaces = i
				}
			case "loomspan-volume-passphrase":
				if obj["kind"] == "Secret" {
					secret = i
					if obj["immutable"] != true || child(obj, "stringData")["CRYPTO_KEY_PROVIDER"] != "secret" ||
						child(obj, "stringData")["CRYPTO_KEY_VALUE"] != true || event.Args[2] != "create" {
						t.Fatal("passphrase was not passed as an immutable create through stdin")
					}
				}
			case "loomspan-data":
				storage = i
			case "loomspan-storage-state":
				state = i
			case "loomspan-engine-api-ingress":
				policy = i
				rule := child(obj, "spec")["ingress"].([]any)[0].(map[string]any)
				peers := rule["from"].([]any)
				peer := peers[0].(map[string]any)
				if len(peers) != 1 ||
					child(child(peer, "namespaceSelector"), "matchLabels")["kubernetes.io/metadata.name"] != managementNS ||
					child(child(peer, "podSelector"), "matchLabels")["app.kubernetes.io/name"] != "loomspan-cloud" ||
					rule["ports"].([]any)[0].(map[string]any)["port"] != float64(8443) {
					t.Fatal("engine ingress lacks the required combined peer or API port")
				}
			case "execution-engine":
				engine = i
				spec := child(obj, "spec")
				pod := child(child(spec, "template"), "spec")
				container := pod["containers"].([]any)[0].(map[string]any)
				if spec["replicas"] != float64(1) || child(spec, "strategy")["type"] != "Recreate" ||
					pod["automountServiceAccountToken"] != false || pod["terminationGracePeriodSeconds"] != float64(75) ||
					child(container, "securityContext")["readOnlyRootFilesystem"] != true ||
					!equalStrings(child(child(container, "readinessProbe"), "exec")["command"], "/app/snapshot-readiness.sh") {
					t.Fatal("engine workload lacks restricted security, rollout or snapshot readiness")
				}
				for _, volume := range pod["volumes"].([]any) {
					if claim := child(volume.(map[string]any), "persistentVolumeClaim"); claim != nil && claim["claimName"] != "loomspan-engine-traces" {
						t.Fatal("engine uses a non-trace claim")
					}
				}
			case "loomspan-management-client-tls", "loomspan-engine-server-tls", "loomspan-engine-readiness-tls":
				spec := child(obj, "spec")
				if spec["secretName"] != name || child(spec, "issuerRef")["name"] != "fixture-issuer" ||
					child(spec, "issuerRef")["kind"] != "ClusterIssuer" || child(spec, "privateKey")["rotationPolicy"] != "Always" {
					t.Fatal("incorrect installation Certificate contract")
				}
				switch name {
				case "loomspan-management-client-tls":
					if !equalStrings(spec["uris"], "spiffe://loomspan-cloud/management/backend") || !equalStrings(spec["usages"], "digital signature", "client auth") {
						t.Fatal("incorrect management leaf")
					}
				case "loomspan-engine-server-tls":
					if !equalStrings(spec["dnsNames"], "execution-engine.loomspan-engine.svc") || !equalStrings(spec["usages"], "digital signature", "server auth") || spec["ipAddresses"] != nil {
						t.Fatal("incorrect engine server leaf")
					}
				case "loomspan-engine-readiness-tls":
					if !equalStrings(spec["uris"], "spiffe://loomspan-cloud/engine/readiness") || !equalStrings(spec["usages"], "digital signature", "client auth") {
						t.Fatal("incorrect engine readiness leaf")
					}
				}
				certificates[name.(string)] = true
			case "loomspan-cloud":
				if obj["kind"] == "Deployment" {
					backend = i
					assertBackendManifest(t, obj)
				}
				if obj["kind"] == "Service" && child(obj, "spec")["type"] != "ClusterIP" {
					t.Fatal("Cloud Service must stay inside the cluster")
				}
				if obj["kind"] == "IngressRoute" {
					assertIngressManifest(t, obj)
				}
			case "loomspan-engine-discovery":
				if obj["kind"] == "Role" {
					rule := obj["rules"].([]any)[0].(map[string]any)
					if meta["namespace"] != engineNS || !equalStrings(rule["verbs"], "list", "watch") ||
						!equalStrings(rule["resources"], "pods") || !equalStrings(rule["apiGroups"], "") {
						t.Fatal("engine discovery rule is too broad or mis-scoped")
					}
				}
				if obj["kind"] == "RoleBinding" {
					subject := obj["subjects"].([]any)[0].(map[string]any)
					if meta["namespace"] != engineNS || subject["namespace"] != managementNS || subject["name"] != "loomspan-cloud" {
						t.Fatal("engine discovery subject did not link the management ServiceAccount")
					}
				}
			}
		}
	}
	if namespaces < 0 || !(namespaces < secret && secret < storage && storage < state && state < policy && policy < engine && engine < backend) || len(certificates) != 3 {
		t.Fatalf("unexpected provisioning order: namespaces=%d Secret=%d storage=%d state=%d backend=%d", namespaces, secret, storage, state, backend)
	}
	before := test.fixture(t)
	assertHistoryBootstrap(t, before, "--initialize-history", historyHandle)
	test.run(t, "Reconcile", "")
	after := test.fixture(t)
	for key, previous := range before.Objects {
		if strings.HasPrefix(key, "pvc/") || strings.HasPrefix(key, "pv/") || key == "secret/"+managementNS+"/loomspan-volume-passphrase" || key == "configmap/"+managementNS+"/loomspan-storage-state" {
			want, _ := json.Marshal(previous)
			got, _ := json.Marshal(after.Objects[key])
			if string(got) != string(want) {
				t.Fatalf("reconcile changed %q", key)
			}
		}
	}
	for _, event := range readEvents(t, test.dir)[len(events):] {
		if event.Args[2] == "create" || event.Args[2] == "delete" {
			if !strings.Contains(strings.Join(event.Args, " "), "loomspan-timeout-inspector-") &&
				(len(event.Documents) != 1 || !strings.HasPrefix(child(event.Documents[0], "metadata")["name"].(string), "loomspan-timeout-inspector-")) {
				t.Fatal("routine reconcile altered protected storage")
			}
		}
	}
}

func TestInstallerApplicationVariableKey(t *testing.T) {
	keyRef := "secret/" + managementNS + "/" + variableSecret
	jobRef := "job/" + managementNS + "/loomspan-storage-bootstrap"
	backendRef := "deployment/" + managementNS + "/loomspan-cloud"
	encoding := func(f fixture) string {
		key, _ := child(f.Objects[keyRef], "data")["key"].(string)
		return key
	}
	initialize := setupInstaller(t)
	initialize.run(t, "Initialize", "")
	installed := initialize.fixture(t)
	decoded, err := base64.StdEncoding.Strict().DecodeString(installed.RecoveryKey)
	if err != nil || len(decoded) != 32 || encoding(installed) != base64.StdEncoding.EncodeToString([]byte(installed.RecoveryKey)) {
		t.Fatal("bootstrap did not preserve the original canonical key")
	}
	job := child(child(child(installed.Objects[jobRef], "spec"), "template"), "spec")
	bootstrap := job["containers"].([]any)[0].(map[string]any)
	command := bootstrap["command"].([]any)[2].(string)
	if claim := child(job["volumes"].([]any)[0].(map[string]any), "persistentVolumeClaim"); claim["claimName"] != "loomspan-data" {
		t.Fatal("bootstrap must provision application directories on the shared volume")
	}
	if !strings.Contains(command, "for name in packs engine-traces manual-uploads; do") || strings.Contains(command, "catalogs") {
		t.Fatal("bootstrap provisions unexpected application directories")
	}
	for _, marker := range []string{"test ! -L", "chmod 0700", "install -m 0400 -o 0 -g 0", "ln -T", "cmp -s", "0:0:400:44"} {
		if !strings.Contains(command, marker) {
			t.Fatalf("bootstrap is missing protection %s", marker)
		}
	}
	if strings.Contains(command, installed.RecoveryKey) {
		t.Fatal("bootstrap embeds the key in its command")
	}
	for _, target := range []string{"deployment/" + managementNS + "/loomspan-storage-keepalive", "deployment/" + engineNS + "/execution-engine"} {
		encoded, err := json.Marshal(installed.Objects[target])
		if err != nil || strings.Contains(string(encoded), "operator-recovery") || strings.Contains(string(encoded), variableSecret) {
			t.Fatal("an unrelated workload can access variable key material")
		}
	}
	initialEvents := readEvents(t, initialize.dir)
	initialize.run(t, "Reconcile", "")
	reconciled := initialize.fixture(t)
	if encoding(reconciled) != encoding(installed) || reconciled.RecoveryKey != installed.RecoveryKey {
		t.Fatal("closed-stdin reconcile changed variable key material")
	}
	for _, event := range readEvents(t, initialize.dir)[len(initialEvents):] {
		if slices.Contains([]string{"create", "exec"}, event.Args[2]) {
			if len(event.Documents) != 1 || !strings.HasPrefix(child(event.Documents[0], "metadata")["name"].(string), "loomspan-timeout-inspector-") {
				t.Fatal("reconcile recreated credentials or ran recovery")
			}
		}
	}
	delete(reconciled.Objects, keyRef)
	initialize.write(t, reconciled)
	before := len(readEvents(t, initialize.dir))
	initialize.run(t, "Reconcile", "Restore the original variable key")
	for _, event := range readEvents(t, initialize.dir)[before:] {
		if event.Args[2] == "apply" && !slices.Contains(event.Args, "--dry-run=server") {
			t.Fatal("missing key allowed workload changes")
		}
	}

	for _, tc := range []struct{ name, key, wantError string }{
		{"original", installed.RecoveryKey, ""},
		{"missing", "", "protected variable key"},
		{"invalid", strings.Repeat("z", 44), "protected variable encryption recovery copy is invalid"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			recovery := setupInstaller(t)
			restored := recovery.fixture(t)
			restored.RecoveryKey = tc.key
			volume := restored.Devices["volumes.longhorn.io/"+longhornNS+"/pvc-fixture"]
			restored.Objects["volumes.longhorn.io/"+longhornNS+"/pvc-fixture"] = document{
				"spec":   document{"encrypted": true, "accessMode": "rwx", "size": "10737418240"},
				"status": document{"state": "detached"},
			}
			if volume == nil {
				t.Fatal("restored share fixture missing")
			}
			claim := restored.Devices["pvc/"+managementNS+"/loomspan-data"]
			child(claim, "spec")["volumeName"] = "loomspan-recovered-data"
			pv := restored.Devices["pv//pvc-fixture"]
			child(pv, "metadata")["name"] = "loomspan-recovered-data"
			restored.Devices["pv//loomspan-recovered-data"] = pv
			recovery.write(t, restored)
			recovery.run(t, "Recover", tc.wantError)
			after := recovery.fixture(t)
			for key := range after.Objects {
				if strings.HasPrefix(key, "pod/"+managementNS+"/loomspan-variable-key-recovery-") {
					t.Fatal("temporary recovery Pod was left behind")
				}
			}
			keyCreate, backendApply, read := -1, -1, -1
			for i, event := range readEvents(t, recovery.dir) {
				if event.Args[2] == "exec" {
					read = i
					if !strings.Contains(event.Args[len(event.Args)-1], "0:0:400:44") {
						t.Fatal("recovery key read did not verify ownership, mode and bounded size")
					}
				}
				for _, obj := range event.Documents {
					name := child(obj, "metadata")["name"]
					switch obj["kind"] {
					case "Pod":
						if !strings.HasPrefix(name.(string), "loomspan-variable-key-recovery-") {
							continue
						}
						spec := child(obj, "spec")
						container := spec["containers"].([]any)[0].(map[string]any)
						mount := container["volumeMounts"].([]any)[0].(map[string]any)
						if spec["automountServiceAccountToken"] != false || spec["activeDeadlineSeconds"] != float64(120) ||
							mount["subPath"] != "operator-recovery" || mount["readOnly"] != true ||
							child(container, "securityContext")["readOnlyRootFilesystem"] != true {
							t.Fatal("recovery Pod capacity or mount scope did not match the protected contract")
						}
					case "Secret":
						if name == variableSecret {
							keyCreate = i
							if obj["immutable"] != true || child(obj, "stringData")["key"] != true || event.Args[2] != "create" {
								t.Fatal("key Secret was not created through immutable stdin input")
							}
						}
					case "Deployment":
						if name == "loomspan-cloud" {
							backendApply = i
						}
					}
				}
			}
			if tc.wantError != "" {
				if after.Objects[keyRef] != nil || after.Objects[backendRef] != nil || keyCreate != -1 || backendApply != -1 {
					t.Fatal("invalid recovery applied a key Secret or backend")
				}
				return
			}
			if read < 0 || !(read < keyCreate && keyCreate < backendApply) || encoding(after) != encoding(installed) ||
				after.RecoveryKey != installed.RecoveryKey {
				t.Fatal("replacement cluster did not provision the original key before deploying Go")
			}
		})
	}
}

func TestInstallerRejectsStorageDrift(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*fixture)
		want string
	}{
		{"absent Secret", func(f *fixture) { delete(f.Objects, "secret/"+managementNS+"/loomspan-volume-passphrase") }, "Missing secret/loomspan-volume-passphrase"},
		{"new Secret identity", func(f *fixture) {
			child(f.Objects["secret/"+managementNS+"/loomspan-volume-passphrase"], "metadata")["uid"] = "replacement"
		}, "secretUID"},
		{"new PVC identity", func(f *fixture) {
			child(f.Objects["pvc/"+managementNS+"/loomspan-data"], "metadata")["uid"] = "replacement"
		}, "incompatible"},
		{"new PV identity", func(f *fixture) { child(f.Objects["pv//pvc-fixture"], "metadata")["uid"] = "replacement" }, "pvUID"},
		{"missing history claim", func(f *fixture) { delete(f.Objects, "pvc/"+managementNS+"/"+historyClaim) }, "Missing pvc/loomspan-history"},
		{"changed history PV", func(f *fixture) { child(f.Objects["pv//"+historyHandle], "metadata")["uid"] = "replacement" }, "historyPvUID"},
		{"wrong history claim mode", func(f *fixture) {
			child(f.Objects["pvc/"+managementNS+"/"+historyClaim], "spec")["accessModes"] = []string{"ReadWriteMany"}
		}, "PVC/loomspan-history is incompatible"},
		{"unencrypted history", func(f *fixture) {
			child(f.Objects["volumes.longhorn.io/"+longhornNS+"/"+historyHandle], "spec")["encrypted"] = false
		}, "Longhorn Volume/history-fixture is incompatible"},
		{"unavailable Longhorn kind", func(f *fixture) { f.Forbid = "crd//volumes.longhorn.io" }, "Forbidden"},
		{"unavailable storage", func(f *fixture) { f.Forbid = "secret/" + managementNS + "/loomspan-volume-passphrase" }, "Forbidden"},
		{"unavailable state", func(f *fixture) { delete(f.Objects, "configmap/"+managementNS+"/loomspan-storage-state") }, "Missing configmap/loomspan-storage-state"},
		{"non-retained volume", func(f *fixture) {
			child(f.Objects["pv//pvc-fixture"], "spec")["persistentVolumeReclaimPolicy"] = "Delete"
		}, "PV/pvc-fixture is incompatible"},
		{"root NFS projection", func(f *fixture) {
			child(child(f.Objects["pv//loomspan-engine-traces"], "spec"), "nfs")["path"] = "/pvc-fixture"
		}, "PV/loomspan-engine-traces is incompatible"},
		{"named trace storage class", func(f *fixture) {
			child(f.Objects["pv//loomspan-engine-traces"], "spec")["storageClassName"] = "unintended"
		}, "PV/loomspan-engine-traces is incompatible"},
		{"share endpoint drift", func(f *fixture) {
			child(f.Objects["volumes.longhorn.io/"+longhornNS+"/pvc-fixture"], "status")["shareEndpoint"] = "nfs://10.43.3.2/pvc-fixture"
		}, "Longhorn Service/pvc-fixture is incompatible"},
		{"interrupted initialization", func(f *fixture) { delete(f.Objects, "configmap/"+managementNS+"/loomspan-storage-state") }, "Found secret/loomspan-volume-passphrase"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			test := setupInstaller(t)
			f := test.fixture(t)
			for key, obj := range f.Devices {
				f.Objects[key] = obj
			}
			f.seedVariableKey()
			tc.edit(&f)
			test.write(t, f)
			mode := "Reconcile"
			if tc.name == "interrupted initialization" {
				mode = "Initialize"
			}
			test.run(t, mode, tc.want)
			for _, event := range readEvents(t, test.dir) {
				action := event.Args[2]
				dryRun := slices.Contains(event.Args, "--dry-run=server")
				if action != "get" && !dryRun &&
					!(mode == "Initialize" && action == "apply" && len(event.Documents) == 2 && event.Documents[0]["kind"] == "Namespace") {
					t.Fatalf("command changed resources after storage drift: %v", event.Args)
				}
			}
		})
	}
}

func assertHistoryBootstrap(t *testing.T, installed fixture, operation, handle string) {
	t.Helper()
	assertHistoryMount(t, installed, operation)
	state := child(installed.Objects["configmap/"+managementNS+"/loomspan-storage-state"], "data")
	if state["historyVolumeHandle"] != handle || state["historyVolumeUID"] == "" ||
		state["historyClaimUID"] == "" || state["historyPvUID"] == "" || state["historyStorageClassUID"] == "" ||
		state["volumeHandle"] == handle {
		t.Fatal("storage state must track distinct history and data bindings")
	}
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

func TestInstallerHistoryRecovery(t *testing.T) {
	for _, scenario := range []struct {
		name, choice, failure, want string
	}{
		{name: "explicit empty", choice: "empty"},
		{name: "verified backup", choice: "restored"},
		{name: "missing choice", choice: "none", want: "exactly one"},
		{name: "conflicting choices", choice: "both", want: "exactly one"},
		{name: "failed check", choice: "restored", failure: "history-bootstrap", want: "--check-history did not finish"},
		{name: "attached volume", choice: "restored", failure: "attached", want: "detached"},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			t.Parallel()
			test := setupInstaller(t)
			fixture := test.fixture(t)
			fixture.RecoveryKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
			rwx := "volumes.longhorn.io/" + longhornNS + "/pvc-fixture"
			fixture.Objects[rwx] = document{
				"spec":   document{"encrypted": true, "accessMode": "rwx", "size": "10737418240"},
				"status": document{"state": "detached"},
			}
			data := fixture.Devices["pvc/"+managementNS+"/loomspan-data"]
			child(data, "spec")["volumeName"] = "loomspan-recovered-data"
			fixture.Devices["pv//loomspan-recovered-data"] = fixture.Devices["pv//pvc-fixture"]
			child(fixture.Devices["pv//loomspan-recovered-data"], "metadata")["name"] = "loomspan-recovered-data"
			if scenario.choice == "restored" {
				history := fixture.Devices["pvc/"+managementNS+"/"+historyClaim]
				child(history, "spec")["volumeName"] = "loomspan-recovered-history"
				fixture.Devices["pv//loomspan-recovered-history"] = fixture.Devices["pv//"+historyHandle]
				child(fixture.Devices["pv//loomspan-recovered-history"], "metadata")["name"] = "loomspan-recovered-history"
				state := "detached"
				if scenario.failure == "attached" {
					state = "attached"
				}
				fixture.Objects["volumes.longhorn.io/"+longhornNS+"/"+historyHandle] = document{
					"spec":   document{"encrypted": true, "accessMode": "rwo", "size": "10737418240"},
					"status": document{"state": state},
				}
			}
			if scenario.failure == "history-bootstrap" {
				fixture.Fail = scenario.failure
			}
			test.write(t, fixture)
			test.run(t, "Recover", scenario.want, scenario.choice)
			after := test.fixture(t)
			if scenario.want == "" {
				operation := "--initialize-history"
				if scenario.choice == "restored" {
					operation = "--check-history"
					if child(after.Objects["pvc/"+managementNS+"/"+historyClaim], "spec")["volumeName"] != "loomspan-recovered-history" {
						t.Fatal("recovery did not statically bind the restored history")
					}
				}
				assertHistoryBootstrap(t, after, operation, historyHandle)
				assertRetentionInstallation(t, test, 0)
				return
			}
			if after.Objects["cronjob/"+managementNS+"/loomspan-retention"] != nil {
				t.Fatal("invalid history recovery installed retention")
			}
			if after.Objects["deployment/"+managementNS+"/loomspan-cloud"] != nil {
				t.Fatal("invalid history recovery rolled out the backend")
			}
			if scenario.choice == "none" || scenario.choice == "both" {
				if _, err := os.Stat(filepath.Join(test.dir, "events.jsonl")); !os.IsNotExist(err) {
					t.Fatal("invalid recovery options reached kubectl")
				}
				return
			}
			for _, event := range readEvents(t, test.dir) {
				for _, obj := range event.Documents {
					if child(obj, "metadata")["name"] == "loomspan-history-bootstrap" &&
						strings.Contains(fmt.Sprint(obj), "--initialize-history") {
						t.Fatal("invalid recovery attempted to start empty")
					}
				}
			}
		})
	}
}

func TestInstallerMaintainsSharedConsoleCredential(t *testing.T) {
	secret := func(namespace string) string { return "secret/" + namespace + "/" + consoleSecret }
	managementKey, engineKey := secret(managementNS), secret(engineNS)
	key := func(f fixture, name string) any { return child(f.Objects[name], "data")["api-key"] }
	test := setupInstaller(t)

	// Simulate the first engine-enabled reconciliation of already protected
	// storage whose Go workload does not have a Console credential reference.
	legacy := test.fixture(t)
	for name, obj := range legacy.Devices {
		legacy.Objects[name] = obj
	}
	legacy.seedVariableKey()
	legacy.Objects["deployment/"+managementNS+"/loomspan-cloud"] = document{"spec": document{
		"template": document{"spec": document{"volumes": []document{{"name": "engine-tls"}}}},
	}}
	legacy.Fail = engineKey
	test.write(t, legacy)
	test.run(t, "Reconcile", "Conflict")
	partial := test.fixture(t)
	original := key(partial, managementKey)
	if original == nil || key(partial, engineKey) != nil {
		t.Fatal("fixture did not reach partial Console key creation")
	}
	partial.Fail = ""
	test.write(t, partial)
	test.run(t, "Reconcile", "")
	f := test.fixture(t)
	if key(f, managementKey) != original || key(f, engineKey) != original {
		t.Fatal("partial creation retry did not keep the original key")
	}
	delete(f.Objects, "deployment/"+engineNS+"/execution-engine")
	test.write(t, f)
	test.run(t, "Reconcile", "")
	f = test.fixture(t)
	if key(f, managementKey) != original || key(f, engineKey) != original {
		t.Fatal("workload-only replacement changed the installation key")
	}

	other := setupInstaller(t)
	other.run(t, "Initialize", "")
	otherKey := key(other.fixture(t), managementKey)
	if otherKey == nil || otherKey == original {
		t.Fatal("a fresh environment reused the installation key")
	}
	child(f.Objects[engineKey], "data")["api-key"] = otherKey
	test.write(t, f)
	test.run(t, "Reconcile", "keys disagree")
	delete(f.Objects, engineKey)
	delete(f.Objects, managementKey)
	test.write(t, f)
	test.run(t, "Reconcile", "missing after becoming workload inputs")
	delete(f.Objects, "deployment/"+engineNS+"/execution-engine")
	delete(f.Objects, "deployment/"+managementNS+"/loomspan-cloud")
	test.write(t, f)
	test.run(t, "Reconcile", "missing after becoming workload inputs")
}

func TestInstallerMissionTimeoutRollout(t *testing.T) {
	test := setupInstaller(t)
	test.run(t, "Initialize", "")
	const cloudKey = "deployment/" + managementNS + "/loomspan-cloud"
	const engineKey = "deployment/" + engineNS + "/execution-engine"
	events := func(start int) []kubeEvent { return readEvents(t, test.dir)[start:] }
	for _, tc := range []struct {
		name, policyJSON, nanos, public, previous, failAt, expectedError string
		scales                                                           []string
	}{
		{"invalid policy", "", "", "", "", "", "startup.mission-timeout-maximum", nil},
		{"ingress dry-run rejected", `{"default":"60s","maximum":"140s","engine":"155s","public":"170s","publicNanoseconds":"170000000000"}`,
			"", "", "", "ingress-dry-run", "Conflict", nil},
		{"increase", `{"default":"75s","maximum":"140s","engine":"155s","public":"170s","publicNanoseconds":"170000000000"}`,
			"170000000000", "170s", "150000000000", "", "", []string{"execution-engine", "loomspan-cloud"}},
		{"interrupted after stopping engine", `{"default":"15s","maximum":"25s","engine":"40s","public":"55s","publicNanoseconds":"55000000000"}`,
			"", "", "", "scale/loomspan-cloud", "Conflict", []string{"execution-engine", "loomspan-cloud"}},
		{"lower and resume", `{"default":"15s","maximum":"25s","engine":"40s","public":"55s","publicNanoseconds":"55000000000"}`,
			"55000000000", "55s", "170000000000", "", "", []string{"loomspan-cloud"}},
		{"default only", `{"default":"20s","maximum":"25s","engine":"40s","public":"55s","publicNanoseconds":"55000000000"}`,
			"55000000000", "55s", "", "", "", []string{"execution-engine", "loomspan-cloud"}},
		{"unchanged", `{"default":"20s","maximum":"25s","engine":"40s","public":"55s","publicNanoseconds":"55000000000"}`,
			"55000000000", "55s", "", "", "", nil},
		{"invoke exceeds publication budget", `{"default":"20s","maximum":"200s","engine":"215s","public":"230s","publicNanoseconds":"230000000000"}`,
			"230000000000", "230s", "55000000000", "", "", []string{"execution-engine", "loomspan-cloud"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			before := test.fixture(t)
			before.PolicyJSON, before.Fail = tc.policyJSON, tc.failAt
			if tc.name == "invalid policy" {
				before.PolicyError = "startup.mission-timeout-maximum: expected a positive duration with an explicit unit"
			} else {
				before.PolicyError = ""
			}
			if tc.name == "increase" {
				before.Lingering = 1
			}
			test.write(t, before)
			begin := len(readEvents(t, test.dir))
			test.run(t, "Reconcile", tc.expectedError)
			after := test.fixture(t)
			var scales []string
			inspector, dryRun, lastStop, service, ingress, workloads := -1, -1, -1, -1, -1, -1
			enginePodReads := 0
			for i, event := range events(begin) {
				if event.Args[2] == "scale" {
					scales = append(scales, strings.TrimPrefix(event.Args[3], "deployment/"))
					lastStop = i
				}
				if event.Args[2] == "get" && event.Args[3] == "pods" && slices.Contains(event.Args, "app.kubernetes.io/name=execution-engine") {
					enginePodReads++
				}
				for _, obj := range event.Documents {
					meta := child(obj, "metadata")
					switch obj["kind"] {
					case "Pod":
						name := meta["name"].(string)
						if !strings.HasPrefix(name, "loomspan-timeout-inspector-") {
							t.Fatalf("unexpected Pod %s", name)
						}
						spec := child(obj, "spec")
						container := spec["containers"].([]any)[0].(map[string]any)
						mounts := container["volumeMounts"].([]any)
						mount := mounts[0].(map[string]any)
						if spec["automountServiceAccountToken"] != false || spec["activeDeadlineSeconds"] != float64(90) ||
							container["image"] != "example.invalid/loomspan:fixture" || !equalStrings(container["args"], "--print-invoke-budgets") ||
							len(mounts) != 1 || len(spec["volumes"].([]any)) != 1 || mount["mountPath"] != "/etc/loomspan/config" ||
							mount["subPath"] != "config" || mount["readOnly"] != true {
							t.Fatal("policy inspector exceeded the mounted config boundary")
						}
						if after.Objects["pod/"+managementNS+"/"+name] != nil {
							t.Fatal("policy inspector left behind")
						}
						inspector = i
					case "Service":
						if meta["name"] == "loomspan-invoke-"+tc.nanos {
							service = i
						}
					case "IngressRoute":
						if slices.Contains(event.Args, "--dry-run=server") {
							dryRun = i
						} else {
							ingress = i
							mcpBudget := "210s"
							if tc.name == "invoke exceeds publication budget" {
								mcpBudget = tc.public
							}
							for matcher, budget := range map[string]string{
								"Host(`cloud.fixture.invalid`) && Method(`POST`) && PathRegexp(`^/api/cloud/v1/applications/[^/]+/(publish|restart)$`)": "210s",
								"Host(`cloud.fixture.invalid`) && Method(`POST`) && PathRegexp(`^/api/cloud/v1/applications/[^/]+/invoke$`)":            tc.public,
								"Host(`cloud.fixture.invalid`) && Method(`POST`) && Path(`/mcp`)":                                                       mcpBudget,
							} {
								routes := child(obj, "spec")["routes"].([]any)
								index := slices.IndexFunc(routes, func(value any) bool { return value.(map[string]any)["match"] == matcher })
								if index < 0 {
									t.Fatalf("missing installed ingress route: %s", matcher)
								}
								budgets := child(routes[index].(map[string]any), "respondingTimeouts")
								if budgets["readTimeout"] != budget || budgets["writeTimeout"] != budget {
									t.Fatalf("unexpected installed budgets for %s: %v", matcher, budgets)
								}
							}
						}
					case "Deployment":
						if workloads < 0 && (meta["name"] == "loomspan-cloud" || meta["name"] == "execution-engine") {
							workloads = i
						}
					}
				}
			}
			if inspector < 0 || !slices.Equal(scales, tc.scales) || (tc.name == "increase" && enginePodReads < 2) {
				t.Fatalf("inspection=%d scales=%v engine pod reads=%d", inspector, scales, enginePodReads)
			}
			if tc.expectedError != "" {
				if service >= 0 || ingress >= 0 || workloads >= 0 {
					t.Fatal("failed run applied public service, ingress or product workloads")
				}
				return
			}
			if !(inspector < dryRun && dryRun < service && lastStop < service && service < ingress && ingress < workloads) ||
				(lastStop >= 0 && lastStop < dryRun) {
				t.Fatalf("unsafe rollout order: inspect=%d dryRun=%d lastStop=%d service=%d ingress=%d product=%d",
					inspector, dryRun, lastStop, service, ingress, workloads)
			}
			if tc.previous != "" && after.Objects["service/"+managementNS+"/loomspan-invoke-"+tc.previous] != nil {
				t.Fatal("retired Invoke Service persists after replacement route")
			}
			selector := child(child(after.Objects["service/"+managementNS+"/loomspan-invoke-"+tc.nanos], "spec"), "selector")
			labels := child(child(child(child(after.Objects[cloudKey], "spec"), "template"), "metadata"), "labels")
			if selector["loomspan.ai/invoke-budget-ns"] != tc.nanos || labels["loomspan.ai/invoke-budget-ns"] != tc.nanos ||
				child(after.Objects[cloudKey], "spec")["replicas"] != float64(1) || child(after.Objects[engineKey], "spec")["replicas"] != float64(1) {
				t.Fatal("installer did not start both workloads under the new policy")
			}
		})
	}
}

func TestInstallerEnforcesEnginePrerequisites(t *testing.T) {
	t.Run("issuer not ready", func(t *testing.T) {
		test := setupInstaller(t)
		f := test.fixture(t)
		delete(f.Objects["clusterissuer//fixture-issuer"], "status")
		test.write(t, f)
		test.run(t, "Prepare", "")
		test.run(t, "Initialize", "not Ready")
		events := readEvents(t, test.dir)
		for _, event := range events[1:] {
			if event.Args[2] != "get" {
				t.Fatal("unready issuer allowed installer mutations")
			}
		}
	})
	t.Run("additive policy", func(t *testing.T) {
		test := setupInstaller(t)
		f := test.fixture(t)
		f.Objects["networkpolicy/"+engineNS+"/foreign"] = document{"metadata": document{"name": "foreign"},
			"spec": document{"podSelector": document{}, "ingress": []document{{}}}}
		test.write(t, f)
		test.run(t, "Initialize", "additional policies")
	})
}

func assertBackendManifest(t *testing.T, obj document) {
	t.Helper()
	spec := child(obj, "spec")
	pod := child(child(spec, "template"), "spec")
	container := pod["containers"].([]any)[0].(map[string]any)
	if spec["replicas"] != float64(1) || child(spec, "strategy")["type"] != "Recreate" || pod["serviceAccountName"] != "loomspan-cloud" ||
		child(child(container, "readinessProbe"), "httpGet")["path"] != "/readyz" ||
		child(container, "securityContext")["readOnlyRootFilesystem"] != true {
		t.Fatal("backend rollout, identity or readiness differs from deployment contract")
	}
	const analysisPath = "/var/run/loomspan/saved-analysis"
	values := map[string]string{}
	for _, value := range container["env"].([]any) {
		variable := value.(map[string]any)
		name, _ := variable["name"].(string)
		values[name], _ = variable["value"].(string)
	}
	if values["LOOMSPAN_PUBLIC_ORIGIN"] != "https://cloud.fixture.invalid" {
		t.Fatal("installer did not derive Cloud's browser origin and MCP audience from its hostname")
	}
	if values["LOOMSPAN_RETENTION_LISTEN_ADDRESS"] != ":8081" {
		t.Fatal("backend is missing the dedicated retention listener")
	}
	if values["LOOMSPAN_SAVED_ANALYSIS_WORKSPACE"] != analysisPath+"/workspace" {
		t.Fatal("Cloud temporary workspace must use its writable ephemeral mount")
	}
	wantScopes := map[string]string{
		"/var/lib/loomspan/packs": "packs", "/var/lib/loomspan/engine-traces": "engine-traces",
		"/var/lib/loomspan/manual-uploads": "manual-uploads", "/var/lib/loomspan/application-history": "",
		"/etc/loomspan/config":   "config",
		"/etc/loomspan/postgres": "", "/etc/loomspan/engine-tls": "",
		"/etc/loomspan/console": "", "/etc/loomspan/variable-encryption": "",
		"/etc/loomspan/retention-server-tls": "",
		analysisPath:                         "",
	}
	for _, value := range container["volumeMounts"].([]any) {
		mount := value.(map[string]any)
		path := mount["mountPath"].(string)
		subPath, _ := mount["subPath"].(string)
		if want, ok := wantScopes[path]; !ok || want != subPath || (mount["readOnly"] == true) != strings.HasPrefix(path, "/etc/") {
			t.Fatalf("unexpected mount scope %s", path)
		}
		if path == "/var/lib/loomspan/application-history" && mount["name"] != "history" {
			t.Fatal("history does not use its dedicated volume")
		}
		if path == analysisPath && mount["name"] != "saved-analysis" {
			t.Fatal("derived analysis must use its dedicated ephemeral volume")
		}
		delete(wantScopes, path)
	}
	if len(wantScopes) != 0 {
		t.Fatal("missing backend mounts")
	}
	foundAnalysis := false
	for _, value := range pod["volumes"].([]any) {
		volume := value.(map[string]any)
		secret := child(volume, "secret")
		switch volume["name"] {
		case "history":
			if child(volume, "persistentVolumeClaim")["claimName"] != historyClaim {
				t.Fatal("backend has the wrong history claim")
			}
		case "saved-analysis":
			foundAnalysis = true
			if empty := child(volume, "emptyDir"); empty["medium"] != nil || empty["sizeLimit"] != "5Gi" {
				t.Fatal("derived analysis must use a bounded disk-backed ephemeral volume")
			}
		case "engine-tls":
			if secret["secretName"] != "loomspan-management-client-tls" || secret["optional"] != false || len(secret["items"].([]any)) != 3 {
				t.Fatal("required engine mTLS mount changed")
			}
		case "retention-tls":
			if secret["secretName"] != "loomspan-retention-server-tls" || secret["optional"] != false ||
				len(secret["items"].([]any)) != 3 {
				t.Fatal("retention server must have its own required TLS projection")
			}
			for _, value := range secret["items"].([]any) {
				item := value.(map[string]any)
				if item["key"] != item["path"] || !slices.Contains([]string{"tls.crt", "tls.key", "ca.crt"}, item["key"].(string)) {
					t.Fatal("unexpected engine TLS projection item")
				}
			}
		case "postgres":
			item := secret["items"].([]any)[0].(map[string]any)
			if secret["secretName"] != "fixture-postgres" || item["key"] != "password" || item["path"] != "password" {
				t.Fatal("PostgreSQL Secret must use a distinct, operator-selected source")
			}
		case "console-key":
			item := secret["items"].([]any)[0].(map[string]any)
			if secret["secretName"] != consoleSecret || item["key"] != "api-key" || item["path"] != "api-key" {
				t.Fatal("Cloud Console key must use the installation projection")
			}
		case "variable-key":
			item := secret["items"].([]any)[0].(map[string]any)
			if secret["secretName"] != variableSecret || item["key"] != "key" || item["path"] != "key" {
				t.Fatal("Cloud variable key must use its exclusive Secret projection")
			}
		}
	}
	if !foundAnalysis {
		t.Fatal("missing ephemeral derived analysis volume")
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
	dir, pwsh, installer, sample string
}

func setupInstaller(t *testing.T) installerFixture {
	t.Helper()
	pwsh, err := exec.LookPath("pwsh")
	if err != nil {
		t.Skip("PowerShell 7.4+ is required to execute the K3s installer")
	}
	test := setupKubectlFixture(t)
	test.pwsh = pwsh
	test.installer, err = filepath.Abs("install.ps1")
	if err != nil {
		t.Fatal(err)
	}
	test.sample, err = filepath.Abs("cloud.example.yaml")
	if err != nil {
		t.Fatal(err)
	}
	return test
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

func (test installerFixture) run(t *testing.T, mode, wantError string, historyRecovery ...string) {
	t.Helper()
	common := []string{
		"-Context", fakeContext, "-Mode", mode, "-Hostname", "CLOUD.fixture.invalid", "-Image", "example.invalid/loomspan:fixture",
		"-IngressTlsSecret", "fixture-ingress", "-PostgresSecret", "fixture-postgres",
		"-EngineImage", "example.invalid/engine:fixture", "-ClusterIssuer", "fixture-issuer",
	}
	script := test.installer
	if mode == "Initialize" || mode == "Recover" {
		script = filepath.Join(test.dir, "initialize.ps1")
		body := `param([string]$Installer, [string]$InitialConfig, [string]$Mode, [string]$HistoryRecovery)
$ErrorActionPreference = 'Stop'
function global:Read-Host {
    param([string]$Prompt, [switch]$AsSecureString)
    if (!$AsSecureString) { throw 'Installer failed to use the hidden input form.' }
    ConvertTo-SecureString 'synthetic fixture passphrase 🔐' -AsPlainText -Force
}
$inputFile = if ($Mode -eq 'Initialize') { @{ InitialConfig = $InitialConfig } } else { @{ RecoveredVolume = 'pvc-fixture' } }
if ($Mode -eq 'Recover') {
    if ($HistoryRecovery -in @('empty', 'both')) { $inputFile.StartEmptyHistory = $true }
    if ($HistoryRecovery -in @('restored', 'both')) { $inputFile.RecoveredHistoryVolume = 'history-fixture' }
}
& $Installer -Mode $Mode -Context explicit-fixture-context -Hostname cloud.fixture.invalid -Image example.invalid/loomspan:fixture -EngineImage example.invalid/engine:fixture -ClusterIssuer fixture-issuer -IngressTlsSecret fixture-ingress -PostgresSecret fixture-postgres @inputFile
`
		if err := os.WriteFile(script, []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
		recovery := "empty"
		if len(historyRecovery) > 0 {
			recovery = historyRecovery[0]
		}
		common = []string{test.installer, test.sample, mode, recovery}
	}
	cmd := exec.Command(test.pwsh, append([]string{"-NoLogo", "-NoProfile", "-File", script}, common...)...)
	cmd.Env = append(os.Environ(), "LOOMSPAN_KUBE_FIXTURE="+test.dir, "PATH="+test.dir+string(os.PathListSeparator)+os.Getenv("PATH"),
		"KUBECONFIG="+filepath.Join(test.dir, "never-read-kubeconfig"))
	result, err := cmd.CombinedOutput()
	if strings.Contains(string(result), "synthetic fixture passphrase") {
		t.Fatal("installer wrote the synthetic passphrase to its output")
	}
	for _, namespace := range []string{managementNS, engineNS} {
		if encoded, ok := child(test.fixture(t).Objects["secret/"+namespace+"/"+consoleSecret], "data")["api-key"].(string); ok {
			key, _ := base64.StdEncoding.DecodeString(encoded)
			if len(key) > 0 && (strings.Contains(string(result), string(key)) || strings.Contains(string(result), encoded)) {
				t.Fatal("installer wrote Console credentials to its output")
			}
		}
	}
	variable := test.fixture(t).RecoveryKey
	if variable != "" && (strings.Contains(string(result), variable) ||
		strings.Contains(string(result), base64.StdEncoding.EncodeToString([]byte(variable)))) {
		t.Fatal("installer wrote the variable key to its output")
	}
	if wantError == "" && err != nil {
		t.Fatalf("%s failed: %v\n%s", mode, err, result)
	}
	if wantError != "" && (err == nil || !strings.Contains(string(result), wantError)) {
		t.Fatalf("%s wanted %s, got %v\n%s", mode, wantError, err, result)
	}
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

func (f *fixture) seedVariableKey() {
	f.RecoveryKey = base64.StdEncoding.EncodeToString(make([]byte, 32))
	f.Objects["secret/"+managementNS+"/"+variableSecret] = document{
		"type": "Opaque", "immutable": true,
		"data": document{"key": base64.StdEncoding.EncodeToString([]byte(f.RecoveryKey))},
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
