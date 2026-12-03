package traceanalysis

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"io/fs"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
)

// RawSnapshot describes an already authorized, open original.
type RawSnapshot struct {
	reader      io.ReadSeekCloser
	size        int64
	fingerprint string
}

func NewRawSnapshot(reader io.ReadSeekCloser, identity string, info fs.FileInfo) RawSnapshot {
	fingerprint := sha256.Sum256(fmt.Appendf(nil, "%s:%d:%d", identity, info.Size(), info.ModTime().UnixNano()))
	return RawSnapshot{reader: reader, size: info.Size(), fingerprint: fmt.Sprintf("%x", fingerprint)}
}

// ReadPersistentRawRange consumes the opened snapshot. Each caller must reopen
// the explicitly selected original through its authorization boundary.
func ReadPersistentRawRange(ctx context.Context, snapshot RawSnapshot, profile string, ref evidence.Reference, selectionID string, start *int64, continuation string, maxBytes int) (ByteRangeResult, *consolecore.Error) {
	defer snapshot.reader.Close()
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
	owner, err := canonicalizeRequest([]string{profile, string(ref.Source), ref.SavedNamespace, selectionID})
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
	return readBoundedRawRange(ctx, trace, request, snapshot.size, func() (io.ReadSeekCloser, error) {
		return snapshot.reader, nil
	}, func(end int64) (string, error) {
		return encodeRangeCursor(cursorOpPersistentRawRange, owner, artifact.Handle(snapshot.fingerprint), fingerprint, end)
	})
}
