package cloudbackend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestCloudMCPSavedUploadOpaqueIDs(t *testing.T) {
	fixture := startSavedMCPFixture(t, t.TempDir())
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	ordinary := savedUploadFixtureBytes(t)
	mcpDecode[savedupload.UploadResult](t, mcpTool(t, fixture, session, "import_trace", cloudTraceImport(fixture.namespace, savedFixtureTraceID, ordinary, false)))
	for _, test := range []struct {
		name string
		id   string
	}{
		{"8193_ascii", strings.Repeat("b", 8193)},
		{"8192_escaped", strings.Repeat("<", 8192)},
		{"single_dot", "."},
		{"double_dot", ".."},
	} {
		t.Run(test.name, func(t *testing.T) {
			original := bytes.ReplaceAll(savedUploadFixtureBytes(t), []byte(savedFixtureTraceID), []byte(test.id))
			preview := mcpDecode[savedupload.PreviewResult](t, mcpTool(t, fixture, session, "import_trace", mcpArgs{
				"applicationId": fixture.namespace,
				"mode":          "preview",
				"traceBase64":   base64.StdEncoding.EncodeToString(original),
			}))
			if preview.TraceID != test.id || preview.UploadID != savedupload.IDForTrace(test.id) || preview.RecordedNamespace != "default" {
				t.Fatal("preview did not preserve the recorded confirmation facts")
			}
			confirm := cloudTraceImport(fixture.namespace, preview.TraceID, original, false)
			confirm["recordedNamespace"] = preview.RecordedNamespace
			saved := mcpDecode[savedupload.UploadResult](t, mcpTool(t, fixture, session, "import_trace", confirm))
			if saved.TraceID != test.id {
				t.Fatal("import did not confirm the selected ID")
			}
			rest := sendSavedCloud(fixture.ctx, fixture.base, http.MethodGet, fixture.namespace, "", fixture.owner, nil)
			rest.want(t, http.StatusOK)
			var collection struct{ Uploads []savedupload.Entry }
			if err := json.Unmarshal(rest.body, &collection); err != nil || len(collection.Uploads) != 2 {
				t.Fatal("REST did not list both the ordinary upload and the long-ID upload")
			}
			list := mcpDecode[savedMCPEnvelope[struct{ Items []savedMCPListItem }]](t, mcpTool(t, fixture, session, "LOOMSPAN_list_traces", cloudSavedList(fixture.namespace))).Result
			if len(list.Items) != 2 {
				t.Fatal("MCP did not list both uploads")
			}
			var uploadID string
			for _, item := range list.Items {
				if item.SizeBytes == int64(len(original)) {
					uploadID = item.UploadID
				}
			}
			if uploadID == "" || uploadID != saved.UploadID {
				t.Fatal("listing did not provide a selection for the large recorded ID")
			}
			if !slices.ContainsFunc(collection.Uploads, func(entry savedupload.Entry) bool {
				return entry.TraceID == test.id && entry.UploadID == uploadID && entry.SizeBytes == int64(len(original))
			}) {
				t.Fatal("REST and MCP did not expose the same precise upload selection")
			}
			item := "/" + uploadID
			inspect := sendSavedCloud(fixture.ctx, fixture.base, http.MethodGet, fixture.namespace, item, fixture.owner, nil)
			summary := sendSavedCloud(fixture.ctx, fixture.base, http.MethodPost, fixture.namespace, item+"/analysis/summary",
				fixture.owner, strings.NewReader(`{"source":"SAVED_UPLOAD"}`))
			for _, result := range []publishHTTPResult{inspect, summary} {
				result.want(t, http.StatusOK)
				var selected struct{ TraceID string }
				if err := json.Unmarshal(result.body, &selected); err != nil || selected.TraceID != test.id {
					t.Fatalf("REST did not return the selected recorded ID: %v", err)
				}
			}
			download := sendSavedCloud(fixture.ctx, fixture.base, http.MethodGet, fixture.namespace, "/"+uploadID+"/raw", fixture.owner, nil)
			download.want(t, http.StatusOK)
			if !bytes.Equal(download.body, original) {
				t.Fatal("REST did not return the same original as MCP")
			}
			selection := mcpArgs{"applicationId": fixture.namespace, "source": "SAVED_UPLOAD", "uploadId": uploadID}
			detail := mcpDecode[savedMCPEnvelope[struct{ Evidence struct{ TraceID string } }]](t, mcpTool(t, fixture, session, "LOOMSPAN_get_trace", selection))
			if detail.Result.Evidence.TraceID != test.id {
				t.Fatal("inspection did not preserve the full recorded trace ID")
			}
			mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, original)
			sendSavedCloud(fixture.ctx, fixture.base, http.MethodDelete, fixture.namespace, item, fixture.owner, nil).want(t, http.StatusNoContent)
			sendSavedCloud(fixture.ctx, fixture.base, http.MethodGet, fixture.namespace, item, fixture.owner, nil).want(t, http.StatusNotFound)
			if test.name == "8192_escaped" {
				response := sendSavedCloud(fixture.ctx, fixture.base, http.MethodPost, fixture.namespace, "?mode=preview", fixture.owner, bytes.NewReader(original))
				response.want(t, http.StatusOK)
				var restPreview savedupload.PreviewResult
				if err := json.Unmarshal(response.body, &restPreview); err != nil || restPreview.RecordedFacts != preview.RecordedFacts || restPreview.TraceID != preview.TraceID {
					t.Fatal("REST preview did not expose the same confirmation facts as MCP")
				}
				confirm := "?" + url.Values{"mode": {"save"}, "destination": {fixture.namespace},
					"uploadId": {restPreview.UploadID}, "recordedNamespace": {restPreview.RecordedNamespace}}.Encode()
				sendSavedCloud(fixture.ctx, fixture.base, http.MethodPost, fixture.namespace, confirm, fixture.owner, bytes.NewReader(original)).want(t, http.StatusOK, uploadID)
				mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, original)
				sendSavedCloud(fixture.ctx, fixture.base, http.MethodDelete, fixture.namespace, item, fixture.owner, nil).want(t, http.StatusNoContent)
			}
		})
	}
}
