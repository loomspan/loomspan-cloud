package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func seedConfirmedPublication(t *testing.T, db *sql.DB, namespace, revision, version string) {
	t.Helper()
	sqlExec(t, db, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest, status, pod_uid, instance_id, confirmed_at)
		SELECT namespace, $3, $3, 'publish', staged_by, revision_id, digest, 'succeeded', 'fixture', $4, clock_timestamp()
		FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2`, namespace, revision, version, jvmOne)
	sqlExec(t, db, "UPDATE cloud_applications SET current_publication=$2 WHERE namespace=$1", namespace, version)
}

type publishHTTPResult struct {
	status int
	body   []byte
	err    error
}

func publicationCall(ctx context.Context, method, base, namespace, bearer, id string) publishHTTPResult {
	path := base + createApplicationPath + "/" + namespace
	var body io.Reader
	switch method {
	case http.MethodPost:
		path += "/publish"
		data, err := json.Marshal(map[string]string{"selectedRevisionId": id})
		if err != nil {
			return publishHTTPResult{err: err}
		}
		body = bytes.NewReader(data)
	case http.MethodGet:
		path += "/requests/" + id
	}
	req, err := http.NewRequestWithContext(ctx, method, path, body)
	if err != nil {
		return publishHTTPResult{err: err}
	}
	req.Header.Set("Authorization", bearer)
	req.Header.Set("Content-Type", "application/json")
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		return publishHTTPResult{err: err}
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	return publishHTTPResult{response.StatusCode, data, err}
}

func (result publishHTTPResult) want(t *testing.T, status int, fragments ...string) {
	t.Helper()
	if result.err != nil || result.status != status {
		t.Fatalf("response = %d %s, %v, want %d", result.status, result.body, result.err, status)
	}
	for _, part := range fragments {
		if !bytes.Contains(result.body, []byte(part)) {
			t.Fatalf("response %s does not contain %q", result.body, part)
		}
	}
}

func (result publishHTTPResult) receipt(t *testing.T, code int, status publicationStatus) publicationReceipt {
	t.Helper()
	result.want(t, code)
	var receipt publicationReceipt
	if err := json.Unmarshal(result.body, &receipt); err != nil || receipt.Status != status ||
		receipt.Operation != "publish" || receipt.RequestID == "" || receipt.TargetVersion == "" ||
		(receipt.ConfirmedAt != nil) != (status == publicationSucceeded) {
		t.Fatalf("invalid publication receipt %s: %v", result.body, err)
	}
	return receipt
}

func TestPublicationRequestIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	isolate := postgresIsolate(t, ctx, postgresFixtureSettings(t))
	t.Run("upgrade keeps staged advice and pack", func(t *testing.T) {
		db := openFixture(t, ctx, isolate(t, "publication_upgrade"))
		defer db.Close()
		prior := fstest.MapFS{}
		for _, name := range []string{"00001_backend_baseline.sql", "00002_owner_applications.sql", "00003_staged_revisions.sql"} {
			data, err := migrationFiles.ReadFile("migrations/" + name)
			if err != nil {
				t.Fatal(err)
			}
			prior[name] = &fstest.MapFile{Data: data}
		}
		if err := runMigrations(ctx, db, prior); err != nil {
			t.Fatal(err)
		}
		sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
		sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug, trace_persistence) VALUES ($1,1,'sales','ALWAYS')", stageNamespace)
		packs := packStore{t.TempDir()}
		zipped := stageArchive(t, stageNamespace, "loomspan: {}\n")
		digest := sha256.Sum256(zipped)
		staging := postgresStagingStore{db, packs}
		revision, _, err := staging.accept(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, digest, zipped)
		if err != nil {
			t.Fatal(err)
		}
		if err := staging.saveReport(ctx, revisionKey{stageNamespace, revision.ID}, &CompletedValidation{}); err != nil {
			t.Fatal(err)
		}
		advice := readStagedFeedback(t, db, stageNamespace, revision.ID)
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id=4 AND is_applied", 1)
		store := postgresPublicationStore{db, packs}
		intent, err := store.accept(ctx, stageNamespace, testissuer.OwnerEmail, revision.ID)
		if err != nil || intent.settings.ExecutionTrace.Persistence != "ALWAYS" || intent.digest != digest {
			t.Fatalf("upgraded intent = %+v, %v", intent, err)
		}
		retained, err := store.readPack(intent)
		if err != nil || !bytes.Equal(zipped, retained) || readStagedFeedback(t, db, stageNamespace, revision.ID) != advice {
			t.Fatalf("upgrade changed exact retained ZIP or validation advice: %v", err)
		}
	})

	t.Run("durable requests and scoped REST", func(t *testing.T) {
		backend := New()
		issuer := newRESTIssuer(t)
		fixture, root := isolate(t, "publication_rest"), t.TempDir()
		tls := makeStageTLS(t)
		source := make(publicationPodSource)
		var validates, installs, probes atomic.Int32
		var validateReply atomic.Pointer[string]
		var reject atomic.Bool
		const diagnostic = "  Échec\x00\r\n original\t\n"
		peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, r *http.Request) {
			_, _ = io.Copy(io.Discard, r.Body)
			switch r.URL.Path {
			case "/internal/v1/validate":
				validates.Add(1)
				if reply := validateReply.Load(); reply != nil {
					fmt.Fprint(w, *reply)
				} else {
					fmt.Fprint(w, validEngineReport)
				}
			case "/internal/v1/publish":
				installs.Add(1)
				if reject.Load() {
					w.Header().Set("Content-Type", "text/plain; charset=utf-8")
					w.WriteHeader(http.StatusConflict)
					fmt.Fprint(w, diagnostic)
				} else {
					w.WriteHeader(http.StatusNoContent)
				}
			}
		}, func() string { probes.Add(1); return "[]" }))
		engine := tls.client(t, peer, backend.proxy.expectedVersion)
		replacement := tls.peer(t, publicationObservationPeer(backend, jvmTwo, func(w http.ResponseWriter, r *http.Request) {
			t.Error("no-op called replacement JVM")
		}, func() string { return "[]" }))
		replacementClient := tls.client(t, replacement, backend.proxy.expectedVersion)
		setStageObserver(backend, engine, source.run)
		backend.proxy.observer.newClient = func(pod EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
			if pod.UID == "replacement" {
				return replacementClient, consoleKey(stageKey), nil
			}
			return engine, consoleKey(stageKey), nil
		}
		base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
		db := stateOf(t, backend).DB
		bearer := issuer.bearer(t, testissuer.OwnerEmail)
		namespace := createStageApplication(t, ctx, base, bearer, "sales")
		other := createStageApplication(t, ctx, base, bearer, "other")
		upload := func(namespace string, pack []byte, status string) stageResult {
			return sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), bearer, bytes.NewReader(pack))).revision(t, status)
		}
		post := func(id string) publishHTTPResult {
			return publicationCall(ctx, http.MethodPost, base, namespace, bearer, id)
		}
		get := func(id string) publishHTTPResult {
			return publicationCall(ctx, http.MethodGet, base, namespace, bearer, id)
		}
		post("unknown").want(t, 409, "no_staged_revision")
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 0)
		packA := stageArchive(t, namespace, "loomspan: {}\n")
		a := upload(namespace, packA, "unavailable").RevisionID
		offline := post(a).receipt(t, 503, publicationFailed)
		if offline.Message == nil || !strings.Contains(*offline.Message, "snapshot") {
			t.Fatalf("disconnected engine diagnostic = %+v", offline)
		}
		get(offline.RequestID).want(t, 200, "snapshot")
		source.update(t, publicationPod("original", false))
		waitStagePlacement(t, backend)
		upload(namespace, packA, "completed")
		before := probes.Load()
		firstResponse := post(a)
		first := firstResponse.receipt(t, 200, publicationSucceeded)
		if lookup := get(first.RequestID); !bytes.Equal(lookup.body, firstResponse.body) {
			t.Fatalf("POST and GET returned distinct success: %s / %s", firstResponse.body, lookup.body)
		}
		current, err := backend.CurrentConfirmedPublication(ctx, namespace)
		if err != nil || current.Version != first.TargetVersion || current.RevisionID != a || current.Digest != sha256.Sum256(packA) {
			t.Fatalf("current publication = %+v, %v", current, err)
		}
		eventually(t, "independent 204 observation", func() bool { return probes.Load() > before })
		before = probes.Load()
		post(a).want(t, 200, `"code":"already_published"`, "This revision is already published.")
		if validates.Load() != 2 || installs.Load() != 1 || probes.Load() != before {
			t.Fatal("no-op or GET triggered engine work")
		}
		source.update(t, publicationPod("replacement", false))
		eventually(t, "empty replacement JVM", func() bool {
			target, ok := backend.PlacementTarget()
			return ok && target.Identity.InstanceID == jvmTwo
		})
		post(a).want(t, 200, "already_published")
		source.update(t, publicationPod("original", false))
		eventually(t, "original peer restored", func() bool {
			target, ok := backend.PlacementTarget()
			return ok && target.Identity.InstanceID == jvmOne
		})
		sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
		post(a).want(t, 409, `"reason":"Deleting"`)
		sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", namespace)

		packB := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "b"})
		b := upload(namespace, packB, "completed").RevisionID
		stale := post(a)
		stale.want(t, 409, a, b, "stale_selection")
		if repeated := post(a); !bytes.Equal(stale.body, repeated.body) {
			t.Fatal("stale selection diagnostic changed")
		}
		sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
		calls := validates.Load()
		for _, selected := range []string{a, b, "unknown"} {
			post(selected).want(t, 409, `"reason":"Deleting"`)
		}
		get(first.RequestID).want(t, 200, first.TargetVersion)
		sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", namespace)
		if validates.Load() != calls || installs.Load() != 1 {
			t.Fatal("early return dispatched Java work")
		}
		digestB := sha256.Sum256(packB)
		if err := os.Remove(filepath.Join(root, namespace, packFilename(digestB))); err != nil {
			t.Fatal(err)
		}
		post(b).want(t, 409, "Re-upload")
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 2)
		upload(namespace, packB, "completed")

		invalid := `{"valid":false,"skills":[],"issues":[{"severity":"ERROR","sourceName":"loomspan/execution.yaml","message":"authored issue","fieldPath":"loomspan"}]}`
		validateReply.Store(&invalid)
		bad := post(b)
		bad.want(t, 422, "authored issue", "loomspan/execution.yaml")
		badReceipt := bad.receipt(t, 422, publicationFailed)
		get(badReceipt.RequestID).want(t, 200, "authored issue")
		incomplete := `{"valid":true`
		validateReply.Store(&incomplete)
		post(b).receipt(t, 503, publicationFailed)
		validateReply.Store(nil)
		if installs.Load() != 1 {
			t.Fatal("failed fresh validation allowed Install")
		}
		reject.Store(true)
		rejected := post(b).receipt(t, 409, publicationFailed)
		if rejected.Message == nil || *rejected.Message != diagnostic {
			t.Fatalf("engine rejection message = %+v", rejected)
		}
		if lookup := get(rejected.RequestID).receipt(t, 200, publicationFailed); lookup.Message == nil || *lookup.Message != diagnostic {
			t.Fatalf("GET engine rejection message = %+v", lookup)
		}
		otherID := upload(other, stageArchive(t, other, "loomspan: {}\n"), "completed").RevisionID
		foreign := publicationCall(ctx, http.MethodPost, base, other, bearer, otherID).receipt(t, 409, publicationFailed)
		missing := get("unknown")
		missing.want(t, 404)
		if scoped := get(foreign.RequestID); !bytes.Equal(missing.body, scoped.body) {
			t.Fatal("foreign request lookup differs from unknown ID")
		}
		for _, id := range []string{"%00", "%ff"} {
			invalid := get(id)
			invalid.want(t, 404)
			if !bytes.Equal(missing.body, invalid.body) {
				t.Fatal("unrepresentable request ID lookup differs from unknown ID")
			}
		}
		otherBearer := issuer.bearer(t, "nonmember@example.test")
		publicationCall(ctx, http.MethodGet, base, namespace, otherBearer, rejected.RequestID).want(t, 404, "Application not found.")
		publicationCall(ctx, http.MethodPost, base, namespace, otherBearer, b).want(t, 404, "Application not found.")
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE status IN ('pending','unconfirmed')", 0)
		if currentStage(t, db, namespace) != b {
			t.Fatal("failed Publish changed staging")
		}
		if still, err := backend.CurrentConfirmedPublication(ctx, namespace); err != nil || still != current {
			t.Fatalf("failed Publish changed current: %+v, %v", still, err)
		}
		reject.Store(false)
		missingPack := stageArchive(t, namespace, "loomspan: {}\n",
			stageEntry{"loomspan/skills/echo.yaml", "name: echo\nexecutor: echo\nconfig: {release: {$var: region}, nested: [{$var: region}]}\n"})
		missingRevision := upload(namespace, missingPack, "completed")
		missingValue := post(missingRevision.RevisionID)
		missingValue.want(t, 422, "region", "loomspan/skills/echo.yaml", "config.release", "config.nested[0]")
		missingValue.receipt(t, 422, publicationFailed)
		blankPack := stageArchive(t, namespace, "loomspan: {}\n",
			stageEntry{"loomspan/skills/blank.yaml", "name: echo\nexecutor: echo\nconfig: {release: {$var: ' '}}\n"})
		// Stage rejects this pack before acceptance. Seed retained bytes
		// directly to exercise Publish's independent authored preflight.
		staging := postgresStagingStore{db, packStore{root}}
		blankRevision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(blankPack), blankPack)
		if err != nil {
			t.Fatal(err)
		}
		blankValue := post(blankRevision.ID)
		blankValue.want(t, 422, "loomspan/skills/blank.yaml", "config.release")
		blankValue.receipt(t, 422, publicationFailed)
		if installs.Load() != 3 {
			t.Fatalf("required variable faults called Install, total installs %d", installs.Load())
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE status IN ('pending','unconfirmed')", 0)
		missingMount := postgresPublicationStore{db, packStore{filepath.Join(root, "unmounted")}}
		if _, err := missingMount.accept(ctx, namespace, testissuer.OwnerEmail, blankRevision.ID); !errors.Is(err, errPublicationUnavailable) {
			t.Fatalf("missing pack mount was not reported as storage unavailable: %v", err)
		}
		gate, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer gate.Rollback()
		if _, err := lockOwnedApplication(ctx, gate, namespace, testissuer.OwnerEmail); err != nil {
			t.Fatal(err)
		}
		if _, err := gate.ExecContext(ctx, "UPDATE cloud_applications SET current_staged_revision=$1 WHERE namespace=$2",
			b, namespace); err != nil {
			t.Fatal(err)
		}
		postInFlight := make(chan publishHTTPResult, 1)
		go func() { postInFlight <- post(blankRevision.ID) }()
		eventually(t, "Publish waited on the Stage row lock", func() bool {
			var blocked bool
			return db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM pg_stat_activity
				WHERE datname=current_database() AND wait_event_type='Lock' AND query LIKE '%FOR UPDATE OF a%')`).
				Scan(&blocked) == nil && blocked
		})
		if err := gate.Commit(); err != nil {
			t.Fatal(err)
		}
		(<-postInFlight).want(t, 409, "stale_selection", blankRevision.ID, b)
		if currentStage(t, db, namespace) != b || installs.Load() != 3 {
			t.Fatal("Publish reused the pre-lock staged selection")
		}
	})

	t.Run("terminal transactions preserve first confirmation and latest acceptance", func(t *testing.T) {
		for _, later := range []publicationStatus{"", publicationPending, publicationSucceeded, publicationFailed} {
			t.Run(string(later), func(t *testing.T) {
				db := openFixture(t, ctx, isolate(t, "ordering"))
				defer db.Close()
				if err := migratePostgres(ctx, db); err != nil {
					t.Fatal(err)
				}
				sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
				sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
				packs := packStore{t.TempDir()}
				staging, store := postgresStagingStore{db, packs}, postgresPublicationStore{db, packs}
				accept := func(label string) publicationIntent {
					t.Helper()
					data := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", label})
					rev, _, err := staging.accept(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
					if err != nil {
						t.Fatal(err)
					}
					intent, err := store.accept(ctx, stageNamespace, testissuer.OwnerEmail, rev.ID)
					if err != nil {
						t.Fatal(err)
					}
					return intent
				}
				identity := EngineIdentity{"original", jvmOne}
				observed := time.Now().UTC().Truncate(time.Microsecond)
				record := func(intent publicationIntent, status publicationStatus, at time.Time) publicationReceipt {
					t.Helper()
					result, err := store.record(ctx, intent, publicationOutcome{
						status: status, identity: identity, confirmedAt: at, failureCode: 409, message: "rejected B",
					})
					if err != nil {
						t.Fatal(err)
					}
					return result
				}
				p := accept("P")
				record(p, publicationSucceeded, observed)
				a := accept("A")
				record(a, publicationUnconfirmed, time.Time{})
				wantedPointer := a.receipt.TargetVersion
				if later != "" {
					b := accept("B")
					wantedPointer = p.receipt.TargetVersion
					if later != publicationPending {
						record(b, later, observed)
					}
					if later == publicationSucceeded {
						wantedPointer = b.receipt.TargetVersion
					}
				}
				saved := record(a, publicationSucceeded, observed)
				record(a, publicationUnconfirmed, time.Time{})
				retry := record(a, publicationSucceeded, observed.Add(time.Second))
				if saved.ConfirmedAt == nil || !saved.ConfirmedAt.Equal(observed) ||
					retry.Status != publicationSucceeded || !retry.ConfirmedAt.Equal(observed) {
					t.Fatalf("first confirmation was lost: %+v / %+v", saved, retry)
				}
				c, err := currentConfirmedPublication(ctx, db, stageNamespace)
				if err != nil || c.Version != wantedPointer {
					t.Fatalf("current = %+v, %v, want %q", c, err, wantedPointer)
				}
				if _, err := store.readReceipt(ctx, "u1-other", a.receipt.RequestID); !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("cross-namespace receipt lookup = %v", err)
				}
			})
		}
	})
}

func TestPublishPlacement(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publication_placement")
	backend, tls := New(), makeStageTLS(t)
	issuer, root := newRESTIssuer(t), t.TempDir()
	source := make(publicationPodSource)
	var validates, installs atomic.Int32
	var currentVersion atomic.Pointer[string]
	validateEntered, validateRelease := make(chan struct{}), make(chan struct{})
	var holdValidate atomic.Bool
	installEntered := make(chan string, 2)
	dropInstall := make(chan struct{})
	matchingSnapshot := make(chan time.Time, 1)
	peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/validate":
			validates.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			if holdValidate.Load() {
				close(validateEntered)
				if !waitSignal(r.Context(), validateRelease) {
					return
				}
			}
			fmt.Fprint(w, validEngineReport)
		case "/internal/v1/publish":
			installs.Add(1)
			if err := r.ParseMultipartForm(2 << 20); err != nil {
				t.Error(err)
				return
			}
			var meta struct{ PublicationVersion string }
			if err := json.Unmarshal([]byte(r.FormValue("metadata")), &meta); err != nil {
				t.Error(err)
				return
			}
			installEntered <- meta.PublicationVersion
			if waitSignal(r.Context(), dropInstall) {
				conn, _, err := w.(http.Hijacker).Hijack()
				if err != nil {
					t.Error(err)
					return
				}
				conn.Close()
			}
		}
	}, func() string {
		version := currentVersion.Load()
		if version == nil {
			return "[]"
		}
		select {
		case matchingSnapshot <- time.Now():
		default:
		}
		return fmt.Sprintf(`[{"namespace":%q,"generationId":"installed","publicationVersion":%q,"tracePersistencePolicy":"ONERROR"}]`, stageNamespace, *version)
	}))
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	setStageObserver(backend, engine, source.run)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	db := stateOf(t, backend).DB
	pack := stageArchive(t, namespace, "loomspan: {}\n")
	staged, _, err := (postgresStagingStore{db, packStore{root}}).accept(ctx, Application{Namespace: namespace},
		testissuer.OwnerEmail, sha256.Sum256(pack), pack)
	if err != nil {
		t.Fatal(err)
	}
	publish := func() publishHTTPResult {
		return publicationCall(ctx, http.MethodPost, base, namespace, bearer, staged.ID)
	}
	assertFailed := func(result publishHTTPResult, messages ...string) {
		t.Helper()
		result.want(t, 503, messages...)
		receipt := result.receipt(t, 503, publicationFailed)
		get := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID)
		get.want(t, 200, messages...)
	}
	waitShutdown := func(shutdown bool, podCount int) {
		t.Helper()
		eventually(t, "publish placement observations", func() bool {
			_, admitted, terminating := backend.publicationTarget()
			return !admitted && terminating == shutdown && len(backend.EngineObservations().Pods) == podCount
		})
	}
	assertFailed(publish(), "No current authenticated snapshot")
	source.update(t, publicationPod("original", true))
	waitShutdown(true, 1)
	assertFailed(publish(), "shutting down", "No Install request was sent.")
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	assertFailed(publish(), "shutting down", "No Install request was sent.")
	if validates.Load() != 0 || installs.Load() != 0 {
		t.Fatal("placement denial dispatched Java work")
	}
	source.update(t, publicationPod("original", false))
	waitStagePlacement(t, backend)
	holdValidate.Store(true)
	inFlight := make(chan publishHTTPResult, 1)
	go func() { inFlight <- publish() }()
	awaitSignal(t, validateEntered)
	source.update(t, publicationPod("original", true))
	waitShutdown(true, 1)
	close(validateRelease)
	assertFailed(<-inFlight, "shutting down", "No Install request was sent.")
	if validates.Load() != 1 || installs.Load() != 0 {
		t.Fatal("Install reused eligibility from before Validate")
	}
	holdValidate.Store(false)
	source.update(t, publicationPod("original", false))
	waitStagePlacement(t, backend)
	go func() { inFlight <- publish() }()
	var version string
	select {
	case version = <-installEntered:
	case <-ctx.Done():
		t.Fatal("original Install was not dispatched")
	}
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	close(dropInstall)
	var requestID string
	eventually(t, "durable unconfirmed Install before a matching snapshot", func() bool {
		return db.QueryRowContext(ctx, "SELECT request_id FROM cloud_publication_requests WHERE target_version=$1 AND status='unconfirmed'",
			version).Scan(&requestID) == nil
	})
	publicationCall(ctx, http.MethodGet, base, namespace, bearer, requestID).receipt(t, 200, publicationUnconfirmed)
	second := make(chan publishHTTPResult, 1)
	go func() { second <- publish() }()
	var pendingID string
	eventually(t, "durable pending successor behind the unconfirmed Install", func() bool {
		return db.QueryRowContext(ctx, "SELECT request_id FROM cloud_publication_requests WHERE status='pending'").
			Scan(&pendingID) == nil
	})
	publicationCall(ctx, http.MethodGet, base, namespace, bearer, pendingID).receipt(t, 200, publicationPending)
	gate, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if err := lockPublicationApplication(ctx, gate, namespace); err != nil {
		t.Fatal(err)
	}
	currentVersion.Store(&version)
	var observed time.Time
	select {
	case observed = <-matchingSnapshot:
	case <-ctx.Done():
		t.Fatal("original refresh did not observe the version during Pod overlap")
	}
	select {
	case early := <-inFlight:
		t.Fatalf("Publish returned before success committed: %d %s", early.status, early.body)
	case <-time.After(reportSQLTimeout + 200*time.Millisecond):
	}
	released := time.Now()
	if err := gate.Commit(); err != nil {
		t.Fatal(err)
	}
	confirmed := (<-inFlight).receipt(t, 200, publicationSucceeded)
	if confirmed.RequestID != requestID || confirmed.TargetVersion != version || installs.Load() != 1 || validates.Load() != 2 ||
		confirmed.ConfirmedAt.Before(observed.Truncate(time.Microsecond)) || confirmed.ConfirmedAt.After(released) {
		t.Fatalf("overlap confirmation = %+v, Install calls %d, Validate calls %d", confirmed, installs.Load(), validates.Load())
	}
	queued := (<-second).receipt(t, 503, publicationFailed)
	if queued.RequestID != pendingID || installs.Load() != 1 || validates.Load() != 2 {
		t.Fatalf("queued request did not preserve its ID and recheck placement: %+v", queued)
	}
}

type publicationPodSource chan map[string]EnginePod

func (source publicationPodSource) run(ctx context.Context, _ *slog.Logger, update podUpdate) {
	update(nil, true)
	for {
		select {
		case <-ctx.Done():
			return
		case pods := <-source:
			update(pods, true)
		}
	}
}

func (source publicationPodSource) update(t *testing.T, pods ...EnginePod) {
	t.Helper()
	update := make(map[string]EnginePod, len(pods))
	for _, pod := range pods {
		update[pod.UID] = pod
	}
	select {
	case source <- update:
	case <-time.After(5 * time.Second):
		t.Fatal("publication observer did not accept pod update")
	}
}

func publicationPod(uid string, terminating bool) EnginePod {
	return EnginePod{UID: uid, Name: engineName, Namespace: engineNamespace, IP: "127.0.0.1", Terminating: terminating}
}

func publicationObservationPeer(backend *Backend, jvm string, internal http.HandlerFunc, namespaces func() string) http.HandlerFunc {
	console := stageObservationPeer(backend, jvm, nil, internal)
	return func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/validate", "/internal/v1/publish":
			internal(w, r)
		case "/_loomspan/observability/v1/instance":
			if r.Header.Get(applicationclient.APIKeyHeader) != stageKey {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Header().Set(applicationclient.InstanceIDHeader, jvm)
			writeInstance(w, backend.proxy.expectedVersion, jvm, namespaces())
		default:
			console(w, r)
		}
	}
}
