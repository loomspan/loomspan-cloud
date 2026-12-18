package k3s

import (
	"context"
	"errors"
	"flag"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

var (
	sharedRecoveryPV  = kubeResource{kind: "pv", name: "loomspan-recovered-data"}
	historyRecoveryPV = kubeResource{kind: "pv", name: "loomspan-recovered-history"}
)

type recoverOptions struct {
	shared, history string
	emptyHistory    bool
}

func (r *recoverOptions) flags(flags *flag.FlagSet, options *initializeOptions) {
	options.installationFlags(flags)
	flags.StringVar(&r.shared, "recovered-volume", "", "restored shared Longhorn volume handle (required)")
	flags.StringVar(&r.history, "recovered-history-volume", "", "restored history Longhorn volume handle")
	flags.BoolVar(&r.emptyHistory, "empty-history", false, "provision a new empty history filesystem")
	flags.StringVar(&options.HistoryCapacity, "history-capacity", "10Gi", "new history capacity with --empty-history")
}

func (r recoverOptions) validate(flags *flag.FlagSet, options *initializeOptions) error {
	options.Hostname = strings.ToLower(options.Hostname)
	if err := options.validateInstallationNames(); err != nil {
		return err
	}
	if !validResourceName(r.shared) {
		return errors.New("--recovered-volume must be a valid Longhorn volume handle")
	}
	if r.emptyHistory && r.history != "" || !r.emptyHistory && r.history == "" {
		return errors.New("provide exactly one of --recovered-history-volume and --empty-history")
	}
	if r.history != "" && (!validResourceName(r.history) || r.history == r.shared) {
		return errors.New("--recovered-history-volume must be a valid Longhorn volume handle distinct from --recovered-volume")
	}
	var explicitCapacity bool
	flags.Visit(func(f *flag.Flag) { explicitCapacity = explicitCapacity || f.Name == "history-capacity" })
	if !r.emptyHistory && explicitCapacity {
		return errors.New("--history-capacity requires --empty-history")
	}
	if r.emptyHistory && !validCapacityArgument(options.HistoryCapacity) {
		return errors.New("--history-capacity must be a positive Ki, Mi, Gi or Ti quantity")
	}
	return nil
}

type restoredVolume struct {
	Handle, UID, Capacity string
}

type recoverySource struct {
	Shared, History restoredVolume
	EmptyHistory    bool
}

func (r recoverySource) valid(inputs bootstrapInputs) bool {
	if !r.Shared.valid() || inputs.ConfigDigest != "" || inputs.Capacity != r.Shared.Capacity {
		return false
	}
	if r.EmptyHistory {
		return r.History == (restoredVolume{}) && validCapacityArgument(inputs.HistoryCapacity)
	}
	return r.History.valid() && r.Shared.Handle != r.History.Handle && r.Shared.UID != r.History.UID &&
		inputs.HistoryCapacity == r.History.Capacity
}

func (v restoredVolume) valid() bool {
	bytes := quantityBytes(v.Capacity)
	return validResourceName(v.Handle) && v.UID != "" && bytes > 0 && v.Capacity == strconv.FormatInt(bytes, 10)
}

func recoverCluster(ctx context.Context, kube kubectl, options initializeOptions, recovery recoverOptions, prompt func() ([]byte, error)) error {
	namespaces, certificates, err := initializePreflight(ctx, kube, options)
	if err != nil {
		return err
	}
	object, err := getObject(ctx, kube, stateResource)
	if err != nil {
		return err
	}
	var state *bootstrapState
	if object != nil {
		state, err = decodeBootstrapRecord(object)
		if err != nil {
			return err
		}
		source := state.record.Inputs.Recovery
		if source == nil || source.EmptyHistory != recovery.emptyHistory ||
			source.Shared.Handle != recovery.shared || source.History.Handle != recovery.history {
			return recoveryFault(stateResource.String(), "recorded recovery inputs differ; use the original installation mode and sources")
		}
	}
	source, err := readRecoverySource(ctx, kube, state, recovery)
	if err != nil {
		return err
	}
	options.Capacity = source.Shared.Capacity
	if !source.EmptyHistory {
		options.HistoryCapacity = source.History.Capacity
	}
	inputs := makeBootstrapInputs(options, namespaces, nil)
	inputs.ConfigDigest = ""
	inputs.Recovery = &source
	if !source.valid(inputs) || state != nil && !reflect.DeepEqual(state.record.Inputs, inputs) {
		return recoveryFault(stateResource.String(), "recorded namespace, recovery inputs or volume identities changed")
	}
	egress, err := engineEgressManifest(kube.profile)
	if err != nil {
		return err
	}
	stages := bootstrapStages(certificates, egress, &source)
	if state != nil {
		if err := state.validateStages(stages); err != nil {
			return err
		}
	}
	if err := inspectBootstrapResidue(ctx, kube, stages, state, &source); err != nil {
		return err
	}
	var passphrase []byte
	if state == nil {
		passphrase, err = readPassphrase(prompt)
		if err != nil {
			return err
		}
		defer clear(passphrase)
		state = &bootstrapState{record: bootstrapRecord{Version: 1, Inputs: inputs}}
		if err := state.persist(ctx, kube, stages); err != nil {
			return err
		}
	}
	run := bootstrapRun{kube: kube, stages: stages, state: state}
	if _, err := run.finish(ctx, options, nil, passphrase, egress, certificates, prompt); err != nil {
		return err
	}
	if err := checkRestoredDatabase(ctx, kube, options); err != nil {
		return err
	}
	if err := run.complete(ctx); err != nil {
		return err
	}
	return deployInitialized(ctx, kube, options)
}

func readRecoverySource(ctx context.Context, kube kubectl, state *bootstrapState, selection recoverOptions) (recoverySource, error) {
	source := recoverySource{EmptyHistory: selection.emptyHistory}
	var err error
	source.Shared, err = inspectRestoredVolume(ctx, kube, state, sharedStorage, sharedRecoveryPV, selection.shared)
	if err != nil || selection.emptyHistory {
		return source, err
	}
	source.History, err = inspectRestoredVolume(ctx, kube, state, historyStorage, historyRecoveryPV, selection.history)
	return source, err
}

func inspectRestoredVolume(ctx context.Context, kube kubectl, state *bootstrapState, layout storageLayout, pvResource kubeResource, handle string) (restoredVolume, error) {
	resource := kubeResource{kind: "volumes.longhorn.io", namespace: longhornNamespace, name: handle}
	object, err := requireObject(ctx, kube, resource)
	if err != nil {
		return restoredVolume{}, err
	}
	bytes := quantityBytes(object.string("spec", "size"))
	restoreRequired := object.value("status", "restoreRequired")
	phase := object.string("status", "state")
	if bytes <= 0 || object.value("metadata", "deletionTimestamp") != nil ||
		object.value("spec", "encrypted") != true || object.value("spec", "migratable") == true ||
		object.string("spec", "accessMode") != layout.longhornMode || restoreRequired != nil && restoreRequired != false {
		return restoredVolume{}, recoveryFault(resource.String(), "expected an encrypted, nonmigratable "+layout.longhornMode+" volume with completed restoration and positive size")
	}
	if phase == "detached" {
		return restoredVolume{handle, object.uid(), strconv.FormatInt(bytes, 10)}, nil
	}
	if state != nil && (phase == "attached" || phase == "attaching" || phase == "detaching") {
		entry, recorded := state.entry(pvResource.String())
		if recorded {
			pv, err := requireObject(ctx, kube, pvResource)
			if err != nil {
				return restoredVolume{}, err
			}
			claim, err := requireObject(ctx, kube, layout.claimResource())
			if err != nil {
				return restoredVolume{}, err
			}
			if pv.uid() == entry.UID && pv.string("metadata", "annotations", bootstrapAnnotation) == state.uid &&
				pv.string("spec", "csi", "volumeHandle") == handle && claim.string("spec", "volumeName") == pvResource.name &&
				claim.string("metadata", "annotations", bootstrapAnnotation) == state.uid && matchesPVClaim(pv.object("spec"), claim) {
				return restoredVolume{handle, object.uid(), strconv.FormatInt(bytes, 10)}, nil
			}
		}
	}
	return restoredVolume{}, recoveryFault(resource.String(), "expected a detached volume or the exact tracked recovery binding")
}

func inspectRecoveryReference(pv kubeObject, state *bootstrapState, stages []bootstrapStage, claims map[kubeResource]kubeObject, source *recoverySource) error {
	name, handle := pv.string("metadata", "name"), pv.string("spec", "csi", "volumeHandle")
	if name != sharedRecoveryPV.name && name != historyRecoveryPV.name {
		if source != nil && (handle == source.Shared.Handle || handle != "" && handle == source.History.Handle) {
			return recoveryFault("pv/"+name, "references a selected restored volume outside its recovery binding")
		}
		return nil
	}
	if state == nil || source == nil || name == historyRecoveryPV.name && source.EmptyHistory {
		return recoveryFault("pv/"+name, "retained recovery volume already exists outside this recovery")
	}
	layout, input := sharedStorage, source.Shared
	if name == historyRecoveryPV.name {
		layout, input = historyStorage, source.History
	}
	desired, err := recoveryPVManifest(layout, input)
	if err != nil {
		return err
	}
	resource := desired.resource()
	entry, recorded := state.entry(resource.String())
	isNext := len(state.record.Entries) < len(stages) && stages[len(state.record.Entries)].resource == resource
	if !validRecoveryPVOwnership(pv, state.uid) || !matchesRecoveryPV(pv, desired) ||
		!matchesRecoveryClaimRef(pv, claims[layout.claimResource()], state.uid) ||
		recorded && pv.uid() != entry.UID || !recorded && !isNext {
		return recoveryFault(resource.String(), "unexpected recovery volume identity, geometry or claim relationship")
	}
	return nil
}

func validRecoveryPVOwnership(pv kubeObject, owner string) bool {
	return pv.uid() != "" && pv.value("metadata", "deletionTimestamp") == nil &&
		pv.string("metadata", "annotations", bootstrapAnnotation) == owner &&
		slices.Contains([]string{"", "Pending", "Available", "Bound"}, pv.string("status", "phase"))
}
