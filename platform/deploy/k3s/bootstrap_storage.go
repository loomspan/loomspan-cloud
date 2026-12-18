package k3s

import (
	"context"
	"fmt"
	"math"
	"net/netip"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"time"
)

type storageLayout struct {
	class, claim, accessMode, longhornMode string
}

var (
	historyStorage     = storageLayout{"loomspan-encrypted-history-rwo", "loomspan-history", "ReadWriteOnce", "rwo"}
	sharedStorage      = storageLayout{"loomspan-encrypted-rwx", "loomspan-data", "ReadWriteMany", "rwx"}
	historyJobResource = kubeResource{kind: "job", namespace: managementNamespace, name: "loomspan-history-bootstrap"}
	sharedJobResource  = kubeResource{kind: "job", namespace: managementNamespace, name: "loomspan-storage-bootstrap"}
	keepaliveResource  = kubeResource{kind: "deployment", namespace: managementNamespace, name: "loomspan-storage-keepalive"}
	tracePVResource    = kubeResource{kind: "pv", name: "loomspan-engine-traces"}
	traceClaimResource = kubeResource{kind: "pvc", namespace: engineNamespace, name: "loomspan-engine-traces"}
)

func (s storageLayout) classResource() kubeResource {
	return kubeResource{kind: "storageclass", name: s.class}
}

func (s storageLayout) claimResource() kubeResource {
	return kubeResource{kind: "pvc", namespace: managementNamespace, name: s.claim}
}

type storageBinding struct {
	ClaimUID, PVName, PVUID, Handle, VolumeUID, Capacity string
}

func (b storageBinding) facts() map[string]string {
	return map[string]string{
		"claimUID": b.ClaimUID, "pvName": b.PVName, "pvUID": b.PVUID,
		"volumeHandle": b.Handle, "volumeUID": b.VolumeUID, "capacity": b.Capacity,
	}
}

func (b bootstrapRun) ensureStorage(ctx context.Context, layout storageLayout, manifest, capacity, stage string, restored restoredVolume) (storageBinding, error) {
	var binding storageBinding
	var pv kubeObject
	prebind := ""
	var err error
	if restored.Handle != "" {
		pv, err = recoveryPVManifest(layout, restored)
		if err != nil {
			return binding, err
		}
		prebind = "volumeName: " + pv.resource().name
	}
	objects, err := renderManifest(manifest, "__CAPACITY__", "'"+capacity+"'", "__RECOVERY_BINDING__", prebind)
	if err != nil {
		return binding, err
	}
	if _, err := b.ensureManifest(ctx, objects[0], matchesStorageClass); err != nil {
		return binding, err
	}
	if pv != nil {
		currentClaim, err := getObject(ctx, b.kube, layout.claimResource())
		if err != nil {
			return binding, err
		}
		pv, err = b.ensureManifest(ctx, pv, func(got, want kubeObject) bool {
			return matchesRecoveryPV(got, want) && matchesRecoveryClaimRef(got, currentClaim, b.state.uid)
		})
		if err != nil {
			return binding, err
		}
	}
	claim, err := b.ensureManifest(ctx, objects[1], matchesClaim)
	if err != nil {
		return binding, err
	}
	claim, err = b.boundClaim(ctx, claim, objects[1])
	if err != nil {
		return binding, err
	}
	binding, err = readLonghornBinding(ctx, b.kube, claim, layout)
	if err != nil {
		return binding, err
	}
	if pv != nil && (binding.PVUID != pv.uid() || binding.Handle != restored.Handle ||
		binding.VolumeUID != restored.UID || quantityBytes(binding.Capacity) != quantityBytes(restored.Capacity)) {
		return binding, recoveryFault(pv.resource().String(), "binding does not use the recorded restored volume")
	}
	return binding, b.pin(ctx, stage, binding.facts())
}

func recoveryPVManifest(layout storageLayout, restored restoredVolume) (kubeObject, error) {
	manifest := "recovered-volume"
	if layout == historyStorage {
		manifest = "history-recovered-volume"
	}
	objects, err := renderManifest(manifest, "__CAPACITY__", "'"+restored.Capacity+"'", "__RECOVERED_VOLUME__", "'"+restored.Handle+"'")
	if err != nil {
		return nil, err
	}
	return objects[0], nil
}

func matchesRecoveryPV(got, want kubeObject) bool {
	spec, expected := got.object("spec"), want.object("spec")
	if quantityBytes(spec.string("capacity", "storage")) != quantityBytes(expected.string("capacity", "storage")) ||
		spec.string("claimRef", "name") != expected.string("claimRef", "name") ||
		spec.string("claimRef", "namespace") != expected.string("claimRef", "namespace") ||
		spec.value("nodeAffinity") != nil || lenList(spec.value("mountOptions")) != 0 {
		return false
	}
	for _, field := range []string{"accessModes", "volumeMode", "persistentVolumeReclaimPolicy", "storageClassName"} {
		if !reflect.DeepEqual(spec.value(field), expected.value(field)) {
			return false
		}
	}
	csi, expectedCSI := spec.object("csi"), expected.object("csi")
	if csi.value("readOnly") == false {
		for key, value := range expectedCSI {
			if !reflect.DeepEqual(csi[key], value) {
				return false
			}
		}
		return len(csi) == len(expectedCSI)+1
	}
	return reflect.DeepEqual(csi, expectedCSI)
}

func matchesRecoveryClaimRef(pv, claim kubeObject, owner string) bool {
	claimUID := pv.string("spec", "claimRef", "uid")
	if claim == nil {
		return claimUID == "" && pv.string("status", "phase") != "Bound"
	}
	return claim.uid() != "" && claim.string("metadata", "annotations", bootstrapAnnotation) == owner &&
		claim.string("spec", "volumeName") == pv.resource().name &&
		(claimUID == claim.uid() || claimUID == "" && claim.string("status", "phase") != "Bound")
}

func matchesStorageClass(got, want kubeObject) bool {
	return got.string("provisioner") == want.string("provisioner") &&
		got.string("reclaimPolicy") == "Retain" && got.string("volumeBindingMode") == "Immediate" &&
		reflect.DeepEqual(got.value("parameters"), want.value("parameters")) && lenList(got.value("mountOptions")) == 0
}

func lenList(value any) int {
	list, _ := value.([]any)
	return len(list)
}

func quantityBytes(quantity string) int64 {
	multiplier := int64(1)
	// Kubernetes can serialize a whole-byte DecimalSI request with a suffix,
	// even when the installer submitted a plain byte count from Longhorn.
	for _, unit := range []struct {
		suffix     string
		multiplier int64
	}{
		{"Ki", 1 << 10}, {"Mi", 1 << 20}, {"Gi", 1 << 30}, {"Ti", 1 << 40}, {"Pi", 1 << 50}, {"Ei", 1 << 60},
		{"k", 1e3}, {"M", 1e6}, {"G", 1e9}, {"T", 1e12}, {"P", 1e15}, {"E", 1e18},
	} {
		if base, ok := strings.CutSuffix(quantity, unit.suffix); ok {
			quantity, multiplier = base, unit.multiplier
			break
		}
	}
	value, err := strconv.ParseInt(quantity, 10, 64)
	if err != nil || value <= 0 || value > math.MaxInt64/multiplier {
		return 0
	}
	return value * multiplier
}

func matchesClaim(got, want kubeObject) bool {
	spec, expected := got.object("spec"), want.object("spec")
	requested := quantityBytes(spec.string("resources", "requests", "storage"))
	volumeName := expected.string("volumeName")
	return requested > 0 && requested == quantityBytes(expected.string("resources", "requests", "storage")) &&
		spec.value("storageClassName") == expected.value("storageClassName") &&
		spec.string("volumeMode") == "Filesystem" &&
		reflect.DeepEqual(spec.value("accessModes"), expected.value("accessModes")) &&
		spec.value("selector") == nil && spec.value("dataSource") == nil && spec.value("dataSourceRef") == nil &&
		(volumeName == "" || spec.string("volumeName") == volumeName)
}

func (b bootstrapRun) boundClaim(ctx context.Context, claim, desired kubeObject) (kubeObject, error) {
	r := desired.resource()
	if claim.string("status", "phase") == "Lost" {
		return nil, recoveryFault(r.String(), "claim binding is lost")
	}
	if claim.string("status", "phase") != "Bound" {
		if b.state.record.Complete {
			return nil, recoveryFault(r.String(), "recorded claim is no longer bound")
		}
		if err := b.kube.waitFor(ctx, r, "jsonpath={.status.phase}=Bound", 180*time.Second); err != nil {
			return nil, err
		}
	}
	got, err := requireObject(ctx, b.kube, r)
	if err != nil {
		return nil, err
	}
	if got.uid() != claim.uid() || !matchesClaim(got, desired) || got.string("status", "phase") != "Bound" ||
		!validResourceName(got.string("spec", "volumeName")) {
		return nil, recoveryFault(r.String(), "expected the original bound filesystem claim")
	}
	return got, nil
}

func validResourceName(name string) bool {
	return len(name) <= 253 && objectName.MatchString(name)
}

func readLonghornBinding(ctx context.Context, kube kubectl, claim kubeObject, layout storageLayout) (storageBinding, error) {
	var binding storageBinding
	pvName := claim.string("spec", "volumeName")
	r := kubeResource{kind: "pv", name: pvName}
	pv, err := requireObject(ctx, kube, r)
	if err != nil {
		return binding, err
	}
	spec := pv.object("spec")
	csi := spec.object("csi")
	handle := csi.string("volumeHandle")
	capacity := spec.string("capacity", "storage")
	if pv.string("status", "phase") != "Bound" || !matchesPVClaim(spec, claim) ||
		spec.string("storageClassName") != layout.class || csi.string("driver") != "driver.longhorn.io" ||
		csi.string("fsType") != "ext4" || !validResourceName(handle) || csi.value("readOnly") == true ||
		quantityBytes(capacity) == 0 || quantityBytes(capacity) < quantityBytes(claim.string("spec", "resources", "requests", "storage")) {
		return binding, recoveryFault(r.String(), "expected a retained Longhorn filesystem bound to the recorded claim")
	}
	for _, reference := range []string{"nodeStageSecretRef", "nodePublishSecretRef", "nodeExpandSecretRef"} {
		if csi.string(reference, "name") != passphraseResource.name || csi.string(reference, "namespace") != managementNamespace {
			return binding, recoveryFault(r.String(), "expected the node-side Longhorn passphrase references")
		}
	}
	volumeResource := kubeResource{kind: "volumes.longhorn.io", namespace: longhornNamespace, name: handle}
	volume, err := requireObject(ctx, kube, volumeResource)
	if err != nil {
		return binding, err
	}
	if volume.value("spec", "encrypted") != true || volume.value("spec", "migratable") == true ||
		volume.string("spec", "accessMode") != layout.longhornMode {
		return binding, recoveryFault(volumeResource.String(), "expected a regular encrypted "+layout.longhornMode+" volume")
	}
	return storageBinding{ClaimUID: claim.uid(), PVName: pvName, PVUID: pv.uid(), Handle: handle, VolumeUID: volume.uid(), Capacity: capacity}, nil
}

func matchesPVClaim(spec, claim kubeObject) bool {
	return spec.string("persistentVolumeReclaimPolicy") == "Retain" &&
		spec.string("volumeMode") == "Filesystem" &&
		reflect.DeepEqual(spec.value("accessModes"), claim.value("spec", "accessModes")) &&
		spec.string("claimRef", "name") == claim.string("metadata", "name") &&
		spec.string("claimRef", "namespace") == claim.string("metadata", "namespace") &&
		spec.string("claimRef", "uid") == claim.uid()
}

func (b bootstrapRun) ensureJob(ctx context.Context, manifest string, substitutions ...string) error {
	objects, err := renderManifest(manifest, substitutions...)
	if err != nil {
		return err
	}
	want := objects[0]
	if b.state.record.Complete {
		return b.skipRecorded(ctx, want.resource())
	}
	job, err := b.ensureManifest(ctx, want, matchesBootstrapWorkload)
	if err != nil {
		return err
	}
	r := want.resource()
	if jobCondition(job, "Failed") {
		return recoveryFault(r.String(), "initializer Job failed; verify its durable filesystem")
	}
	var waitErr error
	if !jobCondition(job, "Complete") {
		waitErr = b.kube.waitFor(ctx, r, "condition=Complete", 320*time.Second)
		if waitErr != nil && ctx.Err() != nil {
			return waitErr
		}
	}
	// A Job that fails during the wait cannot meet condition=Complete. Read
	// its final state to identify a failure that needs durable recovery.
	finished, err := getObject(ctx, b.kube, r)
	if err != nil {
		return err
	}
	if finished == nil || finished.uid() != job.uid() || !matchesBootstrapWorkload(finished, want) {
		return recoveryFault(r.String(), "recorded initializer Job is missing or changed")
	}
	if jobCondition(finished, "Failed") {
		return recoveryFault(r.String(), "initializer Job failed; verify its durable filesystem")
	}
	if waitErr != nil {
		return waitErr
	}
	if !jobCondition(finished, "Complete") {
		return recoveryFault(r.String(), "could not verify successful completion of the recorded initializer Job")
	}
	return nil
}

func jobCondition(job kubeObject, name string) bool {
	conditions, _ := job.value("status", "conditions").([]any)
	for _, value := range conditions {
		condition, _ := value.(map[string]any)
		if condition["type"] == name && condition["status"] == "True" {
			return true
		}
	}
	return false
}

func matchesBootstrapWorkload(got, want kubeObject) bool {
	if !hasFields(got.value("spec"), want.value("spec")) {
		return false
	}
	return matchesPodSpec(got.object("spec", "template", "spec"), want.object("spec", "template", "spec"))
}

func matchesPodSpec(actual, expected kubeObject) bool {
	if !hasFields(map[string]any(actual), map[string]any(expected)) {
		return false
	}
	if actual.value("runtimeClassName") != expected.value("runtimeClassName") {
		return false
	}
	if expected.value("runtimeClassName") != nil && (!reflect.DeepEqual(actual.value("dnsConfig"), expected.value("dnsConfig")) || !reflect.DeepEqual(actual.value("nodeSelector"), expected.value("nodeSelector"))) {
		return false
	}
	if actual.value("hostNetwork") == true || actual.value("hostPID") == true || actual.value("hostIPC") == true ||
		lenList(actual.value("initContainers")) != 0 || lenList(actual.value("ephemeralContainers")) != 0 {
		return false
	}
	containers, _ := actual.value("containers").([]any)
	expectedContainers, _ := expected.value("containers").([]any)
	if len(containers) != len(expectedContainers) {
		return false
	}
	for i, item := range containers {
		config, _ := item.(map[string]any)
		expectedConfig, _ := expectedContainers[i].(map[string]any)
		current, expected := kubeObject(config), kubeObject(expectedConfig)
		if current.value("lifecycle") != nil || !reflect.DeepEqual(current.value("env"), expected.value("env")) || current.value("securityContext", "privileged") == true || lenList(current.value("envFrom")) != 0 ||
			!reflect.DeepEqual(current.value("securityContext", "capabilities", "add"),
				expected.value("securityContext", "capabilities", "add")) ||
			lenList(current.value("command")) != lenList(expected.value("command")) ||
			lenList(current.value("args")) != lenList(expected.value("args")) {
			return false
		}
		for _, field := range []string{"runAsUser", "runAsGroup", "runAsNonRoot", "seccompProfile"} {
			if !reflect.DeepEqual(current.value("securityContext", field), expected.value("securityContext", field)) {
				return false
			}
		}
		mounts, _ := current.value("volumeMounts").([]any)
		expectedMounts, _ := expected.value("volumeMounts").([]any)
		if len(mounts) != len(expectedMounts) {
			return false
		}
		for j, raw := range mounts {
			mount := kubeObject(raw.(map[string]any))
			wanted := kubeObject(expectedMounts[j].(map[string]any))
			propagation := mount.string("mountPropagation")
			if mount.string("subPath") != wanted.string("subPath") ||
				mount.string("subPathExpr") != wanted.string("subPathExpr") ||
				(propagation != wanted.string("mountPropagation") && !(propagation == "None" && wanted.string("mountPropagation") == "")) ||
				(mount.value("readOnly") == true) != (wanted.value("readOnly") == true) {
				return false
			}
		}
	}
	volumes, _ := actual.value("volumes").([]any)
	expectedVolumes, _ := expected.value("volumes").([]any)
	if len(volumes) != len(expectedVolumes) {
		return false
	}
	for i, raw := range volumes {
		volume := kubeObject(raw.(map[string]any))
		wanted := kubeObject(expectedVolumes[i].(map[string]any))
		if (volume.value("persistentVolumeClaim", "readOnly") == true) != (wanted.value("persistentVolumeClaim", "readOnly") == true) ||
			(volume.value("secret", "optional") == true) != (wanted.value("secret", "optional") == true) {
			return false
		}
	}
	return true
}

type shareEndpoint struct {
	Host, Path, ServiceUID string
}

func (b bootstrapRun) ensureShare(ctx context.Context, image, handle string) (shareEndpoint, error) {
	var endpoint shareEndpoint
	objects, err := renderManifest("storage-keepalive", "__IMAGE__", "'"+image+"'")
	if err != nil {
		return endpoint, err
	}
	keepalive, err := b.ensureManifest(ctx, objects[0], matchesBootstrapWorkload)
	if err != nil {
		return endpoint, err
	}
	if !keepaliveReady(keepalive) {
		args := []string{"rollout", "status", "deployment/" + keepaliveResource.name, "-n", managementNamespace, "--timeout=180s"}
		if _, err := b.kube.runWithin(ctx, 195*time.Second, nil, args...); err != nil {
			return endpoint, fmt.Errorf("wait for %s: %w", keepaliveResource, err)
		}
	}
	live, err := requireObject(ctx, b.kube, keepaliveResource)
	if err != nil {
		return endpoint, err
	}
	if live.uid() != keepalive.uid() || !matchesBootstrapWorkload(live, objects[0]) || !keepaliveReady(live) {
		return endpoint, recoveryFault(keepaliveResource.String(), "expected the recorded Ready storage keepalive")
	}
	endpoint, err = readShareEndpoint(ctx, b.kube, handle)
	if err != nil {
		return endpoint, err
	}
	return endpoint, b.pin(ctx, "NFS share", map[string]string{"host": endpoint.Host, "path": endpoint.Path, "serviceUID": endpoint.ServiceUID})
}

func keepaliveReady(object kubeObject) bool {
	generation, _ := object.value("metadata", "generation").(float64)
	return generation > 0 && object.value("status", "observedGeneration") == generation &&
		object.value("status", "availableReplicas") == float64(1) &&
		object.value("status", "updatedReplicas") == float64(1)
}

func readShareEndpoint(ctx context.Context, kube kubectl, handle string) (shareEndpoint, error) {
	var endpoint shareEndpoint
	r := kubeResource{kind: "volumes.longhorn.io", namespace: longhornNamespace, name: handle}
	volume, err := requireObject(ctx, kube, r)
	if err != nil {
		return endpoint, err
	}
	share, err := url.Parse(volume.string("status", "shareEndpoint"))
	if err != nil {
		return endpoint, recoveryFault(r.String(), "invalid NFS share endpoint")
	}
	ip, err := netip.ParseAddr(share.Host)
	if err != nil || !ip.Is4() || share.Scheme != "nfs" || share.Path != "/"+handle ||
		share.User != nil || share.RawQuery != "" || share.ForceQuery || share.Fragment != "" || share.RawPath != "" {
		return endpoint, recoveryFault(r.String(), "expected a regular IPv4 NFS share endpoint")
	}
	serviceResource := kubeResource{kind: "service", namespace: longhornNamespace, name: handle}
	service, err := requireObject(ctx, kube, serviceResource)
	if err != nil {
		return endpoint, err
	}
	ports, _ := service.value("spec", "ports").([]any)
	nfsPorts := 0
	for _, item := range ports {
		port, _ := item.(map[string]any)
		if port["port"] == float64(2049) && port["protocol"] == "TCP" {
			nfsPorts++
		}
	}
	if service.string("spec", "type") != "ClusterIP" || service.string("spec", "clusterIP") != share.Host || nfsPorts != 1 {
		return endpoint, recoveryFault(serviceResource.String(), "expected the NFS ClusterIP Service on TCP/2049")
	}
	return shareEndpoint{Host: share.Host, Path: share.Path + "/engine-traces", ServiceUID: service.uid()}, nil
}

func (b bootstrapRun) ensureProjection(ctx context.Context, share shareEndpoint, capacity string) error {
	objects, err := renderManifest("trace-projection", "__CAPACITY__", "'"+capacity+"'",
		"__SHARE_HOST__", "'"+share.Host+"'", "__SHARE_PATH__", "'"+share.Path+"'")
	if err != nil {
		return err
	}
	pv, err := b.ensureManifest(ctx, objects[0], matchesTracePV)
	if err != nil {
		return err
	}
	claim, err := b.ensureManifest(ctx, objects[1], matchesClaim)
	if err != nil {
		return err
	}
	claim, err = b.boundClaim(ctx, claim, objects[1])
	if err != nil {
		return err
	}
	live, err := requireObject(ctx, b.kube, tracePVResource)
	if err != nil {
		return err
	}
	if live.uid() != pv.uid() || live.string("status", "phase") != "Bound" ||
		!matchesTracePV(live, objects[0]) || !matchesPVClaim(live.object("spec"), claim) {
		return recoveryFault(tracePVResource.String(), "expected the retained trace-only NFS projection paired to the engine claim")
	}
	return b.pin(ctx, "trace binding", map[string]string{"claimUID": claim.uid(), "pvUID": live.uid()})
}

func matchesTracePV(got, want kubeObject) bool {
	actual, expected := got.object("spec"), want.object("spec")
	capacity := quantityBytes(actual.string("capacity", "storage"))
	return capacity > 0 && capacity == quantityBytes(expected.string("capacity", "storage")) &&
		actual.string("persistentVolumeReclaimPolicy") == "Retain" && actual.string("volumeMode") == "Filesystem" &&
		actual.string("storageClassName") == "" && actual.value("nfs", "readOnly") != true &&
		hasFields(actual.value("nfs"), expected.value("nfs")) &&
		hasFields(actual.value("claimRef"), expected.value("claimRef")) &&
		reflect.DeepEqual(actual.value("accessModes"), expected.value("accessModes")) &&
		reflect.DeepEqual(actual.value("mountOptions"), expected.value("mountOptions"))
}
