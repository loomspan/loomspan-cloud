package browserapi

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/artifact"
	"github.com/loomspan/loomspan-cloud/platform/internal/consolecore"
	"github.com/loomspan/loomspan-cloud/platform/internal/evidence"
	"github.com/loomspan/loomspan-cloud/platform/internal/savedupload"
)

const localSavedUploadsPath = "/api/console/v1/uploads"

type SavedUploadService interface {
	PreviewUpload(context.Context, string, savedupload.Stream) (savedupload.PreviewResult, *consolecore.Error)
	SaveUpload(context.Context, string, savedupload.Stream, savedupload.Confirmation) (savedupload.Upload, *consolecore.Error)
	Namespaces() ([]string, *consolecore.Error)
	List(string) ([]savedupload.Entry, *consolecore.Error)
	Inspect(context.Context, string, string) (savedupload.Upload, *consolecore.Error)
	OpenRaw(string, string) (io.ReadSeekCloser, os.FileInfo, *consolecore.Error)
	DeleteByID(string, string) *consolecore.Error
	DeleteAll() (savedupload.DeleteAllResult, *consolecore.Error)
	SelectAnalysisByID(context.Context, string, string) (evidence.Reference, artifact.Handle, savedupload.Entry, *consolecore.Error)
}

type SavedUploadImport struct {
	Save         bool
	Stream       savedupload.Stream
	Confirmation savedupload.Confirmation
}

func ParseSavedUploadImport(request *http.Request) (SavedUploadImport, *consolecore.Error) {
	badRequest := consolecore.NewError(consolecore.CodeInvalidArgument,
		"Send one raw NDJSON trace and valid preview or Save selectors.", "", consolecore.Details{}, nil)
	query, err := url.ParseQuery(request.URL.RawQuery)
	mode := query.Get("mode")
	input := SavedUploadImport{
		Save:   mode == "save",
		Stream: savedupload.Stream{Raw: request.Body, DeclaredLength: request.ContentLength},
	}
	if err != nil || len(request.Header.Values("Content-Type")) != 1 ||
		request.Header.Get("Content-Type") != applicationclient.ArtifactMediaType {
		return input, badRequest
	}
	for key, values := range query {
		switch key {
		case "mode", "destination", "uploadId", "recordedNamespace", "overwrite":
		default:
			return input, badRequest
		}
		if len(values) != 1 {
			return input, badRequest
		}
	}
	switch mode {
	case "preview":
		if len(query) == 1 {
			return input, nil
		}
	case "save":
		overwrite := query.Get("overwrite")
		if query.Get("destination") != "" && query.Get("uploadId") != "" &&
			query.Has("recordedNamespace") && (!query.Has("overwrite") || overwrite == "true") {
			input.Confirmation = savedupload.Confirmation{
				Destination: query.Get("destination"), Overwrite: overwrite == "true",
				RecordedFacts: savedupload.RecordedFacts{UploadID: query.Get("uploadId"), RecordedNamespace: query.Get("recordedNamespace")},
			}
			return input, nil
		}
	}
	return input, badRequest
}

func (router *Router) dispatchSavedUploads(w http.ResponseWriter, r *http.Request) {
	route := strings.TrimPrefix(r.URL.EscapedPath(), localSavedUploadsPath+"/")
	parts := strings.Split(route, "/")
	switch {
	case route == "namespaces":
		router.withSession(w, r, false, router.savedNamespaces)
	case route == "delete-all":
		router.withSession(w, r, true, router.deleteAllSavedUploads)
	case len(parts) == 2 && (parts[1] == "list" || parts[1] == "import"):
		namespace, _ := url.PathUnescape(parts[0])
		router.withSession(w, r, parts[1] == "import", func(w http.ResponseWriter, r *http.Request, _ string) {
			router.savedUploadCollection(w, r, namespace, parts[1])
		})
	case len(parts) == 3 && (parts[2] == "inspect" || parts[2] == "delete"):
		namespace, _ := url.PathUnescape(parts[0])
		uploadID, _ := url.PathUnescape(parts[1])
		router.withSession(w, r, parts[2] == "delete", func(w http.ResponseWriter, r *http.Request, _ string) {
			router.savedUploadItem(w, r, namespace, uploadID, parts[2])
		})
	case len(parts) == 4 && parts[2] == "analysis":
		namespace, _ := url.PathUnescape(parts[0])
		uploadID, _ := url.PathUnescape(parts[1])
		router.withSession(w, r, false, func(w http.ResponseWriter, r *http.Request, _ string) {
			if uploads := router.savedUploads(w); uploads != nil {
				ServePersistentAnalysis(w, r, parts[3], router.options.TraceAnalysis, evidence.SourceSavedUpload, func(w http.ResponseWriter, r *http.Request, _ string) (evidence.Reference, artifact.Handle, bool) {
					ref, handle, _, domain := uploads.SelectAnalysisByID(r.Context(), namespace, uploadID)
					if domain != nil {
						writeUnscopedDomainError(w, domain)
					}
					return ref, handle, domain == nil
				}, writeUnscopedDomainError)
			}
		})
	default:
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Console operation not found.")
	}
}

func (router *Router) savedUploads(w http.ResponseWriter) SavedUploadService {
	if router.options.SavedUploads == nil {
		reportUnavailable(w)
		writeError(w, http.StatusServiceUnavailable, "LOCAL_STORAGE_UNAVAILABLE", "Saved uploads are unavailable.")
	}
	return router.options.SavedUploads
}

func (router *Router) savedNamespaces(w http.ResponseWriter, r *http.Request, _ string) {
	if uploads := router.savedUploads(w); uploads != nil {
		result, domain := uploads.Namespaces()
		writeSavedUploadResult(w, map[string][]string{"namespaces": result}, domain)
	}
}

func (router *Router) savedUploadCollection(w http.ResponseWriter, r *http.Request, namespace, operation string) {
	uploads := router.savedUploads(w)
	if uploads == nil {
		return
	}
	if operation == "list" {
		result, domain := uploads.List(namespace)
		writeSavedUploadResult(w, map[string][]savedupload.Entry{"uploads": result}, domain)
		return
	}
	input, domain := ParseSavedUploadImport(r)
	switch {
	case domain != nil:
		writeSavedUploadDomain(w, domain)
	case !input.Save:
		result, domain := uploads.PreviewUpload(r.Context(), namespace, input.Stream)
		writeSavedUploadResult(w, result, domain)
	default:
		result, domain := uploads.SaveUpload(r.Context(), namespace, input.Stream, input.Confirmation)
		writeSavedUploadResult(w, result.Result(), domain)
	}
}

func (router *Router) savedUploadItem(w http.ResponseWriter, r *http.Request, namespace, uploadID, operation string) {
	uploads := router.savedUploads(w)
	if uploads == nil {
		return
	}
	if operation == "inspect" {
		result, domain := uploads.Inspect(r.Context(), namespace, uploadID)
		writeSavedUploadResult(w, result.Result(), domain)
		return
	}
	if domain := uploads.DeleteByID(namespace, uploadID); domain != nil {
		writeSavedUploadDomain(w, domain)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (router *Router) deleteAllSavedUploads(w http.ResponseWriter, r *http.Request, _ string) {
	var input struct {
		Confirmed bool `json:"confirmed"`
	}
	if decodeJSON(r, &input) != nil || !input.Confirmed {
		writeError(w, http.StatusBadRequest, "INVALID_REQUEST", "Confirm deletion of all saved uploads.")
		return
	}
	if uploads := router.savedUploads(w); uploads != nil {
		result, domain := uploads.DeleteAll()
		if domain != nil {
			writeJSON(w, http.StatusServiceUnavailable, struct {
				savedupload.DeleteAllResult
				errorEnvelope
			}{result, errorEnvelope{Error: browserError{Code: string(domain.Code), Message: domain.Message}}})
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func (router *Router) savedRawDownload(w http.ResponseWriter, r *http.Request, _ string) {
	route := strings.TrimPrefix(r.URL.EscapedPath(), localSavedUploadsPath+"/")
	parts := strings.Split(route, "/")
	if len(parts) != 3 || parts[2] != "raw" {
		writeError(w, http.StatusNotFound, "NOT_FOUND", "Console operation not found.")
		return
	}
	uploads := router.savedUploads(w)
	if uploads == nil {
		return
	}
	if domain := ValidateOriginalRequest(r); domain != nil {
		writeSavedUploadDomain(w, domain)
		return
	}
	namespace, _ := url.PathUnescape(parts[0])
	uploadID, _ := url.PathUnescape(parts[1])
	file, info, domain := uploads.OpenRaw(namespace, uploadID)
	if domain != nil {
		writeSavedUploadDomain(w, domain)
		return
	}
	StreamOriginal(w, r, file, info.Size())
}

func ValidateOriginalRequest(r *http.Request) *consolecore.Error {
	message := ""
	switch {
	case r.URL.RawQuery != "" || r.URL.ForceQuery:
		message = "Query parameters are not accepted."
	case r.Header.Get("Range") != "" || r.Header.Get("If-Range") != "" || r.Header.Get("If-Match") != "" ||
		r.Header.Get("If-None-Match") != "" || r.Header.Get("If-Modified-Since") != "" || r.Header.Get("If-Unmodified-Since") != "":
		message = "Conditional or range requests are not accepted."
	}
	if message == "" {
		return nil
	}
	return consolecore.NewError(consolecore.CodeInvalidArgument, message, "", consolecore.Details{}, nil)
}

// StreamOriginal owns the selected file handle. It commits one attachment
// response and stops on request cancellation, a read error or a write error.
func StreamOriginal(w http.ResponseWriter, r *http.Request, file io.ReadCloser, size int64) {
	closeFile := sync.OnceFunc(func() { _ = file.Close() })
	defer closeFile()
	stop := context.AfterFunc(r.Context(), closeFile)
	defer stop()
	if r.Context().Err() != nil {
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", applicationclient.ArtifactMediaType)
	w.Header().Set("Content-Disposition", `attachment; filename="trace.ndjson"`)
	w.Header().Set("Content-Length", strconv.FormatInt(size, 10))
	w.WriteHeader(http.StatusOK)
	if r.Method == http.MethodHead {
		return
	}
	reader := io.LimitReader(file, size)
	buffer := make([]byte, rawDownloadBufferSize)
	for r.Context().Err() == nil {
		n, err := reader.Read(buffer)
		if n > 0 && r.Context().Err() == nil {
			written, writeErr := w.Write(buffer[:n])
			if writeErr != nil || written != n {
				return
			}
		}
		if err != nil {
			return
		}
	}
}

func writeSavedUploadResult(w http.ResponseWriter, result any, domain *consolecore.Error) {
	if domain != nil {
		writeSavedUploadDomain(w, domain)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func writeSavedUploadDomain(w http.ResponseWriter, domain *consolecore.Error) {
	switch domain.Code {
	case consolecore.CodeTargetAuthentication, consolecore.CodeTargetAccessBlocked, consolecore.CodeTargetUnavailable,
		consolecore.CodeIncompatibleTarget, consolecore.CodeTargetChanged:
		writeDomainError(w, domain)
	default:
		writeUnscopedDomainError(w, domain)
	}
}
