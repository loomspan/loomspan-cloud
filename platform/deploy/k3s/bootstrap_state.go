package k3s

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"slices"
)

const bootstrapStateName = "loomspan-storage-state"
const bootstrapAnnotation = "loomspan.io/storage-bootstrap"

var stateResource = kubeResource{kind: "configmap", namespace: managementNamespace, name: bootstrapStateName}

type bootstrapInputs struct {
	Namespaces                                                                 map[string]string
	ConfigDigest                                                               string
	Issuer, Hostname, Image, IngressSecret, PostgresSecret, PasswordKey, CAKey string
	Capacity, HistoryCapacity                                                  string
	Recovery                                                                   *recoverySource `json:",omitempty"`
}

type checkpoint struct {
	Name  string
	UID   string            `json:",omitempty"`
	Facts map[string]string `json:",omitempty"`
}

type bootstrapRecord struct {
	Version  int
	Inputs   bootstrapInputs
	Entries  []checkpoint
	Complete bool
}

type bootstrapState struct {
	record               bootstrapRecord
	uid, resourceVersion string
	cursor               int
}

type bootstrapStage struct {
	name     string
	resource kubeResource
}

// Each stage is recorded before a dependent stage starts. A missing UID on a
// virtual stage indicates it records controller-owned relationships instead.
func bootstrapStages(certificates []kubeObject, egress kubeObject, source *recoverySource) []bootstrapStage {
	historyClass, historyPVC := historyStorage.classResource(), historyStorage.claimResource()
	sharedClass, sharedPVC := sharedStorage.classResource(), sharedStorage.claimResource()
	managed := func(r kubeResource) bootstrapStage { return bootstrapStage{name: r.String(), resource: r} }
	stages := []bootstrapStage{managed(egress.resource()), managed(passphraseResource)}
	if source == nil {
		stages = append(stages, managed(variableKeyResource), managed(seedResource))
	}
	stages = append(stages, managed(historyClass))
	if source != nil && !source.EmptyHistory {
		stages = append(stages, managed(historyRecoveryPV))
	}
	stages = append(stages, managed(historyPVC), bootstrapStage{name: "history binding"}, managed(historyJobResource), managed(sharedClass))
	if source != nil {
		stages = append(stages, managed(sharedRecoveryPV))
	}
	stages = append(stages,
		managed(sharedPVC), bootstrapStage{name: "shared binding"}, managed(sharedJobResource),
		managed(keepaliveResource), bootstrapStage{name: "NFS share"}, managed(tracePVResource), managed(traceClaimResource),
		bootstrapStage{name: "trace binding"})
	if source != nil {
		stages = append(stages, managed(variableKeyResource))
	}
	stages = append(stages, managed(consoleResource(managementNamespace)), managed(consoleResource(engineNamespace)), managed(consoleMarkerResource))
	for _, cert := range certificates {
		stages = append(stages, managed(cert.resource()))
	}
	return stages
}

func recoveryFault(resource, reason string) error {
	return fmt.Errorf("%s: %s. Inspect the installation and restore the recorded state before retrying", resource, reason)
}

func makeBootstrapInputs(o initializeOptions, namespaces map[string]string, seed []byte) bootstrapInputs {
	sum := sha256.Sum256(seed)
	return bootstrapInputs{
		Namespaces: namespaces, ConfigDigest: hex.EncodeToString(sum[:]), Issuer: o.Issuer,
		Hostname: o.Hostname, Image: o.Image, IngressSecret: o.IngressSecret, PostgresSecret: o.PostgresSecret,
		PasswordKey: o.PasswordKey, CAKey: o.CAKey, Capacity: o.Capacity, HistoryCapacity: o.HistoryCapacity,
	}
}

func readBootstrapState(ctx context.Context, kube kubectl, stages []bootstrapStage) (*bootstrapState, error) {
	obj, err := getObject(ctx, kube, stateResource)
	if err != nil || obj == nil {
		return nil, err
	}
	return decodeBootstrapState(obj, stages)
}

func decodeBootstrapState(obj kubeObject, stages []bootstrapStage) (*bootstrapState, error) {
	state, err := decodeBootstrapRecord(obj)
	if err != nil {
		return nil, err
	}
	if err := state.validateStages(stages); err != nil {
		return nil, err
	}
	return state, nil
}

func decodeBootstrapRecord(obj kubeObject) (*bootstrapState, error) {
	state := &bootstrapState{uid: obj.uid(), resourceVersion: obj.string("metadata", "resourceVersion")}
	data := obj.string("data", "bootstrap.json")
	decoder := json.NewDecoder(bytes.NewBufferString(data))
	decoder.DisallowUnknownFields()
	var extra any
	if state.uid == "" || state.resourceVersion == "" || obj.value("metadata", "deletionTimestamp") != nil ||
		decoder.Decode(&state.record) != nil || !errors.Is(decoder.Decode(&extra), io.EOF) || state.record.Version != 1 ||
		(obj.value("immutable") == true) != state.record.Complete {
		return nil, recoveryFault(stateResource.String(), "invalid Go bootstrap state record")
	}
	return state, nil
}

func (s *bootstrapState) validateStages(stages []bootstrapStage) error {
	entries := s.record.Entries
	if len(entries) > len(stages) || (s.record.Complete && len(entries) != len(stages)) {
		return recoveryFault(stateResource.String(), "invalid bootstrap checkpoint count")
	}
	for i, entry := range entries {
		stage := stages[i]
		if stage.name != entry.Name || (stage.resource.name != "") != (entry.UID != "") ||
			(stage.resource.name == "") != (len(entry.Facts) != 0) {
			return recoveryFault(stateResource.String(), "invalid bootstrap checkpoint for "+stage.name)
		}
	}
	return nil
}

func (s *bootstrapState) persist(ctx context.Context, kube kubectl, stages []bootstrapStage) error {
	raw, err := json.Marshal(s.record)
	if err != nil {
		return errors.New("encode installation bootstrap state")
	}
	object := resourceObject("v1", "ConfigMap", bootstrapStateName, managementNamespace, kubeObject{
		"data":      map[string]any{"bootstrap.json": string(raw)},
		"immutable": s.record.Complete,
	})
	verb := "create"
	if s.uid != "" {
		verb = "replace"
		object.object("metadata")["resourceVersion"] = s.resourceVersion
		object.object("metadata")["uid"] = s.uid
	}
	out, err := kube.writeObject(ctx, verb, object)
	if err != nil {
		return err
	}
	actual, err := decodeBootstrapState(out, stages)
	if err != nil {
		return err
	}
	if (s.uid != "" && s.uid != actual.uid) || !reflect.DeepEqual(s.record, actual.record) {
		return recoveryFault(stateResource.String(), "unexpected bootstrap record returned from admission")
	}
	s.uid, s.resourceVersion = actual.uid, actual.resourceVersion
	return nil
}

func (s *bootstrapState) pin(ctx context.Context, kube kubectl, stages []bootstrapStage, entry checkpoint) error {
	if s.cursor >= len(stages) || stages[s.cursor].name != entry.Name {
		return fmt.Errorf("unexpected bootstrap stage %s", entry.Name)
	}
	index := s.cursor
	s.cursor++
	if index < len(s.record.Entries) {
		if !reflect.DeepEqual(s.record.Entries[index], entry) {
			return recoveryFault(entry.Name, "recorded identity or binding changed")
		}
		return nil
	}
	s.record.Entries = append(s.record.Entries, entry)
	return s.persist(ctx, kube, stages)
}

func (s *bootstrapState) entry(name string) (checkpoint, bool) {
	index := slices.IndexFunc(s.record.Entries, func(entry checkpoint) bool { return entry.Name == name })
	if index < 0 {
		return checkpoint{}, false
	}
	return s.record.Entries[index], true
}

type bootstrapRun struct {
	kube   kubectl
	stages []bootstrapStage
	state  *bootstrapState
}

func (b bootstrapRun) pin(ctx context.Context, name string, facts map[string]string) error {
	return b.state.pin(ctx, b.kube, b.stages, checkpoint{Name: name, Facts: facts})
}

// ensure creates only the next resource in the recorded sequence. A compatible
// object already owned by this record can be the result of a lost response.
func (b bootstrapRun) ensure(ctx context.Context, resource kubeResource, desired func() (kubeObject, error), matches func(kubeObject) bool) (kubeObject, error) {
	if b.state.cursor >= len(b.stages) || b.stages[b.state.cursor].resource != resource {
		return nil, fmt.Errorf("unexpected bootstrap stage %s", resource)
	}
	object, err := getObject(ctx, b.kube, resource)
	if err != nil {
		return nil, err
	}
	entry, recorded := b.state.entry(resource.String())
	if object == nil {
		if recorded {
			return nil, recoveryFault(resource.String(), "recorded resource is missing")
		}
		input, err := desired()
		if err != nil {
			return nil, err
		}
		annotations := input.object("metadata", "annotations")
		if annotations == nil {
			annotations = kubeObject{}
			input.object("metadata")["annotations"] = map[string]any(annotations)
		}
		annotations[bootstrapAnnotation] = b.state.uid
		object, err = b.kube.writeObject(ctx, "create", input)
		if err != nil {
			return nil, err
		}
	}
	if object.uid() == "" || object.value("metadata", "deletionTimestamp") != nil ||
		object.string("metadata", "annotations", bootstrapAnnotation) != b.state.uid ||
		(recorded && object.uid() != entry.UID) || !matches(object) {
		return nil, recoveryFault(resource.String(), "resource identity or required settings do not match bootstrap")
	}
	if err := b.state.pin(ctx, b.kube, b.stages, checkpoint{Name: resource.String(), UID: object.uid()}); err != nil {
		return nil, err
	}
	return object, nil
}

func (b bootstrapRun) ensureManifest(ctx context.Context, desired kubeObject, matches func(kubeObject, kubeObject) bool) (kubeObject, error) {
	return b.ensure(ctx, desired.resource(), func() (kubeObject, error) { return desired, nil }, func(got kubeObject) bool {
		return matches(got, desired)
	})
}

func ownedObjectExists(ctx context.Context, kube kubectl, r kubeResource) (bool, error) {
	obj, err := getObject(ctx, kube, r)
	return obj != nil, err
}

func inspectBootstrapResidue(ctx context.Context, kube kubectl, stages []bootstrapStage, state *bootstrapState, source *recoverySource) error {
	if source != nil {
		if exists, err := ownedObjectExists(ctx, kube, seedResource); err != nil {
			return err
		} else if exists {
			return recoveryFault(seedResource.String(), "recovery requires the original mounted config and no initialization seed")
		}
	}
	entries := 0
	ownership := ""
	if state != nil {
		entries = len(state.record.Entries)
		ownership = state.uid
	}
	for index, stage := range stages {
		r := stage.resource
		if r.name == "" || index < entries {
			continue
		}
		object, err := getObject(ctx, kube, r)
		if err != nil {
			return err
		}
		if object == nil {
			if r.kind == "certificate" {
				target := kubeResource{kind: "secret", namespace: r.namespace, name: r.name}
				if present, err := ownedObjectExists(ctx, kube, target); err != nil {
					return err
				} else if present {
					return recoveryFault(target.String(), "found a TLS Secret without its tracked Certificate request")
				}
			}
			continue
		}
		if state == nil || index != entries || object.string("metadata", "annotations", bootstrapAnnotation) != ownership {
			return recoveryFault(r.String(), "found a resource outside the recorded bootstrap sequence")
		}
	}
	if state == nil || !state.record.Complete {
		for _, r := range []kubeResource{
			{kind: "deployment", namespace: managementNamespace, name: "loomspan-cloud"},
			{kind: "deployment", namespace: engineNamespace, name: "execution-engine"},
			{kind: "cronjob", namespace: managementNamespace, name: "loomspan-retention"},
		} {
			if present, err := ownedObjectExists(ctx, kube, r); err != nil {
				return err
			} else if present {
				return recoveryFault(r.String(), "workload exists before installation bootstrap completed")
			}
		}
	}
	pvs, err := listObjects(ctx, kube, "pv", "")
	if err != nil {
		return err
	}
	// A provisioner can create the PV after returning the PVC from create,
	// even if the installer hasn't recorded the PVC or binding yet.
	associatedClaims := make(map[kubeResource]kubeObject)
	for _, layout := range []storageLayout{historyStorage, sharedStorage} {
		claim, err := getObject(ctx, kube, layout.claimResource())
		if err != nil {
			return err
		}
		associatedClaims[layout.claimResource()] = claim
	}
	for _, pv := range pvs {
		name := pv.string("metadata", "name")
		if err := inspectRecoveryReference(pv, state, stages, associatedClaims, source); err != nil {
			return err
		}
		if name == tracePVResource.name {
			// The explicit trace PV stage checks its ownership above and its geometry below.
			continue
		}
		if name == sharedRecoveryPV.name || name == historyRecoveryPV.name {
			continue
		}
		for _, layout := range []storageLayout{historyStorage, sharedStorage} {
			claimResource := layout.claimResource()
			claimRef := pv.object("spec", "claimRef")
			bindsClaim := claimRef.string("name") == claimResource.name && claimRef.string("namespace") == claimResource.namespace
			if pv.string("spec", "storageClassName") != layout.class && !bindsClaim {
				continue
			}
			claim := associatedClaims[claimResource]
			if state == nil || claim == nil || !bindsClaim || claimRef.string("uid") != claim.uid() ||
				claim.string("metadata", "annotations", bootstrapAnnotation) != ownership ||
				(claim.string("spec", "volumeName") != "" && claim.string("spec", "volumeName") != name) {
				return recoveryFault("pv/"+name, "found a retained or foreign volume for this installation")
			}
		}
	}
	return nil
}
