package testissuer_test

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func TestIssuerFixtureHTTPS(t *testing.T) {
	server := httptest.NewUnstartedServer(nil)
	issuer := "https://" + server.Listener.Addr().String() + "/auth/v1"
	directory := filepath.Join(t.TempDir(), "issuer")
	if err := testissuer.Initialize(directory, issuer); err != nil {
		t.Fatal(err)
	}
	configured, originalKey, err := testissuer.Load(directory)
	if err != nil || configured != issuer {
		t.Fatalf("load fixture issuer = %s, %v", configured, err)
	}
	certificate, err := tls.LoadX509KeyPair(filepath.Join(directory, testissuer.LeafFile), filepath.Join(directory, testissuer.LeafKeyFile))
	if err != nil {
		t.Fatal(err)
	}
	ca, err := os.ReadFile(filepath.Join(directory, testissuer.CAFile))
	roots := x509.NewCertPool()
	if err != nil || !roots.AppendCertsFromPEM(ca) {
		t.Fatal("could not install fixture CA in test client")
	}
	server.TLS = &tls.Config{Certificates: []tls.Certificate{certificate}}
	if err := testissuer.Rotate(directory); err != nil {
		t.Fatal(err)
	}
	_, rotated, err := testissuer.Load(directory)
	if err != nil || originalKey.Public().KeyID == rotated.Public().KeyID {
		t.Fatal("fixture did not rotate its signing key")
	}
	server.Config.Handler, err = testissuer.JWKSHandler(issuer, rotated)
	if err != nil {
		t.Fatal(err)
	}
	server.StartTLS()
	t.Cleanup(server.Close)
	transport := &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots}}
	t.Cleanup(transport.CloseIdleConnections)
	client := &http.Client{Transport: transport, Timeout: time.Second}
	res, err := client.Get(issuer + "/.well-known/jwks.json")
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	var set jose.JSONWebKeySet
	if err := json.NewDecoder(res.Body).Decode(&set); err != nil || res.StatusCode != 200 ||
		len(set.Keys) != 1 || !set.Keys[0].IsPublic() || set.Keys[0].KeyID != rotated.Public().KeyID {
		t.Fatalf("unexpected fixture JWKS: status %d, decode error %v", res.StatusCode, err)
	}
	now := time.Now()
	verifier := cloudauth.New(issuer, transport)
	for user, email := range map[string]string{"owner": testissuer.OwnerEmail, "nonowner": testissuer.NonownerEmail} {
		token, err := rotated.Mint(issuer, user, now, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		caller, err := verifier.VerifyBearer(t.Context(), "Bearer "+token, cloudauth.RESTAudience)
		if err != nil || caller.Email() != email {
			t.Fatalf("fixture caller = %q, %v; want %s", caller.Email(), err, email)
		}
		signed, err := jose.ParseSignedCompact(token, []jose.SignatureAlgorithm{jose.ES256})
		if err != nil {
			t.Fatal(err)
		}
		payload, err := signed.Verify(set.Keys[0].Key)
		var claims struct{ Exp int64 }
		if err != nil || json.Unmarshal(payload, &claims) != nil || claims.Exp != now.Add(time.Minute).Unix() {
			t.Fatal("fixture did not set the requested short lifetime")
		}
	}
	if _, err := rotated.Mint(issuer, "owner", now, testissuer.MaxLifetime+time.Second); err == nil {
		t.Fatal("fixture accepted excessive token lifetime")
	}
	old, err := originalKey.Mint(issuer, "owner", now, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := verifier.VerifyBearer(t.Context(), "Bearer "+old, cloudauth.RESTAudience); !errors.Is(err, cloudauth.ErrInvalidCredential) {
		t.Fatalf("old signing key unexpectedly authorized: %v", err)
	}
}
