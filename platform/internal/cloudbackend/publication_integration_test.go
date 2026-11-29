package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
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

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func seedConfirmedPublication(t *testing.T, db *sql.DB, namespace, revision, version string) string {
	t.Helper()
	requestID := version + "-request"
	sqlExec(t, db, `INSERT INTO cloud_publication_requests
		(namespace, request_id, target_version, operation, actor, revision_id, digest, status, pod_uid, instance_id, confirmed_at)
		SELECT namespace, $3, $4, 'publish', staged_by, revision_id, digest, 'succeeded', 'fixture', $5, clock_timestamp()
		FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2`, namespace, revision, requestID, version, jvmOne)
	sqlExec(t, db, "UPDATE cloud_applications SET current_publication_request_id=$2 WHERE namespace=$1", namespace, requestID)
	return requestID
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
	return result.operationReceipt(t, code, status, publicationOperationPublish)
}

func (result publishHTTPResult) operationReceipt(t *testing.T, code int, status publicationStatus, operation string) publicationReceipt {
	t.Helper()
	result.want(t, code)
	var receipt publicationReceipt
	if err := json.Unmarshal(result.body, &receipt); err != nil || receipt.Status != status ||
		receipt.Operation != operation || receipt.RequestID == "" || receipt.TargetVersion == "" ||
		(receipt.ConfirmedAt != nil) != (status == publicationSucceeded) {
		t.Fatalf("invalid publication receipt %s: %v", result.body, err)
	}
	return receipt
}

func TestPublicationRequestIntegration(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
	defer cancel()
	isolate := postgresIsolate(t, ctx, postgresFixtureSettings(t))
	t.Run("restart_receipts_share_origin", func(t *testing.T) {
		backend, issuer, root := New(), newRESTIssuer(t), t.TempDir()
		base, stop := stageSQLBackend(t, ctx, backend, isolate(t, "restart_origin"), root, issuer)
		defer stop()
		bearer := issuer.bearer(t, testissuer.OwnerEmail)
		namespace := createStageApplication(t, ctx, base, bearer, "sales")
		db := stateOf(t, backend).DB
		packs := packStore{root}
		store := postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
		_, err := store.acceptRestart(ctx, namespace, testissuer.OwnerEmail)
		var selection publicationSelection
		if !errors.As(err, &selection) || selection.Code != "not_yet_published" {
			t.Fatalf("Restart before first publication = %v", err)
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 0)
		data := stageArchive(t, stageNamespace, "loomspan: {}\n")
		staging := postgresStagingStore{db: db, packs: packs}
		digest := sha256.Sum256(data)
		revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, digest, data)
		if err != nil {
			t.Fatal(err)
		}
		const version = "original-version"
		origin := seedConfirmedPublication(t, db, namespace, revision.ID, version)
		const author = "original-publisher@example.test"
		sqlExec(t, db, "UPDATE cloud_publication_requests SET actor=$3 WHERE namespace=$1 AND request_id=$2", namespace, origin, author)
		var originalActor string
		var firstConfirmation time.Time
		if err := db.QueryRowContext(ctx, "SELECT actor, confirmed_at FROM cloud_publication_requests WHERE namespace=$1 AND request_id=$2",
			namespace, origin).Scan(&originalActor, &firstConfirmation); err != nil {
			t.Fatal(err)
		}
		_, err = db.ExecContext(ctx, `INSERT INTO cloud_publication_requests
			(namespace, request_id, target_version, operation, actor, revision_id, digest)
			SELECT namespace, 'duplicate-publish', target_version, 'publish', actor, revision_id, digest
			FROM cloud_publication_requests WHERE namespace=$1 AND operation='publish'`, namespace)
		var constraint *pgconn.PgError
		if !errors.As(err, &constraint) || constraint.Code != "23505" || constraint.ConstraintName != "cloud_publication_requests_publish_version" {
			t.Fatalf("duplicate Publish version = %v", err)
		}
		get := func(id string) publicationReceipt {
			t.Helper()
			result := publicationCall(ctx, http.MethodGet, base, namespace, bearer, id)
			result.want(t, http.StatusOK)
			var receipt publicationReceipt
			if err := json.Unmarshal(result.body, &receipt); err != nil {
				t.Fatal(err)
			}
			return receipt
		}
		first := get(origin)
		if first.Operation != publicationOperationPublish || first.TargetVersion != version || first.ConfirmedAt == nil ||
			!first.ConfirmedAt.Equal(firstConfirmation) || originalActor != author {
			t.Fatalf("origin = %+v, actor %q", first, originalActor)
		}
		generation := "prior-generation"
		lastID := origin
		for index, evidence := range []publicationDispatch{
			{identity: originalPublicationEngine, preRestartGeneration: &generation},
			{identity: originalPublicationEngine, preRestartAbsent: true},
		} {
			restart, err := store.acceptRestart(ctx, namespace, testissuer.OwnerEmail)
			if err != nil || restart.receipt.RequestID == lastID || restart.receipt.RequestID == origin ||
				restart.receipt.TargetVersion != version || restart.key.id != revision.ID || restart.digest != digest {
				t.Fatalf("Restart %d intent = %+v, %v", index, restart, err)
			}
			if err := store.recordDispatch(ctx, restart, publicationDispatch{identity: evidence.identity}); err == nil {
				t.Fatal("Restart marker accepted neither generation nor observed absence")
			}
			if err := store.recordDispatch(ctx, restart, evidence); err != nil {
				t.Fatal(err)
			}
			if err := store.recordDispatch(ctx, restart, publicationDispatch{identity: EngineIdentity{"replacement", jvmTwo}, preRestartAbsent: true}); err == nil {
				t.Fatal("accepted Restart marker was overwritten")
			}
			var pod, jvm string
			var prior *string
			var absent bool
			if err := db.QueryRowContext(ctx, `SELECT pod_uid, instance_id, pre_restart_generation_id, pre_restart_namespace_absent
			    FROM cloud_publication_requests WHERE namespace=$1 AND request_id=$2`, namespace, restart.receipt.RequestID).
				Scan(&pod, &jvm, &prior, &absent); err != nil || pod != evidence.identity.PodUID ||
				jvm != evidence.identity.InstanceID || absent != evidence.preRestartAbsent ||
				(prior == nil) != (evidence.preRestartGeneration == nil) || (prior != nil && *prior != generation) {
				t.Fatalf("Restart %d evidence = %v/%v, %v", index, prior, absent, err)
			}
			at := firstConfirmation.Add(time.Duration(index+1) * time.Second)
			if _, err := store.record(ctx, restart, publicationOutcome{status: publicationSucceeded, confirmedAt: at}); err != nil {
				t.Fatal(err)
			}
			got := get(restart.receipt.RequestID)
			if got.Operation != publicationOperationRestart || got.Status != publicationSucceeded || got.ConfirmedAt == nil ||
				!got.ConfirmedAt.Equal(at) || got.TargetVersion != version || got.RequestID != restart.receipt.RequestID {
				t.Fatalf("Restart %d receipt = %+v", index, got)
			}
			lastID = got.RequestID
		}
		if current, err := (postgresApplicationStore{db}).findOwned(ctx, testissuer.OwnerEmail, namespace); err != nil ||
			current.CurrentPublicationRequestID == nil || *current.CurrentPublicationRequestID != origin {
			t.Fatalf("current application = %+v, %v", current, err)
		}
		if got := get(origin); got.ConfirmedAt == nil || !got.ConfirmedAt.Equal(firstConfirmation) {
			t.Fatalf("Restart rewrote origin confirmation: %+v", got)
		}
		if err := db.QueryRowContext(ctx, "SELECT actor FROM cloud_publication_requests WHERE namespace=$1 AND request_id=$2",
			namespace, origin).Scan(&originalActor); err != nil || originalActor != author {
			t.Fatalf("Restart rewrote origin actor: %q, %v", originalActor, err)
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE operation='publish'", 1)
		if latest, err := store.latestReceipt(ctx, namespace); err != nil || latest.RequestID != lastID {
			t.Fatalf("latest receipt = %+v, %v", latest, err)
		}
		if last, err := store.lastConfirmation(ctx, namespace); err != nil || last.Operation != publicationOperationRestart ||
			!last.ConfirmedAt.Equal(firstConfirmation.Add(2*time.Second)) {
			t.Fatalf("last confirmation = %+v, %v", last, err)
		}
	})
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
		const revision, version, requestID = "phase-one-revision", "phase-one-version", "phase-one-request"
		if err := packs.ensure(stageNamespace, digest, zipped); err != nil {
			t.Fatal(err)
		}
		sqlExec(t, db, `INSERT INTO cloud_staged_revisions (namespace, revision_id, digest, format_version, staged_by)
		    VALUES ($1,$2,$3,$4,$5)`, stageNamespace, revision, hex.EncodeToString(digest[:]), publicationpack.FormatVersion, testissuer.OwnerEmail)
		sqlExec(t, db, "UPDATE cloud_applications SET current_staged_revision=$2 WHERE namespace=$1", stageNamespace, revision)
		staging := postgresStagingStore{db: db, packs: packs}
		if _, err := staging.saveReport(ctx, revisionKey{stageNamespace, revision}, &CompletedValidation{}); err != nil {
			t.Fatal(err)
		}
		advice := readStagedFeedback(t, db, stageNamespace, revision)
		const fourth = "00004_publication_requests.sql"
		data, err := migrationFiles.ReadFile("migrations/" + fourth)
		if err != nil {
			t.Fatal(err)
		}
		prior[fourth] = &fstest.MapFile{Data: data}
		if err := runMigrations(ctx, db, prior); err != nil {
			t.Fatal(err)
		}
		firstConfirmation := time.Now().UTC().Truncate(time.Microsecond)
		sqlExec(t, db, `INSERT INTO cloud_publication_requests
		    (namespace, request_id, target_version, operation, actor, revision_id, digest, status, pod_uid, instance_id, confirmed_at)
		    VALUES ($1,$2,$3,'publish',$4,$5,$6,'succeeded','phase-one-pod',$7,$8)`,
			stageNamespace, requestID, version, testissuer.OwnerEmail, revision, hex.EncodeToString(digest[:]), jvmOne, firstConfirmation)
		sqlExec(t, db, "UPDATE cloud_applications SET current_publication=$2 WHERE namespace=$1", stageNamespace, version)
		sqlExec(t, db, `INSERT INTO cloud_publication_requests
		    (namespace, request_id, target_version, operation, actor, revision_id, digest, pod_uid, instance_id)
		    VALUES ($1,'ambiguous-legacy','legacy-v1','publish',$2,$3,$4,NULL,NULL),
		           ($1,'recorded-legacy','legacy-v2','publish',$2,$3,$4,'phase-one-pod',$5)`,
			stageNamespace, testissuer.OwnerEmail, revision, hex.EncodeToString(digest[:]), jvmOne)
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		assertCount(t, db, "SELECT count(*) FROM goose_db_version WHERE version_id IN (4,5) AND is_applied", 2)
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE request_id='ambiguous-legacy'", 0)
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE request_id='recorded-legacy' AND pod_uid='phase-one-pod'", 1)
		assertCount(t, db, "SELECT count(*) FROM cloud_applications WHERE current_publication_request_id='phase-one-request'", 1)
		store := postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
		current, err := currentConfirmedPublication(ctx, db, stageNamespace)
		if err != nil || current.Version != version || current.Digest != digest || current.RevisionID != revision {
			t.Fatalf("upgraded current = %+v, %v", current, err)
		}
		receipt, err := store.readReceipt(ctx, stageNamespace, requestID)
		if err != nil || receipt.Status != publicationSucceeded || receipt.ConfirmedAt == nil || !receipt.ConfirmedAt.Equal(firstConfirmation) {
			t.Fatalf("upgraded origin = %+v, %v", receipt, err)
		}
		intent, err := store.acceptRestart(ctx, stageNamespace, testissuer.OwnerEmail)
		if err != nil || intent.settings.ExecutionTrace.Persistence != "ALWAYS" || intent.digest != digest || intent.receipt.TargetVersion != version {
			t.Fatalf("upgraded intent = %+v, %v", intent, err)
		}
		retained, err := store.readPack(intent)
		if err != nil || !bytes.Equal(zipped, retained) || readStagedFeedback(t, db, stageNamespace, revision) != advice {
			t.Fatalf("upgrade changed exact retained ZIP or validation advice: %v", err)
		}
	})

	t.Run("receipt protects ZIP across retention", func(t *testing.T) {
		db := openFixture(t, ctx, isolate(t, "retention_order"))
		defer db.Close()
		if err := migratePostgres(ctx, db); err != nil {
			t.Fatal(err)
		}
		sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
		sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
		packs := packStore{t.TempDir()}
		staging, store := postgresStagingStore{db: db, packs: packs}, postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
		stage := func(label string) stagedRevision {
			t.Helper()
			data := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", label})
			revision, _, err := staging.accept(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
			if err != nil {
				t.Fatal(err)
			}
			return revision
		}
		remove := func(revision stagedRevision) bool {
			t.Helper()
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()
			if err := lockPublicationApplication(ctx, tx, stageNamespace); err != nil {
				t.Fatal(err)
			}
			// Simulate a candidate ZIP removal after the retention policy
			// has selected a digest. The same lock protects the final check.
			protected, err := packDigestProtected(ctx, tx, stageNamespace, revision.Digest)
			if err != nil {
				t.Fatal(err)
			}
			if !protected {
				if err := os.Remove(filepath.Join(packs.root, stageNamespace, packFilename(revision.Digest))); err != nil {
					t.Fatal(err)
				}
			}
			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
			return !protected
		}
		first := stage("accepted before removal")
		accepted, err := store.accept(ctx, stageNamespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: first.ID})
		if err != nil {
			t.Fatal(err)
		}
		second := stage("removed before acceptance")
		if remove(first) {
			t.Fatal("retention removed a ZIP protected by a pending receipt")
		}
		if data, err := store.readPack(accepted); err != nil || sha256.Sum256(data) != first.Digest {
			t.Fatalf("protected ZIP failed verification: %v", err)
		}
		if remove(second) {
			t.Fatal("retention removed the current staged ZIP")
		}
		shared := stage("accepted before removal")
		if shared.ID == first.ID || shared.Digest != first.Digest {
			t.Fatal("the historical upload did not acquire a separate revision of the shared ZIP")
		}
		if !remove(second) {
			t.Fatal("fixture did not remove the unprotected candidate")
		}
		_, err = store.accept(ctx, stageNamespace, testissuer.OwnerEmail, publishSelection{
			selectedRevisionID: second.ID, currentStagedRevisionID: shared.ID,
		})
		var selection publicationSelection
		if !errors.As(err, &selection) || !strings.Contains(selection.Message, "Re-upload") {
			t.Fatalf("selected removed pack = %v", err)
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 1)
		successor, err := store.accept(ctx, stageNamespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: shared.ID})
		if err != nil {
			t.Fatal(err)
		}
		newer := stage("unrelated current staging")
		if _, err := store.record(ctx, accepted, publicationOutcome{status: publicationFailed, failureCode: 503, message: "fixture failure"}); err != nil {
			t.Fatal(err)
		}
		if remove(first) {
			t.Fatal("failing the first receipt released the ZIP shared by another revision's receipt")
		}
		identity := EngineIdentity{PodUID: "fixture", InstanceID: jvmOne}
		if err := store.recordDispatch(ctx, successor, publicationDispatch{identity: identity}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.record(ctx, successor, publicationOutcome{status: publicationUnconfirmed}); err != nil {
			t.Fatal(err)
		}
		if remove(first) {
			t.Fatal("retention removed an unconfirmed request's ZIP")
		}
		if _, err := store.record(ctx, successor, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}
		if remove(shared) {
			t.Fatal("retention removed the current published ZIP")
		}
		seedConfirmedPublication(t, db, stageNamespace, newer.ID, "latest")
		if !remove(shared) {
			t.Fatal("a historical success or terminal failure held an otherwise unprotected ZIP")
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 3)
	})

	t.Run("durable requests and scoped REST", func(t *testing.T) {
		backend := New()
		issuer := newRESTIssuer(t)
		fixture, root := isolate(t, "publication_rest"), t.TempDir()
		tls := makeStageTLS(t)
		source := make(publicationPodSource)
		var validates, installs, probes atomic.Int32
		var validateReply atomic.Pointer[string]
		var activeSnapshot atomic.Pointer[string]
		namespaces := func() string {
			if snapshot := activeSnapshot.Load(); snapshot != nil {
				return *snapshot
			}
			return "[]"
		}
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
		}, func() string { probes.Add(1); return namespaces() }))
		engine := tls.client(t, peer, backend.proxy.expectedVersion)
		replacement := tls.peer(t, publicationObservationPeer(backend, jvmTwo, func(w http.ResponseWriter, r *http.Request) {
			t.Error("no-op called replacement JVM")
		}, namespaces))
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
		serving := fmt.Sprintf(`[{"namespace":%q,"publicationVersion":%q,"generationId":"generation-one","tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`, namespace, first.TargetVersion)
		activeSnapshot.Store(&serving)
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
		eventually(t, "matching replacement JVM", func() bool {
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
			t.Fatal("failed fresh validation allowed Publish")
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
		staging := postgresStagingStore{db: db, packs: packStore{root}}
		blankRevision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(blankPack), blankPack)
		if err != nil {
			t.Fatal(err)
		}
		blankValue := post(blankRevision.ID)
		blankValue.want(t, 422, "loomspan/skills/blank.yaml", "config.release")
		blankValue.receipt(t, 422, publicationFailed)
		if installs.Load() != 3 {
			t.Fatalf("required variable faults called Publish, total installs %d", installs.Load())
		}
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests WHERE status IN ('pending','unconfirmed')", 0)
		missingMount := postgresPublicationStore{db: db, packs: packStore{filepath.Join(root, "unmounted")}, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
		if _, err := missingMount.accept(ctx, namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: blankRevision.ID}); !errors.Is(err, errPublicationUnavailable) {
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
		corrupt := upload(namespace, stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "digest check"}), "completed")
		var digest storedDigest
		if err := db.QueryRowContext(ctx, "SELECT digest FROM cloud_staged_revisions WHERE namespace=$1 AND revision_id=$2",
			namespace, corrupt.RevisionID).Scan(&digest); err != nil {
			t.Fatal(err)
		}
		filename := filepath.Join(root, namespace, packFilename([sha256.Size]byte(digest)))
		validatesBefore := validates.Load()
		if err := os.WriteFile(filename, []byte("corrupted bytes"), 0600); err != nil {
			t.Fatal(err)
		}
		corruptReceipt := post(corrupt.RevisionID).receipt(t, 503, publicationFailed)
		get(corruptReceipt.RequestID).want(t, 200, "Could not read or verify the accepted ZIP.")
		if err := os.Remove(filename); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filename, 0700); err != nil {
			t.Fatal(err)
		}
		var receipts int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM cloud_publication_requests").Scan(&receipts); err != nil {
			t.Fatal(err)
		}
		post(corrupt.RevisionID).want(t, 503, "Could not accept the Publish request.")
		assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", receipts)
		if validates.Load() != validatesBefore || installs.Load() != 3 {
			t.Fatal("an unverifiable ZIP reached the engine")
		}
	})

	t.Run("terminal transactions preserve first confirmation and latest acceptance", func(t *testing.T) {
		for _, later := range []struct {
			name    string
			status  publicationStatus
			restart bool
		}{
			{name: "no successor"},
			{name: "pending Publish", status: publicationPending},
			{name: "pending Restart", status: publicationPending, restart: true},
			{name: "succeeded Publish", status: publicationSucceeded},
			{name: "failed Publish", status: publicationFailed},
		} {
			t.Run(later.name, func(t *testing.T) {
				fixture := isolate(t, "ordering")
				db := openFixture(t, ctx, fixture)
				defer db.Close()
				if err := migratePostgres(ctx, db); err != nil {
					t.Fatal(err)
				}
				sqlExec(t, db, "INSERT INTO cloud_owners (email) VALUES ($1)", testissuer.OwnerEmail)
				sqlExec(t, db, "INSERT INTO cloud_applications (namespace, owner_id, slug) VALUES ($1,1,'sales')", stageNamespace)
				packs := packStore{t.TempDir()}
				staging, store := postgresStagingStore{db: db, packs: packs}, postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
				accept := func(label string) publicationIntent {
					t.Helper()
					data := stageArchive(t, stageNamespace, "loomspan: {}\n", stageEntry{"asset", label})
					rev, _, err := staging.accept(ctx, Application{Namespace: stageNamespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
					if err != nil {
						t.Fatal(err)
					}
					intent, err := store.accept(ctx, stageNamespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: rev.ID})
					if err != nil {
						t.Fatal(err)
					}
					return intent
				}
				identity := EngineIdentity{"original", jvmOne}
				observed := time.Now().UTC().Truncate(time.Microsecond)
				mark := func(intent publicationIntent) {
					t.Helper()
					if err := store.recordDispatch(ctx, intent, publicationDispatch{identity: identity}); err != nil {
						t.Fatal(err)
					}
				}
				record := func(intent publicationIntent, status publicationStatus, at time.Time) publicationReceipt {
					t.Helper()
					result, err := store.record(ctx, intent, publicationOutcome{
						status: status, confirmedAt: at, failureCode: 409, message: "rejected B",
					})
					if err != nil {
						t.Fatal(err)
					}
					return result
				}
				p := accept("P")
				mark(p)
				record(p, publicationSucceeded, observed)
				a := accept("A")
				mark(a)
				record(a, publicationUnconfirmed, time.Time{})
				wantedPointer := a.receipt.TargetVersion
				var b publicationIntent
				if later.status != "" {
					if later.restart {
						var err error
						b, err = store.acceptRestart(ctx, stageNamespace, testissuer.OwnerEmail)
						if err != nil {
							t.Fatal(err)
						}
					} else {
						b = accept("B")
					}
					wantedPointer = p.receipt.TargetVersion
					if later.status != publicationPending {
						mark(b)
						record(b, later.status, observed.Add(time.Second))
					}
					if later.status == publicationSucceeded {
						wantedPointer = b.receipt.TargetVersion
					}
				}
				late := observed.Add(2 * time.Second)
				saved := record(a, publicationSucceeded, late)
				record(a, publicationUnconfirmed, time.Time{})
				retry := record(a, publicationSucceeded, late.Add(time.Second))
				if saved.ConfirmedAt == nil || !saved.ConfirmedAt.Equal(late) ||
					retry.Status != publicationSucceeded || !retry.ConfirmedAt.Equal(late) {
					t.Fatalf("first confirmation was lost: %+v / %+v", saved, retry)
				}
				if err := db.Close(); err != nil {
					t.Fatal(err)
				}
				reopened := openFixture(t, ctx, fixture)
				defer reopened.Close()
				store.db = reopened
				c, err := currentConfirmedPublication(ctx, reopened, stageNamespace)
				if err != nil || c.Version != wantedPointer {
					t.Fatalf("current = %+v, %v, want %q", c, err, wantedPointer)
				}
				if _, err := store.readReceipt(ctx, "u1-other", a.receipt.RequestID); !errors.Is(err, sql.ErrNoRows) {
					t.Fatalf("cross-namespace receipt lookup = %v", err)
				}
				if got, err := store.readReceipt(ctx, stageNamespace, a.receipt.RequestID); err != nil ||
					got.Status != publicationSucceeded || got.ConfirmedAt == nil || !got.ConfirmedAt.Equal(late) {
					t.Fatalf("reopened receipt for A = %+v, %v", got, err)
				}
				if last, err := store.lastConfirmation(ctx, stageNamespace); err != nil ||
					last.Operation != publicationOperationPublish || !last.ConfirmedAt.Equal(late) {
					t.Fatalf("reopened last confirmation = %+v, %v", last, err)
				}
				if later.status != "" {
					if latest, err := store.latestReceipt(ctx, stageNamespace); err != nil ||
						latest.RequestID != b.receipt.RequestID || latest.Status != later.status {
						t.Fatalf("reopened latest receipt = %+v, %v", latest, err)
					}
				}
			})
		}
	})
}

func TestPublishPlacement(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 35*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publication_placement")
	witness := openFixture(t, ctx, fixture)
	defer witness.Close()
	backend, tls := New(), makeStageTLS(t)
	issuer, root := newRESTIssuer(t), t.TempDir()
	source := make(publicationPodSource)
	var validates, installs atomic.Int32
	var currentVersion atomic.Pointer[string]
	type validationGate struct{ entered, release chan struct{} }
	var holdValidate atomic.Pointer[validationGate]
	publishEntered := make(chan string, 2)
	dropPublish := make(chan struct{})
	matchingSnapshot := make(chan time.Time, 1)
	peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/validate":
			validates.Add(1)
			_, _ = io.Copy(io.Discard, r.Body)
			if gate := holdValidate.Load(); gate != nil {
				close(gate.entered)
				if !waitSignal(r.Context(), gate.release) {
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
			var pod, jvm string
			err := witness.QueryRowContext(r.Context(), `SELECT pod_uid, instance_id FROM cloud_publication_requests
				WHERE namespace=$1 AND target_version=$2 AND status='pending'`, stageNamespace, meta.PublicationVersion).Scan(&pod, &jvm)
			if err != nil || pod != "original" || jvm != jvmOne {
				t.Errorf("wire Publish arrived without committed original dispatch evidence: %q/%q, %v", pod, jvm, err)
			}
			publishEntered <- meta.PublicationVersion
			if waitSignal(r.Context(), dropPublish) {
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
		if *version != "serving-version" {
			select {
			case matchingSnapshot <- time.Now():
			default:
			}
		}
		return fmt.Sprintf(`[{"namespace":%q,"generationId":"installed","publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`, stageNamespace, *version)
	}))
	engine := tls.client(t, peer, backend.proxy.expectedVersion)
	setStageObserver(backend, engine, source.run)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	db := stateOf(t, backend).DB
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	acceptedStage := func(label string) stagedRevision {
		t.Helper()
		pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		staged, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
		if err != nil {
			t.Fatal(err)
		}
		return staged
	}
	prior := acceptedStage("serving")
	seedConfirmedPublication(t, db, namespace, prior.ID, "serving-version")
	servingVersion := "serving-version"
	currentVersion.Store(&servingVersion)
	staged := acceptedStage("reviewed")
	currentStageID := acceptedStage("newer stage").ID
	publish := func() publishHTTPResult {
		fixture := reviewedPackFixture{ctx: ctx, base: base, namespace: namespace, owner: bearer}
		return reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.publish(staged.ID, currentStageID)))
	}
	assertFailed := func(result publishHTTPResult, messages ...string) publicationReceipt {
		t.Helper()
		result.want(t, 503, messages...)
		receipt := result.receipt(t, 503, publicationFailed)
		get := publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID)
		get.want(t, 200, messages...)
		return receipt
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
	assertFailed(publish(), "shutting down", "No Publish request was sent.")
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	assertFailed(publish(), "shutting down", "No Publish request was sent.")
	if validates.Load() != 0 || installs.Load() != 0 {
		t.Fatal("placement denial dispatched Java work")
	}
	source.update(t, publicationPod("original", false))
	waitStagePlacement(t, backend)
	sqlExec(t, db, "ALTER TABLE cloud_publication_requests ADD CONSTRAINT fixture_deny_dispatch CHECK (pod_uid IS NULL) NOT VALID")
	assertFailed(publish(), "Could not record publication dispatch. No Publish request was sent.")
	sqlExec(t, db, "ALTER TABLE cloud_publication_requests DROP CONSTRAINT fixture_deny_dispatch")
	if validates.Load() != 1 || installs.Load() != 0 {
		t.Fatal("Publish dispatched after the DB rejected its marker")
	}
	validation := &validationGate{make(chan struct{}), make(chan struct{})}
	holdValidate.Store(validation)
	inFlight := make(chan publishHTTPResult, 1)
	go func() { inFlight <- publish() }()
	awaitSignal(t, validation.entered)
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	close(validation.release)
	assertFailed(<-inFlight, "shutting down", "No Publish request was sent.")
	current, err := backend.CurrentConfirmedPublication(ctx, namespace)
	if validates.Load() != 2 || installs.Load() != 0 || err != nil || current.RevisionID != prior.ID || current.Version != "serving-version" {
		t.Fatalf("placement rejection dispatched a Publish or changed durable current: %+v, %v", current, err)
	}
	source.update(t, publicationPod("original", false))
	waitStagePlacement(t, backend)
	validation = &validationGate{make(chan struct{}), make(chan struct{})}
	holdValidate.Store(validation)
	go func() { inFlight <- publish() }()
	awaitSignal(t, validation.entered)
	markerGate, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer markerGate.Rollback()
	var movingID string
	if err := markerGate.QueryRowContext(ctx, `SELECT request_id FROM cloud_publication_requests
	    WHERE namespace=$1 AND status='pending' FOR UPDATE`, namespace).Scan(&movingID); err != nil {
		t.Fatal(err)
	}
	close(validation.release)
	eventually(t, "dispatch evidence write waited on its receipt row", func() bool {
		var blocked bool
		return witness.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname=current_database()
		    AND wait_event_type='Lock' AND query LIKE '%SET pod_uid =%')`).Scan(&blocked) == nil && blocked
	})
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	if err := markerGate.Commit(); err != nil {
		t.Fatal(err)
	}
	moved := assertFailed(<-inFlight, "shutting down", "No Publish request was sent.")
	var markedPod string
	if err := witness.QueryRowContext(ctx, "SELECT pod_uid FROM cloud_publication_requests WHERE namespace=$1 AND request_id=$2",
		namespace, moved.RequestID).Scan(&markedPod); err != nil || markedPod != "original" || moved.RequestID != movingID ||
		validates.Load() != 3 || installs.Load() != 0 {
		t.Fatalf("target change during marker write: receipt %+v, marker %q, error %v", moved, markedPod, err)
	}
	holdValidate.Store(nil)
	source.update(t, publicationPod("original", false))
	waitStagePlacement(t, backend)
	go func() { inFlight <- publish() }()
	var version string
	select {
	case version = <-publishEntered:
	case <-ctx.Done():
		t.Fatal("original Publish was not dispatched")
	}
	source.update(t, publicationPod("original", true), publicationPod("replacement", false))
	waitShutdown(true, 2)
	close(dropPublish)
	var requestID string
	eventually(t, "durable unconfirmed Publish before a matching snapshot", func() bool {
		return db.QueryRowContext(ctx, "SELECT request_id FROM cloud_publication_requests WHERE target_version=$1 AND status='unconfirmed'",
			version).Scan(&requestID) == nil
	})
	publicationCall(ctx, http.MethodGet, base, namespace, bearer, requestID).receipt(t, 200, publicationUnconfirmed)
	second := make(chan publishHTTPResult, 1)
	go func() { second <- publish() }()
	var pendingID string
	eventually(t, "durable pending successor behind the unconfirmed Publish", func() bool {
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
	if confirmed.RequestID != requestID || confirmed.TargetVersion != version || installs.Load() != 1 || validates.Load() != 4 ||
		confirmed.ConfirmedAt.Before(observed.Truncate(time.Microsecond)) || confirmed.ConfirmedAt.After(released) {
		t.Fatalf("overlap confirmation = %+v, Publish calls %d, Validate calls %d", confirmed, installs.Load(), validates.Load())
	}
	queued := (<-second).receipt(t, 503, publicationFailed)
	if queued.RequestID != pendingID || installs.Load() != 1 || validates.Load() != 4 {
		t.Fatalf("queued request did not preserve its ID and recheck placement: %+v", queued)
	}
	var pod, jvm string
	if err := witness.QueryRowContext(ctx, `SELECT pod_uid, instance_id FROM cloud_publication_requests
	    WHERE namespace=$1 AND request_id=$2`, namespace, requestID).Scan(&pod, &jvm); err != nil ||
		pod != "original" || jvm != jvmOne {
		t.Fatalf("confirmation did not preserve dispatch evidence: %q/%q, %v", pod, jvm, err)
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
