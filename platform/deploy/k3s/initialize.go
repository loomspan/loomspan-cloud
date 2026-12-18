package k3s

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/engineguard"
	"io"
	"os"
	"reflect"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"go.yaml.in/yaml/v4"
)

type initializedStorage struct {
	Shared, History storageBinding
	Share           shareEndpoint
}

func initialize(ctx context.Context, kube kubectl, options initializeOptions, prompt func() ([]byte, error)) (initializedStorage, error) {
	var result initializedStorage
	seed, err := readInitialConfig(options.InitialConfig)
	if err != nil {
		return result, err
	}
	namespaces, certificates, err := initializePreflight(ctx, kube, options)
	if err != nil {
		return result, err
	}
	egress, err := engineEgressManifest(kube.profile)
	if err != nil {
		return result, err
	}
	stages := bootstrapStages(certificates, egress, nil)
	state, err := readBootstrapState(ctx, kube, stages)
	if err != nil {
		return result, err
	}
	inputs := makeBootstrapInputs(options, namespaces, seed)
	if state != nil && !reflect.DeepEqual(state.record.Inputs, inputs) {
		return result, recoveryFault(stateResource.String(), "namespace identities or bootstrap inputs changed")
	}
	if err := inspectBootstrapResidue(ctx, kube, stages, state, nil); err != nil {
		return result, err
	}
	var passphrase []byte
	if state == nil {
		passphrase, err = readPassphrase(prompt)
		if err != nil {
			return result, err
		}
		defer clear(passphrase)
		state = &bootstrapState{record: bootstrapRecord{Version: 1, Inputs: inputs}}
		if err := state.persist(ctx, kube, stages); err != nil {
			return result, err
		}
	}
	run := bootstrapRun{kube: kube, stages: stages, state: state}
	result, err = run.finish(ctx, options, seed, passphrase, egress, certificates, prompt)
	if err != nil {
		return result, err
	}
	return result, run.complete(ctx)
}

func (b bootstrapRun) finish(ctx context.Context, options initializeOptions, seed, passphrase []byte, egress kubeObject,
	certificates []kubeObject, prompt func() ([]byte, error)) (initializedStorage, error) {
	var result initializedStorage
	var err error
	source := b.state.record.Inputs.Recovery
	// Protect the full NFS export before the share becomes reachable.
	if _, err := b.ensureManifest(ctx, egress, func(got, want kubeObject) bool {
		return reflect.DeepEqual(got.value("spec"), want.value("spec"))
	}); err != nil {
		return result, err
	}
	if err := b.ensurePassphrase(ctx, passphrase, prompt); err != nil {
		return result, err
	}
	historyOperation := "--initialize-history"
	var history, shared restoredVolume
	if source == nil {
		if err := b.ensureVariableKey(ctx); err != nil {
			return result, err
		}
		if err := b.ensureSeed(ctx, seed); err != nil {
			return result, err
		}
	} else {
		history, shared = source.History, source.Shared
		if !source.EmptyHistory {
			historyOperation = "--check-history"
		}
	}
	result.History, err = b.ensureStorage(ctx, historyStorage, "history-storage", options.HistoryCapacity, "history binding", history)
	if err != nil {
		return result, err
	}
	if err := b.ensureJob(ctx, "history-bootstrap", "__IMAGE__", "'"+options.Image+"'", "__HISTORY_OPERATION__", historyOperation); err != nil {
		return result, err
	}
	result.Shared, err = b.ensureStorage(ctx, sharedStorage, "storage", options.Capacity, "shared binding", shared)
	if err != nil {
		return result, err
	}
	if result.Shared.ClaimUID == result.History.ClaimUID || result.Shared.PVName == result.History.PVName ||
		result.Shared.PVUID == result.History.PVUID || result.Shared.Handle == result.History.Handle ||
		result.Shared.VolumeUID == result.History.VolumeUID {
		return result, recoveryFault("installation storage", "history and shared volumes must have distinct identities")
	}
	if err := b.ensureJob(ctx, "storage-bootstrap", "__IMAGE__", "'"+options.Image+"'", "__RECOVERY__", fmt.Sprint(source != nil)); err != nil {
		return result, err
	}
	result.Share, err = b.ensureShare(ctx, options.Image, result.Shared.Handle)
	if err != nil {
		return result, err
	}
	if err := b.ensureProjection(ctx, result.Share, result.Shared.Capacity); err != nil {
		return result, err
	}
	if source != nil {
		if err := b.ensureRestoredVariableKey(ctx, options.Image); err != nil {
			return result, err
		}
	}
	repair, err := b.ensureConsoleKeys(ctx)
	if err != nil {
		return result, err
	}
	for _, certificate := range certificates {
		if _, err := b.ensureManifest(ctx, certificate, matchesCertificate); err != nil {
			return result, err
		}
	}
	if repair != nil {
		if source == nil && b.state.record.Complete {
			if _, err := b.recordedSeed(ctx); err != nil {
				return result, err
			}
		}
		if err := repair(ctx); err != nil {
			return result, err
		}
	}
	return result, nil
}

func (b bootstrapRun) complete(ctx context.Context) error {
	if !b.state.record.Complete {
		b.state.record.Complete = true
		if err := b.state.persist(ctx, b.kube, b.stages); err != nil {
			return err
		}
	}
	if b.state.record.Inputs.Recovery == nil {
		return b.cleanupSeed(ctx)
	}
	return nil
}

func identityManifest(p engineguard.Profile) ([]kubeObject, error) {
	exclusions, _ := json.Marshal(p.Exclusions())
	ingress := ""
	if p.Ingress.IsValid() {
		ingress = fmt.Sprintf("    - to: [{ipBlock: {cidr: %s/32}}]\n      ports: [{protocol: TCP, port: 443}]", p.Ingress)
	}
	return renderManifest("identity", "__EXCLUSIONS__", string(exclusions), "__DNS__", p.DNS.String(), "__INGRESS_RULE__", ingress)
}
func engineEgressManifest(p engineguard.Profile) (kubeObject, error) {
	objects, err := identityManifest(p)
	if err != nil {
		return nil, err
	}
	for _, object := range objects {
		if object.string("kind") == "NetworkPolicy" && object.resource().namespace == engineNamespace &&
			object.resource().name == "loomspan-engine-workload-egress" {
			return object, nil
		}
	}
	return nil, errors.New("missing maintained engine egress NetworkPolicy")
}

func (b bootstrapRun) ensureSeed(ctx context.Context, seed []byte) error {
	if b.state.record.Complete {
		return b.skipRecorded(ctx, seedResource)
	}
	_, err := b.ensure(ctx, seedResource, func() (kubeObject, error) {
		return resourceObject("v1", "ConfigMap", seedResource.name, managementNamespace, kubeObject{
			"immutable": true, "data": map[string]any{"cloud.yaml": string(seed)},
		}), nil
	}, func(object kubeObject) bool {
		return object.value("immutable") == true && len(object.object("data")) == 1 &&
			object.string("data", "cloud.yaml") == string(seed)
	})
	return err
}

func (b bootstrapRun) cleanupSeed(ctx context.Context) error {
	object, err := b.recordedSeed(ctx)
	if err != nil || object == nil {
		return err
	}
	return b.kube.deleteCoreObject(ctx, seedResource, "configmaps", object.uid())
}

func (b bootstrapRun) recordedSeed(ctx context.Context) (kubeObject, error) {
	object, err := getObject(ctx, b.kube, seedResource)
	if err != nil || object == nil {
		return nil, err
	}
	entry, exists := b.state.entry(seedResource.String())
	if !exists || object.uid() != entry.UID {
		return nil, recoveryFault(seedResource.String(), "refusing to delete a replacement seed ConfigMap")
	}
	return object, nil
}

const (
	managementNamespace = "loomspan-management"
	engineNamespace     = "loomspan-engine"
	longhornNamespace   = "longhorn-system"
)

type initializeOptions struct {
	Issuer, Hostname, Image, InitialConfig, IngressSecret, PostgresSecret string
	PasswordKey, CAKey, Capacity, HistoryCapacity                         string
	EngineImage                                                           string
	RolloutTimeout                                                        time.Duration
}

func (o *initializeOptions) flags(flags *flag.FlagSet) {
	o.installationFlags(flags)
	flags.StringVar(&o.InitialConfig, "initial-config", "", "initial cloud.yaml file (required)")
	flags.StringVar(&o.Capacity, "capacity", "10Gi", "shared filesystem capacity")
	flags.StringVar(&o.HistoryCapacity, "history-capacity", "10Gi", "history filesystem capacity")
}

func (o *initializeOptions) installationFlags(flags *flag.FlagSet) {
	flags.StringVar(&o.Hostname, "hostname", "", "public Cloud hostname (required)")
	flags.StringVar(&o.IngressSecret, "ingress-tls-secret", "", "management namespace ingress TLS Secret (required)")
	flags.StringVar(&o.PostgresSecret, "postgres-secret", "", "management namespace PostgreSQL Secret (required)")
	flags.StringVar(&o.PasswordKey, "postgres-password-key", "password", "PostgreSQL password Secret key")
	flags.StringVar(&o.CAKey, "postgres-ca-key", "", "optional PostgreSQL CA Secret key")
}

func (o *initializeOptions) runtimeFlags(flags *flag.FlagSet) {
	flags.StringVar(&o.Image, "backend-image", "", "override the bundled backend image reference")
	flags.StringVar(&o.EngineImage, "engine-image", "", "override the bundled engine image reference")
	flags.DurationVar(&o.RolloutTimeout, "rollout-timeout", 5*time.Minute, "maximum wait for both applied deployments")
}

var (
	capacityArgument  = regexp.MustCompile(`^[1-9][0-9]*(Ki|Mi|Gi|Ti)$`)
	imageArgument     = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:@-]*$`)
	secretKeyArgument = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)
)

func (o *initializeOptions) validate() error {
	o.Hostname = strings.ToLower(o.Hostname)
	if err := o.validateInstallation(); err != nil {
		return err
	}
	if o.InitialConfig == "" {
		return errors.New("--initial-config is required")
	}
	return nil
}

func (o initializeOptions) validateInstallation() error {
	if err := o.validateInstallationNames(); err != nil {
		return err
	}
	if !validCapacityArgument(o.Capacity) || !validCapacityArgument(o.HistoryCapacity) {
		return errors.New("capacities must be positive Ki, Mi, Gi or Ti quantities")
	}
	return nil
}

func (o initializeOptions) validateInstallationNames() error {
	for _, argument := range []struct{ name, value string }{
		{"hostname", o.Hostname}, {"ingress-tls-secret", o.IngressSecret}, {"postgres-secret", o.PostgresSecret},
	} {
		if !validResourceName(argument.value) {
			return fmt.Errorf("--%s must be a valid DNS name", argument.name)
		}
	}
	if o.IngressSecret == o.PostgresSecret || installationSecretName(o.IngressSecret) || installationSecretName(o.PostgresSecret) {
		return errors.New("ingress TLS and PostgreSQL must use distinct operator Secrets")
	}
	if !secretKeyArgument.MatchString(o.PasswordKey) || (o.CAKey != "" && !secretKeyArgument.MatchString(o.CAKey)) {
		return errors.New("provide valid Secret key names for PostgreSQL inputs")
	}
	return nil
}

func validCapacityArgument(capacity string) bool {
	return capacityArgument.MatchString(capacity) && quantityBytes(capacity) > 0
}

var digestImage = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/:-]*@sha256:[a-f0-9]{64}$`)

func (o *initializeOptions) selectRuntime(flags *flag.FlagSet, defaults DeploymentImages) error {
	if o.RolloutTimeout <= 0 {
		return errors.New("--rollout-timeout must be positive")
	}
	explicit := make(map[string]bool)
	flags.Visit(func(f *flag.Flag) { explicit[f.Name] = true })
	for _, image := range []struct {
		flag, bundled string
		reference     *string
	}{
		{"backend-image", defaults.Backend, &o.Image},
		{"engine-image", defaults.Engine, &o.EngineImage},
	} {
		if explicit[image.flag] {
			if !imageArgument.MatchString(*image.reference) {
				return fmt.Errorf("--%s must be a valid image reference", image.flag)
			}
			continue
		}
		if !digestImage.MatchString(image.bundled) {
			return fmt.Errorf("no valid bundled digest for --%s; supply an image reference", image.flag)
		}
		*image.reference = image.bundled
	}
	return nil
}

func readInitialConfig(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, errors.New("could not open the initial config file")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("the initial config must be a regular file")
	}
	// A ConfigMap permits at most 1 MiB of data. Keep preflight reads bounded.
	const limit = 1 << 20
	config, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil || len(config) > limit || !utf8.Valid(config) {
		return nil, errors.New("the initial config must be readable UTF-8 YAML at most 1 MiB")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(config))
	var root yaml.Node
	if decoder.Decode(&root) != nil || len(root.Content) != 1 || root.Content[0].Kind != yaml.MappingNode || root.Content[0].ShortTag() != "!!map" {
		return nil, errors.New("the initial config must contain a YAML mapping")
	}
	fields := root.Content[0].Content
	seen := make(map[string]bool, len(fields)/2)
	for i := 0; i < len(fields); i += 2 {
		key := fields[i]
		if key.Kind != yaml.ScalarNode || key.ShortTag() != "!!str" || seen[key.Value] {
			return nil, errors.New("the initial config must have unique string fields at the top level")
		}
		seen[key.Value] = true
	}
	if !errors.Is(decoder.Decode(&root), io.EOF) {
		return nil, errors.New("the initial config must contain one YAML document")
	}
	return config, nil
}

func initializePreflight(ctx context.Context, kube kubectl, o initializeOptions) (map[string]string, []kubeObject, error) {
	for _, item := range inspectCluster(ctx, kube, o.Issuer) {
		if item.status != verified {
			return nil, nil, fmt.Errorf("%s %s (%s): %s", item.status, item.name, item.resource, item.detail)
		}
	}
	namespaces := make(map[string]string, 2)
	for _, name := range []string{managementNamespace, engineNamespace} {
		namespace, err := requireObject(ctx, kube, kubeResource{kind: "namespace", name: name})
		if err != nil {
			return nil, nil, err
		}
		if namespace.string("status", "phase") != "Active" {
			return nil, nil, fmt.Errorf("namespace/%s must be active", name)
		}
		if name == engineNamespace && namespace.string("metadata", "labels", "pod-security.kubernetes.io/enforce") != "restricted" {
			return nil, nil, fmt.Errorf("namespace/%s must enforce restricted Pod Security", name)
		}
		namespaces[name] = namespace.uid()
	}
	if err := checkEnginePolicies(ctx, kube); err != nil {
		return nil, nil, err
	}
	if err := checkOperatorSecrets(ctx, kube, o); err != nil {
		return nil, nil, err
	}
	certificates, err := installationCertificates(o.Issuer)
	if err != nil {
		return nil, nil, err
	}
	for _, certificate := range certificates {
		dryRun, err := kube.writeObject(ctx, "apply", certificate, "--server-side", "--field-manager=loomspan-installer", "--dry-run=server")
		if err != nil {
			return nil, nil, err
		}
		if !matchesCertificate(dryRun, certificate) {
			return nil, nil, fmt.Errorf("%s admission changed the certificate request", certificate.resource())
		}
	}
	if strings.EqualFold(kube.profile.PublicHost, o.Hostname) {
		return nil, nil, errors.New("public probe must be independent of installation hostname")
	}
	if err := networkPreflight(ctx, kube, false); err != nil {
		return nil, nil, err
	}
	engine, err := engineManifest(kube, o.EngineImage)
	if err != nil {
		return nil, nil, err
	}
	// Verify admission before bootstrap or repairs. The scale subresource
	// may own replicas during maintenance or after an interrupted drain.
	for _, object := range engine {
		delete(object.object("spec"), "replicas")
		if _, err := applyRuntimeObject(ctx, kube, object, "--dry-run=server"); err != nil {
			return nil, nil, err
		}
	}
	return namespaces, certificates, nil
}

func checkEnginePolicies(ctx context.Context, kube kubectl) error {
	for _, ns := range []string{engineNamespace, managementNamespace} {
		policies, err := listObjects(ctx, kube, "networkpolicy", ns)
		if err != nil {
			return err
		}
		expected := map[string]kubeObject{}
		for _, manifest := range []string{"identity", "engine-network-policy"} {
			var objects []kubeObject
			if manifest == "identity" {
				objects, err = identityManifest(kube.profile)
			} else {
				objects, err = renderManifest(manifest)
			}
			if err != nil {
				return err
			}
			for _, object := range objects {
				if object.string("kind") == "NetworkPolicy" && object.resource().namespace == ns {
					expected[object.resource().name] = object.object("spec")
				}
			}
		}
		for _, policy := range policies {
			name := policy.string("metadata", "name")
			spec := policy.object("spec")
			if maintained := expected[name]; maintained != nil {
				if !reflect.DeepEqual(spec, maintained) {
					return fmt.Errorf("networkpolicy/%s differs from the maintained engine boundary", name)
				}
				continue
			}
			ingress, _ := spec["ingress"].([]any)
			egress, _ := spec["egress"].([]any)
			if spec == nil || len(ingress) != 0 || len(egress) != 0 {
				return fmt.Errorf("review networkpolicy/%s in %s before enabling the trace projection", name, ns)
			}
		}
	}
	return nil
}

func secretBytes(secret kubeObject, key string) []byte {
	encoded := secret.string("data", key)
	result, _ := base64.StdEncoding.Strict().DecodeString(encoded)
	if base64.StdEncoding.EncodeToString(result) != encoded {
		clear(result)
		return nil
	}
	return result
}

func checkOperatorSecrets(ctx context.Context, kube kubectl, o initializeOptions) error {
	ingress := kubeResource{kind: "secret", name: o.IngressSecret, namespace: managementNamespace}
	obj, err := requireObject(ctx, kube, ingress)
	if err != nil {
		return err
	}
	key := secretBytes(obj, "tls.key")
	defer clear(key)
	pair, err := tls.X509KeyPair(secretBytes(obj, "tls.crt"), key)
	if obj.string("type") != "kubernetes.io/tls" || err != nil {
		return fmt.Errorf("%s requires a current certificate for %s and its matching private key", ingress, o.Hostname)
	}
	leaf, err := x509.ParseCertificate(pair.Certificate[0])
	if err != nil || !matchesIngressLeaf(leaf, o.Hostname, time.Now()) {
		return fmt.Errorf("%s requires a current certificate for %s and its matching private key", ingress, o.Hostname)
	}

	postgres := kubeResource{kind: "secret", name: o.PostgresSecret, namespace: managementNamespace}
	obj, err = requireObject(ctx, kube, postgres)
	if err != nil {
		return err
	}
	password, ca := secretBytes(obj, o.PasswordKey), secretBytes(obj, o.CAKey)
	defer clear(password)
	if len(password) == 0 || (o.CAKey != "" && len(ca) == 0) {
		return fmt.Errorf("%s requires the selected password and optional CA keys", postgres)
	}
	return nil
}

func matchesIngressLeaf(leaf *x509.Certificate, hostname string, now time.Time) bool {
	return leaf != nil && leaf.VerifyHostname(hostname) == nil && !now.Before(leaf.NotBefore) && !now.After(leaf.NotAfter)
}
