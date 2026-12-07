package savedupload

import (
	"bytes"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/frameworktest"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
)

func TestPersistentRawTraceRangeRejectsSameSizeReplacement(t *testing.T) {
	original := fixture(t)
	replacement := bytes.ReplaceAll(original, []byte("test-entry"), []byte("next-entry"))
	store := New(temporaryRoot(t), traceanalysis.NewServiceForCompatibilityVersion(nil, frameworktest.CompatibilityVersion(t)), 0)
	first, domain := store.Save(t.Context(), saveRequest(destination, original, confirmed))
	requireSuccess(t, domain)
	read := func(continuation string, bound int) (traceanalysis.ByteRangeResult, *consolecore.Error) {
		snapshot, domain := store.OpenRawRange(destination, IDForTrace(fixtureID))
		if domain != nil {
			return traceanalysis.ByteRangeResult{}, domain
		}
		return traceanalysis.ReadPersistentRawRange(t.Context(), snapshot, "console", evidence.ForSavedUpload(destination), fixtureID, nil, continuation, bound)
	}
	part, domain := read("", 101)
	requireSuccess(t, domain)
	if part.NextCursor == "" || !part.HasMore {
		t.Fatal("first part did not supply a continuation")
	}
	request := saveRequest(destination, replacement, confirmed)
	request.Overwrite = true
	second, domain := store.Save(t.Context(), request)
	requireSuccess(t, domain)
	if first.Entry != second.Entry || bytes.Equal(original, replacement) {
		t.Fatal("test needs new bytes and identical copy size and modification time")
	}
	_, domain = read(part.NextCursor, 101)
	requireCode(t, domain, consolecore.CodeStaleCursor)
	updated, domain := read("", traceanalysis.MaxRangeBytes)
	requireSuccess(t, domain)
	if updated.Encoding != traceanalysis.RangeEncodingText || !bytes.Equal(updated.Content, replacement) || updated.HasMore {
		t.Fatal("fresh range did not return the replacement")
	}
	requireSuccess(t, store.DeleteByID(destination, IDForTrace(fixtureID)))
	_, domain = read(part.NextCursor, 101)
	requireCode(t, domain, consolecore.CodeNotFound)
}
