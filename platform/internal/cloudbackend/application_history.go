package cloudbackend

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"modernc.org/sqlite"
)

const (
	historyRetention     = 30 * 24 * time.Hour
	historyPageSize      = 50
	historyWriteTimeout  = time.Second
	historyWriteRetry    = 20 * time.Millisecond
	historyReadTimeout   = 5 * time.Second
	historySchemaVersion = 1
)

type historyKind string

const (
	invocationsHistory historyKind = "invocations"
	operationsHistory  historyKind = "operations"
)

var errHistoryStorage = errors.New("application history database unavailable")

const errHistoryCursor = invalidApplicationInput("Supply a valid application history cursor.")
const errHistoryFilters = invalidApplicationInput("Supply valid application history filters.")

type applicationHistory struct {
	db        *sql.DB
	writer    chan struct{}
	logger    *slog.Logger
	clock     func() time.Time
	cursorKey [sha256.Size]byte
}

func (store *applicationHistory) now() time.Time {
	if store != nil && store.clock != nil {
		return store.clock().UTC()
	}
	return time.Now().UTC()
}

func (store *applicationHistory) close() error {
	if store == nil || store.db == nil {
		return nil
	}
	return store.db.Close()
}

func historySQLite(path string) (*sql.DB, error) {
	full, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(full)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("history database must be a regular file")
	}
	slashPath := filepath.ToSlash(full)
	if !strings.HasPrefix(slashPath, "/") {
		slashPath = "/" + slashPath
	}
	dsn := (&url.URL{Scheme: "file", Path: slashPath, RawQuery: "mode=rw"}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(8)
	db.SetMaxIdleConns(8)
	return db, nil
}

// InitializeApplicationHistory is the explicit installer entry point.
func InitializeApplicationHistory(ctx context.Context, path string) error {
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	db, err := historySQLite(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var mode string
	if err := db.QueryRowContext(ctx, "PRAGMA journal_mode=WAL").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("history database journal mode is %q", mode)
	}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "CREATE TABLE history_metadata (singleton INTEGER PRIMARY KEY CHECK (singleton = 1), cursor_key BLOB NOT NULL)"); err != nil {
		return err
	}
	var cursorKey [sha256.Size]byte
	rand.Read(cursorKey[:])
	if _, err := tx.ExecContext(ctx, "INSERT INTO history_metadata VALUES (1, ?)", cursorKey[:]); err != nil {
		return err
	}
	for _, definition := range []struct {
		kind   historyKind
		fields []string
	}{
		{invocationsHistory, []string{"skill", "email", "integration_id", "interface", "routing_decision"}},
		{operationsHistory, []string{"actor", "action", "request_id", "status"}},
	} {
		table := string(definition.kind)
		columns := []string{"id INTEGER PRIMARY KEY AUTOINCREMENT", "application_id TEXT NOT NULL", "event_time INTEGER NOT NULL", "payload BLOB NOT NULL"}
		for _, field := range definition.fields {
			columns = append(columns, field+" TEXT NOT NULL")
		}
		if _, err := tx.ExecContext(ctx, "CREATE TABLE "+table+" ("+strings.Join(columns, ", ")+")"); err != nil {
			return err
		}
		for _, field := range append([]string{""}, definition.fields...) {
			index := table + "_by_time"
			keys := "application_id, "
			if field != "" {
				index = table + "_by_" + field
				keys += field + ", "
			}
			if _, err := tx.ExecContext(ctx, "CREATE INDEX "+index+" ON "+table+" ("+keys+"event_time DESC, id DESC)"); err != nil {
				return err
			}
		}
	}
	if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version=%d", historySchemaVersion)); err != nil {
		return err
	}
	return tx.Commit()
}

// CheckApplicationHistory opens the existing database and verifies its history schema.
func CheckApplicationHistory(ctx context.Context, path string) error {
	store, err := openApplicationHistory(ctx, path, nil, nil)
	if err != nil {
		return err
	}
	return store.close()
}

func openApplicationHistory(ctx context.Context, path string, logger *slog.Logger, clock func() time.Time) (*applicationHistory, error) {
	db, err := historySQLite(path)
	if err != nil {
		return nil, err
	}
	store := &applicationHistory{db: db, writer: make(chan struct{}, 1), logger: logger, clock: clock}
	if err := store.verify(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (store *applicationHistory) verify(ctx context.Context) error {
	var version int
	if err := store.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&version); err != nil {
		return err
	}
	if version != historySchemaVersion {
		return fmt.Errorf("unexpected application history schema version %d", version)
	}
	var mode string
	if err := store.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return err
	}
	if mode != "wal" {
		return fmt.Errorf("unexpected application history journal mode %q", mode)
	}
	var cursorKey []byte
	if err := store.db.QueryRowContext(ctx, "SELECT cursor_key FROM history_metadata WHERE singleton = 1").Scan(&cursorKey); err != nil {
		return err
	}
	if len(cursorKey) != len(store.cursorKey) {
		return errors.New("invalid history cursor key")
	}
	copy(store.cursorKey[:], cursorKey)
	for _, query := range []string{
		"SELECT id, application_id, event_time, payload, skill, email, integration_id, interface, routing_decision FROM invocations LIMIT 0",
		"SELECT id, application_id, event_time, payload, actor, action, request_id, status FROM operations LIMIT 0",
	} {
		rows, err := store.db.QueryContext(ctx, query)
		if err != nil {
			return err
		}
		if err := rows.Close(); err != nil {
			return err
		}
	}
	return nil
}

func (store *applicationHistory) arrival(ctx context.Context, source invocationInterface) invocationArrival {
	if store != nil && store.clock != nil {
		return invocationArrival{store.now(), source}
	}
	return invocationArrival{httpRequestArrival(ctx), source}
}

func (store *applicationHistory) appendInvocation(ctx context.Context, app Application, entry invocationLogEntry) {
	if err := store.recordInvocation(context.WithoutCancel(ctx), app.historyID, entry); err != nil && store != nil && store.logger != nil {
		store.logger.Warn("Could not append application invocation history", "namespace", app.Namespace, "error", err)
	}
}

func (store *applicationHistory) appendOperation(ctx context.Context, app Application, entry operationLogEntry) {
	store.appendOperations(ctx, []operationHistoryEvent{{app: app, entry: entry}})
}

type operationHistoryEvent struct {
	app   Application
	entry operationLogEntry
}

func (store *applicationHistory) appendOperations(ctx context.Context, events []operationHistoryEvent) {
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), historyWriteTimeout)
	defer cancel()
	for i, event := range events {
		if err := store.recordOperation(writeCtx, event.app.historyID, event.entry); err != nil {
			if store != nil && store.logger != nil {
				store.logger.Warn("Could not append application operations history", "namespace", event.app.Namespace,
					"operation", event.entry.Action, "remainingEvents", len(events)-i-1, "error", err)
			}
			if writeCtx.Err() != nil {
				return
			}
		}
	}
}

func (store *applicationHistory) recordInvocation(ctx context.Context, id string, entry invocationLogEntry) error {
	entry.At = entry.At.UTC()
	return store.record(ctx, id, entry.At, entry,
		"INSERT INTO invocations (application_id, event_time, payload, skill, email, integration_id, interface, routing_decision) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		entry.Skill, entry.Email, entry.IntegrationID, entry.Interface, entry.RoutingDecision)
}

func (store *applicationHistory) recordOperation(ctx context.Context, id string, entry operationLogEntry) error {
	entry.At = entry.At.UTC()
	return store.record(ctx, id, entry.At, entry,
		"INSERT INTO operations (application_id, event_time, payload, actor, action, request_id, status) VALUES (?, ?, ?, ?, ?, ?, ?)",
		entry.Actor, entry.Action, entry.RequestID, entry.Status)
}

func (store *applicationHistory) record(ctx context.Context, id string, at time.Time, entry any, query string, fields ...any) error {
	if store == nil || store.db == nil {
		return errHistoryStorage
	}
	if id == "" {
		return errors.New("application history requires a creation ID")
	}
	payload, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	args := append([]any{id, at.UnixNano(), payload}, fields...)
	writeCtx, cancel := context.WithTimeout(ctx, historyWriteTimeout)
	defer cancel()
	return store.write(writeCtx, func(writeCtx context.Context) error {
		_, err := store.db.ExecContext(writeCtx, query, args...)
		return err
	})
}

func (store *applicationHistory) expireBefore(ctx context.Context, id string, cutoff time.Time,
	commitIfEligible func(context.Context, func() error) error,
) error {
	if store == nil || store.db == nil {
		return errHistoryStorage
	}
	if id == "" {
		return errors.New("application history requires a creation ID")
	}
	return store.write(ctx, func(writeCtx context.Context) error {
		tx, err := store.db.BeginTx(writeCtx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, kind := range []historyKind{invocationsHistory, operationsHistory} {
			if _, err := tx.ExecContext(writeCtx, "DELETE FROM "+string(kind)+" WHERE application_id = ? AND event_time <= ?",
				id, cutoff.UnixNano()); err != nil {
				return err
			}
		}
		return commitIfEligible(writeCtx, tx.Commit)
	})
}

func (store *applicationHistory) purgeCreation(ctx context.Context, id string) error {
	if store == nil || store.db == nil {
		return errHistoryStorage
	}
	if id == "" {
		return errors.New("application history requires a creation ID")
	}
	ctx, cancel := context.WithTimeout(ctx, historyWriteTimeout)
	defer cancel()
	return store.write(ctx, func(ctx context.Context) error {
		tx, err := store.db.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		defer tx.Rollback()
		for _, kind := range []historyKind{invocationsHistory, operationsHistory} {
			if _, err := tx.ExecContext(ctx, "DELETE FROM "+string(kind)+" WHERE application_id = ?", id); err != nil {
				return err
			}
		}
		return tx.Commit()
	})
}

func (store *applicationHistory) write(ctx context.Context, attempt func(context.Context) error) error {
	retryCtx, cancel := context.WithTimeout(ctx, historyWriteTimeout)
	defer cancel()
	// SQLite allows one writer. Queue local writers so they do not compete for
	// the same lock or tie up connections needed for history searches.
	select {
	case store.writer <- struct{}{}:
		defer func() { <-store.writer }()
	case <-retryCtx.Done():
		return retryCtx.Err()
	}
	for {
		err := attempt(ctx)
		var busy *sqlite.Error
		const sqliteBusy = 5
		if !errors.As(err, &busy) || busy.Code()&0xff != sqliteBusy {
			return err
		}
		if !waitFor(retryCtx, historyWriteRetry) {
			return errors.Join(retryCtx.Err(), err)
		}
	}
}

type historySearch struct {
	From   *string `json:"from,omitempty"`
	To     *string `json:"to,omitempty"`
	Cursor *string `json:"cursor,omitempty"`
}

type invocationSearch struct {
	historySearch
	Skill           *string `json:"skill,omitempty"`
	Caller          *string `json:"caller,omitempty"`
	Interface       *string `json:"interface,omitempty"`
	RoutingDecision *string `json:"routingDecision,omitempty"`
}

type operationsSearch struct {
	historySearch
	Actor     *string `json:"actor,omitempty"`
	Action    *string `json:"action,omitempty"`
	RequestID *string `json:"requestId,omitempty"`
	Status    *string `json:"status,omitempty"`
}

type historyQuery struct {
	clauses []string
	values  []any
	caller  *historyCallerFilter
}

type historyCallerFilter struct {
	Email         string
	IntegrationID string
}

func (query *historyQuery) add(clause string, values ...any) {
	query.clauses = append(query.clauses, clause)
	query.values = append(query.values, values...)
}

func (query *historyQuery) exact(field string, value *string, allowed ...string) error {
	if value == nil {
		return nil
	}
	if strings.TrimSpace(*value) == "" || len(allowed) > 0 && !slices.Contains(allowed, *value) {
		return errHistoryFilters
	}
	query.add(field+" = ?", *value)
	return nil
}

func (search historySearch) query() (historyQuery, error) {
	var query historyQuery
	var bounds [2]int64
	for i, value := range []*string{search.From, search.To} {
		if value == nil {
			continue
		}
		at, err := time.Parse(time.RFC3339Nano, *value)
		if err != nil || !time.Unix(0, at.UnixNano()).Equal(at) {
			return historyQuery{}, errHistoryFilters
		}
		bounds[i] = at.UnixNano()
		query.add([]string{"event_time >= ?", "event_time < ?"}[i], bounds[i])
	}
	if search.From != nil && search.To != nil && bounds[0] >= bounds[1] {
		return historyQuery{}, errHistoryFilters
	}
	return query, nil
}

func (search invocationSearch) query() (historyQuery, error) {
	query, err := search.historySearch.query()
	if err != nil {
		return historyQuery{}, err
	}
	if search.Caller != nil {
		if strings.TrimSpace(*search.Caller) == "" {
			return historyQuery{}, errHistoryFilters
		}
		query.caller = &historyCallerFilter{Email: cloudidentity.NormalizeEmail(*search.Caller), IntegrationID: *search.Caller}
	}
	err = errors.Join(query.exact("skill", search.Skill),
		query.exact("interface", search.Interface, "REST", "MCP", "UI"),
		query.exact("routing_decision", search.RoutingDecision, invocationEngineSelected, invocationRejectedBeforeDispatch))
	return query, err
}

func (search operationsSearch) query() (historyQuery, error) {
	query, err := search.historySearch.query()
	if err != nil {
		return historyQuery{}, err
	}
	if search.Actor != nil {
		actor := cloudidentity.NormalizeEmail(*search.Actor)
		if err := query.exact("actor", &actor); err != nil {
			return historyQuery{}, err
		}
	}
	err = errors.Join(query.exact("action", search.Action), query.exact("request_id", search.RequestID),
		query.exact("status", search.Status, string(publicationSucceeded), string(publicationFailed), string(publicationUnknown)))
	return query, err
}

type historyCursor struct {
	Version int         `json:"v"`
	Kind    historyKind `json:"kind"`
	Scope   string      `json:"scope"`
	Ceiling int64       `json:"ceiling"`
	At      int64       `json:"at"`
	ID      int64       `json:"id"`
}

func (cursor historyCursor) bind(raw *string, key []byte) (historyCursor, error) {
	if raw == nil {
		return cursor, nil
	}
	var next historyCursor
	if len(*raw) > 512 {
		return next, errHistoryCursor
	}
	payload, err := base64.RawURLEncoding.Strict().DecodeString(*raw)
	if err != nil || len(payload) <= sha256.Size || base64.RawURLEncoding.EncodeToString(payload) != *raw {
		return next, errHistoryCursor
	}
	body, signature := payload[:len(payload)-sha256.Size], payload[len(payload)-sha256.Size:]
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	if !hmac.Equal(signature, mac.Sum(nil)) || json.Unmarshal(body, &next) != nil ||
		next.Version != cursor.Version || next.Kind != cursor.Kind || next.Scope != cursor.Scope ||
		next.ID <= 0 || next.ID > next.Ceiling {
		return historyCursor{}, errHistoryCursor
	}
	return next, nil
}

func (cursor historyCursor) encode(key []byte) (string, error) {
	body, err := json.Marshal(cursor)
	if err != nil {
		return "", err
	}
	mac := hmac.New(sha256.New, key)
	mac.Write(body)
	return base64.RawURLEncoding.EncodeToString(mac.Sum(body)), nil
}

type historyPage[Entry any] struct {
	Entries    []Entry `json:"entries"`
	NextCursor *string `json:"nextCursor"`
}

func (store *applicationHistory) invocationPage(ctx context.Context, id string, search invocationSearch) (invocationHistoryPage, error) {
	query, err := search.query()
	if err != nil {
		return invocationHistoryPage{}, err
	}
	return readHistoryPage[invocationLogEntry](ctx, store, invocationsHistory, id, query, search.Cursor, invokeBodyLimit)
}

func (store *applicationHistory) operationsPage(ctx context.Context, id string, search operationsSearch) (historyPage[operationLogEntry], error) {
	query, err := search.query()
	if err != nil {
		return historyPage[operationLogEntry]{}, err
	}
	return readHistoryPage[operationLogEntry](ctx, store, operationsHistory, id, query, search.Cursor, 0)
}

type historyCandidate struct {
	id, at, size int64
}

func readHistoryPage[Entry any](ctx context.Context, store *applicationHistory, kind historyKind, applicationID string, query historyQuery, rawCursor *string, budget int64) (historyPage[Entry], error) {
	page := historyPage[Entry]{Entries: []Entry{}}
	encodedScope, err := json.Marshal(struct {
		ApplicationID string
		Clauses       []string
		Values        []any
		Caller        *historyCallerFilter
	}{applicationID, query.clauses, query.values, query.caller})
	if err != nil {
		return page, err
	}
	digest := sha256.Sum256(encodedScope)
	scope := historyCursor{Version: 1, Kind: kind, Scope: base64.RawURLEncoding.EncodeToString(digest[:])}
	if store == nil || store.db == nil || applicationID == "" {
		return page, errHistoryStorage
	}
	cursor, err := scope.bind(rawCursor, store.cursorKey[:])
	if err != nil {
		return page, err
	}
	ctx, cancel := context.WithTimeout(ctx, historyReadTimeout)
	defer cancel()
	tx, err := store.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return page, err
	}
	defer tx.Rollback()
	table := string(kind)
	if rawCursor == nil {
		if err := tx.QueryRowContext(ctx, "SELECT COALESCE(MAX(id), 0) FROM "+table).Scan(&cursor.Ceiling); err != nil {
			return page, err
		}
	} else {
		query.add("(event_time, id) < (?, ?)", cursor.At, cursor.ID)
	}
	query.add("application_id = ?", applicationID)
	query.add("event_time > ?", store.now().Add(-historyRetention).UnixNano())
	query.add("id <= ?", cursor.Ceiling)
	candidates, err := historyCandidates(ctx, tx, table, query)
	if err != nil {
		return page, err
	}
	payloads := make([][]byte, 0, min(historyPageSize, len(candidates)))
	var used int64
	for _, candidate := range candidates[:min(historyPageSize, len(candidates))] {
		// An individual valid invocation can exceed the aggregate budget after JSON encoding.
		if budget > 0 && used > 0 && candidate.size > budget-used {
			break
		}
		var payload []byte
		if err := tx.QueryRowContext(ctx, "SELECT payload FROM "+table+" WHERE id = ?", candidate.id).Scan(&payload); err != nil {
			return page, err
		}
		payloads = append(payloads, payload)
		used += candidate.size
		cursor.At, cursor.ID = candidate.at, candidate.id
	}
	if err := tx.Commit(); err != nil {
		return page, err
	}
	for _, payload := range payloads {
		var entry Entry
		if err := json.Unmarshal(payload, &entry); err != nil {
			return page, err
		}
		page.Entries = append(page.Entries, entry)
	}
	if len(candidates) > len(page.Entries) {
		next, err := cursor.encode(store.cursorKey[:])
		if err != nil {
			return page, err
		}
		page.NextCursor = &next
	}
	return page, nil
}

func (query historyQuery) candidateStatement(table string) (string, []any) {
	const order = " ORDER BY event_time DESC, id DESC LIMIT ?"
	const limit = historyPageSize + 1
	base := "SELECT id, event_time, length(payload) + 1 FROM " + table + " WHERE " + strings.Join(query.clauses, " AND ")
	if query.caller == nil {
		return base + order, append(query.values, limit)
	}
	// An OR across identity columns uses the time index and scans sparse matches.
	// Each arm can use its identity index and return at most one page of candidates.
	statement := "SELECT * FROM (" + base + " AND email = ?" + order + ") UNION " +
		"SELECT * FROM (" + base + " AND integration_id = ?" + order + ")" + order
	args := make([]any, 0, 2*len(query.values)+5)
	args = append(args, query.values...)
	args = append(args, query.caller.Email, limit)
	args = append(args, query.values...)
	args = append(args, query.caller.IntegrationID, limit, limit)
	return statement, args
}

func historyCandidates(ctx context.Context, tx *sql.Tx, table string, query historyQuery) ([]historyCandidate, error) {
	statement, args := query.candidateStatement(table)
	rows, err := tx.QueryContext(ctx, statement, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	candidates := make([]historyCandidate, 0, historyPageSize+1)
	for rows.Next() {
		var candidate historyCandidate
		if err := rows.Scan(&candidate.id, &candidate.at, &candidate.size); err != nil {
			return nil, err
		}
		candidates = append(candidates, candidate)
	}
	return candidates, rows.Err()
}
