package k3s

import (
	"bytes"
	"context"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

//go:embed manifests/*.yaml
var installerManifests embed.FS

type kubeObject map[string]any

func (o kubeObject) value(path ...string) any {
	var value any = map[string]any(o)
	for _, key := range path {
		m, _ := value.(map[string]any)
		value = m[key]
	}
	return value
}

func (o kubeObject) string(path ...string) string {
	result, _ := o.value(path...).(string)
	return result
}

func (o kubeObject) object(path ...string) kubeObject {
	result, _ := o.value(path...).(map[string]any)
	return result
}

func (o kubeObject) uid() string { return o.string("metadata", "uid") }

func (o kubeObject) resource() kubeResource {
	kind := strings.ToLower(o.string("kind"))
	switch kind {
	case "persistentvolume":
		kind = "pv"
	case "persistentvolumeclaim":
		kind = "pvc"
	}
	return kubeResource{kind: kind, name: o.string("metadata", "name"), namespace: o.string("metadata", "namespace")}
}

func resourceObject(apiVersion, kind, name, namespace string, fields kubeObject) kubeObject {
	meta := map[string]any{"name": name}
	if namespace != "" {
		meta["namespace"] = namespace
	}
	fields["apiVersion"], fields["kind"], fields["metadata"] = apiVersion, kind, meta
	return fields
}

func renderManifest(name string, substitutes ...string) ([]kubeObject, error) {
	raw, err := installerManifests.ReadFile("manifests/" + name + ".yaml")
	if err != nil {
		return nil, err
	}
	decoder := yaml.NewDecoder(strings.NewReader(strings.NewReplacer(substitutes...).Replace(string(raw))))
	var results []kubeObject
	for {
		var object map[string]any
		err := decoder.Decode(&object)
		if errors.Is(err, io.EOF) {
			return results, nil
		}
		if err != nil || object == nil {
			return nil, fmt.Errorf("invalid installer manifest %s", name)
		}
		normalized, err := json.Marshal(object)
		if err != nil || json.Unmarshal(normalized, &object) != nil {
			return nil, fmt.Errorf("invalid installer manifest %s", name)
		}
		results = append(results, object)
	}
}

// Kubernetes adds defaults, labels and controller status. Array cardinality is
// significant for managed manifests, including mounts, containers and SANs.
func hasFields(actual, expected any) bool {
	switch want := expected.(type) {
	case map[string]any:
		got, ok := actual.(map[string]any)
		if !ok {
			return false
		}
		for k, v := range want {
			if !hasFields(got[k], v) {
				return false
			}
		}
		return true
	case []any:
		got, ok := actual.([]any)
		if !ok || len(got) != len(want) {
			return false
		}
		for i, v := range want {
			if !hasFields(got[i], v) {
				return false
			}
		}
		return true
	default:
		return reflect.DeepEqual(actual, expected)
	}
}

func getObject(ctx context.Context, kube kubectl, r kubeResource) (kubeObject, error) {
	obj, err := readResource[kubeObject](ctx, kube, r)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", r, err)
	}
	if obj == nil {
		return nil, nil
	}
	if (*obj).string("metadata", "name") != r.name ||
		(*obj).string("metadata", "namespace") != r.namespace ||
		(*obj).uid() == "" || (*obj).value("metadata", "deletionTimestamp") != nil {
		return nil, recoveryFault(r.String(), "expected a live resource with the requested identity")
	}
	return *obj, nil
}

func requireObject(ctx context.Context, kube kubectl, r kubeResource) (kubeObject, error) {
	obj, err := getObject(ctx, kube, r)
	if err == nil && obj == nil {
		err = fmt.Errorf("%s is missing", r)
	}
	return obj, err
}

func listObjects(ctx context.Context, kube kubectl, kind, namespace string, options ...string) ([]kubeObject, error) {
	args := []string{"get", kind, "-o", "json", requestTimeoutFlag}
	if namespace != "" {
		args = append(args, "-n", namespace)
	}
	output, err := kube.run(ctx, nil, append(args, options...)...)
	if err != nil {
		return nil, fmt.Errorf("list %s: %w", kind, err)
	}
	var list struct{ Items []kubeObject }
	if json.Unmarshal(output, &list) != nil || list.Items == nil {
		return nil, fmt.Errorf("kubectl returned invalid %s list", kind)
	}
	for _, item := range list.Items {
		if !validResourceName(item.string("metadata", "name")) || item.string("metadata", "namespace") != namespace {
			return nil, fmt.Errorf("kubectl returned an invalid resource in the %s list", kind)
		}
	}
	return list.Items, nil
}

func (k kubectl) writeObject(ctx context.Context, verb string, object kubeObject, extra ...string) (kubeObject, error) {
	raw, err := json.Marshal(object)
	if err != nil {
		return nil, fmt.Errorf("encode %s", object.resource())
	}
	args := append([]string{verb, "-f", "-", "-o", "json", requestTimeoutFlag}, extra...)
	output, err := k.run(ctx, bytes.NewReader(raw), args...)
	clear(raw)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", verb, object.resource(), err)
	}
	var result kubeObject
	if json.Unmarshal(output, &result) != nil || result.resource() != object.resource() {
		return nil, fmt.Errorf("%s %s returned invalid resource JSON", verb, object.resource())
	}
	return result, nil
}

func (k kubectl) deleteCoreObject(ctx context.Context, r kubeResource, plural, uid string) error {
	body, err := json.Marshal(map[string]any{
		"apiVersion": "v1", "kind": "DeleteOptions", "preconditions": map[string]string{"uid": uid},
	})
	if err != nil {
		return fmt.Errorf("encode cleanup precondition for %s: %w", r, err)
	}
	path := "/api/v1/namespaces/" + r.namespace + "/" + plural + "/" + r.name
	if _, err := k.run(ctx, bytes.NewReader(body), "delete", "--raw", path, "-f", "-", requestTimeoutFlag); err != nil {
		return fmt.Errorf("clean up %s: %w", r, err)
	}
	return nil
}

func (k kubectl) waitFor(ctx context.Context, r kubeResource, condition string, timeout time.Duration) error {
	args := []string{"wait", "--for=" + condition, "--timeout=" + timeout.String(), r.kind + "/" + r.name}
	if r.namespace != "" {
		args = append(args, "-n", r.namespace)
	}
	_, err := k.runWithin(ctx, timeout+15*time.Second, nil, args...)
	if err != nil {
		return fmt.Errorf("wait for %s (%s): %w", r, condition, err)
	}
	return nil
}
