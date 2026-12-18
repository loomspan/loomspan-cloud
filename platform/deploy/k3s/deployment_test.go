package k3s

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const backendDeploymentKey = "deployment/loomspan-management/loomspan-cloud"
const engineDeploymentKey = "deployment/loomspan-engine/execution-engine"
const ingressKey = "ingressroute/loomspan-management/loomspan-cloud"
const runtimeOrigin = "https://cloud.fixture.invalid"

var defaultFixtureImages = DeploymentImages{
	Backend: "registry.fixture.invalid/cloud@sha256:" + strings.Repeat("1", 64),
	Engine:  "registry.fixture.invalid/engine@sha256:" + strings.Repeat("2", 64),
}

func TestGoInstallerInitializeDeploymentGraph(t *testing.T) {
	test := setupInitialize(t)
	test.args = append(test.args, "--postgres-password-key", "custom-password", "--postgres-ca-key", "custom-ca")
	test.edit(t, func(f *fixture) {
		f.Objects["secret/"+managementNS+"/fixture-postgres"]["data"] = document{"custom-password": "Zml4dHVyZQ==", "custom-ca": "Y2E="}
		// The mounted default differs from the initial config's 60s default.
		f.PolicyJSON = `{"default":"45s","maximum":"120s","engine":"135s","public":"150s","publicNanoseconds":"150000000000"}`
	})
	test.initialize(t, "")
	f := test.fixture(t)
	for _, key := range []string{backendDeploymentKey, engineDeploymentKey, ingressKey, "cronjob/" + managementNS + "/loomspan-retention",
		"service/" + managementNS + "/loomspan-retention-api"} {
		if f.Objects[key] == nil {
			t.Fatalf("Initialize did not apply %s after bootstrap", key)
		}
	}
	assertIngressManifest(t, f.Objects[ingressKey])
	backend := kubeObject(f.Objects[backendDeploymentKey])
	engine := kubeObject(f.Objects[engineDeploymentKey])
	cloudPod := backend.object("spec", "template", "spec")
	cloud := namedContainer(cloudPod, "cloud")
	enginePod := engine.object("spec", "template", "spec")
	jvm := namedContainer(enginePod, "execution-engine")
	service := kubeObject(f.Objects["service/"+managementNS+"/loomspan-invoke-150000000000"])
	if !equalStrings(cloud.value("args"), "--expect-mission-timeout", "45s", "120s") ||
		cloud.string("readinessProbe", "httpGet", "path") != "/readyz" ||
		!equalStrings(jvm.value("readinessProbe", "exec", "command"), "/app/snapshot-readiness.sh") ||
		backend.string("spec", "template", "metadata", "labels", "loomspan.ai/invoke-budget-ns") != "150000000000" ||
		service.string("spec", "selector", "loomspan.ai/invoke-budget-ns") != "150000000000" {
		t.Fatal("expected mounted policy, matching Invoke selector, and both workload readiness probes")
	}
	postgres := namedMember(cloudPod.value("volumes"), "postgres").object("secret")
	if postgres.string("secretName") != "fixture-postgres" || !reflect.DeepEqual(postgres.value("items"), []any{
		document{"key": "custom-password", "path": "password"}, document{"key": "custom-ca", "path": "ca.crt"},
	}) {
		t.Fatal("expected both operator-selected PostgreSQL items")
	}
	for name, claim := range map[string]string{"data": sharedStorage.claim, "history": historyStorage.claim} {
		if namedMember(cloudPod.value("volumes"), name).string("persistentVolumeClaim", "claimName") != claim {
			t.Fatalf("backend does not mount its expected %s claim", name)
		}
	}
	if namedMember(cloudPod.value("volumes"), "variable-key").string("secret", "secretName") != variableKeyResource.name ||
		namedMember(cloudPod.value("volumes"), "console-key").string("secret", "secretName") != consoleSecret ||
		namedMember(enginePod.value("volumes"), "traces").string("persistentVolumeClaim", "claimName") != traceClaimResource.name ||
		namedMember(enginePod.value("volumes"), "data") != nil {
		t.Fatal("deployment crossed the required storage or credential boundaries")
	}
	assertBackendRuntimeBoundaries(t, backend, cloudPod, cloud)
	assertEngineRuntimeBoundaries(t, f, engine, enginePod, jvm)
	assertInstalledRetention(t, f)
	assertInstalledTLSIdentities(t, f)
	for key := range f.Objects {
		if strings.HasPrefix(key, "service/"+engineNS+"/") || strings.HasPrefix(key, "pod/"+managementNS+"/"+inspectorPrefix) {
			t.Fatalf("unexpected retained or exposed resource %s", key)
		}
	}
	events := readEvents(t, test.dir)
	bootstrapEnd := slices.IndexFunc(events, func(event kubeEvent) bool {
		return event.Args[2] == "replace" && len(event.Documents) == 1 &&
			kubeObject(event.Documents[0]).resource() == stateResource && event.Documents[0]["immutable"] == true
	})
	identity := runtimeEventIndex(events, "apply", "serviceaccount", "loomspan-cloud")
	policy := runtimeEventIndex(events, "apply", "networkpolicy", "loomspan-engine-api-ingress")
	engineWrite := runtimeEventIndex(events, "apply", "deployment", "execution-engine")
	precheck := slices.IndexFunc(events, func(event kubeEvent) bool {
		return len(event.Documents) == 1 && event.Documents[0]["kind"] == "IngressRoute" && slices.Contains(event.Args, "--dry-run=server")
	})
	if bootstrapEnd < 0 || precheck <= bootstrapEnd || identity <= precheck || policy <= identity || engineWrite <= policy {
		t.Fatal("workload apply did not follow validated storage, ingress dry-run, identity, and engine isolation")
	}
	backendWrite := runtimeEventIndex(events, "apply", "deployment", "loomspan-cloud")
	retentionWrite := runtimeEventIndex(events, "apply", "cronjob", "loomspan-retention")
	if backendWrite <= engineWrite || retentionWrite <= backendWrite || f.Objects["job/"+managementNS+"/loomspan-retention"] != nil {
		t.Fatal("Initialize must apply the retention CronJob after both Deployments and never create a retention Job directly")
	}
	test.edit(t, func(f *fixture) {
		f.PolicyJSON = `{"default":"45s","maximum":"190s","engine":"205s","public":"220s","publicNanoseconds":"220000000000"}`
	})
	test.initialize(t, "use Reconcile")
	if runtimeEventIndex(readEvents(t, test.dir)[len(events):], "apply", "ingressroute", "loomspan-cloud") != -1 {
		t.Fatal("Initialize changed routing with an incompatible installed policy")
	}
}

func assertEngineRuntimeBoundaries(t *testing.T, f fixture, engine, pod, container kubeObject) {
	t.Helper()
	if engine.value("spec", "replicas") != float64(1) || engine.string("spec", "strategy", "type") != "Recreate" ||
		pod.value("automountServiceAccountToken") != false || pod.value("terminationGracePeriodSeconds") != float64(75) ||
		container.value("securityContext", "readOnlyRootFilesystem") != true {
		t.Fatal("engine lost its restricted runtime, rollout strategy or drain period")
	}
	for _, volume := range pod.value("volumes").([]any) {
		claim := kubeObject(volume.(map[string]any)).object("persistentVolumeClaim")
		if claim != nil && claim.string("claimName") != "loomspan-engine-traces" {
			t.Fatal("engine uses a non-trace claim")
		}
	}

	admission := kubeObject(f.Objects["networkpolicy/"+engineNS+"/loomspan-engine-api-ingress"])
	wantIngress := []any{document{
		"from": []any{document{
			"namespaceSelector": document{"matchLabels": document{"kubernetes.io/metadata.name": managementNS}},
			"podSelector":       document{"matchLabels": document{"app.kubernetes.io/name": "loomspan-cloud"}},
		}},
		"ports": []any{document{"protocol": "TCP", "port": float64(8443)}},
	}}
	if !reflect.DeepEqual(admission.value("spec", "ingress"), wantIngress) ||
		admission.string("spec", "podSelector", "matchLabels", "app.kubernetes.io/name") != "execution-engine" {
		t.Fatal("engine ingress must allow only the management backend on the private API port")
	}

	deny := kubeObject(f.Objects["networkpolicy/"+managementNS+"/loomspan-management-default-deny"]).object("spec")
	if len(deny.object("podSelector")) != 0 || deny.value("ingress") != nil || !equalStrings(deny.value("policyTypes"), "Ingress") {
		t.Fatal("missing management default denial")
	}
	rules := kubeObject(f.Objects["networkpolicy/"+managementNS+"/loomspan-backend-ingress"]).value("spec", "ingress").([]any)
	if len(rules) != 2 {
		t.Fatal("unexpected management ingress")
	}
	for i, name := range []string{"traefik", "loomspan-retention"} {
		rule := kubeObject(rules[i].(document))
		from := rule.value("from").([]any)
		ports := rule.value("ports").([]any)
		peer := kubeObject(from[0].(document))
		port := kubeObject(ports[0].(document))
		if len(from) != 1 || len(ports) != 1 || peer.string("namespaceSelector", "matchLabels", "kubernetes.io/metadata.name") != []string{"kube-system", managementNS}[i] || peer.string("podSelector", "matchLabels", "app.kubernetes.io/name") != name || port.value("port") != float64(8080+i) || port.string("protocol") != "TCP" {
			t.Fatal(name)
		}
	}
	discovery := kubeObject(f.Objects["role/"+engineNS+"/loomspan-engine-discovery"])
	binding := kubeObject(f.Objects["rolebinding/"+engineNS+"/loomspan-engine-discovery"])
	wantRules := []any{document{"apiGroups": []any{""}, "resources": []any{"pods"}, "verbs": []any{"list", "watch"}}}
	wantSubjects := []any{document{"kind": "ServiceAccount", "name": "loomspan-cloud", "namespace": managementNS}}
	wantRole := document{"apiGroup": "rbac.authorization.k8s.io", "kind": "Role", "name": "loomspan-engine-discovery"}
	if !reflect.DeepEqual(discovery.value("rules"), wantRules) || !reflect.DeepEqual(binding.value("subjects"), wantSubjects) ||
		!reflect.DeepEqual(binding.value("roleRef"), wantRole) {
		t.Fatal("engine discovery must grant only list and watch to the management backend")
	}
	publicService := kubeObject(f.Objects["service/"+managementNS+"/loomspan-cloud"])
	if publicService.string("spec", "type") != "ClusterIP" {
		t.Fatal("the Cloud Service must stay inside the cluster")
	}
}

func assertInstalledRetention(t *testing.T, f fixture) {
	t.Helper()
	cron := kubeObject(f.Objects["cronjob/"+managementNS+"/loomspan-retention"])
	spec := cron.object("spec")
	job := spec.object("jobTemplate", "spec")
	pod := job.object("template", "spec")
	worker := namedContainer(pod, "retention")
	security := pod.object("securityContext")
	containerSecurity := worker.object("securityContext")
	if cron.string("apiVersion") != "batch/v1" ||
		spec.string("schedule") != "*/5 * * * *" || spec.string("timeZone") != "Etc/UTC" ||
		spec.string("concurrencyPolicy") != "Forbid" || spec.value("startingDeadlineSeconds") != float64(10) ||
		job.value("parallelism") != float64(1) || job.value("completions") != float64(1) || job.value("backoffLimit") != float64(0) {
		t.Fatal("retention must schedule one non-overlapping pass every five minutes UTC")
	}
	if pod.string("restartPolicy") != "Never" || pod.value("automountServiceAccountToken") != false ||
		security.value("runAsNonRoot") != true || security.value("runAsUser") != float64(10001) ||
		security.value("runAsGroup") != float64(10001) || security.string("seccompProfile", "type") != "RuntimeDefault" ||
		containerSecurity.value("allowPrivilegeEscalation") != false || containerSecurity.value("readOnlyRootFilesystem") != true ||
		!equalStrings(containerSecurity.value("capabilities", "drop"), "ALL") ||
		worker.string("image") != fixtureBackend || !equalStrings(worker.value("args"), "--run-retention-pass") {
		t.Fatal("retention must run the selected backend image with its restricted pass configuration")
	}
	mounts := worker.value("volumeMounts")
	volumes := pod.value("volumes")
	traces := namedMember(mounts, "data")
	tls := namedMember(mounts, "retention-tls")
	credential := namedMember(volumes, "retention-tls").object("secret")
	if lenList(mounts) != 2 || lenList(volumes) != 2 ||
		traces.string("mountPath") != "/var/lib/loomspan/engine-traces" || traces.string("subPath") != "engine-traces" ||
		traces.value("readOnly") == true || namedMember(volumes, "data").string("persistentVolumeClaim", "claimName") != "loomspan-data" ||
		tls.string("mountPath") != "/etc/loomspan/retention-worker-tls" || tls.value("readOnly") != true ||
		credential.string("secretName") != "loomspan-retention-worker-tls" || credential.value("optional") != false {
		t.Fatal("retention may mount only its writable trace subtree and read-only worker identity")
	}
	service := kubeObject(f.Objects["service/"+managementNS+"/loomspan-retention-api"]).object("spec")
	wantPorts := []any{document{"name": "retention-tls", "port": float64(8081), "targetPort": "retention-tls"}}
	if service.string("type") != "ClusterIP" || service.string("selector", "app.kubernetes.io/name") != "loomspan-cloud" ||
		!reflect.DeepEqual(service.value("ports"), wantPorts) {
		t.Fatal("retention must reach the backend only through its private mTLS Service")
	}
}

func assertInstalledTLSIdentities(t *testing.T, f fixture) {
	t.Helper()
	for _, identity := range []struct{ namespace, name, dns, uri, usage string }{
		{managementNS, "loomspan-management-client-tls", "", "spiffe://loomspan-cloud/management/backend", "client auth"},
		{engineNS, "loomspan-engine-server-tls", "execution-engine.loomspan-engine.svc", "", "server auth"},
		{engineNS, "loomspan-engine-readiness-tls", "", "spiffe://loomspan-cloud/engine/readiness", "client auth"},
		{managementNS, "loomspan-retention-server-tls", "loomspan-retention-api.loomspan-management.svc", "", "server auth"},
		{managementNS, "loomspan-retention-worker-tls", "", "spiffe://loomspan-cloud/management/retention", "client auth"},
	} {
		spec := kubeObject(f.Objects["certificate/"+identity.namespace+"/"+identity.name]).object("spec")
		if spec.string("secretName") != identity.name || spec.string("issuerRef", "name") != fixtureIssuer ||
			spec.string("issuerRef", "kind") != "ClusterIssuer" || spec.string("privateKey", "rotationPolicy") != "Always" ||
			!equalStrings(spec.value("usages"), "digital signature", identity.usage) || spec.value("ipAddresses") != nil {
			t.Fatalf("unexpected issuer or TLS purpose for %s", identity.name)
		}
		if identity.dns != "" && (!equalStrings(spec.value("dnsNames"), identity.dns) || spec.value("uris") != nil) ||
			identity.uri != "" && (!equalStrings(spec.value("uris"), identity.uri) || spec.value("dnsNames") != nil) {
			t.Fatalf("unexpected DNS or URI identity for %s", identity.name)
		}
	}
}

func assertBackendRuntimeBoundaries(t *testing.T, backend, pod, container kubeObject) {
	t.Helper()
	if backend.value("spec", "replicas") != float64(1) || backend.string("spec", "strategy", "type") != "Recreate" ||
		pod.string("serviceAccountName") != "loomspan-cloud" || container.value("securityContext", "readOnlyRootFilesystem") != true {
		t.Fatal("backend rollout, identity or root filesystem differs from the deployment contract")
	}

	const analysisPath = "/var/run/loomspan/saved-analysis"
	env := container.value("env")
	if namedMember(env, "LOOMSPAN_PUBLIC_ORIGIN").string("value") != runtimeOrigin ||
		namedMember(env, "LOOMSPAN_RETENTION_LISTEN_ADDRESS").string("value") != ":8081" {
		t.Fatal("expected the public origin and dedicated retention listener")
	}
	analysis := namedMember(pod.value("volumes"), "saved-analysis").object("emptyDir")
	if namedMember(env, "LOOMSPAN_SAVED_ANALYSIS_WORKSPACE").string("value") != analysisPath+"/workspace" ||
		analysis.value("medium") != nil || analysis.string("sizeLimit") != "5Gi" {
		t.Fatal("derived analysis must use the bounded disk-backed workspace")
	}

	wantMounts := map[string]struct {
		volume, subPath string
		readOnly        bool
	}{
		"/var/lib/loomspan/packs":               {"data", "packs", false},
		"/var/lib/loomspan/engine-traces":       {"data", "engine-traces", false},
		"/var/lib/loomspan/manual-uploads":      {"data", "manual-uploads", false},
		"/var/lib/loomspan/application-history": {"history", "", false},
		analysisPath:                            {"saved-analysis", "", false},
		"/etc/loomspan/config":                  {"data", "config", true},
		"/etc/loomspan/postgres":                {"postgres", "", true},
		"/etc/loomspan/engine-tls":              {"engine-tls", "", true},
		"/etc/loomspan/retention-server-tls":    {"retention-tls", "", true},
		"/etc/loomspan/console":                 {"console-key", "", true},
		"/etc/loomspan/variable-encryption":     {"variable-key", "", true},
	}
	for _, entry := range container.value("volumeMounts").([]any) {
		mount := kubeObject(entry.(map[string]any))
		path := mount.string("mountPath")
		want, ok := wantMounts[path]
		if !ok || mount.string("name") != want.volume || mount.string("subPath") != want.subPath ||
			(mount.value("readOnly") == true) != want.readOnly {
			t.Fatalf("unexpected backend mount scope %s", path)
		}
		delete(wantMounts, path)
	}
	if len(wantMounts) != 0 {
		t.Fatal("missing backend mounts")
	}

	wantTLSItems := []any{
		document{"key": "tls.crt", "path": "tls.crt"}, document{"key": "tls.key", "path": "tls.key"}, document{"key": "ca.crt", "path": "ca.crt"},
	}
	for name, secretName := range map[string]string{"engine-tls": "loomspan-management-client-tls", "retention-tls": "loomspan-retention-server-tls"} {
		secret := namedMember(pod.value("volumes"), name).object("secret")
		if secret.string("secretName") != secretName || secret.value("optional") != false || !reflect.DeepEqual(secret.value("items"), wantTLSItems) {
			t.Fatalf("expected required scoped mTLS credentials in %s", name)
		}
	}
	for name, key := range map[string]string{"console-key": "api-key", "variable-key": "key"} {
		secret := namedMember(pod.value("volumes"), name).object("secret")
		if !reflect.DeepEqual(secret.value("items"), []any{document{"key": key, "path": key}}) {
			t.Fatalf("expected only the selected Secret key in %s", name)
		}
	}
}

func namedMember(value any, name string) kubeObject {
	items, _ := value.([]any)
	for _, item := range items {
		object := kubeObject(item.(map[string]any))
		if object.string("name") == name {
			return object
		}
	}
	return nil
}

func runtimeEventIndex(events []kubeEvent, verb, kind, name string) int {
	return slices.IndexFunc(events, func(event kubeEvent) bool {
		if event.Args[2] != verb || len(event.Documents) != 1 || slices.Contains(event.Args, "--dry-run=server") {
			return false
		}
		resource := kubeObject(event.Documents[0]).resource()
		return resource.kind == kind && resource.name == name
	})
}

func TestGoInstallerInitializeImageSelection(t *testing.T) {
	t.Run("linked defaults", func(t *testing.T) {
		test := setupInitialize(t)
		test.defaults = defaultFixtureImages
		test.args = withoutImageFlags(test.args)
		test.initialize(t, "")
		assertSelectedImages(t, test, defaultFixtureImages)

		binary := filepath.Join(t.TempDir(), "loomspan-installer")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
		ldflags := "-X main.defaultBackendImage=" + defaultFixtureImages.Backend + " -X main.defaultEngineImage=" + defaultFixtureImages.Engine
		build := exec.Command("go", "build", "-ldflags", ldflags, "-o", binary, "./cmd/loomspan-installer")
		build.Dir = "../.."
		if output, err := build.CombinedOutput(); err != nil {
			t.Fatalf("build %s: %v\n%s", build.Args, err, output)
		}
		command := exec.Command(binary, test.args...)
		if output, err := command.CombinedOutput(); err != nil || !bytes.Contains(output, []byte("Console URL: "+runtimeOrigin)) {
			t.Fatalf("linked installer did not use its bundled images: %v\n%s", err, output)
		}
		assertSelectedImages(t, test, defaultFixtureImages)
	})

	registry := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.Header().Set("Docker-Distribution-API-Version", "registry/2.0")
			_, _ = w.Write([]byte("{}"))
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(registry.Close)
	response, err := registry.Client().Get(registry.URL + "/v2/")
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("loopback registry status = %s", response.Status)
	}
	host := strings.TrimPrefix(registry.URL, "http://")
	overrides := DeploymentImages{Backend: host + "/cloud:override", Engine: host + "/engine:override"}
	for _, both := range []bool{true, false} {
		name := "one override"
		if both {
			name = "both overrides"
		}
		t.Run(name, func(t *testing.T) {
			test := setupInitialize(t)
			test.defaults = defaultFixtureImages
			test.args = append(withoutImageFlags(test.args), "--backend-image", overrides.Backend)
			want := DeploymentImages{Backend: overrides.Backend, Engine: defaultFixtureImages.Engine}
			if both {
				want.Engine = overrides.Engine
				test.args = append(test.args, "--engine-image", want.Engine)
			}
			test.initialize(t, "")
			assertSelectedImages(t, test, want)
		})
	}
}

func TestGoInstallerPackagedImageSelection(t *testing.T) {
	dir, receiptPath := os.Getenv("LOOMSPAN_TEST_INSTALLER_BUNDLE_DIR"), os.Getenv("LOOMSPAN_TEST_INSTALLER_WORKLOAD_RECEIPT")
	if dir == "" && receiptPath == "" {
		t.Skip("requires an unpacked Linux installer bundle and its verified workload receipt")
	}
	if runtime.GOOS != "linux" || !filepath.IsAbs(dir) || !filepath.IsAbs(receiptPath) {
		t.Fatal("packaged installer smoke requires Linux and absolute bundle and receipt paths")
	}
	data, err := os.ReadFile(receiptPath)
	if err != nil {
		t.Fatal(err)
	}
	type image struct {
		Reference   string `json:"reference"`
		IndexDigest string `json:"indexDigest"`
	}
	var receipt struct {
		SchemaVersion int    `json:"schemaVersion"`
		CloudVersion  string `json:"cloudVersion"`
		Backend       image  `json:"backend"`
		Engine        image  `json:"engine"`
	}
	if err := json.Unmarshal(data, &receipt); err != nil {
		t.Fatal(err)
	}
	if receipt.SchemaVersion != 1 || receipt.CloudVersion == "" ||
		!strings.HasPrefix(receipt.Backend.IndexDigest, "sha256:") || !strings.HasPrefix(receipt.Engine.IndexDigest, "sha256:") ||
		!strings.HasSuffix(receipt.Backend.Reference, "@"+receipt.Backend.IndexDigest) ||
		!strings.HasSuffix(receipt.Engine.Reference, "@"+receipt.Engine.IndexDigest) {
		t.Fatal("workload receipt does not identify the version and both index references")
	}
	const public = "ghcr.io/loomspan/"
	defaults := DeploymentImages{
		Backend: public + "loomspan-management-backend@" + receipt.Backend.IndexDigest,
		Engine:  public + "loomspan-execution-engine@" + receipt.Engine.IndexDigest,
	}
	overrides := DeploymentImages{Backend: receipt.Backend.Reference, Engine: receipt.Engine.Reference}
	binary := filepath.Join(dir, "loomspan-installer")
	version := exec.Command(binary, "--version")
	version.Dir = t.TempDir()
	version.Env = []string{"PATH="}
	if output, err := version.CombinedOutput(); err != nil || string(output) != receipt.CloudVersion+"\n" {
		t.Fatalf("unpacked installer version: %v\n%s", err, output)
	}
	for _, tc := range []struct {
		name string
		want DeploymentImages
	}{
		{"bundled defaults", defaults},
		{"both local overrides", overrides},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupInitialize(t)
			test.defaults = tc.want
			test.args = withoutImageFlags(test.args)
			test.initialize(t, "")
			const retentionKey = "cronjob/" + managementNS + "/loomspan-retention"
			test.edit(t, func(f *fixture) {
				for _, key := range []string{backendDeploymentKey, engineDeploymentKey, retentionKey} {
					delete(f.Objects, key)
				}
			})
			if err := os.WriteFile(filepath.Join(test.dir, "events.jsonl"), nil, 0o600); err != nil {
				t.Fatal(err)
			}
			if tc.want == overrides {
				test.args = append(test.args, "--backend-image", overrides.Backend, "--engine-image", overrides.Engine)
			}
			cmd := exec.Command(binary, test.args...)
			cmd.Dir = t.TempDir()
			cmd.Env = []string{"PATH=" + test.dir, "KUBECONFIG=" + filepath.Join(test.dir, "never-read-kubeconfig"),
				"LOOMSPAN_KUBE_FIXTURE=" + test.dir}
			if output, err := cmd.CombinedOutput(); err != nil || !bytes.Contains(output, []byte("Console URL: "+runtimeOrigin)) {
				t.Fatalf("unpacked installer did not deploy the fixture: %v\n%s", err, output)
			}
			assertSelectedImages(t, test, tc.want)
		})
	}
}

func withoutImageFlags(args []string) []string {
	filtered := slices.Clone(args)
	for _, flag := range []string{"--backend-image", "--engine-image"} {
		if index := slices.Index(filtered, flag); index != -1 {
			filtered = slices.Delete(filtered, index, index+2)
		}
	}
	return filtered
}

func assertSelectedImages(t *testing.T, test *initializedFixture, want DeploymentImages) {
	t.Helper()
	f := test.fixture(t)
	for resource, container := range map[string]string{
		backendDeploymentKey: "cloud", fixtureResourceKey(historyJobResource): "history-bootstrap", fixtureResourceKey(sharedJobResource): "bootstrap",
		fixtureResourceKey(keepaliveResource): "keepalive", engineDeploymentKey: "execution-engine",
	} {
		object := kubeObject(f.Objects[resource])
		pod := object.object("spec", "template", "spec")
		actual := namedContainer(pod, container).string("image")
		expected := want.Backend
		if resource == engineDeploymentKey {
			expected = want.Engine
		}
		if actual != expected {
			t.Errorf("%s %s image %q, want %q", resource, container, actual, expected)
		}
	}
	retention := kubeObject(f.Objects["cronjob/"+managementNS+"/loomspan-retention"])
	if namedContainer(retention.object("spec", "jobTemplate", "spec", "template", "spec"), "retention").string("image") != want.Backend {
		t.Fatal("retention did not use the selected backend image")
	}
	pods := 0
	for _, event := range readEvents(t, test.dir) {
		if event.Args[2] == "create" && len(event.Documents) == 1 {
			pod := kubeObject(event.Documents[0])
			if pod.resource().kind == "pod" && strings.HasPrefix(pod.resource().name, inspectorPrefix) {
				pods++
				if namedContainer(pod.object("spec"), "inspector").string("image") != want.Backend {
					t.Fatal("inspector did not use the selected backend image")
				}
			}
		}
	}
	if pods == 0 {
		t.Fatal("expected at least one mounted policy inspector")
	}
}

func TestGoInstallerInitializeImageArguments(t *testing.T) {
	for _, tc := range []struct {
		name, flag, value, diagnostic string
		defaults                      DeploymentImages
	}{
		{name: "missing backend", diagnostic: "--backend-image"},
		{name: "missing engine", flag: "--backend-image", value: fixtureBackend, diagnostic: "--engine-image"},
		{name: "explicit empty", flag: "--engine-image", diagnostic: "--engine-image", defaults: defaultFixtureImages},
		{name: "bad default", diagnostic: "--backend-image", defaults: DeploymentImages{Backend: fixtureBackend, Engine: defaultFixtureImages.Engine}},
		{name: "invalid timeout", flag: "--rollout-timeout", value: "0s", diagnostic: "--rollout-timeout", defaults: defaultFixtureImages},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupInitialize(t)
			args := withoutImageFlags(test.args)
			if tc.flag != "" {
				args = append(args, tc.flag, tc.value)
			}
			var output bytes.Buffer
			code := run(context.Background(), args, &output, &output, tc.defaults, func() ([]byte, error) {
				return nil, errors.New("unexpected prompt")
			})
			if code != 2 || !strings.Contains(output.String(), tc.diagnostic) || len(readEvents(t, test.dir)) != 0 {
				t.Fatalf("invalid argument allowed access: exit=%d output=%s", code, output.String())
			}
		})
	}
}

func TestGoInstallerInitializePolicyInspection(t *testing.T) {
	for _, tc := range []struct {
		name, fixtureFailure, policy, diagnostic string
	}{
		{"inspector admission", "admit-inspector", "", "differs from the mounted-policy inspector template"},
		{"inspector failed", "", "failed", "check startup.mission-timeout-default"},
		{"inspector log denied", "inspector-logs", "", "read mounted policy"},
		{"malformed budgets", "", "{broken", "invalid JSON"},
		{"cleanup denied", "inspector-cleanup", "", "clean up"},
		{"ingress dry-run denied", "ingress-dry-run", "", "ingressroute/loomspan-cloud"},
		{"ingress dry-run changed", "admit:" + ingressKey, "", "differs from the required runtime manifest"},
		{"runtime apply denied", "runtime:" + engineDeploymentKey, "", "deployment/execution-engine"},
		{"runtime deployment changed", "admit:" + engineDeploymentKey, "", "differs from the required runtime manifest"},
		{"engine pinned outside scheduler", "pin:" + engineDeploymentKey, "", "differs from the required runtime manifest"},
		{"runtime service changed", "admit:service/" + managementNS + "/loomspan-cloud", "", "service/loomspan-cloud differs from the required runtime manifest"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			test := setupInitialize(t)
			test.edit(t, func(f *fixture) {
				f.Fail, f.PolicyJSON = tc.fixtureFailure, tc.policy
				if tc.policy == "failed" {
					f.PolicyError = "private fixture value in inspector error"
				}
			})
			output := test.initialize(t, tc.diagnostic)
			if strings.Contains(output, "private fixture value") {
				t.Fatal("installer echoed inspector failure output")
			}
			f := test.fixture(t)
			if strings.HasSuffix(tc.fixtureFailure, engineDeploymentKey) {
				if test.prompts != 0 || len(bootstrapWrites(readEvents(t, test.dir))) != 0 {
					t.Fatal("failed engine admission reached bootstrap")
				}
				return
			}
			if kubeObject(f.Objects[fixtureResourceKey(stateResource)]).value("immutable") != true || f.Objects[backendDeploymentKey] != nil {
				t.Fatal("runtime failure damaged bootstrap or let dependent backend apply proceed")
			}
			events := readEvents(t, test.dir)
			if !strings.Contains(tc.name, "runtime") && runtimeEventIndex(events, "apply", "serviceaccount", "loomspan-cloud") != -1 {
				t.Fatal("runtime apply proceeded despite inspector or ingress preflight fault")
			}
			for key := range f.Objects {
				if strings.HasPrefix(key, "pod/"+managementNS+"/"+inspectorPrefix) && tc.fixtureFailure != "inspector-cleanup" {
					t.Fatal("failed inspection left an owned inspector behind")
				}
			}
		})
	}
}

func TestGoInstallerInitializePreservesRoutingOnAdmissionFailure(t *testing.T) {
	for _, tc := range []struct {
		kind, namespace, name, failure string
	}{
		{"networkpolicy", engineNS, "loomspan-engine-api-ingress", "admit:"},
		{"service", managementNS, "loomspan-cloud", "expose:"},
	} {
		t.Run(tc.kind, func(t *testing.T) {
			test := setupInitialize(t)
			test.initialize(t, "")
			key := tc.kind + "/" + tc.namespace + "/" + tc.name
			before := test.fixture(t).Objects[key]
			eventCount := len(readEvents(t, test.dir))
			test.edit(t, func(f *fixture) { f.Fail = tc.failure + key })

			test.initialize(t, tc.kind+"/"+tc.name+" differs from the required runtime manifest")

			if after := test.fixture(t).Objects[key]; !reflect.DeepEqual(before, after) {
				t.Error("refused admission changed the live routing resource")
			}
			events := readEvents(t, test.dir)[eventCount:]
			if runtimeEventIndex(events, "apply", tc.kind, tc.name) != -1 ||
				runtimeEventIndex(events, "apply", "serviceaccount", "loomspan-cloud") != -1 {
				t.Error("Initialize made live runtime writes before rejecting the routing change")
			}
		})
	}
}

func TestInvokeBudgetValidation(t *testing.T) {
	valid := `{"default":"45s","maximum":"190s","engine":"205s","public":"220s","publicNanoseconds":"220000000000"}`
	budgets, err := parseInvokeBudgets([]byte(valid))
	if err != nil || budgets.mcpBudget() != "220s" {
		t.Fatalf("valid high MCP budget: %v, %v", budgets, err)
	}
	for _, value := range []string{
		strings.Replace(valid, "45s", "45000000000ns", 1),
		strings.Replace(valid, "205s", "206s", 1),
		strings.Replace(valid, "220000000000", "220000000001", 1),
		strings.Replace(valid, "190s", "10s", 1),
		valid + "{}",
	} {
		if _, err := parseInvokeBudgets([]byte(value)); err == nil {
			t.Errorf("accepted incoherent policy %s", value)
		}
	}
}

func TestGoInstallerInitializeRequestedReadiness(t *testing.T) {
	for _, held := range []string{backendDeploymentKey, engineDeploymentKey} {
		t.Run(held, func(t *testing.T) {
			test := setupInitialize(t)
			test.args = append(test.args, "--rollout-timeout", "12s")
			test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{held: 2} })
			emitted := false
			test.onOutput = func(line string) {
				if !strings.Contains(line, "Console URL") {
					return
				}
				emitted = true
				if rolloutReadCount(readEvents(t, test.dir), held) < 3 {
					t.Error("Initialize printed the URL while the requested rollout was held")
				}
			}
			test.initialize(t, "")
			if !emitted || test.fixture(t).HoldRollout[held] != 0 {
				t.Fatal("expected progress through both held status snapshots to readiness")
			}
		})
	}
}

func rolloutReadCount(events []kubeEvent, key string) int {
	parts := strings.Split(key, "/")
	kind, namespace, name := parts[0], parts[1], parts[2]
	first := runtimeEventIndex(events, "apply", kind, name)
	if first < 0 {
		return 0
	}
	count := 0
	for _, event := range events[first+1:] {
		args := event.Args
		if len(args) > 4 && args[2] == "get" && args[3] == kind && args[4] == name && slices.Contains(args, namespace) {
			count++
		}
	}
	return count
}

func TestGoInstallerInitializeRolloutTimeout(t *testing.T) {
	test := setupInitialize(t)
	test.args = append(test.args, "--rollout-timeout", "2s")
	test.edit(t, func(f *fixture) { f.HoldRollout = map[string]int{engineDeploymentKey: -1} })
	output := test.initialize(t, "timed out waiting for requested deployments: loomspan-engine/deployment/execution-engine")
	if strings.Contains(output, runtimeOrigin) || rolloutReadCount(readEvents(t, test.dir), engineDeploymentKey) == 0 {
		t.Fatal("rollout timeout did not observe stalled engine without emitting a URL")
	}
	before := test.fixture(t)
	retained := []string{backendDeploymentKey, engineDeploymentKey, fixtureResourceKey(sharedStorage.claimResource()),
		fixtureResourceKey(historyStorage.claimResource()), fixtureResourceKey(stateResource), fixtureResourceKey(passphraseResource),
		fixtureResourceKey(variableKeyResource), fixtureResourceKey(consoleResource(engineNS)), fixtureResourceKey(consoleResource(managementNS))}
	for _, key := range retained {
		if kubeObject(before.Objects[key]).uid() == "" {
			t.Fatalf("timeout did not retain the recorded identity of %s", key)
		}
	}
	test.edit(t, func(f *fixture) { f.HoldRollout = nil })
	test.initialize(t, "")
	after := test.fixture(t)
	for _, key := range retained {
		if !reflect.DeepEqual(after.Objects[key], before.Objects[key]) {
			t.Errorf("retry changed %s", key)
		}
	}
	if before.SeededConfig != after.SeededConfig || before.RecoveryKey != after.RecoveryKey || test.prompts != 1 {
		t.Fatal("rollout retry re-keyed or re-seeded installation")
	}
}

func TestGoInstallerInitializeReportsUnconfirmedDeploymentOnTimeout(t *testing.T) {
	test := setupInitialize(t)
	test.args = append(test.args, "--rollout-timeout", "5s")
	test.edit(t, func(f *fixture) {
		f.HoldRollout = map[string]int{engineDeploymentKey: 1}
		f.RolloutReadsBeforeBlock = map[string]int{backendDeploymentKey: 1}
	})

	test.initialize(t, "timed out waiting for requested deployments: loomspan-management/deployment/loomspan-cloud")
	events := readEvents(t, test.dir)
	if rolloutReadCount(events, engineDeploymentKey) != 2 || rolloutReadCount(events, backendDeploymentKey) != 2 {
		t.Fatal("expected an older Ready backend observation and a blocked backend read after the engine became Ready")
	}
}

func TestRequestedDeploymentReady(t *testing.T) {
	makeDeployment := func() kubeObject {
		object := resourceObject("apps/v1", "Deployment", "fixture", managementNS, kubeObject{
			"spec":   document{"replicas": float64(1)},
			"status": document{"observedGeneration": float64(2), "replicas": float64(1), "updatedReplicas": float64(1), "readyReplicas": float64(1), "availableReplicas": float64(1)},
		})
		object.object("metadata")["uid"], object.object("metadata")["generation"] = "fixture", float64(2)
		return object
	}
	revision, err := captureDeployment(makeDeployment())
	if err != nil {
		t.Fatal(err)
	}
	for _, check := range []struct {
		name string
		edit func(kubeObject)
		want bool
		fail bool
	}{
		{name: "requested replica", want: true},
		{name: "old observed generation", edit: func(o kubeObject) { o.object("status")["observedGeneration"] = float64(1) }},
		{name: "updated unready beside old ready", edit: func(o kubeObject) { o.object("status")["replicas"] = float64(2) }},
		{name: "not current", edit: func(o kubeObject) { delete(o.object("status"), "updatedReplicas") }},
		{name: "not ready", edit: func(o kubeObject) { delete(o.object("status"), "readyReplicas") }},
		{name: "not available", edit: func(o kubeObject) { delete(o.object("status"), "availableReplicas") }},
		{name: "substituted UID", edit: func(o kubeObject) { o.object("metadata")["uid"] = "replacement" }, fail: true},
		{name: "substituted generation", edit: func(o kubeObject) { o.object("metadata")["generation"] = float64(3) }, fail: true},
		{name: "substituted spec", edit: func(o kubeObject) { o.object("spec")["replicas"] = float64(2) }, fail: true},
	} {
		t.Run(check.name, func(t *testing.T) {
			object := makeDeployment()
			if check.edit != nil {
				check.edit(object)
			}
			got, err := revision.ready(object)
			if got != check.want || (err != nil) != check.fail {
				t.Fatalf("ready = %v, error = %v", got, err)
			}
		})
	}
}
