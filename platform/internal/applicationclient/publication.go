package applicationclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/textproto"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

// PublicationDeadline applies independently to each outbound Validate and Publish exchange.
const PublicationDeadline = 30 * time.Second

const ExpectedInstanceIDHeader = "X-Loomspan-Expected-Instance-Id"
const InstanceMismatchHeader = "X-Loomspan-Instance-Mismatch"

const maxValidationReportBytes = 16 << 20

type engineExchangeContextKey struct{}

func engineExchangeTransport(consoleTransport *http.Transport) *http.Transport {
	transport := consoleTransport.Clone()
	transport.ResponseHeaderTimeout = 0
	dialer := &tls.Dialer{
		NetDialer: &net.Dialer{KeepAlive: 30 * time.Second},
		Config:    transport.TLSClientConfig,
	}
	transport.DialTLSContext = func(ctx context.Context, network, address string) (net.Conn, error) {
		// net/http keeps pending dials alive after a request ends. It retains
		// context values, which let this dial use the request's fixed deadline.
		requestCtx, ok := ctx.Value(engineExchangeContextKey{}).(context.Context)
		if !ok {
			return nil, errors.New("engine exchange deadline is missing")
		}
		connCtx, cancel := context.WithCancel(requestCtx)
		defer cancel()
		stop := context.AfterFunc(ctx, cancel)
		defer stop()
		return dialer.DialContext(connCtx, network, address)
	}
	return transport
}

func singleUseEngineTransport(consoleTransport *http.Transport) *http.Transport {
	transport := engineExchangeTransport(consoleTransport)
	transport.DisableKeepAlives = true
	transport.ForceAttemptHTTP2 = false
	transport.Protocols = new(http.Protocols)
	transport.Protocols.SetHTTP1(true)
	transport.TLSClientConfig.NextProtos = []string{"http/1.1"}
	return transport
}

type RuntimeSettings struct {
	Session        SessionSettings `json:"session"`
	ExecutionTrace TraceSettings   `json:"execution-trace"`
}

type SessionSettings struct {
	MissionTimeout string             `json:"mission-timeout"`
	MaxDepth       int                `json:"max-depth"`
	Attachments    AttachmentSettings `json:"attachments"`
	Quotas         RuntimeQuotas      `json:"quotas"`
}

type AttachmentSettings struct {
	MaxSize string `json:"max-size"`
}

type TraceSettings struct {
	Persistence string `json:"persistence"`
}

type RuntimeQuotas struct {
	MaxSkillInvocations int `json:"max-skill-invocations"`
	MaxToolInvocations  int `json:"max-tool-invocations"`
	MaxLinterRetries    int `json:"max-linter-retries"`
	MaxModelCalls       int `json:"max-model-calls"`
	MaxProviderAttempts int `json:"max-provider-attempts"`
	MaxUsageUnits       int `json:"max-usage-units"`
}

type ValidationReport struct {
	Valid  bool              `json:"valid"`
	Issues []ValidationIssue `json:"issues"`
	Skills []CheckedSkill    `json:"skills"`
}

type ValidationIssue struct {
	Severity   string  `json:"severity"`
	SourceName string  `json:"sourceName"`
	Message    string  `json:"message"`
	SkillName  *string `json:"skillName,omitempty"`
	FieldPath  *string `json:"fieldPath,omitempty"`
}

type CheckedSkill struct {
	Namespace string `json:"namespace"`
	LocalName string `json:"localName"`
	Kind      string `json:"kind"`
}

type validateMetadata struct {
	Namespace       string          `json:"namespace"`
	RuntimeSettings RuntimeSettings `json:"runtimeSettings"`
}

func (client *Client) Validate(ctx context.Context, namespace string, data []byte, settings RuntimeSettings) (ValidationReport, error) {
	if client.publicationHTTP == nil {
		return ValidationReport{}, errors.New("publication requires a Cloud engine client")
	}
	payload, contentType, err := publicationBody(data, validateMetadata{namespace, settings})
	if err != nil {
		return ValidationReport{}, err
	}
	requestCtx, cancel := engineExchangeContext(ctx, PublicationDeadline)
	defer cancel()
	request, err := http.NewRequestWithContext(requestCtx, http.MethodPost,
		client.address.String()+"/internal/v1/validate", payload)
	if err != nil {
		return ValidationReport{}, err
	}
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "application/json")
	response, err := client.publicationHTTP.Do(request)
	if err != nil {
		return ValidationReport{}, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return ValidationReport{}, fmt.Errorf("Validate returned HTTP %d", response.StatusCode)
	}
	return decodeValidationReport(response.Body)
}

func engineExchangeContext(ctx context.Context, deadline time.Duration) (context.Context, context.CancelFunc) {
	requestCtx, cancel := context.WithTimeout(ctx, deadline)
	return context.WithValue(requestCtx, engineExchangeContextKey{}, requestCtx), cancel
}

type PublishDisposition uint8

const (
	PublishUnsent PublishDisposition = iota
	PublishAcknowledged
	PublishRejected
	PublishAmbiguous
	PublishWrongInstance
)

type PublishResult struct {
	Disposition PublishDisposition
	Status      int
	Message     string
	ObservedAt  time.Time
}

type PublicationRequest struct {
	Namespace          string            `json:"namespace"`
	PublicationVersion string            `json:"publicationVersion"`
	RuntimeSettings    RuntimeSettings   `json:"runtimeSettings"`
	VariableValues     map[string]string `json:"variableValues"`
	CreationID         string            `json:"creationId"`
	Deletion           bool              `json:"deletion,omitempty"`
	ExpectedInstanceID string            `json:"-"`
}

// Publish sends exactly one request on a fresh authenticated connection.
func (client *Client) Publish(ctx context.Context, publication PublicationRequest, data []byte) PublishResult {
	if client.publicationHTTP == nil {
		return PublishResult{Disposition: PublishUnsent}
	}
	if publication.VariableValues == nil {
		publication.VariableValues = map[string]string{}
	}
	payload, contentType, err := publicationBody(data, publication)
	if err != nil {
		return PublishResult{Disposition: PublishUnsent}
	}
	transport := singleUseEngineTransport(client.transport)
	defer transport.CloseIdleConnections()

	requestCtx, cancel := engineExchangeContext(ctx, PublicationDeadline)
	defer cancel()
	var handedOff atomic.Bool
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) { handedOff.Store(true) }}
	request, err := http.NewRequestWithContext(httptrace.WithClientTrace(requestCtx, trace), http.MethodPost,
		client.address.String()+"/internal/v1/publish", payload)
	if err != nil {
		return PublishResult{Disposition: PublishUnsent}
	}
	request.GetBody = nil
	request.Header.Set("Content-Type", contentType)
	request.Header.Set("Accept", "text/plain")
	request.Header.Set(ExpectedInstanceIDHeader, publication.ExpectedInstanceID)
	httpClient := &http.Client{Transport: transport, CheckRedirect: client.publicationHTTP.CheckRedirect}
	ambiguous := func() PublishResult {
		observedAt := time.Now()
		if errors.Is(requestCtx.Err(), context.DeadlineExceeded) {
			observedAt, _ = requestCtx.Deadline()
		}
		return PublishResult{Disposition: PublishAmbiguous, ObservedAt: observedAt}
	}
	response, err := httpClient.Do(request)
	if err != nil {
		if !handedOff.Load() {
			return PublishResult{Disposition: PublishUnsent}
		}
		return ambiguous()
	}
	defer response.Body.Close()
	if response.StatusCode == http.StatusConflict && response.Header.Get(InstanceMismatchHeader) == "true" {
		return PublishResult{Disposition: PublishWrongInstance, Status: response.StatusCode, Message: "The execution engine instance changed before dispatch."}
	}
	if response.StatusCode == http.StatusNoContent {
		return PublishResult{Disposition: PublishAcknowledged, ObservedAt: time.Now()}
	}
	mediaType, parameters, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	charset := parameters["charset"]
	encoding := response.Header.Get("Content-Encoding")
	if response.StatusCode < 400 || response.StatusCode > 599 || err != nil || mediaType != "text/plain" ||
		(charset != "" && !strings.EqualFold(charset, "utf-8")) || (encoding != "" && !strings.EqualFold(encoding, "identity")) {
		return ambiguous()
	}
	data, err = io.ReadAll(response.Body)
	if err != nil || !utf8.Valid(data) {
		return ambiguous()
	}
	return PublishResult{Disposition: PublishRejected, Status: response.StatusCode, Message: string(data)}
}

func publicationBody(data []byte, metadata any) (*bytes.Buffer, string, error) {
	buffer := &bytes.Buffer{}
	writer := multipart.NewWriter(buffer)
	pack, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {"form-data; name=\"pack\"; filename=\"pack.zip\""},
		"Content-Type":        {"application/zip"},
	})
	if err != nil {
		return nil, "", err
	}
	if _, err := pack.Write(data); err != nil {
		return nil, "", err
	}
	fields, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {"form-data; name=\"metadata\""},
		"Content-Type":        {"application/json"},
	})
	if err != nil {
		return nil, "", err
	}
	if err := json.NewEncoder(fields).Encode(metadata); err != nil {
		return nil, "", err
	}
	if err := writer.Close(); err != nil {
		return nil, "", err
	}
	return buffer, writer.FormDataContentType(), nil
}

func decodeValidationReport(body io.Reader) (ValidationReport, error) {
	var wire struct {
		Valid  *bool `json:"valid"`
		Issues []struct {
			Severity   string  `json:"severity"`
			SourceName *string `json:"sourceName"`
			Message    *string `json:"message"`
			SkillName  *string `json:"skillName"`
			FieldPath  *string `json:"fieldPath"`
		} `json:"issues"`
		Skills []CheckedSkill `json:"skills"`
	}
	// The extra byte distinguishes real EOF at the limit from a clipped
	// report, including when the valid JSON object is followed by whitespace.
	limited := &io.LimitedReader{R: body, N: maxValidationReportBytes + 1}
	decoder := json.NewDecoder(limited)
	err := decoder.Decode(&wire)
	if limited.N == 0 {
		return ValidationReport{}, errors.New("Validate report exceeds 16 MiB")
	}
	if err != nil {
		return ValidationReport{}, err
	}
	err = decoder.Decode(new(json.RawMessage))
	if limited.N == 0 {
		return ValidationReport{}, errors.New("Validate report exceeds 16 MiB")
	}
	if err != io.EOF {
		return ValidationReport{}, errors.New("Validate did not return a single complete report")
	}
	if wire.Valid == nil || wire.Issues == nil || wire.Skills == nil {
		return ValidationReport{}, errors.New("incomplete Validate report")
	}
	issues := make([]ValidationIssue, len(wire.Issues))
	for i, issue := range wire.Issues {
		if (issue.Severity != "ERROR" && issue.Severity != "WARNING") || issue.SourceName == nil || issue.Message == nil {
			return ValidationReport{}, errors.New("incomplete Validate issue")
		}
		issues[i] = ValidationIssue{issue.Severity, *issue.SourceName, *issue.Message, issue.SkillName, issue.FieldPath}
	}
	for _, skill := range wire.Skills {
		if skill.Namespace == "" || skill.LocalName == "" || skill.Kind == "" {
			return ValidationReport{}, errors.New("incomplete Validate skill")
		}
	}
	return ValidationReport{*wire.Valid, issues, wire.Skills}, nil
}
