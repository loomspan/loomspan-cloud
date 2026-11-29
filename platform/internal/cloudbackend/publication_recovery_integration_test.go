package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPublicationRecoveryProcess(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publication_recovery")
	root, logRoot, issuer := t.TempDir(), t.TempDir(), newRESTIssuer(t)
	logger := slog.New(slog.DiscardHandler)
	start := func(t *testing.T, backend *Backend) (string, func()) {
		t.Helper()
		return serveOperationsLogFixture(t, ctx, backend, fixture, root, logRoot, issuer, logger)
	}
	base, stop := start(t, New())
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	packs := packStore{root}
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	stop()
	log := &operationsLog{root: logRoot, logger: logger}
	staging := postgresStagingStore{db: db, packs: packs, log: log}
	store := postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy(), log: log}
	data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "queued"})
	digest := sha256.Sum256(data)
	revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, digest, data)
	if err != nil {
		t.Fatal(err)
	}
	intent, err := store.accept(ctx, namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision.ID})
	if err != nil {
		t.Fatal(err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Run("queued_original_receipt", func(t *testing.T) {
		child := exec.CommandContext(ctx, executable, "-test.run=^TestPublicationDispatchPersistence$")
		child.Env = append(os.Environ(), "LOOMSPAN_TEST_PGDB="+fixture.Database,
			publicationDispatchFixture+"=before", "LOOMSPAN_TEST_PUBLICATION_REQUEST="+intent.receipt.RequestID)
		interruptDispatchChild(t, ctx, child)
		base, stop := start(t, New())
		var response publishHTTPResult
		deadline := time.Now().Add(3 * time.Second)
		for {
			response = publicationCall(ctx, http.MethodGet, base, namespace, bearer, intent.receipt.RequestID)
			if time.Now().After(deadline) || !waitFor(ctx, 15*time.Millisecond) || string(response.body) == "" {
				break
			}
			found, err := store.readReceipt(ctx, namespace, intent.receipt.RequestID)
			if err == nil && found.Status == publicationFailed {
				response = publicationCall(ctx, http.MethodGet, base, namespace, bearer, intent.receipt.RequestID)
				break
			}
		}
		receipt := response.receipt(t, http.StatusOK, publicationFailed)
		if receipt.RequestID != intent.receipt.RequestID || receipt.TargetVersion != intent.receipt.TargetVersion ||
			receipt.Message == nil || *receipt.Message != "Interrupted before dispatch" {
			t.Fatalf("recovered receipt = %s", response.body)
		}
		durable, err := store.readReceipt(ctx, namespace, receipt.RequestID)
		if err != nil || durable.failureStatus != http.StatusServiceUnavailable {
			t.Fatalf("durable failure = %+v, %v", durable, err)
		}
		eventually(t, "interrupted outcome appended", func() bool {
			entries, err := log.read(namespace)
			return err == nil && len(publicationLogEntries(entries, receipt.RequestID)) == 2
		})
		checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, base, namespace, bearer), receipt.RequestID), receipt, publicationFailed)
		stop()
		reopened := New()
		reopenedBase, _ := start(t, reopened)
		if err := stateOf(t, reopened).publications.recovery.ensureStartup(namespace); err != nil {
			t.Fatal(err)
		}
		checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, reopenedBase, namespace, bearer), receipt.RequestID), receipt, publicationFailed)
	})

	t.Run("marked_request_reopens_and_exact_exit_releases_hold", func(t *testing.T) {
		// The first restarted backend is stopped by this subtest's cleanup.
		accepted, err := store.accept(ctx, namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision.ID})
		if err != nil {
			t.Fatal(err)
		}
		child := exec.CommandContext(ctx, executable, "-test.run=^TestPublicationDispatchPersistence$")
		child.Env = append(os.Environ(), "LOOMSPAN_TEST_PGDB="+fixture.Database,
			publicationDispatchFixture+"=after", "LOOMSPAN_TEST_PUBLICATION_REQUEST="+accepted.receipt.RequestID)
		interruptDispatchChild(t, ctx, child)

		superseded := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "superseding"})
		if _, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(superseded), superseded); err != nil {
			t.Fatal(err)
		}
		recovery := New()
		base, stop := start(t, recovery)
		eventually(t, "old marked receipt becomes unconfirmed", func() bool {
			receipt, err := store.readReceipt(ctx, namespace, accepted.receipt.RequestID)
			return err == nil && receipt.Status == publicationUnconfirmed
		})
		lookup := publicationCall(ctx, http.MethodGet, base, namespace, bearer, accepted.receipt.RequestID)
		lookup.want(t, http.StatusOK, unconfirmedMessage)
		checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, base, namespace, bearer), accepted.receipt.RequestID), accepted.receipt, "")
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
			t.Fatal(err)
		}
		if protected, err := packDigestProtected(ctx, tx, namespace, digest); err != nil || !protected {
			t.Fatalf("marked original ZIP protection = %v, %v", protected, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		observer := &recovery.proxy.observer
		observer.mu.Lock()
		observer.recordInstance(originalPublicationEngine.PodUID, jvmTwo)
		observer.signalLocked()
		observer.mu.Unlock()
		eventually(t, "same-Pod different JVM closes original receipt", func() bool {
			receipt, err := store.readReceipt(ctx, namespace, accepted.receipt.RequestID)
			return err == nil && receipt.originalExited
		})
		tx, err = db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
			t.Fatal(err)
		}
		if protected, err := packDigestProtected(ctx, tx, namespace, digest); err != nil || protected {
			t.Fatalf("exited original ZIP protection = %v, %v", protected, err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		if receipt, err := store.record(ctx, accepted, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()}); err != nil ||
			receipt.Status != publicationUnconfirmed || !receipt.originalExited {
			t.Fatalf("late matching evidence reopened an exited request: %+v, %v", receipt, err)
		}
		stop()
		base, _ = start(t, New())
		publicationCall(ctx, http.MethodGet, base, namespace, bearer, accepted.receipt.RequestID).want(t, 200, originalJVMExitMessage)
		checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, base, namespace, bearer), accepted.receipt.RequestID), accepted.receipt, "")
	})
}

func TestPublicationRecoveryRestore(t *testing.T) {
	for _, matched := range []bool{true, false} {
		t.Run(fmt.Sprintf("lost_reply_with_matching_observation_%v", matched), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
			defer cancel()
			fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publication_restore")
			root, logRoot, issuer := t.TempDir(), t.TempDir(), newRESTIssuer(t)
			logger := slog.New(slog.DiscardHandler)
			bearer := issuer.bearer(t, testissuer.OwnerEmail)
			base, stop := serveOperationsLogFixture(t, ctx, New(), fixture, root, logRoot, issuer, logger)
			first := createStageApplication(t, ctx, base, bearer, "first")
			second := createStageApplication(t, ctx, base, bearer, "second")
			deleting := createStageApplication(t, ctx, base, bearer, "retired")
			db := openFixture(t, ctx, fixture)
			defer db.Close()
			corpus, err := os.ReadFile(filepath.Join("testdata", "staging", "echo-authored.yaml"))
			if err != nil {
				t.Fatal(err)
			}
			authored := strings.Replace(string(corpus), "release: staged", "release: {$var: release}", 1)
			staging := postgresStagingStore{db: db, packs: packStore{root}}
			packs := map[string][]byte{}
			for _, namespace := range []string{first, second, deleting} {
				settingRequest(t, ctx, base, namespace, bearer, "/variables", `{"name":"release","value":"`+namespace+`"}`).want(t, 204)
				data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"loomspan/skills/echo-authored.yaml", authored})
				revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
				if err != nil {
					t.Fatal(err)
				}
				packs[namespace] = data
				seedConfirmedPublication(t, db, namespace, revision.ID, namespace+"-version")
			}
			settingRequest(t, ctx, base, first, bearer, "/settings/trace-policy", `{"tracePersistencePolicy":"ALWAYS"}`).want(t, 204)
			settingRequest(t, ctx, base, second, bearer, "/settings/mission-timeout", `{"override":"42s"}`).want(t, 204)
			sqlExec(t, db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", deleting)
			candidateBytes := stageArchive(t, first, "loomspan: {}\n", stageEntry{"asset", "never confirmed"})
			candidateRevision, _, err := staging.accept(ctx, Application{Namespace: first}, testissuer.OwnerEmail,
				sha256.Sum256(candidateBytes), candidateBytes)
			if err != nil {
				t.Fatal(err)
			}
			store := postgresPublicationStore{db: db, packs: packStore{root}, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy(),
				log: &operationsLog{root: logRoot, logger: logger}}
			candidate, err := store.accept(ctx, first, testissuer.OwnerEmail, publishSelection{selectedRevisionID: candidateRevision.ID})
			if err != nil {
				t.Fatal(err)
			}
			// A previous process lost the candidate reply on another JVM
			// of this same Pod. The replacement must load only durable P.
			original := publicationDispatch{identity: EngineIdentity{PodUID: "restore", InstanceID: jvmTwo}}
			if err := store.recordDispatch(ctx, candidate, original); err != nil {
				t.Fatal(err)
			}
			if _, err := store.record(ctx, candidate, publicationOutcome{status: publicationUnconfirmed}); err != nil {
				t.Fatal(err)
			}
			firstHistory := reviewedPackFixture{base: base, ctx: ctx, namespace: first, owner: bearer}
			historyBefore := readRetainedHistory(t, firstHistory, "").Published
			logsBefore := readOperationsLog(t, ctx, base, first, bearer)
			secondLogsBefore := readOperationsLog(t, ctx, base, second, bearer)
			checkPublicationLogEntries(t, publicationLogEntries(logsBefore, candidate.receipt.RequestID), candidate.receipt, "")
			confirmationBefore, err := store.lastConfirmation(ctx, first)
			if err != nil {
				t.Fatal(err)
			}
			stop()

			backend, tls := New(), makeStageTLS(t)
			observed := make(map[string]applicationclient.NamespacePublication)
			var mu sync.Mutex
			var requests atomic.Int32
			makeObservation := func(ns string) applicationclient.NamespacePublication {
				version := ns + "-version"
				return applicationclient.NamespacePublication{Namespace: ns, PublicationVersion: &version,
					GenerationID: ns + "-generation", TracePersistencePolicy: "ONERROR", MissionTimeout: "60s"}
			}
			snapshot := func() string {
				mu.Lock()
				defer mu.Unlock()
				rows := make([]applicationclient.NamespacePublication, 0, len(observed))
				for _, row := range observed {
					rows = append(rows, row)
				}
				data, err := json.Marshal(rows)
				if err != nil {
					t.Error(err)
				}
				return string(data)
			}
			peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, req *http.Request) {
				requests.Add(1)
				if req.URL.Path != "/internal/v1/publish" || req.ParseMultipartForm(2<<20) != nil {
					t.Error("restore did not directly send engine Publish")
					w.WriteHeader(500)
					return
				}
				var wire publicationWireInputs
				if err := json.Unmarshal([]byte(req.FormValue("metadata")), &wire.metadata); err != nil {
					t.Error(err)
				}
				namespace := wire.metadata.Namespace
				file, _, err := req.FormFile("pack")
				if err != nil {
					t.Error(err)
					return
				}
				defer file.Close()
				data, err := io.ReadAll(file)
				if err != nil || !bytes.Equal(data, packs[namespace]) || wire.metadata.PublicationVersion != namespace+"-version" ||
					wire.metadata.VariableValues["release"] != namespace || namespace == deleting {
					t.Errorf("incorrect restored ZIP, version, namespace or values: %s", namespace)
				}
				if namespace == first && wire.metadata.RuntimeSettings.ExecutionTrace.Persistence != "ALWAYS" ||
					namespace == second && wire.metadata.RuntimeSettings.Session.MissionTimeout != "42s" {
					t.Errorf("wrong restored settings for %s", namespace)
				}
				if namespace != first || matched {
					mu.Lock()
					observed[namespace] = makeObservation(namespace)
					mu.Unlock()
				}
				if namespace == first {
					connection, _, err := w.(http.Hijacker).Hijack()
					if err != nil {
						t.Error(err)
						return
					}
					_ = connection.Close()
					return
				}
				w.WriteHeader(204)
			}, snapshot))
			source := make(publicationPodSource)
			setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
			base, _ = serveOperationsLogFixture(t, ctx, backend, fixture, root, logRoot, issuer, logger)
			pod := publicationPod("restore", false)
			pod.Ready = true
			source.update(t, pod)
			eventually(t, "second application independently restores", func() bool {
				_, ok := backend.InvokeTarget(second)
				return ok
			})
			if diagnostic := backend.placement.restoreDiagnostic(first, first+"-version"); matched && diagnostic != nil ||
				!matched && (diagnostic == nil || *diagnostic != restoreUnconfirmed) {
				t.Fatalf("lost restore diagnostic = %v", diagnostic)
			}
			closed := publicationCall(ctx, http.MethodGet, base, first, bearer, candidate.receipt.RequestID).
				receipt(t, 200, publicationUnconfirmed)
			if closed.Message == nil || *closed.Message != originalJVMExitMessage || closed.TargetVersion != candidate.receipt.TargetVersion {
				t.Fatalf("replacement changed the original Publish receipt: %+v", closed)
			}
			latest, latestErr := store.latestReceipt(ctx, first)
			confirmation, confirmationErr := store.lastConfirmation(ctx, first)
			firstHistory.base = base
			historyAfter := readRetainedHistory(t, firstHistory, "").Published
			if latestErr != nil || latest.RequestID != candidate.receipt.RequestID || confirmationErr != nil ||
				confirmation != confirmationBefore || len(historyAfter) != 1 || historyAfter[0] != historyBefore[0] {
				t.Fatalf("restore changed acceptance, confirmation or published-pack history: %v, %v; %+v", latestErr, confirmationErr, historyAfter)
			}
			assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 4)
			if !matched {
				mu.Lock()
				observed[first] = makeObservation(first)
				mu.Unlock()
			}
			source.update(t)
			eventually(t, "Console disconnect", func() bool { _, placed := backend.PlacementTarget(); return !placed })
			source.update(t, pod)
			eventually(t, "matching snapshot clears restore diagnostic", func() bool {
				_, routed := backend.InvokeTarget(first)
				return routed && backend.placement.restoreDiagnostic(first, first+"-version") == nil
			})
			if requests.Load() != 2 {
				t.Fatalf("a matching reconnect resent an engine request: %d", requests.Load())
			}
			if !slices.Equal(readOperationsLog(t, ctx, base, first, bearer), logsBefore) ||
				!slices.Equal(readOperationsLog(t, ctx, base, second, bearer), secondLogsBefore) {
				t.Fatal("unknown original outcome or direct restore added publication history")
			}
		})
	}
}

func TestPublicationRecoveryRechecksConcurrentAcceptance(t *testing.T) {
	for _, acceptedSucceeds := range []bool{true, false} {
		t.Run(fmt.Sprintf("newer_succeeds_%v", acceptedSucceeds), func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 25*time.Second)
			defer cancel()
			fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_order")
			root, issuer, tls := t.TempDir(), newRESTIssuer(t), makeStageTLS(t)
			bearer := issuer.bearer(t, testissuer.OwnerEmail)
			base, stop := stageSQLBackend(t, ctx, New(), fixture, root, issuer)
			namespace := createStageApplication(t, ctx, base, bearer, "sales")
			db := openFixture(t, ctx, fixture)
			defer db.Close()
			staging := postgresStagingStore{db: db, packs: packStore{root}}
			stage := func(asset string) string {
				data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", asset})
				revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
				if err != nil {
					t.Fatal(err)
				}
				return revision.ID
			}
			seedConfirmedPublication(t, db, namespace, stage("prior"), "prior")
			candidate := stage("candidate")
			stop()

			backend := New()
			var probeCalls, priorSends, managerSends atomic.Int32
			var serving atomic.Pointer[string]
			entered, resume := make(chan struct{}), make(chan struct{})
			setServing := func(version string) {
				data := fmt.Sprintf(`[{"namespace":%q,"publicationVersion":%q,"generationId":"gen","tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`,
					namespace, version)
				serving.Store(&data)
			}
			peer := tls.peer(t, publicationObservationPeer(backend, jvmOne, func(w http.ResponseWriter, req *http.Request) {
				if req.URL.Path == "/internal/v1/validate" {
					_, _ = fmt.Fprint(w, validEngineReport)
					return
				}
				if err := req.ParseMultipartForm(2 << 20); err != nil {
					t.Error(err)
					return
				}
				var wire publicationWireInputs
				if err := json.Unmarshal([]byte(req.FormValue("metadata")), &wire.metadata); err != nil {
					t.Error(err)
					return
				}
				version := wire.metadata.PublicationVersion
				if version == "prior" {
					priorSends.Add(1)
				} else {
					managerSends.Add(1)
					if !acceptedSucceeds {
						http.Error(w, "candidate refused", http.StatusConflict)
						return
					}
				}
				setServing(version)
				w.WriteHeader(http.StatusNoContent)
			}, func() string {
				if probeCalls.Add(1) == 2 {
					close(entered)
					select {
					case <-resume:
					case <-ctx.Done():
					}
				}
				if snapshot := serving.Load(); snapshot != nil {
					return *snapshot
				}
				return "[]"
			}))
			source := make(publicationPodSource)
			setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
			base, _ = stageSQLBackend(t, ctx, backend, fixture, root, issuer)
			source.update(t, publicationPod("restore", false))
			select {
			case <-entered:
			case <-ctx.Done():
				t.Fatal("recovery did not reach the authenticated snapshot after loading prior")
			}
			response := publicationCall(ctx, http.MethodPost, base, namespace, bearer, candidate)
			var wanted string
			if acceptedSucceeds {
				wanted = response.receipt(t, 200, publicationSucceeded).TargetVersion
			} else {
				response.receipt(t, http.StatusConflict, publicationFailed)
				wanted = "prior"
			}
			close(resume)
			eventually(t, "recovery rechecks the new durable intent", func() bool {
				observation := backend.EngineObservations().Current
				return observation != nil && observesVersion(observation.Instance, namespace, wanted)
			})
			var expectedPrior int32 = 1
			if acceptedSucceeds {
				expectedPrior = 0
			}
			if priorSends.Load() != expectedPrior || managerSends.Load() != 1 {
				t.Fatalf("wrong exchanges: restore %d and manager %d", priorSends.Load(), managerSends.Load())
			}
			current, err := currentConfirmedPublication(ctx, db, namespace)
			if err != nil || current.Version != wanted {
				t.Fatalf("durable current = %+v, %v", current, err)
			}
			assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 2)
		})
	}
}

func TestPublicationRecoveryReconcilesFreshRestoreObservation(t *testing.T) {
	for _, status := range []publicationStatus{publicationPending, publicationUnconfirmed} {
		t.Run(string(status), func(t *testing.T) {
			testPublicationRecoveryFreshRestoreObservation(t, status, false)
		})
	}
	t.Run("pending_with_original_exit", func(t *testing.T) {
		testPublicationRecoveryFreshRestoreObservation(t, publicationPending, true)
	})
}

func testPublicationRecoveryFreshRestoreObservation(t *testing.T, initialStatus publicationStatus, originalExited bool) {
	t.Helper()
	ctx := t.Context()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_observe")
	root, issuer := t.TempDir(), newRESTIssuer(t)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	base, stop := stageSQLBackend(t, ctx, New(), fixture, root, issuer)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	stop()
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	store := postgresPublicationStore{db: db, packs: packStore{root}, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
	stage := func(asset string) string {
		t.Helper()
		data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", asset})
		revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		return revision.ID
	}
	seedConfirmedPublication(t, db, namespace, stage("prior"), "prior")
	candidate, err := store.accept(ctx, namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: stage("candidate")})
	if err != nil {
		t.Fatal(err)
	}
	pod := publicationPod("restore", false)
	identity := EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne}
	dispatchIdentity := identity
	if originalExited {
		dispatchIdentity.InstanceID = jvmTwo
	}
	if err := store.recordDispatch(ctx, candidate, publicationDispatch{identity: dispatchIdentity}); err != nil {
		t.Fatal(err)
	}
	if initialStatus == publicationUnconfirmed {
		if _, err := store.record(ctx, candidate, publicationOutcome{status: publicationUnconfirmed}); err != nil {
			t.Fatal(err)
		}
	}

	backend, tls := New(), makeStageTLS(t)
	var restores atomic.Int32
	peer := tls.peer(t, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		restores.Add(1)
		w.WriteHeader(http.StatusNoContent)
	}))
	targetClient := tls.client(t, peer, backend.proxy.expectedVersion)
	session := &engineSession{ctx: ctx, client: targetClient, streamConnected: true,
		snapshot: applicationclient.Instance{InstanceID: jvmOne}}
	observer := &backend.proxy.observer
	observer.synchronized = true
	observer.pods = map[string]EnginePod{pod.UID: pod}
	observer.worker = &engineWorker{pod: pod, session: session}
	observer.recordInstance(pod.UID, jvmOne)
	var probes int
	refresh := func(_ context.Context, requested EngineIdentity) (applicationclient.Instance, error) {
		if requested != identity {
			t.Fatalf("recovery refreshed unexpected identity: %+v", requested)
		}
		probes++
		version := "prior"
		if !originalExited && (initialStatus == publicationPending || probes > 1) {
			version = candidate.receipt.TargetVersion
		}
		return applicationclient.Instance{InstanceID: requested.InstanceID, Namespaces: applicationclient.NamespacePublications{
			{Namespace: namespace, PublicationVersion: &version},
		}}, nil
	}
	recovery := publicationRecovery{ops: newPublicationOperations(ctx, store, nil, nil, refresh, slog.Default()),
		store: store, observer: observer, controller: backend.placement}
	if initialStatus == publicationPending {
		// The durable marker can precede the actual send. The live dispatch
		// owns this receipt until its queue entry leaves.
		recovery.ops.queues[namespace] = &publicationQueue{items: []*publicationAttempt{{intent: candidate}}}
		request := recoveryRequest{intent: candidate, dispatch: publicationDispatch{identity: dispatchIdentity}}
		if err := recovery.reconcileRequest(request, &applicationclient.Instance{
			InstanceID: identity.InstanceID, Namespaces: applicationclient.NamespacePublications{
				{Namespace: namespace, PublicationVersion: &candidate.receipt.TargetVersion},
			},
		}); err != nil {
			t.Fatal(err)
		}
		got, err := store.readReceipt(ctx, namespace, candidate.receipt.RequestID)
		if err != nil || got.Status != publicationPending {
			t.Fatalf("recovery changed the live pending dispatch: %+v, %v", got, err)
		}
		delete(recovery.ops.queues, namespace)
	}
	target, eligible := observer.recoveryTarget()
	if !eligible {
		t.Fatal("fixture engine is ineligible")
	}
	if _, err := recovery.restore(namespace, target); err != nil {
		t.Fatal(err)
	}
	got, err := store.readReceipt(ctx, namespace, candidate.receipt.RequestID)
	expectedStatus, expectedCurrent := publicationSucceeded, candidate.receipt.TargetVersion
	if originalExited {
		expectedStatus, expectedCurrent = publicationUnconfirmed, "prior"
	}
	if err != nil || got.Status != expectedStatus || got.originalExited != originalExited || restores.Load() != 0 {
		t.Fatalf("newest fresh snapshot must confirm before any restore: status %q, restores %d, query error %v",
			got.Status, restores.Load(), err)
	}
	current, err := currentConfirmedPublication(ctx, db, namespace)
	if err != nil || current.Version != expectedCurrent {
		t.Fatalf("current = %+v, %v", current, err)
	}
	if settled, err := recovery.restore(namespace, target); err != nil || !settled || restores.Load() != 0 {
		t.Fatalf("matching recovery after confirmation = %v, restores %d, error %v", settled, restores.Load(), err)
	}
}

func TestPublicationRecoverySnapshotCannotConfirmLaterRestart(t *testing.T) {
	ctx := t.Context()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_later_restart")
	root, issuer := t.TempDir(), newRESTIssuer(t)
	base, stop := stageSQLBackend(t, ctx, New(), fixture, root, issuer)
	namespace := createStageApplication(t, ctx, base, issuer.bearer(t, testissuer.OwnerEmail), "sales")
	stop()
	db := openFixture(t, ctx, fixture)
	defer db.Close()
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	store := postgresPublicationStore{db: db, packs: packStore{root}, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy()}
	data := stageArchive(t, namespace, "loomspan: {}\n")
	revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
	if err != nil {
		t.Fatal(err)
	}
	seedConfirmedPublication(t, db, namespace, revision.ID, "prior")

	pod := publicationPod("restore", false)
	identity := EngineIdentity{PodUID: pod.UID, InstanceID: jvmOne}
	version := "prior"
	snapshot := applicationclient.Instance{InstanceID: jvmOne, Namespaces: applicationclient.NamespacePublications{
		{Namespace: namespace, PublicationVersion: &version, GenerationID: "earlier"},
	}}
	controller := New().placement
	observer := &controller.proxy.observer
	session := &engineSession{ctx: ctx, streamConnected: true, snapshot: snapshot}
	observer.synchronized = true
	observer.pods = map[string]EnginePod{pod.UID: pod}
	observer.worker = &engineWorker{pod: pod, session: session}
	var restart publicationIntent
	refresh := func(_ context.Context, requested EngineIdentity) (applicationclient.Instance, error) {
		if requested != identity || restart.receipt.RequestID != "" {
			t.Fatalf("unexpected additional probe for %+v", requested)
		}
		// Another Manager dispatch starts after the comparison sample was
		// taken. Its own pre-dispatch probe observes the newer generation.
		restart, err = store.acceptRestart(ctx, namespace, testissuer.OwnerEmail)
		if err != nil {
			t.Fatal(err)
		}
		generation := "later"
		if err := store.recordDispatch(ctx, restart, publicationDispatch{identity: identity, preRestartGeneration: &generation}); err != nil {
			t.Fatal(err)
		}
		if _, err := store.record(ctx, restart, publicationOutcome{status: publicationUnconfirmed}); err != nil {
			t.Fatal(err)
		}
		return snapshot, nil
	}
	recovery := publicationRecovery{ops: newPublicationOperations(ctx, store, nil, nil, refresh, slog.Default()),
		store: store, observer: observer, controller: controller}
	target, eligible := observer.recoveryTarget()
	if !eligible {
		t.Fatal("fixture engine is ineligible")
	}
	if settled, err := recovery.restore(namespace, target); settled || err != nil {
		t.Fatalf("recovery with later acceptance = %v, %v", settled, err)
	}
	receipt, err := store.readReceipt(ctx, namespace, restart.receipt.RequestID)
	if err != nil || receipt.Status != publicationUnconfirmed {
		t.Fatalf("snapshot predating Restart confirmed its receipt: %+v, %v", receipt, err)
	}
}

func TestPublicationRecoveryClaimRechecksConcurrentConfirmation(t *testing.T) {
	fixture := postgresIsolate(t, t.Context(), postgresFixtureSettings(t))(t, "restore_confirm")
	root, issuer := t.TempDir(), newRESTIssuer(t)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	base, stop := stageSQLBackend(t, t.Context(), New(), fixture, root, issuer)
	defer stop()
	namespace := createStageApplication(t, t.Context(), base, bearer, "sales")
	db := openFixture(t, t.Context(), fixture)
	defer db.Close()
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	store := postgresPublicationStore{db: db, packs: packStore{root}}
	stage := func(asset string) string {
		data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", asset})
		revision, _, err := staging.accept(t.Context(), Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		return revision.ID
	}
	seedConfirmedPublication(t, db, namespace, stage("prior"), "prior")
	revision := stage("later")
	later, err := store.accept(t.Context(), namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.recordDispatch(t.Context(), later, publicationDispatch{identity: originalPublicationEngine}); err != nil {
		t.Fatal(err)
	}
	selected, err := store.restoreSelection(t.Context(), db, namespace)
	if err != nil {
		t.Fatal(err)
	}
	gate, err := db.BeginTx(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer gate.Rollback()
	if err := lockPublicationApplication(t.Context(), gate, namespace); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.ExecContext(t.Context(), `UPDATE cloud_publication_requests SET status='succeeded', confirmed_at=clock_timestamp()
		WHERE namespace=$1 AND request_id=$2`, namespace, later.receipt.RequestID); err != nil {
		t.Fatal(err)
	}
	if _, err := gate.ExecContext(t.Context(), `UPDATE cloud_applications SET current_publication_request_id=$2 WHERE namespace=$1`,
		namespace, later.receipt.RequestID); err != nil {
		t.Fatal(err)
	}
	pod := publicationPod("restore", false)
	session := &engineSession{ctx: t.Context(), streamConnected: true}
	controller := New().placement
	observer := &controller.proxy.observer
	observer.synchronized = true
	observer.pods = map[string]EnginePod{pod.UID: pod}
	observer.worker = &engineWorker{pod: pod, session: session}
	recovery := publicationRecovery{ops: newPublicationOperations(t.Context(), store, nil, nil, nil, slog.Default()),
		store: store, observer: observer, controller: controller}
	type claimResult struct {
		settled bool
		err     error
	}
	result := make(chan claimResult, 1)
	go func() {
		settled, err := recovery.claim(namespace, EngineTarget{session: session}, selected, true, nil, nil, "")
		result <- claimResult{settled, err}
	}()
	select {
	case got := <-result:
		t.Fatalf("restore settled while confirmation owned the application lock: %+v", got)
	case <-time.After(150 * time.Millisecond):
	}
	if err := gate.Commit(); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-result:
		if got.err != nil || got.settled {
			t.Fatalf("restore settled a superseded selection: %+v", got)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("restore did not recheck the now-confirmed publication")
	}
}
