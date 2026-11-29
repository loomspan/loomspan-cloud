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

const InvocationDeadline = 75 * time.Second

type InvokeCaller struct {
	Issuer  string   `json:"issuer"`
	Subject string   `json:"subject"`
	Roles   []string `json:"roles"`
}

type InvokeRequest struct {
	Namespace string          `json:"namespace"`
	Skill     string          `json:"skill"`
	Caller    InvokeCaller    `json:"caller"`
	Input     json.RawMessage `json:"input"`
}

type InvokeDisposition uint8

const (
	InvokeUnsent InvokeDisposition = iota
	InvokeUnknown
	InvokeCompleted
	InvokeRejected
)

type InvokeResult struct {
	Disposition InvokeDisposition
	Status      int
	Result      *string
	SessionID   *string
	Message     *string
	Issues      []json.RawMessage
}

// Invoke sends one request on a fresh authenticated HTTP/1.1 connection.
func (client *Client) Invoke(ctx context.Context, invocation InvokeRequest) InvokeResult {
	unsent := InvokeResult{Disposition: InvokeUnsent}
	unknown := InvokeResult{Disposition: InvokeUnknown}
	if !client.cloud {
		return unsent
	}
	payload, err := json.Marshal(invocation)
	if err != nil {
		return unsent
	}
	ctx, cancel := engineExchangeContext(ctx, InvocationDeadline)
	defer cancel()
	var handedOff atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { handedOff.Store(true) }}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodPost,
		client.address.String()+"/internal/v1/invoke", bytes.NewReader(payload))
	if err != nil {
		return unsent
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json")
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
	switch status := response.StatusCode; {
	case status == http.StatusServiceUnavailable:
		return InvokeResult{Disposition: InvokeRejected, Status: status, Message: wire.Message}
	case !complete:
		return unknown
	case status == http.StatusOK && wire.Result != nil &&
		wire.SessionID != nil && strings.TrimSpace(*wire.SessionID) != "":
		return InvokeResult{Disposition: InvokeCompleted, Status: status, Result: wire.Result, SessionID: wire.SessionID}
	case status >= 400 && status <= 599 && wire.Message != nil:
		return InvokeResult{Disposition: InvokeCompleted, Status: status, Message: wire.Message, SessionID: wire.SessionID, Issues: wire.Issues}
	default:
		return unknown
	}
}

type invokeEnvelope struct {
	Result    *string           `json:"result"`
	SessionID *string           `json:"sessionId"`
	Message   *string           `json:"message"`
	Issues    []json.RawMessage `json:"issues"`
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
