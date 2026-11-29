package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func callOperationsLog(ctx context.Context, base, namespace, bearer string) stageHTTPResult {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+createApplicationPath+"/"+namespace+"/operations-log", nil)
	if err != nil {
		return stageHTTPResult{err: err}
	}
	request.Header.Set("Authorization", bearer)
	return sendStage(http.DefaultClient, request)
}

func readOperationsLog(t *testing.T, ctx context.Context, base, namespace, bearer string) []operationLogEntry {
	t.Helper()
	result := callOperationsLog(ctx, base, namespace, bearer)
	reviewedPublicationResponse(result).want(t, http.StatusOK)
	var body struct{ Entries []operationLogEntry }
	if err := json.Unmarshal(result.body, &body); err != nil || body.Entries == nil {
		t.Fatalf("invalid operations history: %v", err)
	}
	return body.Entries
}

func publicationLogEntries(entries []operationLogEntry, requestID string) []operationLogEntry {
	var matches []operationLogEntry
	for _, entry := range entries {
		if entry.RequestID == requestID {
			matches = append(matches, entry)
		}
	}
	return matches
}

func checkPublicationLogEntries(t *testing.T, entries []operationLogEntry, receipt publicationReceipt, terminal publicationStatus) {
	t.Helper()
	count := 1
	if terminal != "" {
		count++
	}
	if len(entries) != count {
		t.Fatalf("operation %s has %d entries, want %d", receipt.RequestID, len(entries), count)
	}
	for index, entry := range entries {
		event, status := "accepted", publicationStatus("")
		if index == 1 {
			event, status = "outcome", terminal
		}
		if entry.Actor != testissuer.OwnerEmail || entry.At.IsZero() || entry.Action != receipt.Operation ||
			entry.RequestID != receipt.RequestID || entry.TargetVersion != receipt.TargetVersion || entry.Event != event || entry.Status != status {
			t.Fatalf("unexpected %s entry: %+v", event, entry)
		}
	}
	if terminal == publicationSucceeded && (receipt.ConfirmedAt == nil || !entries[1].At.Equal(*receipt.ConfirmedAt)) {
		t.Fatal("succeeded outcome time disagrees with the durable confirmation")
	}
}

func serveOperationsLogFixture(t *testing.T, ctx context.Context, backend *Backend, settings cloudconfig.Postgres,
	packs, logs string, issuer *restIssuer, logger *slog.Logger,
) (string, func()) {
	t.Helper()
	address, stop := serveFixture(t, ctx, backend, settings, StartupDependencies{
		IssuerTransport: issuer.server.Client().Transport, PackRoot: packs, ApplicationLogRoot: logs,
	}, logger, issuer.url)
	waitForStatus(t, ctx, address, http.StatusOK)
	return strings.TrimSuffix(address, ReadinessPath), stop
}

func TestApplicationOperationsLogIntegration(t *testing.T) {
	t.Run("committed actions in append order", func(t *testing.T) {
		fixture, observed := startRestartFixture(t, "operations_log")
		ctx, namespace := fixture.ctx, fixture.namespace
		read := func() []operationLogEntry { return readOperationsLog(t, ctx, fixture.base, namespace, fixture.owner) }
		if len(read()) != 0 {
			t.Fatal("new application has operations history")
		}
		state := stateOf(t, fixture.backend)
		logPath := filepath.Join(state.operationsLog.root, operationLogFilename(namespace))
		state.staging.store = stageWaitStore{state.staging.store}
		attached := make(chan struct{}, 1)
		handler := fixture.backend.servingHandler()
		waiter := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
			handler.ServeHTTP(w, req.WithContext(&stageWaitContext{Context: req.Context(), attached: attached}))
		}))
		defer waiter.Close()

		pack := func(label string) []byte {
			return stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", label})
		}
		aPack := pack("first")
		first := startReviewedRequest(fixture.upload(aPack))
		validation := fixture.next(t, "/internal/v1/validate", aPack)
		duplicate := startReviewedRequest(stageRequest(ctx, stageURL(waiter.URL, namespace), fixture.owner, bytes.NewReader(aPack)))
		awaitSignal(t, attached)
		validation.reply <- reviewedPackReply{200, invalidEngineReport}
		a := readStageResponse(t, first).revision(t, "completed")
		reused := readStageResponse(t, duplicate).revision(t, "completed")
		if a.RevisionID != reused.RevisionID || a.Validation.EngineReport.Valid || reused.Validation.EngineReport.Valid {
			t.Fatal("identical uploads did not share the committed invalid revision")
		}
		sendStage(http.DefaultClient, fixture.upload(aPack)).revision(t, "completed")
		reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.upload([]byte("invalid ZIP")))).want(t, http.StatusBadRequest)
		aSaved := fixture.revision(t, a.RevisionID)
		entries := read()
		wantPush := operationLogEntry{
			Actor: aSaved.Actor, At: aSaved.StagedAt.UTC(), Action: "push", StagedRevisionID: a.RevisionID,
		}
		if !slices.Equal(entries, []operationLogEntry{wantPush}) || len(fixture.exchanges) != 0 {
			t.Fatalf("duplicate or rejected Stage added history: %+v", entries)
		}
		validate := startReviewedRequest(fixture.explicit(ctx, namespace, a.RevisionID))
		fixture.next(t, "/internal/v1/validate", aPack).reply <- reviewedPackReply{200, validEngineReport}
		readStageResponse(t, validate).revision(t, "completed")
		if !slices.Equal(read(), entries) {
			t.Fatal("explicit validation added a push event")
		}

		bPack := pack("published")
		b := fixture.stage(t, bPack, validEngineReport).revision(t, "completed")
		published := publishRetainedFixturePack(t, fixture, b.RevisionID, bPack, http.StatusNoContent)
		observed.Store(&restartObservation{published.TargetVersion, "original"})
		reviewedPublicationResponse(sendStage(http.DefaultClient, fixture.publish(b.RevisionID, ""))).
			want(t, 200, "already_published")
		restart := startReviewedRequest(restartRequest(fixture))
		exchange := fixture.next(t, "/internal/v1/publish", bPack)
		observed.Store(&restartObservation{published.TargetVersion, "replacement"})
		exchange.reply <- reviewedPackReply{http.StatusNoContent, ""}
		restarted := reviewedPublicationResponse(readStageResponse(t, restart)).
			operationReceipt(t, http.StatusOK, publicationSucceeded, publicationOperationRestart)
		if restarted.TargetVersion != published.TargetVersion {
			t.Fatal("Restart changed the target version")
		}
		store := state.publications.store
		intent := publicationIntent{key: revisionKey{namespace: namespace}, receipt: published}
		if _, err := store.record(ctx, intent, publicationOutcome{status: publicationSucceeded, confirmedAt: time.Now()}); err != nil {
			t.Fatal(err)
		}

		toggle := func(body string) {
			t.Helper()
			first := fixture.request(ctx, namespace, "/settings/requests", body)
			second := fixture.request(ctx, namespace, "/settings/requests", body)
			first.Method, second.Method = http.MethodPut, http.MethodPut
			one, two := startReviewedRequest(first), startReviewedRequest(second)
			reviewedPublicationResponse(readStageResponse(t, one)).want(t, 204)
			reviewedPublicationResponse(readStageResponse(t, two)).want(t, 204)
		}
		toggle(`{"requestsEnabled":false}`)
		toggle(`{"requestsEnabled":true}`)
		const valueOne, valueTwo = "synthetic-private-first-value", "synthetic-private-next-value"
		fixture.set(t, "/variables", `{"name":"region","value":"`+valueOne+`"}`)
		fixture.set(t, "/variables", `{"name":"region","value":"`+valueTwo+`"}`)
		for range 2 {
			request, err := http.NewRequestWithContext(ctx, http.MethodDelete,
				fixture.base+createApplicationPath+"/"+namespace+"/variables?name=region", nil)
			if err != nil {
				t.Fatal(err)
			}
			request.Header.Set("Authorization", fixture.owner)
			reviewedPublicationResponse(sendStage(http.DefaultClient, request)).want(t, http.StatusNoContent)
		}
		rejected := settingRequest(t, ctx, fixture.base, namespace, fixture.foreign, "/settings/requests", `{"requestsEnabled":false}`)
		rejected.want(t, 404)
		stopPackFixturePlacement(t, fixture)
		unavailable := sendStage(http.DefaultClient, fixture.upload(pack("offline"))).revision(t, "unavailable")

		result := callOperationsLog(ctx, fixture.base, namespace, fixture.owner)
		reviewedPublicationResponse(result).want(t, 200)
		entries = read()
		wantedActions := []string{"push", "push", "publish", "publish", "restart", "restart",
			"requests_disabled", "requests_enabled", "variable_set", "variable_replace", "variable_remove", "push"}
		if len(entries) != len(wantedActions) {
			t.Fatalf("operations count = %d, want %d", len(entries), len(wantedActions))
		}
		for index, entry := range entries {
			if entry.Action != wantedActions[index] || entry.Actor != testissuer.OwnerEmail || entry.At.IsZero() {
				t.Fatalf("entry %d has wrong append order or common fields: %+v", index, entry)
			}
		}
		if entries[1].StagedRevisionID != b.RevisionID || entries[len(entries)-1].StagedRevisionID != unavailable.RevisionID {
			t.Fatal("push events lost committed revision identity")
		}
		for _, receipt := range []publicationReceipt{published, restarted} {
			events := publicationLogEntries(entries, receipt.RequestID)
			checkPublicationLogEntries(t, events, receipt, publicationSucceeded)
			var acceptedAt time.Time
			if err := fixture.db.QueryRowContext(ctx, "SELECT accepted_at FROM cloud_publication_requests WHERE namespace=$1 AND request_id=$2",
				namespace, receipt.RequestID).Scan(&acceptedAt); err != nil || !acceptedAt.Equal(events[0].At) {
				t.Fatalf("accepted event does not match receipt acceptance: %v", err)
			}
		}
		raw, err := os.ReadFile(logPath)
		if err != nil || bytes.Contains(raw, []byte(valueOne)) || bytes.Contains(raw, []byte(valueTwo)) ||
			bytes.Contains(result.body, []byte(valueOne)) || bytes.Contains(result.body, []byte(valueTwo)) {
			t.Fatalf("could not verify private values are absent from audit data: %v", err)
		}
		var wire struct{ Entries []map[string]json.RawMessage }
		if err := json.Unmarshal(result.body, &wire); err != nil {
			t.Fatal(err)
		}
		assertVariableLogFields(t, wire.Entries[8:11])
		lines := bytes.Split(bytes.TrimSuffix(raw, []byte("\n")), []byte("\n"))
		var rawVariableEvents []map[string]json.RawMessage
		for _, line := range lines[8:11] {
			var entry map[string]json.RawMessage
			if err := json.Unmarshal(line, &entry); err != nil {
				t.Fatal(err)
			}
			rawVariableEvents = append(rawVariableEvents, entry)
		}
		assertVariableLogFields(t, rawVariableEvents)

		inaccessible := callOperationsLog(ctx, fixture.base, namespace, fixture.foreign)
		absent := callOperationsLog(ctx, fixture.base, "u1-absent", fixture.owner)
		reviewedPublicationResponse(inaccessible).want(t, 404)
		reviewedPublicationResponse(absent).want(t, 404)
		if !bytes.Equal(inaccessible.body, absent.body) {
			t.Fatal("foreign and absent history reads differ")
		}
		other := createStageApplication(t, ctx, fixture.base, fixture.owner, "other")
		settingRequest(t, ctx, fixture.base, other, fixture.owner, "/settings/requests", `{"requestsEnabled":false}`).want(t, 204)
		if otherEntries := readOperationsLog(t, ctx, fixture.base, other, fixture.owner); len(otherEntries) != 1 ||
			otherEntries[0].Action != "requests_disabled" || !slices.Equal(read(), entries) {
			t.Fatal("the application logs are not isolated")
		}

		tx, err := fixture.db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		if err := lockPublicationApplication(ctx, tx, namespace); err != nil {
			t.Fatal(err)
		}
		if protected, err := packDigestProtected(ctx, tx, namespace, aSaved.Digest); err != nil || protected {
			t.Fatalf("old fixture pack unexpectedly protected: %v, %v", protected, err)
		}
		if err := os.Remove(filepath.Join(fixture.root, namespace, packFilename(aSaved.Digest))); err != nil {
			t.Fatal(err)
		}
		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}
		expectPackReadError(t, retainedPackGET(fixture, namespace, fixture.owner, packDownloadQuery("stagedRevisionId", a.RevisionID)), 404)
		fixture.stop()
		base, _ := serveOperationsLogFixture(t, ctx, New(), fixture.config, fixture.root, state.operationsLog.root, fixture.issuer, slog.New(slog.DiscardHandler))
		if reopened := readOperationsLog(t, ctx, base, namespace, fixture.owner); !slices.Equal(reopened, entries) {
			t.Fatal("pack removal or Go restart changed operations history")
		}
	})

	t.Run("append failure preserves operation and receipt", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
		defer cancel()
		settings := postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, "operations_log_error")
		packs, logs, issuer := t.TempDir(), t.TempDir(), newRESTIssuer(t)
		var recorded operationsLogWarnings
		base, _ := serveOperationsLogFixture(t, ctx, New(), settings, packs, logs, issuer, slog.New(slog.NewJSONHandler(&recorded, nil)))
		owner := issuer.bearer(t, testissuer.OwnerEmail)
		namespace := createStageApplication(t, ctx, base, owner, "unwritable")
		if err := os.Mkdir(filepath.Join(logs, operationLogFilename(namespace)), 0700); err != nil {
			t.Fatal(err)
		}
		pack := stageArchive(t, namespace, "loomspan: {}\n", stageEntry{"asset", "offline"})
		staged := sendStage(http.DefaultClient, stageRequest(ctx, stageURL(base, namespace), owner, bytes.NewReader(pack))).revision(t, "unavailable")
		settingRequest(t, ctx, base, namespace, owner, "/settings/requests", `{"requestsEnabled":false}`).want(t, 204)
		if status := readLifecycleStatus(t, ctx, base, namespace, owner); status.RequestsEnabled {
			t.Fatal("failed append changed the committed settings")
		}
		receipt := publicationCall(ctx, http.MethodPost, base, namespace, owner, staged.RevisionID).
			receipt(t, http.StatusServiceUnavailable, publicationFailed)
		read := publicationCall(ctx, http.MethodGet, base, namespace, owner, receipt.RequestID).
			receipt(t, http.StatusOK, publicationFailed)
		if read.RequestID != receipt.RequestID || read.TargetVersion != receipt.TargetVersion ||
			read.Message == nil || receipt.Message == nil || *read.Message != *receipt.Message {
			t.Fatal("failed append changed the authorized receipt")
		}
		wantWarnings := []string{"push", "requests_disabled", "publish", "publish"}
		if got := recorded.actions(t, namespace); !slices.Equal(got, wantWarnings) {
			t.Fatalf("operator append warnings = %v, want %v", got, wantWarnings)
		}
		unreadable := callOperationsLog(ctx, base, namespace, owner)
		assertMessage(t, unreadable.status, unreadable.header.Get("Content-Type"), unreadable.body, http.StatusServiceUnavailable)
		other := createStageApplication(t, ctx, base, owner, "healthy")
		settingRequest(t, ctx, base, other, owner, "/settings/requests", `{"requestsEnabled":false}`).want(t, 204)
		if entries := readOperationsLog(t, ctx, base, other, owner); len(entries) != 1 || entries[0].Action != "requests_disabled" {
			t.Fatal("append failure leaked to another application's log")
		}
	})
}

func assertVariableLogFields(t *testing.T, entries []map[string]json.RawMessage) {
	t.Helper()
	for _, fields := range entries {
		if len(fields) != 4 || fields["actor"] == nil || fields["at"] == nil || fields["action"] == nil ||
			string(fields["name"]) != `"region"` {
			t.Fatalf("variable history fields = %v", fields)
		}
	}
}

type operationsLogWarnings struct {
	mu   sync.Mutex
	data bytes.Buffer
}

func (log *operationsLogWarnings) Write(data []byte) (int, error) {
	log.mu.Lock()
	defer log.mu.Unlock()
	return log.data.Write(data)
}

func (log *operationsLogWarnings) actions(t *testing.T, namespace string) []string {
	t.Helper()
	log.mu.Lock()
	defer log.mu.Unlock()
	var actions []string
	for _, line := range bytes.Split(bytes.TrimSpace(log.data.Bytes()), []byte("\n")) {
		var fields struct {
			Message   string `json:"msg"`
			Level     string `json:"level"`
			Namespace string `json:"namespace"`
			Operation string `json:"operation"`
			Error     string `json:"error"`
		}
		if err := json.Unmarshal(line, &fields); err != nil {
			t.Fatal(err)
		}
		if fields.Message != "Could not append application operations log" {
			continue
		}
		if fields.Namespace != namespace || fields.Error == "" || fields.Level != "WARN" {
			t.Fatal("append warning omitted the namespace, error or level")
		}
		actions = append(actions, fields.Operation)
	}
	return actions
}
