package applicationclient

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime"
	"net/http"
	"net/http/httptrace"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

type InvokeCaller struct {
	Issuer  string   `json:"issuer"`
	Subject string   `json:"subject"`
	Roles   []string `json:"roles"`
}

type InvokeRequest struct {
	CreationID         string          `json:"creationId"`
	ExpectedInstanceID string          `json:"-"`
	Namespace          string          `json:"namespace"`
	Skill              string          `json:"skill"`
	Caller             InvokeCaller    `json:"caller"`
	Input              json.RawMessage `json:"input"`
	ExecutionView      string          `json:"executionView,omitempty"`
	Files              []InvokeFile    `json:"-"`
}

type InvokeDisposition uint8

const (
	InvokeUnsent InvokeDisposition = iota
	InvokeUnknown
	InvokeCompleted
	InvokeRejected
)

type InvokeResult struct {
	Disposition   InvokeDisposition
	Status        int
	Result        *string
	SessionID     *string
	Message       *string
	Issues        []json.RawMessage
	ExecutionView json.RawMessage
	Debug         json.RawMessage
	Diagnosis     json.RawMessage
}

// Invoke sends one request on a fresh authenticated HTTP/1.1 connection.
func (client *Client) Invoke(ctx context.Context, invocation InvokeRequest, budget time.Duration) InvokeResult {
	unsent := InvokeResult{Disposition: InvokeUnsent}
	unknown := InvokeResult{Disposition: InvokeUnknown}
	if !client.cloud {
		return unsent
	}
	contentType, payload, err := encodeInvokeRequest(invocation)
	if err != nil {
		return unsent
	}
	ctx, cancel := engineExchangeContext(ctx, budget)
	defer cancel()
	var handedOff atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { handedOff.Store(true) }}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost,
		client.address.String()+"/internal/v1/invoke", bytes.NewReader(payload))
	if err != nil {
		return unsent
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json")
	request.Header.Set(ExpectedInstanceIDHeader, invocation.ExpectedInstanceID)
	transport := singleUseEngineTransport(client.transport)
	defer transport.CloseIdleConnections()
	httpClient := &http.Client{Transport: transport, CheckRedirect: client.http.CheckRedirect}
	response, err := httpClient.Do(request)
	if err != nil {
		if handedOff.Load() {
			return unknown
		}
		return unsent
	}
	defer response.Body.Close()
	wire, complete := readInvokeEnvelope(response)
	result := InvokeResult{
		Status: response.StatusCode, Result: wire.Result, SessionID: wire.SessionID, Message: wire.Message, Issues: wire.Issues,
		ExecutionView: wire.ExecutionView, Debug: wire.Debug, Diagnosis: wire.Diagnosis,
	}
	switch status := response.StatusCode; {
	case status == http.StatusServiceUnavailable:
		result.Disposition = InvokeRejected
		result.Result = nil
		return result
	case !complete:
		return unknown
	case status == http.StatusOK && wire.Result != nil &&
		wire.SessionID != nil && strings.TrimSpace(*wire.SessionID) != "":
		result.Disposition = InvokeCompleted
		result.Message = nil
		return result
	case status >= 400 && status <= 599 && wire.Message != nil:
		result.Disposition = InvokeCompleted
		result.Result = nil
		return result
	default:
		return unknown
	}
}

func encodeInvokeRequest(invocation InvokeRequest) (string, []byte, error) {
	if len(invocation.Files) == 0 {
		payload, err := json.Marshal(invocation)
		return "application/json", payload, err
	}
	return EncodeInvokeMultipart(invocation.Files, func(mappings []InvokeFileMapping) ([]byte, error) {
		return json.Marshal(struct {
			InvokeRequest
			Files []InvokeFileMapping `json:"files"`
		}{invocation, mappings})
	})
}

type invokeEnvelope struct {
	Result        *string           `json:"result"`
	SessionID     *string           `json:"sessionId"`
	Message       *string           `json:"message"`
	Issues        []json.RawMessage `json:"issues"`
	ExecutionView json.RawMessage   `json:"executionView"`
	Debug         json.RawMessage   `json:"debug"`
	Diagnosis     json.RawMessage   `json:"diagnosis"`
}

func readInvokeEnvelope(response *http.Response) (invokeEnvelope, bool) {
	mediaType, parameters, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	charset := parameters["charset"]
	encoding := response.Header.Get("Content-Encoding")
	if err != nil || mediaType != "application/json" ||
		(charset != "" && !strings.EqualFold(charset, "utf-8")) || (encoding != "" && !strings.EqualFold(encoding, "identity")) {
		return invokeEnvelope{}, false
	}
	data, err := io.ReadAll(response.Body)
	if err != nil || !utf8.Valid(data) {
		return invokeEnvelope{}, false
	}
	var wire *invokeEnvelope
	if err := json.Unmarshal(data, &wire); err != nil || wire == nil {
		return invokeEnvelope{}, false
	}
	return *wire, true
}
