package cloudbackend

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPostgresOwnerApplicationsIntegration(t *testing.T) {
	settings := postgresFixtureSettings(t)
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, settings)(t, "applications")
	issuer := newRESTIssuer(t)
	var address string
	var state RuntimeState
	var stop func()
	start := func() {
		backend := New()
		address, stop = serveFixture(t, ctx, backend, fixture, StartupDependencies{
			IssuerTransport: issuer.server.Client().Transport,
		}, slog.New(slog.DiscardHandler), issuer.url)
		waitForStatus(t, ctx, address, http.StatusOK)
		address = strings.TrimSuffix(address, ReadinessPath)
		state = stateOf(t, backend)
	}
	start()
	exec := func(statement string, parameters ...any) {
		t.Helper()
		if _, err := state.DB.ExecContext(ctx, statement, parameters...); err != nil {
			t.Fatalf("fixture SQL failed: %v", err)
		}
	}
	caller := func(token string) cloudauth.Caller {
		t.Helper()
		caller, err := state.Verifier.VerifyBearer(ctx, token, cloudauth.RESTAudience)
		if err != nil {
			t.Fatal("fixture caller verification failed:", err)
		}
		return caller
	}
	post := func(token, slug string, want int) string {
		t.Helper()
		status, header, body := postApplication(t, address, token, fmt.Sprintf(`{"slug":%q,"email":"nonowner@example.test"}`, slug))
		if status != want {
			t.Fatalf("Create(%s) status = %d, want %d: %s", slug, status, want, body)
		}
		if status == 200 || status == 201 {
			return readCreated(t, createHTTPResult{status, header, body})
		}
		assertMessage(t, status, header.Get("Content-Type"), body, want)
		return string(body)
	}
	assertDefaults := func(app Application) {
		t.Helper()
		if app.OwnerID < 1 || app.State != ApplicationActive || !app.RequestsEnabled ||
			app.CurrentPublicationRequestID != nil || app.ExecutionViewsEnabled || app.TracePersistence != "ONERROR" || app.CreatedAt.IsZero() {
			t.Fatalf("unexpected creation defaults: %+v", app)
		}
	}
	owned := func(token, namespace string, permission ApplicationPermission) Application {
		t.Helper()
		app, err := state.Applications.RequireApplication(ctx, caller(token), namespace, permission)
		if err != nil {
			t.Fatalf("fixture owner access failed: %v", err)
		}
		return app
	}
	exec("ALTER TABLE cloud_owners ALTER COLUMN id RESTART WITH 12345")
	owner := issuer.bearer(t, " OWNER@EXAMPLE.TEST ")
	normal := issuer.bearer(t, testissuer.OwnerEmail)
	nonowner := issuer.bearer(t, testissuer.NonownerEmail)
	issuer.handler.Store(nil)
	post(owner, "sales", 503)
	post("Bearer malformed", "sales", 401)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners", 0)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_applications", 0)
	issuer.publish(t, issuer.key)

	race := func(token string, slugs []string) []createHTTPResult {
		t.Helper()
		type result struct {
			createHTTPResult
			error
		}
		gate := make(chan struct{})
		waiting := make(chan struct{}, len(slugs))
		results := make(chan result, len(slugs))
		for _, slug := range slugs {
			go func() {
				waiting <- struct{}{}
				<-gate
				reply, err := doPostApplication(ctx, address, token, fmt.Sprintf(`{"slug":%q}`, slug))
				results <- result{reply, err}
			}()
		}
		for range slugs {
			<-waiting
		}
		close(gate)
		replies := make([]createHTTPResult, 0, len(slugs))
		for range slugs {
			reply := <-results
			if reply.error != nil {
				t.Error(reply.error)
			}
			replies = append(replies, reply.createHTTPResult)
		}
		return replies
	}

	sales := make([]string, 12)
	for index := range sales {
		sales[index] = "sales"
	}
	namespace := ""
	createdCount := 0
	for _, res := range race(owner, sales) {
		name := readCreated(t, res)
		if namespace != "" && name != namespace {
			t.Fatalf("competing namespaces %q and %q", name, namespace)
		}
		namespace = name
		if res.status == 201 {
			createdCount++
		}
	}
	if createdCount != 1 {
		t.Fatalf("concurrent same-slug requests created %d applications", createdCount)
	}
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners", 1)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_applications", 1)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners WHERE email = 'owner@example.test'", 1)
	app := owned(owner, namespace, ManagerPermission)
	assertDefaults(app)
	prefix := fmt.Sprintf("u%d-", app.OwnerID)
	if namespace != prefix+"sales" || !strings.HasPrefix(prefix, "u123") {
		t.Fatalf("unexpected database-generated namespace %q", namespace)
	}
	if again := post(normal, "sales", 200); again != namespace {
		t.Fatal("normalized owner did not retain namespace")
	}
	limit := cloudidentity.MaxApplicationNamespaceLength - len(prefix)
	if atLimit := post(owner, strings.Repeat("x", limit), 201); len(atLimit) != cloudidentity.MaxApplicationNamespaceLength {
		t.Fatal("application was not accepted at the namespace boundary")
	}
	if message := post(owner, strings.Repeat("x", limit+1), 400); !strings.Contains(message, fmt.Sprintf("at most %d", limit)) {
		t.Fatalf("incorrect prefix-dependent length diagnostic: %s", message)
	}
	for _, invalid := range []string{"", "Sales", " space", "two--words", "ends-", "claude-sales", "anthropic"} {
		post(owner, invalid, 400)
	}
	if name := post(owner, "2sales", 201); name != prefix+"2sales" {
		t.Fatalf("assembled namespace rejected a valid digit-leading slug: %s", name)
	}
	invalidOwner := issuer.bearer(t, "invalid@example.test")
	post(invalidOwner, strings.Repeat("x", limit+1), 400)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners WHERE email = 'invalid@example.test'", 0)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_applications", 3)

	dual := issuer.bearer(t, "dual@example.test")
	dualPrefix := ""
	for _, res := range race(dual, []string{"first", "second"}) {
		if res.status != http.StatusCreated {
			t.Fatalf("new owner's simultaneous different slug status = %d: %s", res.status, res.body)
		}
		name, _, _ := strings.Cut(readCreated(t, res), "-")
		if dualPrefix != "" && dualPrefix != name {
			t.Fatal("different slug requests allocated competing owners")
		}
		dualPrefix = name
	}
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners WHERE email = 'dual@example.test'", 1)
	otherNamespace := post(nonowner, "sales", 201)
	if otherNamespace == namespace || !strings.HasSuffix(otherNamespace, "-sales") {
		t.Fatal("different signed-in users did not get independent namespaces")
	}
	for _, requested := range []string{namespace, "u1-missing"} {
		if _, err := state.Applications.RequireApplication(ctx, caller(nonowner), requested, CallerPermission); !errors.Is(err, ErrApplicationNotFound) {
			t.Fatalf("access denial = %v, want same not-found outcome", err)
		}
	}
	seeded := time.Unix(1_600_000_000, 0).UTC()
	exec("INSERT INTO cloud_staged_revisions (namespace, revision_id, digest, format_version, staged_by) VALUES ($1,'fixture-revision',repeat('a',64),1,$2)", namespace, testissuer.OwnerEmail)
	requestID := seedConfirmedPublication(t, state.DB, namespace, "fixture-revision", "fixture-version")
	exec(`UPDATE cloud_applications SET created_at=$2, requests_enabled=false,
		execution_views_enabled=true, trace_persistence='ALWAYS' WHERE namespace=$1`, namespace, seeded)
	before := owned(owner, namespace, CallerPermission)
	if !before.CreatedAt.Equal(seeded) || before.RequestsEnabled || before.CurrentPublicationRequestID == nil || *before.CurrentPublicationRequestID != requestID ||
		!before.ExecutionViewsEnabled || before.TracePersistence != "ALWAYS" {
		t.Fatalf("fixture settings were not stored: %+v", before)
	}
	stop()
	start()
	if post(normal, "sales", 200) != namespace || !reflect.DeepEqual(before, owned(owner, namespace, CallerPermission)) {
		t.Fatal("restart and repeat did not preserve application settings")
	}
	exec("UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	reserved, exists, err := state.Applications.CreateApplication(ctx, caller(owner), "sales")
	if !errors.Is(err, errApplicationDeleting) || !exists || reserved.Namespace != namespace || reserved.State != ApplicationDeleting {
		t.Fatalf("shared create did not report the reserved slug: %+v, %v, %v", reserved, exists, err)
	}
	if body := post(owner, "sales", 409); !strings.Contains(body, fmt.Sprintf(`"applicationId":%q,"state":"Deleting"`, namespace)) {
		t.Fatalf("reserved-slug response was incomplete: %s", body)
	}
	if owned(owner, namespace, ManagerPermission).State != ApplicationDeleting {
		t.Fatal("authorized lookup lost the current lifecycle state")
	}
	if _, err := state.Applications.RequireApplication(ctx, caller(nonowner), namespace, ManagerPermission); !errors.Is(err, ErrApplicationNotFound) {
		t.Fatal("nonowner could distinguish Deleting")
	}
	exec("DELETE FROM cloud_applications WHERE namespace=$1", namespace)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_owners WHERE email = 'owner@example.test'", 1)
	if post(owner, "sales", 201) != namespace {
		t.Fatal("released slug did not reuse the durable owner prefix")
	}
	assertDefaults(owned(owner, namespace, CallerPermission))
	closedDB := openFixture(t, ctx, fixture)
	closedDB.Close()
	broken := &ApplicationOperations{store: postgresApplicationStore{db: closedDB}}
	if _, err := broken.RequireApplication(ctx, caller(owner), namespace, ManagerPermission); !errors.Is(err, ErrApplicationAccess) {
		t.Fatalf("unavailable SQL read returned %v", err)
	}
}

func readCreated(t *testing.T, res createHTTPResult) string {
	t.Helper()
	var created struct {
		ApplicationID string `json:"applicationId"`
		Namespace     string `json:"namespace"`
		Existing      *bool  `json:"existing"`
	}
	if (res.status != 201 && res.status != 200) || res.header.Get("Content-Type") != "application/json" ||
		json.Unmarshal(res.body, &created) != nil || !cloudidentity.ValidApplicationNamespace(created.Namespace) ||
		created.ApplicationID != created.Namespace || created.Existing == nil || *created.Existing != (res.status == 200) {
		t.Fatalf("invalid Create response %d: %s", res.status, res.body)
	}
	return created.Namespace
}
