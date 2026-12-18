package k3s

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"net/netip"
	"reflect"
	"strings"
	"time"
)

func guardRuntime(ctx context.Context, k kubectl) error {
	r, e := requireObject(ctx, k, kubeResource{kind: "runtimeclass", name: engineguard.Handler})
	if e != nil {
		return e
	}
	if r.string("handler") != engineguard.Handler || r.value("scheduling") != nil || r.value("overhead") != nil {
		return errors.New("conflicting loomspan-guard RuntimeClass")
	}
	return nil
}
func guardInventory(ctx context.Context, k kubectl, candidates bool) error {
	p := k.profile
	if err := p.Validate(); err != nil {
		return err
	}
	dns, e := requireObject(ctx, k, kubeResource{kind: "service", name: "kube-dns", namespace: "kube-system"})
	if e != nil {
		return e
	}
	if dns.string("spec", "clusterIP") != p.DNS.String() || dns.string("spec", "selector", "k8s-app") != "kube-dns" {
		return errors.New("approved DNS Service changed")
	}
	ranges, e := listObjects(ctx, k, "servicecidrs.networking.k8s.io", "")
	if e != nil {
		return e
	}
	if len(ranges) != 1 || !reflect.DeepEqual(ranges[0].value("spec", "cidrs"), []any{p.Services.String()}) {
		return errors.New("expected one matching IPv4 Service CIDR")
	}
	if e = guardServices(ctx, k); e != nil {
		return e
	}
	nodes, e := listObjects(ctx, k, "node", "")
	if e != nil {
		return e
	}
	seen := 0
	for _, n := range nodes {
		name := n.string("metadata", "name")
		cidrs, _ := n.value("spec", "podCIDRs").([]any)
		subnet, err := netip.ParsePrefix(n.string("spec", "podCIDR"))
		if err != nil || !reflect.DeepEqual(cidrs, []any{subnet.String()}) || !p.Pods.Contains(subnet.Addr()) || subnet.Bits() < p.Pods.Bits() {
			return fmt.Errorf("node %s: expected IPv4 Pod CIDR", name)
		}
		addresses, _ := n.value("status", "addresses").([]any)
		internal := false
		for _, raw := range addresses {
			a := kubeObject(raw.(map[string]any))
			kind := a.string("type")
			if kind == "InternalIP" || kind == "ExternalIP" {
				addr, _ := netip.ParseAddr(a.string("address"))
				if !p.Protected(addr) {
					return fmt.Errorf("node %s: uncovered address", name)
				}
				internal = internal || kind == "InternalIP"
			}
		}
		if !internal {
			return fmt.Errorf("node %s: missing InternalIP", name)
		}
		uid, selected := p.Nodes[name]
		label := n.string("metadata", "labels", engineguard.Label)
		if !selected && label == "" {
			continue
		}
		ready := false
		conditions, _ := n.value("status", "conditions").([]any)
		for _, raw := range conditions {
			condition := kubeObject(raw.(map[string]any))
			if condition.string("type") == "Ready" && condition.string("status") == "True" {
				ready = true
			}
		}
		if !selected || !ready || uid != n.uid() || n.value("metadata", "deletionTimestamp") != nil || (!candidates || label != "") && label != p.Selector() {
			return fmt.Errorf("node %s: guard eligibility, UID or readiness mismatch", name)
		}
		seen++
	}
	if seen != len(p.Nodes) {
		return errors.New("guard candidate missing from node inventory")
	}
	return nil
}

// Service VIPs are checked at their original (pre-DNAT) addresses.
func guardServices(ctx context.Context, k kubectl) error {
	raw, err := k.run(ctx, nil, "get", "services", "--all-namespaces", "-o", "json", requestTimeoutFlag)
	if err != nil {
		return err
	}
	var list struct {
		Items []struct {
			Metadata struct{ Name, Namespace string }
			Spec     struct {
				ExternalIPs, ClusterIPs, IPFamilies []string
				LoadBalancerIP                      string
				Selector                            map[string]string
				Ports                               []struct {
					Port     int
					Protocol string
				}
			}
			Status struct {
				LoadBalancer struct {
					Ingress []struct{ IP, Hostname string }
				}
			}
		}
	}
	if json.Unmarshal(raw, &list) != nil || len(list.Items) == 0 {
		return errors.New("missing Service inventory")
	}
	for _, svc := range list.Items {
		spec := svc.Spec
		for _, family := range spec.IPFamilies {
			if family != "IPv4" {
				return errors.New("unsupported Service IP family")
			}
		}
		for _, v := range spec.ClusterIPs {
			if v != "None" {
				a, _ := netip.ParseAddr(v)
				if !k.profile.Services.Contains(a) {
					return fmt.Errorf("unexpected Service IP %s", v)
				}
			}
		}
		ips := spec.ExternalIPs
		if spec.LoadBalancerIP != "" {
			ips = append(ips, spec.LoadBalancerIP)
		}
		for _, endpoint := range svc.Status.LoadBalancer.Ingress {
			ips = append(ips, endpoint.IP)
		}
		for _, v := range ips {
			a, e := netip.ParseAddr(v)
			if e != nil || !k.profile.Protected(a) {
				return fmt.Errorf("unverified external address for Service %s/%s", svc.Metadata.Namespace, svc.Metadata.Name)
			}
			if a == k.profile.Ingress {
				for _, port := range spec.Ports {
					if port.Port == 443 && port.Protocol == "TCP" && (svc.Metadata.Namespace != "kube-system" || spec.Selector["app.kubernetes.io/name"] != "traefik") {
						return errors.New("public ingress translation conflict")
					}
				}
			}
		}
	}
	return nil
}

func networkPreflight(ctx context.Context, k kubectl, candidates bool) error {
	if e := guardRuntime(ctx, k); e != nil {
		return e
	}
	if e := guardInventory(ctx, k, candidates); e != nil {
		return e
	}
	for node := range k.profile.Nodes {
		for _, role := range []string{"control", "guarded"} {
			if e := guardProbe(ctx, k, node, role); e != nil {
				return fmt.Errorf("node %s %s probe: %w", node, role, e)
			}
		}
	}
	return guardInventory(ctx, k, candidates)
}
func guardProbe(ctx context.Context, k kubectl, node, role string) (result error) {
	var nonce [12]byte
	rand.Read(nonce[:])
	name := fmt.Sprintf("loomspan-probe-%x", nonce)
	ns := managementNamespace
	p := k.profile
	c := map[string]any{"name": "probe", "image": p.ProbeImage, "args": []any{"--network-probe", name, role, p.Revision(), p.DNS.String(), p.Private.String(), p.NFS.String(), p.PublicHost, strings.Join(p.Exclusions(), ",")},
		"securityContext": map[string]any{"allowPrivilegeEscalation": false, "readOnlyRootFilesystem": true, "capabilities": map[string]any{"drop": []any{"ALL"}}}}
	spec := map[string]any{"nodeName": node, "automountServiceAccountToken": false, "enableServiceLinks": false, "restartPolicy": "Never", "activeDeadlineSeconds": float64(60),
		"dnsPolicy": "None", "dnsConfig": map[string]any{"nameservers": []any{p.DNS.String()}},
		"securityContext": map[string]any{"runAsNonRoot": true, "runAsUser": float64(10001), "seccompProfile": map[string]any{"type": "RuntimeDefault"}}, "containers": []any{c}}
	if role == "guarded" {
		ns = engineNamespace
		spec["runtimeClassName"] = engineguard.Handler
	}
	desired := resourceObject("v1", "Pod", name, ns, kubeObject{"spec": spec})
	matches := func(obj kubeObject) bool {
		return obj.value("metadata", "deletionTimestamp") == nil && matchesPodSpec(obj.object("spec"), spec)
	}
	dry, e := k.writeObject(ctx, "create", desired, "--dry-run=server")
	if e != nil {
		return e
	}
	if !matches(dry) {
		return errors.New("probe admission mismatch")
	}
	created, e := k.writeObject(ctx, "create", desired)
	if e != nil {
		return e
	}
	if created.uid() == "" {
		return errors.New("missing cleanup UID")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		result = errors.Join(result, k.deleteCoreObject(cleanup, desired.resource(), "pods", created.uid()))
	}()
	wait, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	for pod := created; ; {
		if pod.uid() != created.uid() || !matches(pod) {
			return errors.New("probe identity or admission changed")
		}
		phase := pod.string("status", "phase")
		if phase == "Succeeded" || phase == "Failed" {
			statuses, _ := pod.value("status", "containerStatuses").([]any)
			if len(statuses) == 1 {
				status := kubeObject(statuses[0].(map[string]any))
				message := status.string("state", "terminated", "message")
				if status.string("name") == "probe" && phase == "Succeeded" && message == name {
					return nil
				}
				switch message {
				case "revision", "private", "NFS", "DNS", "public HTTPS":
					return fmt.Errorf("%s check failed", message)
				}
			}
			return errors.New("missing or stale probe result")
		}
		if e = pauseObservation(wait); e != nil {
			return fmt.Errorf("sandbox startup: %w", e)
		}
		pod, e = requireObject(wait, k, desired.resource())
		if e != nil {
			return e
		}
	}
}
