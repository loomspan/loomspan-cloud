package cloudbackend

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationHistoryTransportParity(t *testing.T) {
	const manager = "history-manager@example.test"
	app := &applicationSpy{app: Application{Namespace: stageNamespace, historyID: "original"}, roles: map[string]ApplicationRole{manager: ManagerRole}}
	issuer, backend := newRESTIssuer(t), New()
	state := routeRuntime(backend, issuer, app)
	state.setPublicOrigin(fixtureCloudOrigin)
	now := time.Now().UTC()
	state.history = historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time { return now })
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	mcpClaims := issuer.claims(manager)
	mcpClaims["aud"] = state.mcpResource
	mcp := cloudMCPSession(t, server.URL, signREST(t, issuer.key, mcpClaims))
	bearer := issuer.bearer(t, manager)
	ctx := t.Context()

	record := func(at time.Time, ordinal int, skill, requestID string) {
		t.Helper()
		inv := fixtureInvocationEntry(at, skill)
		inv.Arguments = json.RawMessage(fmt.Sprintf(`{"ordinal":%d}`, ordinal))
		if err := state.history.recordInvocation(ctx, app.app.historyID, inv); err != nil {
			t.Fatal(err)
		}
		event := operationLogEntry{Actor: testissuer.OwnerEmail, Action: "publish", At: at,
			RequestID: requestID, Status: publicationSucceeded, TargetVersion: fmt.Sprint(ordinal)}
		if err := state.history.recordOperation(ctx, app.app.historyID, event); err != nil {
			t.Fatal(err)
		}
	}
	for ordinal := range 51 {
		record(now, ordinal, "invoice", "publication")
	}
	record(now, 51, "other", "different")
	scenarios := []struct {
		route, tool string
		filters     url.Values
		ordinal     func(map[string]any) string
	}{
		{"invocation-history", "list_invocations",
			url.Values{"skill": {"invoice"}, "caller": {"history@example.test"}, "interface": {"REST"},
				"routingDecision": {invocationEngineSelected}},
			func(row map[string]any) string { return fmt.Sprint(row["arguments"].(map[string]any)["ordinal"]) }},
		{"operations-log", "get_operations_log",
			url.Values{"actor": {"OWNER@example.test"}, "action": {"publish"}, "requestId": {"publication"}, "status": {"succeeded"}},
			func(row map[string]any) string { return fmt.Sprint(row["targetVersion"]) }},
	}
	for _, scenario := range scenarios {
		t.Run(scenario.tool, func(t *testing.T) {
			get := func(filters url.Values, status int) []byte {
				t.Helper()
				result := membershipCall(t, ctx, server.URL, stageNamespace, bearer, http.MethodGet, "/"+scenario.route+"?"+filters.Encode(), "")
				result.want(t, status)
				return result.body
			}
			call := func(filters url.Values, errorText string) []byte {
				t.Helper()
				args := mcpArgs{"applicationId": stageNamespace}
				for key, values := range filters {
					args[key] = values[0]
				}
				result, err := mcp.CallResult(ctx, scenario.tool, args)
				if err != nil || result.IsError != (errorText != "") || !strings.Contains(result.Text, errorText) {
					t.Fatalf("MCP %s returned %q with error=%v, transport=%v", scenario.tool, result.Text, result.IsError, err)
				}
				return result.Structured
			}
			unmarshal := func(raw []byte) historyPage[map[string]any] {
				t.Helper()
				var page historyPage[map[string]any]
				if err := json.Unmarshal(raw, &page); err != nil {
					t.Fatal(err)
				}
				return page
			}
			scenario.filters.Set("from", now.Format(time.RFC3339Nano))
			rest := unmarshal(get(scenario.filters, 200))
			tool := unmarshal(call(scenario.filters, ""))
			if len(rest.Entries) != 50 || rest.NextCursor == nil || !reflect.DeepEqual(rest, tool) ||
				scenario.ordinal(rest.Entries[0]) != "50" || scenario.ordinal(rest.Entries[49]) != "1" {
				t.Fatal("REST and MCP did not return the same filtered newest-first page")
			}
			scenario.filters.Set("cursor", *rest.NextCursor)
			tail := unmarshal(call(scenario.filters, ""))
			if len(tail.Entries) != 1 || tail.NextCursor != nil || scenario.ordinal(tail.Entries[0]) != "0" ||
				!reflect.DeepEqual(tail, unmarshal(get(scenario.filters, 200))) {
				t.Fatal("REST and MCP did not return the same continuation")
			}
			now = now.Add(time.Minute)
			get(scenario.filters, 200)
			scenario.filters.Set("from", "invalid time")
			get(scenario.filters, 400)
			call(scenario.filters, "valid application history filters")
			now = now.Add(-time.Minute)
			scenario.filters.Set("from", now.Format(time.RFC3339Nano))
			app.app.historyID = "replacement"
			get(scenario.filters, 400)
			call(scenario.filters, "valid application history cursor")
			app.app.historyID = "original"
			app.roles[manager] = CallerRole
			get(scenario.filters, 403)
			call(scenario.filters, "permission")
			delete(app.roles, manager)
			get(scenario.filters, 404)
			call(scenario.filters, "not found")
			app.roles[manager] = ManagerRole
			scenario.filters.Del("cursor")
			available := state.history
			state.history = nil
			get(scenario.filters, 503)
			call(scenario.filters, "Could not read the application history")
			state.history = available
		})
	}
}

func TestPostgresApplicationHistoryCreationIsolation(t *testing.T) {
	ctx := t.Context()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "history_app_identity")
	db := openFixture(t, ctx, settings)
	defer db.Close()
	if err := migratePostgres(ctx, db); err != nil {
		t.Fatal(err)
	}
	apps := postgresApplicationStore{db: db}
	original, existing, err := apps.create(ctx, testissuer.OwnerEmail, "reused")
	if err != nil || existing || original.historyID == "" {
		t.Fatalf("initial application creation failed: existing=%v, %v", existing, err)
	}
	same, existing, err := apps.create(ctx, testissuer.OwnerEmail, original.Slug)
	if err != nil || !existing || same.historyID != original.historyID {
		t.Fatalf("repeated create changed application identity: existing=%v, %v", existing, err)
	}
	path := newHistoryFixturePath(t, t.TempDir())
	store := historyFixture(t, path, nil)
	at := time.Now().UTC()
	for range 51 {
		if err := store.recordInvocation(ctx, original.historyID, fixtureInvocationEntry(at, "original")); err != nil {
			t.Fatal(err)
		}
		if err := store.recordOperation(ctx, original.historyID, operationLogEntry{At: at, Actor: testissuer.OwnerEmail, Action: "push"}); err != nil {
			t.Fatal(err)
		}
	}
	inv, invErr := store.invocationPage(ctx, original.historyID, invocationSearch{})
	ops, opsErr := store.operationsPage(ctx, original.historyID, operationsSearch{})
	if invErr != nil || opsErr != nil || inv.NextCursor == nil || ops.NextCursor == nil {
		t.Fatalf("expected both initial pages to continue: %v, %v", invErr, opsErr)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}
	sqlExec(t, db, "DELETE FROM cloud_applications WHERE namespace=$1", original.Namespace)
	replacement, existing, err := apps.create(ctx, testissuer.OwnerEmail, original.Slug)
	if err != nil || existing || replacement.Namespace != original.Namespace || replacement.historyID == original.historyID {
		t.Fatalf("recreated application did not get a new private identity: existing=%v, %v", existing, err)
	}
	reopened := historyFixture(t, path, nil)
	if page, err := reopened.invocationPage(ctx, replacement.historyID, invocationSearch{}); err != nil || len(page.Entries) != 0 {
		t.Fatalf("old invocations appeared in replacement history: %v", err)
	}
	if page, err := reopened.operationsPage(ctx, replacement.historyID, operationsSearch{}); err != nil || len(page.Entries) != 0 {
		t.Fatalf("old operations appeared in replacement history: %v", err)
	}
	if _, err := reopened.invocationPage(ctx, replacement.historyID, invocationSearch{historySearch: historySearch{Cursor: inv.NextCursor}}); err != errHistoryCursor {
		t.Fatalf("old invocation cursor after recreation = %v", err)
	}
	if _, err := reopened.operationsPage(ctx, replacement.historyID, operationsSearch{historySearch: historySearch{Cursor: ops.NextCursor}}); err != errHistoryCursor {
		t.Fatalf("old operations cursor after recreation = %v", err)
	}
	if page, err := reopened.operationsPage(ctx, original.historyID, operationsSearch{historySearch: historySearch{Cursor: ops.NextCursor}}); err != nil || len(page.Entries) != 1 {
		t.Fatalf("original cursor did not survive a normal reopen: %v", err)
	}
}
