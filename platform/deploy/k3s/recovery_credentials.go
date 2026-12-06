package k3s

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"time"
)

func (b bootstrapRun) ensureRestoredVariableKey(ctx context.Context, image string) error {
	var restored []byte
	defer func() { clear(restored) }()
	if _, recorded := b.state.entry(variableKeyResource.String()); !recorded {
		var err error
		restored, err = readRestoredVariableKey(ctx, b.kube, image)
		if err != nil {
			return err
		}
	}
	_, err := b.ensure(ctx, variableKeyResource, func() (kubeObject, error) {
		return immutableSecret(variableKeyResource, map[string]any{"key": string(restored)}), nil
	}, func(got kubeObject) bool {
		return matchesVariableKey(got, restored)
	})
	return err
}

const readRecoveredKey = `set -eu; p=/recovery/variable-encryption-key; test ! -L /recovery; test "$(stat -c %u:%g:%a /recovery)" = 0:0:700; test ! -L "$p"; test -f "$p"; test "$(stat -c %u:%g:%a:%s "$p")" = 0:0:400:44; head -c 45 "$p"`

func readRestoredVariableKey(ctx context.Context, kube kubectl, image string) ([]byte, error) {
	var key []byte
	err := withRecoveryPod(ctx, kube, "variable-key-recovery", "loomspan-variable-key-recovery-", image, "Ready",
		func(ctx context.Context, resource kubeResource, read func(context.Context) (kubeObject, error)) error {
			var err error
			key, err = kube.run(ctx, nil, "exec", resource.name, "-n", resource.namespace, "-c", "recovery", requestTimeoutFlag,
				"--", "/bin/sh", "-ec", readRecoveredKey)
			if err != nil {
				return fmt.Errorf("%s could not read the protected variable key copy: %w", resource, err)
			}
			current, err := read(ctx)
			if err != nil {
				return err
			}
			if !recoveryPodReached(current, "Ready") || !canonicalVariableKey(key) {
				return fmt.Errorf("%s must return the canonical 32-byte variable key from the protected copy", resource)
			}
			return nil
		})
	if err != nil {
		clear(key)
		return nil, err
	}
	return key, nil
}

func checkRestoredDatabase(ctx context.Context, kube kubectl, options initializeOptions) error {
	caItem := ""
	if options.CAKey != "" {
		caItem = "- {key: '" + options.CAKey + "', path: ca.crt}"
	}
	return withRecoveryPod(ctx, kube, "recovery-key-check", "loomspan-recovery-key-check-", options.Image, "Succeeded", nil,
		"__POSTGRES_SECRET__", "'"+options.PostgresSecret+"'", "__POSTGRES_KEY__", "'"+options.PasswordKey+"'", "__POSTGRES_CA_ITEM__", caItem)
}

const recoveryAttemptAnnotation = "loomspan.io/recovery-attempt"

func withRecoveryPod(ctx context.Context, kube kubectl, manifest, prefix, image, target string,
	onTarget func(context.Context, kubeResource, func(context.Context) (kubeObject, error)) error, substitutions ...string) (resultErr error) {
	var suffix [6]byte
	rand.Read(suffix[:])
	name := prefix + hex.EncodeToString(suffix[:])
	objects, err := renderManifest(manifest, append(substitutions, "__NAME__", name, "__IMAGE__", "'"+image+"'")...)
	if err != nil {
		return err
	}
	desired := objects[0]
	resource := desired.resource()
	desired.object("metadata")["annotations"] = map[string]any{recoveryAttemptAnnotation: name}
	var uid string
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 45*time.Second)
		defer cancel()
		if uid == "" {
			// Kubernetes may have accepted the create before the response was lost.
			current, err := readResource[kubeObject](cleanup, kube, resource)
			if err != nil {
				resultErr = errors.Join(resultErr, fmt.Errorf("locate %s for cleanup: %w", resource, err))
				return
			}
			if current == nil {
				return
			}
			if current.resource() != resource || current.uid() == "" || current.string("metadata", "annotations", recoveryAttemptAnnotation) != name {
				resultErr = errors.Join(resultErr, fmt.Errorf("could not confirm the recovery attempt owns %s for cleanup", resource))
				return
			}
			uid = current.uid()
		}
		resultErr = errors.Join(resultErr, removeRecoveryPod(cleanup, kube, resource, uid))
	}()
	created, err := kube.writeObject(ctx, "create", desired)
	if err != nil {
		return err
	}
	uid = created.uid()
	if uid == "" {
		return fmt.Errorf("%s returned no UID", resource)
	}
	valid := func(object kubeObject) bool {
		return object.uid() == uid && object.value("metadata", "deletionTimestamp") == nil &&
			object.string("metadata", "annotations", recoveryAttemptAnnotation) == name &&
			matchesRecoveryPod(object.object("spec"), desired.object("spec"))
	}
	if !valid(created) {
		return fmt.Errorf("%s differs from the required recovery Pod template", resource)
	}
	read := func(ctx context.Context) (kubeObject, error) {
		current, err := requireObject(ctx, kube, resource)
		if err != nil {
			return nil, err
		}
		if !valid(current) {
			return nil, fmt.Errorf("%s UID or recovery Pod template changed", resource)
		}
		return current, nil
	}
	wait, cancel := context.WithTimeout(ctx, 100*time.Second)
	defer cancel()
	for {
		pod, err := read(wait)
		if err != nil {
			return fmt.Errorf("verify recovery with %s: %w", resource, err)
		}
		if recoveryPodReached(pod, target) {
			if onTarget == nil {
				return nil
			}
			return onTarget(wait, resource, read)
		}
		if phase := pod.string("status", "phase"); phase == "Failed" || phase == "Succeeded" {
			return fmt.Errorf("%s failed before %s; inspect the protected copy or matching PostgreSQL and original key", resource, target)
		}
		if err := pauseObservation(wait); err != nil {
			return fmt.Errorf("wait for %s to reach %s: %w", resource, target, err)
		}
	}
}

func removeRecoveryPod(ctx context.Context, kube kubectl, resource kubeResource, uid string) error {
	if err := kube.deleteCoreObject(ctx, resource, "pods", uid); err != nil {
		return err
	}
	for {
		// A successful delete can leave a terminating Pod until grace expires.
		current, err := readResource[kubeObject](ctx, kube, resource)
		if err != nil {
			return fmt.Errorf("confirm removal of %s: %w", resource, err)
		}
		if current == nil {
			return nil
		}
		if (*current).uid() != uid {
			return fmt.Errorf("%s changed identity during recovery cleanup", resource)
		}
		if err := pauseObservation(ctx); err != nil {
			return fmt.Errorf("confirm removal of %s: %w", resource, err)
		}
	}
}

func recoveryPodReached(pod kubeObject, target string) bool {
	if target == "Succeeded" {
		return pod.string("status", "phase") == "Succeeded"
	}
	if pod.string("status", "phase") != "Running" {
		return false
	}
	conditions, _ := pod.value("status", "conditions").([]any)
	for _, raw := range conditions {
		condition, _ := raw.(map[string]any)
		if condition["type"] == "Ready" && condition["status"] == "True" {
			return true
		}
	}
	return false
}

func matchesRecoveryPod(actual, expected kubeObject) bool {
	if !matchesPodSpec(actual, expected) ||
		!reflect.DeepEqual(actual.value("securityContext"), expected.value("securityContext")) {
		return false
	}
	containers, _ := expected.value("containers").([]any)
	for _, raw := range containers {
		container := kubeObject(raw.(map[string]any))
		current := namedContainer(actual, container.string("name"))
		if lenList(current.value("env")) != 0 || lenList(current.value("volumeDevices")) != 0 {
			return false
		}
	}
	return true
}
