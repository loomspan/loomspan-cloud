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
	for _, boundary := range []string{"before", "after"} {
		t.Run(boundary, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
			defer cancel()
			fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "publication_recovery")
			root, logRoot, issuer := t.TempDir(), t.TempDir(), newRESTIssuer(t)
			logger := slog.New(slog.DiscardHandler)
			start := func() (string, func()) {
				return serveOperationsLogFixture(t, ctx, New(), fixture, root, logRoot, issuer, logger)
			}
			base, stop := start()
			bearer := issuer.bearer(t, testissuer.OwnerEmail)
			namespace := createStageApplication(t, ctx, base, bearer, "sales")
			stop()
			db := openFixture(t, ctx, fixture)
			defer db.Close()
			log := historyFixture(t, newHistoryFixturePath(t, logRoot), nil)
			packs := packStore{root}
			staging := postgresStagingStore{db: db, packs: packs, log: log}
			store := postgresPublicationStore{db: db, packs: packs, missionTimeout: cloudconfig.DefaultMissionTimeoutPolicy(), log: log}
			stage := func(label string) string {
				t.Helper()
				data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
				revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
				if err != nil {
					t.Fatal(err)
				}
				return revision.ID
			}
			seedConfirmedPublication(t, db, namespace, stage("A"), "confirmed-A")
			candidate := stage("B")
			intent, err := store.accept(ctx, ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, publishSelection{selectedRevisionID: candidate})
			if err != nil {
				t.Fatal(err)
			}
			executable, err := os.Executable()
			if err != nil {
				t.Fatal(err)
			}
			child := exec.CommandContext(ctx, executable, "-test.run=^TestPublicationDispatchPersistence$")
			child.Env = append(os.Environ(), "LOOMSPAN_TEST_PGDB="+fixture.Database,
				publicationDispatchFixture+"="+boundary, "LOOMSPAN_TEST_PUBLICATION_REQUEST="+intent.receipt.RequestID)
			interruptDispatchChild(t, ctx, child)

			base, stop = start()
			status, message := publicationFailed, "Interrupted before dispatch"
			if boundary == "after" {
				status, message = publicationUnknown, "Cloud stopped after possible dispatch."
			}
			response := publicationCall(ctx, http.MethodGet, base, namespace, bearer, intent.receipt.RequestID)
			response.want(t, http.StatusOK, message)
			receipt := response.receipt(t, http.StatusOK, status)
			if receipt.RequestID != intent.receipt.RequestID || receipt.TargetVersion != intent.receipt.TargetVersion || receipt.ConfirmedAt != nil {
				t.Fatalf("startup did not classify the original receipt before readiness: %+v", receipt)
			}
			current, err := currentConfirmedPublication(ctx, db, namespace)
			if err != nil || current.Version != "confirmed-A" {
				t.Fatalf("startup modified durable current: %+v (%v)", current, err)
			}
			checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, base, namespace, bearer), receipt.RequestID), receipt, status)
			fresh := publicationCall(ctx, http.MethodPost, base, namespace, bearer, candidate).receipt(t, http.StatusServiceUnavailable, publicationFailed)
			if fresh.RequestID == receipt.RequestID {
				t.Fatal("startup stranded or replayed the interrupted receipt")
			}
			stop()
			base, _ = start()
			publicationCall(ctx, http.MethodGet, base, namespace, bearer, receipt.RequestID).want(t, http.StatusOK, message)
			checkPublicationLogEntries(t, publicationLogEntries(readOperationsLog(t, ctx, base, namespace, bearer), receipt.RequestID), receipt, status)
		})
	}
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
				log: historyFixture(t, newHistoryFixturePath(t, logRoot), nil)}
			candidate, err := store.accept(ctx, ctx, Application{Namespace: first}, testissuer.OwnerEmail, publishSelection{selectedRevisionID: candidateRevision.ID})
			if err != nil {
				t.Fatal(err)
			}
			// A previous process lost the candidate reply on another JVM
			// of this same Pod. The replacement must load only durable P.
			if err := store.recordDispatch(ctx, candidate, EngineIdentity{PodUID: "publication-fixture", InstanceID: jvmOne}); err != nil {
				t.Fatal(err)
			}
			if _, err := store.record(ctx, candidate, publicationOutcome{status: publicationUnknown, message: publicationReplyLostMessage}); err != nil {
				t.Fatal(err)
			}
			firstHistory := reviewedPackFixture{base: base, ctx: ctx, namespace: first, owner: bearer}
			historyBefore := readRetainedHistory(t, firstHistory, "").Published
			logsBefore := readOperationsLog(t, ctx, base, first, bearer)
			secondLogsBefore := readOperationsLog(t, ctx, base, second, bearer)
			checkPublicationLogEntries(t, publicationLogEntries(logsBefore, candidate.receipt.RequestID), candidate.receipt, publicationUnknown)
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
				receipt(t, 200, publicationUnknown)
			if closed.Message == nil || *closed.Message != publicationReplyLostMessage || closed.TargetVersion != candidate.receipt.TargetVersion {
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
				t.Fatal("replacement or direct restore added publication history")
			}
		})
	}
}

func TestPublicationRecoveryIncludesFirstPendingPublish(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_first_publish")
	root, issuer, tls := t.TempDir(), newRESTIssuer(t), makeStageTLS(t)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	backend := New()
	var served atomic.Pointer[string]
	restored := make(chan publicationWireInputs, 4)
	peer := tls.peer(t, publicationObservationPeer(backend, jvmTwo, func(w http.ResponseWriter, req *http.Request) {
		var input publicationWireInputs
		if req.URL.Path != "/internal/v1/publish" || req.ParseMultipartForm(2<<20) != nil ||
			json.Unmarshal([]byte(req.FormValue("metadata")), &input.metadata) != nil {
			t.Error("expected a restore Publish")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		rows := fmt.Sprintf(`[{"namespace":%q,"publicationVersion":%q,"generationId":"restored","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`,
			input.metadata.Namespace, input.metadata.PublicationVersion)
		served.Store(&rows)
		restored <- input
		w.WriteHeader(http.StatusNoContent)
	}, func() string {
		if rows := served.Load(); rows != nil {
			return *rows
		}
		return "[]"
	}))
	source := make(publicationPodSource)
	setStageObserver(backend, tls.client(t, peer, backend.proxy.expectedVersion), source.run)
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	db := stateOf(t, backend).DB
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	store := postgresPublicationStore{db: db, packs: packStore{root}}
	stage := func(slug string) (string, string) {
		namespace := createStageApplication(t, ctx, base, bearer, slug)
		data := stageArchive(t, namespace, "loomspan: {}\n")
		revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		return namespace, revision.ID
	}
	first, revision := stage("first")
	intent, err := store.accept(ctx, ctx, Application{Namespace: first}, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.recordDispatch(ctx, intent, EngineIdentity{PodUID: "publication-fixture", InstanceID: jvmOne}); err != nil {
		t.Fatal(err)
	}
	sentinel, sentinelRevision := stage("sentinel")
	seedConfirmedPublication(t, db, sentinel, sentinelRevision, "sentinel-version")
	source.update(t, publicationPod("replacement", false))

	assertRestored := func(namespace, version string) {
		t.Helper()
		select {
		case input := <-restored:
			if input.metadata.Namespace != namespace || input.metadata.PublicationVersion != version {
				t.Fatalf("restore sent %s/%s, want %s/%s", input.metadata.Namespace, input.metadata.PublicationVersion, namespace, version)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("replacement did not restore %s/%s", namespace, version)
		}
	}
	// The sentinel comes after the first application in the replacement's plan.
	// Its write proves that plan ran while the first receipt was still pending.
	assertRestored(sentinel, "sentinel-version")
	if _, err := store.record(ctx, intent, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	assertRestored(first, intent.receipt.TargetVersion)
	assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 2)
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
				data := fmt.Sprintf(`[{"namespace":%q,"publicationVersion":%q,"generationId":"gen","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`,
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

func TestPublicationRecoveryRestoresCurrentAfterLostReply(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	defer cancel()
	fixture := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "restore_current")
	backend, issuer, tls := New(), newRESTIssuer(t), makeStageTLS(t)
	bearer := issuer.bearer(t, testissuer.OwnerEmail)
	root := t.TempDir()
	var originalVersion, replacementVersion atomic.Pointer[string]
	var originalWrites, replacementWrites, replacementValidations atomic.Int32
	restoreEntered, finishRestore := make(chan struct{}), make(chan struct{})
	serveEngine := func(jvm string, observed *atomic.Pointer[string], internal http.HandlerFunc) *applicationclient.Client {
		t.Helper()
		handler := publicationObservationPeer(backend, jvm, internal, func() string {
			version := observed.Load()
			if version == nil {
				return "[]"
			}
			return restartObservationRows(&restartObservation{*version, "generation-" + *version})
		})
		peer := tls.peer(t, func(w http.ResponseWriter, req *http.Request) {
			// Keep the original's activity handshake pending so restore can
			// start only after the replacement session has connected.
			if jvm == jvmOne && req.URL.Path == "/_loomspan/observability/v1/activity" {
				<-req.Context().Done()
				return
			}
			handler(w, req)
		})
		return tls.client(t, peer, backend.proxy.expectedVersion)
	}
	parseVersion := func(req *http.Request) string {
		if err := req.ParseMultipartForm(2 << 20); err != nil {
			t.Error(err)
			return ""
		}
		var wire publicationWireInputs
		if err := json.Unmarshal([]byte(req.FormValue("metadata")), &wire.metadata); err != nil {
			t.Error(err)
			return ""
		}
		return wire.metadata.PublicationVersion
	}
	original := serveEngine(jvmOne, &originalVersion, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/internal/v1/validate" {
			_, _ = fmt.Fprint(w, validEngineReport)
			return
		}
		version := parseVersion(req)
		originalVersion.Store(&version)
		if originalWrites.Add(1) == 1 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			t.Error(err)
			return
		}
		_ = conn.Close()
	})
	replacement := serveEngine(jvmTwo, &replacementVersion, func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/internal/v1/validate" {
			replacementValidations.Add(1)
			_, _ = fmt.Fprint(w, validEngineReport)
			return
		}
		if replacementWrites.Add(1) == 1 {
			version := parseVersion(req)
			close(restoreEntered)
			if waitSignal(req.Context(), finishRestore) {
				replacementVersion.Store(&version)
				w.WriteHeader(http.StatusNoContent)
			}
			return
		}
		http.Error(w, "fresh attempt rejected", http.StatusConflict)
	})
	source := make(publicationPodSource)
	setStageObserver(backend, original, source.run)
	backend.proxy.observer.newClient = func(pod EnginePod) (*applicationclient.Client, applicationclient.Credential, error) {
		if pod.UID == "replacement" {
			return replacement, consoleKey(stageKey), nil
		}
		return original, consoleKey(stageKey), nil
	}
	base, _ := stageSQLBackend(t, ctx, backend, fixture, root, issuer)
	namespace := createStageApplication(t, ctx, base, bearer, "sales")
	db := stateOf(t, backend).DB
	staging := postgresStagingStore{db: db, packs: packStore{root}}
	stage := func(label string) string {
		t.Helper()
		data := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		revision, _, err := staging.accept(ctx, Application{Namespace: namespace}, testissuer.OwnerEmail, sha256.Sum256(data), data)
		if err != nil {
			t.Fatal(err)
		}
		return revision.ID
	}
	publish := func(id string) publishHTTPResult {
		return publicationCall(ctx, http.MethodPost, base, namespace, bearer, id)
	}
	originalPod := publicationPod("original", false)
	source.update(t, originalPod)
	waitStagePlacement(t, backend)
	a := publish(stage("A")).receipt(t, http.StatusOK, publicationSucceeded)
	b := publish(stage("B")).receipt(t, http.StatusBadGateway, publicationUnknown)
	target, _ := backend.PlacementTarget()
	observed, err := stateOf(t, backend).publications.refresh(ctx, target.Identity)
	if err != nil || !observesVersion(observed, namespace, b.TargetVersion) {
		t.Fatalf("original engine did not install B before dropping the reply: %+v (%v)", observed, err)
	}
	replacementPod := publicationPod("replacement", false)
	replacementPod.Ready = true
	source.update(t, replacementPod)
	awaitSignal(t, restoreEntered)
	cRev := stage("C")
	cResult := make(chan publishHTTPResult, 1)
	go func() { cResult <- publish(cRev) }()
	var pendingID string
	eventually(t, "sole Manager is durably admitted during already claimed restore", func() bool {
		return db.QueryRowContext(ctx, `SELECT request_id FROM cloud_publication_requests
			WHERE namespace=$1 AND status='pending' AND revision_id=$2 AND NOT dispatch_possible`, namespace, cRev).Scan(&pendingID) == nil
	})
	publish(cRev).want(t, http.StatusConflict, "publication_in_progress", pendingID)
	if replacementValidations.Load() != 0 || replacementWrites.Load() != 1 {
		t.Fatal("admitted Manager reached the engine before the restore completed")
	}
	close(finishRestore)
	c := (<-cResult).receipt(t, http.StatusConflict, publicationFailed)
	current, err := backend.CurrentConfirmedPublication(ctx, namespace)
	after := publicationCall(ctx, http.MethodGet, base, namespace, bearer, b.RequestID).receipt(t, http.StatusOK, publicationUnknown)
	if err != nil || current.Version != a.TargetVersion || replacementVersion.Load() == nil || *replacementVersion.Load() != a.TargetVersion ||
		after.TargetVersion != b.TargetVersion || after.Message == nil || *after.Message != publicationReplyLostMessage ||
		c.RequestID != pendingID || originalWrites.Load() != 2 || replacementWrites.Load() != 2 || replacementValidations.Load() != 1 {
		t.Fatalf("restore, unknown B or fresh C diverged: current=%+v (%v), B=%+v, C=%+v", current, err, after, c)
	}
	assertCount(t, db, "SELECT count(*) FROM cloud_publication_requests", 3)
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
	later, err := store.accept(t.Context(), t.Context(), Application{Namespace: namespace}, testissuer.OwnerEmail, publishSelection{selectedRevisionID: revision})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.recordDispatch(t.Context(), later, EngineIdentity{PodUID: "publication-fixture", InstanceID: jvmOne}); err != nil {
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
	if _, err := lockApplication(t.Context(), gate, namespace); err != nil {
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
		store: store, observer: observer, controller: controller, admissions: &applicationAdmissions{}}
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
