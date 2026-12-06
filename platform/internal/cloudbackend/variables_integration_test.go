package cloudbackend

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func writeFixtureVariableKey(t *testing.T, path string, fill byte) {
	t.Helper()
	key := base64.StdEncoding.EncodeToString(bytes.Repeat([]byte{fill}, 32))
	if err := os.WriteFile(path, []byte(key), 0600); err != nil {
		t.Fatal("could not write synthetic key file")
	}
}

func TestRestoredVariableKeyVerificationIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restored_key")
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	keyPath := filepath.Join(t.TempDir(), "key")
	writeFixtureVariableKey(t, keyPath, 17)
	if err := checkExistingVariableKey(ctx, db, keyPath); err == nil {
		t.Fatal("recovery accepted a database without the key-check schema")
	}
	sqlExec(t, db, "CREATE TABLE cloud_variable_key_check (singleton boolean PRIMARY KEY CHECK (singleton), ciphertext bytea NOT NULL)")
	sqlExec(t, db, "CREATE TABLE cloud_application_variables (name text)")
	if err := checkExistingVariableKey(ctx, db, keyPath); err == nil || !strings.Contains(err.Error(), "key check is missing") {
		t.Fatal("recovery accepted a database without the original singleton")
	}
	assertCount(t, db, "SELECT count(*) FROM cloud_variable_key_check", 0)
	if _, err := initializeVariableKey(ctx, db, keyPath); err != nil {
		t.Fatal("ordinary startup could not create fixture check:", err)
	}
	var original []byte
	if err := db.QueryRowContext(ctx, "SELECT ciphertext FROM cloud_variable_key_check WHERE singleton").Scan(&original); err != nil {
		t.Fatal("could not read the original fixture check")
	}
	if err := checkExistingVariableKey(ctx, db, keyPath); err != nil {
		t.Fatal("recovery rejected the original key:", err)
	}
	writeFixtureVariableKey(t, keyPath, 18)
	if err := checkExistingVariableKey(ctx, db, keyPath); err == nil || !strings.Contains(err.Error(), "does not match PostgreSQL") {
		t.Fatal("recovery accepted a different canonical key")
	}
	var actual []byte
	if err := db.QueryRowContext(ctx, "SELECT ciphertext FROM cloud_variable_key_check WHERE singleton").Scan(&actual); err != nil ||
		!bytes.Equal(actual, original) {
		t.Fatal("recovery changed the original fixture check")
	}
}

func TestPostgresApplicationVariablesIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "variables")
	issuer := newRESTIssuer(t)
	backend := New()
	tls := makeStageTLS(t)
	packs := make(chan []byte, 4)
	peer := tls.peer(t, stageObservationPeer(backend, jvmOne, nil, func(w http.ResponseWriter, r *http.Request) {
		parts, err := r.MultipartReader()
		if err != nil {
			t.Error("Validate request was not multipart")
			return
		}
		pack, err := parts.NextPart()
		if err != nil {
			t.Error("missing Validate ZIP")
			return
		}
		data, err := io.ReadAll(pack)
		if err != nil {
			t.Error("could not read Validate ZIP")
			return
		}
		metadata, err := parts.NextPart()
		if err != nil {
			t.Error("missing Validate metadata")
			return
		}
		var fields map[string]json.RawMessage
		if err := json.NewDecoder(metadata).Decode(&fields); err != nil ||
			len(fields) != 2 || fields["runtimeSettings"] == nil || fields["namespace"] == nil {
			t.Error("Validate metadata should have only namespace and runtimeSettings")
		}
		packs <- data
		fmt.Fprint(w, invalidEngineReport)
	}))
	source := controlledStagePodSource()
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, t.TempDir(), issuer)
	source.update(t, true)
	waitStagePlacement(t, backend)
	state := stateOf(t, backend)
	db := state.DB
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	namespace := createStageApplication(t, ctx, base, owner, "one")
	otherNamespace := createStageApplication(t, ctx, base, other, "two")
	send := func(method, namespace, bearer, query, body string) stageHTTPResult {
		request, err := http.NewRequestWithContext(ctx, method, base+createApplicationPath+"/"+namespace+"/variables"+query, strings.NewReader(body))
		if err != nil {
			return stageHTTPResult{err: err}
		}
		request.Header.Set("Authorization", bearer)
		request.Header.Set("Content-Type", "application/json")
		return sendStage(http.DefaultClient, request)
	}
	must := func(result stageHTTPResult, status int) {
		t.Helper()
		if result.err != nil || result.status != status {
			t.Fatalf("variable request = %d, error %v, want %d", result.status, result.err, status)
		}
	}
	put := func(namespace, bearer, name, value string) stageHTTPResult {
		body, err := json.Marshal(map[string]string{"name": name, "value": value})
		if err != nil {
			return stageHTTPResult{err: err}
		}
		return send("PUT", namespace, bearer, "", string(body))
	}
	remove := func(namespace, name string) stageHTTPResult {
		return send("DELETE", namespace, owner, "?name="+url.QueryEscape(name), "")
	}
	assertValues := func(namespace string, names []string, expected map[string]string) {
		t.Helper()
		actual, err := state.variables.readValues(ctx, namespace, names)
		if err != nil || !reflect.DeepEqual(actual, expected) {
			t.Fatalf("exact private value comparison failed: %v", err)
		}
	}
	firstValue := " \tprivate synthetic East value\n "
	otherValue := "private synthetic West value"
	must(put(namespace, owner, "place", firstValue), 204)
	must(put(otherNamespace, other, "place", otherValue), 204)
	must(put(namespace, owner, "Place", "different case"), 204)
	must(put(namespace, owner, "X\x00Y", "valid interior NUL name"), 204)
	must(put(namespace, owner, strings.Repeat("é", 128), "multibyte"), 204)
	must(put(namespace, owner, strings.Repeat("é", 128)+"x", "too long"), 400)
	must(put(namespace, owner, "place", " \t"), 400)
	must(put(namespace, other, "place", "forbidden"), 404)
	must(send("GET", namespace, other, "", ""), 404)
	must(send("DELETE", namespace, other, "?name=place", ""), 404)
	assertValues(namespace, []string{"place", "place", "X\x00Y", "absent"}, map[string]string{"place": firstValue, "X\x00Y": "valid interior NUL name"})
	assertValues(otherNamespace, []string{"place", "Place"}, map[string]string{"place": otherValue})
	assertValues(namespace, nil, map[string]string{})

	first := savedVariableCiphertext(t, db, namespace, "place")
	if bytes.Contains(first, []byte(firstValue)) {
		t.Fatal("saved row contains the plaintext value")
	}
	must(put(namespace, owner, "place", firstValue), 204)
	second := savedVariableCiphertext(t, db, namespace, "place")
	if bytes.Equal(first, second) {
		t.Fatal("repeated encryption reused ciphertext")
	}
	sqlExec(t, db, "UPDATE cloud_application_variables SET ciphertext=$1 WHERE namespace=$2 AND name=$3", first, namespace, []byte("Place"))
	sqlExec(t, db, "UPDATE cloud_application_variables SET ciphertext=$1 WHERE namespace=$2 AND name=$3", first, otherNamespace, []byte("place"))
	for _, selection := range [][2]string{{namespace, "Place"}, {otherNamespace, "place"}} {
		_, err := state.variables.readValues(ctx, selection[0], []string{selection[1]})
		if !errors.Is(err, errVariableCiphertext) {
			t.Fatal("stored ciphertext could be moved to another identity")
		}
	}
	list := send("GET", namespace, owner, "", "")
	must(list, 200)
	if strings.Contains(string(list.body), firstValue) || strings.Contains(string(list.body), `"value"`) ||
		!strings.Contains(string(list.body), `{"name":"Place","configured":true}`) {
		t.Fatal("names-only GET must include configured names without reading ciphertext")
	}
	must(remove(namespace, "Place"), 204)
	must(put(otherNamespace, other, "place", otherValue), 204)

	// Stage observes row presence even when the value cannot be authenticated.
	sqlExec(t, db, "UPDATE cloud_application_variables SET ciphertext=$1 WHERE namespace=$2 AND name=$3", []byte("corrupted synthetic ciphertext"), namespace, []byte("place"))
	pack := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label},
			stageEntry{"loomspan/skills/echo.yaml", "name: echo\nexecutor: fixture\nconfig: {a: {$var: place}, b: [{$var: missing}, {$var: place}, {$var: missing}]}\n"})
	}
	assertFeedback := func(report *CompletedValidation, missing []string) {
		t.Helper()
		if report == nil || report.EngineReport.Valid || len(report.EngineReport.Issues) != 1 ||
			report.EngineReport.Issues[0].Message != "Unknown executor" {
			t.Fatal("validation must return independent engine feedback")
		}
		var paths []string
		for _, occurrence := range report.MissingVariables {
			if occurrence.Source != "loomspan/skills/echo.yaml" {
				t.Fatal("validation lost the pack-relative authored source")
			}
			paths = append(paths, occurrence.Path)
		}
		if !reflect.DeepEqual(paths, missing) {
			t.Fatalf("missing occurrence paths = %v, want %v", paths, missing)
		}
	}
	assertExchange := func(data []byte, expectedDispatch bool) {
		t.Helper()
		select {
		case sent := <-packs:
			if !expectedDispatch || !bytes.Equal(sent, data) {
				t.Fatal("Validate dispatch changed the exact ZIP or replayed completed work")
			}
		default:
			if expectedDispatch {
				t.Fatal("validation did not send Validate")
			}
		}
	}
	stage := func(label string, expectedDispatch bool, missing []string) string {
		t.Helper()
		data := pack(label)
		reply := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), owner, bytes.NewReader(data))).revision(t, "completed")
		assertFeedback(reply.Validation.CompletedValidation, missing)
		assertExchange(data, expectedDispatch)
		return reply.RevisionID
	}
	original := stage("original", true, []string{"config.b[0]", "config.b[2]"})
	originalPack := pack("original")
	inspected, err := publicationpack.Inspect(namespace, originalPack)
	if err != nil {
		t.Fatal(err)
	}
	app, err := findApplication(ctx, db, namespace)
	if err != nil {
		t.Fatal(err)
	}
	fresh := func(missing []string) {
		t.Helper()
		report := state.staging.validateConfiguredNames(app, originalPack, inspected.Variables)
		assertFeedback(report.CompletedValidation, missing)
		assertExchange(originalPack, true)
	}
	fresh([]string{"config.b[0]", "config.b[2]"})
	must(remove(namespace, "place"), 204)
	fresh([]string{"config.a", "config.b[0]", "config.b[1]", "config.b[2]"})
	list = send("GET", namespace, owner, "", "")
	must(list, 200)
	if strings.Contains(string(list.body), `"place"`) || currentStage(t, db, namespace) != original {
		t.Fatal("removing a referenced name changed staging or left the name configured")
	}
	if replay := stage("original", false, []string{"config.b[0]", "config.b[2]"}); replay != original {
		t.Fatal("identical upload did not reuse completed feedback")
	}
	if fresh := stage("fresh", true, []string{"config.a", "config.b[0]", "config.b[1]", "config.b[2]"}); fresh == original {
		t.Fatal("fresh validation did not use current name presence")
	}

	lock := func() *sql.Tx {
		t.Helper()
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { tx.Rollback() })
		if _, err := lockApplication(ctx, tx, namespace); err != nil {
			t.Fatal(err)
		}
		return tx
	}
	tx := lock()
	early, late := make(chan stageHTTPResult, 1), make(chan stageHTTPResult, 1)
	go func() { early <- put(namespace, owner, "place", "first edit") }()
	awaitStagingRowWait(t, ctx, db, 1)
	go func() { late <- put(namespace, owner, "place", "last edit") }()
	awaitStagingRowWait(t, ctx, db, 2)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	must(readStageResponse(t, early), 204)
	must(readStageResponse(t, late), 204)
	assertValues(namespace, []string{"place"}, map[string]string{"place": "last edit"})
	tx = lock()
	go func() { late <- remove(namespace, "place") }()
	awaitStagingRowWait(t, ctx, db, 1)
	if _, err := tx.ExecContext(ctx, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	denied := readStageResponse(t, late)
	must(denied, 409)
	if !strings.Contains(string(denied.body), `"reason":"Deleting"`) {
		t.Fatal("the final write lock must enforce the lifecycle gate")
	}
	assertValues(namespace, []string{"place"}, map[string]string{"place": "last edit"})
}

func savedVariableCiphertext(t *testing.T, db *sql.DB, namespace, name string) []byte {
	t.Helper()
	var ciphertext []byte
	if err := db.QueryRowContext(t.Context(), "SELECT ciphertext FROM cloud_application_variables WHERE namespace=$1 AND name=$2", namespace, []byte(name)).Scan(&ciphertext); err != nil {
		t.Fatal("could not read fixture ciphertext:", err)
	}
	return ciphertext
}

type variableKeyLog chan string

func (logs variableKeyLog) Write(message []byte) (int, error) {
	if bytes.Contains(message, []byte("stage=variable-key")) {
		select {
		case logs <- string(message):
		default:
		}
	}
	return len(message), nil
}

func TestApplicationVariableKeyIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "variable_key")
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	keyPath := filepath.Join(t.TempDir(), "mounted-key")
	backup := filepath.Join(t.TempDir(), "recovery-key")
	writeFixtureVariableKey(t, keyPath, 1)
	writeFixtureVariableKey(t, backup, 1)
	deps := StartupDependencies{VariableKeyFile: keyPath, Wait: func(ctx context.Context, _ time.Duration) bool {
		return waitFor(ctx, 50*time.Millisecond)
	}}
	backend := New()
	address, stop := serveFixture(t, ctx, backend, fixture, deps, slog.New(slog.DiscardHandler))
	waitForStatus(t, ctx, address, 200)
	sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
	sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
	const value = "synthetic initial private value"
	if err := stateOf(t, backend).variables.set(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, "region", value); err != nil {
		t.Fatal(err)
	}
	readCheck := func() []byte {
		t.Helper()
		var raw []byte
		if err := db.QueryRowContext(ctx, "SELECT ciphertext FROM cloud_variable_key_check WHERE singleton").Scan(&raw); err != nil {
			t.Fatal("could not read the key check:", err)
		}
		return raw
	}
	check := readCheck()
	sealed := savedVariableCiphertext(t, db, stageNamespace, "region")
	assertUnchanged := func() {
		t.Helper()
		if !bytes.Equal(check, readCheck()) || !bytes.Equal(sealed, savedVariableCiphertext(t, db, stageNamespace, "region")) {
			t.Fatal("startup changed initialized key check or ciphertext")
		}
	}
	stop()
	logs := make(variableKeyLog, 8)
	waitKeyLog := func(wanted string) {
		t.Helper()
		select {
		case observed := <-logs:
			if !strings.Contains(observed, wanted) || strings.Contains(observed, value) ||
				strings.Contains(observed, base64.StdEncoding.EncodeToString(check)) || strings.Contains(observed, base64.StdEncoding.EncodeToString(sealed)) {
				t.Fatal("unexpected key readiness diagnostic")
			}
		case <-ctx.Done():
			t.Fatal("startup did not report its key gate")
		}
	}
	if err := os.Remove(keyPath); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		change func()
		detail string
	}{
		{func() {}, "cannot read the mounted"},
		{func() {
			if err := os.WriteFile(keyPath, []byte("not a valid encoded key"), 0600); err != nil {
				t.Fatal(err)
			}
		}, "canonical base64"},
		{func() { writeFixtureVariableKey(t, keyPath, 2) }, "does not match PostgreSQL"},
	} {
		tt.change()
		backend = New()
		address, stop = serveFixture(t, ctx, backend, fixture, deps, slog.New(slog.NewTextHandler(logs, nil)))
		waitKeyLog(tt.detail)
		waitForStatus(t, ctx, address, 503)
		assertUnchanged()
		if tt.detail != "does not match PostgreSQL" {
			stop()
			for len(logs) > 0 {
				<-logs
			}
		}
	}
	recovered, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal("could not read fixture recovery key")
	}
	replaceConfig(t, keyPath, string(recovered))
	waitForStatus(t, ctx, address, 200)
	assertUnchanged()
	values, err := stateOf(t, backend).variables.readValues(ctx, stageNamespace, []string{"region"})
	if err != nil || values["region"] != value {
		t.Fatal("restored original key did not decrypt the original value")
	}
	stop()
	sqlExec(t, db, "DELETE FROM cloud_variable_key_check")
	for len(logs) > 0 {
		<-logs
	}
	address, stop = serveFixture(t, ctx, New(), fixture, deps, slog.New(slog.NewTextHandler(logs, nil)))
	waitKeyLog("check is missing from initialized data")
	waitForStatus(t, ctx, address, 503)
	assertCount(t, db, "SELECT count(*) FROM cloud_variable_key_check", 0)
	if !bytes.Equal(sealed, savedVariableCiphertext(t, db, stageNamespace, "region")) {
		t.Fatal("missing check recovery changed ciphertext")
	}
	stop()
	t.Run("concurrent first initialization chooses one key", func(t *testing.T) {
		fresh := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "variable_key_race")
		db := openFixture(t, ctx, fresh)
		defer db.Close()
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		keys := []string{filepath.Join(t.TempDir(), "key-one"), filepath.Join(t.TempDir(), "key-two")}
		for i, key := range keys {
			writeFixtureVariableKey(t, key, byte(i+1))
		}
		type result struct {
			path string
			err  error
		}
		start := make(chan struct{})
		results := make(chan result, 2)
		for _, path := range keys {
			go func() {
				<-start
				_, err := initializeVariableKey(ctx, db, path)
				results <- result{path, err}
			}()
		}
		close(start)
		var winner string
		for range keys {
			result := <-results
			if result.err == nil {
				if winner != "" {
					t.Fatal("two distinct keys both verified")
				}
				winner = result.path
			} else if !strings.Contains(result.err.Error(), "does not match PostgreSQL") {
				t.Fatal("losing initializer did not report key mismatch")
			}
		}
		if winner == "" {
			t.Fatal("no initializer verified")
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_variable_key_check", 1)
		if _, err := initializeVariableKey(ctx, db, winner); err != nil {
			t.Fatal("the original winning key no longer verifies")
		}
	})
}
