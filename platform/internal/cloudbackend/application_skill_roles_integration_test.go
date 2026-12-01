package cloudbackend

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func skillRoleNameBody(name string) string {
	data, _ := json.Marshal(map[string]string{"name": name})
	return string(data)
}

func skillRoleGrantBody(email, name string) string {
	data, _ := json.Marshal(skillRoleGrant{Email: email, Name: name})
	return string(data)
}

func roleGrantQuery(email, name string) string {
	return "/skill-role-grants?" + url.Values{"email": {email}, "name": {name}}.Encode()
}

func TestPostgresApplicationSkillRolesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "skillroles")
	issuer, backend, logs := newRESTIssuer(t), New(), t.TempDir()
	var warnings operationsLogWarnings
	base, _ := serveOperationsLogFixture(t, ctx, backend, settings, t.TempDir(), logs, issuer, slog.New(slog.NewJSONHandler(&warnings, nil)))
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	app := createStageApplication(t, ctx, base, owner, "skill-roles")
	other := createStageApplication(t, ctx, base, owner, "other-app")
	call := func(method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, app, owner, method, route, body)
	}
	otherCall := func(method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, other, owner, method, route, body)
	}
	listGrants := func(target, email string, want ...string) {
		t.Helper()
		got := membershipCall(t, ctx, base, target, owner, http.MethodGet, "/skill-role-grants?email="+url.QueryEscape(email), "")
		got.want(t, 200)
		var list skillRoleGrantList
		if err := json.Unmarshal(got.body, &list); err != nil || list.Email != strings.ToLower(strings.TrimSpace(email)) ||
			list.SkillRoles == nil || !slices.Equal(list.SkillRoles, want) {
			t.Fatalf("grant list for %q = %s, want %v", email, got.body, want)
		}
	}

	call(http.MethodGet, "/skill-roles", "").want(t, 200, `"skillRoles":[]`)
	for range 2 {
		call(http.MethodPut, "/skill-roles", skillRoleNameBody("reviewer")).want(t, 204)
	}
	call(http.MethodGet, "/skill-roles", "").want(t, 200, `"skillRoles":["reviewer"]`)
	otherCall(http.MethodPut, "/skill-roles", skillRoleNameBody("reviewer")).want(t, 204)
	otherCall(http.MethodPut, "/skill-roles", skillRoleNameBody("foreign-only")).want(t, 204)
	otherCall(http.MethodPut, "/members", memberBody("foreign@example.test", CallerRole)).want(t, 204)
	otherCall(http.MethodPut, "/skill-role-grants", skillRoleGrantBody("foreign@example.test", "reviewer")).want(t, 204)
	otherBefore := readOperationsLog(t, ctx, base, other, owner)

	call(http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	call(http.MethodPut, "/members", memberBody(fixtureCallerEmail, CallerRole)).want(t, 204)
	for range 2 {
		call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(" MeMBer@EXample.Test ", "reviewer")).want(t, 204)
	}
	call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(testissuer.OwnerEmail, "reviewer")).want(t, 204)
	listGrants(app, " MEMBER@example.test ", "reviewer")
	listGrants(app, testissuer.OwnerEmail, "reviewer")
	listGrants(app, fixtureCallerEmail)
	member := issuer.bearer(t, fixtureMemberEmail)
	caller := issuer.bearer(t, fixtureCallerEmail)

	for _, reference := range []struct{ email, name, message string }{
		{"foreign@example.test", "reviewer", "Application member not found."},
		{fixtureMemberEmail, "foreign-only", "Application skill role not found."},
	} {
		call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(reference.email, reference.name)).want(t, 404, reference.message)
	}
	call(http.MethodGet, "/skill-role-grants?email=foreign%40example.test", "").want(t, 404, "Application member not found.")
	for _, token := range []string{member, caller} {
		membershipCall(t, ctx, base, app, token, http.MethodGet, "/skill-roles", "").want(t, 403)
		membershipCall(t, ctx, base, app, token, http.MethodPut, "/skill-role-grants", "bad payload").want(t, 403)
	}
	membershipCall(t, ctx, base, app, issuer.bearer(t, "unrelated@example.test"), http.MethodGet, "/skill-roles", "").want(t, 404)
	membershipCall(t, ctx, base, app, "Bearer invalid", http.MethodGet, "/skill-roles", "").want(t, 401)
	state := stateOf(t, backend)
	memberIdentity := verifiedFixtureMember(t, ctx, state, member)
	err := state.Applications.GrantSkillRole(ctx, memberIdentity, app, func() (skillRoleGrant, error) {
		t.Fatal("a Manager's grant input was read")
		return skillRoleGrant{}, nil
	})
	if !errors.Is(err, ErrApplicationForbidden) {
		t.Fatalf("shared GrantSkillRole = %v, want forbidden", err)
	}

	for _, value := range []string{"\x00", " \t ", "\x1c", " \x1d\x1e\x1f\t", strings.Repeat("é", 129)} {
		call(http.MethodPut, "/skill-roles", skillRoleNameBody(value)).want(t, 400)
	}
	call(http.MethodPut, "/skill-roles", `{"name":"\ud800"}`).want(t, 400)
	call(http.MethodGet, "/skill-role-grants?email=a&email=b", "").want(t, 400)
	call(http.MethodDelete, "/skill-roles?name=reviewer&extra=1", "").want(t, 400)
	sqlExec(t, state.DB, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", app)
	call(http.MethodPut, "/skill-role-grants", "bad payload").want(t, 409, "Deleting")
	sqlExec(t, state.DB, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", app)

	call(http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	listGrants(app, fixtureMemberEmail, "reviewer")
	call(http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "").want(t, 204)
	call(http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	listGrants(app, fixtureMemberEmail)
	call(http.MethodDelete, roleGrantQuery(fixtureMemberEmail, "reviewer"), "").want(t, 204)

	const separateRole = " Writer+ "
	call(http.MethodPut, "/skill-roles", skillRoleNameBody(separateRole)).want(t, 204)
	call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(fixtureCallerEmail, separateRole)).want(t, 204)
	call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(fixtureCallerEmail, "reviewer")).want(t, 204)
	listGrants(app, fixtureCallerEmail, separateRole, "reviewer")
	for range 2 {
		call(http.MethodDelete, "/skill-roles?name=reviewer", "").want(t, 204)
	}
	call(http.MethodPut, "/skill-roles", skillRoleNameBody("reviewer")).want(t, 204)
	listGrants(app, fixtureCallerEmail, separateRole)
	listGrants(app, testissuer.OwnerEmail)
	listGrants(other, "foreign@example.test", "reviewer")
	call(http.MethodDelete, roleGrantQuery(" CALLER@EXAMPLE.TEST ", separateRole), "").want(t, 204)
	listGrants(app, fixtureCallerEmail)

	// The target application lock serializes both valid orders of the race.
	start := make(chan struct{})
	grantResult, removalResult := make(chan publishHTTPResult, 1), make(chan publishHTTPResult, 1)
	go func() {
		<-start
		grantResult <- call(http.MethodPut, "/skill-role-grants", skillRoleGrantBody(fixtureMemberEmail, "reviewer"))
	}()
	go func() {
		<-start
		removalResult <- call(http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "")
	}()
	close(start)
	grant := <-grantResult
	(<-removalResult).want(t, 204)
	switch grant.status {
	case 204:
		grant.want(t, 204)
	case 404:
		grant.want(t, 404, "Application member not found.")
	default:
		t.Fatalf("competing grant returned %d: %s (%v)", grant.status, grant.body, grant.err)
	}
	call(http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	listGrants(app, fixtureMemberEmail)
	assertCount(t, state.DB, "SELECT count(*) FROM cloud_application_skill_role_grants", 1)

	type audit struct{ action, email, name string }
	want := map[audit]int{
		{"skill_role_defined", "", "reviewer"}:                    2,
		{"skill_role_granted", fixtureMemberEmail, "reviewer"}:    1,
		{"skill_role_granted", testissuer.OwnerEmail, "reviewer"}: 1,
		{"skill_role_revoked", fixtureMemberEmail, "reviewer"}:    1,
		{"skill_role_defined", "", separateRole}:                  1,
		{"skill_role_granted", fixtureCallerEmail, separateRole}:  1,
		{"skill_role_granted", fixtureCallerEmail, "reviewer"}:    1,
		{"skill_role_deleted", "", "reviewer"}:                    1,
		{"skill_role_revoked", fixtureCallerEmail, "reviewer"}:    1,
		{"skill_role_revoked", testissuer.OwnerEmail, "reviewer"}: 1,
		{"skill_role_revoked", fixtureCallerEmail, separateRole}:  1,
	}
	if grant.status == 204 {
		want[audit{"skill_role_granted", fixtureMemberEmail, "reviewer"}]++
		want[audit{"skill_role_revoked", fixtureMemberEmail, "reviewer"}]++
	}
	got := map[audit]int{}
	for _, entry := range readOperationsLog(t, ctx, base, app, owner) {
		if !strings.HasPrefix(entry.Action, "skill_role_") {
			continue
		}
		if entry.Actor != testissuer.OwnerEmail || entry.At.IsZero() {
			t.Fatalf("incorrect skill role audit attribution %+v", entry)
		}
		got[audit{entry.Action, entry.Email, entry.Name}]++
	}
	if !maps.Equal(got, want) || !reflect.DeepEqual(readOperationsLog(t, ctx, base, other, owner), otherBefore) {
		t.Fatalf("incorrect effective audit records: got %v, want %v", got, want)
	}
	broken := createStageApplication(t, ctx, base, owner, "broken-operations-log")
	if err := os.Mkdir(filepath.Join(logs, operationLogFilename(broken)), 0700); err != nil {
		t.Fatal(err)
	}
	membershipCall(t, ctx, base, broken, owner, http.MethodPut, "/skill-roles", skillRoleNameBody("retained")).want(t, 204)
	membershipCall(t, ctx, base, broken, owner, http.MethodGet, "/skill-roles", "").want(t, 200, `"skillRoles":["retained"]`)
	if got := warnings.actions(t, broken); !slices.Equal(got, []string{"skill_role_defined"}) {
		t.Fatalf("skill role append warning = %v", got)
	}
}

func TestPostgresInvokeSkillRolesIntegration(t *testing.T) {
	const first = stageNamespace
	const second = "u1-other-skills"
	type engineCall struct {
		Namespace string
		Caller    applicationclient.InvokeCaller
		Input     struct{ RequireReviewer bool }
	}
	engineCalls := make(chan engineCall, 8)
	var dispatches atomic.Int32
	fixture := startReviewedPackFixtureWithInvoke(t, "invoke_skill_roles", func() string {
		return fmt.Sprintf(`[{"namespace":%q,"generationId":"gen-a","publicationVersion":"version-a","tracePersistencePolicy":"ONERROR","missionTimeout":"60s"},
			{"namespace":%q,"generationId":"gen-b","publicationVersion":"version-b","tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`, first, second)
	}, func(w http.ResponseWriter, r *http.Request) {
		dispatches.Add(1)
		var call engineCall
		if err := json.NewDecoder(r.Body).Decode(&call); err != nil {
			t.Errorf("invalid Invoke envelope: %v", err)
			w.WriteHeader(400)
			return
		}
		engineCalls <- call
		w.Header().Set("Content-Type", "application/json")
		if call.Input.RequireReviewer && !slices.Contains(call.Caller.Roles, "reviewer") {
			w.WriteHeader(403)
			fmt.Fprint(w, `{"message":"Fixture requires reviewer.  ","sessionId":"denied-session"}`)
			return
		}
		fmt.Fprint(w, `{"result":"accepted","sessionId":"accepted-session"}`)
	})
	ctx, base, owner := fixture.ctx, fixture.base, fixture.owner
	if fixture.namespace != first || createStageApplication(t, ctx, base, owner, "other-skills") != second {
		t.Fatal("unexpected application namespace")
	}
	call := func(app, method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, app, owner, method, route, body)
	}
	for _, app := range []struct{ namespace, version string }{{first, "version-a"}, {second, "version-b"}} {
		call(app.namespace, http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
		call(app.namespace, http.MethodPut, "/skill-roles", skillRoleNameBody("reviewer")).want(t, 204)
		pack := stageArchive(t, app.namespace, "loomspan: {}\n")
		revision, _, err := (postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}}).accept(ctx,
			Application{Namespace: app.namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
		if err != nil {
			t.Fatal(err)
		}
		seedConfirmedPublication(t, fixture.db, app.namespace, revision.ID, app.version)
		eventually(t, "eligible namespace "+app.namespace, func() bool {
			_, ok := fixture.backend.InvokeTarget(app.namespace)
			return ok
		})
	}
	call(first, http.MethodPut, "/skill-role-grants", skillRoleGrantBody(" MeMBEr@EXAMPLE.TEST ", "reviewer")).want(t, 204)
	memberToken := fixture.issuer.bearer(t, " MEMBER@EXAMPLE.TEST ")
	state := stateOf(t, fixture.backend)
	member := verifiedFixtureMember(t, ctx, state, memberToken)
	const defaultInput = `{"skill":"echo","input":{},"roles":["top-level-admin"],"caller":{"issuer":"impostor","subject":"impostor","roles":["admin"]}}`
	invoke := func(app, token, body string) publishHTTPResult {
		return invokeCall(ctx, base, app, token, strings.NewReader(body))
	}
	assertEngine := func(app, email string, want ...string) {
		t.Helper()
		select {
		case got := <-engineCalls:
			if got.Namespace != app || got.Caller.Issuer != "loomspan-cloud" || got.Caller.Subject != email ||
				got.Caller.Roles == nil || !slices.Equal(got.Caller.Roles, want) {
				t.Fatalf("trusted envelope %+v, want %s %s %v", got, app, email, want)
			}
		default:
			t.Fatal("engine did not receive Invoke")
		}
	}

	invoke(first, owner, defaultInput).want(t, 200, "accepted")
	assertEngine(first, testissuer.OwnerEmail)
	invoke(first, memberToken, defaultInput).want(t, 200, "accepted")
	assertEngine(first, fixtureMemberEmail, "reviewer")
	invoke(second, memberToken, defaultInput).want(t, 200, "accepted")
	assertEngine(second, fixtureMemberEmail)
	call(first, http.MethodPut, "/skill-role-grants", skillRoleGrantBody(testissuer.OwnerEmail, "reviewer")).want(t, 204)
	invoke(first, owner, defaultInput).want(t, 200, "accepted")
	assertEngine(first, testissuer.OwnerEmail, "reviewer")

	result, rejection, err := fixture.backend.Invoke(ctx, &state, member, first, invocationArrival{time.Now(), invocationREST}, func() (invocationBody, error) {
		call(first, http.MethodDelete, roleGrantQuery(fixtureMemberEmail, "reviewer"), "").want(t, 204)
		return invocationBody{"application/json", strings.NewReader(`{"skill":"echo","input":{"requireReviewer":true}}`)}, nil
	})
	if err != nil || rejection != nil || result.Status != 200 {
		t.Fatalf("admitted grant revoked from ongoing Invoke: result %+v, rejection %+v, error %v", result, rejection, err)
	}
	assertEngine(first, fixtureMemberEmail, "reviewer")
	denied := invoke(first, memberToken, `{"skill":"echo","input":{"requireReviewer":true}}`)
	denied.want(t, 403)
	if string(denied.body) != "{\"message\":\"Fixture requires reviewer.  \",\"sessionId\":\"denied-session\"}\n" {
		t.Fatalf("role denial was changed in transit: %s", denied.body)
	}
	assertEngine(first, fixtureMemberEmail)

	broken := state
	operations := *state.Applications
	operations.store = membershipAccessFailure{operations.store}
	broken.Applications = &operations
	_, _, err = fixture.backend.Invoke(ctx, &broken, member, first, invocationArrival{time.Now(), invocationREST}, func() (invocationBody, error) {
		t.Fatal("input read without an admitted application/grant lookup")
		return invocationBody{}, nil
	})
	if !errors.Is(err, ErrApplicationAccess) {
		t.Fatalf("shared Invoke access failure = %v", err)
	}
	node := New()
	node.runtime.Store(&broken)
	request := createRequest(http.MethodPost, createApplicationPath+"/"+first+"/invoke", memberToken, defaultInput)
	recorder := httptest.NewRecorder()
	node.Handler().ServeHTTP(recorder, request)
	publishHTTPResult{status: recorder.Code, body: recorder.Body.Bytes()}.want(t, 503, "Could not verify access to the application", "Retry")
	if dispatches.Load() != 6 {
		t.Fatalf("engine dispatches = %d, want 6", dispatches.Load())
	}
}
