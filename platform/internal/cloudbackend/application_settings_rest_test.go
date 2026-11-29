package cloudbackend

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationTracePolicyREST(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "trace_settings")
	backend, issuer := New(), newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	namespace := createStageApplication(t, ctx, base, owner, "trace")
	db := stateOf(t, backend).DB

	write := func(namespace, bearer, body string) publishHTTPResult {
		t.Helper()
		return settingRequest(t, ctx, base, namespace, bearer, "/settings/trace-policy", body)
	}
	saved := func(want string) {
		t.Helper()
		app, err := (postgresApplicationStore{db}).findOwned(ctx, testissuer.OwnerEmail, namespace)
		if err != nil || app.TracePersistence != want {
			t.Fatalf("saved policy = %q, %v, want %q", app.TracePersistence, err, want)
		}
	}
	saved("ONERROR")
	const always = `{"tracePersistencePolicy":"ALWAYS"}`
	write(namespace, "", always).want(t, http.StatusUnauthorized)
	write(namespace, other, always).want(t, http.StatusNotFound)
	write("u99-absent", owner, always).want(t, http.StatusNotFound)
	saved("ONERROR")
	result := write(namespace, owner, always)
	result.want(t, http.StatusNoContent)
	if len(result.body) != 0 {
		t.Fatal("successful setting edit returned a response body")
	}
	for _, bad := range []string{`{"tracePersistencePolicy":"always"}`, `{}`, `null`,
		`{"tracePersistencePolicy":null}`, `{"tracePersistencePolicy":123}`, `{"tracePersistencePolicy":`, always + " {}"} {
		write(namespace, owner, bad).want(t, http.StatusBadRequest)
		saved("ALWAYS")
	}
	write(namespace, owner, `{"tracePersistencePolicy":"NEVER"}`).want(t, http.StatusNoContent)
	saved("NEVER")
	write(namespace, owner, `{"tracePersistencePolicy":"ONERROR"}`).want(t, http.StatusNoContent)
	saved("ONERROR")
	sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	write(namespace, owner, "malformed").want(t, http.StatusConflict, "Deleting")
	saved("ONERROR")
}
