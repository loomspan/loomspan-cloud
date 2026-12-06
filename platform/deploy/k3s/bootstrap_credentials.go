package k3s

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"unicode/utf8"
)

var (
	passphraseResource    = kubeResource{kind: "secret", namespace: managementNamespace, name: "loomspan-volume-passphrase"}
	variableKeyResource   = kubeResource{kind: "secret", namespace: managementNamespace, name: "loomspan-variable-encryption-key"}
	seedResource          = kubeResource{kind: "configmap", namespace: managementNamespace, name: "loomspan-initial-config"}
	consoleMarkerResource = kubeResource{kind: "configmap", namespace: managementNamespace, name: "loomspan-console-key-initialized"}
	consoleHex            = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

func consoleResource(namespace string) kubeResource {
	return kubeResource{kind: "secret", namespace: namespace, name: "loomspan-console-api-key"}
}

func installationSecretName(name string) bool {
	switch name {
	case passphraseResource.name, variableKeyResource.name, consoleResource(managementNamespace).name,
		"loomspan-management-client-tls", "loomspan-retention-server-tls", "loomspan-retention-worker-tls":
		return true
	default:
		return false
	}
}

func immutableSecret(resource kubeResource, fields map[string]any) kubeObject {
	return resourceObject("v1", "Secret", resource.name, resource.namespace, kubeObject{
		"immutable": true, "type": "Opaque", "stringData": fields,
	})
}

func validPassphrase(obj kubeObject) bool {
	value := secretBytes(obj, "CRYPTO_KEY_VALUE")
	defer clear(value)
	return obj.value("immutable") == true && obj.string("type") == "Opaque" && len(obj.object("data")) == 2 &&
		len(value) != 0 && bytes.Equal(secretBytes(obj, "CRYPTO_KEY_PROVIDER"), []byte("secret"))
}

func readPassphrase(prompt func() ([]byte, error)) ([]byte, error) {
	value, err := prompt()
	if err != nil {
		clear(value)
		return nil, err
	}
	if len(value) == 0 {
		return nil, errors.New("a saved Longhorn volume passphrase is required")
	}
	if !utf8.Valid(value) {
		clear(value)
		return nil, errors.New("the Longhorn volume passphrase must be valid UTF-8")
	}
	return value, nil
}

func (b bootstrapRun) ensurePassphrase(ctx context.Context, initial []byte, prompt func() ([]byte, error)) error {
	value := initial
	defer func() { clear(value) }()
	_, err := b.ensure(ctx, passphraseResource, func() (kubeObject, error) {
		if len(value) == 0 {
			var err error
			value, err = readPassphrase(prompt)
			if err != nil {
				return nil, err
			}
		}
		return immutableSecret(passphraseResource, map[string]any{
			"CRYPTO_KEY_VALUE": string(value), "CRYPTO_KEY_PROVIDER": "secret",
		}), nil
	}, func(object kubeObject) bool {
		got := secretBytes(object, "CRYPTO_KEY_VALUE")
		defer clear(got)
		return validPassphrase(object) && (len(value) == 0 || subtle.ConstantTimeCompare(value, got) == 1)
	})
	return err
}

func (b bootstrapRun) ensureVariableKey(ctx context.Context) error {
	var expected string
	_, err := b.ensure(ctx, variableKeyResource, func() (kubeObject, error) {
		var key [32]byte
		rand.Read(key[:])
		defer clear(key[:])
		expected = base64.StdEncoding.EncodeToString(key[:])
		return immutableSecret(variableKeyResource, map[string]any{"key": expected}), nil
	}, func(object kubeObject) bool { return matchesVariableKey(object, []byte(expected)) })
	return err
}

func canonicalVariableKey(key []byte) bool {
	decoded, err := base64.StdEncoding.Strict().DecodeString(string(key))
	defer clear(decoded)
	return err == nil && len(decoded) == 32 && base64.StdEncoding.EncodeToString(decoded) == string(key)
}

func matchesVariableKey(object kubeObject, expected []byte) bool {
	key := secretBytes(object, "key")
	defer clear(key)
	return object.value("immutable") == true && object.string("type") == "Opaque" && len(object.object("data")) == 1 &&
		canonicalVariableKey(key) && (len(expected) == 0 || subtle.ConstantTimeCompare(expected, key) == 1)
}

func consoleSecretValue(object kubeObject, resource kubeResource) ([]byte, error) {
	if object == nil {
		return nil, nil
	}
	key := secretBytes(object, "api-key")
	if object.value("immutable") != true || object.string("type") != "Opaque" || len(object.object("data")) != 1 || !consoleHex.Match(key) {
		clear(key)
		return nil, recoveryFault(resource.String(), "expected one immutable installation Console key")
	}
	return key, nil
}

func consoleDigest(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}

func matchingConsoleMarker(object kubeObject, value []byte) bool {
	return object.value("immutable") == true && object.string("data", "version") == "1" &&
		len(object.object("data")) == 2 &&
		subtle.ConstantTimeCompare([]byte(object.string("data", "keySHA256")), []byte(consoleDigest(value))) == 1
}

func (b bootstrapRun) ensureConsoleKeys(ctx context.Context) (func(context.Context) error, error) {
	management, engine := consoleResource(managementNamespace), consoleResource(engineNamespace)
	resources := []kubeResource{management, engine}
	present := make([]bool, 2)
	var key []byte
	defer func() { clear(key) }()
	for i, r := range resources {
		object, err := getObject(ctx, b.kube, r)
		if err != nil {
			return nil, err
		}
		if object == nil {
			continue
		}
		if object.string("metadata", "annotations", bootstrapAnnotation) != b.state.uid {
			return nil, recoveryFault(r.String(), "Console key is outside the recorded installation")
		}
		present[i] = true
		value, err := consoleSecretValue(object, r)
		if err != nil {
			return nil, err
		}
		if key != nil {
			equal := subtle.ConstantTimeCompare(key, value) == 1
			clear(value)
			if !equal {
				return nil, recoveryFault(r.String(), "the Cloud and engine Console keys disagree")
			}
		} else {
			key = value
		}
	}
	marker, err := getObject(ctx, b.kube, consoleMarkerResource)
	if err != nil {
		return nil, err
	}
	if marker != nil && (key == nil || !matchingConsoleMarker(marker, key)) {
		return nil, recoveryFault(consoleMarkerResource.String(), "restore the original Console key matching the installation marker")
	}
	if b.state.record.Complete {
		if marker == nil {
			return nil, recoveryFault(consoleMarkerResource.String(), "recorded Console key marker is missing")
		}
		for _, r := range resources {
			if err := b.skipRecorded(ctx, r); err != nil {
				return nil, err
			}
		}
		if err := b.confirmMarker(ctx, key, false); err != nil {
			return nil, err
		}
		if present[0] && present[1] {
			return nil, nil
		}
		missing := resources[0]
		if present[0] {
			missing = resources[1]
		}
		// The repair is performed after all other recorded identities pass.
		// Re-read the survivor before copying so it isn't retained by this callback.
		survivor := management
		if missing == management {
			survivor = engine
		}
		return func(ctx context.Context) error { return b.repairConsoleKey(ctx, missing, survivor, marker.uid()) }, nil
	}
	if key == nil {
		for _, r := range resources {
			if _, recorded := b.state.entry(r.String()); recorded {
				return nil, recoveryFault(r.String(), "the original Console key is missing")
			}
		}
		var raw [32]byte
		rand.Read(raw[:])
		key = make([]byte, hex.EncodedLen(len(raw)))
		hex.Encode(key, raw[:])
		clear(raw[:])
	}
	for _, r := range resources {
		if _, err := b.ensure(ctx, r, func() (kubeObject, error) {
			return immutableSecret(r, map[string]any{"api-key": string(key)}), nil
		}, func(object kubeObject) bool {
			value, err := consoleSecretValue(object, r)
			defer clear(value)
			return err == nil && subtle.ConstantTimeCompare(key, value) == 1
		}); err != nil {
			return nil, err
		}
	}
	return nil, b.confirmMarker(ctx, key, true)
}

func (b bootstrapRun) confirmMarker(ctx context.Context, key []byte, create bool) error {
	_, err := b.ensure(ctx, consoleMarkerResource, func() (kubeObject, error) {
		if !create {
			return nil, recoveryFault(consoleMarkerResource.String(), "recorded Console key marker is missing")
		}
		return resourceObject("v1", "ConfigMap", consoleMarkerResource.name, managementNamespace, kubeObject{
			"immutable": true, "data": map[string]any{"version": "1", "keySHA256": consoleDigest(key)},
		}), nil
	}, func(object kubeObject) bool { return matchingConsoleMarker(object, key) })
	return err
}

func (b bootstrapRun) repairConsoleKey(ctx context.Context, missing, survivor kubeResource, markerUID string) error {
	object, err := requireObject(ctx, b.kube, survivor)
	if err != nil {
		return err
	}
	key, err := consoleSecretValue(object, survivor)
	if err != nil {
		return err
	}
	defer clear(key)
	marker, err := requireObject(ctx, b.kube, consoleMarkerResource)
	if err != nil {
		return err
	}
	if marker.uid() != markerUID || !matchingConsoleMarker(marker, key) {
		return recoveryFault(consoleMarkerResource.String(), "Console key changed before repair")
	}
	desired := immutableSecret(missing, map[string]any{"api-key": string(key)})
	desired.object("metadata")["annotations"] = map[string]any{bootstrapAnnotation: b.state.uid}
	output, err := b.kube.writeObject(ctx, "create", desired)
	if err != nil {
		return err
	}
	actual, err := consoleSecretValue(output, missing)
	defer clear(actual)
	if err != nil {
		return err
	}
	if output.uid() == "" || output.value("metadata", "deletionTimestamp") != nil ||
		output.string("metadata", "annotations", bootstrapAnnotation) != b.state.uid ||
		subtle.ConstantTimeCompare(actual, key) != 1 {
		return recoveryFault(missing.String(), "repaired Console key must match the original key")
	}
	return nil
}

func installationCertificates(issuer string) ([]kubeObject, error) {
	var objects []kubeObject
	for _, name := range []string{"engine-certificates", "retention-certificates"} {
		part, err := renderManifest(name, "__CLUSTER_ISSUER__", "'"+issuer+"'")
		if err != nil {
			return nil, err
		}
		objects = append(objects, part...)
	}
	return objects, nil
}

func matchesCertificate(got, want kubeObject) bool {
	if !hasFields(got.value("spec"), want.value("spec")) {
		return false
	}
	for _, key := range []string{"dnsNames", "uris", "emailAddresses", "ipAddresses", "otherNames"} {
		if lenList(got.value("spec", key)) != lenList(want.value("spec", key)) {
			return false
		}
	}
	return got.value("spec", "isCA") != true && got.string("spec", "commonName") == "" &&
		got.value("spec", "subject") == nil && got.string("spec", "literalSubject") == ""
}

func (b bootstrapRun) skipRecorded(ctx context.Context, r kubeResource) error {
	entry, ok := b.state.entry(r.String())
	if !ok {
		return fmt.Errorf("missing checkpoint for %s", r)
	}
	return b.state.pin(ctx, b.kube, b.stages, entry)
}
