package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func decodeIntegrationResponse[T any](t *testing.T, response publishHTTPResult, status int) T {
	t.Helper()
	response.want(t, status)
	var value T
	if err := json.Unmarshal(response.body, &value); err != nil {
		t.Fatal(err)
	}
	return value
}

func TestPostgresApplicationIntegrationsIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "integration_admin")
	issuer, backend, logs := newRESTIssuer(t), New(), t.TempDir()
	base, _ := serveOperationsLogFixture(t, ctx, backend, settings, t.TempDir(), logs, issuer, slog.New(slog.DiscardHandler))
	owner := issuer.bearer(t, " OWNER@EXAMPLE.TEST ")
	app := createStageApplication(t, ctx, base, owner, "integrated")
	other := createStageApplication(t, ctx, base, owner, "other")
	call := func(namespace, token, method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, namespace, token, method, route, body)
	}
	const integrations = "/integrations"
	call(app, owner, http.MethodGet, integrations, "").want(t, 200, `"integrations":[]`)
	call(app, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	call(app, owner, http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
	state := stateOf(t, backend)
	history := func() []operationLogEntry { return readOperationsLog(t, ctx, base, app, owner) }
	before := history()
	managerToken := issuer.bearer(t, fixtureMemberEmail)
	manager := verifiedFixtureMember(t, ctx, state, managerToken)
	if _, err := state.Applications.CreateIntegration(ctx, manager, app, func() (string, error) {
		t.Fatal("non-owner request was decoded before permission")
		return "", nil
	}); !errors.Is(err, ErrApplicationForbidden) {
		t.Fatalf("shared integration create as Manager: %v", err)
	}
	for _, bearer := range []string{managerToken, issuer.bearer(t, fixtureCallerEmail)} {
		call(app, bearer, http.MethodGet, integrations, "").want(t, 403)
		call(app, bearer, http.MethodPost, integrations, `{`).want(t, 403)
		call(app, bearer, http.MethodPost, integrations+"/foreign/keys", "").want(t, 403)
		call(app, bearer, http.MethodDelete, integrations+"/foreign/keys/foreign", "").want(t, 403)
	}
	for _, body := range []string{`{}`, `{"name":" "}`, `{"name":"sales"}{}`, `{"name":"\ud800"}`} {
		call(app, owner, http.MethodPost, integrations, body).want(t, 400)
	}
	call(app, owner, http.MethodPut, integrations, `{}`).want(t, 405)
	if same := history(); !reflect.DeepEqual(same, before) {
		t.Fatal("uneffective operations changed history")
	}
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_application_integrations", 0)

	first := decodeIntegrationResponse[applicationIntegration](t, call(app, owner, http.MethodPost, integrations, `{"name":" Sales "}`), 201)
	second := decodeIntegrationResponse[applicationIntegration](t, call(app, owner, http.MethodPost, integrations, `{"name":"Sales"}`), 201)
	if first.ID == "" || second.ID == "" || first.ID == second.ID || first.Name != "Sales" || first.Keys == nil || len(first.Keys) != 0 {
		t.Fatal("integration labels, IDs or empty key array do not match the contract")
	}
	keys := integrations + "/" + first.ID + "/keys"
	call(other, owner, http.MethodPost, keys, "").want(t, 404)
	firstKey := decodeIntegrationResponse[issuedIntegrationKey](t, call(app, owner, http.MethodPost, keys, ""), 201)
	if firstKey.ID == "" || firstKey.CreatedAt.IsZero() || firstKey.LastUsedAt != nil ||
		!strings.HasPrefix(firstKey.Secret, integrationKeyPrefix) {
		t.Fatal("initial issuance lacks a key, creation date, prefix or explicit unused state")
	}
	var storedDigest []byte
	if err := state.DB.QueryRowContext(ctx, "SELECT digest FROM cloud_application_integration_keys WHERE namespace = $1 AND key_id = $2", app, firstKey.ID).Scan(&storedDigest); err != nil {
		t.Fatal(err)
	}
	wantDigest := sha256.Sum256([]byte(firstKey.Secret))
	if !bytes.Equal(storedDigest, wantDigest[:]) {
		t.Fatal("stored verification data differs from the issued bearer digest")
	}
	// Hold the namespace lock while both HTTP issuance requests reach the database.
	holder, err := state.DB.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer holder.Rollback()
	if _, err := lockApplication(ctx, holder, app); err != nil {
		t.Fatal(err)
	}
	responses := make(chan publishHTTPResult, 2)
	for range 2 {
		go func() { responses <- call(app, owner, http.MethodPost, keys, "") }()
	}
	eventually(t, "two issuers waiting for the namespace lock", func() bool {
		var waiting int
		return state.DB.QueryRowContext(ctx, `SELECT count(*) FROM pg_stat_activity
			WHERE datname = current_database() AND wait_event_type = 'Lock' AND query LIKE '%FOR UPDATE OF a%'`).Scan(&waiting) == nil && waiting == 2
	})
	if err := holder.Commit(); err != nil {
		t.Fatal(err)
	}
	success, conflict := <-responses, <-responses
	if success.status == 409 {
		success, conflict = conflict, success
	}
	secondKey := decodeIntegrationResponse[issuedIntegrationKey](t, success, 201)
	conflict.want(t, 409, "Revoke one")
	if bytes.Contains(conflict.body, []byte(`"secret"`)) || secondKey.ID == firstKey.ID || secondKey.Secret == firstKey.Secret {
		t.Fatal("issuance results reused or exposed a key on conflict")
	}
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_application_integration_keys", 2)
	list := call(app, owner, http.MethodGet, integrations, "")
	list.want(t, 200, `"lastUsedAt":null`, `"keys":[]`)
	for _, key := range []issuedIntegrationKey{firstKey, secondKey} {
		if !bytes.Contains(list.body, []byte(key.ID)) || bytes.Contains(list.body, []byte(key.Secret)) ||
			bytes.Contains(list.body, []byte(`"secret"`)) {
			t.Fatal("key listing omitted metadata or emitted a secret")
		}
	}
	call(app, owner, http.MethodDelete, integrations+"/"+second.ID+"/keys/"+firstKey.ID, "").want(t, 404)
	call(other, owner, http.MethodDelete, keys+"/"+firstKey.ID, "").want(t, 404)
	call(app, owner, http.MethodDelete, keys+"/"+firstKey.ID, "").want(t, 204)
	call(app, owner, http.MethodDelete, keys+"/"+firstKey.ID, "").want(t, 404)
	replacement := decodeIntegrationResponse[issuedIntegrationKey](t, call(app, owner, http.MethodPost, keys, ""), 201)
	if replacement.ID == firstKey.ID || replacement.ID == secondKey.ID {
		t.Fatal("replacement reused a public key ID")
	}
	entries := history()
	entries = entries[:len(entries)-len(before)]
	slices.Reverse(entries)
	expected := []struct{ action, integration, key, name string }{
		{"integration_created", first.ID, "", first.Name},
		{"integration_created", second.ID, "", second.Name},
		{"integration_key_issued", first.ID, firstKey.ID, ""},
		{"integration_key_issued", first.ID, secondKey.ID, ""},
		{"integration_key_revoked", first.ID, firstKey.ID, ""},
		{"integration_key_issued", first.ID, replacement.ID, ""},
	}
	if len(entries) != len(expected) {
		t.Fatalf("effective integration audit count = %d, want %d", len(entries), len(expected))
	}
	for i, want := range expected {
		got := entries[i]
		if got.Action != want.action || got.IntegrationID != want.integration || got.KeyID != want.key ||
			got.Name != want.name || got.Actor != testissuer.OwnerEmail || got.At.IsZero() {
			t.Errorf("integration audit entry %d = %+v, want %+v", i, got, want)
		}
	}
	data := callOperationsLog(ctx, base, app, owner).body
	for _, key := range []issuedIntegrationKey{firstKey, secondKey, replacement} {
		digest := sha256.Sum256([]byte(key.Secret))
		for _, forbidden := range []string{key.Secret, fmt.Sprintf("%x", digest), base64.StdEncoding.EncodeToString(digest[:]), `"secret"`, `"digest"`} {
			if bytes.Contains(data, []byte(forbidden)) {
				t.Fatal("audit contained private verification material")
			}
		}
	}
	if otherHistory := readOperationsLog(t, ctx, base, other, owner); len(otherHistory) != 0 {
		t.Fatal("integration audit was recorded in another application")
	}
}

func TestPostgresIntegrationInvokeIntegration(t *testing.T) {
	type engineCall struct {
		Namespace string
		Caller    applicationclient.InvokeCaller
		Input     struct{ Fail, Wait bool }
	}
	received := make(chan engineCall, 24)
	release := make(chan struct{})
	var dispatches atomic.Int32
	fixture := startReviewedPackFixtureWithStartup(t, "integration_invoke", func() string {
		return `[{"namespace":"u1-sales","generationId":"gen-a","publicationVersion":"version-a","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true},` +
			`{"namespace":"u1-wrong-key","generationId":"gen-b","publicationVersion":"version-b","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`
	}, func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		var call engineCall
		if err := json.NewDecoder(request.Body).Decode(&call); err != nil {
			t.Error("could not decode trusted engine call")
			writer.WriteHeader(400)
			return
		}
		received <- call
		if call.Input.Wait && !waitSignal(request.Context(), release) {
			return
		}
		writer.Header().Set("Content-Type", "application/json")
		if call.Input.Fail {
			writer.WriteHeader(403)
			fmt.Fprint(writer, `{"message":"Fixture failed.  ","sessionId":"fixture-failed"}`)
			return
		}
		fmt.Fprint(writer, `{"result":"accepted","sessionId":"fixture-accepted"}`)
	}, StartupDependencies{ApplicationHistoryPath: newHistoryFixturePath(t, t.TempDir())}, slog.New(slog.DiscardHandler))
	ctx, base, owner, app := fixture.ctx, fixture.base, fixture.owner, fixture.namespace
	other := createStageApplication(t, ctx, base, owner, "wrong-key")
	attack := func(token, namespace, method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, namespace, token, method, route, body)
	}
	manage := func(method, route, body string) publishHTTPResult {
		return attack(owner, app, method, route, body)
	}
	create := func() applicationIntegration {
		t.Helper()
		return decodeIntegrationResponse[applicationIntegration](t, manage(http.MethodPost, "/integrations", `{"name":"backend"}`), 201)
	}
	issue := func(id string) issuedIntegrationKey {
		t.Helper()
		return decodeIntegrationResponse[issuedIntegrationKey](t, manage(http.MethodPost, "/integrations/"+id+"/keys", ""), 201)
	}
	revoke := func(id, key string) {
		t.Helper()
		manage(http.MethodDelete, "/integrations/"+id+"/keys/"+key, "").want(t, 204)
	}
	integration := create()
	first, second := issue(integration.ID), issue(integration.ID)
	keyBearer := func(key issuedIntegrationKey) string { return "Bearer " + key.Secret }
	var firstUse, secondUse *time.Time
	readUse := func(id string) *time.Time {
		t.Helper()
		var used *time.Time
		if err := fixture.db.QueryRowContext(ctx, "SELECT last_used_at FROM cloud_application_integration_keys WHERE key_id = $1", id).Scan(&used); err != nil {
			t.Fatal(err)
		}
		return used
	}
	checkUse := func(id string, want *time.Time) {
		t.Helper()
		got := readUse(id)
		if (want == nil) != (got == nil) || want != nil && !got.Equal(*want) {
			t.Fatalf("key %s last-use time = %v, want %v", id, got, want)
		}
	}
	checkUse(first.ID, nil)
	checkUse(second.ID, nil)
	publishFixture := func(namespace, version string) string {
		t.Helper()
		pack := stageArchive(t, namespace, "loomspan: {}\n")
		revision, _, err := (postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}}).accept(ctx,
			Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
		if err != nil {
			t.Fatal(err)
		}
		requestID := seedConfirmedPublication(t, fixture.db, namespace, revision.ID, version)
		eventually(t, "eligible integration namespace", func() bool { _, ok := fixture.backend.InvokeTarget(namespace); return ok })
		return requestID
	}
	requestID := publishFixture(app, "version-a")
	publishFixture(other, "version-b")
	invoke := func(bearer, namespace, body string) publishHTTPResult {
		return invokeCall(ctx, base, namespace, bearer, strings.NewReader(body))
	}
	const assertion = `{"issuer":"forged","subject":" customer-42 ","roles":["reviewer"," unknown ","reviewer"]}`
	invokeBody := func(input, caller string) string {
		return `{"skill":"echo","input":` + input + `,"namespace":"foreign","caller":` + caller + `}`
	}
	valid := invokeBody(`{}`, assertion)
	assertEngine := func(issuer, subject string, roles ...string) {
		t.Helper()
		select {
		case got := <-received:
			if got.Namespace != app || got.Caller.Issuer != issuer || got.Caller.Subject != subject ||
				got.Caller.Roles == nil || !slices.Equal(got.Caller.Roles, roles) {
				t.Fatalf("unexpected trusted engine identity %+v", got)
			}
		case <-ctx.Done():
			t.Fatal("Invoke did not reach the engine")
		}
	}
	engineIssuer := "loomspan-cloud-integration:" + integration.ID
	invoke(keyBearer(first), app, valid).want(t, 200, "accepted")
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	firstUse = readUse(first.ID)
	if firstUse == nil {
		t.Fatal("the accepted first credential did not record last use")
	}
	checkUse(second.ID, nil)
	failure := invoke(keyBearer(second), app, invokeBody(`{"fail":true}`, `{"subject":"customer-42","roles":[]}`))
	failure.want(t, 403)
	if string(failure.body) != "{\"message\":\"Fixture failed.  \",\"sessionId\":\"fixture-failed\"}\n" {
		t.Fatal("engine failure text or session changed")
	}
	assertEngine(engineIssuer, "customer-42")
	secondUse = readUse(second.ID)
	if secondUse == nil {
		t.Fatal("a skill failure left the accepted credential unused")
	}
	checkUse(first.ID, firstUse)

	history := decodeIntegrationResponse[invocationHistoryPage](t, historyREST(t, fixture, owner, nil), http.StatusOK)
	if len(history.Entries) != 2 {
		t.Fatalf("integration history has %d records, want 2", len(history.Entries))
	}
	for i, subject := range []string{"customer-42", " customer-42 "} {
		if entry := history.Entries[i]; entry.IntegrationID != integration.ID || entry.EndUserID != subject ||
			entry.Email != "" || entry.Interface != invocationREST || entry.RoutingDecision != invocationEngineSelected {
			t.Fatalf("incorrect authenticated integration history: %+v", entry)
		}
	}

	missing := invoke(owner, "u9-missing", valid)
	for _, key := range []issuedIntegrationKey{first, second} {
		bearer := keyBearer(key)
		for _, namespace := range []string{other, "u9-missing"} {
			wrong := invoke(bearer, namespace, valid)
			wrong.want(t, http.StatusNotFound)
			if !bytes.Equal(wrong.body, missing.body) {
				t.Fatal("out-of-scope integration key revealed application existence")
			}
		}
		attack(bearer, app, http.MethodGet, applicationDocumentationSuffix, "").want(t, http.StatusUnauthorized)
		phaseThreeMCPToolsList(t, ctx, base, bearer).want(t, http.StatusUnauthorized)
		attack(bearer, app, http.MethodGet, "/integrations", "").want(t, http.StatusUnauthorized)
	}
	wrongKey := "Bearer " + integrationKeyPrefix + strings.Repeat("A", 43)
	fetches := fixture.issuer.fetches.Load()
	invoke(wrongKey, app, valid).want(t, 401)
	for _, management := range []struct{ method, route, body string }{
		{http.MethodPost, "/publish", `{}`}, {http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)},
		{http.MethodGet, "/integrations", ""},
	} {
		attack(keyBearer(first), app, management.method, management.route, management.body).want(t, 401)
	}
	if _, err := stateOf(t, fixture.backend).Verifier.VerifyBearer(ctx, keyBearer(first), "https://cloud.example.test/mcp"); !errors.Is(err, cloudauth.ErrInvalidCredential) {
		t.Fatalf("integration credential reached the user-only verifier, error %v", err)
	}
	if fixture.issuer.fetches.Load() != fetches || dispatches.Load() != 2 {
		t.Fatal("a disallowed request reached the issuer or engine")
	}
	checkUse(first.ID, firstUse)
	checkUse(second.ID, secondUse)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 2)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_application_memberships", 0)

	invoke(keyBearer(first), app, `{"skill":"echo","input":{}}`).want(t, 400)
	for _, malformed := range []string{
		`null`, `[]`, `"plain"`, `{}`, `{"roles":[]}`, `{"subject":"  ","roles":[]}`, `{"subject":1,"roles":[]}`,
		`{"subject":"x"}`, `{"subject":"x","roles":null}`, `{"subject":"x","roles":"reviewer"}`, `{"subject":"x","roles":[7]}`,
		`{"subject":"x","roles":[null]}`, `{"subject":"x","roles":["\u001c"]}`, `{"subject":"\ud800","roles":[]}`,
	} {
		invoke(keyBearer(first), app, invokeBody(`{}`, malformed)).want(t, 400)
	}
	if dispatches.Load() != 2 {
		t.Fatal("malformed caller assertions reached the engine")
	}
	if use := readUse(first.ID); use == nil || !use.After(*firstUse) {
		t.Fatal("later-invalid input did not advance its accepted credential")
	}
	checkUse(second.ID, secondUse)
	manage(http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	manage(http.MethodPut, "/skill-roles", skillRoleNameBody("reviewer")).want(t, 204)
	manage(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(fixtureMemberEmail, "reviewer")).want(t, 204)
	member := fixture.issuer.bearer(t, " MEMber@EXAMPLE.TEST ")
	for _, body := range []string{valid, invokeBody(`{}`, `"ignore"`)} {
		invoke(member, app, body).want(t, 200)
		assertEngine("loomspan-cloud", fixtureMemberEmail, "reviewer")
	}

	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", app)
	invoke(keyBearer(first), app, valid).want(t, 409, `"reason":"Deleting"`)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Active', requests_enabled=false WHERE namespace=$1", app)
	invoke(keyBearer(first), app, valid).want(t, 503, `"reason":"requests_disabled"`)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET requests_enabled=true, current_publication_request_id=NULL WHERE namespace=$1", app)
	invoke(keyBearer(first), app, valid).want(t, 409, `"reason":"not_yet_published"`)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET current_publication_request_id=$2 WHERE namespace=$1", app, requestID)
	if dispatches.Load() != 4 {
		t.Fatal("lifecycle rejection reached the engine")
	}

	// Let a second request finish before the first engine response completes.
	waiting := make(chan publishHTTPResult, 1)
	go func() { waiting <- invoke(keyBearer(first), app, invokeBody(`{"wait":true}`, assertion)) }()
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	admittedAt := readUse(first.ID)
	invoke(keyBearer(first), app, valid).want(t, 200)
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	latest := readUse(first.ID)
	if latest == nil || admittedAt == nil || !latest.After(*admittedAt) {
		t.Fatal("overlapping invocation did not advance last use before dispatch")
	}
	checkUse(second.ID, secondUse)
	close(release)
	(<-waiting).want(t, 200)
	checkUse(first.ID, latest)

	future := time.Now().UTC().Add(time.Hour).Truncate(time.Microsecond)
	sqlExec(t, fixture.db, "UPDATE cloud_application_integration_keys SET last_used_at = $1 WHERE key_id = $2", future, first.ID)
	invoke(keyBearer(first), app, valid).want(t, 200)
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	checkUse(first.ID, &future)

	revoke(integration.ID, first.ID)
	revoked := invoke(keyBearer(first), app, valid)
	revoked.want(t, 401, "valid application integration key")
	if dispatches.Load() != 7 || fixture.issuer.fetches.Load() != fetches {
		t.Fatal("revoked key reached the engine")
	}
	var count int
	if err := fixture.db.QueryRowContext(ctx, "SELECT count(*) FROM cloud_application_integration_keys WHERE key_id = $1", first.ID).Scan(&count); err != nil || count != 0 {
		t.Fatal("revoked key was left active")
	}
	invoke(keyBearer(second), app, valid).want(t, 200)
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	revoke(integration.ID, second.ID)
	list := manage(http.MethodGet, "/integrations", "")
	list.want(t, 200, integration.ID, `"keys":[]`)
	third := issue(integration.ID)
	invoke(keyBearer(third), app, valid).want(t, 200)
	assertEngine(engineIssuer, " customer-42 ", "reviewer", " unknown ", "reviewer")
	different := create()
	invoke(keyBearer(issue(different.ID)), app, valid).want(t, 200)
	assertEngine("loomspan-cloud-integration:"+different.ID, " customer-42 ", "reviewer", " unknown ", "reviewer")
	if final := dispatches.Load(); final != 10 {
		t.Fatalf("engine dispatch count = %d, want 10", final)
	}

	// Admission and revocation share a row lock, but dispatch never retains it.
	// Verify this at the delayed body-read boundary, before another engine request starts.
	last := issue(integration.ID)
	state := stateOf(t, fixture.backend)
	result, rejection, err := fixture.backend.invokeIntegration(ctx, &state, app, last.Secret, invocationArrival{time.Now(), invocationREST}, func() (invocationBody, error) {
		revoke(integration.ID, last.ID)
		return invocationBody{"application/json", strings.NewReader(`{"skill":"echo","input":{},"caller":{"subject":"admitted","roles":[]}}`)}, nil
	})
	if err != nil || rejection != nil || result.Status != 200 {
		t.Fatalf("admitted invocation was invalidated at revocation: %v, %v", err, rejection)
	}
	assertEngine(engineIssuer, "admitted")
	invoke(keyBearer(last), app, valid).want(t, 401)
	if dispatches.Load() != 11 {
		t.Fatal("revocation did not apply to the next request")
	}
}
