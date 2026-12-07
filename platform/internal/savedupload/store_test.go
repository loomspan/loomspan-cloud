package savedupload

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/frameworktest"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const fixtureID = "trace-single-attempt-success"
const destination = "destination"

var confirmed = time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)

func fixture(t *testing.T) []byte {
	t.Helper()
	return frameworktest.Trace(t, "single-attempt-success")
}

func TestSavedUploadRoundTrip(t *testing.T) {
	root := temporaryRoot(t)
	original := fixture(t)
	replacement := bytes.ReplaceAll(original, []byte("\n"), []byte("\r\n"))
	sourceRoot := t.TempDir()
	originalPath := filepath.Join(sourceRoot, "original.ndjson")
	replacementPath := filepath.Join(sourceRoot, "replacement.ndjson")
	for path, data := range map[string][]byte{originalPath: original, replacementPath: replacement} {
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	store := testStore(t, root)
	request := sourceRequest(t, originalPath, original, confirmed)
	saved, domain := store.Save(t.Context(), request)
	requireSuccess(t, domain)
	if saved.TraceID != fixtureID || saved.Metadata.EntryNamespace != "default" || saved.Namespace != destination ||
		saved.SizeBytes != int64(len(original)) || !saved.ConfirmedAt.Equal(confirmed) {
		t.Fatalf("saved upload = %+v", saved)
	}
	other, domain := store.Save(t.Context(), saveRequest("other", original, confirmed))
	requireSuccess(t, domain)
	restarted := testStore(t, root)
	requireNamespaces(t, restarted, []string{destination, "other"})
	requireCurrent(t, restarted, saved.Entry, original)
	inspected, domain := restarted.Inspect(t.Context(), destination, IDForTrace(fixtureID))
	requireSuccess(t, domain)
	if !reflect.DeepEqual(inspected, saved) {
		t.Fatalf("inspection = %+v, save = %+v", inspected, saved)
	}

	nextTime := confirmed.Add(time.Minute)
	next := sourceRequest(t, replacementPath, replacement, nextTime)
	_, domain = restarted.Save(t.Context(), next)
	requireCode(t, domain, consolecore.CodeArtifactAlreadyExists)
	requireCurrent(t, restarted, saved.Entry, original)
	next = sourceRequest(t, replacementPath, replacement, nextTime)
	next.Overwrite = true
	replaced, domain := restarted.Save(t.Context(), next)
	requireSuccess(t, domain)
	if replaced.SizeBytes != int64(len(replacement)) || replaced.SizeBytes == saved.SizeBytes ||
		!replaced.ConfirmedAt.Equal(nextTime) {
		t.Fatalf("replacement = %+v", replaced)
	}
	requireCurrent(t, restarted, replaced.Entry, replacement)
	requireSuccess(t, restarted.DeleteByID(destination, IDForTrace(fixtureID)))
	requireNamespaces(t, restarted, []string{"other"})
	requireCurrent(t, restarted, other.Entry, original)
	for path, want := range map[string][]byte{originalPath: original, replacementPath: replacement} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("source %s changed: %v", path, err)
		}
	}
}

func TestSavedUploadRejectionPreservesPreviousCopy(t *testing.T) {
	root := temporaryRoot(t)
	store := testStore(t, root)
	data := fixture(t)
	preview, domain := store.Preview(t.Context(), bytes.NewReader(data), -1)
	requireSuccess(t, domain)
	if preview.TraceID != fixtureID || preview.EntryNamespace != "default" || preview.SizeBytes != int64(len(data)) {
		t.Fatalf("preview = %+v", preview)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("preview touched the saved directory: %v, %v", entries, err)
	}
	header, _, _ := bytes.Cut(data, []byte("\n"))
	malformed := append(bytes.Clone(header), []byte("\n{\n")...)
	_, expected := store.validate(t.Context(), bytes.NewReader(malformed))
	requireCode(t, expected, consolecore.CodeInvalidArtifact)
	for _, overwrite := range []bool{false, true} {
		var saved Upload
		if overwrite {
			saved, domain = store.Save(t.Context(), saveRequest(destination, data, confirmed))
			requireSuccess(t, domain)
		}
		request := saveRequest(destination, malformed, confirmed.Add(time.Minute))
		request.Overwrite = overwrite
		_, got := store.Save(t.Context(), request)
		if got == nil || got.Code != expected.Code || got.Message != expected.Message || !reflect.DeepEqual(got.Details, expected.Details) {
			t.Fatalf("processor diagnostic changed: got %+v, want %+v", got, expected)
		}
		if overwrite {
			requireCurrent(t, store, saved.Entry, data)
		} else {
			requireNamespaces(t, store, []string{})
			_, _, domain := store.OpenRaw(destination, IDForTrace(fixtureID))
			requireCode(t, domain, consolecore.CodeNotFound)
		}
		requireNoStages(t, root)
	}
}

func TestSavedUploadRejectedAdmission(t *testing.T) {
	root := temporaryRoot(t)
	data := fixture(t)
	replacement := bytes.ReplaceAll(data, []byte("\n"), []byte("\r\n"))
	store := New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, frameworktest.CompatibilityVersion(t)), int64(len(replacement)))
	saved, domain := store.Save(t.Context(), saveRequest(destination, data, confirmed))
	requireSuccess(t, domain)
	preview, domain := store.Preview(t.Context(), bytes.NewReader(replacement), -1)
	requireSuccess(t, domain)
	if preview.SizeBytes != int64(len(replacement)) {
		t.Fatalf("limit-sized preview = %+v", preview)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rejection := consolecore.NewError(consolecore.CodeLimitExceeded, "fixture admission rejected", "", consolecore.Details{}, nil)
	for _, expected := range []*consolecore.Error{rejection, nil} {
		calls := 0
		request := saveRequest(destination, replacement, confirmed.Add(time.Minute))
		request.Overwrite = true
		request.Admit = func(_ context.Context, observed SaveObservation) *consolecore.Error {
			calls++
			if observed.Replaced == nil || *observed.Replaced != saved.Entry || observed.IncomingSizeBytes != int64(len(replacement)) {
				t.Fatalf("admission observation = %+v", observed)
			}
			requireCurrent(t, store, saved.Entry, data)
			if expected == nil {
				cancel()
			}
			return expected
		}
		_, got := store.Save(ctx, request)
		if calls != 1 || (expected != nil && got != expected) ||
			(expected == nil && !errors.Is(got, context.Canceled)) {
			t.Fatalf("admission calls = %d, diagnostic = %v", calls, got)
		}
		requireCurrent(t, store, saved.Entry, data)
		requireNoStages(t, root)
	}

	oversize := append(bytes.Clone(replacement), ' ')
	request := saveRequest(destination, oversize, confirmed)
	request.Overwrite = true
	request.DeclaredLength = -1
	_, domain = store.Save(t.Context(), request)
	requireCode(t, domain, consolecore.CodeLimitExceeded)
	_, domain = store.Preview(t.Context(), bytes.NewReader(oversize), -1)
	requireCode(t, domain, consolecore.CodeLimitExceeded)
	request = saveRequest(destination, data, confirmed)
	request.Overwrite = true
	request.DeclaredLength--
	_, domain = store.Save(t.Context(), request)
	requireCode(t, domain, consolecore.CodeInvalidArtifact)
	readFailure := errors.New("fixture read failed")
	request.Raw = io.MultiReader(bytes.NewReader(data), failingReader{readFailure})
	request.DeclaredLength = -1
	_, domain = store.Save(t.Context(), request)
	if domain == nil || !errors.Is(domain, readFailure) || domain.Code == consolecore.CodeInvalidArtifact {
		t.Fatalf("stream I/O classified as processor rejection: %v", domain)
	}
	requireCurrent(t, store, saved.Entry, data)
	requireNoStages(t, root)
}

type failingReader struct{ err error }

func (reader failingReader) Read([]byte) (int, error) { return 0, reader.err }

func TestSavedUploadVersionMismatch(t *testing.T) {
	root := temporaryRoot(t)
	data := fixture(t)
	store := testStore(t, root)
	saved, domain := store.Save(t.Context(), saveRequest(destination, data, confirmed))
	requireSuccess(t, domain)
	const nextVersion = "next-reader"
	restarted := New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, nextVersion), 0)
	requireNamespaces(t, restarted, []string{destination})
	requireCurrent(t, restarted, saved.Entry, data)
	_, domain = restarted.Inspect(t.Context(), destination, IDForTrace(fixtureID))
	requireCode(t, domain, consolecore.CodeIncompatibleArtifact)
	if domain.Details.ObservedCompatibilityVersion != frameworktest.CompatibilityVersion(t) || domain.Details.ExpectedCompatibilityVersion != nextVersion {
		t.Fatalf("version diagnostic = %+v", domain.Details)
	}
	requireCurrent(t, restarted, saved.Entry, data)
	requireSuccess(t, restarted.DeleteByID(destination, IDForTrace(fixtureID)))
	requireNamespaces(t, testStore(t, root), []string{})
	usage, domain := restarted.Usage(destination)
	requireSuccess(t, domain)
	if usage != 0 {
		t.Fatalf("usage after deletion = %d", usage)
	}
}

func TestSavedUploadConcurrentSaves(t *testing.T) {
	original := fixture(t)
	crlf := bytes.ReplaceAll(original, []byte("\n"), []byte("\r\n"))
	for _, name := range []string{"first-saves", "confirmed-overwrites"} {
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			var writers sync.WaitGroup
			defer func() {
				cancel()
				writers.Wait()
			}()
			root := temporaryRoot(t)
			stores := []*Store{testStore(t, root), testStore(t, root)}
			overwrite := name == "confirmed-overwrites"
			var seed Upload
			if overwrite {
				var domain *consolecore.Error
				seed, domain = stores[0].Save(ctx, saveRequest(destination, original, confirmed))
				requireSuccess(t, domain)
			}
			type outcome struct {
				saved  Upload
				domain *consolecore.Error
			}
			release := []chan struct{}{make(chan struct{}), make(chan struct{})}
			checked := []chan SaveObservation{make(chan SaveObservation, 1), make(chan SaveObservation, 1)}
			finished := []chan outcome{make(chan outcome, 1), make(chan outcome, 1)}
			data := [][]byte{original, crlf}
			// The last rename has the earlier confirmation.
			confirmation := []time.Time{confirmed.Add(2 * time.Minute), confirmed.Add(time.Minute)}
			for i, store := range stores {
				writers.Go(func() {
					request := saveRequest(destination, data[i], confirmation[i])
					request.Overwrite = overwrite
					request.Admit = func(ctx context.Context, observed SaveObservation) *consolecore.Error {
						checked[i] <- observed
						select {
						case <-release[i]:
							return nil
						case <-ctx.Done():
							return canceled(destination, ctx.Err())
						}
					}
					saved, domain := store.Save(ctx, request)
					finished[i] <- outcome{saved, domain}
				})
			}
			for i := range stores {
				select {
				case observed := <-checked[i]:
					if observed.IncomingSizeBytes != int64(len(data[i])) ||
						(!overwrite && observed.Replaced != nil) ||
						(overwrite && (observed.Replaced == nil || *observed.Replaced != seed.Entry)) {
						t.Fatalf("writer %d observed %+v", i, observed)
					}
				case result := <-finished[i]:
					t.Fatalf("writer %d failed before observing current copy: %v", i, result.domain)
				case <-ctx.Done():
					t.Fatal("writer did not reach duplicate check")
				}
			}
			if overwrite {
				requireCurrent(t, stores[0], seed.Entry, original)
			} else {
				requireNamespaces(t, stores[0], []string{})
				usage, domain := stores[0].Usage(destination)
				requireSuccess(t, domain)
				if usage != 0 {
					t.Fatalf("staged bytes counted as usage: %d", usage)
				}
			}
			finish := func(i int) Upload {
				t.Helper()
				close(release[i])
				select {
				case result := <-finished[i]:
					requireSuccess(t, result.domain)
					if result.saved.SizeBytes != int64(len(data[i])) || !result.saved.ConfirmedAt.Equal(confirmation[i]) {
						t.Fatalf("writer %d saved %+v", i, result.saved)
					}
					return result.saved
				case <-ctx.Done():
					t.Fatalf("writer %d did not finish", i)
					return Upload{}
				}
			}
			first := finish(0)
			requireCurrent(t, stores[1], first.Entry, original)
			snapshot, entry, domain := stores[1].OpenRaw(destination, IDForTrace(fixtureID))
			requireSuccess(t, domain)
			defer snapshot.Close()
			if entry.Size() != first.SizeBytes || !entry.ModTime().Equal(first.ConfirmedAt) {
				t.Fatalf("open descriptor = %+v, want %+v", entry, first.Entry)
			}
			second := finish(1)
			requireCurrent(t, stores[0], second.Entry, crlf)
			requireBytes(t, snapshot, original)
			requireNoStages(t, root)
		})
	}
}

func TestSavedUploadConfinesPathsAndIgnoresStages(t *testing.T) {
	root, outside := temporaryRoot(t), t.TempDir()
	original := fixture(t)
	store := testStore(t, root)
	const namespace = "con"
	collection, _ := NamespaceDirectory(namespace)
	collectionPath := filepath.Join(root, collection)
	destinationPath := filepath.Join(root, "ns-empty")
	sentinel := filepath.Join(outside, "sentinel")
	unrelated := filepath.Join(root, "unrelated")
	if err := os.Mkdir(destinationPath, 0700); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{sentinel, unrelated, filepath.Join(destinationPath, ".stage-orphan"), filepath.Join(destinationPath, "manifest.ndjson")} {
		if err := os.WriteFile(path, original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	_, domain := store.Save(t.Context(), saveRequest("../outside", original, confirmed))
	requireCode(t, domain, consolecore.CodeInvalidArgument)
	requireNamespaces(t, store, []string{})

	ids := []string{"../sentinel", "Name", "name", strings.Repeat("long", 100)}
	var expectedUsage int64
	for _, traceID := range ids {
		encoded, err := json.Marshal(traceID)
		if err != nil {
			t.Fatal(err)
		}
		data := bytes.ReplaceAll(original, []byte(`"traceId":"`+fixtureID+`"`), append([]byte(`"traceId":`), encoded...))
		saved, domain := store.Save(t.Context(), saveRequest(namespace, data, confirmed))
		requireSuccess(t, domain)
		if saved.TraceID != traceID {
			t.Fatalf("saved trace ID = %q, want %q", saved.TraceID, traceID)
		}
		raw, entry, domain := store.OpenRaw(namespace, saved.UploadID)
		requireSuccess(t, domain)
		requireBytes(t, raw, data)
		raw.Close()
		expectedUsage += entry.Size()
	}
	for _, file := range []string{".stage-orphan", "record-index.ndjson"} {
		if err := os.WriteFile(filepath.Join(collectionPath, file), original, 0600); err != nil {
			t.Fatal(err)
		}
	}
	requireNamespaces(t, store, []string{namespace})
	list, domain := store.List(namespace)
	requireSuccess(t, domain)
	if len(list) != len(ids) {
		t.Fatalf("listed entries = %+v", list)
	}
	usage, domain := store.Usage(namespace)
	requireSuccess(t, domain)
	if usage != expectedUsage {
		t.Fatalf("usage = %d, want %d", usage, expectedUsage)
	}
	requireSuccess(t, store.DeleteByID(namespace, IDForTrace(ids[0])))
	for _, path := range []string{sentinel, unrelated, filepath.Join(collectionPath, ".stage-orphan")} {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, original) {
			t.Fatalf("unrelated file %s changed: %v", path, err)
		}
	}

	t.Run("indirect-storage", func(t *testing.T) {
		linkedNamespace := filepath.Join(root, "ns-linked")
		if err := os.Symlink(outside, linkedNamespace); err != nil {
			t.Skipf("cannot create a directory symlink: %v", err)
		}
		_, domain := store.Save(t.Context(), saveRequest("linked", original, confirmed))
		requireCode(t, domain, consolecore.CodeLocalStorageUnavailable)
		linkedRoot := filepath.Join(t.TempDir(), "linked")
		if err := os.Symlink(root, linkedRoot); err != nil {
			t.Fatal(err)
		}
		_, domain = testStore(t, linkedRoot).Namespaces()
		requireCode(t, domain, consolecore.CodeLocalStorageUnavailable)
		linkedFile := filepath.Join(collectionPath, traceFilename("file-link"))
		if err := os.Symlink(sentinel, linkedFile); err != nil {
			t.Fatal(err)
		}
		_, _, domain = store.OpenRaw(namespace, IDForTrace("file-link"))
		requireCode(t, domain, consolecore.CodeLocalStorageUnavailable)
		requireCode(t, store.DeleteByID(namespace, IDForTrace("file-link")), consolecore.CodeLocalStorageUnavailable)
		if got, err := os.ReadFile(sentinel); err != nil || !bytes.Equal(got, original) {
			t.Fatalf("sentinel changed: %v", err)
		}
	})
}

func TestSavedUploadDeleteAllContinues(t *testing.T) {
	root := temporaryRoot(t)
	store := testStore(t, root)
	raw := fixture(t)
	for _, namespace := range []string{"a-first", "b-middle"} {
		_, domain := store.Save(t.Context(), saveRequest(namespace, raw, confirmed))
		requireSuccess(t, domain)
	}
	collection := filepath.Join(root, "ns-c-last")
	if err := os.Mkdir(collection, 0700); err != nil {
		t.Fatal(err)
	}
	brokenHeader := filepath.Join(collection, traceFilename("broken-header"))
	paths := []string{
		filepath.Join(t.TempDir(), "disk-source.ndjson"),
		filepath.Join(t.TempDir(), "transient-sentinel"),
		filepath.Join(root, "unrelated"),
		filepath.Join(collection, ".stage-orphan"),
	}
	for _, path := range paths {
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(brokenHeader, []byte("unreadable trace header"), 0600); err != nil {
		t.Fatal(err)
	}
	var attempts []string
	result, domain := store.deleteAll(func(collection *os.Root, name string) error {
		relative, err := filepath.Rel(root, collection.Name())
		if err != nil {
			return err
		}
		attempts = append(attempts, filepath.ToSlash(filepath.Join(relative, name)))
		if len(attempts) == 2 {
			return errors.New("test removal failure")
		}
		return collection.Remove(name)
	})
	requireSuccess(t, domain)
	wantAttempts := []string{
		"ns-a-first/" + traceFilename(fixtureID),
		"ns-b-middle/" + traceFilename(fixtureID),
		"ns-c-last/" + traceFilename("broken-header"),
	}
	if result != (DeleteAllResult{DeletedCount: 2, FailedCount: 1}) || !reflect.DeepEqual(attempts, wantAttempts) {
		t.Fatalf("bulk removal = %+v, attempted %v", result, attempts)
	}
	entries, domain := store.List("b-middle")
	requireSuccess(t, domain)
	if len(entries) != 1 || entries[0].TraceID != fixtureID || entries[0].SizeBytes != int64(len(raw)) {
		t.Fatalf("surviving collection = %+v", entries)
	}
	remaining, err := os.ReadFile(filepath.Join(root, wantAttempts[1]))
	if err != nil || !bytes.Equal(remaining, raw) {
		t.Fatalf("failed item changed: %v", err)
	}
	result, domain = store.DeleteAll()
	requireSuccess(t, domain)
	if result != (DeleteAllResult{DeletedCount: 1}) {
		t.Fatalf("bulk retry = %+v", result)
	}
	result, domain = store.DeleteAll()
	requireSuccess(t, domain)
	if result != (DeleteAllResult{}) {
		t.Fatalf("empty bulk retry = %+v", result)
	}
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(content, raw) {
			t.Fatalf("bulk removal changed %s: %v", filepath.Base(path), err)
		}
	}
}

func TestSavedUploadDeleteAllReportsCollectionScanFailure(t *testing.T) {
	root := temporaryRoot(t)
	store := testStore(t, root)
	for _, namespace := range []string{"a-first", "b-unavailable", "c-last"} {
		_, domain := store.Save(t.Context(), saveRequest(namespace, fixture(t), confirmed))
		requireSuccess(t, domain)
	}
	unavailable := filepath.Join(root, "ns-b-unavailable")
	result, domain := store.deleteAll(func(root *os.Root, name string) error {
		if filepath.Base(root.Name()) == "ns-a-first" {
			if err := os.Rename(unavailable, unavailable+".held"); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(unavailable, []byte("non-directory"), 0600); err != nil {
				t.Fatal(err)
			}
		}
		return root.Remove(name)
	})
	requireCode(t, domain, consolecore.CodeLocalStorageUnavailable)
	if result != (DeleteAllResult{DeletedCount: 2}) {
		t.Fatalf("scan failure lost partial counts: %+v", result)
	}
	if err := os.Remove(unavailable); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(unavailable+".held", unavailable); err != nil {
		t.Fatal(err)
	}
	result, domain = store.DeleteAll()
	requireSuccess(t, domain)
	if result != (DeleteAllResult{DeletedCount: 1}) {
		t.Fatalf("retry after a failed scan = %+v", result)
	}
}

func testStore(t *testing.T, root string) *Store {
	t.Helper()
	return New(root, traceanalysis.NewServiceForCompatibilityVersion(nil, frameworktest.CompatibilityVersion(t)), 0)
}

func temporaryRoot(t *testing.T) string {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return root
}

func saveRequest(namespace string, data []byte, confirmedAt time.Time) SaveRequest {
	return SaveRequest{Namespace: namespace, Raw: bytes.NewReader(data), DeclaredLength: int64(len(data)), ConfirmedAt: confirmedAt}
}

func sourceRequest(t *testing.T, path string, data []byte, confirmedAt time.Time) SaveRequest {
	t.Helper()
	source, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { source.Close() })
	request := saveRequest(destination, data, confirmedAt)
	request.Raw = source
	return request
}

func requireSuccess(t *testing.T, domain *consolecore.Error) {
	t.Helper()
	if domain != nil {
		t.Fatalf("unexpected diagnostic: %v (%v)", domain, domain.Unwrap())
	}
}

func requireCode(t *testing.T, domain *consolecore.Error, code consolecore.Code) {
	t.Helper()
	if domain == nil || domain.Code != code {
		t.Fatalf("diagnostic = %#v, want %s", domain, code)
	}
}

func requireNamespaces(t *testing.T, store *Store, wanted []string) {
	t.Helper()
	namespaces, domain := store.Namespaces()
	requireSuccess(t, domain)
	if !reflect.DeepEqual(namespaces, wanted) {
		t.Fatalf("namespaces = %v, want %v", namespaces, wanted)
	}
}

func requireCurrent(t *testing.T, store *Store, wanted Entry, wantData []byte) {
	t.Helper()
	list, domain := store.List(wanted.Namespace)
	requireSuccess(t, domain)
	if len(list) != 1 || list[0] != wanted {
		t.Fatalf("listed entries = %+v, want %+v", list, wanted)
	}
	usage, domain := store.Usage(wanted.Namespace)
	requireSuccess(t, domain)
	if usage != wanted.SizeBytes {
		t.Fatalf("usage = %d, want %d", usage, wanted.SizeBytes)
	}
	raw, entry, domain := store.OpenRaw(wanted.Namespace, wanted.UploadID)
	requireSuccess(t, domain)
	defer raw.Close()
	if entry.Size() != wanted.SizeBytes || !entry.ModTime().Equal(wanted.ConfirmedAt) {
		t.Fatalf("raw descriptor = %+v, want %+v", entry, wanted)
	}
	requireBytes(t, raw, wantData)
}

func requireBytes(t *testing.T, raw io.ReadSeeker, wanted []byte) {
	t.Helper()
	if _, err := raw.Seek(0, io.SeekStart); err != nil {
		t.Fatal(err)
	}
	first := make([]byte, 23)
	if _, err := io.ReadFull(raw, first); err != nil {
		t.Fatal(err)
	}
	if _, err := raw.Seek(int64(len(first)), io.SeekStart); err != nil {
		t.Fatal(err)
	}
	rest, err := io.ReadAll(raw)
	if err != nil || !bytes.Equal(append(first, rest...), wanted) {
		t.Fatalf("downloaded bytes differ: read error %v", err)
	}
}

func requireNoStages(t *testing.T, root string) {
	t.Helper()
	stages, err := filepath.Glob(filepath.Join(root, "*", ".stage-*"))
	if err != nil || len(stages) > 0 {
		t.Fatalf("stages = %v, error = %v", stages, err)
	}
}
