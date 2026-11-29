package applicationclient

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestCloudTransportUsesInstallationMTLSAndPodIP(t *testing.T) {
	const dns = "execution-engine.loomspan-engine.svc"
	const clientURI = "spiffe://loomspan-cloud/management/backend"
	key := testCredential(strings.Repeat("a", 64))
	root := newCloudTestAuthority(t, 1)
	otherRoot := newCloudTestAuthority(t, 2)
	serverLeaf := root.issue(t, 3, x509.ExtKeyUsageServerAuth, dns, "")
	goodClient := root.issue(t, 4, x509.ExtKeyUsageClientAuth, "", clientURI)
	wrongClient := root.issue(t, 5, x509.ExtKeyUsageClientAuth, "", "spiffe://loomspan-cloud/engine/readiness")
	roots := x509.NewCertPool()
	roots.AddCert(root.certificate)
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS.ServerName != dns {
			t.Error("Pod request did not use stable TLS DNS identity")
		}
		uris := r.TLS.PeerCertificates[0].URIs
		if len(uris) != 1 || uris[0].String() != clientURI {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		if r.Header.Get(APIKeyHeader) != string(key) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"status":401,"code":"LOOMSPAN_API_KEY_REJECTED","message":"API key rejected"}`))
			return
		}
		w.Header().Set(InstanceIDHeader, "11111111-1111-4111-8111-111111111111")
		_, _ = w.Write(validInstanceBody("locked"))
	}))
	server.TLS = &tls.Config{Certificates: []tls.Certificate{serverLeaf}, ClientCAs: roots, ClientAuth: tls.RequireAndVerifyClientCert}
	server.StartTLS()
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	for _, tc := range []struct {
		name, sni string
		root      cloudTestAuthority
		cert      tls.Certificate
		key       Credential
		want      FailureKind
		category  TransportCategory
	}{
		{"valid direct Pod IP", dns, root, goodClient, key, "", ""},
		{"wrong DNS", "another.loomspan-engine.svc", root, goodClient, key, FailureUnavailable, CategoryTLSHostname},
		{"untrusted peer", dns, otherRoot, goodClient, key, FailureUnavailable, CategoryTLSUntrustedIssuer},
		{"wrong URI", dns, root, wrongClient, key, FailureAccess, ""},
		{"wrong key", dns, root, goodClient, testCredential(strings.Repeat("b", 64)), FailureAuthentication, ""},
		{"missing key", dns, root, goodClient, nil, FailureAuthentication, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			policy := testPolicy()
			policy.CABundlePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: tc.root.certificate.Raw})
			policy.CloudTLS = &CloudTLS{ServerName: tc.sni, Certificate: tc.cert}
			client, err := New(address, policy, "locked")
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			snapshot, err := client.Probe(t.Context(), tc.key)
			if tc.want == "" {
				if err != nil || snapshot.InstanceID == "" || snapshot.Namespaces == nil {
					t.Fatalf("valid installation peer failed: %v", err)
				}
				if _, _, err := client.Get(t.Context(), "https://another.loomspan-engine.svc/", 128, key); err == nil {
					t.Fatal("Cloud client accepted a different authority")
				}
				return
			}
			var failure *Failure
			if !errors.As(err, &failure) || failure.Kind != tc.want || tc.category != "" && failure.Category != tc.category {
				t.Fatalf("unexpected failure: %+v", failure)
			}
		})
	}
	withoutClient := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: dns}}}
	defer withoutClient.CloseIdleConnections()
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	request, _ := http.NewRequestWithContext(ctx, http.MethodGet, address.InstanceEndpoint(), nil)
	request.Header.Set(APIKeyHeader, string(key))
	if response, err := withoutClient.Do(request); err == nil {
		response.Body.Close()
		t.Fatal("correct Console key bypassed client TLS")
	}
}

type cloudTestAuthority struct {
	certificate *x509.Certificate
	key         *ecdsa.PrivateKey
}

func newCloudTestAuthority(t *testing.T, serial int64) cloudTestAuthority {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour)}
	raw, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	root, err := x509.ParseCertificate(raw)
	if err != nil {
		t.Fatal(err)
	}
	return cloudTestAuthority{certificate: root, key: key}
}

func (issuer cloudTestAuthority) issue(t *testing.T, serial int64, usage x509.ExtKeyUsage, dns, uri string) tls.Certificate {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), ExtKeyUsage: []x509.ExtKeyUsage{usage},
		NotBefore: time.Now().Add(-time.Hour), NotAfter: time.Now().Add(time.Hour), KeyUsage: x509.KeyUsageDigitalSignature}
	if dns != "" {
		template.DNSNames = []string{dns}
	}
	if uri != "" {
		identity, err := url.Parse(uri)
		if err != nil {
			t.Fatal(err)
		}
		template.URIs = []*url.URL{identity}
	}
	raw, err := x509.CreateCertificate(rand.Reader, template, issuer.certificate, key.Public(), issuer.key)
	if err != nil {
		t.Fatal(err)
	}
	return tls.Certificate{Certificate: [][]byte{raw, issuer.certificate.Raw}, PrivateKey: key}
}
