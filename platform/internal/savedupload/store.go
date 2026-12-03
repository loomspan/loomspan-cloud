// Package savedupload stores the original files of manually saved traces.
package savedupload

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
)

const (
	namespacePrefix = "ns-"
	traceExtension  = ".ndjson"
)

var (
	errUnsafeStorage    = errors.New("unsafe saved upload storage")
	errNamespaceMissing = errors.New("saved upload namespace is missing")
)

type Store struct {
	root      string
	processor artifact.ImportProcessor
	limit     int64
}

type SaveRequest struct {
	Namespace      string
	Raw            io.Reader
	DeclaredLength int64
	ConfirmedAt    time.Time
	Overwrite      bool
	Recorded       *RecordedFacts
	Admit          func(context.Context, SaveObservation) *consolecore.Error
}

// SaveObservation describes the validated input and the one duplicate check.
// A nil Replaced means no existing file was observed.
type SaveObservation struct {
	IncomingSizeBytes int64
	Replaced          *Entry
}

type Entry struct {
	Namespace   string    `json:"namespace"`
	TraceID     string    `json:"traceId"`
	SizeBytes   int64     `json:"sizeBytes"`
	ConfirmedAt time.Time `json:"confirmedAt"`
}

type Upload struct {
	Entry
	Metadata artifact.TraceMetadata
}

// New binds the store without enumerating the root or revalidating any file.
// A zero limit selects the standard import cap.
func New(root string, processor artifact.ImportProcessor, limit int64) *Store {
	if limit <= 0 || limit > artifact.HardImportLimit {
		limit = artifact.HardImportLimit
	}
	return &Store{root: root, processor: processor, limit: limit}
}

func (store *Store) Save(ctx context.Context, request SaveRequest) (Upload, *consolecore.Error) {
	namespace := request.Namespace
	if !skillidentity.ValidNamespace(namespace) {
		return Upload{}, invalidArgument(namespace)
	}
	input, domain := store.input(ctx, request.Raw, request.DeclaredLength, namespace)
	if domain != nil {
		return Upload{}, domain
	}
	confirmedAt := request.ConfirmedAt
	if confirmedAt.IsZero() {
		confirmedAt = time.Now()
	}

	collection, err := store.openNamespace(namespace, true)
	if err != nil {
		return Upload{}, storageError(namespace, err)
	}
	defer collection.Close()
	stage := ".stage-" + rand.Text()
	file, err := collection.OpenFile(stage, os.O_RDWR|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return Upload{}, storageError(namespace, err)
	}
	defer collection.Remove(stage)
	defer file.Close()

	_, copyErr := io.Copy(file, input)
	if input.err == nil && copyErr != nil {
		return Upload{}, storageError(namespace, copyErr)
	}
	if domain := input.result(request.DeclaredLength, namespace); domain != nil {
		return Upload{}, domain
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return Upload{}, storageError(namespace, err)
	}
	metadata, domain := store.validate(ctx, file)
	if domain != nil {
		return Upload{}, domain
	}
	if request.Recorded != nil && *request.Recorded != recordedFacts(metadata) {
		return Upload{}, consolecore.NewError(consolecore.CodeInvalidArgument,
			"The trace ID or recorded namespace differs from the confirmed preview.", namespace, consolecore.Details{}, nil)
	}
	if err := ctx.Err(); err != nil {
		return Upload{}, canceled(namespace, err)
	}
	filename := traceFilename(metadata.TraceID)
	observed, err := statRegular(collection, filename)
	observation := SaveObservation{IncomingSizeBytes: input.observed}
	switch {
	case err == nil:
		if !request.Overwrite {
			return Upload{}, consolecore.NewError(consolecore.CodeArtifactAlreadyExists,
				"A saved upload with this trace identity already exists in the destination.", namespace, consolecore.Details{}, nil)
		}
		replaced := entryFromInfo(namespace, metadata.TraceID, observed)
		observation.Replaced = &replaced
	case !errors.Is(err, os.ErrNotExist):
		return Upload{}, storageError(namespace, err)
	}
	if request.Admit != nil {
		if domain := request.Admit(ctx, observation); domain != nil {
			return Upload{}, domain
		}
	}

	if err := collection.Chtimes(stage, time.Time{}, confirmedAt); err != nil {
		return Upload{}, storageError(namespace, err)
	}
	if err := file.Sync(); err != nil {
		return Upload{}, storageError(namespace, err)
	}
	info, err := file.Stat()
	if err != nil {
		return Upload{}, storageError(namespace, err)
	}
	if err := file.Close(); err != nil {
		return Upload{}, storageError(namespace, err)
	}
	if err := ctx.Err(); err != nil {
		return Upload{}, canceled(namespace, err)
	}
	// Each writer publishes the copy that passed its own checks. Another
	// writer can replace it even before this request returns.
	if err := collection.Rename(stage, filename); err != nil {
		return Upload{}, storageError(namespace, err)
	}
	metadata.SizeBytes = info.Size()
	return Upload{Entry: entryFromInfo(namespace, metadata.TraceID, info), Metadata: metadata}, nil
}

// NamespaceDirectory is the storage-owned directory component used by
// namespace cleanup. A caller must still confine operations to the upload root.
func NamespaceDirectory(namespace string) (string, bool) {
	if !skillidentity.ValidNamespace(namespace) {
		return "", false
	}
	return namespacePrefix + namespace, true
}

func traceFilename(traceID string) string {
	return IDForTrace(traceID) + traceExtension
}

// IDForTrace identifies the saved copy of a recorded trace within a destination.
func IDForTrace(traceID string) string {
	digest := sha256.Sum256([]byte(traceID))
	return hex.EncodeToString(digest[:])
}

func openDirectory(info os.FileInfo, open func() (*os.Root, error)) (*os.Root, error) {
	if !info.IsDir() || info.Mode()&os.ModeType != os.ModeDir {
		return nil, errUnsafeStorage
	}
	root, err := open()
	if err != nil {
		return nil, err
	}
	opened, err := root.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		root.Close()
		if err != nil {
			return nil, err
		}
		return nil, errUnsafeStorage
	}
	return root, nil
}

func (store *Store) openRoot() (*os.Root, error) {
	if store.root == "" {
		return nil, errUnsafeStorage
	}
	absolute, err := filepath.Abs(store.root)
	if err != nil {
		return nil, err
	}
	info, err := os.Lstat(absolute)
	if err != nil {
		return nil, err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return nil, err
	}
	relative, err := filepath.Rel(absolute, resolved)
	if err != nil || relative != "." {
		return nil, errUnsafeStorage
	}
	return openDirectory(info, func() (*os.Root, error) { return os.OpenRoot(absolute) })
}

func (store *Store) openNamespace(namespace string, create bool) (*os.Root, error) {
	name, valid := NamespaceDirectory(namespace)
	if !valid {
		return nil, errUnsafeStorage
	}
	root, err := store.openRoot()
	if err != nil {
		return nil, err
	}
	defer root.Close()
	if create {
		if err := root.Mkdir(name, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			return nil, err
		}
	}
	collection, err := openCollection(root, name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errNamespaceMissing
	}
	return collection, err
}

func openCollection(root *os.Root, name string) (*os.Root, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	return openDirectory(info, func() (*os.Root, error) { return root.OpenRoot(name) })
}

func statRegular(root *os.Root, name string) (os.FileInfo, error) {
	info, err := root.Lstat(name)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errUnsafeStorage
	}
	return info, nil
}

func entryFromInfo(namespace, traceID string, info os.FileInfo) Entry {
	return Entry{Namespace: namespace, TraceID: traceID, SizeBytes: info.Size(), ConfirmedAt: info.ModTime().UTC()}
}

func validIdentity(namespace, traceID string) bool {
	return skillidentity.ValidNamespace(namespace) && strings.TrimSpace(traceID) != ""
}

func invalidArgument(scope string) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeInvalidArgument,
		"A valid trace stream or saved upload identity is required.", scope, consolecore.Details{}, nil)
}

func storageError(scope string, err error) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeLocalStorageUnavailable,
		"Saved upload storage is unavailable.", scope, consolecore.Details{}, err)
}
