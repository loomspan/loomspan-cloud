package savedupload

import (
	"context"
	"errors"
	"io"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
)

// Preview validates and measures an incoming trace without creating any files.
func (store *Store) Preview(ctx context.Context, raw io.Reader, declaredLength int64) (artifact.TraceMetadata, *consolecore.Error) {
	input, domain := store.input(ctx, raw, declaredLength, "")
	if domain != nil {
		return artifact.TraceMetadata{}, domain
	}
	metadata, domain := store.validate(ctx, input)
	if input.err != nil || domain == nil {
		if readDomain := input.result(declaredLength, ""); readDomain != nil {
			return artifact.TraceMetadata{}, readDomain
		}
	}
	if domain != nil {
		return artifact.TraceMetadata{}, domain
	}
	metadata.SizeBytes = input.observed
	return metadata, nil
}

func (store *Store) validate(ctx context.Context, raw io.Reader) (artifact.TraceMetadata, *consolecore.Error) {
	preflight, domain := store.processor.PreflightImport(ctx, raw)
	if domain != nil {
		return artifact.TraceMetadata{}, domain
	}
	result, domain := store.processor.Process(artifact.ProcessRequest{
		Context: ctx,
		Metadata: artifact.TraceMetadata{
			TraceID: preflight.Header.TraceID, SessionID: preflight.Header.SessionID,
		},
		Raw: preflight.Raw, Sink: discardSink{},
	})
	return result.Metadata, domain
}

type discardSink struct{}
type discardComponent struct{ io.Writer }

func (discardSink) Create(context.Context, artifact.ComponentName) (artifact.ComponentWriter, *consolecore.Error) {
	return discardComponent{io.Discard}, nil
}

func (discardComponent) Sync() error  { return nil }
func (discardComponent) Close() error { return nil }

var errImportLimit = errors.New("trace import limit exceeded")

type boundedInput struct {
	ctx      context.Context
	raw      io.Reader
	limit    int64
	observed int64
	err      error
}

func (store *Store) input(ctx context.Context, raw io.Reader, declaredLength int64, scope string) (*boundedInput, *consolecore.Error) {
	if ctx == nil || raw == nil || declaredLength < -1 {
		return nil, invalidArgument(scope)
	}
	if err := ctx.Err(); err != nil {
		return nil, canceled(scope, err)
	}
	if declaredLength > store.limit {
		return nil, artifact.ImportLimitError(scope, store.limit)
	}
	return &boundedInput{ctx: ctx, raw: raw, limit: store.limit}, nil
}

func (input *boundedInput) Read(buffer []byte) (n int, err error) {
	defer func() {
		if err != nil && err != io.EOF {
			input.err = err
		}
	}()
	if err := input.ctx.Err(); err != nil {
		return 0, err
	}
	if len(buffer) == 0 {
		return 0, nil
	}
	remaining := input.limit - input.observed
	if remaining == 0 {
		var extra [1]byte
		n, err := input.raw.Read(extra[:])
		if n > 0 {
			return 0, errImportLimit
		}
		return 0, err
	}
	if int64(len(buffer)) > remaining {
		buffer = buffer[:remaining]
	}
	n, err = input.raw.Read(buffer)
	input.observed += int64(n)
	return n, err
}

func (input *boundedInput) result(declaredLength int64, scope string) *consolecore.Error {
	if err := input.ctx.Err(); err != nil {
		return canceled(scope, err)
	}
	switch input.err {
	case errImportLimit:
		return artifact.ImportLimitError(scope, input.limit)
	case nil:
		if declaredLength < 0 || declaredLength == input.observed {
			return nil
		}
		available := false
		return consolecore.NewError(consolecore.CodeInvalidArtifact,
			"The trace file byte count does not match the declared length.", scope,
			consolecore.Details{RawDownloadAvailable: &available}, nil)
	default:
		return consolecore.NewError(consolecore.CodeConsoleError,
			"The trace stream could not be read.", scope, consolecore.Details{}, input.err)
	}
}

func canceled(scope string, err error) *consolecore.Error {
	return consolecore.NewError(consolecore.CodeConsoleError,
		"The trace import was canceled.", scope, consolecore.Details{}, err)
}
