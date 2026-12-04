package applicationclient

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/loomspan/loomspan-cloud/platform/internal/diagnostics"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	APIKeyHeader     = "X-loomspan-Api-Key"
	InstanceIDHeader = "X-loomspan-Instance-Id"
	maxResponseBytes = 64 * 1024
	problemMaxBytes  = 4 * 1024
)

type Credential interface {
	Apply(*http.Request) error
}

type NetworkPolicy struct {
	ConnectTimeout        time.Duration
	ResponseHeaderTimeout time.Duration
	RequestTimeout        time.Duration
	CABundlePEM           []byte
	CloudTLS              *CloudTLS
}

// CloudTLS is the credential and identity from one installation projection.
type CloudTLS struct {
	ServerName  string
	Certificate tls.Certificate
}

type Client struct {
	address         Address
	expectedVersion string
	requestTimeout  time.Duration
	http            *http.Client
	transport       *http.Transport
	publicationHTTP *http.Client
	cloud           bool
}

type Instance struct {
	InstanceID                  string
	ConsoleCompatibilityVersion string
	ObservedAt                  time.Time
	LiveMonitoringAvailable     bool
	Namespaces                  NamespacePublications
}

func New(address Address, policy NetworkPolicy, expectedVersion string) (*Client, error) {
	if address.String() == "" || expectedVersion == "" {
		return nil, fmt.Errorf("application client configuration is incomplete")
	}
	if policy.ConnectTimeout <= 0 || policy.ResponseHeaderTimeout <= 0 || policy.RequestTimeout <= 0 {
		return nil, fmt.Errorf("application client timeouts must be positive")
	}
	var roots *x509.CertPool
	tlsConfig := &tls.Config{MinVersion: tls.VersionTLS12}
	if cloud := policy.CloudTLS; cloud != nil {
		target, _ := url.Parse(address.String())
		if address.Unencrypted() || net.ParseIP(target.Hostname()) == nil || cloud.ServerName == "" ||
			net.ParseIP(cloud.ServerName) != nil || len(policy.CABundlePEM) == 0 ||
			len(cloud.Certificate.Certificate) == 0 || cloud.Certificate.PrivateKey == nil {
			return nil, fmt.Errorf("Cloud application TLS requires an HTTPS Pod IP, a DNS identity, an installation CA and a client certificate")
		}
		tlsConfig.ServerName = cloud.ServerName
		tlsConfig.Certificates = []tls.Certificate{cloud.Certificate}
	} else {
		roots, _ = x509.SystemCertPool()
	}
	if roots == nil {
		roots = x509.NewCertPool()
	}
	if len(policy.CABundlePEM) > 0 && !roots.AppendCertsFromPEM(policy.CABundlePEM) {
		return nil, fmt.Errorf("application CA bundle contains no certificates")
	}
	tlsConfig.RootCAs = roots
	transport := &http.Transport{
		Proxy:                  nil,
		DialContext:            (&net.Dialer{Timeout: policy.ConnectTimeout, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:      true,
		MaxIdleConns:           16,
		MaxIdleConnsPerHost:    4,
		IdleConnTimeout:        90 * time.Second,
		TLSHandshakeTimeout:    policy.ConnectTimeout,
		ResponseHeaderTimeout:  policy.ResponseHeaderTimeout,
		ExpectContinueTimeout:  time.Second,
		DisableCompression:     true,
		MaxResponseHeaderBytes: 64 * 1024,
		TLSClientConfig:        tlsConfig,
	}
	httpClient := &http.Client{
		Transport:     transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse },
	}
	var publicationHTTP *http.Client
	if policy.CloudTLS != nil {
		publicationHTTP = &http.Client{Transport: engineExchangeTransport(transport), CheckRedirect: httpClient.CheckRedirect}
	}
	return &Client{
		address: address, expectedVersion: expectedVersion,
		requestTimeout: policy.RequestTimeout, http: httpClient, transport: transport,
		cloud: policy.CloudTLS != nil, publicationHTTP: publicationHTTP,
	}, nil
}

func (client *Client) Address() Address { return client.address }

func (client *Client) Close() {
	client.transport.CloseIdleConnections()
	if client.publicationHTTP != nil {
		client.publicationHTTP.CloseIdleConnections()
	}
}

func (client *Client) Get(parent context.Context, endpoint string, maxBytes int64, credential Credential) (bodyResult []byte, instanceResult string, result error) {
	defer func() {
		if result != nil {
			result = annotateFailure(result, diagnostics.Facts{Endpoint: client.address.endpointFamily(endpoint), Expected: parent.Err() != nil})
		}
	}()
	if credential == nil {
		return nil, "", newFailure(FailureAuthentication, "", nil)
	}
	requestContext, cancel := context.WithTimeout(parent, client.requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, "", protocolFailure()
	}
	if client.cloud && (request.URL.Scheme != client.address.Scheme() ||
		request.URL.Host != client.address.Authority() || request.URL.User != nil) {
		return nil, "", protocolFailure()
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("Cache-Control", "no-store")
	if err := credential.Apply(request); err != nil {
		return nil, "", newFailure(FailureAuthentication, "", nil)
	}
	if len(request.Header.Values(APIKeyHeader)) != 1 {
		return nil, "", newFailure(FailureAuthentication, "", nil)
	}
	response, err := client.http.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return nil, "", context.Canceled
		}
		return nil, "", classifyTransport(err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return nil, "", newFailure(FailureUnavailable, CategoryRedirect, nil)
	}
	if encoding := response.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return nil, "", protocolReason("content_encoding")
	}
	if response.StatusCode != http.StatusOK {
		body, err := readBounded(response.Body, problemMaxBytes)
		if err != nil {
			return nil, "", protocolCause(err)
		}
		failure := annotateFailure(mapProblem(response.StatusCode, response.Header.Get("Content-Type"), body), diagnostics.Facts{Status: response.StatusCode})
		instanceID, identityErr := optionalResponseInstanceID(response.Header.Values(InstanceIDHeader))
		if identityErr != nil {
			return nil, "", protocolReason("instance_header")
		}
		return nil, instanceID, failure
	}
	instanceID, err := responseInstanceID(response.Header.Values(InstanceIDHeader))
	if err != nil {
		return nil, "", protocolReason("instance_header")
	}
	body, err := readBounded(response.Body, maxBytes)
	if err != nil {
		return nil, "", newFailure(FailureLimitExceeded, "", err)
	}
	return body, instanceID, nil
}

func (client *Client) Probe(parent context.Context, credential Credential) (Instance, error) {
	return client.probe(parent, credential, "", nil)
}

const DeletionProbeHeader = "X-Loomspan-Deletion-Probe"
const DeletionReadyHeader = "X-Loomspan-Deletion-Ready"
const DeletionActivityTailHeader = "X-Loomspan-Deletion-Activity-Tail"

type DeletionWitness struct {
	IngressIdle  bool
	ActivityTail *uint64
}

func (client *Client) ProbeDeletion(parent context.Context, credential Credential, namespace, creationID, version string) (Instance, DeletionWitness, error) {
	var witness DeletionWitness
	instance, err := client.probe(parent, credential, namespace+" "+creationID+" "+version, &witness)
	return instance, witness, err
}

func (client *Client) probe(parent context.Context, credential Credential, selector string, witness *DeletionWitness) (instanceResult Instance, result error) {
	defer func() {
		if result != nil {
			result = annotateFailure(result, diagnostics.Facts{Endpoint: "instance", Expected: parent.Err() != nil})
		}
	}()
	if credential == nil {
		return Instance{}, newFailure(FailureAuthentication, "", nil)
	}
	requestContext, cancel := context.WithTimeout(parent, client.requestTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(requestContext, http.MethodGet, client.address.InstanceEndpoint(), nil)
	if err != nil {
		return Instance{}, protocolFailure()
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Accept-Encoding", "identity")
	request.Header.Set("Cache-Control", "no-store")
	if witness != nil {
		request.Header.Set(DeletionProbeHeader, selector)
	}
	if err := credential.Apply(request); err != nil {
		return Instance{}, newFailure(FailureAuthentication, "", nil)
	}
	if len(request.Header.Values(APIKeyHeader)) != 1 {
		return Instance{}, newFailure(FailureAuthentication, "", nil)
	}
	response, err := client.http.Do(request)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return Instance{}, context.Canceled
		}
		return Instance{}, classifyTransport(err)
	}
	defer response.Body.Close()
	if response.StatusCode >= 300 && response.StatusCode < 400 {
		return Instance{}, newFailure(FailureUnavailable, CategoryRedirect, nil)
	}
	if encoding := response.Header.Get("Content-Encoding"); encoding != "" && !strings.EqualFold(encoding, "identity") {
		return Instance{}, protocolReason("content_encoding")
	}
	body, err := readBounded(response.Body, maxResponseBytes)
	if err != nil {
		return Instance{}, protocolCause(err)
	}
	if response.StatusCode != http.StatusOK {
		return Instance{}, annotateFailure(mapProblem(response.StatusCode, response.Header.Get("Content-Type"), body), diagnostics.Facts{Status: response.StatusCode})
	}
	instance, err := client.decodeInstance(response.Header.Values(InstanceIDHeader), body)
	if err == nil && witness != nil {
		values := response.Header.Values(DeletionReadyHeader)
		witness.IngressIdle = len(values) == 1 && values[0] == selector
		tails := response.Header.Values(DeletionActivityTailHeader)
		if witness.IngressIdle && len(tails) == 1 {
			if tail, err := strconv.ParseUint(tails[0], 10, 64); err == nil && strconv.FormatUint(tail, 10) == tails[0] {
				witness.ActivityTail = &tail
			}
		}
	}
	return instance, err
}

func (client *Client) decodeInstance(headers []string, body []byte) (Instance, error) {
	var compatibility struct {
		ConsoleCompatibilityVersion json.RawMessage `json:"consoleCompatibilityVersion"`
	}
	if err := decodeOne(body, &compatibility); err != nil {
		return Instance{}, protocolFailure()
	}
	var observedVersion string
	if err := json.Unmarshal(compatibility.ConsoleCompatibilityVersion, &observedVersion); err != nil {
		return Instance{}, protocolFailure()
	}
	if observedVersion != client.expectedVersion {
		return Instance{}, &Failure{
			Kind: FailureIncompatible, Expected: client.expectedVersion, Observed: observedVersion,
		}
	}
	var wire struct {
		InstanceID                  string                `json:"instanceId"`
		ConsoleCompatibilityVersion string                `json:"consoleCompatibilityVersion"`
		ObservedAt                  time.Time             `json:"observedAt"`
		LiveMonitoringAvailable     *bool                 `json:"liveMonitoringAvailable"`
		Namespaces                  NamespacePublications `json:"namespaces"`
	}
	if err := decodeOne(body, &wire); err != nil || len(headers) != 1 ||
		wire.InstanceID == "" || headers[0] != wire.InstanceID ||
		wire.ObservedAt.IsZero() || wire.LiveMonitoringAvailable == nil || wire.Namespaces == nil {
		return Instance{}, protocolFailure()
	}
	if _, err := parseUUID(wire.InstanceID); err != nil {
		return Instance{}, protocolFailure()
	}
	for _, row := range wire.Namespaces {
		if row.PublicationVersion != nil && strings.TrimSpace(*row.PublicationVersion) == "" {
			return Instance{}, protocolFailure()
		}
	}
	return Instance{
		InstanceID: wire.InstanceID, ConsoleCompatibilityVersion: wire.ConsoleCompatibilityVersion,
		ObservedAt: wire.ObservedAt, LiveMonitoringAvailable: *wire.LiveMonitoringAvailable,
		Namespaces: wire.Namespaces,
	}, nil
}

func ValidateCredential(value []byte) error {
	if len(value) < 32 || len(value) > 512 {
		return fmt.Errorf("application key must contain 32 to 512 printable ASCII characters")
	}
	for _, current := range value {
		if current < 0x21 || current > 0x7e {
			return fmt.Errorf("application key must contain 32 to 512 printable ASCII characters")
		}
	}
	return nil
}

func readBounded(reader io.Reader, maxBytes int64) ([]byte, error) {
	content, err := io.ReadAll(io.LimitReader(reader, maxBytes+1))
	if err != nil {
		return nil, diagnostics.Annotate(err, diagnostics.Facts{Cause: "body_read", LimitName: "maxBytes", LimitValue: maxBytes})
	}
	if int64(len(content)) > maxBytes {
		return nil, diagnostics.Annotate(fmt.Errorf("upstream body exceeds limit"), diagnostics.Facts{Cause: "body_limit", LimitName: "maxBytes", LimitValue: maxBytes})
	}
	return content, nil
}

func responseInstanceID(values []string) (string, error) {
	if len(values) != 1 || strings.Contains(values[0], ",") {
		return "", fmt.Errorf("response must contain exactly one instance ID")
	}
	if _, err := parseUUID(values[0]); err != nil {
		return "", err
	}
	return values[0], nil
}

func optionalResponseInstanceID(values []string) (string, error) {
	if len(values) == 0 {
		return "", nil
	}
	return responseInstanceID(values)
}

func decodeOne(content []byte, value any) error {
	decoder := json.NewDecoder(strings.NewReader(string(content)))
	if err := decoder.Decode(value); err != nil {
		return err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return fmt.Errorf("trailing JSON")
	}
	return nil
}

func classifyTransport(err error) *Failure {
	failure := newFailure(FailureUnavailable, CategoryConnection, err)
	failure.Retryable = true
	var dns *net.DNSError
	if errors.As(err, &dns) {
		failure.Category = CategoryDNS
		return failure
	}
	if errors.Is(err, context.DeadlineExceeded) {
		failure.Category = CategoryTimeout
		return failure
	}
	var hostError x509.HostnameError
	if errors.As(err, &hostError) {
		failure.Category = CategoryTLSHostname
		failure.Retryable = false
		return failure
	}
	var certificateError x509.CertificateInvalidError
	if errors.As(err, &certificateError) {
		switch certificateError.Reason {
		case x509.Expired:
			if certificateError.Cert == nil || certificateError.Cert.NotAfter.Before(time.Now()) {
				failure.Category = CategoryTLSExpired
			} else {
				failure.Category = CategoryTLSNotYetValid
			}
		default:
			failure.Category = CategoryTLSHandshake
		}
		failure.Retryable = false
		return failure
	}
	var unknownAuthority x509.UnknownAuthorityError
	if errors.As(err, &unknownAuthority) {
		failure.Category = CategoryTLSUntrustedIssuer
		failure.Retryable = false
		return failure
	}
	var operation *net.OpError
	if errors.As(err, &operation) && operation.Timeout() {
		failure.Category = CategoryTimeout
	}
	return failure
}

func parseUUID(value string) (string, error) {
	if len(value) != 36 {
		return "", fmt.Errorf("invalid UUID")
	}
	for index, current := range value {
		if index == 8 || index == 13 || index == 18 || index == 23 {
			if current != '-' {
				return "", fmt.Errorf("invalid UUID")
			}
			continue
		}
		if !((current >= '0' && current <= '9') || (current >= 'a' && current <= 'f') || (current >= 'A' && current <= 'F')) {
			return "", fmt.Errorf("invalid UUID")
		}
	}
	return value, nil
}
