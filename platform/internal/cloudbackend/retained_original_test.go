package cloudbackend

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
)

func TestRetainedRunStartupResponse(t *testing.T) {
	server := New().servingHandler()
	collection := createApplicationPath + "/" + retainedTestNamespace + "/runs"
	item := collection + "/" + retainedTestID(2)
	for _, route := range []struct{ method, path string }{
		{http.MethodGet, collection}, {http.MethodGet, item}, {http.MethodGet, item + "/raw"},
		{http.MethodPost, item + "/analysis/summary"},
	} {
		response := httptest.NewRecorder()
		server.ServeHTTP(response, httptest.NewRequest(route.method, route.path, nil))
		if response.Code != http.StatusServiceUnavailable ||
			response.Header().Get("Cache-Control") != "no-store" ||
			!strings.Contains(response.Body.String(), "Cloud is starting. Retry the request.") {
			t.Errorf("%s %s was not recognized before readiness: %d %s", route.method, route.path, response.Code, response.Body.String())
		}
	}
}

func TestRetainedRunOpenOriginal(t *testing.T) {
	for _, operation := range []string{"missing", "file swap", "namespace swap", "nonregular", "noncanonical", "same-file edit"} {
		t.Run(operation, func(t *testing.T) {
			root := t.TempDir()
			hint := retainedHint{retainedTestNamespace, retainedTestID(2), retainedTestID(3)}
			raw := retainedTestBytes(hint.namespace, hint.sessionID, hint.traceID, "ALWAYS", false)
			path := retainedTestWrite(t, root, hint.namespace, hint.filename(), raw)
			index := newRetainedRuns(root, nil)
			index.scan(t.Context())
			run := waitRetainedLookup(t, index, hint.namespace, hint.sessionID, retainedHit)
			switch operation {
			case "missing":
				if err := os.Remove(path); err != nil {
					t.Fatal(err)
				}
			case "file swap":
				if err := os.Rename(path, path+".previous"); err != nil {
					t.Fatal(err)
				}
				retainedTestWrite(t, root, hint.namespace, hint.filename(), raw)
			case "namespace swap":
				if err := os.Rename(filepath.Dir(path), filepath.Dir(path)+".previous"); err != nil {
					t.Fatal(err)
				}
				retainedTestWrite(t, root, hint.namespace, hint.filename(), raw)
			case "nonregular":
				if err := os.Rename(path, path+".previous"); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			case "noncanonical":
				alias := filepath.Join(filepath.Dir(path), strings.ToUpper(hint.filename()))
				if err := os.Rename(path, path+".previous"); err != nil {
					t.Fatal(err)
				}
				if err := os.Rename(path+".previous", alias); err != nil {
					t.Fatal(err)
				}
			case "same-file edit":
				retainedTestWrite(t, root, hint.namespace, hint.filename(), "readable evidence after change")
			}
			original, domain := index.openOriginal(run)
			if operation == "same-file edit" {
				if domain != nil {
					t.Fatal(domain)
				}
				defer original.Close()
				data, err := io.ReadAll(original)
				if err != nil || string(data) != "readable evidence after change" || original.check() != nil {
					t.Fatalf("original did not use the current same-identity snapshot: %v", err)
				}
			} else if domain == nil || domain.Code != consolecore.CodeTraceNoLongerAvailable {
				if original != nil {
					original.Close()
				}
				t.Fatalf("changed pathname returned %v", domain)
			}
		})
	}
}

type retainedTestSpool struct {
	*os.File
	writeError error
}

func (spool retainedTestSpool) Write(p []byte) (int, error) {
	if spool.writeError != nil {
		return 0, spool.writeError
	}
	return spool.File.Write(p)
}

type retainedLateReader struct {
	reader io.Reader
	max    int
}

func (reader retainedLateReader) Read(p []byte) (int, error) {
	if len(p) > retainedCopyBufferSize {
		return 0, errors.New("copy read exceeds the bounded buffer")
	}
	n, err := reader.reader.Read(p[:min(len(p), reader.max)])
	if errors.Is(err, io.EOF) {
		return n, syscall.EIO
	}
	return n, err
}

func TestRetainedRunAttachmentPreparation(t *testing.T) {
	data := bytes.Repeat([]byte("original\n"), 20000)
	for _, test := range []struct {
		name       string
		makeReader func() io.Reader
		writeError error
		size       int64
		code       consolecore.Code
	}{
		{"exact", func() io.Reader { return retainedLateReader{bytes.NewReader(data), 32768} }, nil, int64(len(data)), ""},
		{"late source failure", func() io.Reader { return retainedLateReader{bytes.NewReader(data[:100]), 25} }, nil, int64(len(data)), consolecore.CodeTraceUnreadable},
		{"short original", func() io.Reader { return bytes.NewReader(data[:100]) }, nil, int64(len(data)), consolecore.CodeTraceUnreadable},
		{"workspace full", func() io.Reader { return bytes.NewReader(data) }, syscall.ENOSPC, int64(len(data)), consolecore.CodeLocalStorageUnavailable},
	} {
		t.Run(test.name, func(t *testing.T) {
			spool, err := os.CreateTemp(t.TempDir(), "retained-copy-*")
			if err != nil {
				t.Fatal(err)
			}
			defer spool.Close()
			checked := false
			domain := prepareRetainedCopy(t.Context(), test.makeReader(), retainedTestSpool{spool, test.writeError}, test.size, func() *consolecore.Error {
				checked = true
				return nil
			})
			if test.code == "" {
				prepared, err := io.ReadAll(spool)
				if domain != nil || err != nil || !checked || !bytes.Equal(prepared, data) {
					t.Fatalf("prepared copy differs from the original: %v, %v", domain, err)
				}
			} else if domain == nil || domain.Code != test.code || checked {
				t.Fatalf("prepared copy returned %v, want %v with no final check", domain, test.code)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if result := prepareRetainedCopy(ctx, nil, nil, 100, nil); result != nil {
		t.Fatal(result)
	}
}
