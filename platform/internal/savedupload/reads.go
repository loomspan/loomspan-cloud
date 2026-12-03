package savedupload

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"math"
	"os"
	"sort"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/skillidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

// Namespaces discovers collections with at least one committed original.
func (store *Store) Namespaces() ([]string, *consolecore.Error) {
	root, err := store.openRoot()
	if err != nil {
		return nil, storageError("", err)
	}
	defer root.Close()
	directories, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, storageError("", err)
	}
	namespaces := []string{}
	for _, directory := range directories {
		namespace, hasPrefix := strings.CutPrefix(directory.Name(), namespacePrefix)
		if !hasPrefix || !directory.IsDir() || !skillidentity.ValidNamespace(namespace) {
			continue
		}
		collection, err := openCollection(root, directory.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, storageError(namespace, err)
		}
		names, err := committedFilenames(collection)
		collection.Close()
		if err != nil {
			return nil, storageError(namespace, err)
		}
		if len(names) > 0 {
			namespaces = append(namespaces, namespace)
		}
	}
	return namespaces, nil
}

func (store *Store) List(namespace string) ([]Entry, *consolecore.Error) {
	if !skillidentity.ValidNamespace(namespace) {
		return nil, invalidArgument(namespace)
	}
	entries := []Entry{}
	collection, err := store.openNamespace(namespace, false)
	if errors.Is(err, errNamespaceMissing) {
		return entries, nil
	}
	if err != nil {
		return nil, storageError(namespace, err)
	}
	defer collection.Close()
	names, err := committedFilenames(collection)
	if err != nil {
		return nil, storageError(namespace, err)
	}
	for _, name := range names {
		file, info, err := openRegular(collection, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, storageError(namespace, err)
		}
		identity, domain := traceanalysis.ReadSavedIdentity(file)
		file.Close()
		if domain != nil {
			return nil, storageError(namespace, domain)
		}
		if traceFilename(identity.TraceID) != name {
			return nil, storageError(namespace, errUnsafeStorage)
		}
		entries = append(entries, entryFromInfo(namespace, identity.TraceID, info))
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].TraceID < entries[j].TraceID })
	return entries, nil
}

// Usage measures committed originals without consulting the reader version.
func (store *Store) Usage(namespace string) (int64, *consolecore.Error) {
	if !skillidentity.ValidNamespace(namespace) {
		return 0, invalidArgument(namespace)
	}
	collection, err := store.openNamespace(namespace, false)
	if errors.Is(err, errNamespaceMissing) {
		return 0, nil
	}
	if err != nil {
		return 0, storageError(namespace, err)
	}
	defer collection.Close()
	names, err := committedFilenames(collection)
	if err != nil {
		return 0, storageError(namespace, err)
	}
	var usage int64
	for _, name := range names {
		info, err := statRegular(collection, name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return 0, storageError(namespace, err)
		}
		if info.Size() > math.MaxInt64-usage {
			return 0, storageError(namespace, errors.New("saved upload usage exceeds the supported range"))
		}
		usage += info.Size()
	}
	return usage, nil
}

// OpenRaw returns a seekable snapshot with size and confirmation time measured
// on the selected handle. The caller closes the file.
func (store *Store) OpenRaw(namespace, traceID string) (io.ReadSeekCloser, Entry, *consolecore.Error) {
	file, snapshot, domain := store.openSnapshot(namespace, traceID)
	if domain != nil {
		return nil, Entry{}, domain
	}
	return file, entryFromInfo(namespace, traceID, snapshot), nil
}

// OpenRawRange returns the opened original and the identity of that copy.
func (store *Store) OpenRawRange(namespace, uploadID string) (traceanalysis.RawSnapshot, *consolecore.Error) {
	file, info, domain := store.openSnapshotByID(namespace, uploadID)
	if domain != nil {
		return traceanalysis.RawSnapshot{}, domain
	}
	identity, err := fileIdentity(file, info)
	if err != nil {
		file.Close()
		return traceanalysis.RawSnapshot{}, storageError(namespace, err)
	}
	return traceanalysis.NewRawSnapshot(file, identity, info), nil
}

func (store *Store) openSnapshot(namespace, traceID string) (*os.File, os.FileInfo, *consolecore.Error) {
	if !validIdentity(namespace, traceID) {
		return nil, nil, invalidArgument(namespace)
	}
	return store.openSnapshotByID(namespace, IDForTrace(traceID))
}

func validUploadID(uploadID string) bool {
	if len(uploadID) != sha256.Size*2 || strings.ToLower(uploadID) != uploadID {
		return false
	}
	_, err := hex.DecodeString(uploadID)
	return err == nil
}

func (store *Store) openSnapshotByID(namespace, uploadID string) (*os.File, os.FileInfo, *consolecore.Error) {
	if !skillidentity.ValidNamespace(namespace) || !validUploadID(uploadID) {
		return nil, nil, invalidArgument(namespace)
	}
	collection, err := store.openNamespace(namespace, false)
	if err != nil {
		return nil, nil, entryError(namespace, err)
	}
	defer collection.Close()
	file, info, err := openRegular(collection, uploadID+traceExtension)
	if err != nil {
		return nil, nil, entryError(namespace, err)
	}
	return file, info, nil
}

func (store *Store) Inspect(ctx context.Context, namespace, traceID string) (Upload, *consolecore.Error) {
	if ctx == nil {
		return Upload{}, invalidArgument(namespace)
	}
	if err := ctx.Err(); err != nil {
		return Upload{}, canceled(namespace, err)
	}
	file, entry, domain := store.OpenRaw(namespace, traceID)
	if domain != nil {
		return Upload{}, domain
	}
	defer file.Close()
	metadata, domain := store.validate(ctx, file)
	if domain != nil {
		return Upload{}, domain
	}
	if metadata.TraceID != traceID {
		return Upload{}, storageError(namespace, errUnsafeStorage)
	}
	metadata.SizeBytes = entry.SizeBytes
	return Upload{Entry: entry, Metadata: metadata}, nil
}

func (store *Store) Delete(namespace, traceID string) *consolecore.Error {
	if !validIdentity(namespace, traceID) {
		return invalidArgument(namespace)
	}
	return store.DeleteByID(namespace, IDForTrace(traceID))
}

func (store *Store) DeleteByID(namespace, uploadID string) *consolecore.Error {
	if !skillidentity.ValidNamespace(namespace) || !validUploadID(uploadID) {
		return invalidArgument(namespace)
	}
	collection, err := store.openNamespace(namespace, false)
	if err != nil {
		return entryError(namespace, err)
	}
	defer collection.Close()
	return entryErrorIfFailed(namespace, removeCommitted(collection, uploadID+traceExtension, (*os.Root).Remove))
}

type DeleteAllResult struct {
	DeletedCount int `json:"deletedCount"`
	FailedCount  int `json:"failedCount"`
}

func (store *Store) DeleteAll() (DeleteAllResult, *consolecore.Error) {
	return store.deleteAll((*os.Root).Remove)
}

func (store *Store) deleteAll(remove func(*os.Root, string) error) (DeleteAllResult, *consolecore.Error) {
	var result DeleteAllResult
	root, err := store.openRoot()
	if err != nil {
		return result, storageError("", err)
	}
	defer root.Close()
	directories, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return result, storageError("", err)
	}
	var scanFailure *consolecore.Error
	for _, directory := range directories {
		namespace, hasPrefix := strings.CutPrefix(directory.Name(), namespacePrefix)
		if !hasPrefix || !directory.IsDir() || !skillidentity.ValidNamespace(namespace) {
			continue
		}
		collection, err := openCollection(root, directory.Name())
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err == nil {
			var names []string
			names, err = committedFilenames(collection)
			for _, name := range names {
				if removeCommitted(collection, name, remove) != nil {
					result.FailedCount++
				} else {
					result.DeletedCount++
				}
			}
			collection.Close()
		}
		if err != nil && scanFailure == nil {
			scanFailure = storageError(namespace, err)
		}
	}
	return result, scanFailure
}

func entryErrorIfFailed(namespace string, err error) *consolecore.Error {
	if err == nil {
		return nil
	}
	return entryError(namespace, err)
}

func removeCommitted(collection *os.Root, name string, remove func(*os.Root, string) error) error {
	if _, err := statRegular(collection, name); err != nil {
		return err
	}
	return remove(collection, name)
}

func committedFilenames(collection *os.Root) ([]string, error) {
	entries, err := fs.ReadDir(collection.FS(), ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		digest, hasExtension := strings.CutSuffix(entry.Name(), traceExtension)
		if !hasExtension || len(digest) != 2*sha256.Size || !entry.Type().IsRegular() || digest != strings.ToLower(digest) {
			continue
		}
		if _, err := hex.DecodeString(digest); err == nil {
			names = append(names, entry.Name())
		}
	}
	return names, nil
}

func openRegular(root *os.Root, name string) (*os.File, os.FileInfo, error) {
	for {
		info, err := statRegular(root, name)
		if err != nil {
			return nil, nil, err
		}
		file, err := root.Open(name)
		if err != nil {
			return nil, nil, err
		}
		opened, err := file.Stat()
		if err == nil && os.SameFile(info, opened) {
			return file, opened, nil
		}
		file.Close()
		if err != nil {
			return nil, nil, err
		}
		// A replacement can win between Lstat and Open. Re-resolve the
		// selected name before returning a handle.
	}
}

func entryError(namespace string, err error) *consolecore.Error {
	if errors.Is(err, errNamespaceMissing) || errors.Is(err, os.ErrNotExist) {
		return consolecore.NewError(consolecore.CodeNotFound,
			"The saved upload was not found.", namespace, consolecore.Details{}, nil)
	}
	return storageError(namespace, err)
}
