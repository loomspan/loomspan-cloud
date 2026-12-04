package applicationclient

import (
	"context"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type testCredential []byte

func (credential testCredential) Apply(request *http.Request) error {
	if err := ValidateCredential(credential); err != nil {
		return err
	}
	request.Header.Set(APIKeyHeader, string(credential))
	return nil
}

func testPolicy() NetworkPolicy {
	return NetworkPolicy{
		ConnectTimeout: time.Second, ResponseHeaderTimeout: time.Second, RequestTimeout: time.Second,
	}
}

func TestInstanceRequestSendsExactlyOneBoundedCredentialHeader(t *testing.T) {
	key := testCredential(strings.Repeat("k", 32))
	var received http.Header
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		received = request.Header.Clone()
		response.Header().Set(InstanceIDHeader, "11111111-1111-4111-8111-111111111111")
		_, _ = response.Write(validInstanceBody("1.0.0-beta.10-SNAPSHOT"))
	}))
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	client, err := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	if _, err := client.Probe(context.Background(), key); err != nil {
		t.Fatal(err)
	}
	if values := received.Values(APIKeyHeader); len(values) != 1 || values[0] != string(key) {
		t.Fatal("selected request did not receive exactly one application key")
	}
	if received.Get("Accept-Encoding") != "identity" {
		t.Fatalf("unexpected encoding request: %q", received.Get("Accept-Encoding"))
	}
	for _, invalid := range [][]byte{
		[]byte(strings.Repeat("x", 31)), []byte(strings.Repeat("x", 513)), []byte(strings.Repeat("x", 31) + " "),
	} {
		if _, err := client.Probe(context.Background(), testCredential(invalid)); err == nil {
			t.Fatalf("accepted invalid key length=%d", len(invalid))
		}
	}
}

func TestClientConsumesCommittedInstanceFixtureOnlyAfterExactCompatibility(t *testing.T) {
	fixture, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "instance-status.json"))
	if err != nil {
		t.Fatal(err)
	}
	var value map[string]any
	if err := json.Unmarshal(fixture, &value); err != nil {
		t.Fatal(err)
	}
	expected, ok := value["consoleCompatibilityVersion"].(string)
	if !ok || expected == "" {
		t.Fatal("Framework fixture has no compatibility version")
	}
	instance := serveBody(t, fixture, expected)
	if instance.InstanceID != "11111111-1111-4111-8111-111111111111" || !instance.LiveMonitoringAvailable {
		t.Fatalf("unexpected instance: %#v", instance)
	}
	if len(instance.Namespaces) != 3 || instance.Namespaces[0].PublicationVersion != nil ||
		instance.Namespaces[1].GenerationID != "generation-empty" || *instance.Namespaces[1].PublicationVersion != "P7" ||
		instance.Namespaces[1].TracePersistencePolicy != "ALWAYS" || instance.Namespaces[1].MissionTimeout != "70.125s" ||
		instance.Namespaces[0].PriorGenerationsDrained || !instance.Namespaces[1].PriorGenerationsDrained {
		t.Fatal("pinned snapshot publication identity was lost")
	}
	value["consoleCompatibilityVersion"] = "0.1.0"
	value["instanceId"] = 4
	mismatch, _ := json.Marshal(value)
	failure := serveFailure(t, mismatch, expected)
	if failure.Kind != FailureIncompatible || failure.Observed != "0.1.0" {
		t.Fatalf("unexpected mismatch: %#v", failure)
	}
}

func TestInstancePreservesNamespacePublicationIdentity(t *testing.T) {
	const jvm = "11111111-1111-4111-8111-111111111111"
	const validRow = `{"namespace":"sales","generationId":"opaque generation","publicationVersion":"P7:opaque","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}`
	const field = `,"namespaces":[]`
	client := &Client{expectedVersion: "locked"}
	decode := func(namespaces string) (Instance, error) {
		return client.decodeInstance([]string{jvm}, []byte(strings.Replace(string(validInstanceBody("locked")), field, namespaces, 1)))
	}
	snapshot, err := decode(`,"namespaces":[` + validRow + `]`)
	if err != nil {
		t.Fatal(err)
	}
	row := snapshot.Namespaces[0]
	if row.Namespace != "sales" || row.GenerationID != "opaque generation" || *row.PublicationVersion != "P7:opaque" ||
		row.TracePersistencePolicy != "ONERROR" || row.MissionTimeout != "60s" || !row.PriorGenerationsDrained {
		t.Fatal("snapshot discarded opaque publication fields")
	}
	pending, err := decode(`,"namespaces":[` + strings.Replace(validRow, `"priorGenerationsDrained":true`, `"priorGenerationsDrained":false`, 1) + "]")
	if err != nil || pending.Namespaces[0].PriorGenerationsDrained {
		t.Fatalf("false drain was lost: %v", err)
	}
	for _, input := range []string{`null`, `0`, `"true"`, `{}`, `[]`} {
		changed := strings.Replace(validRow, `"priorGenerationsDrained":true`, `"priorGenerationsDrained":`+input, 1)
		if _, err := decode(`,"namespaces":[` + changed + "]"); err == nil {
			t.Fatalf("invalid drain accepted: %s", input)
		}
	}
	for _, timeout := range []string{"0.000000001s", "9223372036854775807.999999999s"} {
		changed := strings.Replace(validRow, "60s", timeout, 1)
		snapshot, err := decode(`,"namespaces":[` + changed + "]")
		if err != nil || snapshot.Namespaces[0].MissionTimeout != timeout {
			t.Fatalf("snapshot did not preserve missionTimeout %q: %v", timeout, err)
		}
	}
	for _, input := range []string{`null`, `60`, `""`, `"60"`, `"0s"`, `"0.000s"`, `"0.0000000001s"`, `"-1s"`, `"invalid"`} {
		changed := strings.Replace(validRow, `"60s"`, input, 1)
		if _, err := decode(`,"namespaces":[` + changed + "]"); err == nil {
			t.Fatalf("invalid missionTimeout accepted: %s", input)
		}
	}
	for _, invalid := range []string{
		"", `,"namespaces":null`, `,"namespaces":{}`, `,"namespaces":[null]`,
		`,"namespaces":[` + validRow + "," + validRow + "]",
		`,"namespaces":[` + strings.Replace(validRow, `"publicationVersion":"P7:opaque",`, "", 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `"P7:opaque"`, `42`, 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `"P7:opaque"`, `" "`, 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `"opaque generation"`, "null", 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `"ONERROR"`, `"UNKNOWN"`, 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `,"missionTimeout":"60s"`, "", 1) + "]",
		`,"namespaces":[` + strings.Replace(validRow, `,"priorGenerationsDrained":true`, "", 1) + "]",
	} {
		if _, err := decode(invalid); err == nil {
			t.Fatalf("invalid namespaces accepted: %s", invalid)
		}
	}
}

func TestTransportUsesDirectSelectedAuthorityAndNeverFollowsRedirect(t *testing.T) {
	var redirected bool
	receiver := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { redirected = true }))
	defer receiver.Close()
	selected := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		http.Redirect(response, &http.Request{}, receiver.URL, http.StatusTemporaryRedirect)
	}))
	defer selected.Close()
	t.Setenv("HTTP_PROXY", receiver.URL)
	address, _ := NormalizeAddress(selected.URL)
	client, _ := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
	defer client.Close()
	_, err := client.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
	failure, ok := err.(*Failure)
	if !ok || failure.Category != CategoryRedirect || redirected {
		t.Fatalf("redirect behavior failure=%v redirected=%v", err, redirected)
	}
}

func TestProbeReturnsCallerCancellationWithoutTransportRetryClassification(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, request *http.Request) {
		close(started)
		<-request.Context().Done()
	}))
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	client, _ := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
	defer client.Close()

	parent, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		_, err := client.Probe(parent, testCredential(strings.Repeat("k", 32)))
		result <- err
	}()
	<-started
	cancel()
	if err := <-result; !errors.Is(err, context.Canceled) {
		t.Fatalf("caller cancellation was classified as a transport failure: %v", err)
	}
}

func TestClientMapsJavaProblemsAndGenericUpstreamFailuresPrecisely(t *testing.T) {
	root := filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest")
	entries, err := filepath.Glob(filepath.Join(root, "problem-*.json"))
	if err != nil || len(entries) == 0 {
		t.Fatalf("problem fixture inventory unavailable: %v", err)
	}
	for _, path := range entries {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var problem struct {
			Status int    `json:"status"`
			Code   string `json:"code"`
		}
		if err := json.Unmarshal(body, &problem); err != nil {
			t.Fatal(err)
		}
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(problem.Status)
			_, _ = response.Write(body)
		}))
		address, _ := NormalizeAddress(server.URL)
		client, _ := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
		_, probeErr := client.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
		client.Close()
		server.Close()
		failure, ok := probeErr.(*Failure)
		if !ok {
			t.Fatalf("%s did not produce a typed failure: %v", filepath.Base(path), probeErr)
		}
		if problem.Code == "LOOMSPAN_API_KEY_REJECTED" && failure.Kind != FailureAuthentication {
			t.Fatalf("recognized key rejection mapped to %s", failure.Kind)
		}
	}

	for _, status := range []int{http.StatusUnauthorized, http.StatusForbidden} {
		server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
			response.WriteHeader(status)
			_, _ = response.Write([]byte(`{"status":` + fmt.Sprint(status) + `,"code":"UPSTREAM","message":"blocked"}`))
		}))
		address, _ := NormalizeAddress(server.URL)
		client, _ := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
		_, probeErr := client.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
		client.Close()
		server.Close()
		if failure := probeErr.(*Failure); failure.Kind != FailureAccess {
			t.Fatalf("generic %d mapped to %s", status, failure.Kind)
		}
	}
}

func TestTransportUsesOptionalCustomCAWithoutWeakeningVerification(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set(InstanceIDHeader, "11111111-1111-4111-8111-111111111111")
		_, _ = response.Write(validInstanceBody("1.0.0-beta.10-SNAPSHOT"))
	}))
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	untrusted, _ := New(address, testPolicy(), "1.0.0-beta.10-SNAPSHOT")
	_, err := untrusted.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
	untrusted.Close()
	failure, ok := err.(*Failure)
	if !ok || failure.Category != CategoryTLSUntrustedIssuer {
		t.Fatalf("untrusted certificate classification=%v", err)
	}
	policy := testPolicy()
	policy.CABundlePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	trusted, err := New(address, policy, "1.0.0-beta.10-SNAPSHOT")
	if err != nil {
		t.Fatal(err)
	}
	defer trusted.Close()
	if _, err := trusted.Probe(context.Background(), testCredential(strings.Repeat("k", 32))); err != nil {
		t.Fatal(err)
	}
	wrongAddress, _ := NormalizeAddress(strings.Replace(server.URL, "127.0.0.1", "localhost", 1))
	wrongHost, _ := New(wrongAddress, policy, "1.0.0-beta.10-SNAPSHOT")
	defer wrongHost.Close()
	_, err = wrongHost.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
	if failure, ok := err.(*Failure); !ok || failure.Category != CategoryTLSHostname {
		t.Fatalf("hostname verification was weakened: %v", err)
	}
}

func TestTLSValidityFailuresRetainExpiredAndNotYetValidCategories(t *testing.T) {
	now := time.Now()
	notYetValid := classifyTransport(x509.CertificateInvalidError{
		Cert: &x509.Certificate{
			NotBefore: now.Add(time.Hour),
			NotAfter:  now.Add(2 * time.Hour),
		},
		Reason: x509.Expired,
	})
	if notYetValid.Category != CategoryTLSNotYetValid || notYetValid.Retryable {
		t.Fatalf("not-yet-valid certificate classification=%#v", notYetValid)
	}
	expired := classifyTransport(x509.CertificateInvalidError{
		Cert:   &x509.Certificate{NotBefore: now.Add(-2 * time.Hour), NotAfter: now.Add(-time.Hour)},
		Reason: x509.Expired,
	})
	if expired.Category != CategoryTLSExpired || expired.Retryable {
		t.Fatalf("expired certificate classification=%#v", expired)
	}
}

func serveBody(t *testing.T, body []byte, expected string) Instance {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set(InstanceIDHeader, "11111111-1111-4111-8111-111111111111")
		_, _ = response.Write(body)
	}))
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	client, _ := New(address, testPolicy(), expected)
	defer client.Close()
	instance, err := client.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
	if err != nil {
		t.Fatal(err)
	}
	return instance
}

func serveFailure(t *testing.T, body []byte, expected string) *Failure {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		response.Header().Set(InstanceIDHeader, "11111111-1111-4111-8111-111111111111")
		_, _ = response.Write(body)
	}))
	defer server.Close()
	address, _ := NormalizeAddress(server.URL)
	client, _ := New(address, testPolicy(), expected)
	defer client.Close()
	_, err := client.Probe(context.Background(), testCredential(strings.Repeat("k", 32)))
	failure, ok := err.(*Failure)
	if !ok {
		t.Fatalf("expected failure, got %v", err)
	}
	return failure
}

func validInstanceBody(version string) []byte {
	return []byte(`{"instanceId":"11111111-1111-4111-8111-111111111111","consoleCompatibilityVersion":"` + version + `","observedAt":"2026-07-25T12:00:00Z","liveMonitoringAvailable":true,"namespaces":[]}`)
}
