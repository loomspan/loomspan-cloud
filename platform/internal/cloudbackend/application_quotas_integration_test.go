package cloudbackend

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

const quotaManager = "quota-manager@example.test"
const quotaCaller = "quota-caller@example.test"
const quotaDefault = "100000000"
const quotaHigh = "9223372036854775807"

type quotaRows = map[string]map[string]any

func expectedQuotaRows(manual int, manualLimit, engineLimit, packLimit string, report *retentionUsage) quotaRows {
	rows := quotaRows{
		"manualUploads":        {"usedBytes": strconv.Itoa(manual), "effectiveLimitBytes": manualLimit},
		"retainedEngineTraces": {"usedBytes": nil, "effectiveLimitBytes": engineLimit, "measuredAt": nil},
		"eligiblePackHistory":  {"usedBytes": nil, "effectiveLimitBytes": packLimit, "measuredAt": nil},
	}
	if report != nil {
		for name, observation := range map[string]retentionObservation{"retainedEngineTraces": report.Engine, "eligiblePackHistory": report.Packs} {
			rows[name]["usedBytes"] = strconv.FormatInt(observation.Bytes, 10)
			rows[name]["measuredAt"] = observation.MeasuredAt.Format(time.RFC3339Nano)
		}
	}
	return rows
}

func quotaTestReport() retentionUsage {
	at := time.Date(2026, 11, 3, 4, 0, 0, 123456789, time.UTC)
	return retentionUsage{retentionObservation{0, at}, retentionObservation{9007199254740993, at.Add(time.Minute + time.Nanosecond)}}
}

type quotaIntegration struct {
	retentionIntegration
	app, other             Application
	owner, manager, caller string
	session                *mcptest.Session
}

func startQuotaIntegration(t *testing.T, suffix string, browser bool) *quotaIntegration {
	t.Helper()
	base := startRetentionIntegration(t, suffix, nil, browser)
	fixture := &quotaIntegration{
		retentionIntegration: base, app: base.create(t, "alpha"), other: base.create(t, "beta"),
	}
	for email, bearer := range map[string]*string{testissuer.OwnerEmail: &fixture.owner, quotaManager: &fixture.manager, quotaCaller: &fixture.caller} {
		*bearer = signREST(t, base.issuer.key, testissuer.Claims(base.issuer.url, email, time.Now(), 5*time.Minute))
	}
	fixture.setRole(t, fixture.app.Namespace, quotaManager, ManagerRole)
	fixture.setRole(t, fixture.other.Namespace, quotaManager, ManagerRole)
	fixture.setRole(t, fixture.app.Namespace, quotaCaller, CallerRole)
	fixture.session = fixture.openMCP(t)
	return fixture
}

func (fixture quotaIntegration) setRole(t *testing.T, namespace, email string, role ApplicationRole) {
	t.Helper()
	membershipCall(t, fixture.ctx, fixture.origin, namespace, fixture.owner, http.MethodPut, "/members", memberBody(email, role)).want(t, 204)
}

func (fixture quotaIntegration) mcpBearer(t *testing.T) string {
	t.Helper()
	claims := fixture.issuer.claims(quotaManager)
	claims["aud"] = fixture.origin + mcpPath
	return signREST(t, fixture.issuer.key, claims)
}

func (fixture quotaIntegration) openMCP(t *testing.T) *mcptest.Session {
	t.Helper()
	return cloudMCPSession(t, fixture.origin, fixture.mcpBearer(t))
}

func (fixture quotaIntegration) callMCP(t *testing.T, namespace string) mcptest.ToolResult {
	t.Helper()
	got, err := fixture.session.CallResult(fixture.ctx, "get_application_quotas", mcpArgs{"applicationId": namespace})
	if err != nil {
		t.Fatalf("quota MCP transport failed: %v", err)
	}
	return got
}

func readQuotaREST(t *testing.T, fixture retentionIntegration, namespace, bearer string) publishHTTPResult {
	t.Helper()
	request, err := http.NewRequestWithContext(fixture.ctx, http.MethodGet,
		fixture.origin+"/api/cloud/v1/applications/"+namespace+"/quotas", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	if response.Header.Get("Cache-Control") != "no-store" || response.Header.Get("Content-Type") != "application/json" {
		t.Fatalf("GET quotas status = %d, response headers = %v", response.StatusCode, response.Header)
	}
	return publishHTTPResult{response.StatusCode, body, err}
}

func assertQuotaRows(t *testing.T, response publishHTTPResult, want quotaRows) {
	t.Helper()
	response.want(t, 200)
	var got quotaRows
	if err := json.Unmarshal(response.body, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("REST quotas = %s (%v), want %v", response.body, err, want)
	}
}

func (fixture quotaIntegration) check(t *testing.T, namespace string, want quotaRows) {
	t.Helper()
	assertQuotaRows(t, readQuotaREST(t, fixture.retentionIntegration, namespace, fixture.manager), want)
	if got := mcpDecode[quotaRows](t, fixture.callMCP(t, namespace)); !reflect.DeepEqual(got, want) {
		t.Fatalf("MCP quotas = %v, want %v", got, want)
	}
}

func assertQuotaProblems(t *testing.T, rest publishHTTPResult, mcp mcptest.ToolResult) {
	t.Helper()
	const message = "Application quotas are unavailable. Retry the request."
	rest.want(t, 503)
	mcpExpectError(t, mcp, message)
	want := map[string]string{"code": "LOCAL_STORAGE_UNAVAILABLE", "message": message}
	for _, payload := range [][]byte{rest.body, mcp.Structured} {
		var got map[string]string
		if err := json.Unmarshal(payload, &got); err != nil || !reflect.DeepEqual(got, want) {
			t.Fatalf("quota problem = %s (%v), want %v", payload, err, want)
		}
	}
}

func (fixture quotaIntegration) sendUpload(method, path string, data []byte) publishHTTPResult {
	return sendSavedCloud(fixture.ctx, fixture.origin, method, fixture.app.Namespace, path, fixture.manager, bytes.NewReader(data))
}

func (fixture quotaIntegration) save(data []byte, traceID string, overwrite bool) publishHTTPResult {
	return fixture.sendUpload(http.MethodPost, savedConfirmation(fixture.app.Namespace, "default", traceID, overwrite), data)
}

func (fixture quotaIntegration) report(t *testing.T, observation retentionUsage) {
	t.Helper()
	if err := fixture.client.report(fixture.ctx, selectionFor(fixture.app), observation); err != nil {
		t.Fatal(err)
	}
}

func quotaReloadFields(namespace, override string, permissionCheckSeconds int) string {
	return fmt.Sprintf(`  subscription-permission-check-interval: %ds
  quota-defaults: {manual-upload-bytes: 101, engine-trace-bytes: 202, pack-history-bytes: 303}
  application-overrides:
    %s: %s
`, permissionCheckSeconds, namespace, override)
}

func TestPostgresApplicationQuotas(t *testing.T) {
	fixture := startQuotaIntegration(t, "application_quotas", false)
	namespace := fixture.app.Namespace
	rest := func(namespace, bearer string) publishHTTPResult {
		return readQuotaREST(t, fixture.retentionIntegration, namespace, bearer)
	}
	defaults := expectedQuotaRows(0, quotaDefault, quotaDefault, quotaDefault, nil)
	t.Run("defaults", func(t *testing.T) {
		fixture.check(t, namespace, defaults)
		assertQuotaRows(t, rest(namespace, fixture.owner), defaults)
	})
	if t.Failed() {
		return
	}
	raw := savedUploadFixtureBytes(t)
	fixture.save(raw, savedFixtureTraceID, false).want(t, 200)
	observation := quotaTestReport()
	fixture.report(t, observation)
	fixture.check(t, namespace, expectedQuotaRows(len(raw), quotaDefault, quotaDefault, quotaDefault, &observation))
	older := observation
	older.Packs.MeasuredAt = older.Packs.MeasuredAt.Add(-time.Second)
	if err := fixture.client.report(fixture.ctx, selectionFor(fixture.app), older); err == nil || !strings.Contains(err.Error(), "409") {
		t.Fatalf("old observation result: %v", err)
	}
	fixture.check(t, namespace, expectedQuotaRows(len(raw), quotaDefault, quotaDefault, quotaDefault, &observation))

	fixture.reload(quotaReloadFields(namespace, "{manual-upload-bytes: 0, engine-trace-bytes: "+quotaHigh+"}", 21))
	fixture.check(t, namespace, expectedQuotaRows(len(raw), "0", quotaHigh, "303", &observation))
	fixture.reload(quotaReloadFields(namespace, "{engine-trace-bytes: "+quotaHigh+"}", 22))
	fixture.check(t, namespace, expectedQuotaRows(len(raw), "101", quotaHigh, "303", &observation))
	invalid := quotaReloadFields(namespace, "{pack-history-bytes: -1}", 23)
	fixture.reload(invalid)
	assertQuotaProblems(t, rest(namespace, fixture.manager), fixture.callMCP(t, namespace))
	fixture.check(t, fixture.other.Namespace, expectedQuotaRows(0, "101", "202", "303", nil))
	listing := fixture.sendUpload(http.MethodGet, "", nil)
	listing.want(t, 200)
	fixture.save(raw, savedFixtureTraceID, true).want(t, 503)
	newTrace := []byte(strings.ReplaceAll(string(raw), savedFixtureTraceID, "trace-quota-other"))
	fixture.save(newTrace, "trace-quota-other", false).want(t, 503)
	item := "/" + savedupload.IDForTrace(savedFixtureTraceID)
	download := fixture.sendUpload(http.MethodGet, item+"/raw", nil)
	download.want(t, 200)
	if !bytes.Equal(download.body, raw) {
		t.Fatal("rejected save changed the committed original")
	}
	afterRejection := fixture.sendUpload(http.MethodGet, "", nil)
	afterRejection.want(t, 200)
	if !bytes.Equal(afterRejection.body, listing.body) {
		t.Fatal("rejected save changed the committed uploads")
	}
	workerSnapshot, err := fixture.client.snapshot(fixture.ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(workerSnapshot.Skips, namespace) || !slices.Contains(workerSnapshot.Creations, selectionFor(fixture.other)) {
		t.Fatalf("retention did not skip only the invalid application: %+v", workerSnapshot)
	}
	for _, active := range workerSnapshot.Creations {
		if active.Namespace == namespace {
			t.Fatal("skipped application reached retention work")
		}
	}

	fixture.setRole(t, namespace, quotaManager, CallerRole)
	rest(namespace, fixture.manager).want(t, 403, "You do not have permission for this application operation.")
	mcpExpectError(t, fixture.callMCP(t, namespace), "You do not have permission for this application operation.")
	membershipCall(t, fixture.ctx, fixture.origin, namespace, fixture.owner, http.MethodDelete, "/members?email="+url.QueryEscape(quotaManager), "").want(t, 204)
	missing := rest("u99999-missing", fixture.manager)
	missing.want(t, 404, "Application not found.")
	if removed := rest(namespace, fixture.manager); removed.status != missing.status || !bytes.Equal(removed.body, missing.body) {
		t.Fatal("membership removal disclosed a difference from a missing application")
	}
	for _, selection := range []string{namespace, "u99999-missing"} {
		mcpExpectError(t, fixture.callMCP(t, selection), "Application not found.")
	}
	for _, token := range []string{"", tamperSignature(t, fixture.manager), fixture.mcpBearer(t)} {
		rest(namespace, token).want(t, 401)
	}
	for _, token := range []string{"", tamperSignature(t, fixture.mcpBearer(t)), fixture.manager} {
		if session, err := mcptest.Connect(fixture.ctx, fixture.origin+mcpPath, token); err == nil {
			_ = session.Close()
			t.Fatal("MCP accepted an invalid or wrong-audience bearer")
		}
	}
	fixture.setRole(t, namespace, quotaManager, ManagerRole)
	fixture.reload(quotaReloadFields(namespace, "{manual-upload-bytes: 0}", 24))
	fixture.check(t, namespace, expectedQuotaRows(len(raw), "0", "202", "303", &observation))
	_, fixture.client = fixture.restart()
	fixture.session = fixture.openMCP(t)
	fixture.check(t, namespace, expectedQuotaRows(len(raw), "0", "202", "303", nil))
	observation.Engine = retentionObservation{37, observation.Packs.MeasuredAt.Add(time.Minute)}
	fixture.report(t, observation)
	fixture.check(t, namespace, expectedQuotaRows(len(raw), "0", "202", "303", &observation))
}
