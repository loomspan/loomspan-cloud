package traceanalysis

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

// RawSnapshot describes an already authorized, open original.
type RawSnapshot struct {
	reader      io.ReadSeekCloser
	size        int64
	fingerprint string
	check       func() *consolecore.Error
}

// Close releases an opened snapshot that will not be passed to a range read.
func (snapshot RawSnapshot) Close() error {
	return snapshot.reader.Close()
}

func OpenRawSnapshot(reader io.ReadSeekCloser, file *os.File, info fs.FileInfo, check func() *consolecore.Error) (RawSnapshot, error) {
	identity, err := fileIdentity(file, info)
	if err != nil {
		reader.Close()
		return RawSnapshot{}, err
	}
	snapshot := NewRawSnapshot(reader, identity, info)
	snapshot.check = check
	return snapshot, nil
}

func NewRawSnapshot(reader io.ReadSeekCloser, identity string, info fs.FileInfo) RawSnapshot {
	fingerprint := sha256.Sum256(fmt.Appendf(nil, "%s:%d:%d", identity, info.Size(), info.ModTime().UnixNano()))
	return RawSnapshot{reader: reader, size: info.Size(), fingerprint: fmt.Sprintf("%x", fingerprint)}
}

// ReadPersistentRawRange consumes the opened snapshot. Each caller must reopen
// the explicitly selected original through its authorization boundary.
func ReadPersistentRawRange(ctx context.Context, snapshot RawSnapshot, profile string, ref evidence.Reference, selectionID string, start *int64, continuation string, maxBytes int) (ByteRangeResult, *consolecore.Error) {
	defer snapshot.Close()
	var request RangeRequest
	if start != nil {
		if continuation != "" {
			return ByteRangeResult{}, consolecore.NewError(consolecore.CodeInvalidArgument,
				"A range start and continuation cannot be supplied together.", ref.ID(), consolecore.Details{}, nil)
		}
		request.Start = *start
	}
	var domain *consolecore.Error
	request.MaxBytes, domain = validateRangeSize(ref, maxBytes)
	if domain != nil {
		return ByteRangeResult{}, domain
	}
	owner, err := canonicalizeRequest([]string{profile, string(ref.Source), ref.PersistentOwner().ID(), selectionID})
	if err != nil {
		return ByteRangeResult{}, cursorError(ref.ID(), err)
	}
	fingerprint := fmt.Sprint(request.MaxBytes)
	if continuation != "" {
		cursor, err := decodeCursor(continuation)
		if err != nil || cursor.Op != cursorOpPersistentRawRange || cursor.SearchState != nil || cursor.OwnerKey != owner || cursor.Fingerprint != fingerprint {
			return ByteRangeResult{}, consolecore.NewError(consolecore.CodeInvalidCursor,
				"The continuation does not match this range selection.", ref.ID(), consolecore.Details{}, err)
		}
		if cursor.Handle != snapshot.fingerprint {
			return ByteRangeResult{}, consolecore.NewError(consolecore.CodeStaleCursor,
				"The selected original changed. Start the download again.", ref.ID(), consolecore.Details{}, nil)
		}
		request.Start = cursor.Position
	}
	trace := TraceContext{Evidence: ref}
	reader := snapshot.reader
	if ref.Source == evidence.SourceRetainedRun {
		trace.TraceID, trace.SessionID = ref.Retained.TraceID, ref.Retained.SessionID
		reader = &rangeReadObservation{ReadSeekCloser: reader}
	}
	result, domain := readBoundedRawRange(ctx, trace, request, snapshot.size, func() (io.ReadSeekCloser, error) {
		return reader, nil
	}, func(end int64) (string, error) {
		return encodeRangeCursor(cursorOpPersistentRawRange, owner, artifact.Handle(snapshot.fingerprint), fingerprint, end)
	})
	if observed, ok := reader.(*rangeReadObservation); ok {
		if ctx.Err() != nil {
			return ByteRangeResult{}, canceledError(ctx.Err())
		}
		if domain != nil && domain.Code == consolecore.CodeLocalStorageUnavailable {
			return ByteRangeResult{}, consolecore.TraceUnreadable(domain)
		}
		if domain == nil && observed.err != nil {
			return ByteRangeResult{}, consolecore.TraceUnreadable(observed.err)
		}
	}
	if domain == nil && snapshot.check != nil {
		if domain := snapshot.check(); domain != nil {
			return ByteRangeResult{}, domain
		}
	}
	return result, domain
}

// io.ReadFull can suppress an error returned alongside a complete prefix.
type rangeReadObservation struct {
	io.ReadSeekCloser
	err error
}

func (reader *rangeReadObservation) Read(p []byte) (int, error) {
	n, err := reader.ReadSeekCloser.Read(p)
	if err != nil && !errors.Is(err, io.EOF) {
		reader.err = err
	}
	return n, err
}
