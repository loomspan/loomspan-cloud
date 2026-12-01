package cloudbackend

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"sort"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

const (
	invocationRetention       = 30 * 24 * time.Hour
	invocationPageSize        = 50
	invocationPageByteBudget  = invokeBodyLimit
	invocationLockWait        = time.Second
	invocationLockRetry       = 20 * time.Millisecond
	maxInvocationCursorLength = 512
)

const (
	invocationEngineSelected         = "Engine selected"
	invocationRejectedBeforeDispatch = "Rejected before dispatch"
)

type invocationInterface string

const (
	invocationREST invocationInterface = "REST"
	invocationMCP  invocationInterface = "MCP"
)

type invocationArrival struct {
	at     time.Time
	source invocationInterface
}

type invocationLogFile struct {
	Path        string `json:"path"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	ByteCount   int    `json:"byteCount"`
}

func (file *invocationLogFile) UnmarshalJSON(body []byte) error {
	type fields invocationLogFile
	var decoded struct {
		fields
		ByteCount *int `json:"byteCount"`
	}
	if err := json.Unmarshal(body, &decoded); err != nil {
		return err
	}
	if decoded.ByteCount == nil {
		return errors.New("invocation log file metadata is missing byteCount")
	}
	*file = invocationLogFile(decoded.fields)
	file.ByteCount = *decoded.ByteCount
	return nil
}

type invocationLogEntry struct {
	At              time.Time           `json:"at"`
	Skill           string              `json:"skill"`
	Arguments       json.RawMessage     `json:"arguments"`
	Files           []invocationLogFile `json:"files"`
	RoutingDecision string              `json:"routingDecision"`
	Interface       invocationInterface `json:"interface"`
	Email           string              `json:"email,omitempty"`
	IntegrationID   string              `json:"integrationId,omitempty"`
	EndUserID       string              `json:"endUserId,omitempty"`
}

type invocationHistoryPage struct {
	Entries    []invocationLogEntry `json:"entries"`
	NextCursor *string              `json:"nextCursor"`
}

type invocationLog struct {
	root   string
	logger *slog.Logger
	clock  func() time.Time
}

func (log *invocationLog) now() time.Time {
	if log.clock != nil {
		return log.clock()
	}
	return time.Now()
}

func (log *invocationLog) arrival(ctx context.Context, source invocationInterface) invocationArrival {
	if log != nil && log.clock != nil {
		return invocationArrival{log.now(), source}
	}
	return invocationArrival{httpRequestArrival(ctx), source}
}

func invocationLogFilename(namespace string) string {
	return namespace + ".invocations.jsonl"
}

func (log *invocationLog) append(namespace string, entry invocationLogEntry) {
	if log == nil {
		return
	}
	if err := log.appendEntry(namespace, entry); err != nil {
		log.logger.Warn("Could not append application invocation log", "namespace", namespace, "error", err)
	}
}

func (log *invocationLog) appendEntry(namespace string, entry invocationLogEntry) (err error) {
	entry.At = entry.At.UTC()
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	root, err := log.openRoot(namespace)
	if err != nil {
		return err
	}
	defer root.Close()
	name := invocationLogFilename(namespace)
	file, err := openInvocationLogFile(root, name, true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	if err := acquireInvocationLogLock(file); err != nil {
		return err
	}
	defer func() { err = errors.Join(err, releaseInvocationLogLock(file)) }()
	info, err := invocationLogFileInfo(root, name, file)
	if err != nil {
		return err
	}
	size := info.Size()
	if size > 0 {
		var last [1]byte
		if _, err := file.ReadAt(last[:], size-1); err != nil {
			return err
		}
		if last[0] != '\n' {
			line = append([]byte{'\n'}, line...)
		}
	}
	line = append(line, '\n')
	n, err := file.WriteAt(line, size)
	if err == nil && n != len(line) {
		return io.ErrShortWrite
	}
	return err
}

func acquireInvocationLogLock(file *os.File) error {
	deadline := time.Now().Add(invocationLockWait)
	for {
		acquired, err := tryInvocationLogLock(file)
		if err != nil || acquired {
			return err
		}
		retry := time.Until(deadline)
		if retry <= 0 {
			return errors.New("timed out waiting for the invocation log lock")
		}
		time.Sleep(min(retry, invocationLockRetry))
		if !time.Now().Before(deadline) {
			return errors.New("timed out waiting for the invocation log lock")
		}
	}
}

func (log *invocationLog) openRoot(namespace string) (*os.Root, error) {
	if log == nil {
		return nil, errors.New("application invocation log unavailable")
	}
	if !cloudidentity.ValidApplicationNamespace(namespace) {
		return nil, errors.New("invalid invocation log namespace")
	}
	return os.OpenRoot(log.root)
}

func openInvocationLogFile(root *os.Root, name string, writing bool) (*os.File, error) {
	info, err := root.Lstat(name)
	if writing && errors.Is(err, os.ErrNotExist) {
		file, createErr := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
		if !errors.Is(createErr, os.ErrExist) {
			return file, createErr
		}
		info, err = root.Lstat(name)
	}
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errors.New("invocation log must be a regular file")
	}
	mode := os.O_RDONLY
	if writing {
		mode = os.O_RDWR
	}
	file, err := root.OpenFile(name, mode, 0)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		file.Close()
		if err != nil {
			return nil, err
		}
		return nil, errors.New("invocation log file changed while opening")
	}
	return file, nil
}

func invocationLogFileInfo(root *os.Root, name string, file *os.File) (os.FileInfo, error) {
	atPath, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !atPath.Mode().IsRegular() || !os.SameFile(atPath, opened) {
		return nil, errors.New("invocation log file no longer matches its namespace path")
	}
	return opened, nil
}

const errInvocationHistoryCursor = invalidApplicationInput("Supply a valid invocation history cursor.")

var errInvocationHistoryUnavailable = errors.New("Could not read the application invocation log. Retry the request.")

type invocationLogPosition struct {
	At     time.Time `json:"at"`
	Offset int64     `json:"offset"`
}

func (position invocationLogPosition) newerThan(other invocationLogPosition) bool {
	order := position.At.Compare(other.At)
	return order > 0 || order == 0 && position.Offset > other.Offset
}

type invocationLogCursor struct {
	Version   int    `json:"v"`
	Namespace string `json:"namespace"`
	Prefix    int64  `json:"prefix"`
	invocationLogPosition
}

type invocationLogCandidate struct {
	invocationLogPosition
	encodedBytes int64
}

func readInvocationLogCursor(raw string, namespace string) (invocationLogCursor, error) {
	var cursor invocationLogCursor
	if len(raw) > maxInvocationCursorLength {
		return cursor, errInvocationHistoryCursor
	}
	decoded, err := base64.RawURLEncoding.Strict().DecodeString(raw)
	if err != nil || base64.RawURLEncoding.EncodeToString(decoded) != raw ||
		json.Unmarshal(decoded, &cursor) != nil || cursor.Version != 1 ||
		cursor.Namespace != namespace || cursor.At.IsZero() || cursor.Offset < 0 || cursor.Offset >= cursor.Prefix {
		return cursor, errInvocationHistoryCursor
	}
	return cursor, nil
}

func (log *invocationLog) page(namespace string, rawCursor *string) (invocationHistoryPage, error) {
	page := invocationHistoryPage{Entries: []invocationLogEntry{}}
	cursor := invocationLogCursor{Version: 1, Namespace: namespace}
	if rawCursor != nil {
		var err error
		cursor, err = readInvocationLogCursor(*rawCursor, namespace)
		if err != nil {
			return page, err
		}
	}
	root, err := log.openRoot(namespace)
	if err != nil {
		return page, err
	}
	defer root.Close()
	name := invocationLogFilename(namespace)
	file, err := openInvocationLogFile(root, name, false)
	if errors.Is(err, os.ErrNotExist) {
		if rawCursor != nil {
			return page, errInvocationHistoryCursor
		}
		return page, nil
	}
	if err != nil {
		return page, err
	}
	defer file.Close()
	info, err := invocationLogFileInfo(root, name, file)
	if err != nil {
		return page, err
	}
	if rawCursor == nil {
		cursor.Prefix = info.Size()
	} else if cursor.Prefix > info.Size() {
		return page, errInvocationHistoryCursor
	}
	candidates, err := invocationLogCandidates(file, cursor, log.now().Add(-invocationRetention))
	if err != nil {
		return page, err
	}
	page.Entries = make([]invocationLogEntry, 0, min(invocationPageSize, len(candidates)))
	reader := bufio.NewReader(file)
	var pageBytes int64
	for _, candidate := range candidates[:min(invocationPageSize, len(candidates))] {
		// One valid record can exceed the budget when JSON escaping expands
		// submitted values. Return that record whole so the cursor can advance.
		if len(page.Entries) > 0 && candidate.encodedBytes > invocationPageByteBudget-pageBytes {
			break
		}
		reader.Reset(io.NewSectionReader(file, candidate.Offset, candidate.encodedBytes))
		line, err := reader.ReadBytes('\n')
		if err != nil {
			return page, err
		}
		var entry invocationLogEntry
		if err := json.Unmarshal(line, &entry); err != nil {
			return page, err
		}
		page.Entries = append(page.Entries, entry)
		pageBytes += candidate.encodedBytes
	}
	if len(candidates) > len(page.Entries) {
		cursor.invocationLogPosition = candidates[len(page.Entries)-1].invocationLogPosition
		encoded, err := json.Marshal(cursor)
		if err != nil {
			return page, err
		}
		next := base64.RawURLEncoding.EncodeToString(encoded)
		page.NextCursor = &next
	}
	return page, nil
}

func invocationLogCandidates(file *os.File, cursor invocationLogCursor, cutoff time.Time) ([]invocationLogCandidate, error) {
	reader := bufio.NewReader(io.NewSectionReader(file, 0, cursor.Prefix))
	candidates := make([]invocationLogCandidate, 0, invocationPageSize+1)
	var offset int64
	for {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return candidates, nil
		}
		if err != nil {
			return nil, err
		}
		position := invocationLogPosition{Offset: offset}
		offset += int64(len(line))
		var entry invocationLogEntry
		if json.Unmarshal(line, &entry) != nil || !entry.valid() || !entry.At.After(cutoff) {
			continue
		}
		position.At = entry.At
		if !cursor.At.IsZero() && !cursor.invocationLogPosition.newerThan(position) {
			continue
		}
		index := sort.Search(len(candidates), func(i int) bool { return position.newerThan(candidates[i].invocationLogPosition) })
		if index == cap(candidates) {
			continue
		}
		if len(candidates) < cap(candidates) {
			candidates = append(candidates, invocationLogCandidate{})
		}
		copy(candidates[index+1:], candidates[index:])
		candidates[index] = invocationLogCandidate{position, int64(len(line))}
	}
}

func (entry invocationLogEntry) valid() bool {
	if entry.At.IsZero() || entry.Skill == "" || len(entry.Arguments) == 0 || entry.Arguments[0] != '{' || entry.Files == nil ||
		(entry.RoutingDecision != invocationEngineSelected && entry.RoutingDecision != invocationRejectedBeforeDispatch) {
		return false
	}
	for _, file := range entry.Files {
		if file.Path == "" || file.Filename == "" || file.ContentType == "" || file.ByteCount < 0 {
			return false
		}
	}
	if entry.Email != "" {
		return (entry.Interface == invocationREST || entry.Interface == invocationMCP) && entry.IntegrationID == "" && entry.EndUserID == ""
	}
	return entry.Interface == invocationREST && entry.IntegrationID != "" && entry.EndUserID != ""
}
