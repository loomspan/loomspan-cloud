package cloudbackend

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestInvokeFileStructure(t *testing.T) {
	var dispatches atomic.Int32
	fixture := startReviewedPackFixtureWithInvoke(t, "invoke_file_structure", func() string {
		return `[{"namespace":"u1-sales","generationId":"gen-a","publicationVersion":"version-a","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`
	}, func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"result":"accepted","sessionId":"fixture"}`)
	})
	pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
	revision, _, err := (postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}}).accept(fixture.ctx,
		Application{Namespace: fixture.namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
	if err != nil {
		t.Fatal(err)
	}
	seedConfirmedPublication(t, fixture.db, fixture.namespace, revision.ID, "version-a")
	eventually(t, "eligible file invocation namespace", func() bool { _, ok := fixture.backend.InvokeTarget(fixture.namespace); return ok })
	invoke := func(t *testing.T, media string, body []byte) int {
		t.Helper()
		request, err := http.NewRequestWithContext(fixture.ctx, http.MethodPost,
			fixture.base+createApplicationPath+"/"+fixture.namespace+"/invoke", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", fixture.owner)
		request.Header.Set("Content-Type", media)
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		response.Body.Close()
		return response.StatusCode
	}
	media, body := rawInvokeMultipart(t,
		`{"skill":"echo","input":{},"files":[{"part":"upload","path":"/document"}]}`, "upload")
	t.Run("valid multipart with request and file is admitted", func(t *testing.T) {
		for _, ending := range []string{"\r\n", ""} {
			before := dispatches.Load()
			complete := append(bytes.Clone(bytes.TrimSuffix(body, []byte("\r\n"))), ending...)
			if status := invoke(t, media, complete); status != http.StatusOK || dispatches.Load() != before+1 {
				t.Errorf("final boundary ending %q = HTTP %d, added %d dispatches", ending, status, dispatches.Load()-before)
			}
		}
	})
	t.Run("broken final boundary cannot dispatch", func(t *testing.T) {
		for _, ending := range []string{"", "\r\n"} {
			before := dispatches.Load()
			broken := append(bytes.Clone(bytes.TrimSuffix(body, []byte("--\r\n"))), ending...)
			if status := invoke(t, media, broken); status != http.StatusBadRequest || dispatches.Load() != before {
				t.Errorf("non-final boundary ending %q = HTTP %d, added %d dispatches", ending, status, dispatches.Load()-before)
			}
		}
	})
}

func rawInvokeMultipart(t *testing.T, request string, binaryNames ...string) (string, []byte) {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	add := func(disposition, contentType, data string) {
		t.Helper()
		header := textproto.MIMEHeader{"Content-Disposition": {disposition}, "Content-Type": {contentType}}
		part, err := writer.CreatePart(header)
		if err == nil {
			_, err = strings.NewReader(data).WriteTo(part)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	add(`form-data; name="request"`, "application/json", request)
	for _, name := range binaryNames {
		add(`form-data; name="`+name+`"; filename="file.bin"`, "application/octet-stream", "fixture bytes")
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	return writer.FormDataContentType(), body.Bytes()
}
