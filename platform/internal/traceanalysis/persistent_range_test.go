package traceanalysis

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

type trackedOriginal struct {
	*bytes.Reader
	read   int
	closed bool
}

type testRangeFault struct {
	*trackedOriginal
	seekFault bool
	afterRead bool
}

func (reader *testRangeFault) Seek(offset int64, whence int) (int64, error) {
	if reader.seekFault {
		return 0, syscall.EIO
	}
	return reader.trackedOriginal.Seek(offset, whence)
}

func (reader *testRangeFault) Read(p []byte) (int, error) {
	n, err := reader.trackedOriginal.Read(p)
	if reader.afterRead && n > 0 {
		return n, syscall.EIO
	}
	return n, err
}

func TestRetainedPersistentRange(t *testing.T) {
	raw := []byte("prefix and remaining bytes")
	root := t.TempDir()
	path := filepath.Join(root, "retained")
	version := time.Unix(23, 0)
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	selection := evidence.RetainedSelection{Namespace: "u1-app", CreatedAt: version, TraceID: "trace", SessionID: "session"}
	ref := evidence.ForRetainedRun(selection)
	read := func(snapshot RawSnapshot, ref evidence.Reference, token string, count int) (ByteRangeResult, *consolecore.Error) {
		t.Helper()
		return ReadPersistentRawRange(t.Context(), snapshot, "cloud", ref, selection.TraceID, nil, token, count)
	}
	open := func() RawSnapshot {
		t.Helper()
		file, err := os.Open(path)
		if err != nil {
			t.Fatal(err)
		}
		stat, err := file.Stat()
		if err != nil {
			file.Close()
			t.Fatal(err)
		}
		snapshot, err := OpenRawSnapshot(file, file, stat, nil)
		if err != nil {
			t.Fatal(err)
		}
		return snapshot
	}
	first, domain := read(open(), ref, "", 5)
	if domain != nil || first.NextCursor == "" || first.Context.TraceID != selection.TraceID || first.Context.SessionID != selection.SessionID {
		t.Fatalf("first retained range=%+v error=%v", first, domain)
	}
	expectCode := func(snapshot RawSnapshot, ref evidence.Reference, token string, count int, code consolecore.Code) {
		t.Helper()
		result, domain := read(snapshot, ref, token, count)
		if domain == nil || domain.Code != code || result.NextCursor != "" {
			t.Fatalf("range=%+v error=%v want=%v", result, domain, code)
		}
	}
	expectCode(open(), ref, first.NextCursor, 6, consolecore.CodeInvalidCursor)
	expectCode(open(), evidence.ForSavedUpload(selection.Namespace), first.NextCursor, 5, consolecore.CodeInvalidCursor)
	for _, modified := range []evidence.RetainedSelection{
		{Namespace: "u2-app", CreatedAt: version, TraceID: "trace", SessionID: "session"},
		{Namespace: "u1-app", CreatedAt: version.Add(time.Second), TraceID: "trace", SessionID: "session"},
		{Namespace: "u1-app", CreatedAt: version, TraceID: "trace", SessionID: "other-session"},
	} {
		expectCode(open(), evidence.ForRetainedRun(modified), first.NextCursor, 5, consolecore.CodeInvalidCursor)
	}
	if err := os.Rename(path, filepath.Join(root, "previous")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	expectCode(open(), ref, first.NextCursor, 5, consolecore.CodeStaleCursor)
	newRange, domain := read(open(), ref, "", 5)
	if domain != nil {
		t.Fatal(domain)
	}
	if err := os.Chtimes(path, version, version); err != nil {
		t.Fatal(err)
	}
	expectCode(open(), ref, newRange.NextCursor, 5, consolecore.CodeStaleCursor)
	for _, reader := range []io.ReadSeekCloser{
		&testRangeFault{trackedOriginal: &trackedOriginal{Reader: bytes.NewReader(raw)}, seekFault: true},
		&testRangeFault{trackedOriginal: &trackedOriginal{Reader: bytes.NewReader(raw)}, afterRead: true},
		&trackedOriginal{Reader: bytes.NewReader(raw[:2])},
	} {
		expectCode(NewRawSnapshot(reader, "file", info), ref, "", 5, consolecore.CodeTraceUnreadable)
	}
	snapshot := open()
	snapshot.check = func() *consolecore.Error { return consolecore.TraceUnreadable(io.ErrUnexpectedEOF) }
	expectCode(snapshot, ref, "", 5, consolecore.CodeTraceUnreadable)
}

func (reader *trackedOriginal) Read(buffer []byte) (int, error) {
	n, err := reader.Reader.Read(buffer)
	reader.read += n
	return n, err
}

func (reader *trackedOriginal) Close() error {
	reader.closed = true
	return nil
}

func TestPersistentRawTraceRange(t *testing.T) {
	original := append([]byte("Aé!"), bytes.Repeat([]byte("z"), 2*DefaultRangeBytes)...)
	path := filepath.Join(t.TempDir(), "original")
	if err := os.WriteFile(path, original, 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	ref := evidence.ForSavedUpload("default")
	read := func(ctx context.Context, profile string, ref evidence.Reference, id string, start *int64, continuation string, maxBytes int) (ByteRangeResult, *consolecore.Error, int) {
		t.Helper()
		reader := &trackedOriginal{Reader: bytes.NewReader(original)}
		value, domain := ReadPersistentRawRange(ctx, NewRawSnapshot(reader, "selected-file", info), profile, ref, id, start, continuation, maxBytes)
		if !reader.closed {
			t.Fatal("range left the original open")
		}
		return value, domain, reader.read
	}
	ctx := t.Context()
	var zero int64
	split, domain, consumed := read(ctx, "console", ref, "trace", &zero, "", 2)
	if domain != nil || consumed != 2 || split.ActualStart != 0 || split.ActualEnd != 2 || split.TotalLength != int64(len(original)) ||
		split.Encoding != RangeEncodingBase64 || string(split.Content) != "QcM=" || split.NextCursor == "" {
		t.Fatalf("wrong split rune result: %+v; consumed=%d; error=%v", split, consumed, domain)
	}
	trailing, domain, consumed := read(ctx, "console", ref, "trace", nil, split.NextCursor, 2)
	if domain != nil || consumed != 2 || trailing.ActualStart != 2 || trailing.ActualEnd != 4 || string(trailing.Content) != "qSE=" {
		t.Fatalf("wrong second split rune range: %+v; consumed=%d; error=%v", trailing, consumed, domain)
	}
	first, domain, consumed := read(ctx, "console", ref, "trace", nil, "", 0)
	if domain != nil || consumed != DefaultRangeBytes || first.Encoding != RangeEncodingText || !bytes.Equal(first.Content, original[:DefaultRangeBytes]) {
		t.Fatalf("default range consumed %d bytes: %v", consumed, domain)
	}
	for _, bound := range []int{0, DefaultRangeBytes} {
		next, domain, consumed := read(ctx, "console", ref, "trace", nil, first.NextCursor, bound)
		if domain != nil || consumed != DefaultRangeBytes || next.ActualStart != DefaultRangeBytes || next.NextCursor == "" {
			t.Fatalf("normalized continuation(%d) consumed %d bytes: %v", bound, consumed, domain)
		}
		last, domain, consumed := read(ctx, "console", ref, "trace", nil, next.NextCursor, bound)
		if domain != nil || consumed != 4 || last.ActualEnd != int64(len(original)) || last.HasMore || last.NextCursor != "" {
			t.Fatalf("wrong final range: %+v; %v", last, domain)
		}
	}
	for _, start := range []int64{int64(len(original)), int64(len(original) + 42)} {
		empty, domain, consumed := read(ctx, "console", ref, "trace", &start, "", MaxRangeBytes)
		if domain != nil || consumed != 0 || empty.ActualStart != int64(len(original)) || empty.ActualEnd != empty.ActualStart ||
			len(empty.Content) != 0 || empty.HasMore || empty.NextCursor != "" {
			t.Fatalf("wrong empty EOF range: %+v; %v", empty, domain)
		}
	}
	for _, test := range []struct {
		profile, id string
		ref         evidence.Reference
		start       *int64
		cursor      string
		max         int
		code        consolecore.Code
	}{
		{"cloud", "trace", ref, nil, first.NextCursor, 0, consolecore.CodeInvalidCursor},
		{"console", "different", ref, nil, first.NextCursor, 0, consolecore.CodeInvalidCursor},
		{"console", "trace", evidence.ForSavedUpload("other"), nil, first.NextCursor, 0, consolecore.CodeInvalidCursor},
		{"console", "trace", evidence.ForImported(), nil, first.NextCursor, 0, consolecore.CodeInvalidCursor},
		{"console", "trace", ref, nil, first.NextCursor, DefaultRangeBytes - 1, consolecore.CodeInvalidCursor},
		{"console", "trace", ref, &zero, first.NextCursor, 0, consolecore.CodeInvalidArgument},
		{"console", "trace", ref, nil, "", MaxRangeBytes + 1, consolecore.CodeLimitExceeded},
	} {
		_, domain, consumed := read(ctx, test.profile, test.ref, test.id, test.start, test.cursor, test.max)
		if domain == nil || domain.Code != test.code || consumed != 0 {
			t.Fatalf("invalid request consumed %d bytes and returned %v, want %v", consumed, domain, test.code)
		}
	}
	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if _, domain, consumed := read(canceled, "console", ref, "trace", nil, "", 0); domain == nil || consumed != 0 {
		t.Fatalf("canceled request consumed %d bytes and returned %v", consumed, domain)
	}
	short := &trackedOriginal{Reader: bytes.NewReader(original[:1])}
	value, domain := ReadPersistentRawRange(ctx, NewRawSnapshot(short, "selected-file", info), "console", ref, "trace", nil, "", 0)
	if domain == nil || domain.Code != consolecore.CodeLocalStorageUnavailable || value.NextCursor != "" || !short.closed {
		t.Fatalf("short read returned a continuation or the wrong error: %+v; %v", value, domain)
	}
}
