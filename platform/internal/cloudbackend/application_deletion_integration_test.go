package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type deletionGatedReader struct {
	ctx     context.Context
	reader  io.Reader
	entered chan struct{}
	release chan struct{}
}

func (reader *deletionGatedReader) Read(data []byte) (int, error) {
	select {
	case <-reader.entered:
	default:
		close(reader.entered)
	}
	select {
	case <-reader.release:
		return reader.reader.Read(data)
	case <-reader.ctx.Done():
		return 0, reader.ctx.Err()
	}
}

func TestApplicationDeletionAdmissionUploadOrdering(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_upload")
	issuer := newRESTIssuer(t)
	backend := New()
	root := t.TempDir()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	defer stop()
	state := stateOf(t, backend)
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	first := createStageApplication(t, ctx, base, ownerBearer, "upload-first")
	second := createStageApplication(t, ctx, base, ownerBearer, "delete-first")
	const managerEmail = "deletion-manager@example.test"
	sqlExec(t, state.DB, "INSERT INTO cloud_application_memberships (namespace,email,role) VALUES ($1,$2,'Manager'), ($3,$2,'Manager')", first, managerEmail, second)
	bearer := issuer.bearer(t, managerEmail)
	pack := stageArchive(t, first, "loomspan: {}\n", stageEntry{"asset", "upload-first"})
	reader := &deletionGatedReader{ctx: ctx, reader: bytes.NewReader(pack), entered: make(chan struct{}), release: make(chan struct{})}
	serveStage := func(namespace string, reader io.Reader) *httptest.ResponseRecorder {
		req := stageRequest(ctx, stageURL(base, namespace), bearer, reader)
		req.SetPathValue("applicationId", namespace)
		response := httptest.NewRecorder()
		backend.stageApplication(response, req)
		return response
	}
	staged := make(chan *httptest.ResponseRecorder, 1)
	go func() { staged <- serveStage(first, reader) }()
	select {
	case <-reader.entered:
	case <-ctx.Done():
		t.Fatal("Stage did not reach the ZIP reader")
	}
	if _, err := state.DeleteApplication(ctx, owner, first); !errors.Is(err, errApplicationDeletionBusy) {
		t.Fatalf("Delete while reading ZIP = %v", err)
	}
	observed := openFixture(t, ctx, fixture)
	defer observed.Close()
	if app, err := findApplication(ctx, observed, first); err != nil || app.State != ApplicationActive {
		t.Fatalf("upload-first row = %+v, %v", app, err)
	}
	accepted, err := state.DeleteApplication(ctx, owner, second)
	if err != nil || accepted.State != ApplicationDeleting {
		t.Fatalf("independent Delete = %+v, %v", accepted, err)
	}
	assertDeletionRow(t, ctx, observed, accepted)
	close(reader.release)
	select {
	case result := <-staged:
		if result.Code != http.StatusOK || currentStage(t, observed, first) == "" {
			t.Fatalf("Stage = %d %s", result.Code, result.Body)
		}
	case <-ctx.Done():
		t.Fatal("admitted Stage did not finish")
	}
	stored, err := (packStore{root}).read(first, sha256.Sum256(pack))
	if err != nil || !bytes.Equal(stored, pack) {
		t.Fatalf("admitted Stage did not persist its ZIP: %v", err)
	}
	blocked := &deletionGatedReader{ctx: ctx, entered: make(chan struct{}), release: make(chan struct{})}
	if result := serveStage(second, blocked); result.Code != http.StatusConflict || !strings.Contains(result.Body.String(), `"reason":"Deleting"`) {
		t.Fatalf("later Stage = %d %s", result.Code, result.Body)
	}
	select {
	case <-blocked.entered:
		t.Fatal("later Stage read the ZIP")
	default:
	}
	if _, err := state.Publish(ctx, owner, second, func() (publishSelection, error) {
		t.Error("later Publish read the selection")
		return publishSelection{}, nil
	}); !errors.Is(err, errApplicationDeleting) {
		t.Fatalf("later Publish = %v", err)
	}
	assertCount(t, observed, "SELECT count(*) FROM cloud_staged_revisions WHERE namespace = '"+second+"'", 0)
	assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests WHERE namespace = '"+second+"'", 0)
	if _, err := os.Stat(filepath.Join(root, second)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("later Stage touched the pack directory: %v", err)
	}
}

func verifiedDeletionCaller(t *testing.T, ctx context.Context, state RuntimeState, bearer string) cloudauth.Caller {
	t.Helper()
	caller, err := state.Verifier.VerifyBearer(ctx, bearer, cloudauth.RESTAudience)
	if err != nil {
		t.Fatal(err)
	}
	return caller
}

func assertDeletionRow(t *testing.T, ctx context.Context, db *sql.DB, accepted Application) {
	t.Helper()
	current, err := findApplication(ctx, db, accepted.Namespace)
	if err != nil || current.State != ApplicationDeleting || current.historyID == "" || current.historyID != accepted.historyID || current.OwnerID != accepted.OwnerID {
		t.Fatalf("durable Delete = %+v, %v; accepted %+v", current, err, accepted)
	}
}

type deletionAccessStore struct {
	applicationStore
	afterAccess func(email string)
}

func (store deletionAccessStore) findAccessible(ctx context.Context, email, namespace string, skillRoles bool) (applicationAccess, error) {
	access, err := store.applicationStore.findAccessible(ctx, email, namespace, skillRoles)
	if err == nil {
		store.afterAccess(email)
	}
	return access, err
}

func TestApplicationDeletionAdmissionAccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "deletion_access")
	issuer, backend := newRESTIssuer(t), New()
	base, stop := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	defer stop()
	state := stateOf(t, backend)
	observed := openFixture(t, ctx, fixture)
	defer observed.Close()
	ownerBearer := issuer.bearer(t, testissuer.OwnerEmail)
	owner := verifiedDeletionCaller(t, ctx, state, ownerBearer)
	namespace := createStageApplication(t, ctx, base, ownerBearer, "roles")
	roles := []struct {
		email string
		role  ApplicationRole
		err   error
	}{
		{fixtureMemberEmail, ManagerRole, ErrApplicationForbidden},
		{fixtureCallerEmail, CallerRole, ErrApplicationForbidden},
		{"unrelated@example.test", "", ErrApplicationNotFound},
		{"owner-of-another-app@example.test", "", ErrApplicationNotFound},
	}
	for _, item := range roles {
		if item.role != "" {
			membershipCall(t, ctx, base, namespace, ownerBearer, http.MethodPut, "/members", memberBody(item.email, item.role)).want(t, 204)
		}
	}
	_ = createStageApplication(t, ctx, base, issuer.bearer(t, roles[3].email), "roles")
	checkDenials := func() {
		t.Helper()
		for _, item := range roles {
			caller := verifiedDeletionCaller(t, ctx, state, issuer.bearer(t, item.email))
			if _, err := state.DeleteApplication(ctx, caller, namespace); !errors.Is(err, item.err) {
				t.Errorf("Delete for role %q = %v, want %v", item.role, err, item.err)
			}
		}
		if _, err := state.DeleteApplication(ctx, owner, "u1-nonexistent"); !errors.Is(err, ErrApplicationNotFound) {
			t.Errorf("Delete nonexistent = %v", err)
		}
		if _, err := state.DeleteApplication(ctx, cloudauth.Caller{}, namespace); !errors.Is(err, cloudauth.ErrInvalidCredential) {
			t.Errorf("Delete with zero caller = %v", err)
		}
	}
	wrongAudience := issuer.claims(testissuer.OwnerEmail)
	wrongAudience["aud"] = "not-this-service"
	for _, bearer := range []string{signREST(t, issuer.key, wrongAudience), "Bearer invalid"} {
		if _, err := state.Verifier.VerifyBearer(ctx, bearer, cloudauth.RESTAudience); !errors.Is(err, cloudauth.ErrInvalidCredential) {
			t.Errorf("bad bearer verification = %v", err)
		}
	}
	checkDenials()
	closed := openFixture(t, ctx, fixture)
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	failing := state
	failing.Applications = &ApplicationOperations{store: postgresApplicationStore{db: closed}}
	if _, err := failing.DeleteApplication(ctx, owner, namespace); !errors.Is(err, ErrApplicationAccess) {
		t.Fatalf("unverifiable access = %v", err)
	}
	_, _, release, err := state.Applications.admitWrite(ctx, owner, namespace, ManagerPermission)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	checkDenials()
	t.Run("busy while another admission owns the gate", func(t *testing.T) {
		_, unlock := state.Applications.admissions.lock(namespace)
		defer unlock()
		result := make(chan error, 1)
		go func() {
			_, err := state.DeleteApplication(ctx, owner, namespace)
			result <- err
		}()
		bounded, stop := context.WithTimeout(ctx, reportSQLTimeout)
		defer stop()
		if err := awaitDeletion(t, bounded, result); !errors.Is(err, errApplicationDeletionBusy) {
			t.Fatalf("occupied Delete = %v", err)
		}
	})
	release()
	gate, err := observed.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if _, err := lockApplication(ctx, gate, namespace); err != nil {
		t.Fatal(err)
	}
	if _, err := state.DeleteApplication(ctx, owner, namespace); !errors.Is(err, errApplicationDeletionUnavailable) {
		t.Fatalf("independently locked row Delete = %v", err)
	}
	if err := gate.Rollback(); err != nil {
		t.Fatal(err)
	}
	if app, err := findApplication(ctx, observed, namespace); err != nil || app.State != ApplicationActive {
		t.Fatalf("row after refusals = %+v, %v", app, err)
	}
	type deletionResult struct {
		app Application
		err error
	}
	results := make(chan deletionResult, 2)
	start := make(chan struct{})
	for range 2 {
		go func() {
			<-start
			app, err := state.DeleteApplication(ctx, owner, namespace)
			results <- deletionResult{app, err}
		}()
	}
	close(start)
	var successes, alreadyDeleting int
	for range 2 {
		result := awaitDeletion(t, ctx, results)
		switch {
		case result.err == nil:
			successes++
			assertDeletionRow(t, ctx, observed, result.app)
		case errors.Is(result.err, errApplicationDeleting):
			alreadyDeleting++
		default:
			t.Fatalf("concurrent owner Delete: %v", result.err)
		}
	}
	if successes != 1 || alreadyDeleting != 1 {
		t.Fatalf("concurrent Delete = %d accepted and %d already deleting", successes, alreadyDeleting)
	}
	checkDenials()

	const staleSlug = "authorization-race"
	stale := createStageApplication(t, ctx, base, ownerBearer, staleSlug)
	membershipCall(t, ctx, base, stale, ownerBearer, http.MethodPut, "/members", memberBody(fixtureMemberEmail, ManagerRole)).want(t, 204)
	manager := verifiedDeletionCaller(t, ctx, state, issuer.bearer(t, fixtureMemberEmail))
	entered, proceed := make(chan struct{}), make(chan struct{})
	state.Applications = &ApplicationOperations{store: deletionAccessStore{state.Applications.store, func(email string) {
		if email == manager.Email() {
			close(entered)
			select {
			case <-proceed:
			case <-ctx.Done():
			}
		}
	}}}
	write := make(chan error, 1)
	go func() {
		write <- state.SetApplicationRequests(ctx, manager, stale, func() (bool, error) {
			t.Error("write with stale authorization reached the operation input")
			return false, nil
		})
	}()
	awaitDeletion(t, ctx, entered)
	accepted, err := state.DeleteApplication(ctx, owner, stale)
	if err != nil {
		t.Fatal(err)
	}
	assertDeletionRow(t, ctx, observed, accepted)
	close(proceed)
	if err := awaitDeletion(t, ctx, write); !errors.Is(err, errApplicationDeleting) {
		t.Fatalf("stale admission = %v", err)
	}
}

func awaitDeletion[T any](t *testing.T, ctx context.Context, messages <-chan T) T {
	t.Helper()
	select {
	case result := <-messages:
		return result
	case <-ctx.Done():
		t.Fatalf("deletion test barrier timed out: %v", ctx.Err())
		var zero T
		return zero
	}
}

func deletionMustSkip[T any](t *testing.T, value T) operationInput[T] {
	t.Helper()
	return func() (T, error) {
		t.Error("a management operation read its input while Deleting")
		return value, nil
	}
}

func requireDeletionBusy(t *testing.T, ctx context.Context, state RuntimeState, owner cloudauth.Caller, namespace string) {
	t.Helper()
	app, err := state.DeleteApplication(ctx, owner, namespace)
	if !errors.Is(err, errApplicationDeletionBusy) || app.Namespace != "" || !strings.Contains(err.Error(), "Retry deletion later") {
		t.Fatalf("busy Delete = %+v, %v", app, err)
	}
}

func TestApplicationDeletionManagementWriteOrdering(t *testing.T) {
	fixture := startReviewedPackFixtureWithStartup(t, "deletion_writes", func() string { return "[]" }, nil,
		StartupDependencies{ManualUploadsRoot: t.TempDir()}, slog.New(slog.DiscardHandler))
	ctx, namespace := fixture.ctx, fixture.namespace
	state := stateOf(t, fixture.backend)
	owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
	manager := verifiedDeletionCaller(t, ctx, state, fixture.issuer.bearer(t, fixtureMemberEmail))
	setFixtureMember(t, fixture, fixtureMemberEmail, ManagerRole)
	pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "confirmed"})
	staged := fixture.stage(t, pack, validEngineReport).revision(t, "completed")
	currentID := seedConfirmedPublication(t, fixture.db, namespace, staged.RevisionID, "before-deletion")
	candidate := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "candidate"})
	latest := fixture.stage(t, candidate, validEngineReport).revision(t, "completed")
	integration, err := state.Applications.CreateIntegration(ctx, owner, namespace, inputValue("fixture"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := state.Applications.IssueIntegrationKey(ctx, owner, namespace, integration.ID)
	if err != nil {
		t.Fatal(err)
	}
	const role = "Dispatch"
	if err := state.Applications.DefineSkillRole(ctx, owner, namespace, inputValue(role)); err != nil {
		t.Fatal(err)
	}
	uploadID := savedupload.IDForTrace(savedFixtureTraceID)
	sendSavedCloud(ctx, fixture.base, http.MethodPost, namespace, savedConfirmation(namespace, "default", savedFixtureTraceID, false), fixture.owner,
		bytes.NewReader(savedUploadFixtureBytes(t))).want(t, 200)
	accepted, err := state.DeleteApplication(ctx, owner, namespace)
	if err != nil {
		t.Fatal(err)
	}
	assertDeletionRow(t, ctx, fixture.db, accepted)
	for _, tc := range []struct {
		name string
		call func(*testing.T) error
	}{
		{"stage", func(t *testing.T) error {
			_, err := state.Stage(ctx, manager, namespace, deletionMustSkip(t, candidate))
			return err
		}},
		{"validate", func(t *testing.T) error {
			_, err := state.Validate(ctx, manager, namespace, deletionMustSkip(t, latest.RevisionID))
			return err
		}},
		{"promote", func(t *testing.T) error {
			_, err := state.Promote(ctx, manager, namespace, deletionMustSkip(t, promotionSelection{namespace, "before-deletion"}))
			return err
		}},
		{"publish", func(t *testing.T) error {
			_, err := state.Publish(ctx, manager, namespace, deletionMustSkip(t, publishSelection{selectedRevisionID: latest.RevisionID}))
			return err
		}},
		{"restart", func(t *testing.T) error {
			_, err := state.Restart(ctx, manager, namespace, deletionMustSkip(t, struct{}{}))
			return err
		}},
		{"set variable", func(t *testing.T) error {
			return state.SetApplicationVariable(ctx, manager, namespace, deletionMustSkip(t, variableEdit{"region", "west"}))
		}},
		{"remove variable", func(t *testing.T) error {
			return state.RemoveApplicationVariable(ctx, manager, namespace, deletionMustSkip(t, "region"))
		}},
		{"requests", func(t *testing.T) error {
			return state.SetApplicationRequests(ctx, manager, namespace, deletionMustSkip(t, false))
		}},
		{"trace policy", func(t *testing.T) error {
			return state.SetApplicationTracePolicy(ctx, manager, namespace, deletionMustSkip(t, "ALWAYS"))
		}},
		{"mission timeout", func(t *testing.T) error {
			return state.SetApplicationMissionTimeout(ctx, manager, namespace, deletionMustSkip(t, new("42s")))
		}},
		{"execution views", func(t *testing.T) error {
			return state.SetApplicationExecutionViews(ctx, manager, namespace, deletionMustSkip(t, true))
		}},
		{"set membership", func(t *testing.T) error {
			return state.Applications.SetMemberRole(ctx, owner, namespace, deletionMustSkip(t, applicationMember{Email: fixtureMemberEmail, Role: CallerRole}))
		}},
		{"remove membership", func(t *testing.T) error {
			return state.Applications.RemoveMember(ctx, owner, namespace, deletionMustSkip(t, fixtureMemberEmail))
		}},
		{"define role", func(t *testing.T) error {
			return state.Applications.DefineSkillRole(ctx, owner, namespace, deletionMustSkip(t, "Another"))
		}},
		{"delete role", func(t *testing.T) error {
			return state.Applications.DeleteSkillRole(ctx, owner, namespace, deletionMustSkip(t, role))
		}},
		{"grant role", func(t *testing.T) error {
			return state.Applications.GrantSkillRole(ctx, owner, namespace, deletionMustSkip(t, skillRoleGrant{Email: fixtureMemberEmail, Name: role}))
		}},
		{"revoke role", func(t *testing.T) error {
			return state.Applications.RevokeSkillRole(ctx, owner, namespace, deletionMustSkip(t, skillRoleGrant{Email: fixtureMemberEmail, Name: role}))
		}},
		{"create integration", func(t *testing.T) error {
			_, err := state.Applications.CreateIntegration(ctx, owner, namespace, deletionMustSkip(t, "Another"))
			return err
		}},
		{"issue key", func(*testing.T) error {
			_, err := state.Applications.IssueIntegrationKey(ctx, owner, namespace, integration.ID)
			return err
		}},
		{"revoke key", func(*testing.T) error {
			return state.Applications.RevokeIntegrationKey(ctx, owner, namespace, integration.ID, key.ID)
		}},
		{"remove upload", func(*testing.T) error { return state.DeleteSavedUpload(ctx, manager, namespace, uploadID) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.call(t); !errors.Is(err, errApplicationDeleting) {
				t.Fatalf("write after Delete = %v", err)
			}
		})
	}
	managerBearer := fixture.issuer.bearer(t, fixtureMemberEmail)
	settingRequest(t, ctx, fixture.base, namespace, managerBearer, "/settings/trace-policy", "invalid").want(t, 409, `"reason":"Deleting"`)
	mcp := fixtureMCP(t, fixture, fixtureMemberEmail)
	mcpExpectError(t, mcpTool(t, fixture, mcp, "set_execution_views", mcpArgs{"applicationId": namespace, "executionViewsEnabled": true}), "Application is deleting.")
	mcpExpectError(t, mcpTool(t, fixture, mcp, mcpadapter.DeleteSavedUploadToolName,
		mcpArgs{"applicationId": namespace, "uploadId": uploadID, "source": string(evidence.SourceSavedUpload)}), "Application is deleting.")
	sendSavedCloud(ctx, fixture.base, http.MethodGet, namespace, "/"+uploadID+"/raw", fixture.owner, nil).want(t, 200)
	if current, err := findApplication(ctx, fixture.db, namespace); err != nil || current.CurrentStagedRevision == nil || *current.CurrentStagedRevision != latest.RevisionID ||
		current.CurrentPublicationRequestID == nil || *current.CurrentPublicationRequestID != currentID || current.TracePersistence != accepted.TracePersistence || current.ExecutionViewsEnabled {
		t.Fatalf("write effects on deleting row = %+v, %v; accepted %+v", current, err, accepted)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions", 2)
	select {
	case exchange := <-fixture.exchanges:
		t.Fatalf("unexpected engine exchange %s", exchange.path)
	default:
	}

	t.Run("subordinate writes finish", func(t *testing.T) {
		for _, kind := range []string{"settings", "integration"} {
			app := createStageApplication(t, ctx, fixture.base, fixture.owner, kind)
			entered, proceed := make(chan struct{}), make(chan struct{})
			finished := make(chan error, 1)
			go func() {
				if kind == "settings" {
					finished <- state.SetApplicationRequests(ctx, owner, app, func() (bool, error) { close(entered); return awaitDeletionInput(ctx, proceed, false) })
				} else {
					_, err := state.Applications.CreateIntegration(ctx, owner, app, func() (string, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, "accepted integration")
					})
					finished <- err
				}
			}()
			awaitDeletion(t, ctx, entered)
			requireDeletionBusy(t, ctx, state, owner, app)
			close(proceed)
			if err := awaitDeletion(t, ctx, finished); err != nil {
				t.Fatal(err)
			}
			accepted, err := state.DeleteApplication(ctx, owner, app)
			if err != nil {
				t.Fatal(err)
			}
			assertDeletionRow(t, ctx, fixture.db, accepted)
			if kind == "settings" && accepted.RequestsEnabled {
				t.Fatal("settings write did not complete")
			}
		}
	})

	t.Run("promotion holds only destination", func(t *testing.T) {
		source := createStageApplication(t, ctx, fixture.base, fixture.owner, "promotion-source")
		destination := createStageApplication(t, ctx, fixture.base, fixture.owner, "promotion-dest")
		data := stageArchive(t, source, "loomspan: {}\n", stageEntry{"asset", "from source"})
		storage := postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}, log: state.history}
		revision, _, err := storage.accept(ctx, Application{Namespace: source}, owner.Email(), sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		seedConfirmedPublication(t, fixture.db, source, revision.ID, "source-version")
		entered, proceed := make(chan struct{}), make(chan struct{})
		finished := make(chan error, 1)
		go func() {
			_, err := state.Promote(ctx, owner, destination, func() (promotionSelection, error) {
				close(entered)
				return awaitDeletionInput(ctx, proceed, promotionSelection{source, "source-version"})
			})
			finished <- err
		}()
		awaitDeletion(t, ctx, entered)
		requireDeletionBusy(t, ctx, state, owner, destination)
		sourceDeletion, err := state.DeleteApplication(ctx, owner, source)
		if err != nil {
			t.Fatal(err)
		}
		assertDeletionRow(t, ctx, fixture.db, sourceDeletion)
		close(proceed)
		exchange := awaitDeletion(t, ctx, fixture.exchanges)
		if exchange.path != "/internal/v1/validate" || exchange.metadata.Namespace != destination {
			t.Fatalf("promotion sent %s for %s", exchange.path, exchange.metadata.Namespace)
		}
		exchange.reply <- reviewedPackReply{200, strings.ReplaceAll(validEngineReport, stageNamespace, destination)}
		if err := awaitDeletion(t, ctx, finished); err != nil {
			t.Fatal(err)
		}
		if _, err := state.DeleteApplication(ctx, owner, destination); err != nil {
			t.Fatal(err)
		}
	})

	for _, explicit := range []bool{false, true} {
		slug := "detached-stage"
		if explicit {
			slug = "detached-validate"
		}
		t.Run(slug, func(t *testing.T) {
			worker := fixture
			worker.namespace = createStageApplication(t, ctx, fixture.base, fixture.owner, slug)
			data := stageArchive(t, worker.namespace, "loomspan: {}\n", stageEntry{"asset", slug})
			report := strings.ReplaceAll(validEngineReport, stageNamespace, worker.namespace)
			requestCtx, disconnect := context.WithCancel(ctx)
			defer disconnect()
			request := stageRequest(requestCtx, stageURL(fixture.base, worker.namespace), fixture.owner, bytes.NewReader(data))
			if explicit {
				cached := worker.stage(t, data, invalidEngineReport).revision(t, "completed")
				request = worker.explicit(requestCtx, worker.namespace, cached.RevisionID)
			}
			response := startReviewedRequest(request)
			exchange := worker.next(t, "/internal/v1/validate", data)
			disconnect()
			if result := awaitDeletion(t, ctx, response); !errors.Is(result.err, context.Canceled) {
				t.Fatalf("detached request = %+v", result)
			}
			id := currentStage(t, fixture.db, worker.namespace)
			listed, err := state.ListRetainedPacks(ctx, owner, worker.namespace, inputValue(false))
			if err != nil || len(listed.Staged) != 1 {
				t.Fatalf("retained read while worker held = %+v, %v", listed, err)
			}
			requireDeletionBusy(t, ctx, state, owner, worker.namespace)
			exchange.reply <- reviewedPackReply{200, report}
			eventually(t, "detached report saved and hold released", func() bool {
				entry := worker.revision(t, id)
				if entry.Report == nil || !entry.Report.EngineReport.Valid {
					return false
				}
				app, err := state.DeleteApplication(ctx, owner, worker.namespace)
				if errors.Is(err, errApplicationDeletionBusy) {
					return false
				}
				if err != nil {
					t.Fatal(err)
				}
				assertDeletionRow(t, ctx, fixture.db, app)
				return true
			})
		})
	}

	failed := createStageApplication(t, ctx, fixture.base, fixture.owner, "failed-input")
	if _, err := state.Stage(ctx, owner, failed, inputValue([]byte("invalid ZIP"))); err == nil {
		t.Fatal("invalid ZIP unexpectedly staged")
	}
	if _, err := state.DeleteApplication(ctx, owner, failed); err != nil {
		t.Fatalf("failed Stage retained a hold: %v", err)
	}
}

func awaitDeletionInput[T any](ctx context.Context, release <-chan struct{}, value T) (T, error) {
	select {
	case <-release:
		return value, nil
	case <-ctx.Done():
		return value, ctx.Err()
	}
}

type deletionPublicationTail struct {
	publicationStore
	committed chan publicationReceipt
	release   <-chan struct{}
}

func (tail deletionPublicationTail) record(ctx context.Context, intent publicationIntent, outcome publicationOutcome) (publicationReceipt, error) {
	receipt, err := tail.publicationStore.record(ctx, intent, outcome)
	if err != nil {
		return receipt, err
	}
	select {
	case tail.committed <- receipt:
	case <-ctx.Done():
		return receipt, ctx.Err()
	}
	return awaitDeletionInput(ctx, tail.release, receipt)
}

type deletionRestoreLog struct {
	slog.Handler
	started chan struct{}
	release <-chan struct{}
}

func (handler deletionRestoreLog) Handle(_ context.Context, _ slog.Record) error {
	close(handler.started)
	<-handler.release
	return nil
}

func TestApplicationDeletionPublicationAndRestore(t *testing.T) {
	for _, tc := range []struct {
		status  publicationStatus
		reply   reviewedPackReply
		restart bool
	}{
		{publicationSucceeded, reviewedPackReply{204, ""}, false},
		{publicationFailed, reviewedPackReply{422, `{"message":"fixture rejected"}`}, true},
		{publicationUnknown, reviewedPackReply{}, true},
	} {
		t.Run(string(tc.status), func(t *testing.T) {
			fixture, engineObservation := startRestartFixture(t, "deletion_receipt")
			ctx, namespace := fixture.ctx, fixture.namespace
			state := stateOf(t, fixture.backend)
			owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
			observed := openFixture(t, ctx, fixture.config)
			defer observed.Close()
			originalZip := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "original"})
			staged := fixture.stage(t, originalZip, validEngineReport).revision(t, "completed")
			original := publishRetainedFixturePack(t, fixture, staged.RevisionID, originalZip, 204)
			engineObservation.Store(&restartObservation{original.TargetVersion, "original"})
			candidateZip := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "different staged candidate"})
			candidate := fixture.stage(t, candidateZip, validEngineReport).revision(t, "completed")
			if _, err := state.Publish(ctx, owner, namespace, inputValue(publishSelection{selectedRevisionID: "invalid"})); err == nil {
				t.Fatal("invalid selection succeeded")
			}
			assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests", 1)
			entry, unlock := state.Applications.admissions.lock(namespace)
			if entry.writers.Load() != 0 {
				t.Error("rejected publication selection retained a hold")
			}
			unlock()

			// Hold the response after the real terminal commit, without changing
			// the production SQL, dispatch, or shared runtime admission paths.
			releaseTail := make(chan struct{})
			dismissTail := sync.OnceFunc(func() { close(releaseTail) })
			tail := deletionPublicationTail{state.publications.store, make(chan publicationReceipt, 1), releaseTail}
			ops := state.publications
			opsCtx, stopOps := context.WithCancel(ops.ctx)
			state.publications = newPublicationOperations(opsCtx, tail, ops.readValues, ops.placement, ops.refresh, ops.logger)
			defer state.publications.waitForShutdown()
			defer stopOps()
			defer dismissTail()
			entered, proceed := make(chan struct{}), make(chan struct{})
			result := make(chan error, 1)
			go func() {
				var err error
				if tc.restart {
					_, err = state.Restart(ctx, owner, namespace, func() (struct{}, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, struct{}{})
					})
				} else {
					_, err = state.Publish(ctx, owner, namespace, func() (publishSelection, error) {
						close(entered)
						return awaitDeletionInput(ctx, proceed, publishSelection{selectedRevisionID: candidate.RevisionID})
					})
				}
				result <- err
			}()
			awaitDeletion(t, ctx, entered)
			requireDeletionBusy(t, ctx, state, owner, namespace)
			assertCount(t, observed, "SELECT count(*) FROM cloud_publication_requests", 1)
			close(proceed)
			pack := originalZip
			if !tc.restart {
				pack = candidateZip
				fixture.next(t, "/internal/v1/validate", pack).reply <- reviewedPackReply{200, validEngineReport}
			}
			exchange := fixture.next(t, "/internal/v1/publish", pack)
			pending, err := latestPublicationReceipt(ctx, observed, namespace)
			if err != nil || pending.Status != publicationPending || pending.TargetVersion == "" || pending.RequestID == original.RequestID ||
				(tc.restart && pending.TargetVersion != original.TargetVersion) || (!tc.restart && pending.TargetVersion == original.TargetVersion) {
				t.Fatalf("durable pending receipt = %+v, %v", pending, err)
			}
			entry, unlock = state.Applications.admissions.lock(namespace)
			if entry.writers.Load() != 0 {
				t.Error("pending receipt still depended on the process admission hold")
			}
			unlock()
			rowGate, err := observed.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer rowGate.Rollback()
			if _, err := lockApplication(ctx, rowGate, namespace); err != nil {
				t.Fatal(err)
			}
			requireDeletionBusy(t, ctx, state, owner, namespace)
			if err := rowGate.Rollback(); err != nil {
				t.Fatal(err)
			}
			exchange.reply <- tc.reply
			terminal := awaitDeletion(t, ctx, tail.committed)
			saved, err := readPublicationReceipt(ctx, observed, namespace, pending.RequestID)
			if err != nil || terminal.RequestID != pending.RequestID || terminal.Status != tc.status || saved.Status != tc.status || saved.TargetVersion != pending.TargetVersion {
				t.Fatalf("terminal receipt = %+v, response %+v, %v", saved, terminal, err)
			}
			current, err := currentConfirmedPublication(ctx, observed, namespace)
			wantVersion := original.TargetVersion
			if !tc.restart {
				wantVersion = pending.TargetVersion
			}
			if err != nil || current.Version != wantVersion {
				t.Fatalf("current version = %+v, %v", current, err)
			}
			select {
			case err := <-result:
				t.Fatalf("publication returned before response tail was released: %v", err)
			default:
			}
			accepted, err := state.DeleteApplication(ctx, owner, namespace)
			if err != nil {
				t.Fatalf("terminal receipt still blocked Delete: %v", err)
			}
			assertDeletionRow(t, ctx, observed, accepted)
			dismissTail()
			if err := awaitDeletion(t, ctx, result); err != nil {
				t.Fatalf("admitted publication did not return its terminal receipt: %v", err)
			}
		})
	}

	t.Run("restore ordering", func(t *testing.T) {
		fixture := startReviewedPackFixture(t, "deletion_restore")
		ctx, state := fixture.ctx, stateOf(t, fixture.backend)
		owner := verifiedDeletionCaller(t, ctx, state, fixture.owner)
		observer := &fixture.backend.proxy.observer
		var priorTarget EngineTarget
		eventually(t, "initial authenticated restore session", func() bool {
			var eligible bool
			priorTarget, eligible = observer.recoveryTarget()
			return eligible
		})
		fixture.source.update(t, false)
		eventually(t, "old engine session is gone", func() bool { _, eligible := observer.recoveryTarget(); return !eligible })
		store := state.publications.store.(postgresPublicationStore)
		recovery := publicationRecovery{ops: state.publications, store: store, observer: observer,
			controller: fixture.backend.placement, admissions: &state.Applications.admissions}
		seed := func(namespace string) []byte {
			t.Helper()
			data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", namespace})
			storage := postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}, log: state.history}
			revision, _, err := storage.accept(ctx, Application{Namespace: namespace}, owner.Email(), sha256.Sum256(data), data)
			if err != nil {
				t.Fatal(err)
			}
			seedConfirmedPublication(t, fixture.db, namespace, revision.ID, namespace+"-current")
			return data
		}
		stale := fixture.namespace
		stalePack := seed(stale)
		selected, err := recovery.selection(stale)
		if err != nil {
			t.Fatal(err)
		}
		accepted, err := state.DeleteApplication(ctx, owner, stale)
		if err != nil {
			t.Fatal(err)
		}
		assertDeletionRow(t, ctx, fixture.db, accepted)
		if _, err := recovery.selection(stale); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("Deleting restore selection = %v", err)
		}
		if needed, err := store.hasRestoreWork(ctx, stale); needed || err != nil {
			t.Fatalf("Deleting restore work = %t, %v", needed, err)
		}
		active := createStageApplication(t, ctx, fixture.base, fixture.owner, "restore-first")
		data := seed(active)
		planned, err := recovery.namespaces()
		if err != nil || len(planned) != 1 || planned[0] != active {
			t.Fatalf("fresh session restore plan = %v, %v", planned, err)
		}
		fixture.source.update(t, true)
		activeFixture := fixture
		activeFixture.namespace = active
		exchange := activeFixture.next(t, "/internal/v1/publish", data)
		if exchange.metadata.PublicationVersion != active+"-current" {
			t.Fatalf("restore publication version = %+v", exchange.metadata)
		}
		currentTarget, eligible := observer.recoveryTarget()
		if !eligible || currentTarget.session == priorTarget.session {
			t.Fatal("expected a fresh authenticated restore target")
		}
		if settled, err := recovery.claim(stale, currentTarget, selected, false, stalePack, nil, ""); !settled || err != nil {
			t.Fatalf("stale ordinary restore was not settled after Delete: %t, %v", settled, err)
		}
		requireDeletionBusy(t, ctx, state, owner, active)
		assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests WHERE status = 'pending'", 0)
		state.publications.mu.Lock()
		done := state.publications.restoring[active]
		staleHold := state.publications.restoring[stale]
		state.publications.mu.Unlock()
		if done == nil || staleHold != nil {
			t.Fatal("unexpected restore reservations")
		}
		exchange.reply <- reviewedPackReply{204, ""}
		awaitDeletion(t, ctx, done)
		eventually(t, "restore releases Delete admission", func() bool {
			app, err := state.DeleteApplication(ctx, owner, active)
			if errors.Is(err, errApplicationDeletionBusy) {
				return false
			}
			if err != nil {
				t.Fatal(err)
			}
			assertDeletionRow(t, ctx, fixture.db, app)
			return true
		})
		if len(fixture.exchanges) != 0 {
			t.Fatal("unexpected restore exchange for the Deleting namespace")
		}
		for _, diagnostic := range []struct {
			slug        string
			preparation string
		}{{"restore-preparation-warning", "fixture restore preparation failed"}, {"restore-exchange-warning", ""}} {
			t.Run(diagnostic.slug, func(t *testing.T) {
				namespace := createStageApplication(t, ctx, fixture.base, fixture.owner, diagnostic.slug)
				data := seed(namespace)
				selected, err := recovery.selection(namespace)
				if err != nil {
					t.Fatal(err)
				}
				started, release := make(chan struct{}), make(chan struct{})
				unblockLog := sync.OnceFunc(func() { close(release) })
				defer unblockLog()
				// Use an enabled handler and gate its output without replacing the
				// live observer, durable store or application admission registry.
				logger := slog.New(deletionRestoreLog{slog.NewTextHandler(io.Discard, nil), started, release})
				loggingRecovery := recovery
				ops := recovery.ops
				loggingRecovery.ops = newPublicationOperations(ops.ctx, store, ops.readValues, ops.placement, ops.refresh, logger)
				result := make(chan error, 1)
				go func() {
					_, err := loggingRecovery.claim(namespace, currentTarget, selected, false, data, nil, diagnostic.preparation)
					result <- err
				}()
				if diagnostic.preparation == "" {
					exchange := awaitDeletion(t, ctx, fixture.exchanges)
					if exchange.path != "/internal/v1/publish" || exchange.metadata.Namespace != namespace {
						t.Fatalf("restore sent %s for %s", exchange.path, exchange.metadata.Namespace)
					}
					requireDeletionBusy(t, ctx, state, owner, namespace)
					exchange.reply <- reviewedPackReply{422, `{"message":"fixture restore exchange failed"}`}
				}
				awaitDeletion(t, ctx, started)
				deleted := make(chan error, 1)
				go func() {
					_, err := state.DeleteApplication(ctx, owner, namespace)
					deleted <- err
				}()
				bounded, cancel := context.WithTimeout(ctx, reportSQLTimeout)
				defer cancel()
				if err := awaitDeletion(t, bounded, deleted); err != nil {
					t.Fatalf("Delete while the restore diagnostic log is blocked: %v", err)
				}
				unblockLog()
				if err := awaitDeletion(t, ctx, result); err != nil {
					t.Fatalf("restore claim could not finish reporting its diagnostic: %v", err)
				}
			})
		}
		// This synthetic receipt cannot be created after normal Delete
		// admission. Startup must still leave it alone if it encounters it.
		sqlExec(t, fixture.db, `INSERT INTO cloud_publication_requests (namespace,request_id,target_version,operation,actor,revision_id,digest)
			SELECT namespace,'deleting-pending','synthetic','publish',actor,revision_id,digest FROM cloud_publication_requests WHERE namespace=$1`, stale)
		if err := store.classifyInterrupted(ctx); err != nil {
			t.Fatal(err)
		}
		if receipt, err := store.readReceipt(ctx, stale, "deleting-pending"); err != nil || receipt.Status != publicationPending {
			t.Fatalf("ordinary startup classified Deleting receipt: %v, %v", receipt.Status, err)
		}
	})
}
