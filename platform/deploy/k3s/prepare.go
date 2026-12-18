package k3s

import (
	"bytes"
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
)

//go:embed manifests/namespaces.yaml
var namespacesManifest []byte

func prepare(ctx context.Context, kube kubectl) error {
	output, err := kube.run(ctx, bytes.NewReader(namespacesManifest),
		"apply", "--server-side", "--field-manager=loomspan-installer", "-f", "-", "-o", "json", requestTimeoutFlag)
	if err != nil {
		return fmt.Errorf("apply Loomspan namespaces: %w", err)
	}

	// Kubernetes can accept the patch while a namespace is being deleted.
	var applied struct {
		Kind  string
		Items []struct {
			Kind, Handler        string
			Scheduling, Overhead any
			Metadata             struct {
				Name              string
				DeletionTimestamp string
				Labels            map[string]string
			}
		}
	}
	pending := map[string]bool{"loomspan-management": true, "loomspan-engine": true, "loomspan-guard": true}
	if json.Unmarshal(output, &applied) != nil || applied.Kind != "List" || len(applied.Items) != len(pending) {
		return errors.New("kubectl apply did not return both Loomspan namespaces")
	}
	for _, namespace := range applied.Items {
		name := namespace.Metadata.Name
		if name == "loomspan-guard" && pending[name] {
			if namespace.Kind != "RuntimeClass" || namespace.Handler != name || namespace.Scheduling != nil || namespace.Overhead != nil || namespace.Metadata.DeletionTimestamp != "" {
				return errors.New("conflicting RuntimeClass")
			}
			delete(pending, name)
			continue
		}
		if name == "loomspan-guard" || namespace.Kind != "Namespace" || !pending[name] {
			return errors.New("kubectl apply did not return both Loomspan namespaces")
		}
		if namespace.Metadata.DeletionTimestamp != "" {
			return fmt.Errorf("namespace %s is terminating. Wait for deletion to finish before retrying prepare", name)
		}
		if name == "loomspan-engine" && namespace.Metadata.Labels["pod-security.kubernetes.io/enforce"] != "restricted" {
			return fmt.Errorf("namespace %s requires restricted Pod Security enforcement. Verify namespace admission and retry prepare", name)
		}
		delete(pending, name)
	}
	return nil
}
