package cloudbackend

import (
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
)

const promotionApplicationPath = createApplicationPath + "/{applicationId}/promotions"

func (backend *Backend) promotePublication(writer http.ResponseWriter, request *http.Request) {
	state, caller, ok := backend.authenticateREST(writer, request)
	if !ok {
		return
	}
	result, err := state.Promote(request.Context(), caller, request.PathValue("applicationId"), func() (promotionSelection, error) {
		contentType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
		if err != nil || contentType != "application/json" {
			return promotionSelection{}, invalidApplicationInput("Send the publication selection as application/json.")
		}
		var body promotionSelection
		decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, publicationBodyLimit))
		if err := decoder.Decode(&body); err != nil || decoder.Decode(new(json.RawMessage)) != io.EOF {
			return promotionSelection{}, invalidApplicationInput("Send one JSON object with a sourceApplicationId and publicationVersion.")
		}
		return body, nil
	})
	var sourceErr promotionSourceError
	if errors.As(err, &sourceErr) {
		writePackReadError(writer, request, state, sourceErr.error)
		return
	}
	writeStageResponse(writer, request, state, result, err)
}
