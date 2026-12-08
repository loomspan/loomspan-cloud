package cloudbackend

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testfs"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const quotaTestNamespace = "u1-quota"

type quotaReplacementStore struct {
	*applicationSpy
	first Application
}

func (store quotaReplacementStore) findAccessible(ctx context.Context, email, namespace string, includeSkillRoles bool) (applicationAccess, error) {
	got, err := store.applicationSpy.findAccessible(ctx, email, namespace, includeSkillRoles)
	if err == nil && store.lookups == 1 {
		got.app = store.first
	}
	return got, err
}

func newQuotaReadTestRuntime(t *testing.T, store applicationStore, root string) (*Backend, *RuntimeState, *restIssuer) {
	t.Helper()
	backend, issuer := New(), newRESTIssuer(t)
	state := routeRuntime(backend, issuer, store)
	state.setPublicOrigin(fixtureCloudOrigin)
	state.Reloadable = savedUploadQuotas(t, 111, "")
	state.SavedUploads = savedupload.New(root, traceanalysis.New(), 0)
	state.retentionUsage = &retentionUsageStore{entries: make(map[string]retentionUsageEntry)}
	return backend, state, issuer
}

func TestApplicationQuotaReadScope(t *testing.T) {
	old := Application{Namespace: quotaTestNamespace, historyID: "original"}
	store := quotaReplacementStore{&applicationSpy{app: Application{Namespace: quotaTestNamespace, historyID: "replacement"}}, old}
	root := testfs.PhysicalTempDir(t)
	backend, state, issuer := newQuotaReadTestRuntime(t, store, root)
	state.retentionUsage.record(retentionCreation{old.Namespace, old.historyID}, quotaTestReport())
	directory := filepath.Join(root, "ns-"+quotaTestNamespace)
	if err := os.Mkdir(directory, 0700); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("the replacement creation's committed physical bytes")
	if err := os.WriteFile(filepath.Join(directory, savedupload.IDForTrace("replacement")+".ndjson"), replacement, 0600); err != nil {
		t.Fatal(err)
	}
	path := createApplicationPath + "/" + quotaTestNamespace + "/quotas"
	startup := httptest.NewRecorder()
	New().servingHandler().ServeHTTP(startup, httptest.NewRequest(http.MethodGet, path, nil))
	assertMessage(t, startup.Code, startup.Header().Get("Content-Type"), startup.Body.Bytes(), 503)
	if !strings.Contains(startup.Body.String(), "Cloud is starting. Retry the request.") {
		t.Fatalf("unexpected startup problem: %s", startup.Body)
	}
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	read := func() publishHTTPResult {
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, createRequest(http.MethodGet, path, bearer, ""))
		return publishHTTPResult{status: response.Code, body: response.Body.Bytes()}
	}
	first := read()
	first.want(t, 404, "Application not found.")
	if strings.Contains(string(first.body), "usedBytes") || store.lookups != 2 {
		t.Fatalf("unexpected scope check result: %s, lookups=%d", first.body, store.lookups)
	}
	assertQuotaRows(t, read(), expectedQuotaRows(len(replacement), "111", quotaDefault, quotaDefault, nil))
	if err := os.Rename(directory, directory+"-held"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(directory, []byte("not an upload directory"), 0600); err != nil {
		t.Fatal(err)
	}
	store.lookups = 0
	read().want(t, 404, "Application not found.")
	store.lookupErr = errors.New("fixture access lookup failed")
	read().want(t, 503, "Could not verify access to the application. Retry the request.")
}

func TestApplicationQuotaStorageUnavailable(t *testing.T) {
	store := &applicationSpy{app: Application{Namespace: quotaTestNamespace}}
	root := testfs.PhysicalTempDir(t)
	backend, state, issuer := newQuotaReadTestRuntime(t, store, root)
	logs := new(retentionLogBuffer)
	state.logger = slog.New(slog.NewJSONHandler(logs, nil))
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	fixture := quotaIntegration{retentionIntegration: retentionIntegration{ctx: t.Context(), origin: server.URL, issuer: issuer},
		manager: issuer.bearer(t, testissuer.OwnerEmail)}
	claims := issuer.claims(testissuer.OwnerEmail)
	claims["aud"] = state.mcpResource
	fixture.session = cloudMCPSession(t, server.URL, signREST(t, issuer.key, claims))
	fixture.check(t, quotaTestNamespace, expectedQuotaRows(0, "111", quotaDefault, quotaDefault, nil))
	fault := filepath.Join(root, "ns-"+quotaTestNamespace)
	if err := os.WriteFile(fault, []byte("not an upload directory"), 0600); err != nil {
		t.Fatal(err)
	}
	assertQuotaProblems(t, readQuotaREST(t, fixture.retentionIntegration, quotaTestNamespace, fixture.manager), fixture.callMCP(t, quotaTestNamespace))
	if got := logs.String(); !strings.Contains(got, "Cloud application quota storage scan failed") ||
		!strings.Contains(got, `"error":"unsafe saved upload storage"`) || !strings.Contains(got, quotaTestNamespace) {
		t.Fatalf("underlying storage failure was not logged: %s", got)
	}
	if err := os.Remove(fault); err != nil {
		t.Fatal(err)
	}
	fixture.check(t, quotaTestNamespace, expectedQuotaRows(0, "111", quotaDefault, quotaDefault, nil))
}
