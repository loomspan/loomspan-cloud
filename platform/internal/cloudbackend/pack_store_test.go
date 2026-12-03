package cloudbackend

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestPackRetentionInventory(t *testing.T) {
	store := packStore{root: t.TempDir()}
	ctx := t.Context()
	inventory, err := store.inventory(ctx, stageNamespace)
	if err != nil || len(inventory) != 0 {
		t.Fatalf("missing namespace inventory = %v, %v", inventory, err)
	}
	if _, err := store.inventory(ctx, "../outside"); err == nil {
		t.Fatal("invalid namespace was inventoried")
	}
	app := filepath.Join(store.root, stageNamespace)
	if err := os.WriteFile(app, []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := store.inventory(ctx, stageNamespace); err == nil {
		t.Fatal("non-directory namespace was inventoried")
	}
	if err := os.Remove(app); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(app, 0700); err != nil {
		t.Fatal(err)
	}
	write := func(name, data string) string {
		t.Helper()
		path := filepath.Join(app, name)
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	recent := old.Add(time.Hour)
	times := map[string]time.Time{}
	sizes := map[string]int64{}
	oldName := packFilename(sha256.Sum256([]byte("old")))
	var nextNames []string
	for _, data := range []string{"old", "newer one", "newer two with a different size"} {
		name := packFilename(sha256.Sum256([]byte(data)))
		at := recent
		if name == oldName {
			at = old
		} else {
			nextNames = append(nextNames, name)
		}
		if err := os.Chtimes(write(name, data), at, at); err != nil {
			t.Fatal(err)
		}
		times[name], sizes[name] = at, int64(len(data))
	}
	badName := packFilename(sha256.Sum256([]byte("wrong case")))
	// Use another digest so the case test also works on case-insensitive filesystems.
	write(strings.ToUpper(strings.TrimSuffix(badName, ".zip"))+".zip", "wrong case")
	write(strings.Repeat("z", sha256.Size*2)+".zip", "invalid digest")
	write(".stage-unfinished", "in progress")
	directoryName := packFilename(sha256.Sum256([]byte("directory")))
	if err := os.Mkdir(filepath.Join(app, directoryName), 0700); err != nil {
		t.Fatal(err)
	}
	t.Run("internal link", func(t *testing.T) {
		link := filepath.Join(app, packFilename(sha256.Sum256([]byte("symlink"))))
		if err := os.Symlink(oldName, link); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
	})
	inventory, err = store.inventory(ctx, stageNamespace)
	slices.Sort(nextNames)
	names := append([]string{oldName}, nextNames...)
	if err != nil || len(inventory) != len(names) {
		t.Fatalf("valid entries = %v, %v", inventory, err)
	}
	for index, name := range names {
		entry := inventory[index]
		if packFilename(entry.digest) != name || entry.info.Size() != sizes[name] ||
			!entry.info.ModTime().Equal(times[name]) {
			t.Fatalf("entry %d = %s, %d bytes at %s; want %s, %d at %s", index,
				packFilename(entry.digest), entry.info.Size(), entry.info.ModTime(), name, sizes[name], times[name])
		}
	}

	originalPath := filepath.Join(app, oldName)
	// Keep the original inode allocated while creating an equal-size substitute.
	if err := os.Rename(originalPath, filepath.Join(app, "old-held")); err != nil {
		t.Fatal(err)
	}
	replacement := []byte("new")
	if err := os.WriteFile(originalPath, replacement, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(originalPath, old, old); err != nil {
		t.Fatal(err)
	}
	if removed, err := store.removeCandidate(stageNamespace, inventory[0]); err != nil || removed {
		t.Fatalf("replaced candidate reported removal=%v, error=%v", removed, err)
	}
	if data, err := os.ReadFile(originalPath); err != nil || !bytes.Equal(data, replacement) {
		t.Fatalf("stale inventory changed the replacement ZIP: %q, %v", data, err)
	}
	if err := os.Remove(filepath.Join(app, names[1])); err != nil {
		t.Fatal(err)
	}
	if removed, err := store.removeCandidate(stageNamespace, inventory[1]); err != nil || removed {
		t.Fatalf("vanished candidate was not tolerated: %v", err)
	}
	if removed, err := store.removeCandidate(stageNamespace, inventory[2]); err != nil || !removed {
		t.Fatalf("eligible candidate reported removal=%v, error=%v", removed, err)
	}
	if _, err := os.Stat(filepath.Join(app, names[2])); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("removed candidate still exists or could not be checked: %v", err)
	}
}
