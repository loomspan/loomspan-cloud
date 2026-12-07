package savedupload

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/frameworktest"
	"github.com/loomspan/loomspan-cloud/platform/internal/traceanalysis"
	"github.com/loomspan/loomspan-cloud/platform/internal/workspace"
)

func savedAnalysisFixture(t *testing.T, maxBytes int64) (*artifact.Service, *traceanalysis.Service) {
	t.Helper()
	work, err := workspace.Open(filepath.Join(t.TempDir(), "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := work.Close(); err != nil {
			t.Error(err)
		}
	})
	analysis := traceanalysis.NewServiceForCompatibilityVersion(nil, frameworktest.CompatibilityVersion(t))
	artifacts, err := artifact.New(artifact.Config{MaxBytes: maxBytes, IdleTTL: time.Hour}, artifact.Dependencies{
		Workspace: work, Processor: analysis, FileOnly: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(artifacts.Close)
	analysis.SetArtifactService(artifacts)
	return artifacts, analysis
}

func TestSavedUploadAnalysisSelection(t *testing.T) {
	artifacts, analysis := savedAnalysisFixture(t, 8<<20)
	store := testStore(t, temporaryRoot(t))
	ctx := t.Context()
	original := fixture(t)
	second := []byte(strings.NewReplacer(`"default"`, `"secondx"`, "default:test-entry", "secondx:test-entry").Replace(string(original)))
	replacement := bytes.ReplaceAll(original, []byte("test-entry"), []byte("next-entry"))
	imported, domain := artifacts.Import(ctx, bytes.NewReader(original), int64(len(original)))
	requireSuccess(t, domain)
	first, domain := store.Save(ctx, saveRequest(destination, original, confirmed))
	requireSuccess(t, domain)
	_, domain = store.Save(ctx, saveRequest("other", second, confirmed))
	requireSuccess(t, domain)
	ref, handle, _, domain := store.ResolveAnalysisByID(ctx, artifacts, destination, IDForTrace(fixtureID))
	requireSuccess(t, domain)
	other, otherHandle, _, domain := store.ResolveAnalysisByID(ctx, artifacts, "other", IDForTrace(fixtureID))
	requireSuccess(t, domain)
	if ref != evidence.ForSavedUpload(destination) || other != evidence.ForSavedUpload("other") ||
		handle == otherHandle || handle == imported.Handle || otherHandle == imported.Handle {
		t.Fatal("analysis selected the wrong evidence source or destination")
	}
	for _, item := range []struct {
		ref       evidence.Reference
		handle    artifact.Handle
		namespace string
	}{
		{ref, handle, "default"}, {other, otherHandle, "secondx"}, {evidence.ForImported(), imported.Handle, "default"},
	} {
		summary, domain := analysis.GetSummary(ctx, item.ref, traceanalysis.SummaryRequest{Handle: item.handle})
		requireSuccess(t, domain)
		if summary.EntryNamespace != item.namespace {
			t.Fatalf("summary namespace = %s, want %s", summary.EntryNamespace, item.namespace)
		}
	}
	query := traceanalysis.RecordQuery{Handle: handle, PageSize: 1}
	page, domain := analysis.QueryRecords(ctx, ref, query)
	requireSuccess(t, domain)
	if len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("fixture did not produce a continuation: %+v", page)
	}
	query.Cursor = page.NextCursor
	_, cached, _, domain := store.ResolveAnalysisByID(ctx, artifacts, destination, IDForTrace(fixtureID))
	requireSuccess(t, domain)
	if cached != handle {
		t.Fatal("current copy did not reuse its derived bundle")
	}
	next, domain := analysis.QueryRecords(ctx, ref, query)
	requireSuccess(t, domain)
	if len(next.Items) != 1 || next.Items[0].Sequence == page.Items[0].Sequence {
		t.Fatalf("continuation returned the first page again: %+v", next)
	}
	changeMeaning := query
	changeMeaning.Filter.LiteralText = "different"
	_, domain = analysis.QueryRecords(ctx, ref, changeMeaning)
	requireCode(t, domain, consolecore.CodeInvalidCursor)
	for _, target := range []struct {
		ref    evidence.Reference
		handle artifact.Handle
	}{{other, otherHandle}, {evidence.ForImported(), imported.Handle}} {
		query.Handle = target.handle
		_, domain = analysis.QueryRecords(ctx, target.ref, query)
		requireCode(t, domain, consolecore.CodeTargetChanged)
	}
	lease, domain := artifacts.Use(ref, handle)
	requireSuccess(t, domain)
	defer lease.Close(false)
	request := saveRequest(destination, replacement, confirmed)
	request.Overwrite = true
	saved, domain := store.Save(ctx, request)
	requireSuccess(t, domain)
	if saved.Entry != first.Entry {
		t.Fatalf("replacement should have the same display metadata: %+v, %+v", first.Entry, saved.Entry)
	}
	_, updated, _, domain := store.ResolveAnalysisByID(ctx, artifacts, destination, IDForTrace(fixtureID))
	requireSuccess(t, domain)
	if updated == handle {
		t.Error("replacement reused the previous file's analysis")
	}
	query.Handle = updated
	_, domain = analysis.QueryRecords(ctx, ref, query)
	requireCode(t, domain, consolecore.CodeStaleCursor)
	summary, domain := analysis.GetSummary(ctx, ref, traceanalysis.SummaryRequest{Handle: updated})
	requireSuccess(t, domain)
	if summary.EntrySkill != "default:next-entry" {
		t.Fatalf("replacement analysis = %s", summary.EntrySkill)
	}
	raw, err := lease.OpenComponent(artifact.ComponentRawArtifact)
	if err != nil {
		t.Fatal(err)
	}
	data, err := io.ReadAll(raw)
	raw.Close()
	if err != nil || !bytes.Equal(data, original) {
		t.Fatal("replacement changed the previously leased snapshot")
	}
	requireSuccess(t, store.DeleteByID(destination, IDForTrace(fixtureID)))
	_, _, _, domain = store.ResolveAnalysisByID(ctx, artifacts, destination, IDForTrace(fixtureID))
	requireCode(t, domain, consolecore.CodeNotFound)
	_, domain = analysis.GetSummary(ctx, evidence.ForImported(), traceanalysis.SummaryRequest{Handle: imported.Handle})
	requireSuccess(t, domain)
	artifacts.Close()
	requireCurrent(t, store, Entry{Namespace: "other", UploadID: IDForTrace(fixtureID), TraceID: fixtureID, SizeBytes: int64(len(second)), ConfirmedAt: confirmed}, second)
}

func TestSavedUploadAnalysisCapacityPreservesOriginal(t *testing.T) {
	raw := fixture(t)
	artifacts, _ := savedAnalysisFixture(t, int64(len(raw)))
	store := New(temporaryRoot(t), traceanalysis.NewServiceForCompatibilityVersion(nil, frameworktest.CompatibilityVersion(t)), int64(len(raw)))
	saved, domain := store.Save(t.Context(), saveRequest(destination, raw, confirmed))
	requireSuccess(t, domain)
	_, _, _, domain = store.ResolveAnalysisByID(t.Context(), artifacts, destination, IDForTrace(fixtureID))
	requireCode(t, domain, consolecore.CodeLocalStorageUnavailable)
	var limit *consolecore.Error
	if !errors.As(domain.Unwrap(), &limit) || limit.Code != consolecore.CodeLimitExceeded ||
		limit.Details.LimitName != "trace-workspace.max-bytes" {
		t.Fatalf("derived write failed for a reason other than cache capacity: %v", domain.Unwrap())
	}
	requireCurrent(t, store, saved.Entry, raw)
	inspected, domain := store.Inspect(t.Context(), destination, IDForTrace(fixtureID))
	requireSuccess(t, domain)
	if inspected.Entry != saved.Entry {
		t.Fatalf("basic inspection changed after a derived cache failure: %+v", inspected.Entry)
	}
	requireSuccess(t, store.DeleteByID(destination, IDForTrace(fixtureID)))
}
