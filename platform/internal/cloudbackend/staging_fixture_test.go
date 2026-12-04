package cloudbackend

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"database/sql"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

const stageNamespace = "u1-sales"
const stageKey = "test-engine-console-key-0123456789"
const validEngineReport = `{"valid":true,"issues":[],"skills":[{"namespace":"u1-sales","localName":"echo","kind":"EXECUTOR"}]}`
const invalidEngineReport = `{"valid":false,"issues":[{"severity":"ERROR","sourceName":"loomspan/skills/file.yaml","message":"Unknown executor","fieldPath":"executor"}],"skills":[]}`

type immutableStageApplication struct {
	unimplementedSkillRoleStore
	unimplementedIntegrationStore
	app Application
}

func (store immutableStageApplication) create(context.Context, string, string) (Application, bool, error) {
	return Application{}, false, sql.ErrNoRows
}

func (store immutableStageApplication) findAccessible(_ context.Context, email, namespace string, _ bool) (applicationAccess, error) {
	if email != testissuer.OwnerEmail || namespace != store.app.Namespace {
		return applicationAccess{}, sql.ErrNoRows
	}
	return applicationAccess{app: store.app, role: OwnerRole}, nil
}

func (immutableStageApplication) discover(context.Context, string) ([]discoverableApplication, error) {
	return nil, sql.ErrNoRows
}

func (store immutableStageApplication) findCurrent(_ context.Context, namespace string) (Application, error) {
	if namespace != store.app.Namespace {
		return Application{}, sql.ErrNoRows
	}
	return store.app, nil
}

func (immutableStageApplication) listMembers(context.Context, string) ([]applicationMember, error) {
	return nil, sql.ErrNoRows
}

func (immutableStageApplication) changeMember(context.Context, Application, string, *ApplicationRole) (membershipChange, error) {
	return membershipChange{}, sql.ErrNoRows
}

type stageEntry struct{ name, content string }

func stageArchive(t *testing.T, namespace, execution string, entries ...stageEntry) []byte {
	t.Helper()
	files := []stageEntry{
		{"SKILL.md", "---\nname: " + namespace + "\ndescription: Use this fixture to verify staging.\n---\nProvide an input to echo.\n"},
		{"loomspan/execution.yaml", execution},
	}
	return stageZIPEntries(t, namespace, append(files, entries...))
}

func stageZIPEntries(t *testing.T, namespace string, files []stageEntry) []byte {
	t.Helper()
	var data bytes.Buffer
	w := zip.NewWriter(&data)
	for _, entry := range files {
		part, err := w.CreateHeader(&zip.FileHeader{Name: namespace + "/" + entry.name, Method: zip.Store})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := io.WriteString(part, entry.content); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return data.Bytes()
}

func stageURL(base, namespace string) string {
	return base + createApplicationPath + "/" + namespace + "/staging"
}

func stageRequest(ctx context.Context, url, bearer string, data io.Reader) *http.Request {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, data)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Content-Type", "application/zip")
	if bearer != "" {
		req.Header.Set("Authorization", bearer)
	}
	return req
}

type stageHTTPResult struct {
	status int
	header http.Header
	body   []byte
	err    error
}

func sendStage(client *http.Client, req *http.Request) stageHTTPResult {
	res, err := client.Do(req)
	if err != nil {
		return stageHTTPResult{err: err}
	}
	defer res.Body.Close()
	data, err := io.ReadAll(res.Body)
	return stageHTTPResult{res.StatusCode, res.Header, data, err}
}

func (result stageHTTPResult) revision(t *testing.T, status string) stageResult {
	t.Helper()
	var wire stageResult
	if result.err != nil || result.status != http.StatusOK || json.Unmarshal(result.body, &wire) != nil ||
		wire.RevisionID == "" || wire.Validation.Status != status {
		t.Fatalf("Stage response = %d %s, %v, want 200 %s", result.status, result.body, result.err, status)
	}
	if status == "unavailable" {
		for _, absent := range []string{"engineReport", "cloudIssues", "missingVariables", "completedAt"} {
			if strings.Contains(string(result.body), absent) {
				t.Fatalf("unavailable Stage disclosed partial results: %s", result.body)
			}
		}
		if !strings.Contains(wire.Validation.Message, "remains staged") || !strings.Contains(wire.Validation.Message, "explicit Publish") {
			t.Fatalf("unavailable Stage lacks next steps: %s", result.body)
		}
	} else if wire.Validation.CompletedAt == nil || wire.Validation.CompletedValidation == nil || wire.Validation.EngineReport.Issues == nil ||
		wire.Validation.EngineReport.Skills == nil || wire.Validation.CloudIssues == nil || wire.Validation.MissingVariables == nil {
		t.Fatalf("completed Stage omitted fields or array shape: %s", result.body)
	}
	return wire
}

type memoryStageReport struct {
	report    *CompletedValidation
	checkedAt time.Time
}

type memoryStagingStore struct {
	mu       sync.Mutex
	apps     map[string]stagedRevision
	reports  map[revisionKey]memoryStageReport
	accepted int
	captured []byte
}

func makeMemoryStagingStore() *memoryStagingStore {
	return &memoryStagingStore{apps: make(map[string]stagedRevision), reports: make(map[revisionKey]memoryStageReport)}
}

func (store *memoryStagingStore) accept(_ context.Context, app Application, actor string, digest [sha256.Size]byte, data []byte) (stagedRevision, Application, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	store.accepted++
	store.captured = bytes.Clone(data)
	current := store.apps[app.Namespace]
	if current.Digest != digest {
		current = stagedRevision{Namespace: app.Namespace, ID: fmt.Sprint(store.accepted), Digest: digest, Actor: actor}
		store.apps[app.Namespace] = current
	}
	if saved, ok := store.reports[revisionKey{app.Namespace, current.ID}]; ok {
		current.Report, current.CheckedAt = saved.report, &saved.checkedAt
	}
	return current, app, nil
}

func (store *memoryStagingStore) selectRevision(context.Context, revisionKey) (Application, [sha256.Size]byte, error) {
	return Application{}, [sha256.Size]byte{}, sql.ErrNoRows
}

func (store *memoryStagingStore) readPack(string, [sha256.Size]byte) ([]byte, error) {
	return nil, errPackMissing
}

func (store *memoryStagingStore) completed(_ context.Context, key revisionKey) (*CompletedValidation, *time.Time, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	saved, ok := store.reports[key]
	if !ok {
		return nil, nil, nil
	}
	return saved.report, &saved.checkedAt, nil
}

func (store *memoryStagingStore) saveReport(_ context.Context, key revisionKey, report *CompletedValidation) (time.Time, error) {
	store.mu.Lock()
	defer store.mu.Unlock()
	checkedAt := time.Now().UTC()
	store.reports[key] = memoryStageReport{report, checkedAt}
	return checkedAt, nil
}

type stageFixtureTLS struct {
	caPEM, certPEM, keyPEM []byte
	server, management     tls.Certificate
	roots                  *x509.CertPool
	issueClient            func(int64, string) tls.Certificate
}

func makeStageTLS(t *testing.T) stageFixtureTLS {
	return makePeerFixtureTLS(t, engineServerName, "spiffe://loomspan-cloud/management/backend")
}

func makePeerFixtureTLS(t *testing.T, serverName, clientURI string) stageFixtureTLS {
	t.Helper()
	newKey := func() *ecdsa.PrivateKey {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		return key
	}
	now := time.Now()
	rootKey := newKey()
	ca := &x509.Certificate{SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Stage fixture CA"}, IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign, NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour)}
	sign := func(cert, issuer *x509.Certificate, key, signer *ecdsa.PrivateKey) []byte {
		der, err := x509.CreateCertificate(rand.Reader, cert, issuer, key.Public(), signer)
		if err != nil {
			t.Fatal(err)
		}
		return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	}
	caPEM := sign(ca, ca, rootKey, rootKey)
	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(caPEM) {
		t.Fatal("load fixture CA")
	}
	leaf := func(serial int64, usage x509.ExtKeyUsage, dns []string, uris []*url.URL) (tls.Certificate, []byte, []byte) {
		key := newKey()
		cert := &x509.Certificate{
			SerialNumber: big.NewInt(serial), KeyUsage: x509.KeyUsageDigitalSignature,
			Subject:     pkix.Name{CommonName: fmt.Sprintf("Stage fixture leaf %d", serial)},
			ExtKeyUsage: []x509.ExtKeyUsage{usage}, DNSNames: dns, URIs: uris,
			NotBefore: now.Add(-time.Hour), NotAfter: now.Add(time.Hour),
		}
		certPEM := sign(cert, ca, key, rootKey)
		der, err := x509.MarshalPKCS8PrivateKey(key)
		if err != nil {
			t.Fatal(err)
		}
		keyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
		pair, err := tls.X509KeyPair(certPEM, keyPEM)
		if err != nil {
			t.Fatal(err)
		}
		return pair, certPEM, keyPEM
	}
	issueClient := func(serial int64, identity string) tls.Certificate {
		uri, err := url.Parse(identity)
		if err != nil {
			t.Fatal(err)
		}
		certificate, _, _ := leaf(serial, x509.ExtKeyUsageClientAuth, nil, []*url.URL{uri})
		return certificate
	}
	server, certPEM, keyPEM := leaf(2, x509.ExtKeyUsageServerAuth, []string{serverName}, nil)
	return stageFixtureTLS{caPEM, certPEM, keyPEM, server, issueClient(3, clientURI), roots, issueClient}
}

func (fixture stageFixtureTLS) peer(t *testing.T, handler http.HandlerFunc) string {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.TLS = &tls.Config{Certificates: []tls.Certificate{fixture.server}, ClientCAs: fixture.roots, ClientAuth: tls.RequireAndVerifyClientCert}
	server.StartTLS()
	t.Cleanup(server.Close)
	return server.URL
}

func (fixture stageFixtureTLS) client(t *testing.T, peer, version string) *applicationclient.Client {
	t.Helper()
	address, err := applicationclient.NormalizeAddress(peer)
	if err != nil {
		t.Fatal(err)
	}
	client, err := applicationclient.New(address, applicationclient.NetworkPolicy{
		ConnectTimeout: 5 * time.Second, ResponseHeaderTimeout: 10 * time.Second, RequestTimeout: 10 * time.Second,
		CABundlePEM: fixture.caPEM,
		CloudTLS:    &applicationclient.CloudTLS{ServerName: engineServerName, Certificate: fixture.management},
	}, version)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	return client
}

func (fixture stageFixtureTLS) writeServerPEM(t *testing.T, dir string) {
	t.Helper()
	for filename, data := range map[string][]byte{"ca.pem": fixture.caPEM, "server.pem": fixture.certPEM, "server.key": fixture.keyPEM} {
		if err := os.WriteFile(filepath.Join(dir, filename), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
}
