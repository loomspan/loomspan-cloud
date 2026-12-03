package cloudbackend

import (
	"bytes"
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/publicationpack"
)

type packStore struct{ root string }

var (
	errPackMissing        = errors.New("retained pack is missing")
	errPackNotRegular     = errors.New("stored pack must be a regular file")
	errPackDigestMismatch = errors.New("stored pack does not match its digest")
)

// openNamespace returns confined handles; an archive member name never reaches the filesystem.
func (store packStore) openNamespace(namespace string, create bool) (*os.Root, *os.Root, error) {
	if !cloudidentity.ValidApplicationNamespace(namespace) {
		return nil, nil, errors.New("invalid pack namespace")
	}
	packs, err := os.OpenRoot(store.root)
	if err != nil {
		return nil, nil, err
	}
	if create {
		if err := packs.Mkdir(namespace, 0700); err != nil && !errors.Is(err, os.ErrExist) {
			packs.Close()
			return nil, nil, err
		}
	}
	info, err := packs.Lstat(namespace)
	if err != nil {
		packs.Close()
		if !create && errors.Is(err, os.ErrNotExist) {
			return nil, nil, errors.Join(errPackMissing, err)
		}
		return nil, nil, err
	}
	if !info.IsDir() {
		packs.Close()
		return nil, nil, errors.New("pack namespace must be a directory")
	}
	app, err := packs.OpenRoot(namespace)
	if err != nil {
		packs.Close()
		if !create && errors.Is(err, os.ErrNotExist) {
			return nil, nil, errors.Join(errPackMissing, err)
		}
		return nil, nil, err
	}
	opened, err := app.Stat(".")
	if err != nil || !os.SameFile(info, opened) {
		app.Close()
		packs.Close()
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, errors.New("pack namespace changed while opening")
	}
	return packs, app, nil
}

// retained checks the selected ZIP's metadata while the application row is locked.
func (store packStore) retained(namespace string, digest [sha256.Size]byte) error {
	packs, app, err := store.openNamespace(namespace, false)
	if err != nil {
		return err
	}
	defer packs.Close()
	defer app.Close()
	info, err := app.Lstat(packFilename(digest))
	if errors.Is(err, os.ErrNotExist) {
		return errors.Join(errPackMissing, err)
	}
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return errPackNotRegular
	}
	return nil
}

// read opens and verifies the complete stored ZIP against its digest.
func (store packStore) read(namespace string, digest [sha256.Size]byte) ([]byte, error) {
	packs, app, err := store.openNamespace(namespace, false)
	if err != nil {
		return nil, err
	}
	defer packs.Close()
	defer app.Close()
	data, err := readStoredPack(app, packFilename(digest), digest)
	if errors.Is(err, os.ErrNotExist) {
		return nil, errors.Join(errPackMissing, err)
	}
	return data, err
}

func packFilename(digest [sha256.Size]byte) string { return hex.EncodeToString(digest[:]) + ".zip" }

type packCandidate struct {
	digest [sha256.Size]byte
	info   os.FileInfo
}

func (store packStore) inventory(ctx context.Context, namespace string) ([]packCandidate, error) {
	packs, app, err := store.openNamespace(namespace, false)
	if errors.Is(err, errPackMissing) {
		return nil, ctx.Err()
	}
	if err != nil {
		return nil, err
	}
	defer packs.Close()
	defer app.Close()
	directory, err := app.Open(".")
	if err != nil {
		return nil, err
	}
	defer directory.Close()
	names, err := directory.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	var inventory []packCandidate
	for _, name := range names {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		var digest [sha256.Size]byte
		encoded, ok := strings.CutSuffix(name, ".zip")
		if !ok || len(encoded) != hex.EncodedLen(len(digest)) {
			continue
		}
		if _, err := hex.Decode(digest[:], []byte(encoded)); err != nil || name != packFilename(digest) {
			continue
		}
		info, err := app.Lstat(name)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if info.Mode().IsRegular() {
			inventory = append(inventory, packCandidate{digest, info})
		}
	}
	slices.SortFunc(inventory, func(a, b packCandidate) int {
		if order := a.info.ModTime().Compare(b.info.ModTime()); order != 0 {
			return order
		}
		return cmp.Compare(a.info.Name(), b.info.Name())
	})
	return inventory, ctx.Err()
}

// removeCandidate runs under the application row lock shared with Stage and Publish.
func (store packStore) removeCandidate(namespace string, candidate packCandidate) (bool, error) {
	packs, app, err := store.openNamespace(namespace, false)
	if errors.Is(err, errPackMissing) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	defer packs.Close()
	defer app.Close()
	name := packFilename(candidate.digest)
	info, err := app.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(candidate.info, info) ||
		info.Size() != candidate.info.Size() || !info.ModTime().Equal(candidate.info.ModTime()) {
		return false, nil
	}
	err = app.Remove(name)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return err == nil, err
}

func readStoredPack(root *os.Root, filename string, digest [sha256.Size]byte) ([]byte, error) {
	info, err := root.Lstat(filename)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, errPackNotRegular
	}
	file, err := root.Open(filename)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if !os.SameFile(info, opened) || !opened.Mode().IsRegular() {
		return nil, errors.New("stored pack changed while opening")
	}
	data, err := io.ReadAll(io.LimitReader(file, publicationpack.MaxZIPBytes+1))
	if err != nil {
		return nil, err
	}
	if len(data) > publicationpack.MaxZIPBytes || sha256.Sum256(data) != digest {
		return nil, errPackDigestMismatch
	}
	return data, nil
}

// ensure is called under the application row lock before SQL points at the ZIP.
func (store packStore) ensure(namespace string, digest [sha256.Size]byte, data []byte) error {
	packs, app, err := store.openNamespace(namespace, true)
	if err != nil {
		return err
	}
	defer packs.Close()
	defer app.Close()
	filename := packFilename(digest)
	switch retained, err := readStoredPack(app, filename, digest); {
	case err == nil:
		if !bytes.Equal(retained, data) {
			return errors.New("stored pack bytes differ from upload")
		}
	case errors.Is(err, os.ErrNotExist):
		if err := publishPackFile(app, filename, data); err != nil {
			return err
		}
	default:
		return err
	}
	if err := syncPackDirectory(app); err != nil {
		return err
	}
	return syncPackDirectory(packs)
}

func publishPackFile(app *os.Root, filename string, data []byte) error {
	name := ".stage-" + rand.Text()
	file, err := app.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer app.Remove(name)
	_, writeErr := file.Write(data)
	var syncErr error
	if writeErr == nil {
		syncErr = file.Sync()
	}
	if err := errors.Join(writeErr, syncErr, file.Close()); err != nil {
		return fmt.Errorf("write temporary pack: %w", err)
	}
	return app.Rename(name, filename)
}

func syncPackDirectory(root *os.Root) error {
	// The deployed Linux filesystem supports syncing directory entries.
	// Windows does not expose directory syncing through os.File.Sync.
	if runtime.GOOS == "windows" {
		return nil
	}
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	return directory.Sync()
}
