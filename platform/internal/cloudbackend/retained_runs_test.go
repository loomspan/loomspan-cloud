package cloudbackend

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const (
	retainedTestNamespace = "u1-app"
	retainedTestTrace     = "00000000-0000-4000-8000-000000000001"
)

func retainedTestID(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

func retainedTestFilename(session, trace string) string {
	return session + "." + trace + ".execution-trace.ndjson"
}

func retainedTestBytes(namespace, session, trace, policy string, errored bool) string {
	return fmt.Sprintf(`{"recordType":"TRACE_STARTED","sessionId":%q,"traceId":%q,"timestamp":23.999999999,"metadata":{"entryNamespace":%q,"entrySkill":"echo","tracePath":"old.in-progress"}}
{"recordType":"TRACE_COMPLETED","sessionId":%q,"traceId":%q,"timestamp":24.000000001,"metadata":{"outcome":"SUCCEEDED","persistencePolicy":%q,"errored":%t}}
`, session, trace, namespace, session, trace, policy, errored)
}

func retainedTestWrite(t *testing.T, root, namespace, name, content string) string {
	t.Helper()
	dir := filepath.Join(root, namespace)
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(content), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestRetainedRunsInitialScan(t *testing.T) {
	root := t.TempDir()
	for _, id := range []string{retainedTestID(1), retainedTestID(2)} {
		retainedTestWrite(t, root, retainedTestNamespace, retainedTestFilename(id, retainedTestTrace),
			retainedTestBytes(retainedTestNamespace, id, retainedTestTrace, "ALWAYS", false))
	}
	runs := newRetainedRuns(root, nil)
	var reads atomic.Int32
	read := runs.readSummary
	runs.readSummary = func(ctx context.Context, src io.ReaderAt, size int64, ns, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
		reads.Add(1)
		return read(ctx, src, size, ns, session, trace)
	}
	first := make(chan string, 1)
	resume := make(chan struct{})
	paused := false
	runs.afterCandidate = func(ctx context.Context, _, name string) {
		if !paused {
			paused = true
			first <- strings.SplitN(name, ".", 2)[0]
			select {
			case <-resume:
			case <-ctx.Done():
			}
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		defer close(done)
		runs.run(ctx)
	}()
	defer func() { cancel(); <-done }()
	if _, state := runs.lookup(retainedTestNamespace, retainedTestID(3)); state != retainedLoading {
		t.Fatalf("initial miss status = %v", state)
	}
	var observed string
	select {
	case observed = <-first:
	case <-time.After(2 * time.Second):
		t.Fatal("background discovery did not publish the first candidate")
	}
	if hit, state := runs.lookup(retainedTestNamespace, observed); state != retainedHit || hit.sessionID != observed {
		t.Fatalf("first candidate = %+v, %v", hit, state)
	}
	if hit, state := runs.lookupTrace(retainedTestNamespace, retainedTestTrace); state != retainedHit || hit.sessionID != observed {
		t.Fatalf("first candidate reverse lookup = %+v, %v", hit, state)
	}
	pending := retainedTestID(1)
	if observed == pending {
		pending = retainedTestID(2)
	}
	if _, state := runs.lookup(retainedTestNamespace, pending); state != retainedLoading {
		t.Fatalf("pending candidate status = %v", state)
	}
	if snapshot := runs.snapshot(retainedTestNamespace); !snapshot.loading || len(snapshot.runs) != 1 || reads.Load() != 1 {
		t.Fatalf("in-memory reads during the pause produced %+v after %d file samples", snapshot, reads.Load())
	}
	close(resume)
	waitRetainedLookup(t, runs, retainedTestNamespace, retainedTestID(3), retainedAbsent)
	if _, state := runs.lookupTrace(retainedTestNamespace, retainedTestTrace); state != retainedAbsent {
		t.Fatalf("two eligible sessions must make a trace ID ambiguous, got %v", state)
	}
	for _, id := range []string{observed, pending} {
		waitRetainedLookup(t, runs, retainedTestNamespace, id, retainedHit)
	}
	// A conflicting trace ID stays ambiguous even if one of its claiming root
	// sessions has another eligible trace and drops out of the run list.
	alternate := retainedTestID(4)
	runs.update(retainedHint{namespace: retainedTestNamespace, sessionID: observed, traceID: alternate},
		retainedRun{namespace: retainedTestNamespace, sessionID: observed, traceID: alternate})
	if _, state := runs.lookupTrace(retainedTestNamespace, retainedTestTrace); state != retainedAbsent {
		t.Fatalf("trace ID shared with an ambiguous root must stay ambiguous, got %v", state)
	}
	if _, state := runs.lookupTrace(retainedTestNamespace, alternate); state != retainedAbsent {
		t.Fatalf("a unique trace ID must not open an ambiguous root, got %v", state)
	}
}

func TestRetainedRunsIndexCommitOrdersWithDeletionAndReuse(t *testing.T) {
	root := t.TempDir()
	const namespace = retainedTestNamespace
	session, trace := retainedTestID(11), retainedTestID(12)
	hint := retainedHint{namespace, session, trace}
	old := retainedTestBytes(namespace, session, trace, "ALWAYS", false)
	replacement := strings.Replace(old, `"entrySkill":"echo"`, `"entrySkill":"replacement"`, 1)
	retainedTestWrite(t, root, namespace, hint.filename(), old)
	runs := newRetainedRuns(root, nil)
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	checked, resume := make(chan struct{}), make(chan struct{})
	var checks atomic.Int32
	stat := runs.statNamespace
	runs.statNamespace = func(root *os.Root, namespace string) (os.FileInfo, error) {
		info, err := stat(root, namespace)
		if checks.Add(1) == 1 {
			close(checked)
			waitSignal(ctx, resume)
		}
		return info, err
	}
	oldDone, newDone := make(chan struct{}), make(chan struct{})
	go func() { runs.refresh(ctx, hint); close(oldDone) }()
	select {
	case <-checked:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if err := removeDeletionDirectory(root, namespace); err != nil {
		t.Fatal(err)
	}
	retainedTestWrite(t, root, namespace, hint.filename(), replacement)
	go func() {
		runs.dropNamespace(namespace)
		runs.refresh(ctx, hint)
		close(newDone)
	}()
	select {
	case <-newDone:
		t.Error("replacement index update passed the old validation before its mutation")
	case <-time.After(100 * time.Millisecond):
	}
	close(resume)
	for _, done := range []<-chan struct{}{oldDone, newDone} {
		select {
		case <-done:
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
	entry := waitRetainedLookup(t, runs, namespace, session, retainedHit)
	file, domain := runs.openOriginal(entry)
	if domain != nil {
		t.Fatal(domain)
	}
	defer file.Close()
	if raw, err := io.ReadAll(file); err != nil || string(raw) != replacement {
		t.Fatalf("retained lookup did not pin replacement bytes: %v", err)
	}
}

func waitRetainedLookup(t *testing.T, runs *retainedRuns, namespace, id string, want retainedLookupStatus) retainedRun {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for {
		run, state := runs.lookup(namespace, id)
		if state == want {
			return run
		}
		if time.Now().After(deadline) {
			t.Fatalf("lookup(%q, %q) = %v, want %v", namespace, id, state, want)
		}
		time.Sleep(time.Millisecond)
	}
}

func TestRetainedRunsDiscovery(t *testing.T) {
	root := t.TempDir()
	const other = "u2-other"
	write := func(namespace string, id int, nameSuffix, policy string, errored bool) string {
		t.Helper()
		session := retainedTestID(id)
		return retainedTestWrite(t, root, namespace, retainedTestFilename(session, retainedTestTrace)+nameSuffix,
			retainedTestBytes(namespace, session, retainedTestTrace, policy, errored))
	}
	always := write(retainedTestNamespace, 1, "", "ALWAYS", false)
	write(other, 1, "", "ONERROR", true)
	write(retainedTestNamespace, 2, ".in-progress", "ALWAYS", false)
	write(retainedTestNamespace, 3, "", "ONERROR", false)
	write(other, 4, "", "NEVER", true)
	const malformed = "private payload without a trace boundary\n"
	badName := retainedTestFilename(retainedTestID(5), retainedTestTrace)
	bad := retainedTestWrite(t, root, other, badName, malformed)
	retainedTestWrite(t, root, "manual-uploads", retainedTestFilename(retainedTestID(6), retainedTestTrace),
		retainedTestBytes("manual-uploads", retainedTestID(6), retainedTestTrace, "ALWAYS", false))
	outside := retainedTestWrite(t, t.TempDir(), other, "outside",
		retainedTestBytes(other, retainedTestID(7), retainedTestTrace, "ALWAYS", false))
	link := filepath.Join(root, other, retainedTestFilename(retainedTestID(7), retainedTestTrace))
	if err := os.Symlink(outside, link); err != nil {
		t.Logf("symlink unavailable, exercising a nonregular directory candidate instead: %v", err)
		if err := os.Mkdir(link, 0700); err != nil {
			t.Fatal(err)
		}
	}
	var logs bytes.Buffer
	runs := newRetainedRuns(root, slog.New(slog.NewJSONHandler(&logs, nil)))
	sample := runs.readSummary
	runs.readSummary = func(ctx context.Context, file io.ReaderAt, size int64, namespace, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
		if session == retainedTestID(7) {
			t.Error("nonregular candidate reached file projection")
		}
		return sample(ctx, file, size, namespace, session, trace)
	}
	runs.scan(t.Context())
	for _, namespace := range []string{retainedTestNamespace, other} {
		snapshot := runs.snapshot(namespace)
		if snapshot.loading || len(snapshot.runs) != 1 {
			t.Fatalf("snapshot for %s = %+v", namespace, snapshot)
		}
		got := snapshot.runs[0]
		if got.namespace != namespace || got.sessionID != retainedTestID(1) || got.traceID != retainedTestTrace ||
			got.EntrySkill != "echo" || got.Outcome != "SUCCEEDED" || got.StartedAt != time.Unix(23, 999999999).UTC() ||
			got.Elapsed != 2*time.Nanosecond || got.location.relative != filepath.Join(namespace, filepath.Base(always)) ||
			got.location.directory == nil || got.location.file == nil || filepath.IsAbs(got.location.relative) {
			t.Fatalf("unexpected retained run %+v", got)
		}
		snapshot.runs[0].sessionID = "changed by caller"
		waitRetainedLookup(t, runs, namespace, retainedTestID(1), retainedHit)
	}
	if snapshot := runs.snapshot("manual-uploads"); snapshot.loading || len(snapshot.runs) != 0 {
		t.Fatalf("manual uploads appeared in engine history: %+v", snapshot)
	}
	output := logs.String()
	if strings.Count(output, "Skipped malformed retained trace") != 1 ||
		!strings.Contains(output, `"namespace":"`+other+`"`) || !strings.Contains(output, `"filename":"`+badName+`"`) ||
		!strings.Contains(output, `"reason":"invalid start record"`) || strings.Contains(output, "private payload") {
		t.Fatalf("unexpected diagnostic %s", output)
	}
	if contents, err := os.ReadFile(bad); err != nil || string(contents) != malformed {
		t.Fatalf("malformed trace changed: %v", err)
	}
	session, alternate := retainedTestID(1), retainedTestID(101)
	duplicate := retainedTestWrite(t, root, retainedTestNamespace, retainedTestFilename(session, alternate),
		retainedTestBytes(retainedTestNamespace, session, alternate, "ALWAYS", false))
	runs.scan(t.Context())
	if _, state := runs.lookup(retainedTestNamespace, session); state != retainedAbsent {
		t.Fatalf("conflicting distinct trace IDs resolved to status %v", state)
	}
	if err := os.Remove(duplicate); err != nil {
		t.Fatal(err)
	}
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, retainedTestNamespace, session, retainedHit)
}

func TestRetainedRunsDiscoveryPartialPass(t *testing.T) {
	const other = "u2-other"
	root := t.TempDir()
	first := retainedTestID(1)
	second := retainedTestID(2)
	failed := errors.New("injected incomplete enumeration or read")
	file := retainedTestWrite(t, root, retainedTestNamespace, retainedTestFilename(first, retainedTestTrace),
		retainedTestBytes(retainedTestNamespace, first, retainedTestTrace, "ALWAYS", false))
	otherFile := retainedTestWrite(t, root, other, retainedTestFilename(second, retainedTestTrace),
		retainedTestBytes(other, second, retainedTestTrace, "ALWAYS", false))
	runs := newRetainedRuns(root, slog.New(slog.DiscardHandler))
	rootPartial, appPartial, otherPartial := true, false, false
	runs.readDir = func(dir *os.File, n int) ([]os.DirEntry, error) {
		name := filepath.Base(filepath.Clean(dir.Name()))
		if (appPartial && name == retainedTestNamespace) || (otherPartial && name == other) {
			return nil, failed
		}
		entries, err := dir.ReadDir(n)
		if rootPartial && name == filepath.Base(root) {
			for _, entry := range entries {
				if entry.Name() == retainedTestNamespace {
					return []os.DirEntry{entry}, failed
				}
			}
			return nil, failed
		}
		return entries, err
	}
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, retainedTestNamespace, first, retainedHit)
	waitRetainedLookup(t, runs, other, second, retainedLoading)
	rootPartial, appPartial = false, true
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, retainedTestNamespace, first, retainedHit)
	waitRetainedLookup(t, runs, other, second, retainedHit)
	waitRetainedLookup(t, runs, other, first, retainedAbsent)

	original := runs.readSummary
	runs.readSummary = func(ctx context.Context, src io.ReaderAt, size int64, ns, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
		if ns == other {
			return traceanalysis.RetainedSummary{}, traceanalysis.RetainedMalformed, "", failed
		}
		return original(ctx, src, size, ns, session, trace)
	}
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, retainedTestNamespace, first, retainedHit)
	waitRetainedLookup(t, runs, other, second, retainedHit)
	appPartial, otherPartial = false, true
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, retainedTestNamespace, first, retainedAbsent)
	waitRetainedLookup(t, runs, other, second, retainedHit)
	otherPartial = false
	if err := os.Remove(otherFile); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Dir(otherFile)); err != nil {
		t.Fatal(err)
	}
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, other, second, retainedAbsent)
}

func TestRetainedRunsDiscoveryPrunesNamespaceAfterCompleteRootPass(t *testing.T) {
	root := t.TempDir()
	hint := retainedHint{retainedTestNamespace, retainedTestID(1), retainedTestTrace}
	path := retainedTestWrite(t, root, hint.namespace, hint.filename(),
		retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false))
	runs := newRetainedRuns(root, slog.New(slog.DiscardHandler))
	runs.scan(t.Context())
	runs.readDir = func(dir *os.File, n int) ([]os.DirEntry, error) {
		entries, err := dir.ReadDir(n)
		if len(entries) == 0 || filepath.Clean(dir.Name()) != filepath.Clean(root) {
			return entries, err
		}
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(filepath.Dir(path)); err != nil {
			t.Fatal(err)
		}
		return entries, errors.New("partial root enumeration")
	}
	runs.scan(t.Context())
	if _, state := runs.lookup(hint.namespace, hint.sessionID); state != retainedHit {
		t.Fatalf("partial root pass dropped a previously indexed namespace: %v", state)
	}
	runs.readDir = (*os.File).ReadDir
	runs.scan(t.Context())
	if _, state := runs.lookup(hint.namespace, hint.sessionID); state != retainedAbsent {
		t.Fatalf("complete root pass kept a removed namespace: %v", state)
	}
}

func TestRetainedRunsReconcile(t *testing.T) {
	root := t.TempDir()
	ticks := make(chan time.Time)
	ctx, cancel := context.WithCancel(t.Context())
	runs := newRetainedRuns(root, nil)
	runs.ticks = ticks
	var lists, reads atomic.Int32
	runs.readDir = func(dir *os.File, n int) ([]os.DirEntry, error) {
		lists.Add(1)
		return dir.ReadDir(n)
	}
	read := runs.readSummary
	runs.readSummary = func(ctx context.Context, src io.ReaderAt, size int64, ns, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
		reads.Add(1)
		return read(ctx, src, size, ns, session, trace)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		runs.run(ctx)
	}()
	defer func() { cancel(); awaitSignal(t, done) }()
	waitRetainedLookup(t, runs, retainedTestNamespace, retainedTestID(1), retainedAbsent)
	listBaseline := lists.Load()
	write := func(id int, policy, suffix string) (retainedHint, string) {
		t.Helper()
		hint := retainedHint{retainedTestNamespace, retainedTestID(id), retainedTestTrace}
		return hint, retainedTestWrite(t, root, hint.namespace, hint.filename()+suffix,
			retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, policy, false))
	}
	hint, path := write(1, "ALWAYS", "")
	missed, _ := write(2, "ALWAYS", "")
	runs.offer(hint)
	waitRetainedLookup(t, runs, hint.namespace, hint.sessionID, retainedHit)
	if lists.Load() != listBaseline || reads.Load() != 1 {
		t.Fatalf("targeted hint enumerated %d directories or sampled %d files", lists.Load()-listBaseline, reads.Load())
	}
	late, active := write(3, "ALWAYS", ".in-progress")
	grace, _ := write(4, "ONERROR", "")
	runs.offer(late)
	runs.offer(grace)
	runs.offer(hint)
	eventually(t, "ordered hints reach the complete regular files", func() bool { return reads.Load() == 3 })
	waitRetainedLookup(t, runs, late.namespace, late.sessionID, retainedAbsent)
	waitRetainedLookup(t, runs, grace.namespace, grace.sessionID, retainedAbsent)
	if err := os.Rename(active, strings.TrimSuffix(active, ".in-progress")); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	waitRetainedLookup(t, runs, hint.namespace, hint.sessionID, retainedHit)
	select {
	case ticks <- time.Now():
	case <-time.After(3 * time.Second):
		t.Fatal("worker did not accept reconcile tick")
	}
	waitRetainedLookup(t, runs, hint.namespace, hint.sessionID, retainedAbsent)
	waitRetainedLookup(t, runs, late.namespace, late.sessionID, retainedHit)
	waitRetainedLookup(t, runs, missed.namespace, missed.sessionID, retainedHit)
}

func TestRetainedRunsReconcileConcurrentHint(t *testing.T) {
	root := t.TempDir()
	first := retainedHint{retainedTestNamespace, retainedTestID(1), retainedTestTrace}
	second := retainedHint{retainedTestNamespace, retainedTestID(2), retainedTestTrace}
	write := func(hint retainedHint) {
		t.Helper()
		retainedTestWrite(t, root, hint.namespace, hint.filename(),
			retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false))
	}
	write(first)
	runs := newRetainedRuns(root, nil)
	atEnd := false
	runs.readDir = func(dir *os.File, n int) ([]os.DirEntry, error) {
		entries, err := dir.ReadDir(n)
		if !atEnd && errors.Is(err, io.EOF) && filepath.Base(filepath.Clean(dir.Name())) == first.namespace {
			atEnd = true
			write(second)
			runs.offer(second)
		}
		return entries, err
	}
	runs.scan(t.Context())
	if !atEnd || len(runs.hints) != 0 {
		t.Fatal("scan did not process the exact hint queued after enumeration")
	}
	waitRetainedLookup(t, runs, first.namespace, first.sessionID, retainedHit)
	waitRetainedLookup(t, runs, second.namespace, second.sessionID, retainedHit)
}

func TestRetainedRunsReconcileCanonicalHint(t *testing.T) {
	root := t.TempDir()
	runs := newRetainedRuns(root, nil)
	hint := retainedHint{retainedTestNamespace, retainedTestID(1), retainedTestTrace}
	raw := retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false)
	retainedTestWrite(t, root, hint.namespace, strings.ToUpper(hint.filename()), raw)
	retainedTestWrite(t, root, "U2-App", hint.filename(),
		retainedTestBytes("u2-app", hint.sessionID, hint.traceID, "ALWAYS", false))
	runs.refresh(t.Context(), hint)
	other := retainedHint{"u2-app", hint.sessionID, hint.traceID}
	runs.refresh(t.Context(), other)
	runs.scan(t.Context())
	waitRetainedLookup(t, runs, hint.namespace, hint.sessionID, retainedAbsent)
	waitRetainedLookup(t, runs, other.namespace, other.sessionID, retainedAbsent)
}

func TestRetainedRunsReconcileNoncanonicalRename(t *testing.T) {
	for _, renameDirectory := range []bool{false, true} {
		t.Run(fmt.Sprintf("directory=%v", renameDirectory), func(t *testing.T) {
			root := t.TempDir()
			hint := retainedHint{retainedTestNamespace, retainedTestID(1), retainedTestTrace}
			path := retainedTestWrite(t, root, hint.namespace, hint.filename(),
				retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false))
			runs := newRetainedRuns(root, nil)
			runs.scan(t.Context())
			if _, state := runs.lookup(hint.namespace, hint.sessionID); state != retainedHit {
				t.Fatalf("canonical file lookup = %v", state)
			}
			if renameDirectory {
				path = filepath.Dir(path)
			}
			// An intermediate name ensures the spelling changes on Windows.
			if err := os.Rename(path, path+".renaming"); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(path+".renaming", filepath.Join(filepath.Dir(path), strings.ToUpper(filepath.Base(path)))); err != nil {
				t.Fatal(err)
			}
			runs.scan(t.Context())
			if _, state := runs.lookup(hint.namespace, hint.sessionID); state != retainedAbsent {
				t.Fatalf("noncanonical path remained indexed after reconciliation: %v", state)
			}
		})
	}
}

func TestRetainedRunsReconcileReplacement(t *testing.T) {
	for _, replaceDirectory := range []bool{false, true} {
		t.Run(fmt.Sprintf("directory=%v", replaceDirectory), func(t *testing.T) {
			root := t.TempDir()
			hint := retainedHint{retainedTestNamespace, retainedTestID(1), retainedTestTrace}
			old := retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false)
			newBytes := strings.Replace(old, `"entrySkill":"echo"`, `"entrySkill":"replacement"`, 1)
			path := retainedTestWrite(t, root, hint.namespace, hint.filename(), old)
			runs := newRetainedRuns(root, slog.New(slog.DiscardHandler))
			const stagedNamespace = "new-app"
			simulateDirectoryRename := replaceDirectory && runtime.GOOS == "windows"
			if simulateDirectoryRename {
				// NTFS denies a directory rename while the scanner has a child
				// file open. Supply the new physical path identity at revalidation
				// and swap the actual paths after the scanner closes its handles.
				retainedTestWrite(t, root, stagedNamespace, hint.filename(), newBytes)
			}
			read := runs.readSummary
			replaced := false
			runs.readSummary = func(ctx context.Context, src io.ReaderAt, size int64, ns, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
				summary, verdict, reason, err := read(ctx, src, size, ns, session, trace)
				if !replaced {
					replaced = true
					if simulateDirectoryRename {
						runs.statNamespace = func(root *os.Root, name string) (os.FileInfo, error) {
							if name == hint.namespace {
								return root.Lstat(stagedNamespace)
							}
							return root.Lstat(name)
						}
						return summary, verdict, reason, err
					}
					target := path
					if replaceDirectory {
						target = filepath.Dir(path)
					}
					if err := os.Rename(target, target+".old"); err != nil {
						t.Fatal(err)
					}
					retainedTestWrite(t, root, hint.namespace, hint.filename(), newBytes)
				}
				return summary, verdict, reason, err
			}
			runs.scan(t.Context())
			if !replaced {
				t.Fatal("did not exercise in-flight replacement")
			}
			if result, state := runs.lookup(hint.namespace, hint.sessionID); state == retainedHit {
				t.Fatalf("a superseded observation was published: %+v", result)
			}
			if simulateDirectoryRename {
				target := filepath.Dir(path)
				if err := os.Rename(target, target+".old"); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(filepath.Join(root, stagedNamespace), target); err != nil {
					t.Fatal(err)
				}
				runs.statNamespace = (*os.Root).Lstat
			}
			runs.scan(t.Context())
			if run := waitRetainedLookup(t, runs, hint.namespace, hint.sessionID, retainedHit); run.EntrySkill != "replacement" {
				t.Fatalf("reconciliation did not find replacement: %+v", run)
			}
		})
	}
}

func TestRetainedRunsReconcileSaturatedHints(t *testing.T) {
	root := t.TempDir()
	ticks := make(chan time.Time, 1)
	runs := newRetainedRuns(root, nil)
	runs.ticks = ticks
	ctx, cancel := context.WithCancel(t.Context())
	read := runs.readSummary
	entered, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	gated := false
	runs.readSummary = func(ctx context.Context, src io.ReaderAt, size int64, ns, session, trace string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error) {
		if !gated {
			gated = true
			close(entered)
			waitSignal(ctx, release)
		}
		return read(ctx, src, size, ns, session, trace)
	}
	go func() {
		defer close(done)
		runs.run(ctx)
	}()
	defer func() { cancel(); awaitSignal(t, done) }()
	write := func(id int) retainedHint {
		t.Helper()
		hint := retainedHint{retainedTestNamespace, retainedTestID(id), retainedTestTrace}
		retainedTestWrite(t, root, hint.namespace, hint.filename(),
			retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false))
		return hint
	}
	waitRetainedLookup(t, runs, retainedTestNamespace, retainedTestID(1), retainedAbsent)
	hint := write(1)
	runs.offer(hint)
	awaitSignal(t, entered)
	missed := write(2)
	offered := make(chan struct{})
	go func() {
		defer close(offered)
		for range retainedHintCapacity {
			runs.offer(hint)
		}
		runs.offer(missed)
	}()
	awaitSignal(t, offered)
	if len(runs.hints) != retainedHintCapacity {
		t.Fatalf("hint queue length = %d, want %d", len(runs.hints), retainedHintCapacity)
	}
	waitRetainedLookup(t, runs, missed.namespace, missed.sessionID, retainedAbsent)
	close(release)
	ticks <- time.Now()
	waitRetainedLookup(t, runs, missed.namespace, missed.sessionID, retainedHit)
}
