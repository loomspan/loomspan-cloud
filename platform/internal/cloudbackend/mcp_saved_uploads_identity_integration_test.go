package cloudbackend

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestCloudMCPSavedUploadLongTraceIDs(t *testing.T) {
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
	} {
		t.Run(test.name, func(t *testing.T) {
			original := bytes.ReplaceAll(savedUploadFixtureBytes(t), []byte(savedFixtureTraceID), []byte(test.id))
			preview := mcpDecode[savedupload.PreviewResult](t, mcpTool(t, fixture, session, "import_trace", mcpArgs{
				"applicationId": fixture.namespace,
				"mode":          "preview",
				"traceBase64":   base64.StdEncoding.EncodeToString(original),
			}))
			if preview.TraceID != test.id || preview.RecordedNamespace != "default" {
				t.Fatal("preview did not preserve the recorded confirmation facts")
			}
			confirm := cloudTraceImport(fixture.namespace, preview.TraceID, original, false)
			confirm["recordedNamespace"] = preview.RecordedNamespace
			saved := mcpDecode[struct {
				savedupload.UploadResult
				UploadID string
			}](t, mcpTool(t, fixture, session, "import_trace", confirm))
			if saved.TraceID != test.id {
				t.Fatal("import did not confirm the selected ID")
			}
			defer mcpTool(t, fixture, session, "delete_saved_upload", cloudSavedSelection(fixture.namespace, test.id))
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
			selection := mcpArgs{"applicationId": fixture.namespace, "source": "SAVED_UPLOAD", "uploadId": uploadID}
			detail := mcpDecode[savedMCPEnvelope[struct{ Evidence struct{ TraceID string } }]](t, mcpTool(t, fixture, session, "LOOMSPAN_get_trace", selection))
			if detail.Result.Evidence.TraceID != test.id {
				t.Fatal("inspection did not preserve the full recorded trace ID")
			}
			mcptest.ReadSavedOriginal(t, fixture.ctx, session, selection, original)
		})
	}
}
