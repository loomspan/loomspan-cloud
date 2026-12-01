package cloudbackend

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"os"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

type operationLogEntry struct {
	Actor            string            `json:"actor"`
	At               time.Time         `json:"at"`
	Action           string            `json:"action"`
	StagedRevisionID string            `json:"stagedRevisionId,omitempty"`
	RequestID        string            `json:"requestId,omitempty"`
	TargetVersion    string            `json:"targetVersion,omitempty"`
	Event            string            `json:"event,omitempty"`
	Status           publicationStatus `json:"status,omitempty"`
	Name             string            `json:"name,omitempty"`
	IntegrationID    string            `json:"integrationId,omitempty"`
	KeyID            string            `json:"keyId,omitempty"`
	Email            string            `json:"email,omitempty"`
	PreviousRole     *ApplicationRole  `json:"previousRole,omitempty"`
	NewRole          *ApplicationRole  `json:"newRole,omitempty"`
}

func (entry operationLogEntry) MarshalJSON() ([]byte, error) {
	type fields operationLogEntry
	switch entry.Action {
	case "member_added", "member_role_changed", "member_removed":
		return json.Marshal(struct {
			fields
			PreviousRole *ApplicationRole `json:"previousRole"`
			NewRole      *ApplicationRole `json:"newRole"`
		}{fields(entry), entry.PreviousRole, entry.NewRole})
	default:
		return json.Marshal(fields(entry))
	}
}

type operationsLog struct {
	root   string
	logger *slog.Logger
	locks  sync.Map
}

func operationLogFilename(namespace string) string {
	return namespace + ".operations.jsonl"
}

func (log *operationsLog) append(namespace string, entry operationLogEntry) {
	if log == nil {
		return
	}
	if err := log.appendEntry(namespace, entry); err != nil {
		log.logger.Warn("Could not append application operations log", "namespace", namespace, "operation", entry.Action, "error", err)
	}
}

func (log *operationsLog) appendEntry(namespace string, entry operationLogEntry) (err error) {
	root, err := log.openRoot(namespace)
	if err != nil {
		return err
	}
	defer root.Close()
	entry.At = entry.At.UTC()
	line, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	lock, _ := log.locks.LoadOrStore(namespace, &sync.Mutex{})
	mutex := lock.(*sync.Mutex)
	mutex.Lock()
	defer mutex.Unlock()

	file, size, err := openOperationLogFile(root, operationLogFilename(namespace), true)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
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
	n, err := file.Write(line)
	if err == nil && n != len(line) {
		return io.ErrShortWrite
	}
	return err
}

func (log *operationsLog) read(namespace string) ([]operationLogEntry, error) {
	root, err := log.openRoot(namespace)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	entries := []operationLogEntry{}
	file, size, err := openOperationLogFile(root, operationLogFilename(namespace), false)
	if errors.Is(err, os.ErrNotExist) {
		return entries, nil
	}
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader := bufio.NewReader(io.LimitReader(file, size))
	for {
		line, err := reader.ReadBytes('\n')
		if errors.Is(err, io.EOF) {
			return entries, nil
		}
		if err != nil {
			return nil, err
		}
		var entry operationLogEntry
		if json.Unmarshal(line, &entry) == nil && entry.Actor != "" && !entry.At.IsZero() && entry.Action != "" {
			entries = append(entries, entry)
		}
	}
}

func (log *operationsLog) openRoot(namespace string) (*os.Root, error) {
	if log == nil {
		return nil, errors.New("application operations log unavailable")
	}
	if !cloudidentity.ValidApplicationNamespace(namespace) {
		return nil, errors.New("invalid operations log namespace")
	}
	return os.OpenRoot(log.root)
}

func openOperationLogFile(root *os.Root, name string, appendEntry bool) (*os.File, int64, error) {
	info, err := root.Lstat(name)
	if appendEntry && errors.Is(err, os.ErrNotExist) {
		file, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR|os.O_APPEND, 0600)
		return file, 0, err
	}
	if err != nil {
		return nil, 0, err
	}
	if !info.Mode().IsRegular() {
		return nil, 0, errors.New("operations log must be a regular file")
	}
	flags := os.O_RDONLY
	if appendEntry {
		flags = os.O_RDWR | os.O_APPEND
	}
	file, err := root.OpenFile(name, flags, 0)
	if err != nil {
		return nil, 0, err
	}
	opened, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, 0, err
	}
	if !opened.Mode().IsRegular() || !os.SameFile(info, opened) {
		file.Close()
		return nil, 0, errors.New("operations log file changed while opening")
	}
	return file, opened.Size(), nil
}
