package cloudbackend

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type historyFixtureView struct {
	Staged []struct {
		RevisionID string          `json:"stagedRevisionId"`
		StagedBy   string          `json:"stagedBy"`
		StagedAt   time.Time       `json:"stagedAt"`
		Current    bool            `json:"current"`
		Validation json.RawMessage `json:"validation"`
	} `json:"staged"`
	Published []retainedPublishedPack `json:"published"`
}

func retainedPackGET(fixture reviewedPackFixture, namespace, bearer, suffix string) stageHTTPResult {
	request, err := http.NewRequestWithContext(fixture.ctx, http.MethodGet,
		fixture.base+createApplicationPath+"/"+namespace+"/packs"+suffix, nil)
	if err != nil {
		return stageHTTPResult{err: err}
	}
	request.Header.Set("Authorization", bearer)
	return sendStage(http.DefaultClient, request)
}

func readRetainedHistory(t *testing.T, fixture reviewedPackFixture, query string) historyFixtureView {
	t.Helper()
	result := retainedPackGET(fixture, fixture.namespace, fixture.owner, query)
	reviewedPublicationResponse(result).want(t, http.StatusOK)
	var history historyFixtureView
	if err := json.Unmarshal(result.body, &history); err != nil || history.Staged == nil || history.Published == nil {
		t.Fatalf("invalid retained history %s: %v", result.body, err)
	}
	return history
}

func packDownloadQuery(key, id string) string {
	return "/download?" + url.Values{key: {id}}.Encode()
}

func verifyPackDownload(t *testing.T, fixture reviewedPackFixture, key, id string, expected []byte) []byte {
	t.Helper()
	result := retainedPackGET(fixture, fixture.namespace, fixture.owner, packDownloadQuery(key, id))
	if result.err != nil || result.status != http.StatusOK {
		t.Fatalf("download of %s failed with status %d: %s %v", key, result.status, result.body, result.err)
	}
	digest := sha256.Sum256(expected)
	if result.header.Get("Content-Type") != "application/zip" ||
		result.header.Get("Cache-Control") != "no-store" ||
		result.header.Get("X-Content-SHA256") != hex.EncodeToString(digest[:]) ||
		!bytes.Equal(result.body, expected) {
		t.Fatalf("download of %s changed the original bytes or metadata", key)
	}
	return result.body
}

func expectPackReadError(t *testing.T, result stageHTTPResult, status int) {
	t.Helper()
	if result.err != nil {
		t.Fatal(result.err)
	}
	assertMessage(t, result.status, result.header.Get("Content-Type"), result.body, status)
	if result.header.Get("X-Content-SHA256") != "" {
		t.Fatal("failed pack read returned a ZIP digest")
	}
}

func publishRetainedFixturePack(t *testing.T, fixture reviewedPackFixture, revision string, data []byte, status int) publicationReceipt {
	t.Helper()
	request := startReviewedRequest(fixture.publish(revision, ""))
	fixture.next(t, "/internal/v1/validate", data).reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	dispatched := fixture.next(t, "/internal/v1/publish", data)
	dispatched.reply <- reviewedPackReply{status, ""}
	receipt := reviewedPublicationResponse(readStageResponse(t, request))
	published := publicationSucceeded
	httpStatus := http.StatusOK
	if status == 0 {
		published, httpStatus = publicationUnconfirmed, http.StatusAccepted
	}
	result := receipt.receipt(t, httpStatus, published)
	if result.TargetVersion != dispatched.metadata.PublicationVersion {
		t.Fatalf("Publish returned %q, Java received %q", result.TargetVersion, dispatched.metadata.PublicationVersion)
	}
	return result
}

func stopPackFixturePlacement(t *testing.T, fixture reviewedPackFixture) {
	t.Helper()
	fixture.source.update(t, false)
	eventually(t, "offline pack fixture", func() bool {
		_, ok := fixture.backend.PlacementTarget()
		return !ok
	})
}

func storedPackModTime(t *testing.T, path string) time.Time {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	return info.ModTime()
}

func TestRetainedPackHistoryIntegration(t *testing.T) {
	var serving atomic.Pointer[string]
	fixture := startReviewedPackFixtureWithObservation(t, "retained_history", func() string {
		if snapshot := serving.Load(); snapshot != nil {
			return *snapshot
		}
		return "[]"
	})
	setServing := func(versions map[string]string) {
		t.Helper()
		rows := make([]applicationclient.NamespacePublication, 0, len(versions))
		for ns, version := range versions {
			rows = append(rows, applicationclient.NamespacePublication{Namespace: ns, PublicationVersion: &version,
				GenerationID: "fixture-generation", TracePersistencePolicy: "ONERROR", MissionTimeout: "60s"})
		}
		data, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		snapshot := string(data)
		serving.Store(&snapshot)
	}
	ctx, namespace := fixture.ctx, fixture.namespace
	if empty := readRetainedHistory(t, fixture, ""); len(empty.Staged) != 0 || len(empty.Published) != 0 {
		t.Fatalf("new application history = %+v", empty)
	}
	fromLabel := func(label string) []byte {
		return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
	}
	oldBytes := fromLabel("old")
	old := fixture.stage(t, oldBytes, validEngineReport).revision(t, "completed")
	const oldVersion = "original-old-version"
	setServing(map[string]string{namespace: oldVersion})
	seedConfirmedPublication(t, fixture.db, namespace, old.RevisionID, oldVersion)

	aData := fromLabel("")
	aData = fromLabel(strings.Repeat("a", publicationpack.MaxZIPBytes-len(aData)))
	if len(aData) != publicationpack.MaxZIPBytes {
		t.Fatal("expected an exact maximum-size ZIP fixture")
	}
	a := fixture.stage(t, aData, invalidEngineReport).revision(t, "completed")
	aReceipt := publishRetainedFixturePack(t, fixture, a.RevisionID, aData, http.StatusNoContent)
	setServing(map[string]string{namespace: aReceipt.TargetVersion})
	const stager = "original-stager@example.test"
	const publisher = "original-publisher@example.test"
	sqlExec(t, fixture.db, "UPDATE cloud_staged_revisions SET staged_by=$3 WHERE namespace=$1 AND revision_id=$2", namespace, a.RevisionID, stager)
	sqlExec(t, fixture.db, "UPDATE cloud_publication_requests SET actor=$3 WHERE namespace=$1 AND request_id=$2", namespace, aReceipt.RequestID, publisher)
	aSaved := fixture.revision(t, a.RevisionID)
	aFile := filepath.Join(fixture.root, namespace, packFilename(aSaved.Digest))
	aFileTime := storedPackModTime(t, aFile)

	stopPackFixturePlacement(t, fixture)
	recheck := sendStage(http.DefaultClient, fixture.explicit(ctx, namespace, a.RevisionID))
	reviewedPublicationResponse(recheck).want(t, http.StatusOK, `"status":"unavailable"`)
	bData := fromLabel("B")
	b := sendStage(http.DefaultClient, fixture.upload(bData)).revision(t, "unavailable")
	store := stateOf(t, fixture.backend).publications.store.(postgresPublicationStore)
	// A pending Publish has a selector of its own, but it has no confirmed version to download.
	pending, err := store.accept(ctx, namespace, testissuer.OwnerEmail, publishSelection{selectedRevisionID: b.RevisionID})
	if err != nil {
		t.Fatal(err)
	}
	expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.owner,
		packDownloadQuery("publicationVersion", pending.receipt.TargetVersion)), http.StatusNotFound)
	completed := readRetainedHistory(t, fixture, "?includeValidation=true")
	if len(completed.Staged) != 3 || len(completed.Published) != 2 {
		t.Fatalf("offline history = %+v", completed)
	}
	bEntry, aEntry := completed.Staged[0], completed.Staged[1]
	if bEntry.RevisionID != b.RevisionID || !bEntry.Current || string(bEntry.Validation) != "null" ||
		aEntry.RevisionID != a.RevisionID || aEntry.Current || aEntry.StagedBy != stager ||
		!aEntry.StagedAt.Equal(aSaved.StagedAt) {
		t.Fatalf("offline staged metadata = %+v", completed.Staged)
	}
	var advice stageValidation
	if err := json.Unmarshal(aEntry.Validation, &advice); err != nil || advice.Status != "completed" ||
		advice.CompletedAt == nil || !advice.CompletedAt.Equal(*aSaved.CheckedAt) ||
		!reflect.DeepEqual(advice.CompletedValidation, aSaved.Report) {
		t.Fatalf("offline validation = %s, %v", aEntry.Validation, err)
	}
	origin := completed.Published[0]
	if !origin.Current || origin.Version != aReceipt.TargetVersion || origin.PublishedBy != publisher ||
		!origin.FirstConfirmedAt.Equal(*aReceipt.ConfirmedAt) || completed.Published[1].Current ||
		completed.Published[1].Version != oldVersion {
		t.Fatalf("offline published metadata = %+v", completed.Published)
	}
	for _, query := range []string{"", "?includeValidation=false"} {
		for _, entry := range readRetainedHistory(t, fixture, query).Staged {
			if entry.Validation != nil {
				t.Fatal("history included validation without a true option")
			}
		}
	}
	restart, err := store.acceptRestart(ctx, namespace, testissuer.OwnerEmail)
	if err != nil {
		t.Fatal(err)
	}
	generation := "original-generation"
	identity := EngineIdentity{PodUID: "stage-fixture", InstanceID: jvmOne}
	if err := store.recordDispatch(ctx, restart, publicationDispatch{identity: identity, preRestartGeneration: &generation}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.record(ctx, restart, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
	restartRead := publicationCall(ctx, http.MethodGet, fixture.base, namespace, fixture.owner, restart.receipt.RequestID)
	restartRead.want(t, http.StatusOK, `"operation":"restart"`, `"status":"succeeded"`)
	afterRestart := readRetainedHistory(t, fixture, "").Published
	if len(afterRestart) != 2 || afterRestart[0] != origin {
		t.Fatalf("same-version Restart changed the original published entry: %+v", afterRestart)
	}
	verifyPackDownload(t, fixture, "stagedRevisionId", a.RevisionID, aData)
	verifyPackDownload(t, fixture, "publicationVersion", aReceipt.TargetVersion, aData)
	if !storedPackModTime(t, aFile).Equal(aFileTime) {
		t.Fatal("pack history or download changed the stored upload timestamp")
	}

	other := createStageApplication(t, ctx, fixture.base, fixture.owner, "other")
	otherData := stageArchive(t, other, "loomspan: {}\n")
	otherUpload := stageRequest(ctx, stageURL(fixture.base, other), fixture.owner, bytes.NewReader(otherData))
	otherStaged := sendStage(http.DefaultClient, otherUpload).revision(t, "unavailable")
	seedConfirmedPublication(t, fixture.db, other, otherStaged.RevisionID, "another-version")
	setServing(map[string]string{namespace: aReceipt.TargetVersion, other: "another-version"})
	for _, item := range []struct{ kind, id string }{
		{"stagedRevisionId", otherStaged.RevisionID}, {"publicationVersion", "another-version"},
		{"stagedRevisionId", aReceipt.TargetVersion}, {"publicationVersion", a.RevisionID},
		{"stagedRevisionId", " " + a.RevisionID}, {"publicationVersion", aReceipt.TargetVersion + " "},
		{"stagedRevisionId", "\x00"}, {"publicationVersion", "\x00"},
		{"stagedRevisionId", "\xff"}, {"publicationVersion", "\xff"},
		{"stagedRevisionId", "../" + a.RevisionID}, {"publicationVersion", "../" + aReceipt.TargetVersion},
	} {
		expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.owner, packDownloadQuery(item.kind, item.id)), http.StatusNotFound)
	}
	foreign := retainedPackGET(fixture, namespace, fixture.foreign, packDownloadQuery("stagedRevisionId", a.RevisionID))
	missing := retainedPackGET(fixture, "u1-missing", fixture.owner, packDownloadQuery("stagedRevisionId", a.RevisionID))
	expectPackReadError(t, foreign, http.StatusNotFound)
	expectPackReadError(t, missing, http.StatusNotFound)
	if !bytes.Equal(foreign.body, missing.body) {
		t.Fatal("foreign download discloses that the application exists")
	}
	expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.foreign, ""), http.StatusNotFound)

	// Read a historical digest and then remove it through the normal protection predicate.
	// History reads cannot create a hold.
	verifyPackDownload(t, fixture, "publicationVersion", oldVersion, oldBytes)
	oldDigest := sha256.Sum256(oldBytes)
	oldPath := filepath.Join(fixture.root, namespace, packFilename(oldDigest))
	tx, err := fixture.db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
		t.Fatal(err)
	}
	if protected, err := packDigestProtected(ctx, tx, namespace, oldDigest); err != nil || protected {
		t.Fatalf("offline read affected historical ZIP protection: %v, %v", protected, err)
	}
	if err := os.Remove(oldPath); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	for _, status := range []string{"absent", "nonregular", "digest mismatch"} {
		t.Run(status, func(t *testing.T) {
			switch status {
			case "nonregular":
				if err := os.Mkdir(oldPath, 0700); err != nil {
					t.Fatal(err)
				}
			case "digest mismatch":
				if err := os.WriteFile(oldPath, []byte("different bytes"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if status != "absent" {
				t.Cleanup(func() {
					if err := os.Remove(oldPath); err != nil {
						t.Error(err)
					}
				})
			}
			history := readRetainedHistory(t, fixture, "")
			if len(history.Staged) != 2 || len(history.Published) != 1 || history.Published[0] != origin {
				t.Fatalf("unavailable ZIP remained in history: %+v", history)
			}
			expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.owner, packDownloadQuery("stagedRevisionId", old.RevisionID)), http.StatusNotFound)
			expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.owner, packDownloadQuery("publicationVersion", oldVersion)), http.StatusNotFound)
		})
	}
	t.Run("unavailable pack mount", func(t *testing.T) {
		moved := fixture.root + "-temporarily-moved"
		if err := os.Rename(fixture.root, moved); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := os.Rename(moved, fixture.root); err != nil {
				t.Error(err)
			}
		})
		for _, suffix := range []string{"", packDownloadQuery("publicationVersion", aReceipt.TargetVersion)} {
			failure := retainedPackGET(fixture, namespace, fixture.owner, suffix)
			expectPackReadError(t, failure, http.StatusServiceUnavailable)
			if bytes.Contains(failure.body, []byte(fixture.root)) {
				t.Fatal("storage error disclosed a local path")
			}
		}
	})
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Deleting' WHERE namespace=$1", namespace)
	if history := readRetainedHistory(t, fixture, ""); len(history.Published) != 1 {
		t.Fatal("retained Manager read failed during deletion")
	}
	verifyPackDownload(t, fixture, "publicationVersion", aReceipt.TargetVersion, aData)
	sqlExec(t, fixture.db, "UPDATE cloud_applications SET lifecycle_state='Active' WHERE namespace=$1", namespace)
	if count := len(fixture.exchanges); count != 0 {
		t.Fatalf("offline operations caused %d engine exchanges", count)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests WHERE namespace='u1-sales'", 4)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_staged_revisions WHERE namespace='u1-sales'", 3)

	fixture.source.update(t, true)
	waitStagePlacement(t, fixture.backend)
	bReceipt := publishRetainedFixturePack(t, fixture, b.RevisionID, bData, http.StatusNoContent)
	setServing(map[string]string{namespace: bReceipt.TargetVersion, other: "another-version"})
	bHistory := readRetainedHistory(t, fixture, "").Published
	if len(bHistory) != 2 || !bHistory[0].Current || bHistory[0].Version != bReceipt.TargetVersion {
		t.Fatalf("second version did not become durably current: %+v", bHistory)
	}
	stopPackFixturePlacement(t, fixture)
	downloaded := verifyPackDownload(t, fixture, "publicationVersion", aReceipt.TargetVersion, aData)
	fixture.source.update(t, true)
	waitStagePlacement(t, fixture.backend)
	nextA := fixture.stage(t, downloaded, validEngineReport).revision(t, "completed")
	nextReceipt := publishRetainedFixturePack(t, fixture, nextA.RevisionID, downloaded, http.StatusNoContent)
	if nextA.RevisionID == a.RevisionID || nextReceipt.TargetVersion == aReceipt.TargetVersion ||
		fixture.revision(t, nextA.RevisionID).Digest != aSaved.Digest ||
		!storedPackModTime(t, aFile).Equal(aFileTime) {
		t.Fatal("rollback did not create new selectors over the original physical ZIP")
	}
	final := readRetainedHistory(t, fixture, "")
	if len(final.Staged) != 3 || len(final.Published) != 3 ||
		final.Staged[0].RevisionID != nextA.RevisionID || !final.Staged[0].Current ||
		final.Published[0].Version != nextReceipt.TargetVersion || !final.Published[0].Current ||
		final.Published[2].Version != origin.Version || final.Published[2].Current ||
		final.Published[2].PublishedBy != origin.PublishedBy || !final.Published[2].FirstConfirmedAt.Equal(origin.FirstConfirmedAt) {
		t.Fatalf("rollback changed original history or current flags: %+v", final)
	}
	verifyPackDownload(t, fixture, "stagedRevisionId", a.RevisionID, aData)
	verifyPackDownload(t, fixture, "publicationVersion", aReceipt.TargetVersion, aData)
}

func TestRetainedPackLateConfirmationIntegration(t *testing.T) {
	var observedVersion atomic.Pointer[string]
	fixture := startReviewedPackFixtureWithObservation(t, "retained_late", func() string {
		if version := observedVersion.Load(); version != nil {
			return fmt.Sprintf(`[{"namespace":%q,"generationId":"installed","publicationVersion":%q,"tracePersistencePolicy":"ONERROR","missionTimeout":"60s"}]`,
				stageNamespace, *version)
		}
		return "[]"
	})
	ops := stateOf(t, fixture.backend).publications
	exchange := ops.exchange
	var ambiguous atomic.Int32
	ops.exchange = func(intent publicationIntent) (publicationOutcome, applicationclient.PublishResult) {
		outcome, reply := exchange(intent)
		if reply.Disposition == applicationclient.PublishAmbiguous {
			ambiguous.Add(1)
			reply.ObservedAt = reply.ObservedAt.Add(-publicationDispatchHold)
		}
		return outcome, reply
	}
	data := func(label string) []byte {
		return stageArchive(t, fixture.namespace, "loomspan: {}\n", stageEntry{"asset", label})
	}
	aData, bData, cData := data("A"), data("B"), data("C")
	a := fixture.stage(t, aData, validEngineReport).revision(t, "completed")
	pending := startReviewedRequest(fixture.publish(a.RevisionID, ""))
	fixture.next(t, "/internal/v1/validate", aData).reply <- reviewedPackReply{http.StatusOK, validEngineReport}
	publish := fixture.next(t, "/internal/v1/publish", aData)
	read := func() []operationLogEntry {
		return readOperationsLog(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner)
	}
	pendingReceipt, err := (postgresPublicationStore{db: fixture.db}).latestReceipt(fixture.ctx, fixture.namespace)
	if err != nil || pendingReceipt.Status != publicationPending || pendingReceipt.TargetVersion != publish.metadata.PublicationVersion {
		t.Fatalf("unexpected persisted receipt while Java is pending: %+v, %v", pendingReceipt, err)
	}
	checkPublicationLogEntries(t, publicationLogEntries(read(), pendingReceipt.RequestID), pendingReceipt, "")
	publish.reply <- reviewedPackReply{}
	aReceipt := reviewedPublicationResponse(readStageResponse(t, pending)).receipt(t, http.StatusAccepted, publicationUnconfirmed)
	if aReceipt.RequestID != pendingReceipt.RequestID || aReceipt.TargetVersion != pendingReceipt.TargetVersion {
		t.Fatal("lost reply changed the pending receipt identity")
	}
	if ambiguous.Load() != 1 {
		t.Fatal("A's connection drop did not produce a real ambiguous engine result")
	}
	eventually(t, "lost reply recorded as unconfirmed", func() bool {
		result := publicationCall(fixture.ctx, http.MethodGet, fixture.base, fixture.namespace, fixture.owner, aReceipt.RequestID)
		var receipt publicationReceipt
		return result.err == nil && result.status == http.StatusOK && json.Unmarshal(result.body, &receipt) == nil &&
			receipt.Status == publicationUnconfirmed && receipt.TargetVersion == aReceipt.TargetVersion
	})
	if first := readRetainedHistory(t, fixture, ""); len(first.Published) != 0 {
		t.Fatal("an unconfirmed Publish appeared in retained versions")
	}
	checkPublicationLogEntries(t, publicationLogEntries(read(), aReceipt.RequestID), aReceipt, "")
	b := fixture.stage(t, bData, validEngineReport).revision(t, "completed")
	bReceipt := publishRetainedFixturePack(t, fixture, b.RevisionID, bData, http.StatusNoContent)
	c := fixture.stage(t, cData, validEngineReport).revision(t, "completed")
	cReceipt := publishRetainedFixturePack(t, fixture, c.RevisionID, cData, http.StatusNoContent)
	observedVersion.Store(&aReceipt.TargetVersion)
	var late publicationReceipt
	eventually(t, "authenticated same-JVM snapshot confirmed A after B and C", func() bool {
		result := publicationCall(fixture.ctx, http.MethodGet, fixture.base, fixture.namespace, fixture.owner, aReceipt.RequestID)
		return result.err == nil && result.status == http.StatusOK && json.Unmarshal(result.body, &late) == nil &&
			late.Status == publicationSucceeded && late.ConfirmedAt != nil
	})
	if late.RequestID != aReceipt.RequestID || late.TargetVersion != aReceipt.TargetVersion || !late.ConfirmedAt.After(*cReceipt.ConfirmedAt) {
		t.Fatalf("unexpected late receipt: %+v", late)
	}
	eventually(t, "late outcome appended", func() bool {
		return len(publicationLogEntries(read(), aReceipt.RequestID)) == 2
	})
	checkPublicationLogEntries(t, publicationLogEntries(read(), aReceipt.RequestID), late, publicationSucceeded)
	stopPackFixturePlacement(t, fixture)
	history := readRetainedHistory(t, fixture, "").Published
	if len(history) != 3 || history[0].Version != late.TargetVersion || history[0].Current ||
		history[0].PublishedBy != testissuer.OwnerEmail || !history[0].FirstConfirmedAt.Equal(*late.ConfirmedAt) ||
		history[1].Version != cReceipt.TargetVersion || !history[1].Current ||
		history[2].Version != bReceipt.TargetVersion || history[2].Current {
		t.Fatalf("late publication history = %+v", history)
	}
	verifyPackDownload(t, fixture, "publicationVersion", late.TargetVersion, aData)
	verifyPackDownload(t, fixture, "publicationVersion", bReceipt.TargetVersion, bData)
	verifyPackDownload(t, fixture, "publicationVersion", cReceipt.TargetVersion, cData)
	bStatus := publicationCall(fixture.ctx, http.MethodGet, fixture.base, fixture.namespace, fixture.owner, bReceipt.RequestID).
		receipt(t, http.StatusOK, publicationSucceeded)
	if bStatus.TargetVersion != bReceipt.TargetVersion || !bStatus.ConfirmedAt.Equal(*bReceipt.ConfirmedAt) ||
		ambiguous.Load() != 1 || len(fixture.exchanges) != 0 {
		t.Fatal("late A rewrote B or issued another exchange")
	}
}
