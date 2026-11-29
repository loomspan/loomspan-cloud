package cloudbackend

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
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

func TestApplicationMissionTimeoutREST(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "mission_timeout")
	backend, issuer := New(), newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	namespace := createStageApplication(t, ctx, base, owner, "timeouts")
	db := stateOf(t, backend).DB

	write := func(namespace, bearer, body string) publishHTTPResult {
		t.Helper()
		return settingRequest(t, ctx, base, namespace, bearer, "/settings/mission-timeout", body)
	}
	read := func(store postgresApplicationStore) Application {
		t.Helper()
		app, err := store.findOwned(ctx, testissuer.OwnerEmail, namespace)
		if err != nil {
			t.Fatal(err)
		}
		return app
	}
	saved := func(want *time.Duration) {
		t.Helper()
		got := read(postgresApplicationStore{db}).MissionTimeoutOverride
		if (got == nil) != (want == nil) || (want != nil && *got != *want) {
			t.Fatalf("saved override = %v, want %v", got, want)
		}
	}
	saved(nil)
	const valid = `{"override":"1m10.125s"}`
	write(namespace, "", valid).want(t, http.StatusUnauthorized)
	write(namespace, other, valid).want(t, http.StatusNotFound)
	write("u99-absent", owner, valid).want(t, http.StatusNotFound)
	saved(nil)
	write(namespace, owner, valid).want(t, http.StatusNoContent)
	want := 70125 * time.Millisecond
	saved(&want)
	for _, input := range []string{`{}`, `null`, `[]`, `{"override":45}`, `{"override":"45"}`,
		`{"override":"bad"}`, `{"override":"0s"}`, `{"override":"-1s"}`, `{"override":"120s"}`, `{"override":"121s"}`, valid + " {}"} {
		write(namespace, owner, input).want(t, http.StatusBadRequest)
		saved(&want)
	}
	if _, err := db.ExecContext(ctx, "UPDATE cloud_applications SET mission_timeout_override_ns=0 WHERE namespace=$1", namespace); err == nil {
		t.Fatal("database accepted a nonpositive override")
	}
	reopened := openFixture(t, ctx, fixture)
	app := read(postgresApplicationStore{reopened})
	reopened.Close()
	if app.MissionTimeoutOverride == nil || *app.MissionTimeoutOverride != want {
		t.Fatal("separate database connection lost the saved override")
	}
	write(namespace, owner, `{"override":null}`).want(t, http.StatusNoContent)
	saved(nil)
	sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	write(namespace, owner, valid).want(t, http.StatusConflict, "Deleting")
	saved(nil)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	write(namespace, owner, valid).want(t, http.StatusServiceUnavailable)
}

func TestMissionTimeoutSelectionPreservesCappedOverride(t *testing.T) {
	policy := cloudconfig.MissionTimeoutPolicy{Default: 60 * time.Second, Maximum: 80 * time.Second}
	below, equal, above := 70125*time.Millisecond, 80*time.Second, 90*time.Second
	for _, test := range []struct {
		override         *time.Duration
		saved, effective string
		capped           bool
	}{
		{nil, "", "60s", false},
		{&below, "70125ms", "70125ms", false},
		{&equal, "80s", "80s", false},
		{&above, "90s", "80s", true},
	} {
		status := applicationMissionTimeoutStatus(Application{MissionTimeoutOverride: test.override}, policy, nil)
		if status.Active != nil || status.Maximum != "80s" || status.Effective != test.effective ||
			status.AboveMaximum != test.capped || (test.override == nil) != (status.Override == nil) ||
			(status.Override != nil && *status.Override != test.saved) {
			t.Fatalf("unexpected status %+v for override %v", status, test.override)
		}
	}
	for _, want := range []time.Duration{time.Second, below, below + time.Nanosecond, time.Nanosecond} {
		if got, err := time.ParseDuration(missionTimeoutString(want)); err != nil || got != want {
			t.Fatalf("duration %s round trip = %s, %v", want, got, err)
		}
	}
}
