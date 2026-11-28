// Package testissuer provides an isolated HTTPS identity fixture.
package testissuer

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
)

const (
	OwnerEmail    = "owner@example.test"
	NonownerEmail = "nonowner@example.test"
	MaxLifetime   = 30 * time.Minute
)

type Key struct {
	private *ecdsa.PrivateKey
	public  jose.JSONWebKey
}

func GenerateKey() (Key, error) {
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return Key{}, err
	}
	return signingKey(private)
}

func signingKey(private *ecdsa.PrivateKey) (Key, error) {
	public := jose.JSONWebKey{Key: &private.PublicKey, Algorithm: string(jose.ES256), Use: "sig"}
	thumbprint, err := public.Thumbprint(crypto.SHA256)
	if err != nil {
		return Key{}, err
	}
	public.KeyID = base64.RawURLEncoding.EncodeToString(thumbprint)
	return Key{private: private, public: public}, nil
}

func (key Key) Public() jose.JSONWebKey { return key.public }

func (key Key) Sign(claims map[string]any) (string, error) {
	options := (&jose.SignerOptions{}).WithHeader("kid", key.public.KeyID).WithType("JWT")
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: key.private}, options)
	if err != nil {
		return "", err
	}
	payload, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	jws, err := signer.Sign(payload)
	if err != nil {
		return "", err
	}
	return jws.CompactSerialize()
}

func Claims(issuer, email string, now time.Time, lifetime time.Duration) map[string]any {
	return map[string]any{"iss": issuer, "aud": "authenticated", "exp": now.Add(lifetime).Unix(), "is_anonymous": false, "email": email}
}

func (key Key) MintEmail(issuer, email string, now time.Time, lifetime time.Duration) (string, error) {
	if lifetime < time.Second || lifetime > MaxLifetime {
		return "", errors.New("fixture token lifetime must be between 1 second and 30 minutes")
	}
	if strings.TrimSpace(email) == "" {
		return "", errors.New("fixture email must be nonblank")
	}
	return key.Sign(Claims(issuer, email, now, lifetime))
}

func (key Key) Mint(issuer, user string, now time.Time, lifetime time.Duration) (string, error) {
	switch user {
	case "owner":
		return key.MintEmail(issuer, OwnerEmail, now, lifetime)
	case "nonowner":
		return key.MintEmail(issuer, NonownerEmail, now, lifetime)
	default:
		return "", errors.New("fixture user must be owner or nonowner")
	}
}

func JWKSHandler(issuer string, keys ...Key) (http.Handler, error) {
	parsed, err := parseIssuer(issuer)
	if err != nil {
		return nil, err
	}
	public := make([]jose.JSONWebKey, 0, len(keys))
	for _, key := range keys {
		public = append(public, key.Public())
	}
	body, err := json.Marshal(jose.JSONWebKeySet{Keys: public})
	if err != nil {
		return nil, err
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET "+strings.TrimRight(parsed.EscapedPath(), "/")+"/.well-known/jwks.json", func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write(body)
	})
	return mux, nil
}

func parseIssuer(issuer string) (*url.URL, error) {
	parsed, err := url.Parse(issuer)
	if err != nil || parsed.Scheme != "https" || parsed.Hostname() == "" ||
		parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return nil, errors.New("fixture issuer must be an absolute HTTPS URL")
	}
	return parsed, nil
}

type TLSMaterial struct {
	CA, Certificate, PrivateKey []byte
}

func (material TLSMaterial) Leaf() (tls.Certificate, error) {
	return tls.X509KeyPair(material.Certificate, material.PrivateKey)
}

// GenerateTLS makes an isolated CA and one server leaf for the issuer host.
func GenerateTLS(issuer string, now time.Time) (TLSMaterial, error) {
	parsed, err := parseIssuer(issuer)
	if err != nil {
		return TLSMaterial{}, err
	}
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return TLSMaterial{}, err
	}
	ca := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Loomspan isolated test issuer CA"},
		NotBefore: now.Add(-time.Minute), NotAfter: now.Add(24 * time.Hour),
		BasicConstraintsValid: true, IsCA: true, KeyUsage: x509.KeyUsageCertSign,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, ca, ca, &caKey.PublicKey, caKey)
	if err != nil {
		return TLSMaterial{}, err
	}
	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return TLSMaterial{}, err
	}
	leaf := &x509.Certificate{
		SerialNumber: big.NewInt(2), NotBefore: ca.NotBefore, NotAfter: ca.NotAfter,
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	if address := net.ParseIP(parsed.Hostname()); address != nil {
		leaf.IPAddresses = []net.IP{address}
	} else {
		leaf.DNSNames = []string{parsed.Hostname()}
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leaf, ca, &leafKey.PublicKey, caKey)
	if err != nil {
		return TLSMaterial{}, err
	}
	private, err := encodePrivateKey(leafKey)
	if err != nil {
		return TLSMaterial{}, err
	}
	return TLSMaterial{
		CA:          pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER}),
		Certificate: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: leafDER}),
		PrivateKey:  private,
	}, nil
}
