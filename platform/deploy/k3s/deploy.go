package k3s

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
)

const installerFieldManager = "--field-manager=loomspan-installer"

var backendDeployment = kubeResource{kind: "deployment", namespace: managementNamespace, name: "loomspan-cloud"}

type invokeBudgets struct {
	Default           string `json:"default"`
	Maximum           string `json:"maximum"`
	Engine            string `json:"engine"`
	Public            string `json:"public"`
	PublicNanoseconds string `json:"publicNanoseconds"`
}

func parseInvokeBudgets(raw []byte) (invokeBudgets, error) {
	var budgets invokeBudgets
	if len(raw) > 1024 || json.Unmarshal(raw, &budgets) != nil {
		return budgets, errors.New("mounted mission timeout inspector returned invalid JSON")
	}
	durations := make([]time.Duration, 0, 4)
	for _, value := range []string{budgets.Default, budgets.Maximum, budgets.Engine, budgets.Public} {
		duration, err := time.ParseDuration(value)
		unit, number := "ns", int64(duration)
		if duration%time.Second == 0 {
			unit, number = "s", int64(duration/time.Second)
		}
		if err != nil || duration <= 0 || value != strconv.FormatInt(number, 10)+unit {
			return budgets, errors.New("mounted mission timeout inspector returned an invalid canonical duration")
		}
		durations = append(durations, duration)
	}
	policy := cloudconfig.MissionTimeoutPolicy{Default: durations[0], Maximum: durations[1]}
	if err := policy.Validate(); err != nil {
		return budgets, err
	}
	if policy.EngineInvokeBudget() != durations[2] || policy.PublicInvokeBudget() != durations[3] ||
		budgets.PublicNanoseconds != strconv.FormatInt(durations[3].Nanoseconds(), 10) {
		return budgets, errors.New("mounted mission timeout inspector returned inconsistent Invoke budgets")
	}
	return budgets, nil
}

func (b invokeBudgets) backendArguments() []any {
	return []any{"--expect-mission-timeout", b.Default, b.Maximum}
}

func (b invokeBudgets) mcpBudget() string {
	public, _ := strconv.ParseInt(b.PublicNanoseconds, 10, 64)
	if public > (210 * time.Second).Nanoseconds() {
		return b.Public
	}
	return "210s"
}

func inspectInvokeBudgets(ctx context.Context, kube kubectl, image string) (_ invokeBudgets, resultErr error) {
	var suffix [6]byte
	rand.Read(suffix[:])
	name := "loomspan-timeout-inspector-" + hex.EncodeToString(suffix[:])
	objects, err := renderManifest("mission-timeout-inspector", "__NAME__", name, "__IMAGE__", "'"+image+"'")
	if err != nil {
		return invokeBudgets{}, err
	}
	desired := objects[0]
	resource := desired.resource()
	created, err := kube.writeObject(ctx, "create", desired)
	if err != nil {
		return invokeBudgets{}, err
	}
	if created.uid() == "" {
		return invokeBudgets{}, fmt.Errorf("%s returned no UID for safe cleanup", resource)
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		resultErr = errors.Join(resultErr, kube.deleteCoreObject(cleanup, resource, "pods", created.uid()))
	}()
	matchesInspector := func(pod kubeObject) bool {
		return pod.uid() == created.uid() && pod.value("metadata", "deletionTimestamp") == nil &&
			matchesPodSpec(pod.object("spec"), desired.object("spec"))
	}
	if !matchesInspector(created) {
		return invokeBudgets{}, fmt.Errorf("%s differs from the mounted-policy inspector template", resource)
	}
	wait, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	for {
		pod, err := requireObject(wait, kube, resource)
		if err != nil {
			return invokeBudgets{}, fmt.Errorf("inspect mounted mission timeout policy: %w", err)
		}
		if !matchesInspector(pod) {
			return invokeBudgets{}, fmt.Errorf("%s changed during mounted mission timeout inspection", resource)
		}
		switch pod.string("status", "phase") {
		case "Failed":
			return invokeBudgets{}, fmt.Errorf("%s failed; check startup.mission-timeout-default and startup.mission-timeout-maximum in cloud.yaml", resource)
		case "Succeeded":
			logs, err := kube.run(wait, nil, "logs", name, "-n", resource.namespace, "-c", "inspector", "--limit-bytes=1024", requestTimeoutFlag)
			if err != nil {
				return invokeBudgets{}, fmt.Errorf("read mounted policy from %s: %w", resource, err)
			}
			current, err := requireObject(wait, kube, resource)
			if err != nil {
				return invokeBudgets{}, err
			}
			if !matchesInspector(current) || current.string("status", "phase") != "Succeeded" {
				return invokeBudgets{}, fmt.Errorf("%s changed while reading mounted mission timeout policy", resource)
			}
			return parseInvokeBudgets(logs)
		}
		if err := pauseObservation(wait); err != nil {
			return invokeBudgets{}, fmt.Errorf("inspect mounted mission timeout policy with %s: %w", resource, err)
		}
	}
}

func deployInitialized(ctx context.Context, kube kubectl, options initializeOptions) error {
	budgets, err := inspectInvokeBudgets(ctx, kube, options.Image)
	if err != nil {
		return err
	}
	existing, err := getObject(ctx, kube, backendDeployment)
	if err != nil {
		return err
	}
	if existing != nil {
		cloud := namedContainer(existing.object("spec", "template", "spec"), "cloud")
		if !reflect.DeepEqual(cloud.value("args"), budgets.backendArguments()) {
			return fmt.Errorf("%s has a different mounted mission timeout policy; use Reconcile", backendDeployment)
		}
	}
	runtime, err := planRuntime(ctx, kube, options, budgets)
	if err != nil {
		return err
	}
	if err := runtime.applyRouting(ctx, kube); err != nil {
		return err
	}
	return runtime.deploy(ctx, kube, options.RolloutTimeout, nil)
}

func (r runtimePlan) deploy(ctx context.Context, kube kubectl, timeout time.Duration, stopped map[kubeResource]kubeObject) error {
	var requested []requestedDeployment
	var staged []kubeObject
	for _, object := range r.workloads {
		if old := stopped[object.resource()]; old != nil {
			admitted, err := stageStoppedDeployment(ctx, kube, object, old)
			if err != nil {
				return err
			}
			staged = append(staged, admitted)
			continue
		}
		admitted, err := applyRuntimeObject(ctx, kube, object)
		if err != nil {
			return err
		}
		if object.string("kind") == "Deployment" {
			revision, err := captureDeployment(admitted)
			if err != nil {
				return err
			}
			requested = append(requested, revision)
		}
	}
	// The scale subresource can own replicas after a drain. Apply the new
	// templates at the existing zero count and scale them up after admission.
	for _, object := range staged {
		revision, err := startStagedDeployment(ctx, kube, object)
		if err != nil {
			return err
		}
		requested = append(requested, revision)
	}
	return waitForDeployments(ctx, kube, requested, timeout)
}

type runtimePlan struct {
	routing, identity, workloads []kubeObject
}

func (r runtimePlan) applyRouting(ctx context.Context, kube kubectl) error {
	for _, group := range [][]kubeObject{r.identity, r.routing} {
		for _, object := range group {
			if _, err := applyRuntimeObject(ctx, kube, object); err != nil {
				return err
			}
		}
	}
	return nil
}

func namedContainer(pod kubeObject, name string) kubeObject {
	containers, _ := pod.value("containers").([]any)
	for _, item := range containers {
		container, _ := item.(map[string]any)
		if kubeObject(container).string("name") == name {
			return container
		}
	}
	return nil
}

func engineManifest(kube kubectl, image string) ([]kubeObject, error) {
	return renderManifest("engine", "__DNS__", kube.profile.DNS.String(), "__SELECTOR__", kube.profile.Selector(), "__REVISION__", kube.profile.Revision(), "__ENGINE_IMAGE__", "'"+image+"'")
}

func planRuntime(ctx context.Context, kube kubectl, options initializeOptions, budgets invokeBudgets) (runtimePlan, error) {
	egress, err := engineEgressManifest(kube.profile)
	if err != nil {
		return runtimePlan{}, err
	}
	installed, err := requireObject(ctx, kube, egress.resource())
	if err != nil {
		return runtimePlan{}, err
	}
	if !reflect.DeepEqual(installed.value("spec"), egress.value("spec")) {
		return runtimePlan{}, fmt.Errorf("%s differs from the maintained engine boundary", egress.resource())
	}
	if err := checkEnginePolicies(ctx, kube); err != nil {
		return runtimePlan{}, err
	}
	caItem := ""
	if options.CAKey != "" {
		caItem = "- {key: '" + options.CAKey + "', path: ca.crt}"
	}
	backend, err := renderManifest("backend", "__IMAGE__", "'"+options.Image+"'", "__PUBLIC_ORIGIN__", "https://"+options.Hostname,
		"__POSTGRES_SECRET__", "'"+options.PostgresSecret+"'", "__POSTGRES_KEY__", "'"+options.PasswordKey+"'", "__POSTGRES_CA_ITEM__", caItem,
		"__MISSION_DEFAULT__", budgets.Default, "__MISSION_MAXIMUM__", budgets.Maximum, "__PUBLIC_NANOS__", budgets.PublicNanoseconds)
	if err != nil {
		return runtimePlan{}, err
	}
	ingress, err := renderManifest("ingress", "__HOSTNAME__", options.Hostname, "__INGRESS_TLS__", "'"+options.IngressSecret+"'",
		"__PUBLIC_BUDGET__", budgets.Public, "__MCP_BUDGET__", budgets.mcpBudget(), "__PUBLIC_NANOS__", budgets.PublicNanoseconds)
	if err != nil {
		return runtimePlan{}, err
	}
	identity, err := identityManifest(kube.profile)
	if err != nil {
		return runtimePlan{}, err
	}
	identity = slices.DeleteFunc(identity, func(object kubeObject) bool { return object.resource() == egress.resource() })
	enginePolicy, err := renderManifest("engine-network-policy")
	if err != nil {
		return runtimePlan{}, err
	}
	invoke, err := renderManifest("invoke-service", "__PUBLIC_NANOS__", budgets.PublicNanoseconds)
	if err != nil {
		return runtimePlan{}, err
	}
	engine, err := engineManifest(kube, options.EngineImage)
	if err != nil {
		return runtimePlan{}, err
	}
	retention, err := renderManifest("retention", "__IMAGE__", "'"+options.Image+"'")
	if err != nil {
		return runtimePlan{}, err
	}
	routing := slices.Concat(enginePolicy, backend[1:], invoke, ingress)
	// Check admission before changing routing for workloads that may already be running.
	for _, object := range routing {
		if _, err := applyRuntimeObject(ctx, kube, object, "--dry-run=server"); err != nil {
			return runtimePlan{}, err
		}
	}
	return runtimePlan{routing: routing, identity: identity, workloads: slices.Concat(engine, backend[:1], retention)}, nil
}

func applyRuntimeObject(ctx context.Context, kube kubectl, desired kubeObject, dryRun ...string) (kubeObject, error) {
	applied, err := kube.writeObject(ctx, "apply", desired, append([]string{"--server-side", installerFieldManager}, dryRun...)...)
	if err != nil {
		return nil, err
	}
	return applied, validateRuntimeObject(applied, desired, len(dryRun) != 0)
}

func validateRuntimeObject(applied, desired kubeObject, dryRun bool) error {
	if applied.string("apiVersion") != desired.string("apiVersion") ||
		(!dryRun && applied.uid() == "") || applied.value("metadata", "deletionTimestamp") != nil ||
		!hasFields(map[string]any(applied), map[string]any(desired)) || !matchesRuntimeBoundary(applied, desired) {
		return fmt.Errorf("admitted %s differs from the required runtime manifest", desired.resource())
	}
	return nil
}

func matchesRuntimeBoundary(applied, desired kubeObject) bool {
	switch desired.string("kind") {
	case "Deployment":
		// A fixed nodeName bypasses scheduling. Only the running engine Pod
		// may have one, after placement on a verified node.
		if desired.resource() == engineDeployment && applied.string("spec", "template", "spec", "nodeName") != "" {
			return false
		}
		return reflect.DeepEqual(applied.value("spec", "selector"), desired.value("spec", "selector")) &&
			matchesBootstrapWorkload(applied, desired) && usesPodLocalReadiness(applied)
	case "CronJob":
		path := []string{"spec", "jobTemplate", "spec", "template", "spec"}
		return applied.value("spec", "suspend") != true && matchesPodSpec(applied.object(path...), desired.object(path...))
	case "NetworkPolicy", "IngressRoute":
		// Extra rules, selectors, or routing options can alter the exposure.
		return reflect.DeepEqual(applied.value("spec"), desired.value("spec"))
	case "Service":
		return matchesInternalService(applied, desired)
	default:
		return true
	}
}

func usesPodLocalReadiness(deployment kubeObject) bool {
	containers, _ := deployment.value("spec", "template", "spec", "containers").([]any)
	for _, item := range containers {
		container := kubeObject(item.(map[string]any))
		if http := container.object("readinessProbe", "httpGet"); http != nil {
			scheme := http.string("scheme")
			if http.string("host") != "" || lenList(http.value("httpHeaders")) != 0 || (scheme != "" && scheme != "HTTP") {
				return false
			}
		}
		ports, _ := container.value("ports").([]any)
		for _, item := range ports {
			port := kubeObject(item.(map[string]any))
			hostPort := port.value("hostPort")
			if (hostPort != nil && hostPort != float64(0)) || port.string("hostIP") != "" {
				return false
			}
		}
	}
	return true
}

func matchesInternalService(applied, desired kubeObject) bool {
	service := applied.object("spec")
	if !reflect.DeepEqual(service.value("selector"), desired.value("spec", "selector")) ||
		lenList(service.value("externalIPs")) != 0 || service.string("externalName") != "" ||
		service.string("clusterIP") == "None" || service.value("publishNotReadyAddresses") == true {
		return false
	}
	ports, _ := service.value("ports").([]any)
	for _, item := range ports {
		port := kubeObject(item.(map[string]any))
		protocol := port.string("protocol")
		if (protocol != "" && protocol != "TCP") || port.value("appProtocol") != nil {
			return false
		}
	}
	return true
}
