package cloudauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func TestIssuerJWKSHTTPS(t *testing.T) {
	fixture := httptest.NewUnstartedServer(nil)
	issuer := "https://issuer.example.test" + "/auth/v1"
	now := time.Now()
	key := fixtureKey(t)
	token := bearer(t, key, issuer, now)
	material, err := testissuer.GenerateTLS(issuer, now)
	if err != nil {
		t.Fatal(err)
	}
	leaf, err := material.Leaf()
	if err != nil {
		t.Fatal(err)
	}
	fixture.Config.Handler, err = testissuer.JWKSHandler(issuer, key)
	if err != nil {
		t.Fatal(err)
	}
	fixture.TLS = &tls.Config{Certificates: []tls.Certificate{leaf}}
	fixture.StartTLS()
	t.Cleanup(fixture.Close)
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(material.CA) {
		t.Fatal("fixture CA missing")
	}
	newTransport := func(roots *x509.CertPool) *http.Transport {
		transport := &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots},
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				return (&net.Dialer{}).DialContext(ctx, "tcp", fixture.Listener.Addr().String())
			},
		}
		t.Cleanup(transport.CloseIdleConnections)
		return transport
	}
	assertVerification(t, New(issuer, newTransport(roots)), token, nil)
	assertVerification(t, New(strings.Replace(issuer, "issuer.example", "different.example", 1), newTransport(roots)), token, ErrIssuerUnavailable)
	assertVerification(t, New(issuer, newTransport(x509.NewCertPool())), token, ErrIssuerUnavailable)
	assertVerification(t, New(issuer+"/different", newTransport(roots)), token, ErrIssuerUnavailable)
	assertVerification(t, New(issuer, newTransport(roots)), bearer(t, key, issuer+"/different", now), ErrInvalidCredential)
}

func TestJWKSResponseValidation(t *testing.T) {
	server := newKeyServer(t)
	key := fixtureKey(t)
	token := bearer(t, key, server.issuer, time.Now())
	for _, tc := range []struct {
		name   string
		body   string
		status int
		want   error
	}{
		{"service outage", "down", 503, ErrIssuerUnavailable},
		{"malformed JSON", `{"keys":`, 200, ErrIssuerUnavailable},
		{"missing keys", `{}`, 200, ErrIssuerUnavailable},
		{"null keys", `{"keys":null}`, 200, ErrIssuerUnavailable},
		{"empty keys", `{"keys":[]}`, 200, ErrInvalidCredential},
		{"redirect", `{}`, 302, ErrIssuerUnavailable},
		{"too large", strings.Repeat(" ", jwksLimit+1), 200, ErrIssuerUnavailable},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var response http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Location", "/other")
				w.WriteHeader(tc.status)
				_, _ = io.WriteString(w, tc.body)
			})
			server.response.Store(&response)
			before := server.calls.Load()
			assertVerification(t, New(server.issuer, server.Client().Transport), token, tc.want)
			if server.calls.Load() != before+1 {
				t.Fatal("verification did not make exactly one fetch")
			}
		})
	}
	public, err := json.Marshal(key.Public())
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"duplicate kid":   fmt.Sprintf(`{"keys":[%s,%s]}`, public, public),
		"encryption use":  fmt.Sprintf(`{"keys":[%s]}`, strings.Replace(string(public), `"sig"`, `"enc"`, 1)),
		"sign operation":  fmt.Sprintf(`{"keys":[{"key_ops":["sign"],%s]}`, public[1:]),
		"wrong algorithm": fmt.Sprintf(`{"keys":[%s]}`, strings.Replace(string(public), `"ES256"`, `"RS256"`, 1)),
	} {
		t.Run(name, func(t *testing.T) {
			var response http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, _ = io.WriteString(w, body)
			})
			server.response.Store(&response)
			assertVerification(t, New(server.issuer, server.Client().Transport), token, ErrInvalidCredential)
		})
	}
	var hanging http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		<-r.Context().Done()
	})
	server.response.Store(&hanging)
	verifier := New(server.issuer, server.Client().Transport)
	verifier.client.Timeout = 50 * time.Millisecond
	assertVerification(t, verifier, token, ErrIssuerUnavailable)
}

func TestIssuerAsymmetricAlgorithms(t *testing.T) {
	server := newKeyServer(t)
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P521(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edPublic, edPrivate, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		algorithm       jose.SignatureAlgorithm
		private, public any
	}{
		{jose.ES512, ecKey, &ecKey.PublicKey},
		{jose.RS256, rsaKey, &rsaKey.PublicKey},
		{jose.RS512, rsaKey, &rsaKey.PublicKey},
		{jose.EdDSA, edPrivate, edPublic},
	} {
		t.Run(string(tc.algorithm), func(t *testing.T) {
			signer, err := jose.NewSigner(jose.SigningKey{Algorithm: tc.algorithm, Key: tc.private},
				(&jose.SignerOptions{}).WithHeader("kid", "fixture").WithHeader("jku", "https://untrusted.invalid/keys"))
			if err != nil {
				t.Fatal(err)
			}
			payload, err := json.Marshal(testissuer.Claims(server.issuer, "owner@example.test", time.Now(), time.Minute))
			if err != nil {
				t.Fatal(err)
			}
			msg, err := signer.Sign(payload)
			if err != nil {
				t.Fatal(err)
			}
			token, err := msg.CompactSerialize()
			if err != nil {
				t.Fatal(err)
			}
			var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				err := json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{Key: tc.public, KeyID: "fixture"}}})
				if err != nil {
					t.Error(err)
				}
			})
			server.response.Store(&handler)
			assertVerification(t, New(server.issuer, server.Client().Transport), "Bearer "+token, nil)
		})
	}
}
