package cloudbackend

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationRequestsSettingsREST(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "requests_settings")
	backend, issuer := New(), newRESTIssuer(t)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	namespace := createStageApplication(t, ctx, base, owner, "requests")
	db := stateOf(t, backend).DB
	write := func(target, bearer, body string) publishHTTPResult {
		return settingRequest(t, ctx, base, target, bearer, "/settings/requests", body)
	}
	saved := func(want bool) {
		t.Helper()
		app, err := (postgresApplicationStore{db}).findOwned(ctx, testissuer.OwnerEmail, namespace)
		if err != nil || app.RequestsEnabled != want {
			t.Fatalf("saved request setting = %t, %v, want %t", app.RequestsEnabled, err, want)
		}
	}
	const disable = `{"requestsEnabled":false}`
	const enable = `{"requestsEnabled":true}`
	write(namespace, "", disable).want(t, 401)
	foreign, missing := write(namespace, other, disable), write("u99-absent", other, disable)
	foreign.want(t, 404)
	missing.want(t, 404)
	if string(foreign.body) != string(missing.body) {
		t.Fatal("the write exposed a foreign application")
	}
	saved(true)
	for range 2 {
		result := write(namespace, owner, disable)
		result.want(t, 204)
		if len(result.body) != 0 {
			t.Fatal("write returned a body")
		}
	}
	for _, body := range []string{`{}`, `null`, `[]`, `{"requestsEnabled":null}`, `{"requestsEnabled":1}`, `{"requestsEnabled":"true"}`,
		`{"requestsEnabled":`, enable + " {}", enable + strings.Repeat(" ", applicationSettingsBodyLimit)} {
		write(namespace, owner, body).want(t, 400)
		saved(false)
	}
	write(namespace, owner, enable).want(t, 204)
	saved(true)
	var editors sync.WaitGroup
	results := make(chan bool, 2)
	for range 2 {
		editors.Go(func() {
			changed, err := setRequestsEnabled(ctx, db, namespace, testissuer.OwnerEmail, false)
			if err != nil {
				t.Error(err)
			}
			results <- changed
		})
	}
	editors.Wait()
	if first, second := <-results, <-results; first == second {
		t.Fatal("expected exactly one durable setting change")
	}
	saved(false)

	// A state change can happen after the handler's authorization read.
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	result := make(chan publishHTTPResult, 1)
	go func() {
		result <- write(namespace, owner, enable)
	}()
	eventually(t, "authorized switch write is waiting on the application row", func() bool {
		var waiting bool
		return db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
			WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR UPDATE OF a%')`).
			Scan(&waiting) == nil && waiting
	})
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	(<-result).want(t, 409, "Deleting")
	write(namespace, owner, "malformed").want(t, 409, "Deleting")
	saved(false)
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	write(namespace, owner, enable).want(t, 503)
}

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
