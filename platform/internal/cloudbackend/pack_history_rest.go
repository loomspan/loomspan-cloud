package cloudbackend

import (
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
)

const packHistoryPath = createApplicationPath + "/{applicationId}/packs"
const packDownloadPath = packHistoryPath + "/download"

func (backend *Backend) listRetainedPacks(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	history, err := state.ListRetainedPacks(request.Context(), caller, request.PathValue("applicationId"), func() (bool, error) {
		query, err := url.ParseQuery(request.URL.RawQuery)
		values := query["includeValidation"]
		if err != nil || (len(query) != 0 && (len(query) != 1 || len(values) != 1 ||
			(values[0] != "true" && values[0] != "false"))) {
			return false, invalidApplicationInput("Supply at most one includeValidation query parameter with value true or false.")
		}
		return query.Get("includeValidation") == "true", nil
	})
	if err != nil {
		writePackReadError(writer, request, state, err)
		return
	}
	writeJSON(writer, http.StatusOK, history)
}

func (backend *Backend) downloadRetainedPack(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	pack, err := state.DownloadRetainedPack(request.Context(), caller, request.PathValue("applicationId"), func() (packSelector, error) {
		return downloadPackSelector(request.URL.RawQuery)
	})
	if err != nil {
		writePackReadError(writer, request, state, err)
		return
	}
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Content-Type", "application/zip")
	writer.Header().Set("X-Content-SHA256", hex.EncodeToString(pack.digest[:]))
	writer.Write(pack.data)
}

func downloadPackSelector(rawQuery string) (packSelector, error) {
	query, err := url.ParseQuery(rawQuery)
	if err == nil && len(query) == 1 {
		if values := query["stagedRevisionId"]; len(values) == 1 && values[0] != "" {
			return packSelector{kind: stagedPackSelector, id: values[0]}, nil
		}
		if values := query["publicationVersion"]; len(values) == 1 && values[0] != "" {
			return packSelector{kind: publishedPackSelector, id: values[0]}, nil
		}
	}
	return packSelector{}, errInvalidPackSelector
}

func writePackReadError(writer http.ResponseWriter, request *http.Request, state *RuntimeState, err error) {
	switch {
	case errors.Is(err, sql.ErrNoRows):
		writeMessage(writer, http.StatusNotFound, "Retained pack not found.")
	case writeOperationError(writer, state.logger, err):
	case request.Context().Err() != nil:
		return
	default:
		reason := errRetainedPackStorage.Error()
		if !errors.Is(err, errRetainedPackStorage) {
			reason = databaseReason(err)
		}
		state.logger.Warn("Cloud retained pack read unavailable", "reason", reason)
		writeMessage(writer, http.StatusServiceUnavailable, "Could not read retained packs. Retry the request.")
	}
}
