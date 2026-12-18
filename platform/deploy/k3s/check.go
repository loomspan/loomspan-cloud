package k3s

import (
	"context"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

type checkStatus string

const (
	verified   checkStatus = "verified"
	missing    checkStatus = "missing"
	unverified checkStatus = "unverified"
)

type observation struct {
	status         checkStatus
	name, resource string
	detail         string
}

func check(ctx context.Context, kube kubectl, issuer string, out io.Writer) int {
	blocked := false
	for _, item := range inspectCluster(ctx, kube, issuer) {
		fmt.Fprintf(out, "%s  %s (%s) — %s\n", item.status, item.name, item.resource, item.detail)
		blocked = blocked || item.status != verified
	}
	if err := guardRuntime(ctx, kube); err != nil {
		status := unverified
		if strings.HasSuffix(err.Error(), " is missing") {
			status = missing
		}
		fmt.Fprintln(out, string(status)+"  Guard RuntimeClass", err)
		blocked = true
	} else {
		fmt.Fprintln(out, "verified  Guard RuntimeClass")
	}
	if err := guardInventory(ctx, kube, true); err != nil {
		fmt.Fprintln(out, "unverified  IPv4 inventory", err)
		blocked = true
	} else {
		fmt.Fprintln(out, "verified  IPv4 inventory")
	}
	fmt.Fprintln(out, "unverified  Live firewall and public connectivity require verify-nodes.")
	fmt.Fprintln(out, "unverified  Cross-node RWX locking and atomic rename — requires a live two-node probe.")
	fmt.Fprintln(out, "unverified  End-to-end ingress — validate DNS, routing, body limits, timeouts and streaming across all hops.")
	fmt.Fprintln(out, "unverified  Node and storage behavior — validate NFSv4.1, encryption, CSI mounts, IPv4 share access and NetworkPolicy enforcement.")
	fmt.Fprintln(out, "unverified  Certificate issuance — validate the trust bundle, DNS and URI SANs, and client and server TLS usages.")
	fmt.Fprintln(out, "Provide the ingress TLS and database Secrets after prepare. They are installation inputs.")
	if blocked {
		return 1
	}
	return 0
}

// inspectCluster reads the current cluster profile without requiring installation
// namespaces or inputs. Initialize can use the same observations on every run.
func inspectCluster(ctx context.Context, kube kubectl, issuer string) []observation {
	return []observation{
		inspectResource(ctx, kube, "Traefik deployment", kubeResource{kind: "deployment", name: "traefik", namespace: "kube-system"}, checkTraefik),
		inspectResource(ctx, kube, "Traefik route timeouts", kubeResource{kind: "crd", name: "ingressroutes.traefik.io"}, checkRouteTimeouts),
		inspectResource(ctx, kube, "Longhorn CSI driver", kubeResource{kind: "csidriver", name: "driver.longhorn.io"}, checkExistence),
		inspectResource(ctx, kube, "Longhorn Volume API", kubeResource{kind: "crd", name: "volumes.longhorn.io"}, checkExistence),
		inspectResource(ctx, kube, "Longhorn manager", kubeResource{kind: "daemonset", name: "longhorn-manager", namespace: "longhorn-system"}, checkLonghorn),
		inspectResource(ctx, kube, "cert-manager Certificate API", kubeResource{kind: "crd", name: "certificates.cert-manager.io"}, checkCertificateAPI),
		inspectResource(ctx, kube, "cert-manager ClusterIssuer "+issuer, kubeResource{kind: "clusterissuer", name: issuer}, checkIssuer),
	}
}

// A validator returns an empty detail when the required capability is present.
func inspectResource[T any](ctx context.Context, kube kubectl, label string, resource kubeResource, validate func(*T) string) observation {
	result := observation{name: label, resource: resource.String()}
	obj, err := readResource[T](ctx, kube, resource)
	switch {
	case err != nil:
		result.status, result.detail = unverified, err.Error()
	case obj == nil:
		result.status, result.detail = missing, "resource not found"
	default:
		if problem := validate(obj); problem != "" {
			result.status, result.detail = missing, problem
		} else {
			result.status, result.detail = verified, "required API evidence found"
		}
	}
	return result
}

func checkExistence(*struct{}) string {
	return ""
}

type clusterWorkload struct {
	Spec struct {
		Template struct {
			Spec struct {
				Containers []clusterContainer
			}
		}
	}
	Status struct {
		AvailableReplicas int
		NumberReady       int
	}
}

type clusterContainer struct {
	Name, Image string
	Args        []string
}

func (w *clusterWorkload) namedContainer(name string) *clusterContainer {
	var match *clusterContainer
	for index := range w.Spec.Template.Spec.Containers {
		container := &w.Spec.Template.Spec.Containers[index]
		if container.Name == name {
			if match != nil {
				return nil
			}
			match = container
		}
	}
	return match
}

func checkTraefik(workload *clusterWorkload) string {
	container := workload.namedContainer("traefik")
	switch {
	case container == nil:
		return "requires exactly one container named traefik"
	case !imageVersionAtLeast(container.Image, [3]uint64{3, 8, 0}):
		return "requires a stable image tag at version 3.8.0 or newer"
	case workload.Status.AvailableReplicas < 1:
		return "no available replica"
	}

	websecure, provider := false, false
	for _, arg := range container.Args {
		key, value, assigned := strings.Cut(strings.ToLower(arg), "=")
		switch key {
		case "--entrypoints.websecure.address":
			websecure = strings.TrimSpace(value) != ""
		case "--providers.kubernetescrd":
			provider = !assigned || value == "true"
		case "--entrypoints.websecure.http.middlewares":
			return "remove inherited middleware from the websecure entrypoint"
		}
	}
	if !websecure {
		return "configure a websecure entrypoint address"
	}
	if !provider {
		return "enable the Kubernetes CRD provider"
	}
	return ""
}

func checkLonghorn(workload *clusterWorkload) string {
	container := workload.namedContainer("longhorn-manager")
	switch {
	case container == nil:
		return "requires exactly one container named longhorn-manager"
	case !imageVersionAtLeast(container.Image, [3]uint64{1, 13, 0}):
		return "requires a stable image tag at version 1.13.0 or newer"
	case workload.Status.NumberReady < 1:
		return "no ready instance"
	}
	return ""
}

var stableImageTag = regexp.MustCompile(`(?i):v?([0-9]+)\.([0-9]+)\.([0-9]+)(?:@sha256:[a-f0-9]+)?$`)

func imageVersionAtLeast(image string, minimum [3]uint64) bool {
	match := stableImageTag.FindStringSubmatch(image)
	if match == nil {
		return false
	}
	var version [3]uint64
	for index, number := range match[1:] {
		value, err := strconv.ParseUint(number, 10, 64)
		if err != nil {
			return false
		}
		version[index] = value
	}
	for index, value := range version {
		if value != minimum[index] {
			return value > minimum[index]
		}
	}
	return true
}

type clusterCRD struct {
	Spec struct {
		Versions []struct {
			Name   string
			Served bool
			Schema struct {
				OpenAPIV3Schema schemaProperty
			}
		}
	}
}

type schemaProperty struct {
	Properties map[string]schemaProperty
	Items      *schemaProperty
}

func checkRouteTimeouts(crd *clusterCRD) string {
	for _, version := range crd.Spec.Versions {
		if version.Name != "v1alpha1" || !version.Served {
			continue
		}
		routes := version.Schema.OpenAPIV3Schema.Properties["spec"].Properties["routes"].Items
		if routes != nil {
			timeouts := routes.Properties["respondingTimeouts"].Properties
			_, read := timeouts["readTimeout"]
			_, write := timeouts["writeTimeout"]
			if read && write {
				return ""
			}
		}
		return "IngressRoute spec.routes[].respondingTimeouts must support readTimeout and writeTimeout"
	}
	return "Traefik must serve IngressRoute v1alpha1"
}

func checkCertificateAPI(crd *clusterCRD) string {
	for _, version := range crd.Spec.Versions {
		if version.Name == "v1" && version.Served {
			return ""
		}
	}
	return "cert-manager must serve Certificate v1"
}

type clusterIssuer struct {
	Metadata struct {
		Generation int64
	}
	Status struct {
		Conditions []struct {
			Type, Status       string
			ObservedGeneration *int64
		}
	}
}

func checkIssuer(issuer *clusterIssuer) string {
	for _, condition := range issuer.Status.Conditions {
		if condition.Type != "Ready" || condition.Status != "True" {
			continue
		}
		if condition.ObservedGeneration != nil && *condition.ObservedGeneration != issuer.Metadata.Generation {
			return "Ready condition observed generation does not match the current ClusterIssuer generation"
		}
		return ""
	}
	return "requires a Ready=True condition"
}
