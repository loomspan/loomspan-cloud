package cloudbackend

import (
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

func newHistoryFixturePath(t *testing.T, root string) string {
	t.Helper()
	path := filepath.Join(root, "history.sqlite")
	if err := InitializeApplicationHistory(t.Context(), path); err != nil && !errors.Is(err, os.ErrExist) {
		t.Fatal(err)
	}
	return path
}

func historyFixture(t *testing.T, path string, clock func() time.Time) *applicationHistory {
	t.Helper()
	history, err := openApplicationHistory(t.Context(), path, slog.New(slog.DiscardHandler), clock)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { history.close() })
	return history
}

func historyFixtureApplication(t *testing.T, ctx context.Context, db *sql.DB, namespace string) Application {
	t.Helper()
	app, err := findApplication(ctx, db, namespace)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func historyFixturePayloads(t *testing.T, store *applicationHistory, kind historyKind, id string) []byte {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(), "SELECT payload FROM "+string(kind)+" WHERE application_id = ? ORDER BY id", id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var result []byte
	for rows.Next() {
		var payload []byte
		if err := rows.Scan(&payload); err != nil {
			t.Fatal(err)
		}
		result = append(append(result, payload...), '\n')
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return result
}

func historyFixtureDatabasePath(t *testing.T, store *applicationHistory) string {
	t.Helper()
	var seq int
	var name, file string
	if err := store.db.QueryRowContext(t.Context(), "PRAGMA database_list").Scan(&seq, &name, &file); err != nil {
		t.Fatal(err)
	}
	return file
}

func failFixtureOperationWrites(t *testing.T, root string) {
	t.Helper()
	store := historyFixture(t, filepath.Join(root, "history.sqlite"), nil)
	if _, err := store.db.ExecContext(t.Context(), "CREATE TRIGGER no_operation_writes BEFORE INSERT ON operations BEGIN SELECT RAISE(ABORT, 'fixture history write failure'); END"); err != nil {
		t.Fatal(err)
	}
}

func historyString(value string) *string { return &value }

func fixtureInvocationEntry(at time.Time, skill string) invocationLogEntry {
	return invocationLogEntry{
		At: at, Skill: skill, Arguments: json.RawMessage(`{}`), Files: []invocationLogFile{},
		Interface: invocationREST, Email: "history@example.test", RoutingDecision: invocationEngineSelected,
	}
}

func seedRetentionHistory(t *testing.T, store *applicationHistory, id string, times ...time.Time) {
	t.Helper()
	for _, at := range times {
		if err := store.recordInvocation(t.Context(), id, fixtureInvocationEntry(at, "expiry")); err != nil {
			t.Fatal(err)
		}
		if err := store.recordOperation(t.Context(), id, operationLogEntry{At: at, Action: "push"}); err != nil {
			t.Fatal(err)
		}
	}
}

func assertRetentionHistory(t *testing.T, store *applicationHistory, id string, times ...time.Time) {
	t.Helper()
	for _, kind := range []historyKind{invocationsHistory, operationsHistory} {
		assertRetentionHistoryKind(t, store, kind, id, times...)
	}
}

func assertRetentionHistoryKind(t *testing.T, store *applicationHistory, kind historyKind, id string, times ...time.Time) {
	t.Helper()
	rows, err := store.db.QueryContext(t.Context(),
		"SELECT event_time FROM "+string(kind)+" WHERE application_id = ? ORDER BY event_time", id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []int64
	for rows.Next() {
		var value int64
		if err := rows.Scan(&value); err != nil {
			t.Fatal(err)
		}
		got = append(got, value)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	want := make([]int64, len(times))
	for i, at := range times {
		want[i] = at.UnixNano()
	}
	if !slices.Equal(got, want) {
		t.Errorf("%s for %s has timestamps %v, want %v", kind, id, got, want)
	}
}

func TestApplicationHistoryPhysicalExpiry(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	const creation, other = "selected-creation", "other-creation"
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	cutoff := now.Add(-historyRetention)
	store := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time { return now })
	before, after, recent := cutoff.Add(-time.Nanosecond), cutoff.Add(time.Nanosecond), now.Add(-time.Hour)
	seedRetentionHistory(t, store, creation, before, cutoff, after, recent)
	seedRetentionHistory(t, store, other, before, cutoff, after, recent)

	precommit := make(chan struct{})
	release := make(chan struct{})
	expired := make(chan error, 1)
	go func() {
		expired <- store.expireBefore(ctx, creation, cutoff,
			func(ctx context.Context, commit func() error) error {
				close(precommit)
				select {
				case <-release:
					return commit()
				case <-ctx.Done():
					return ctx.Err()
				}
			})
	}()
	select {
	case <-precommit:
	case err := <-expired:
		t.Fatalf("expiry returned before reaching commit: %v", err)
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	// Separate reads see both original histories until the shared transaction commits.
	assertRetentionHistory(t, store, creation, before, cutoff, after, recent)
	entered := make(chan struct{}, 2)
	written := make(chan error, 2)
	go func() {
		entered <- struct{}{}
		written <- store.recordInvocation(ctx, creation, fixtureInvocationEntry(now, "concurrent"))
	}()
	go func() {
		entered <- struct{}{}
		written <- store.recordOperation(ctx, creation, operationLogEntry{At: now, Action: "push"})
	}()
	<-entered
	<-entered
	select {
	case err := <-written:
		t.Fatalf("writer returned while expiry held the writer gate: %v", err)
	default:
	}
	close(release)
	for _, finished := range []<-chan error{expired, written, written} {
		select {
		case err := <-finished:
			if err != nil {
				t.Fatal(err)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	assertRetentionHistory(t, store, creation, after, recent, now)
	assertRetentionHistory(t, store, other, before, cutoff, after, recent)
	if err := store.expireBefore(ctx, creation, cutoff, commitFixtureHistory); err != nil {
		t.Fatal(err)
	}
	assertRetentionHistory(t, store, creation, after, recent, now)
}

func commitFixtureHistory(_ context.Context, commit func() error) error { return commit() }

func TestApplicationHistoryExpiryRollback(t *testing.T) {
	store := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), nil)
	ctx := t.Context()
	cutoff := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	const id = "rollback-creation"
	recent := cutoff.Add(time.Hour)
	seedRetentionHistory(t, store, id, cutoff, recent)
	sqlExec(t, store.db, `CREATE TRIGGER no_operation_expiry BEFORE DELETE ON operations
		BEGIN SELECT RAISE(ABORT, 'fixture second DELETE failed'); END`)
	if err := store.expireBefore(ctx, id, cutoff, commitFixtureHistory); err == nil ||
		!strings.Contains(err.Error(), "fixture second DELETE failed") {
		t.Fatalf("expected the second delete to fail, got %v", err)
	}
	assertRetentionHistory(t, store, id, cutoff, recent)
	sqlExec(t, store.db, "DROP TRIGGER no_operation_expiry")
	if err := store.expireBefore(ctx, id, cutoff, commitFixtureHistory); err != nil {
		t.Fatal(err)
	}
	assertRetentionHistory(t, store, id, recent)
	if err := (&applicationHistory{}).expireBefore(ctx, id, cutoff, commitFixtureHistory); !errors.Is(err, errHistoryStorage) {
		t.Fatalf("unavailable history returned %v", err)
	}
}

func TestApplicationHistoryStoreSnapshotPaging(t *testing.T) {
	at := time.Now().UTC()
	now := at
	store := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), func() time.Time { return now })
	ctx := t.Context()
	const app, other = "creation-one", "creation-two"
	invoke := func(scope string, at time.Time, skill, email, marker string) {
		t.Helper()
		entry := fixtureInvocationEntry(at, skill)
		entry.Email = email
		entry.Arguments = json.RawMessage(fmt.Sprintf(`{"marker":%q}`, marker))
		if err := store.recordInvocation(ctx, scope, entry); err != nil {
			t.Fatal(err)
		}
	}
	operate := func(scope string, at time.Time, actor, action, marker string) {
		t.Helper()
		if err := store.recordOperation(ctx, scope, operationLogEntry{At: at, Actor: actor, Action: action, Name: marker, RequestID: "request", Status: publicationSucceeded}); err != nil {
			t.Fatal(err)
		}
	}
	begin, end := at.Add(-time.Hour).Format(time.RFC3339Nano), at.Add(time.Hour).Format(time.RFC3339Nano)
	bounds := historySearch{From: &begin, To: &end}
	invSearch := invocationSearch{historySearch: bounds, Skill: historyString("search"), Caller: historyString("history@example.test"), Interface: historyString("REST"), RoutingDecision: historyString(invocationEngineSelected)}
	opSearch := operationsSearch{historySearch: bounds, Actor: historyString(" HISTORY@EXAMPLE.TEST "), Action: historyString("push"), RequestID: historyString("request"), Status: historyString(string(publicationSucceeded))}
	for i := range 51 {
		marker := fmt.Sprint(i)
		invoke(app, at, "search", "history@example.test", marker)
		operate(app, at, "history@example.test", "push", marker)
	}
	invoke(app, at, "search", "different@example.test", "wrong caller")
	operate(app, at, "history@example.test", "restart", "wrong action")
	invoke(other, at, "search", "history@example.test", "wrong application")
	operate(other, at, "history@example.test", "push", "wrong application")
	invOne, err := store.invocationPage(ctx, app, invSearch)
	if err != nil || len(invOne.Entries) != 50 || invOne.NextCursor == nil {
		t.Fatalf("invocation first page count %d: %v", len(invOne.Entries), err)
	}
	opOne, err := store.operationsPage(ctx, app, opSearch)
	if err != nil || len(opOne.Entries) != 50 || opOne.NextCursor == nil {
		t.Fatalf("operations first page count %d: %v", len(opOne.Entries), err)
	}
	for i := range 50 {
		ordinal := fmt.Sprint(50 - i)
		if opOne.Entries[i].Name != ordinal || string(invOne.Entries[i].Arguments) != fmt.Sprintf(`{"marker":%q}`, ordinal) {
			t.Fatalf("wrong tie order at %d", i)
		}
	}
	for i, eventTime := range []time.Time{at, at.Add(-time.Nanosecond)} {
		marker := fmt.Sprintf("new-%d", i)
		invoke(app, eventTime, "search", "history@example.test", marker)
		operate(app, eventTime, "history@example.test", "push", marker)
	}
	invSearch.Cursor, opSearch.Cursor = invOne.NextCursor, opOne.NextCursor
	invTwo, err := store.invocationPage(ctx, app, invSearch)
	if err != nil || len(invTwo.Entries) != 1 || invTwo.NextCursor != nil || string(invTwo.Entries[0].Arguments) != `{"marker":"0"}` {
		t.Fatalf("invocation continuation = %+v, %v", invTwo, err)
	}
	opTwo, err := store.operationsPage(ctx, app, opSearch)
	if err != nil || len(opTwo.Entries) != 1 || opTwo.NextCursor != nil || opTwo.Entries[0].Name != "0" {
		t.Fatalf("operations continuation = %+v, %v", opTwo, err)
	}
	if _, err := store.operationsPage(ctx, other, opSearch); !errors.Is(err, errHistoryCursor) {
		t.Fatalf("cross-application cursor = %v", err)
	}
	mismatch := opSearch
	mismatch.Cursor = invOne.NextCursor
	if _, err := store.operationsPage(ctx, app, mismatch); !errors.Is(err, errHistoryCursor) {
		t.Fatalf("cross-kind cursor = %v", err)
	}
	mismatch = opSearch
	mismatch.Action = nil
	if _, err := store.operationsPage(ctx, app, mismatch); !errors.Is(err, errHistoryCursor) {
		t.Fatalf("cross-filter cursor = %v", err)
	}
	data, err := base64.RawURLEncoding.DecodeString(*opOne.NextCursor)
	if err != nil {
		t.Fatal(err)
	}
	data[len(data)-1] ^= 1
	tampered := base64.RawURLEncoding.EncodeToString(data)
	mismatch = opSearch
	mismatch.Cursor = &tampered
	if _, err := store.operationsPage(ctx, app, mismatch); !errors.Is(err, errHistoryCursor) {
		t.Fatalf("altered cursor = %v", err)
	}
	invSearch.Cursor, opSearch.Cursor = nil, nil
	freshInv, err := store.invocationPage(ctx, app, invSearch)
	if err != nil || len(freshInv.Entries) != 50 || string(freshInv.Entries[0].Arguments) != `{"marker":"new-0"}` {
		t.Fatalf("fresh invocation search missed new write: %v", err)
	}
	freshOp, err := store.operationsPage(ctx, app, opSearch)
	if err != nil || len(freshOp.Entries) != 50 || freshOp.Entries[0].Name != "new-0" {
		t.Fatalf("fresh operations search missed new write: %v", err)
	}
	now = at.Add(historyRetention - time.Nanosecond)
	invSearch.Cursor, opSearch.Cursor = invOne.NextCursor, opOne.NextCursor
	if page, err := store.invocationPage(ctx, app, invSearch); err != nil || len(page.Entries) != 1 {
		t.Fatalf("invocation near expiry = %+v, %v", page, err)
	}
	if page, err := store.operationsPage(ctx, app, opSearch); err != nil || len(page.Entries) != 1 {
		t.Fatalf("operation near expiry = %+v, %v", page, err)
	}
	now = at.Add(historyRetention)
	if page, err := store.invocationPage(ctx, app, invSearch); err != nil || len(page.Entries) != 0 || page.NextCursor != nil {
		t.Fatalf("expired invocation = %+v, %v", page, err)
	}
	if page, err := store.operationsPage(ctx, app, opSearch); err != nil || len(page.Entries) != 0 || page.NextCursor != nil {
		t.Fatalf("expired operation = %+v, %v", page, err)
	}
}

func TestApplicationHistoryStoreAvailabilityAndRecovery(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "history.sqlite")
	if err := CheckApplicationHistory(ctx, path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing database check = %v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("check created a database: %v", err)
	}
	if err := os.WriteFile(path, []byte("invalid database"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := InitializeApplicationHistory(ctx, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("initializer accepted existing invalid database: %v", err)
	}
	if err := CheckApplicationHistory(ctx, path); err == nil {
		t.Fatal("check accepted an invalid database")
	}
	path = newHistoryFixturePath(t, t.TempDir())
	store := historyFixture(t, path, nil)
	if err := InitializeApplicationHistory(ctx, path); !errors.Is(err, os.ErrExist) {
		t.Fatalf("initializer accepted existing valid database: %v", err)
	}
	at := time.Now().UTC()
	const id = "original-creation"
	if err := store.recordInvocation(ctx, id, fixtureInvocationEntry(at, "skill")); err != nil {
		t.Fatal(err)
	}
	if err := store.recordOperation(ctx, id, operationLogEntry{At: at, Actor: "manager@example.test", Action: "push"}); err != nil {
		t.Fatal(err)
	}
	if err := store.close(); err != nil {
		t.Fatal(err)
	}
	moved := filepath.Join(t.TempDir(), "restored.sqlite")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(moved, data, 0600); err != nil {
		t.Fatal(err)
	}
	if err := CheckApplicationHistory(ctx, moved); err != nil {
		t.Fatal(err)
	}
	reopened := historyFixture(t, moved, nil)
	for scope, want := range map[string]int{id: 1, "replacement-creation": 0} {
		inv, invErr := reopened.invocationPage(ctx, scope, invocationSearch{})
		ops, opsErr := reopened.operationsPage(ctx, scope, operationsSearch{})
		if invErr != nil || opsErr != nil || inv.Entries == nil || ops.Entries == nil || len(inv.Entries) != want || len(ops.Entries) != want {
			t.Fatalf("restored scope %q found %d invocations and %d operations: %v, %v", scope, len(inv.Entries), len(ops.Entries), invErr, opsErr)
		}
	}
	emptyPath := filepath.Join(t.TempDir(), "empty-history.sqlite")
	if err := InitializeApplicationHistory(ctx, emptyPath); err != nil {
		t.Fatal(err)
	}
	if err := CheckApplicationHistory(ctx, emptyPath); err != nil {
		t.Fatal(err)
	}
	empty := historyFixture(t, emptyPath, nil)
	inv, invErr := empty.invocationPage(ctx, id, invocationSearch{})
	ops, opsErr := empty.operationsPage(ctx, id, operationsSearch{})
	if invErr != nil || opsErr != nil || inv.Entries == nil || ops.Entries == nil || len(inv.Entries) != 0 || len(ops.Entries) != 0 {
		t.Fatalf("explicit empty history must provide both tables with zero rows: %v, %v", invErr, opsErr)
	}
}

func holdHistoryWriter(t *testing.T, db *sql.DB) func() {
	t.Helper()
	conn, err := db.Conn(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.ExecContext(t.Context(), "BEGIN IMMEDIATE"); err != nil {
		conn.Close()
		t.Fatal(err)
	}
	return sync.OnceFunc(func() {
		if _, err := conn.ExecContext(context.Background(), "ROLLBACK"); err != nil {
			t.Error(err)
		}
		conn.Close()
	})
}

func TestApplicationHistoryStoreConcurrentWrites(t *testing.T) {
	ctx := t.Context()
	path := newHistoryFixturePath(t, t.TempDir())
	store := historyFixture(t, path, nil)
	const first, second = "first-application", "second-application"
	at := time.Now().UTC()
	var writers sync.WaitGroup
	for i := range 40 {
		writers.Go(func() {
			id := first
			if i%2 == 0 {
				id = second
			}
			if err := store.recordInvocation(ctx, id, fixtureInvocationEntry(at, id)); err != nil {
				t.Error(err)
			}
			if err := store.recordOperation(ctx, id, operationLogEntry{At: at, Actor: id, Action: "push"}); err != nil {
				t.Error(err)
			}
		})
	}
	writers.Wait()
	for _, id := range []string{first, second} {
		inv, invErr := store.invocationPage(ctx, id, invocationSearch{Skill: &id})
		ops, opsErr := store.operationsPage(ctx, id, operationsSearch{Actor: &id})
		if invErr != nil || opsErr != nil || len(inv.Entries) != 20 || len(ops.Entries) != 20 {
			t.Fatalf("scope %q contains %d invocations and %d operations: %v, %v", id, len(inv.Entries), len(ops.Entries), invErr, opsErr)
		}
	}
	holder := historyFixture(t, path, nil)
	release := holdHistoryWriter(t, holder.db)
	defer release()
	start := time.Now()
	err := store.recordInvocation(ctx, first, fixtureInvocationEntry(at, "locked"))
	if wait := time.Since(start); err == nil || wait > historyWriteTimeout+500*time.Millisecond {
		t.Fatalf("contended write took %s and returned %v", wait, err)
	}
	if page, err := store.invocationPage(ctx, first, invocationSearch{}); err != nil || len(page.Entries) != 20 {
		t.Fatalf("contended writer blocked reading: %v", err)
	}
	release()
	if err := store.recordInvocation(ctx, first, fixtureInvocationEntry(at, "after-lock")); err != nil {
		t.Fatal(err)
	}
	store.writer <- struct{}{}
	queueCtx, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	err = store.recordOperation(queueCtx, first, operationLogEntry{At: at, Actor: first, Action: "push"})
	cancel()
	<-store.writer
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("waiting for a local writer ignored the write deadline: %v", err)
	}
	store.db.SetMaxOpenConns(1)
	connection, err := store.db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer connection.Close()
	start = time.Now()
	err = store.recordOperation(ctx, first, operationLogEntry{At: at, Actor: first, Action: "push"})
	if wait := time.Since(start); !errors.Is(err, context.DeadlineExceeded) || wait > historyWriteTimeout+500*time.Millisecond {
		t.Fatalf("connection wait took %s and returned %v", wait, err)
	}
}

func TestApplicationHistoryStoreOperationGroupDeadline(t *testing.T) {
	ctx := t.Context()
	path := newHistoryFixturePath(t, t.TempDir())
	store := historyFixture(t, path, nil)
	holder := historyFixture(t, path, nil)
	release := holdHistoryWriter(t, holder.db)
	defer release()
	app := Application{Namespace: "test", historyID: "creation"}
	at := time.Now().UTC()
	events := []operationHistoryEvent{
		{app: app, entry: operationLogEntry{At: at, Action: "skill_role_deleted"}},
		{app: app, entry: operationLogEntry{At: at, Action: "skill_role_revoked", Email: "first@example.test"}},
		{app: app, entry: operationLogEntry{At: at, Action: "skill_role_revoked", Email: "second@example.test"}},
	}
	start := time.Now()
	store.appendOperations(ctx, events)
	if wait := time.Since(start); wait > historyWriteTimeout+500*time.Millisecond {
		t.Fatalf("contended group of %d entries took %s", len(events), wait)
	}
	release()
	if page, err := store.operationsPage(ctx, app.historyID, operationsSearch{}); err != nil || len(page.Entries) != 0 {
		t.Fatalf("contended group recorded %d entries: %v", len(page.Entries), err)
	}
	store.appendOperations(ctx, events)
	if page, err := store.operationsPage(ctx, app.historyID, operationsSearch{}); err != nil || len(page.Entries) != len(events) {
		t.Fatalf("group after release recorded %d entries: %v", len(page.Entries), err)
	}
}

func TestApplicationHistoryStoreCallerSearchIndexes(t *testing.T) {
	ctx := t.Context()
	store := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), nil)
	const app, caller = "application", "Example"
	search := invocationSearch{Caller: historyString(caller)}
	query, err := search.query()
	if err != nil {
		t.Fatal(err)
	}
	query.add("application_id = ?", app)
	query.add("event_time > ?", store.now().Add(-historyRetention).UnixNano())
	query.add("id <= ?", 100)
	statement, args := query.candidateStatement(string(invocationsHistory))
	rows, err := store.db.QueryContext(ctx, "EXPLAIN QUERY PLAN "+statement, args...)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var plans strings.Builder
	for rows.Next() {
		var id, parent, unused int
		var detail string
		if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
			t.Fatal(err)
		}
		fmt.Fprintln(&plans, detail)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, index := range []string{"invocations_by_email", "invocations_by_integration_id"} {
		if !strings.Contains(plans.String(), "SEARCH invocations USING INDEX "+index) {
			t.Fatalf("caller search did not use %s:\n%s", index, &plans)
		}
	}
	at := store.now()
	for _, record := range []struct{ label, email, integrationID string }{
		{"user", "example", ""},
		{"integration", "", caller},
		{"other integration", "", "example"},
	} {
		entry := fixtureInvocationEntry(at, record.label)
		entry.Email, entry.IntegrationID = record.email, record.integrationID
		if err := store.recordInvocation(ctx, app, entry); err != nil {
			t.Fatal(err)
		}
	}
	page, err := store.invocationPage(ctx, app, search)
	if err != nil || len(page.Entries) != 2 || page.Entries[0].Skill != "integration" || page.Entries[1].Skill != "user" {
		t.Fatalf("caller result = %+v, %v", page.Entries, err)
	}
}

func TestApplicationHistoryStoreInvocationByteBudget(t *testing.T) {
	store := historyFixture(t, newHistoryFixturePath(t, t.TempDir()), nil)
	ctx := t.Context()
	const budget = 4096
	const id = "application"
	at := time.Now().UTC()
	for _, size := range []int{2, budget / 2, budget / 2, budget + 1} {
		entry := fixtureInvocationEntry(at, fmt.Sprint(size))
		entry.Arguments = json.RawMessage(`{"data":"` + strings.Repeat("x", size) + `"}`)
		if err := store.recordInvocation(ctx, id, entry); err != nil {
			t.Fatal(err)
		}
	}
	var search invocationSearch
	for i, want := range []int{1, 1, 2} {
		query, err := search.query()
		if err != nil {
			t.Fatal(err)
		}
		page, err := readHistoryPage[invocationLogEntry](ctx, store, invocationsHistory, id, query, search.Cursor, budget)
		if err != nil || len(page.Entries) != want || (page.NextCursor != nil) != (i < 2) {
			t.Fatalf("byte-budget page %d has %d entries: %v", i, len(page.Entries), err)
		}
		search.Cursor = page.NextCursor
	}
}
