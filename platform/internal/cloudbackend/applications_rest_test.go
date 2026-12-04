package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudauth"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type applicationSpy struct {
	unimplementedSkillRoleStore
	unimplementedIntegrationStore
	creates, lookups, discoveries int
	email, slug                   string
	app                           Application
	existing                      bool
	lookupErr                     error
	createErr                     error
	roles                         map[string]ApplicationRole
}

func (store *applicationSpy) create(_ context.Context, email, slug string) (Application, bool, error) {
	store.creates++
	store.email, store.slug = email, slug
	return store.app, store.existing, store.createErr
}

func (store *applicationSpy) findAccessible(_ context.Context, email, namespace string, _ bool) (applicationAccess, error) {
	store.lookups++
	if store.lookupErr != nil {
		return applicationAccess{}, store.lookupErr
	}
	role := store.roles[email]
	if email == testissuer.OwnerEmail {
		role = OwnerRole
	}
	if role == "" || namespace != store.app.Namespace {
		return applicationAccess{}, sql.ErrNoRows
	}
	return applicationAccess{app: store.app, role: role}, nil
}

func (store *applicationSpy) discover(context.Context, string) ([]discoverableApplication, error) {
	store.discoveries++
	return nil, nil
}

func (store *applicationSpy) findCurrent(_ context.Context, namespace string) (Application, error) {
	if namespace != store.app.Namespace {
		return Application{}, sql.ErrNoRows
	}
	return store.app, store.lookupErr
}

func (*applicationSpy) listMembers(context.Context, string) ([]applicationMember, error) {
	return nil, errors.New("unexpected member listing")
}

func (*applicationSpy) changeMember(context.Context, Application, string, *ApplicationRole) (membershipChange, error) {
	return membershipChange{}, errors.New("unexpected member edit")
}

type unimplementedSkillRoleStore struct{}

var errUnexpectedSkillRoleOperation = errors.New("unexpected skill role store operation")

func (unimplementedSkillRoleStore) listSkillRoles(context.Context, string) ([]string, error) {
	return nil, errUnexpectedSkillRoleOperation
}

func (unimplementedSkillRoleStore) listSkillRoleGrants(context.Context, string, string) ([]string, error) {
	return nil, errUnexpectedSkillRoleOperation
}

func (unimplementedSkillRoleStore) changeSkillRole(context.Context, Application, string, bool) (skillRoleChange, error) {
	return skillRoleChange{}, errUnexpectedSkillRoleOperation
}

func (unimplementedSkillRoleStore) changeSkillRoleGrant(context.Context, Application, skillRoleGrant, bool) (bool, error) {
	return false, errUnexpectedSkillRoleOperation
}

type restIssuer struct {
	server  *httptest.Server
	url     string
	key     testissuer.Key
	handler atomic.Pointer[http.Handler]
	fetches atomic.Int32
}

func newRESTIssuer(t *testing.T) *restIssuer {
	t.Helper()
	issuer := &restIssuer{key: restKey(t)}
	issuer.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer.fetches.Add(1)
		if handler := issuer.handler.Load(); handler != nil {
			(*handler).ServeHTTP(w, r)
		} else {
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	t.Cleanup(issuer.server.Close)
	issuer.url = issuer.server.URL + "/auth/v1"
	issuer.publish(t, issuer.key)
	return issuer
}

func restKey(t *testing.T) testissuer.Key {
	t.Helper()
	key, err := testissuer.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func (issuer *restIssuer) publish(t *testing.T, keys ...testissuer.Key) {
	t.Helper()
	handler, err := testissuer.JWKSHandler(issuer.url, keys...)
	if err != nil {
		t.Fatal(err)
	}
	issuer.handler.Store(&handler)
}

func (issuer *restIssuer) claims(email string) map[string]any {
	return testissuer.Claims(issuer.url, email, time.Now(), time.Minute)
}

func signREST(t *testing.T, key testissuer.Key, claims map[string]any) string {
	t.Helper()
	token, err := key.Sign(claims)
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

func tamperSignature(t *testing.T, bearer string) string {
	t.Helper()
	segments := strings.Split(bearer, ".")
	signature, err := base64.RawURLEncoding.DecodeString(segments[2])
	if err != nil {
		t.Fatal(err)
	}
	signature[0] ^= 1
	segments[2] = base64.RawURLEncoding.EncodeToString(signature)
	return strings.Join(segments, ".")
}

func (issuer *restIssuer) bearer(t *testing.T, email string) string {
	t.Helper()
	return signREST(t, issuer.key, issuer.claims(email))
}

func createRequest(method, path, bearer, body string) *http.Request {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	request.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		request.Header.Set("Authorization", bearer)
	}
	return request
}

func createRecorder(backend *Backend, bearer, body string) *httptest.ResponseRecorder {
	res := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(res, createRequest(http.MethodPost, createApplicationPath, bearer, body))
	return res
}

func assertMessage(t *testing.T, status int, contentType string, body []byte, want int) {
	t.Helper()
	var message struct{ Message string }
	if status != want || contentType != "application/json" || json.Unmarshal(body, &message) != nil || message.Message == "" {
		t.Fatalf("response = %d %s %s, want %d JSON message", status, contentType, body, want)
	}
}

func routeRuntime(backend *Backend, issuer *restIssuer, store applicationStore) *RuntimeState {
	state := &RuntimeState{
		Verifier:     cloudauth.New(issuer.url, issuer.server.Client().Transport),
		Applications: &ApplicationOperations{store: store, publicOrigin: "https://cloud.example.test"},
		logger:       slog.New(slog.DiscardHandler),
	}
	backend.runtime.Store(state)
	return state
}

func TestCreateApplicationAuthentication(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend := New()
	store := &applicationSpy{app: Application{Namespace: "u1-sales", State: ApplicationActive}}
	routeRuntime(backend, issuer, store)
	good := issuer.bearer(t, " OWNER@EXAMPLE.TEST ")
	for _, tc := range []struct {
		name, claim string
		value       any
		remove      bool
	}{
		{"missing email", "email", nil, true},
		{"null email", "email", nil, false},
		{"numeric email", "email", 7, false},
		{"empty email", "email", "", false},
		{"blank email", "email", " \t ", false},
		{"anonymous", "is_anonymous", true, false},
		{"missing anonymous", "is_anonymous", nil, true},
		{"null anonymous", "is_anonymous", nil, false},
		{"string anonymous", "is_anonymous", "false", false},
		{"missing audience", "aud", nil, true},
		{"numeric audience", "aud", 83, false},
		{"null array audience", "aud", []any{"authenticated", nil}, false},
		{"case-only audience", "aud", "Authenticated", false},
		{"substring audience", "aud", "authenticated-extra", false},
		{"MCP audience", "aud", []string{"https://cloud.example.test/mcp"}, false},
		{"expired", "exp", time.Now().Add(-time.Minute).Unix(), false},
		{"expiry edge", "exp", time.Now().Unix(), false},
		{"missing expiry", "exp", nil, true},
		{"wrong issuer", "iss", "https://issuer.example.test/auth/v1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			claims := issuer.claims(testissuer.OwnerEmail)
			claims["user_metadata"] = map[string]any{"email": testissuer.OwnerEmail, "email_verified": true}
			if tc.remove {
				delete(claims, tc.claim)
			} else {
				claims[tc.claim] = tc.value
			}
			res := createRecorder(backend, signREST(t, issuer.key, claims), `{"slug":"sales"}`)
			assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusUnauthorized)
			if store.creates != 0 || store.lookups != 0 {
				t.Fatal("rejected claims reached the store")
			}
		})
	}
	segments := strings.Split(good, ".")
	withHeader := func(header string) string {
		return "Bearer " + base64.RawURLEncoding.EncodeToString([]byte(header)) + "." + segments[1] + "." + segments[2]
	}
	for _, header := range []string{
		"", "Basic " + strings.TrimPrefix(good, "Bearer "), "Bearer malformed", tamperSignature(t, good),
		withHeader(`{"alg":"ES256"}`), withHeader(`{"alg":"ES256","kid":7}`),
		withHeader(`{"alg":"HS256","kid":"symmetric"}`), withHeader(`{"alg":"none","kid":"unsigned"}`),
	} {
		res := createRecorder(backend, header, `{"slug":"sales"}`)
		assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusUnauthorized)
	}
	if issuer.fetches.Load() != 1 || store.creates != 0 || store.lookups != 0 {
		t.Fatal("invalid credentials made an unexpected call")
	}
	rotated := restKey(t)
	unknown := signREST(t, rotated, issuer.claims(testissuer.OwnerEmail))
	issuer.handler.Store(nil)
	res := createRecorder(backend, unknown, `{"slug":"sales"}`)
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusServiceUnavailable)
	issuer.publish(t, issuer.key)
	res = createRecorder(backend, unknown, `{"slug":"sales"}`)
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusUnauthorized)
	if issuer.fetches.Load() != 3 || store.creates != 0 || store.lookups != 0 {
		t.Fatal("unknown-key failures did not fetch once each before application access")
	}
	issuer.publish(t, rotated)
	res = createRecorder(backend, unknown, `{"slug":"sales"}`)
	if res.Code != http.StatusCreated || issuer.fetches.Load() != 4 || store.creates != 1 {
		t.Fatal("rotated bearer did not reach the ordinary Create path")
	}
	issuer.publish(t, issuer.key)
	for _, body := range []string{`{}`, `null`, `[]`, `{"slug":null}`, `{"slug":5}`, `{"slug":`, `{"slug":"sales"} {}`} {
		res := createRecorder(backend, good, body)
		assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusBadRequest)
	}
	if store.creates != 1 {
		t.Fatal("malformed request reached the application store")
	}
	claims := issuer.claims(" OWNER@EXAMPLE.TEST ")
	claims["aud"] = []string{"another", cloudauth.RESTAudience}
	claims["user_metadata"] = map[string]any{"email": testissuer.NonownerEmail}
	for _, token := range []string{good, signREST(t, issuer.key, claims)} {
		res := createRecorder(backend, token, `{"slug":"sales","email":"nonowner@example.test"}`)
		if res.Code != 201 || res.Body.String() != "{\"applicationId\":\"u1-sales\",\"namespace\":\"u1-sales\",\"existing\":false}\n" ||
			store.email != testissuer.OwnerEmail || store.slug != "sales" {
			t.Fatalf("valid Create did not use signed identity: %d %s", res.Code, res.Body.String())
		}
	}
	store.existing = true
	res = createRecorder(backend, good, `{"slug":"sales"}`)
	if res.Code != 200 || !strings.Contains(res.Body.String(), `"existing":true`) {
		t.Fatalf("Create repeat: %d %s", res.Code, res.Body)
	}
	store.app.State = ApplicationDeleting
	res = createRecorder(backend, good, `{"slug":"sales"}`)
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusConflict)
	if !strings.Contains(res.Body.String(), `"applicationId":"u1-sales","state":"Deleting"`) {
		t.Fatal("conflict did not contain application identity and lifecycle")
	}
	for _, tc := range []struct {
		method, path string
		want         int
	}{
		{http.MethodGet, createApplicationPath, 200},
		{http.MethodPatch, createApplicationPath, 405},
		{http.MethodPost, createApplicationPath + "/", 404},
		{http.MethodPost, createApplicationPath + "/u1-sales/staging", 409},
		{http.MethodPost, createApplicationPath + "/u1-sales/publish", 409},
		{http.MethodPost, createApplicationPath + "/u1-sales/invoke", 409},
	} {
		res := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(res, createRequest(tc.method, tc.path, good, `{"slug":"sales"}`))
		if res.Code != tc.want {
			t.Fatalf("unexpected route %s %s: %d", tc.method, tc.path, res.Code)
		}
	}
}

func TestCreateApplicationIssuerRecovery(t *testing.T) {
	issuer := newRESTIssuer(t)
	issuer.handler.Store(nil)
	backend := New()
	store := &applicationSpy{app: Application{Namespace: "u1-sales", State: ApplicationActive}}
	res := createRecorder(backend, "", `{"slug":"sales"}`)
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusServiceUnavailable)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	address, stop := serveFixture(t, ctx, backend, cloudconfig.Postgres{
		Host: "127.0.0.1", Port: 5432, Database: "fixture", User: "fixture", TLSMode: "disable", PasswordFile: "/fixture/password",
	}, StartupDependencies{
		Connect:               func(context.Context, cloudconfig.Postgres) (*sql.DB, error) { return sql.Open("pgx", "") },
		Migrate:               func(context.Context, *sql.DB) error { return nil },
		InitializeVariableKey: fakeVariableKey,
		ClassifyPublications:  func(context.Context, *sql.DB) error { return nil },
		IssuerTransport:       issuer.server.Client().Transport,
		Wait:                  func(ctx context.Context, _ time.Duration) bool { <-ctx.Done(); return false },
	}, slog.New(slog.DiscardHandler), issuer.url)
	defer stop()
	waitForStatus(t, ctx, address, http.StatusOK)
	state := stateOf(t, backend)
	state.Applications = &ApplicationOperations{store: store, publicOrigin: "https://cloud.example.test"}
	backend.runtime.Store(&state)
	token := issuer.bearer(t, testissuer.OwnerEmail)
	status, header, body := postApplication(t, strings.TrimSuffix(address, ReadinessPath), token, `{"slug":"sales"}`)
	assertMessage(t, status, header.Get("Content-Type"), body, http.StatusServiceUnavailable)
	if store.creates != 0 || store.lookups != 0 || issuer.fetches.Load() != 1 {
		t.Fatal("failed cold fetch reached the application store")
	}
	issuer.publish(t, issuer.key)
	status, _, body = postApplication(t, strings.TrimSuffix(address, ReadinessPath), token, `{"slug":"sales"}`)
	if status != http.StatusCreated || store.creates != 1 || issuer.fetches.Load() != 2 {
		t.Fatalf("same process did not recover: %d %s", status, body)
	}
}

func TestApplicationPermission(t *testing.T) {
	issuer := newRESTIssuer(t)
	store := &applicationSpy{app: Application{Namespace: "u1-sales", State: ApplicationDeleting}}
	state := routeRuntime(New(), issuer, store)
	downstream := 0
	check := func(bearer, namespace string, permission ApplicationPermission) *httptest.ResponseRecorder {
		req := createRequest(http.MethodGet, "/", bearer, "")
		res := httptest.NewRecorder()
		caller, err := verifyRESTCaller(state.Verifier, req)
		if err == nil {
			var app Application
			app, err = state.Applications.RequireApplication(req.Context(), caller, namespace, permission)
			if err == nil {
				downstream++
				writeJSON(res, http.StatusOK, app.State)
				return res
			}
		}
		writeApplicationError(res, state.logger, err)
		return res
	}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	nonowner := issuer.bearer(t, testissuer.NonownerEmail)
	for _, permission := range []ApplicationPermission{ManagerPermission, CallerPermission} {
		res := check(owner, store.app.Namespace, permission)
		if res.Code != 200 || res.Body.String() != "\"Deleting\"\n" {
			t.Fatalf("owner permission %d returned %d %s", permission, res.Code, res.Body)
		}
		denied := check(nonowner, store.app.Namespace, permission)
		missing := check(nonowner, "u8-missing", permission)
		assertMessage(t, denied.Code, denied.Header().Get("Content-Type"), denied.Body.Bytes(), http.StatusNotFound)
		if missing.Code != denied.Code || missing.Body.String() != denied.Body.String() {
			t.Fatal("permission exposed another owner's application")
		}
	}
	store.lookupErr = errors.New("fixture lookup failed")
	res := check(owner, store.app.Namespace, ManagerPermission)
	assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusServiceUnavailable)
	if store.lookups != 7 || store.creates != 0 || downstream != 2 {
		t.Fatal("permission did not perform a current read or reached a denied downstream operation")
	}
	unsupported := check(owner, store.app.Namespace, ApplicationPermission(0))
	assertMessage(t, unsupported.Code, unsupported.Header().Get("Content-Type"), unsupported.Body.Bytes(), http.StatusInternalServerError)
	claims := issuer.claims(testissuer.OwnerEmail)
	claims["exp"] = time.Now().Add(-time.Minute).Unix()
	bad := signREST(t, issuer.key, claims)
	for _, authorization := range []string{bad, tamperSignature(t, owner)} {
		res := check(authorization, store.app.Namespace, CallerPermission)
		assertMessage(t, res.Code, res.Header().Get("Content-Type"), res.Body.Bytes(), http.StatusUnauthorized)
	}
	if store.lookups != 7 || downstream != 2 {
		t.Fatal("invalid permission credentials reached the store")
	}
}

func postApplication(t *testing.T, address, authorization, body string) (int, http.Header, []byte) {
	t.Helper()
	res, err := doPostApplication(t.Context(), address, authorization, body)
	if err != nil {
		t.Fatal(err)
	}
	return res.status, res.header, res.body
}

type createHTTPResult struct {
	status int
	header http.Header
	body   []byte
}

func doPostApplication(ctx context.Context, address, authorization, body string) (createHTTPResult, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address+createApplicationPath, strings.NewReader(body))
	if err != nil {
		return createHTTPResult{}, err
	}
	request.Header.Set("Authorization", authorization)
	request.Header.Set("Content-Type", "application/json")
	response, err := (&http.Client{Timeout: 5 * time.Second}).Do(request)
	if err != nil {
		return createHTTPResult{}, fmt.Errorf("Create request: %w", err)
	}
	defer response.Body.Close()
	bytes, err := io.ReadAll(response.Body)
	return createHTTPResult{response.StatusCode, response.Header, bytes}, err
}
