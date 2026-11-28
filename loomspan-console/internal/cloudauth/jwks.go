package cloudauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/go-jose/go-jose/v4"
)

const jwksLimit = 1 << 20

func issuerJWKSURL(issuer string) string {
	endpoint, err := url.Parse(issuer)
	if err != nil || endpoint.Scheme != "https" || endpoint.Host == "" {
		return ""
	}
	endpoint.RawPath = strings.TrimRight(endpoint.EscapedPath(), "/") + "/.well-known/jwks.json"
	endpoint.Path, err = url.PathUnescape(endpoint.RawPath)
	if err != nil {
		return ""
	}
	return endpoint.String()
}

func (verifier *Verifier) fetchKeys(ctx context.Context) (map[string]jose.JSONWebKey, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, verifier.jwksURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := verifier.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("JWKS returned HTTP %d", response.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, jwksLimit+1))
	if err != nil {
		return nil, err
	}
	if len(body) > jwksLimit {
		return nil, errors.New("JWKS response exceeds size limit")
	}
	return decodeKeys(body)
}

func decodeKeys(body []byte) (map[string]jose.JSONWebKey, error) {
	var set struct {
		Keys []map[string]json.RawMessage `json:"keys"`
	}
	if err := json.Unmarshal(body, &set); err != nil || set.Keys == nil {
		return nil, errors.New("invalid JWKS document")
	}
	keys := make(map[string]jose.JSONWebKey, len(set.Keys))
	for _, fields := range set.Keys {
		kid := stringClaim(fields["kid"])
		if kid == "" {
			continue
		}
		if _, duplicate := keys[kid]; duplicate {
			// An ambiguous key ID cannot authenticate any credential.
			keys[kid] = jose.JSONWebKey{}
			continue
		}
		keys[kid] = decodeKey(fields)
	}
	return keys, nil
}

func decodeKey(fields map[string]json.RawMessage) jose.JSONWebKey {
	if use, ok := fields["use"]; ok && stringClaim(use) != "sig" {
		return jose.JSONWebKey{}
	}
	if alg, ok := fields["alg"]; ok && stringClaim(alg) == "" {
		return jose.JSONWebKey{}
	}
	if operations, ok := fields["key_ops"]; ok {
		var names []string
		if json.Unmarshal(operations, &names) != nil || !slices.Equal(names, []string{"verify"}) {
			return jose.JSONWebKey{}
		}
	}
	encoded, err := json.Marshal(fields)
	var key jose.JSONWebKey
	if err != nil || json.Unmarshal(encoded, &key) != nil || !key.IsPublic() || !key.Valid() {
		return jose.JSONWebKey{}
	}
	return key
}

func matchesAlgorithm(key jose.JSONWebKey, algorithm string) bool {
	if key.Algorithm != "" && key.Algorithm != algorithm {
		return false
	}
	switch public := key.Key.(type) {
	case *ecdsa.PublicKey:
		return (algorithm == string(jose.ES256) && public.Curve == elliptic.P256()) ||
			(algorithm == string(jose.ES512) && public.Curve == elliptic.P521())
	case *rsa.PublicKey:
		return algorithm == string(jose.RS256) || algorithm == string(jose.RS512)
	case ed25519.PublicKey:
		return algorithm == string(jose.EdDSA)
	default:
		return false
	}
}
