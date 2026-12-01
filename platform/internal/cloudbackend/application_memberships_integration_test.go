package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

const fixtureMemberEmail = "member@example.test"
const fixtureCallerEmail = "caller@example.test"

func membershipCall(t *testing.T, ctx context.Context, base, namespace, bearer, method, route, body string) publishHTTPResult {
	t.Helper()
	path := base + createApplicationPath
	if namespace != "" {
		path += "/" + namespace
	}
	request, err := http.NewRequestWithContext(ctx, method, path+route, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("X-Forwarded-Host", "wrong.example.test")
	return reviewedPublicationResponse(sendStage(http.DefaultClient, request))
}

func memberBody(email string, role ApplicationRole) string {
	return fmt.Sprintf(`{"email":%q,"role":%q}`, email, role)
}

func setFixtureMember(t *testing.T, fixture reviewedPackFixture, email string, role ApplicationRole) {
	t.Helper()
	membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(email, role)).want(t, http.StatusNoContent)
}

func verifiedFixtureMember(t *testing.T, ctx context.Context, state RuntimeState, bearer string) cloudauth.Caller {
	t.Helper()
	caller, err := state.Verifier.VerifyBearer(ctx, bearer, cloudauth.RESTAudience)
	if err != nil {
		t.Fatal(err)
	}
	return caller
}

func TestPostgresApplicationMembershipIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "membership")
	issuer, backend, logs := newRESTIssuer(t), New(), t.TempDir()
	var warnings operationsLogWarnings
	base, _ := serveOperationsLogFixture(t, ctx, backend, settings, t.TempDir(), logs, issuer, slog.New(slog.NewJSONHandler(&warnings, nil)))
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	managerApp := createStageApplication(t, ctx, base, owner, "manage")
	callerApp := createStageApplication(t, ctx, base, owner, "invoke")
	inaccessible := createStageApplication(t, ctx, base, owner, "hidden")
	call := func(target, bearer, method, route, body string) publishHTTPResult {
		return membershipCall(t, ctx, base, target, bearer, method, route, body)
	}
	call(managerApp, owner, http.MethodPut, "/members", memberBody(" MeMBEr@EXAMPLE.Test ", ManagerRole)).want(t, 204)
	call(callerApp, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	assertCount(t, stateOf(t, backend).DB, "SELECT count(*) FROM cloud_owners", 1)
	assertCount(t, stateOf(t, backend).DB, "SELECT count(*) FROM cloud_application_memberships", 2)

	member := issuer.bearer(t, " MEMBER@EXAMPLE.TEST ")
	ownApp := createStageApplication(t, ctx, base, member, "personal")
	if same := createStageApplication(t, ctx, base, member, "personal"); same != ownApp {
		t.Fatalf("repeat create changed namespace to %s", same)
	}
	result := call("", member, http.MethodGet, "", "")
	result.want(t, 200)
	var discovery struct{ Applications []applicationDiscovery }
	if err := json.Unmarshal(result.body, &discovery); err != nil {
		t.Fatal(err)
	}
	want := []applicationDiscovery{
		{callerApp, callerApp, CallerRole, "https://cloud.example.test/api/cloud/v1/applications/" + callerApp + "/openapi.json"},
		{managerApp, managerApp, ManagerRole, "https://cloud.example.test/api/cloud/v1/applications/" + managerApp + "/openapi.json"},
		{ownApp, ownApp, OwnerRole, "https://cloud.example.test/api/cloud/v1/applications/" + ownApp + "/openapi.json"},
	}
	if !slices.Equal(discovery.Applications, want) || bytes.Contains(result.body, []byte(inaccessible)) {
		t.Fatalf("discovery = %+v, want %+v", discovery.Applications, want)
	}
	call("", issuer.bearer(t, "empty@example.test"), http.MethodGet, "", "").want(t, 200, `"applications":[]`)
	call(managerApp, member, http.MethodGet, "/members", "").want(t, 403)
	call(managerApp, owner, http.MethodGet, "/members", "").want(t, 200,
		`{"email":"member@example.test","role":"Manager"}`, `{"email":"owner@example.test","role":"Owner"}`)
	call(managerApp, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	call(managerApp, owner, http.MethodPut, "/members", memberBody(testissuer.OwnerEmail, CallerRole)).want(t, 400)
	call(managerApp, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, OwnerRole)).want(t, 400)
	call(managerApp, owner, http.MethodDelete, "/members?email="+url.QueryEscape(testissuer.OwnerEmail), "").want(t, 400)
	call(managerApp, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, CallerRole)).want(t, 204)
	for range 2 {
		call(managerApp, owner, http.MethodDelete, "/members?email="+url.QueryEscape(" Member@Example.Test "), "").want(t, 204)
	}
	call(managerApp, member, http.MethodGet, "/status", "").want(t, 404)
	assertCount(t, stateOf(t, backend).DB, "SELECT count(*) FROM cloud_application_memberships", 1)

	history := call(managerApp, owner, http.MethodGet, "/operations-log", "")
	history.want(t, 200)
	var wire struct{ Entries []map[string]json.RawMessage }
	if err := json.Unmarshal(history.body, &wire); err != nil {
		t.Fatal(err)
	}
	transitions := [][3]string{
		{`"member_added"`, "null", `"Manager"`},
		{`"member_role_changed"`, `"Manager"`, `"Caller"`},
		{`"member_removed"`, `"Caller"`, "null"},
	}
	if len(wire.Entries) != len(transitions) {
		t.Fatalf("unexpected transition history %s", history.body)
	}
	for index, transition := range transitions {
		entry := wire.Entries[index]
		var at time.Time
		if len(entry) != 6 || string(entry["actor"]) != `"owner@example.test"` ||
			string(entry["email"]) != `"member@example.test"` || string(entry["action"]) != transition[0] ||
			string(entry["previousRole"]) != transition[1] || string(entry["newRole"]) != transition[2] ||
			json.Unmarshal(entry["at"], &at) != nil || at.IsZero() {
			t.Fatalf("incorrect transition at %d: %v", index, entry)
		}
	}
	if err := os.Mkdir(filepath.Join(logs, operationLogFilename(inaccessible)), 0700); err != nil {
		t.Fatal(err)
	}
	call(inaccessible, owner, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	call(inaccessible, member, http.MethodGet, "/status", "").want(t, 200)
	if got := warnings.actions(t, inaccessible); !slices.Equal(got, []string{"member_added"}) {
		t.Fatalf("membership append warning actions = %v", got)
	}
}

type membershipAccessFailure struct{ applicationStore }

func (membershipAccessFailure) findAccessible(context.Context, string, string) (Application, ApplicationRole, error) {
	return Application{}, "", errors.New("fixture access failure")
}

func TestApplicationMembershipSettingsParity(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "membership_settings")
	backend, issuer := New(), newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, settings, t.TempDir(), issuer)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, owner, "membership")
	for email, role := range map[string]ApplicationRole{fixtureMemberEmail: ManagerRole, fixtureCallerEmail: CallerRole} {
		membershipCall(t, ctx, base, namespace, owner, http.MethodPut, "/members", memberBody(email, role)).want(t, 204)
	}
	state := stateOf(t, backend)
	for _, bearer := range []string{owner, issuer.bearer(t, fixtureMemberEmail)} {
		caller := verifiedFixtureMember(t, ctx, state, bearer)
		if err := state.SetApplicationRequests(ctx, caller, namespace, inputValue(false)); err != nil {
			t.Fatal(err)
		}
		if readLifecycleStatus(t, ctx, base, namespace, owner).RequestsEnabled {
			t.Fatal("shared request switch did not save")
		}
		settingRequest(t, ctx, base, namespace, bearer, "/settings/requests", `{"requestsEnabled":true}`).want(t, 204)
		if !readLifecycleStatus(t, ctx, base, namespace, owner).RequestsEnabled {
			t.Fatal("REST request switch did not save")
		}
	}
	before := callOperationsLog(ctx, base, namespace, owner)
	callerToken := issuer.bearer(t, fixtureCallerEmail)
	caller := verifiedFixtureMember(t, ctx, state, callerToken)
	neverRead := func() (bool, error) {
		t.Error("denied operation read its input")
		return false, nil
	}
	if err := state.SetApplicationRequests(ctx, caller, namespace, neverRead); !errors.Is(err, ErrApplicationForbidden) {
		t.Fatalf("direct caller denial = %v", err)
	}
	settingRequest(t, ctx, base, namespace, callerToken, "/settings/requests", `{"requestsEnabled":false}`).want(t, 403)

	// Swap only the access lookup. SQL and the log remain available to detect
	// an unintended write while the role check is unavailable.
	broken := state
	appOperations := *state.Applications
	appOperations.store = membershipAccessFailure{appOperations.store}
	broken.Applications = &appOperations
	ownerIdentity := verifiedFixtureMember(t, ctx, state, owner)
	if err := broken.SetApplicationRequests(ctx, ownerIdentity, namespace, neverRead); !errors.Is(err, ErrApplicationAccess) {
		t.Fatalf("direct access failure = %v", err)
	}
	record := New()
	record.runtime.Store(&broken)
	request := createRequest(http.MethodPut, createApplicationPath+"/"+namespace+"/settings/requests", owner, `{"requestsEnabled":false}`)
	recorder := httptest.NewRecorder()
	record.Handler().ServeHTTP(recorder, request)
	response := publishHTTPResult{status: recorder.Code, body: recorder.Body.Bytes()}
	response.want(t, 503, "Could not verify access to the application", "Retry")
	after := callOperationsLog(ctx, base, namespace, owner)
	if !readLifecycleStatus(t, ctx, base, namespace, owner).RequestsEnabled ||
		before.err != nil || after.err != nil || !bytes.Equal(before.body, after.body) {
		t.Fatal("denied settings requests changed the application or audit history")
	}
}

func TestPostgresApplicationMembershipLifecycleIntegration(t *testing.T) {
	fixture, observed := startRestartFixture(t, "membership_lifecycle")
	ctx, base, namespace := fixture.ctx, fixture.base, fixture.namespace
	setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
	setFixtureMember(t, fixture, fixtureCallerEmail, CallerRole)
	managerToken := fixture.issuer.bearer(t, fixtureMemberEmail)
	callerToken := fixture.issuer.bearer(t, fixtureCallerEmail)
	managerFixture := fixture
	managerFixture.owner = managerToken
	managerFixture.set(t, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`)
	managerFixture.set(t, "/settings/mission-timeout", `{"override":"40s"}`)
	managerFixture.set(t, "/variables", `{"name":"region","value":"west"}`)
	membershipCall(t, ctx, base, namespace, managerToken, http.MethodGet, "/variables", "").want(t, 200, `"name":"region"`, `"configured":true`)
	pack := stageArchive(t, namespace, "loomspan: {}\n",
		stageEntry{"loomspan/skills/echo.yaml", "name: echo\nexecutor: echo\nconfig: {region: {$var: region}}\n"})
	staged := managerFixture.stage(t, pack, validEngineReport).revision(t, "completed")
	if envelope := fixture.revision(t, staged.RevisionID); envelope.Actor != fixtureMemberEmail {
		t.Fatalf("staged actor = %q", envelope.Actor)
	}
	validation := startReviewedRequest(managerFixture.explicit(ctx, namespace, staged.RevisionID))
	fixture.next(t, "/internal/v1/validate", pack).reply <- reviewedPackReply{200, validEngineReport}
	readStageResponse(t, validation).revision(t, "completed")
	published := publishRetainedFixturePack(t, managerFixture, staged.RevisionID, pack, 204)
	observed.Store(&restartObservation{published.TargetVersion, "member-original"})
	restarting := startReviewedRequest(restartRequest(managerFixture))
	restart := fixture.next(t, "/internal/v1/publish", pack)
	if restart.metadata.PublicationVersion != published.TargetVersion {
		t.Fatalf("Restart targeted %s, initial Publish targeted %s", restart.metadata.PublicationVersion, published.TargetVersion)
	}
	observed.Store(&restartObservation{published.TargetVersion, "member-restarted"})
	restart.reply <- reviewedPackReply{204, ""}
	restarted := reviewedPublicationResponse(readStageResponse(t, restarting)).operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	poll := publicationCall(ctx, http.MethodGet, base, namespace, managerToken, restarted.RequestID).operationReceipt(t, 200, publicationSucceeded, publicationOperationRestart)
	if poll.RequestID != restarted.RequestID || poll.TargetVersion != published.TargetVersion {
		t.Fatal("Manager lookup returned a different receipt")
	}
	membershipCall(t, ctx, base, namespace, managerToken, http.MethodGet, "/latest-operation", "").want(t, 200, restarted.RequestID, `"operation":"restart"`)
	status := readLifecycleStatus(t, ctx, base, namespace, managerToken)
	state := stateOf(t, fixture.backend)
	manager := verifiedFixtureMember(t, ctx, state, managerToken)
	direct, err := fixture.backend.ApplicationStatus(ctx, &state, manager, namespace)
	if err != nil || status.LatestOperation == nil || direct.LatestOperation == nil ||
		status.LatestOperation.RequestID != restarted.RequestID || direct.LatestOperation.RequestID != restarted.RequestID ||
		status.TracePersistence.Saved != "ALWAYS" || status.MissionTimeout.Override == nil || *status.MissionTimeout.Override != "40s" {
		t.Fatalf("Manager status or settings missing: REST %+v, direct %+v, %v", status, direct, err)
	}
	history := readRetainedHistory(t, managerFixture, "")
	if len(history.Staged) != 1 || history.Staged[0].StagedBy != fixtureMemberEmail || len(history.Published) != 1 ||
		history.Published[0].PublishedBy != fixtureMemberEmail || history.Published[0].Version != published.TargetVersion {
		t.Fatalf("retained provenance = %+v", history)
	}
	verifyPackDownload(t, managerFixture, "publicationVersion", published.TargetVersion, pack)
	entries := readOperationsLog(t, ctx, base, namespace, managerToken)
	var actions []string
	for _, entry := range entries {
		if entry.Actor == fixtureMemberEmail {
			actions = append(actions, entry.Action)
		}
	}
	if !slices.Equal(actions, []string{"variable_set", "push", "publish", "publish", "restart", "restart"}) {
		t.Fatalf("Manager history actions = %v", actions)
	}

	logBefore := callOperationsLog(ctx, base, namespace, managerToken)
	deniedPack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "denied"})
	stage := stageRequest(ctx, stageURL(base, namespace), callerToken, bytes.NewReader(deniedPack))
	reviewedPublicationResponse(sendStage(http.DefaultClient, stage)).want(t, 403)
	membershipCall(t, ctx, base, namespace, callerToken, http.MethodPost, "/publish", `{"selectedRevisionId":"denied"}`).want(t, 403)
	membershipCall(t, ctx, base, namespace, managerToken, http.MethodPut, "/members", memberBody("new@example.test", CallerRole)).want(t, 403)
	settingRequest(t, ctx, base, namespace, callerToken, "/settings/requests", `{"requestsEnabled":false}`).want(t, 403)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 2)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions", 1)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_application_memberships", 2)
	files, err := os.ReadDir(filepath.Join(fixture.root, namespace))
	if err != nil || len(files) != 1 || len(fixture.exchanges) != 0 || !readLifecycleStatus(t, ctx, base, namespace, managerToken).RequestsEnabled ||
		!bytes.Equal(logBefore.body, callOperationsLog(ctx, base, namespace, managerToken).body) {
		t.Fatalf("denial changed state: pack count %d, engine requests %d, read error %v", len(files), len(fixture.exchanges), err)
	}
}

func TestPostgresApplicationMembershipAdmissionIntegration(t *testing.T) {
	var observed atomic.Pointer[restartObservation]
	var invoked atomic.Int32
	fixture := startReviewedPackFixtureWithInvoke(t, "membership_admission", func() string {
		return restartObservationRows(observed.Load())
	}, func(w http.ResponseWriter, r *http.Request) {
		invoked.Add(1)
		var envelope struct {
			Caller struct{ Subject string }
		}
		if err := json.NewDecoder(r.Body).Decode(&envelope); err != nil || envelope.Caller.Subject != fixtureMemberEmail {
			t.Errorf("Invoke used the wrong caller identity: %+v, %v", envelope, err)
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"result":"admitted","sessionId":"member-session"}`)
	})
	ctx, base, namespace := fixture.ctx, fixture.base, fixture.namespace
	state := stateOf(t, fixture.backend)
	memberToken := fixture.issuer.bearer(t, fixtureMemberEmail)
	member := verifiedFixtureMember(t, ctx, state, memberToken)
	for index, scenario := range []string{"revoke", "downgrade"} {
		t.Run(scenario, func(t *testing.T) {
			setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
			pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", scenario})
			staged := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
			admitted := make(chan struct{})
			resume := make(chan struct{})
			type completion struct {
				receipt publicationReceipt
				err     error
			}
			result := make(chan completion, 1)
			go func() {
				receipt, err := state.Publish(ctx, member, namespace, func() (publishSelection, error) {
					close(admitted)
					select {
					case <-resume:
						return publishSelection{selectedRevisionID: staged.RevisionID}, nil
					case <-ctx.Done():
						return publishSelection{}, ctx.Err()
					}
				})
				result <- completion{receipt, err}
			}()
			select {
			case <-admitted:
			case early := <-result:
				t.Fatalf("Publish did not admit Manager: %+v", early)
			case <-ctx.Done():
				t.Fatal("Publish admission not observed")
			}
			if scenario == "revoke" {
				membershipCall(t, ctx, base, namespace, fixture.owner, http.MethodDelete, "/members?email="+url.QueryEscape(fixtureMemberEmail), "").want(t, 204)
			} else {
				setFixtureMember(t, fixture, fixtureMemberEmail, CallerRole)
			}
			close(resume)
			fixture.next(t, "/internal/v1/validate", pack).reply <- reviewedPackReply{200, validEngineReport}
			dispatched := fixture.next(t, "/internal/v1/publish", pack)
			dispatched.reply <- reviewedPackReply{204, ""}
			var completed completion
			select {
			case completed = <-result:
			case <-ctx.Done():
				t.Fatal("Publish did not complete after changing access")
			}
			if completed.err != nil || completed.receipt.Status != publicationSucceeded ||
				completed.receipt.TargetVersion != dispatched.metadata.PublicationVersion {
				t.Fatalf("admitted Publish was lost: %+v", completed)
			}
			assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", index+1)
			status := membershipCall(t, ctx, base, namespace, memberToken, http.MethodGet, "/status", "")
			if scenario == "revoke" {
				status.want(t, 404)
				missing := membershipCall(t, ctx, base, "u99-missing", memberToken, http.MethodGet, "/status", "")
				missing.want(t, 404)
				if !bytes.Equal(status.body, missing.body) {
					t.Fatal("status distinguished revoked access from a missing application")
				}
			} else {
				status.want(t, 403)
				observed.Store(&restartObservation{completed.receipt.TargetVersion, "member-downgraded"})
				if status := readLifecycleStatus(t, ctx, base, namespace, fixture.owner); status.ServingStatus != "serving" {
					t.Fatalf("published namespace does not serve Invoke: %+v", status)
				}
				invokeCall(ctx, base, namespace, memberToken, strings.NewReader(`{"skill":"echo","input":{}}`)).want(t, 200, "member-session")
				if invoked.Load() != 1 {
					t.Fatal("Caller did not invoke exactly once")
				}
			}
		})
	}

	if _, err := fixture.db.ExecContext(ctx, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	deletingPack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "deleting"})
	result := sendStage(http.DefaultClient, fixture.upload(deletingPack))
	reviewedPublicationResponse(result).want(t, 409, "Deleting")
	membershipCall(t, ctx, base, namespace, fixture.owner, http.MethodPost, "/publish", `{"selectedRevisionId":"deleting"}`).want(t, 409, "Deleting")
	settingRequest(t, ctx, base, namespace, fixture.owner, "/settings/requests", `{"requestsEnabled":false}`).want(t, 409, "Deleting")
	invokeCall(ctx, base, namespace, memberToken, strings.NewReader(`{"skill":"echo","input":{}}`)).want(t, 409, "Deleting")
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions", 2)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 2)
	saved, err := findApplication(ctx, fixture.db, namespace)
	files, readErr := os.ReadDir(filepath.Join(fixture.root, namespace))
	if err != nil || readErr != nil || len(files) != 2 || len(fixture.exchanges) != 0 || invoked.Load() != 1 || !saved.RequestsEnabled {
		t.Fatalf("Deleting request produced side effects: %d pack files, %d engine exchanges, %d invocations, errors %v %v", len(files), len(fixture.exchanges), invoked.Load(), err, readErr)
	}
}
