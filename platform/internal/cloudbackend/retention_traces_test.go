package cloudbackend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func retentionTrace(t *testing.T, root, namespace string, id, completion int, policy string, errored bool, label string) (string, string) {
	t.Helper()
	session := retainedTestID(id)
	body := retainedTestBytes(namespace, session, retainedTestTrace, policy, errored)
	body = strings.Replace(body, "24.000000001", fmt.Sprintf("%d.000000001", completion), 1)
	body = strings.Replace(body, `"entrySkill":"echo"`, fmt.Sprintf(`"entrySkill":%q`, label), 1)
	return retainedTestWrite(t, root, namespace, retainedTestFilename(session, retainedTestTrace), body), body
}

func requireRetentionContents(t *testing.T, path, want string) {
	t.Helper()
	got, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(got, []byte(want)) {
		t.Fatalf("unexpected file at %s: %v", filepath.Base(path), err)
	}
}

func requireRetentionMissing(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("%s still exists or could not be checked: %v", filepath.Base(path), err)
	}
}

func TestRetentionTraces(t *testing.T) {
	ctx := t.Context()
	dir := t.TempDir()
	namespace := retainedTestNamespace
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	var logs bytes.Buffer
	logger := slog.New(slog.NewJSONHandler(&logs, nil))
	traces := newRetentionPass(dir, nil, logger).traces
	sel := retentionSelection{namespace, retainedTestID(111)}
	check := func(context.Context, retentionSelection) error { return nil }

	old, _ := retentionTrace(t, dir, namespace, 9, 25, "ALWAYS", false, "old")
	tieFirst, first := retentionTrace(t, dir, namespace, 1, 26, "ALWAYS", false, "tie A")
	tieSecond, second := retentionTrace(t, dir, namespace, 2, 26, "ONERROR", true, "tie B")
	newest, last := retentionTrace(t, dir, namespace, 3, 29, "ALWAYS", false, "newest")
	for i, path := range []string{newest, tieSecond, tieFirst, old} {
		mtime := time.Unix(100+int64(i), 0)
		if err := os.Chtimes(path, mtime, mtime); err != nil {
			t.Fatal(err)
		}
	}
	kept := make(map[string]string)
	for i, policy := range []string{"ONERROR", "NEVER", "UNSUPPORTED"} {
		path, body := retentionTrace(t, dir, namespace, 30+i, 24, policy, false, "grace")
		kept[path] = body
	}
	for name, body := range map[string]string{
		retainedTestFilename(retainedTestID(55), retainedTestTrace):                  "truncated",
		retainedTestFilename(retainedTestID(56), retainedTestTrace) + ".in-progress": "active",
		retainedTestFilename(retainedTestID(57), retainedTestTrace) + ".in-progress": "abandoned",
		strings.ToUpper(retainedTestFilename(retainedTestID(58), retainedTestTrace)): "noncanonical",
		"README": "unrelated",
	} {
		kept[retainedTestWrite(t, dir, namespace, name, body)] = body
	}
	other, otherBytes := retentionTrace(t, dir, "u2-other", 9, 24, "ALWAYS", false, "other")
	kept[other] = otherBytes
	symlink := filepath.Join(dir, namespace, retainedTestFilename(retainedTestID(59), retainedTestTrace))
	if err := os.Symlink(other, symlink); err == nil {
		t.Cleanup(func() {
			if info, err := os.Lstat(symlink); err != nil || info.Mode()&os.ModeSymlink == 0 {
				t.Errorf("retention removed the symlink: %v", err)
			}
		})
	}

	limit := int64(len(second) + len(last))
	got, err := traces.trim(ctx, root, sel, limit, check)
	if err != nil || got.bytes != limit || len(got.files) != 2 {
		t.Fatalf("exact fit: %+v %v", got, err)
	}
	requireRetentionMissing(t, old)
	requireRetentionMissing(t, tieFirst)
	requireRetentionContents(t, tieSecond, second)
	requireRetentionContents(t, newest, last)
	if !strings.Contains(logs.String(), "Skipped malformed retained trace") || len(first) == 0 {
		t.Fatal("malformed trace evidence was not observed")
	}
	var added, addedBody string
	traces.beforeRemove = func(_ context.Context, _ *os.Root, _ string) error {
		if added == "" {
			added, addedBody = retentionTrace(t, dir, namespace, 4, 30, "ALWAYS", false, "just finalized")
		}
		return nil
	}
	got, err = traces.trim(ctx, root, sel, 0, check)
	if err != nil || got.bytes != int64(len(addedBody)) || len(got.files) != 1 {
		t.Fatalf("fresh measurement did not include concurrent finalization: %+v %v", got, err)
	}
	requireRetentionMissing(t, tieSecond)
	requireRetentionMissing(t, newest)
	requireRetentionContents(t, added, addedBody)

	traces.beforeRemove = nil
	if got, err = traces.trim(ctx, root, sel, 0, check); err != nil || got.bytes != 0 || len(got.files) != 0 {
		t.Fatalf("zero quota: %+v %v", got, err)
	}
	for path, body := range kept {
		requireRetentionContents(t, path, body)
	}
	if got, err := traces.inventory(ctx, root, "u3-missing"); err != nil || got.bytes != 0 {
		t.Fatalf("missing directory: %+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "u4-unsafe"), []byte("not a directory"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := traces.inventory(ctx, root, "u4-unsafe"); err == nil {
		t.Fatal("non-directory scope produced a measurement")
	}
}

func TestRetentionTracesPinnedDirectory(t *testing.T) {
	for _, scenario := range []string{"directory replaced", "file vanished", "file replaced"} {
		t.Run(scenario, func(t *testing.T) {
			dir := t.TempDir()
			namespace := retainedTestNamespace
			selection := retentionSelection{namespace, retainedTestID(111)}
			old, _ := retentionTrace(t, dir, namespace, 1, 25, "ALWAYS", false, "original")
			root, err := os.OpenRoot(dir)
			if err != nil {
				t.Fatal(err)
			}
			defer root.Close()
			traces := newRetentionPass(dir, nil, slog.New(slog.DiscardHandler)).traces
			inventory, err := traces.inventory(t.Context(), root, namespace)
			if err != nil || len(inventory.files) != 1 {
				t.Fatalf("inventory: %+v %v", inventory, err)
			}
			var replacement string
			removed, err := traces.unlink(t.Context(), root, selection, inventory.directory, inventory.files[0],
				func(_ context.Context, got retentionSelection) error {
					if got != selection {
						t.Fatal("checked the wrong creation")
					}
					switch scenario {
					case "directory replaced":
						if err := root.Rename(namespace, "old-app"); err != nil {
							t.Fatal(err)
						}
						_, replacement = retentionTrace(t, dir, namespace, 1, 26, "ALWAYS", false, "new application")
					case "file vanished":
						return os.Remove(old)
					case "file replaced":
						if err := os.Rename(old, old+".held"); err != nil {
							t.Fatal(err)
						}
						_, replacement = retentionTrace(t, dir, namespace, 1, 26, "ALWAYS", false, "new file")
					}
					return nil
				})
			if err != nil || removed != (scenario == "directory replaced") {
				t.Fatalf("unlink reported %v, %v for %s", removed, err, scenario)
			}
			if replacement != "" {
				requireRetentionContents(t, old, replacement)
			} else {
				requireRetentionMissing(t, old)
			}
		})
	}
}
