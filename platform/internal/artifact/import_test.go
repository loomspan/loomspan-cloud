package artifact

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

func newImportTestService(t *testing.T, config Config, processor *fakeProcessor) *Service {
	t.Helper()
	return newTestServiceWithProcessor(t, config,
		newFakeLoader(testTraceMetadata("unused", 0)), newFakeOpener(nil, 0),
		&manualTimerFactory{}, newManualClock(time.UnixMilli(1_000_000)), nil, processor)
}

type trackedSavedOriginal struct {
	*os.File
	closed chan struct{}
}

func (original trackedSavedOriginal) Close() error {
	err := original.File.Close()
	close(original.closed)
	return err
}

func TestSavedUploadAnalysisSurvivesFirstRequestCancellation(t *testing.T) {
	processor := newFakeProcessor()
	processor.barrier = make(chan struct{})
	processor.release = make(chan struct{})
	service := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	path := filepath.Join(t.TempDir(), "original")
	if err := os.WriteFile(path, []byte("raw-import"), 0o600); err != nil {
		t.Fatal(err)
	}
	ref := evidence.ForSavedUpload("destination")
	const traceID = "trace-import"
	type resolution struct {
		handle Handle
		domain *consolecore.Error
	}
	start := func(ctx context.Context) (<-chan resolution, <-chan struct{}) {
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := file.Stat()
		if err != nil {
			file.Close()
			t.Fatal(err)
		}
		done := make(chan resolution, 1)
		original := trackedSavedOriginal{File: file, closed: make(chan struct{})}
		go func() {
			handle, domain := service.ResolvePersistent(ctx, ref, PersistentOriginal{Raw: original, Info: info, TraceID: traceID})
			done <- resolution{handle, domain}
		}()
		return done, original.closed
	}
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	firstCtx, cancelFirst := context.WithCancel(ctx)
	defer cancelFirst()
	first, firstClosed := start(firstCtx)
	select {
	case <-processor.barrier:
	case <-ctx.Done():
		t.Fatal("saved analysis did not reach the processor")
	}
	second, secondClosed := start(ctx)
	waitForWaiters(t, service, traceID, 2, 2*time.Second)
	select {
	case <-secondClosed:
	case <-ctx.Done():
		t.Fatal("the joining caller kept its redundant original open")
	}
	cancelFirst()
	select {
	case result := <-first:
		if result.domain == nil || result.domain.Code != consolecore.CodeConsoleError {
			t.Fatalf("canceled caller returned %+v", result)
		}
	case <-ctx.Done():
		t.Fatal("canceled caller did not return")
	}
	close(processor.release)
	select {
	case result := <-second:
		if result.domain != nil || result.handle == "" || processor.callCount() != 1 {
			t.Fatalf("remaining caller did not finish the shared analysis: %+v", result)
		}
	case <-ctx.Done():
		t.Fatal("remaining caller did not return")
	}
	select {
	case <-firstClosed:
	case <-ctx.Done():
		t.Fatal("the worker did not close the original")
	}
}

func TestImportPublishesImportedEvidenceWithProcessorMetadata(t *testing.T) {
	processor := newFakeProcessor()
	processor.metadata = &TraceMetadata{TraceID: "trace-import", SessionID: "session-import", EntrySkill: "validated.entry", Outcome: "SUCCEEDED", FinalizedAt: time.Unix(42, 0).UTC()}
	svc := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)

	got, domain := svc.Import(context.Background(), bytes.NewReader([]byte("raw-import")), -1)
	if domain != nil {
		t.Fatalf("Import failed: %v", domain)
	}
	if got.Owner.Source() != evidence.SourceImported || got.Metadata.TraceID != "trace-import" || got.Metadata.SessionID != "session-import" || got.Metadata.EntrySkill != "validated.entry" {
		t.Fatalf("unexpected imported artifact: %+v", got)
	}
	lookup, domain := svc.Lookup(evidence.ForImported(), "trace-import")
	if domain != nil || !lookup.LocalAvailable || lookup.Handle != got.Handle {
		t.Fatalf("imported lookup=%+v error=%v", lookup, domain)
	}
	if lookup.Metadata.EntrySkill != "validated.entry" {
		t.Fatalf("validated entry skill was not published: %+v", lookup.Metadata)
	}
	snapshot, domain := svc.StorageSnapshot()
	if domain != nil || len(snapshot.Entries) != 1 || snapshot.Entries[0].Source != evidence.SourceImported || snapshot.Entries[0].TargetScopeID != "" || snapshot.Entries[0].ApplicationTraceExpiresAt != nil {
		t.Fatalf("unexpected imported snapshot=%+v error=%v", snapshot, domain)
	}
}

type retainedAnalysisFault struct {
	*os.File
	goodRead bool
}

func (file *retainedAnalysisFault) Read(p []byte) (int, error) {
	if file.goodRead {
		return 0, syscall.EIO
	}
	file.goodRead = true
	return file.File.Read(p[:min(len(p), 2)])
}

func TestRetainedPersistentArtifact(t *testing.T) {
	processor := newFakeProcessor()
	processor.metadata = &TraceMetadata{TraceID: "trace-import", SessionID: "session-import", EntryNamespace: "u1-app"}
	service := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	path := filepath.Join(t.TempDir(), "original")
	stamp := time.Unix(5000, 0)
	write := func(data string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	}
	ref := evidence.ForRetainedRun(evidence.RetainedSelection{
		Namespace: "u1-app", CreatedAt: stamp, SessionID: "session-import", TraceID: "trace-import",
	})
	resolve := func(ref evidence.Reference, explicit, fault bool) (Handle, *consolecore.Error) {
		t.Helper()
		original, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := original.Stat()
		if err != nil {
			original.Close()
			t.Fatal(err)
		}
		var raw io.ReadCloser = original
		if fault {
			raw = &retainedAnalysisFault{File: original}
		}
		return service.ResolvePersistent(t.Context(), ref, PersistentOriginal{
			Raw: raw, Info: info, TraceID: "trace-import", Explicit: explicit,
			Boundaries: func(context.Context) *consolecore.Error { return nil },
			Check:      func() *consolecore.Error { return nil },
		})
	}
	write("good-one")
	first, domain := resolve(ref, true, false)
	if domain != nil {
		t.Fatal(domain)
	}
	if repeated, domain := resolve(ref, true, false); domain != nil || repeated != first || processor.callCount() != 1 {
		t.Fatalf("unchanged explicit open did not reuse bundle: %v, %v", repeated, domain)
	}
	saved, domain := resolve(evidence.ForSavedUpload("u1-app"), false, false)
	if domain != nil || saved == first {
		t.Fatalf("saved and retained selections shared a bundle: %v", domain)
	}
	lease, domain := service.Use(ref, first)
	if domain != nil {
		t.Fatal(domain)
	}
	defer lease.Close(true)
	inFlight, err := lease.OpenComponent(ComponentRawArtifact)
	if err != nil {
		t.Fatal(err)
	}
	defer inFlight.Close()
	write("good-two")
	second, domain := resolve(ref, true, false)
	if domain != nil || second == first || second == saved {
		t.Fatalf("changed bytes did not rebuild only the retained bundle: %v", domain)
	}
	if _, domain := service.Use(ref, first); domain == nil || domain.Code != consolecore.CodeArtifactExpired {
		t.Fatal("new uses can still acquire the invalidated retained bundle")
	}
	if data, err := io.ReadAll(inFlight); err != nil || !bytes.Equal(data, []byte("good-one")) {
		t.Fatal("in-flight read of the previous bundle changed")
	}
	if _, domain := resolve(ref, true, true); domain == nil || domain.Code != consolecore.CodeTraceUnreadable {
		t.Fatalf("warm digest read error=%v", domain)
	}
	if _, domain := service.Use(ref, second); domain == nil || domain.Code != consolecore.CodeArtifactExpired {
		t.Fatal("explicit unreadability left the failed snapshot usable")
	}
	if _, domain := service.Use(ref, saved); domain == nil {
		t.Fatal("retained owner accepted a saved handle")
	}
	processor.metadata.EntryNamespace = "u2-foreign"
	if _, domain := resolve(ref, false, false); domain == nil || domain.Code != consolecore.CodeTraceUnreadable {
		t.Fatalf("wrong namespace error=%v", domain)
	}
	if count := bundleDirCount(t, service); count != 2 {
		t.Fatalf("failed install or invalidation left an unexpected bundle count %d", count)
	}
}

func TestImportRejectsDuplicateBeforeStagingOrCapacityWork(t *testing.T) {
	processor := newFakeProcessor()
	svc := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	if _, domain := svc.Import(context.Background(), bytes.NewReader([]byte("first")), 5); domain != nil {
		t.Fatalf("first import failed: %v", domain)
	}
	before, _ := svc.StorageSnapshot()
	_, domain := svc.Import(context.Background(), bytes.NewReader([]byte("second")), 6)
	if domain == nil || domain.Code != consolecore.CodeArtifactAlreadyExists {
		t.Fatalf("expected ARTIFACT_ALREADY_EXISTS, got %v", domain)
	}
	after, _ := svc.StorageSnapshot()
	if after.AcquiredCount != 1 || after.ChargedBytes != before.ChargedBytes {
		t.Fatalf("duplicate changed storage: before=%+v after=%+v", before, after)
	}
}

func TestImportTimestampIsRenewedOnlyAfterRemovalAndReimport(t *testing.T) {
	processor := newFakeProcessor()
	clock := newManualClock(time.UnixMilli(1_000_000))
	svc := newTestServiceWithProcessor(t, Config{Unlimited: true, NeverExpire: true},
		newFakeLoader(testTraceMetadata("unused", 0)), newFakeOpener(nil, 0),
		&manualTimerFactory{}, clock, nil, processor)

	first, domain := svc.Import(context.Background(), bytes.NewReader([]byte("first")), -1)
	if domain != nil {
		t.Fatalf("first import failed: %v", domain)
	}
	clock.advance(time.Minute)
	if _, domain = svc.Import(context.Background(), bytes.NewReader([]byte("duplicate")), -1); domain == nil || domain.Code != consolecore.CodeArtifactAlreadyExists {
		t.Fatalf("duplicate import domain=%v", domain)
	}
	lookup, domain := svc.Lookup(evidence.ForImported(), first.Metadata.TraceID)
	if domain != nil || !lookup.AcquiredAt.Equal(first.AcquiredAt) {
		t.Fatalf("duplicate import changed imported timestamp: lookup=%+v domain=%v", lookup, domain)
	}
	if domain = svc.Remove(evidence.ForImported(), first.Metadata.TraceID); domain != nil {
		t.Fatalf("remove failed: %v", domain)
	}
	clock.advance(time.Minute)
	second, domain := svc.Import(context.Background(), bytes.NewReader([]byte("second")), -1)
	if domain != nil || !second.AcquiredAt.After(first.AcquiredAt) {
		t.Fatalf("reimport did not renew imported timestamp: first=%+v second=%+v domain=%v", first, second, domain)
	}
}

func TestImportDeclaredLengthLimitRejectsWithoutReading(t *testing.T) {
	processor := newFakeProcessor()
	processor.derivedBytes = nil
	svc := newImportTestService(t, Config{MaxBytes: 3, NeverExpire: true}, processor)
	reader := &countingReader{data: []byte("four")}
	_, domain := svc.Import(context.Background(), reader, 4)
	if domain == nil || domain.Code != consolecore.CodeLimitExceeded || reader.reads != 0 {
		t.Fatalf("expected unread LIMIT_EXCEEDED, reads=%d error=%v", reader.reads, domain)
	}
}

func TestImportAcceptsKnownAndUnknownLengthsAtEffectiveLimit(t *testing.T) {
	for _, declared := range []int64{3, -1} {
		t.Run(fmt.Sprintf("declared-%d", declared), func(t *testing.T) {
			processor := newFakeProcessor()
			processor.derivedBytes = nil
			svc := newImportTestService(t, Config{MaxBytes: 3, NeverExpire: true}, processor)
			if _, domain := svc.Import(context.Background(), bytes.NewReader([]byte("raw")), declared); domain != nil {
				t.Fatalf("Import length %d failed: %v", declared, domain)
			}
		})
	}
}

func TestImportRejectsCanceledRequestBeforeReading(t *testing.T) {
	processor := newFakeProcessor()
	svc := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	reader := &countingReader{data: []byte("unused")}

	_, domain := svc.Import(ctx, reader, -1)
	if domain == nil || domain.Code != consolecore.CodeConsoleError || reader.reads != 0 {
		t.Fatalf("expected unread canceled import, reads=%d error=%v", reader.reads, domain)
	}
}

func TestImportedEvidenceSurvivesTargetScopeRotation(t *testing.T) {
	processor := newFakeProcessor()
	svc := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	if _, domain := svc.Import(context.Background(), bytes.NewReader([]byte("imported")), -1); domain != nil {
		t.Fatalf("Import failed: %v", domain)
	}
	oldScope, cancelOld := testScope("scope-old")
	defer cancelOld()
	svc.ActivateActivity(oldScope)
	newScope, cancelNew := testScope("scope-new")
	defer cancelNew()
	svc.ActivateActivity(newScope)
	svc.InvalidateTargetScope(oldScope.ID, oldScope.Context)

	lookup, domain := svc.Lookup(evidence.ForImported(), "trace-import")
	if domain != nil || !lookup.LocalAvailable {
		t.Fatalf("imported evidence did not survive target rotation: lookup=%+v error=%v", lookup, domain)
	}
}

func TestConcurrentDuplicateImportsPublishExactlyOneWinner(t *testing.T) {
	processor := newFakeProcessor()
	svc := newImportTestService(t, Config{Unlimited: true, NeverExpire: true}, processor)
	const contenders = 20
	start := make(chan struct{})
	results := make(chan *consolecore.Error, contenders)
	var wait sync.WaitGroup
	wait.Add(contenders)
	for index := 0; index < contenders; index++ {
		go func() {
			defer wait.Done()
			<-start
			_, domain := svc.Import(context.Background(), bytes.NewReader([]byte("same-trace")), -1)
			results <- domain
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	winners := 0
	duplicates := 0
	for domain := range results {
		if domain == nil {
			winners++
		} else if domain.Code == consolecore.CodeArtifactAlreadyExists {
			duplicates++
		} else {
			t.Fatalf("unexpected concurrent import error: %v", domain)
		}
	}
	if winners != 1 || duplicates != contenders-1 {
		t.Fatalf("winners=%d duplicates=%d", winners, duplicates)
	}
	snapshot, domain := svc.StorageSnapshot()
	if domain != nil || snapshot.AcquiredCount != 1 {
		t.Fatalf("unexpected storage after duplicate race: snapshot=%+v error=%v", snapshot, domain)
	}
}

type countingReader struct {
	data   []byte
	reads  int
	offset int
}

func (reader *countingReader) Read(p []byte) (int, error) {
	reader.reads++
	if reader.offset >= len(reader.data) {
		return 0, io.EOF
	}
	n := copy(p, reader.data[reader.offset:])
	reader.offset += n
	return n, nil
}
