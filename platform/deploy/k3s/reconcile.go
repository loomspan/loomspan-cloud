package k3s

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"
	"time"
)

var engineDeployment = kubeResource{kind: "deployment", namespace: engineNamespace, name: "execution-engine"}

func reconcile(ctx context.Context, kube kubectl, requested initializeOptions) (string, error) {
	options, err := verifyInstallation(ctx, kube, requested.EngineImage)
	if err != nil {
		return "", err
	}
	options.Image, options.RolloutTimeout = requested.Image, requested.RolloutTimeout
	budgets, err := inspectInvokeBudgets(ctx, kube, options.Image)
	if err != nil {
		return "", err
	}
	runtime, err := planRuntime(ctx, kube, options, budgets)
	if err != nil {
		return "", err
	}
	stopped, err := drainForPolicy(ctx, kube, budgets)
	if err != nil {
		return "", err
	}
	if err := runtime.applyRouting(ctx, kube); err != nil {
		return "", err
	}
	if err := removeObsoleteInvokeServices(ctx, kube, budgets.PublicNanoseconds); err != nil {
		return "", err
	}
	return options.Hostname, runtime.deploy(ctx, kube, options.RolloutTimeout, stopped)
}

func verifyInstallation(ctx context.Context, kube kubectl, engineImage string) (initializeOptions, error) {
	obj, err := getObject(ctx, kube, stateResource)
	if err != nil {
		return initializeOptions{}, err
	}
	if obj == nil {
		return initializeOptions{}, recoveryFault(stateResource.String(), "completed Go bootstrap state is missing")
	}
	state, err := decodeBootstrapRecord(obj)
	if err != nil {
		return initializeOptions{}, err
	}
	if !state.record.Complete {
		if state.record.Inputs.Recovery != nil {
			return initializeOptions{}, fmt.Errorf("%s: recovery is incomplete; finish Recover with the original inputs", stateResource)
		}
		return initializeOptions{}, fmt.Errorf("%s: bootstrap is incomplete; finish Initialize with the original inputs", stateResource)
	}
	inputs := state.record.Inputs
	options := initializeOptions{
		EngineImage: engineImage,
		Issuer:      inputs.Issuer, Hostname: inputs.Hostname, Image: inputs.Image, IngressSecret: inputs.IngressSecret,
		PostgresSecret: inputs.PostgresSecret, PasswordKey: inputs.PasswordKey, CAKey: inputs.CAKey,
		Capacity: inputs.Capacity, HistoryCapacity: inputs.HistoryCapacity,
	}
	source := inputs.Recovery
	validStorage := false
	if source == nil {
		digest, err := hex.DecodeString(inputs.ConfigDigest)
		validStorage = err == nil && len(digest) == 32 &&
			validCapacityArgument(options.Capacity) && validCapacityArgument(options.HistoryCapacity)
	} else {
		validStorage = source.valid(inputs)
	}
	if err := options.validateInstallationNames(); err != nil || !validResourceName(options.Issuer) ||
		!imageArgument.MatchString(options.Image) || !validStorage {
		return initializeOptions{}, recoveryFault(stateResource.String(), "invalid recorded installation inputs")
	}
	namespaces, certificates, err := initializePreflight(ctx, kube, options)
	if err != nil {
		return initializeOptions{}, err
	}
	for name, uid := range namespaces {
		if inputs.Namespaces[name] != uid {
			return initializeOptions{}, recoveryFault("namespace/"+name, "recorded namespace identity changed")
		}
	}
	if len(inputs.Namespaces) != len(namespaces) {
		return initializeOptions{}, recoveryFault(stateResource.String(), "invalid recorded namespace identities")
	}
	egress, err := engineEgressManifest(kube.profile)
	if err != nil {
		return initializeOptions{}, err
	}
	stages := bootstrapStages(certificates, egress, source)
	if err := state.validateStages(stages); err != nil {
		return initializeOptions{}, err
	}
	if source != nil {
		observed, err := readRecoverySource(ctx, kube, state, recoverOptions{source.Shared.Handle, source.History.Handle, source.EmptyHistory})
		if err != nil {
			return initializeOptions{}, err
		}
		if observed != *source {
			return initializeOptions{}, recoveryFault(stateResource.String(), "recorded restored volume identities changed")
		}
	}
	if err := inspectBootstrapResidue(ctx, kube, stages, state, source); err != nil {
		return initializeOptions{}, err
	}
	// The complete checkpoint list permits verification, seed cleanup and
	// marker-bound Console copy repair, but prevents provisioning new storage.
	run := bootstrapRun{kube: kube, stages: stages, state: state}
	_, err = run.finish(ctx, options, nil, nil, egress, certificates, nil)
	if err != nil {
		return initializeOptions{}, err
	}
	return options, run.complete(ctx)
}

func drainForPolicy(ctx context.Context, kube kubectl, budgets invokeBudgets) (map[kubeResource]kubeObject, error) {
	backend, err := getObject(ctx, kube, backendDeployment)
	if err != nil {
		return nil, err
	}
	engine, err := getObject(ctx, kube, engineDeployment)
	if err != nil {
		return nil, err
	}
	cloud := namedContainer(backend.object("spec", "template", "spec"), "cloud")
	policyChange := backend != nil && !reflect.DeepEqual(cloud.value("args"), budgets.backendArguments())
	stopped := make(map[kubeResource]kubeObject)
	for _, workload := range []struct {
		resource kubeResource
		current  kubeObject
	}{{engineDeployment, engine}, {backendDeployment, backend}} {
		if policyChange || backend == nil || workload.current == nil || workload.current.value("spec", "replicas") == float64(0) {
			current, err := drainDeployment(ctx, kube, workload.resource, workload.current)
			if err != nil {
				return nil, err
			}
			if current != nil {
				stopped[workload.resource] = current
			}
		}
	}
	return stopped, nil
}

func drainDeployment(ctx context.Context, kube kubectl, resource kubeResource, before kubeObject) (kubeObject, error) {
	wait, cancel := context.WithTimeout(ctx, 120*time.Second)
	defer cancel()
	stopped, err := waitForDrain(wait, kube, resource, before)
	if errors.Is(wait.Err(), context.DeadlineExceeded) {
		return nil, fmt.Errorf("timed out waiting for %s and its pods to stop", resource)
	}
	return stopped, err
}

func waitForDrain(ctx context.Context, kube kubectl, resource kubeResource, before kubeObject) (kubeObject, error) {
	const label = "app.kubernetes.io/name"
	spec := maps.Clone(before.object("spec"))
	generation, _ := before.value("metadata", "generation").(float64)
	if before != nil {
		selector := map[string]any{"matchLabels": map[string]any{label: resource.name}}
		replicas, ok := spec.value("replicas").(float64)
		if !reflect.DeepEqual(spec.value("selector"), selector) || generation <= 0 || generation != float64(int64(generation)) ||
			!ok || replicas < 0 || replicas != float64(int32(replicas)) {
			return nil, fmt.Errorf("%s has an invalid selector or scale identity", resource)
		}
		if replicas != 0 {
			if err := guardedScale(ctx, kube, before, int64(replicas), 0); err != nil {
				return nil, err
			}
			spec["replicas"] = float64(0)
			generation++
		}
	}
	for {
		current, err := getObject(ctx, kube, resource)
		if err != nil {
			return nil, err
		}
		if (before == nil) != (current == nil) || (current != nil && (current.uid() != before.uid() ||
			current.value("metadata", "generation") != generation || !reflect.DeepEqual(current.object("spec"), spec))) {
			return nil, fmt.Errorf("%s changed during shutdown; inspect the deployment before retrying", resource)
		}
		status := current.object("status")
		if current == nil || (status.value("observedGeneration") == generation && isZeroReplicaCount(status.value("replicas")) &&
			isZeroReplicaCount(status.value("terminatingReplicas"))) {
			pods, err := listObjects(ctx, kube, "pods", resource.namespace, "-l", label+"="+resource.name)
			if err != nil {
				return nil, err
			}
			if len(pods) == 0 {
				return current, nil
			}
		}
		if err := pauseObservation(ctx); err != nil {
			return nil, fmt.Errorf("stop %s: %w", resource, err)
		}
	}
}

func guardedScale(ctx context.Context, kube kubectl, before kubeObject, from, to int64) error {
	r := before.resource()
	version := before.string("metadata", "resourceVersion")
	if version == "" || before.string("kind") != "Deployment" {
		return fmt.Errorf("%s has an invalid scale identity", r)
	}
	_, err := kube.run(ctx, nil, "scale", r.kind+"/"+r.name, "--replicas="+strconv.FormatInt(to, 10), "-n", r.namespace,
		"--resource-version="+version, "--current-replicas="+strconv.FormatInt(from, 10), requestTimeoutFlag)
	if err != nil {
		return fmt.Errorf("scale %s to %d: %w", r, to, err)
	}
	return nil
}

func requireSameDeployment(ctx context.Context, kube kubectl, previous kubeObject) (kubeObject, error) {
	r := previous.resource()
	current, err := requireObject(ctx, kube, r)
	if err != nil {
		return nil, err
	}
	if current.uid() != previous.uid() || current.value("metadata", "generation") != previous.value("metadata", "generation") ||
		!reflect.DeepEqual(current.value("spec"), previous.value("spec")) {
		return nil, fmt.Errorf("%s changed during the timeout-policy transition", r)
	}
	return current, nil
}

func stageStoppedDeployment(ctx context.Context, kube kubectl, desired, stopped kubeObject) (kubeObject, error) {
	current, err := requireSameDeployment(ctx, kube, stopped)
	if err != nil {
		return nil, err
	}
	version := current.string("metadata", "resourceVersion")
	if version == "" {
		return nil, fmt.Errorf("%s has an invalid apply resource version", desired.resource())
	}
	planned := maps.Clone(desired)
	spec := maps.Clone(desired.object("spec"))
	spec["replicas"] = float64(0)
	planned["spec"] = map[string]any(spec)
	guarded := maps.Clone(planned)
	meta := maps.Clone(desired.object("metadata"))
	meta["resourceVersion"] = version
	meta["uid"] = current.uid()
	guarded["metadata"] = map[string]any(meta)
	applied, err := kube.writeObject(ctx, "apply", guarded, "--server-side", installerFieldManager)
	if err != nil {
		return nil, err
	}
	if applied.uid() != current.uid() {
		return nil, fmt.Errorf("%s changed while applying its stopped revision", desired.resource())
	}
	return applied, validateRuntimeObject(applied, planned, false)
}

func startStagedDeployment(ctx context.Context, kube kubectl, staged kubeObject) (requestedDeployment, error) {
	current, err := requireSameDeployment(ctx, kube, staged)
	if err != nil {
		return requestedDeployment{}, err
	}
	if err := guardedScale(ctx, kube, current, 0, 1); err != nil {
		return requestedDeployment{}, err
	}
	applied, err := requireObject(ctx, kube, staged.resource())
	if err != nil {
		return requestedDeployment{}, err
	}
	spec := maps.Clone(staged.object("spec"))
	spec["replicas"] = float64(1)
	generation, _ := staged.value("metadata", "generation").(float64)
	if applied.uid() != staged.uid() || applied.value("metadata", "generation") != generation+1 ||
		!reflect.DeepEqual(applied.object("spec"), spec) {
		return requestedDeployment{}, fmt.Errorf("%s changed while starting its requested revision", staged.resource())
	}
	return captureDeployment(applied)
}

func removeObsoleteInvokeServices(ctx context.Context, kube kubectl, currentBudget string) error {
	const prefix = "loomspan-invoke-"
	const manager, component = "app.kubernetes.io/managed-by", "app.kubernetes.io/component"
	services, err := listObjects(ctx, kube, "service", managementNamespace, "-l", manager+"=loomspan-installer,"+component+"=invoke")
	if err != nil {
		return err
	}
	for _, service := range services {
		r := kubeResource{kind: "service", namespace: managementNamespace, name: service.string("metadata", "name")}
		value, matches := strings.CutPrefix(r.name, prefix)
		if !matches || value == currentBudget ||
			service.string("metadata", "labels", manager) != "loomspan-installer" ||
			service.string("metadata", "labels", component) != "invoke" {
			continue
		}
		budget, err := strconv.ParseInt(value, 10, 64)
		if err != nil || budget <= 0 || strconv.FormatInt(budget, 10) != value {
			continue
		}
		if service.uid() == "" {
			return fmt.Errorf("%s has no UID for safe cleanup", r)
		}
		if err := kube.deleteCoreObject(ctx, r, "services", service.uid()); err != nil {
			return err
		}
	}
	return nil
}
