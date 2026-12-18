package k3s

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"time"
)

type requestedDeployment struct {
	resource   kubeResource
	uid        string
	generation float64
	spec       kubeObject
}

func captureDeployment(object kubeObject) (requestedDeployment, error) {
	generation, _ := object.value("metadata", "generation").(float64)
	revision := requestedDeployment{object.resource(), object.uid(), generation, object.object("spec")}
	if revision.uid == "" || generation <= 0 || generation != float64(int64(generation)) ||
		revision.spec.value("replicas") != float64(1) {
		return requestedDeployment{}, fmt.Errorf("%s has no valid admitted one-replica revision", revision.resource)
	}
	return revision, nil
}

func (r requestedDeployment) ready(object kubeObject) (bool, error) {
	if object.uid() != r.uid || object.value("metadata", "generation") != r.generation ||
		!reflect.DeepEqual(object.object("spec"), r.spec) {
		return false, fmt.Errorf("%s changed after apply; inspect its requested revision before retrying", r.resource)
	}
	status := object.object("status")
	return status.value("observedGeneration") == r.generation && status.value("replicas") == float64(1) &&
		status.value("updatedReplicas") == float64(1) && status.value("readyReplicas") == float64(1) &&
		status.value("availableReplicas") == float64(1) &&
		isZeroReplicaCount(status.value("terminatingReplicas")) && isZeroReplicaCount(status.value("unavailableReplicas")), nil
}

func isZeroReplicaCount(value any) bool { return value == nil || value == float64(0) }

func waitForDeployments(ctx context.Context, kube kubectl, revisions []requestedDeployment, timeout time.Duration) error {
	wait, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	pending := make(map[kubeResource]bool, len(revisions))
	deadline := func() error {
		if errors.Is(wait.Err(), context.DeadlineExceeded) {
			var names []string
			for _, revision := range revisions {
				if pending[revision.resource] {
					names = append(names, revision.resource.String())
				}
			}
			return fmt.Errorf("timed out waiting for requested deployments: %s", strings.Join(names, ", "))
		}
		return wait.Err()
	}
	for {
		for _, revision := range revisions {
			pending[revision.resource] = true
		}
		for _, revision := range revisions {
			object, err := requireObject(wait, kube, revision.resource)
			if wait.Err() != nil {
				return deadline()
			}
			if err != nil {
				return err
			}
			ready, err := revision.ready(object)
			if err != nil {
				return err
			}
			if ready && revision.resource == engineDeployment {
				pods, e := listObjects(wait, kube, "pods", engineNamespace, "-l", "app.kubernetes.io/name=execution-engine")
				if e != nil {
					return e
				}
				if len(pods) != 1 || pods[0].string("status", "phase") != "Running" || kube.profile.Nodes[pods[0].string("spec", "nodeName")] == "" || !matchesPodSpec(pods[0].object("spec"), revision.spec.object("template", "spec")) {
					return fmt.Errorf("engine pod does not match guarded deployment")
				}
				if e = guardInventory(wait, kube, false); e != nil {
					return e
				}
			}
			if ready {
				delete(pending, revision.resource)
			}
		}
		if len(pending) == 0 {
			return nil
		}
		if pauseObservation(wait) != nil {
			return deadline()
		}
	}
}

func pauseObservation(ctx context.Context) error {
	timer := time.NewTimer(500 * time.Millisecond)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}
