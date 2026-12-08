package cloudbackend

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

const (
	retainedScanInterval   = 30 * time.Second
	retainedHintCapacity   = 128
	retainedDirectoryBatch = 64
	retainedFileSuffix     = ".execution-trace.ndjson"
	retainedUUIDPattern    = "[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}"
)

var (
	retainedUUID            = regexp.MustCompile("^" + retainedUUIDPattern + "$")
	retainedName            = regexp.MustCompile("^(" + retainedUUIDPattern + ")\\.(" + retainedUUIDPattern + ")\\.execution-trace\\.ndjson$")
	errRetainedChanged      = errors.New("trace location changed during discovery")
	errRetainedNonCanonical = errors.New("trace location is not canonical")
)

type retainedLookupStatus uint8

const (
	retainedLoading retainedLookupStatus = iota
	retainedHit
	retainedAbsent
)

type retainedRun struct {
	namespace string
	sessionID string
	traceID   string
	traceanalysis.RetainedSummary
	location retainedLocation
}

// The location is private to the proxy. Opening a selected trace must check
// both identities against the current confined pathname.
type retainedLocation struct {
	relative  string
	directory os.FileInfo
	file      os.FileInfo
}

type retainedHint struct {
	namespace string
	sessionID string
	traceID   string
}

func (hint retainedHint) filename() string {
	return hint.sessionID + "." + hint.traceID + retainedFileSuffix
}

type retainedSnapshot struct {
	runs    []retainedRun
	loading bool
}

type retainedSessions map[string]map[string]retainedRun

type retainedRuns struct {
	root   string
	logger *slog.Logger
	hints  chan retainedHint

	mu              sync.RWMutex
	initialComplete bool
	namespaces      map[string]retainedSessions
	traceSessions   map[string]map[string]map[string]struct{}
	wrapOriginal    func(*os.File) retainedReader

	// Worker seams establish bounded and interruptible test observations.
	ticks          <-chan time.Time
	readDir        func(*os.File, int) ([]os.DirEntry, error)
	statNamespace  func(*os.Root, string) (os.FileInfo, error)
	readSummary    func(context.Context, io.ReaderAt, int64, string, string, string) (traceanalysis.RetainedSummary, traceanalysis.RetainedEvidence, string, error)
	afterCandidate func(context.Context, string, string)
	afterNamespace func(context.Context, string)
}

func newRetainedRuns(root string, logger *slog.Logger) *retainedRuns {
	if logger == nil {
		logger = slog.Default()
	}
	return &retainedRuns{
		root: root, logger: logger,
		hints:         make(chan retainedHint, retainedHintCapacity),
		namespaces:    make(map[string]retainedSessions),
		traceSessions: make(map[string]map[string]map[string]struct{}),
		readDir:       (*os.File).ReadDir,
		statNamespace: (*os.Root).Lstat,
		readSummary:   traceanalysis.ReadRetainedSummary,
	}
}

func (runs *retainedRuns) lookupTrace(namespace, traceID string) (retainedRun, retainedLookupStatus) {
	runs.mu.RLock()
	defer runs.mu.RUnlock()
	sessions := runs.traceSessions[namespace][traceID]
	if len(sessions) == 1 {
		for sessionID := range sessions {
			candidates := runs.namespaces[namespace][sessionID]
			if len(candidates) == 1 {
				return candidates[traceID], retainedHit
			}
		}
	}
	if !runs.initialComplete {
		return retainedRun{}, retainedLoading
	}
	return retainedRun{}, retainedAbsent
}

func (runs *retainedRuns) lookup(namespace, sessionID string) (retainedRun, retainedLookupStatus) {
	runs.mu.RLock()
	defer runs.mu.RUnlock()
	candidates := runs.namespaces[namespace][sessionID]
	if len(candidates) == 1 {
		for _, run := range candidates {
			return run, retainedHit
		}
	}
	if !runs.initialComplete {
		return retainedRun{}, retainedLoading
	}
	return retainedRun{}, retainedAbsent
}

func (runs *retainedRuns) snapshot(namespace string) retainedSnapshot {
	runs.mu.RLock()
	result := retainedSnapshot{loading: !runs.initialComplete}
	for _, candidates := range runs.namespaces[namespace] {
		if len(candidates) == 1 {
			for _, run := range candidates {
				result.runs = append(result.runs, run)
			}
		}
	}
	runs.mu.RUnlock()
	slices.SortFunc(result.runs, func(a, b retainedRun) int {
		if difference := b.StartedAt.Compare(a.StartedAt); difference != 0 {
			return difference
		}
		return strings.Compare(a.sessionID, b.sessionID)
	})
	return result
}

func (runs *retainedRuns) loading() bool {
	runs.mu.RLock()
	defer runs.mu.RUnlock()
	return !runs.initialComplete
}

func (runs *retainedRuns) update(hint retainedHint, run retainedRun) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	runs.updateLocked(hint, run)
}

func (runs *retainedRuns) updateLocked(hint retainedHint, run retainedRun) {
	sessions := runs.namespaces[hint.namespace]
	candidates := sessions[hint.sessionID]
	traces := runs.traceSessions[hint.namespace]
	if run.sessionID == "" {
		delete(candidates, hint.traceID)
		delete(traces[hint.traceID], hint.sessionID)
		if len(traces[hint.traceID]) == 0 {
			delete(traces, hint.traceID)
		}
		if len(candidates) == 0 {
			delete(sessions, hint.sessionID)
		}
		if len(sessions) == 0 {
			delete(runs.namespaces, hint.namespace)
			delete(runs.traceSessions, hint.namespace)
		}
		return
	}
	if sessions == nil {
		sessions = make(retainedSessions)
		runs.namespaces[hint.namespace] = sessions
	}
	if candidates == nil {
		candidates = make(map[string]retainedRun)
		sessions[hint.sessionID] = candidates
	}
	if traces == nil {
		traces = make(map[string]map[string]struct{})
		runs.traceSessions[hint.namespace] = traces
	}
	if traces[hint.traceID] == nil {
		traces[hint.traceID] = make(map[string]struct{})
	}
	traces[hint.traceID][hint.sessionID] = struct{}{}
	candidates[hint.traceID] = run
}

func (runs *retainedRuns) offer(hint retainedHint) {
	if !cloudidentity.ValidApplicationNamespace(hint.namespace) || !retainedUUID.MatchString(hint.sessionID) ||
		!retainedUUID.MatchString(hint.traceID) {
		return
	}
	select {
	case runs.hints <- hint:
	default:
	}
}

func (runs *retainedRuns) run(ctx context.Context) {
	for ctx.Err() == nil {
		runs.scan(ctx)
		if !runs.wait(ctx) {
			return
		}
	}
}

func (runs *retainedRuns) wait(ctx context.Context) bool {
	ticks := runs.ticks
	if ticks == nil {
		timer := time.NewTimer(retainedScanInterval)
		defer timer.Stop()
		ticks = timer.C
	}
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return false
		case <-ticks:
			return true
		case hint := <-runs.hints:
			runs.refresh(ctx, hint)
		}
	}
	return false
}

type retainedPass struct {
	hints      map[retainedHint]struct{}
	namespaces map[string]struct{}
}

func (runs *retainedRuns) checkpoint(ctx context.Context, pass *retainedPass) {
	if ctx.Err() != nil {
		return
	}
	select {
	case hint := <-runs.hints:
		runs.refresh(ctx, hint)
		pass.hints[hint] = struct{}{}
	default:
	}
}

func (runs *retainedRuns) scan(ctx context.Context) {
	root, err := os.OpenRoot(runs.root)
	if err != nil {
		runs.logIO(ctx, "", "", err)
		return
	}
	defer root.Close()
	pass := retainedPass{hints: make(map[retainedHint]struct{}), namespaces: make(map[string]struct{})}
	err = runs.walk(ctx, root, func(entry os.DirEntry) {
		runs.checkpoint(ctx, &pass)
		namespace := entry.Name()
		if !cloudidentity.ValidApplicationNamespace(namespace) {
			return
		}
		pass.namespaces[namespace] = struct{}{}
		runs.scanNamespace(ctx, root, namespace, &pass)
		if runs.afterNamespace != nil {
			runs.afterNamespace(ctx, namespace)
		}
	})
	if err == nil {
		runs.checkpoint(ctx, &pass)
		err = runs.requireRoot(root)
	}
	if err != nil {
		runs.logIO(ctx, "", "", err)
		return
	}
	for _, namespace := range runs.indexedNamespaces() {
		if ctx.Err() != nil {
			return
		}
		if _, seen := pass.namespaces[namespace]; !seen {
			runs.mu.Lock()
			if missingRetainedPath(root, "", namespace) && runs.requireRoot(root) == nil {
				runs.dropNamespaceLocked(namespace)
			}
			runs.mu.Unlock()
		}
	}
	runs.mu.Lock()
	runs.initialComplete = true
	runs.mu.Unlock()
}

func (runs *retainedRuns) walk(ctx context.Context, root *os.Root, visit func(os.DirEntry)) error {
	return walkRetainedEntries(ctx, root, runs.readDir, func(entry os.DirEntry) error {
		visit(entry)
		return nil
	})
}

func walkRetainedEntries(ctx context.Context, root *os.Root, readDir func(*os.File, int) ([]os.DirEntry, error),
	visit func(os.DirEntry) error,
) error {
	directory, err := root.Open(".")
	if err != nil {
		return err
	}
	defer directory.Close()
	for ctx.Err() == nil {
		entries, err := readDir(directory, retainedDirectoryBatch)
		for _, entry := range entries {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			if err := visit(entry); err != nil {
				return err
			}
		}
		if errors.Is(err, io.EOF) {
			return ctx.Err()
		}
		if err != nil {
			return err
		}
	}
	return ctx.Err()
}

func (runs *retainedRuns) indexedNamespaces() []string {
	runs.mu.RLock()
	defer runs.mu.RUnlock()
	names := make([]string, 0, len(runs.namespaces))
	for namespace := range runs.namespaces {
		names = append(names, namespace)
	}
	return names
}

func (runs *retainedRuns) dropNamespace(namespace string) {
	runs.mu.Lock()
	defer runs.mu.Unlock()
	runs.dropNamespaceLocked(namespace)
}

func (runs *retainedRuns) dropNamespaceLocked(namespace string) {
	delete(runs.namespaces, namespace)
	delete(runs.traceSessions, namespace)
}

func (runs *retainedRuns) indexedFiles(namespace string) []retainedHint {
	runs.mu.RLock()
	defer runs.mu.RUnlock()
	var files []retainedHint
	for sessionID, candidates := range runs.namespaces[namespace] {
		for traceID := range candidates {
			files = append(files, retainedHint{namespace, sessionID, traceID})
		}
	}
	return files
}

func (runs *retainedRuns) scanNamespace(ctx context.Context, root *os.Root, namespace string, pass *retainedPass) {
	app, info, err := openRetainedNamespace(root, namespace)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			// Confirm namespace removal only after the root traversal completes.
			delete(pass.namespaces, namespace)
		} else {
			runs.logIO(ctx, namespace, "", err)
		}
		return
	}
	defer app.Close()
	seen := make(map[retainedHint]struct{})
	err = runs.walk(ctx, app, func(entry os.DirEntry) {
		runs.checkpoint(ctx, pass)
		filename := entry.Name()
		matches := retainedName.FindStringSubmatch(filename)
		if matches == nil {
			return
		}
		hint := retainedHint{namespace, matches[1], matches[2]}
		seen[hint] = struct{}{}
		runs.inspect(ctx, root, app, info, hint)
		if runs.afterCandidate != nil {
			runs.afterCandidate(ctx, namespace, filename)
		}
	})
	if err == nil {
		runs.checkpoint(ctx, pass)
		err = runs.requireNamespace(root, namespace, info)
	}
	if err != nil {
		runs.logIO(ctx, namespace, "", err)
		return
	}
	for _, hint := range runs.indexedFiles(namespace) {
		if ctx.Err() != nil {
			return
		}
		_, listed := seen[hint]
		_, refreshed := pass.hints[hint]
		if !listed && !refreshed {
			runs.mu.Lock()
			if missingRetainedPath(app, namespace, hint.filename()) && runs.requireNamespace(root, namespace, info) == nil {
				runs.updateLocked(hint, retainedRun{})
			}
			runs.mu.Unlock()
		}
	}
}

// A case-insensitive lookup can find a renamed path the canonical walk ignored.
// Confirm the physical spelling whenever an unseen candidate still resolves.
func missingRetainedPath(root *os.Root, namespace, name string) bool {
	info, err := root.Lstat(name)
	if err != nil {
		return errors.Is(err, os.ErrNotExist)
	}
	if (namespace == "" && !info.IsDir()) || (namespace != "" && !info.Mode().IsRegular()) {
		return true
	}
	file, err := openRetainedFile(root, namespace, name)
	if err == nil {
		file.Close()
	}
	return errors.Is(err, errRetainedNonCanonical)
}

func (runs *retainedRuns) refresh(ctx context.Context, hint retainedHint) {
	root, err := os.OpenRoot(runs.root)
	if err != nil {
		runs.logIO(ctx, "", "", err)
		return
	}
	defer root.Close()
	app, info, err := openRetainedNamespace(root, hint.namespace)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			runs.mu.Lock()
			if missingRetainedPath(root, "", hint.namespace) && runs.requireRoot(root) == nil {
				runs.updateLocked(hint, retainedRun{})
			}
			runs.mu.Unlock()
		} else {
			runs.logIO(ctx, hint.namespace, hint.filename(), err)
		}
		return
	}
	defer app.Close()
	runs.inspect(ctx, root, app, info, hint)
}

func openRetainedNamespace(root *os.Root, namespace string) (*os.Root, os.FileInfo, error) {
	before, err := root.Lstat(namespace)
	if err != nil {
		return nil, nil, err
	}
	if !before.IsDir() {
		return nil, nil, os.ErrNotExist
	}
	return openRetainedDirectory(root, namespace, before)
}

func openRetainedDirectory(root *os.Root, namespace string, before os.FileInfo) (*os.Root, os.FileInfo, error) {
	app, err := root.OpenRoot(namespace)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, errRetainedChanged
		}
		return nil, nil, err
	}
	opened, err := app.Stat(".")
	if err != nil || !os.SameFile(before, opened) {
		app.Close()
		if err != nil {
			return nil, nil, err
		}
		return nil, nil, errRetainedChanged
	}
	return app, opened, nil
}

func (runs *retainedRuns) requireRoot(root *os.Root) error {
	opened, err := root.Stat(".")
	if err != nil {
		return err
	}
	current, err := os.Stat(runs.root)
	if err != nil {
		return err
	}
	if !os.SameFile(opened, current) {
		return errRetainedChanged
	}
	return nil
}

func (runs *retainedRuns) requireNamespace(root *os.Root, namespace string, expected os.FileInfo) error {
	current, err := runs.statNamespace(root, namespace)
	if err != nil {
		return err
	}
	if !current.IsDir() || !os.SameFile(expected, current) {
		return errRetainedChanged
	}
	return runs.requireRoot(root)
}

func (runs *retainedRuns) inspect(ctx context.Context, root, app *os.Root, directory os.FileInfo, hint retainedHint) {
	filename := hint.filename()
	run, malformed, err := runs.readCandidate(ctx, app, directory, hint)
	if err == nil {
		runs.mu.Lock()
		err = runs.requireNamespace(root, hint.namespace, directory)
		if err == nil && ctx.Err() == nil {
			runs.updateLocked(hint, run)
		}
		runs.mu.Unlock()
	}
	if err != nil {
		runs.logIO(ctx, hint.namespace, filename, err)
		return
	}
	if ctx.Err() != nil {
		return
	}
	if malformed != "" {
		runs.logger.Warn("Skipped malformed retained trace", "namespace", hint.namespace, "filename", filename, "reason", malformed)
	}
}

func (runs *retainedRuns) readCandidate(ctx context.Context, app *os.Root, directory os.FileInfo, hint retainedHint) (retainedRun, string, error) {
	filename := hint.filename()
	info, err := app.Lstat(filename)
	if errors.Is(err, os.ErrNotExist) || (err == nil && !info.Mode().IsRegular()) {
		return retainedRun{}, "", nil
	}
	if err != nil {
		return retainedRun{}, "", err
	}
	file, err := openRetainedFile(app, hint.namespace, filename)
	if errors.Is(err, errRetainedNonCanonical) {
		return retainedRun{}, "", nil
	}
	if err != nil {
		return retainedRun{}, "", err
	}
	defer file.Close()
	opened, err := file.Stat()
	if err != nil {
		return retainedRun{}, "", err
	}
	if !sameRetainedFile(info, opened) {
		return retainedRun{}, "", errRetainedChanged
	}
	summary, evidence, reason, err := runs.readSummary(ctx, file, opened.Size(), hint.namespace, hint.sessionID, hint.traceID)
	if err != nil {
		return retainedRun{}, "", err
	}
	current, err := app.Lstat(filename)
	if err != nil {
		return retainedRun{}, "", err
	}
	if !sameRetainedFile(opened, current) {
		return retainedRun{}, "", errRetainedChanged
	}
	if evidence != traceanalysis.RetainedEligible {
		return retainedRun{}, reason, nil
	}
	return retainedRun{
		namespace: hint.namespace, sessionID: hint.sessionID, traceID: hint.traceID, RetainedSummary: summary,
		location: retainedLocation{filepath.Join(hint.namespace, filename), directory, opened},
	}, "", nil
}

func sameRetainedFile(a, b os.FileInfo) bool {
	return b.Mode().IsRegular() && os.SameFile(a, b) && a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

func (runs *retainedRuns) openOriginal(run retainedRun) (*retainedOriginal, *consolecore.Error) {
	root, err := os.OpenRoot(runs.root)
	if err != nil {
		return nil, retainedOpenError(err)
	}
	app, directory, err := openRetainedNamespace(root, run.namespace)
	if err != nil {
		root.Close()
		return nil, retainedOpenError(err)
	}
	fail := func(err error) (*retainedOriginal, *consolecore.Error) {
		app.Close()
		root.Close()
		return nil, retainedOpenError(err)
	}
	filename := filepath.Base(run.location.relative)
	confirm := func() error {
		if err := runs.requireNamespace(root, run.namespace, run.location.directory); err != nil {
			return err
		}
		info, err := app.Lstat(filename)
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() || !os.SameFile(run.location.file, info) {
			return errRetainedChanged
		}
		if runtime.GOOS != "windows" && runtime.GOOS != "darwin" {
			return nil
		}
		// On a case-insensitive filesystem an identity-preserving rename can
		// keep the old lookup reachable under a noncanonical spelling.
		exact, err := openRetainedFile(app, run.namespace, filename)
		if err != nil {
			return err
		}
		defer exact.Close()
		opened, err := exact.Stat()
		if err != nil {
			return err
		}
		if !opened.Mode().IsRegular() || !os.SameFile(run.location.file, opened) {
			return errRetainedChanged
		}
		return nil
	}
	if !os.SameFile(run.location.directory, directory) {
		return fail(errRetainedChanged)
	}
	if err := confirm(); err != nil {
		return fail(err)
	}
	file, err := openRetainedFile(app, run.namespace, filename)
	if err != nil {
		if current := confirm(); current != nil {
			err = current
		}
		return fail(err)
	}
	info, err := file.Stat()
	if err == nil {
		if !info.Mode().IsRegular() || !os.SameFile(run.location.file, info) {
			err = errRetainedChanged
		} else {
			err = confirm()
		}
	}
	if err != nil {
		file.Close()
		return fail(err)
	}
	var reader retainedReader = file
	if runs.wrapOriginal != nil {
		reader = runs.wrapOriginal(file)
	}
	return &retainedOriginal{retainedReader: reader, file: file, info: info, root: root, app: app, confirm: confirm}, nil
}

func (runs *retainedRuns) logIO(ctx context.Context, namespace, filename string, err error) {
	if ctx.Err() == nil {
		runs.logger.Warn("Could not inspect retained traces", "namespace", namespace, "filename", filename, "error", err)
	}
}
