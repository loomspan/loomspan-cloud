package applicationclient

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestEnginePublishWire(t *testing.T) {
	const dns = "execution-engine.loomspan-engine.svc"
	const managementURI = "spiffe://loomspan-cloud/management/backend"
	const diagnostic = "  Échec\x00\r\n original\t\n"
	pack := []byte("PK\x03\x04 original ZIP\x00binary\xff")
	settings := RuntimeSettings{
		Session:        SessionSettings{"60s", 32, AttachmentSettings{"20971520B"}, RuntimeQuotas{64, 128, 32, 64, 192, 200000}},
		ExecutionTrace: TraceSettings{"ALWAYS"},
	}
	ca := newCloudTestAuthority(t, 220)
	certificate := ca.issue(t, 221, x509.ExtKeyUsageServerAuth, dns, "")
	management := ca.issue(t, 222, x509.ExtKeyUsageClientAuth, "", managementURI)
	pool := x509.NewCertPool()
	pool.AddCert(ca.certificate)
	var requests, redirected atomic.Int32
	var mode atomic.Value
	peer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/redirect-target" {
			redirected.Add(1)
			return
		}
		requests.Add(1)
		if r.Method != http.MethodPost || r.URL.Path != "/internal/v1/publish" || r.ProtoMajor != 1 ||
			r.TLS.ServerName != dns || len(r.TLS.PeerCertificates) == 0 ||
			len(r.TLS.PeerCertificates[0].URIs) != 1 || r.TLS.PeerCertificates[0].URIs[0].String() != managementURI ||
			r.Header.Get(APIKeyHeader) != "" {
			t.Errorf("Publish management boundary got %s %s %s SNI %q with %d certificates", r.Method, r.URL.Path, r.Proto,
				r.TLS.ServerName, len(r.TLS.PeerCertificates))
		}
		drop := func() {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				conn.Close()
			} else {
				t.Error(err)
			}
		}
		if mode.Load() == "partial upload" {
			_, _ = io.CopyN(io.Discard, r.Body, 10)
			drop()
			return
		}
		if err := r.ParseMultipartForm(2 << 20); err != nil {
			t.Error(err)
			return
		}
		file, header, err := r.FormFile("pack")
		if err != nil {
			t.Error(err)
			return
		}
		defer file.Close()
		data, err := io.ReadAll(file)
		if err != nil || !bytes.Equal(pack, data) || header.Header.Get("Content-Type") != "application/zip" || header.Filename != "pack.zip" {
			t.Errorf("Publish changed ZIP bytes or part metadata: %v", err)
		}
		var got PublicationRequest
		if err := json.Unmarshal([]byte(r.FormValue("metadata")), &got); err != nil ||
			got.Namespace != "u1-sales" || got.PublicationVersion != "version" || got.RuntimeSettings != settings ||
			got.CreationID != "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6" || got.Deletion ||
			r.Header.Get(ExpectedInstanceIDHeader) != "781d96ac-f876-4982-bf84-a073b10886fb" ||
			got.VariableValues == nil || len(got.VariableValues) != 0 {
			t.Errorf("Publish metadata = %+v, %v", got, err)
		}
		switch mode.Load() {
		case "ack":
			w.WriteHeader(http.StatusNoContent)
		case "rejection":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusUnprocessableEntity)
			fmt.Fprint(w, diagnostic)
		case "empty rejection":
			w.Header().Set("Content-Type", "text/plain;charset=UTF-8")
			w.WriteHeader(http.StatusForbidden)
		case "drop":
			drop()
		case "partial diagnostic":
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.Header().Set("Content-Length", strconv.Itoa(len(diagnostic)+5))
			w.WriteHeader(http.StatusConflict)
			fmt.Fprint(w, diagnostic)
		case "noncontract status":
			w.WriteHeader(http.StatusOK)
		case "noncontract body":
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, `{"message":"unexpected"}`)
		case "bad UTF-8":
			w.Header().Set("Content-Type", "text/plain")
			w.WriteHeader(http.StatusBadRequest)
			fmt.Fprint(w, "\xff")
		case "redirect":
			w.Header().Set("Location", "/redirect-target")
			w.WriteHeader(http.StatusTemporaryRedirect)
		}
	}))
	peer.TLS = &tls.Config{
		Certificates: []tls.Certificate{certificate}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert,
	}
	peer.StartTLS()
	t.Cleanup(peer.Close)
	clientAt := func(address, server string) *Client {
		t.Helper()
		normalized, err := NormalizeAddress(address)
		if err != nil {
			t.Fatal(err)
		}
		policy := testPolicy()
		policy.CABundlePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.certificate.Raw})
		policy.CloudTLS = &CloudTLS{ServerName: server, Certificate: management}
		client, err := New(normalized, policy, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	client := clientAt(peer.URL, dns)
	publication := PublicationRequest{Namespace: "u1-sales", PublicationVersion: "version", RuntimeSettings: settings, CreationID: "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6", ExpectedInstanceID: "781d96ac-f876-4982-bf84-a073b10886fb"}
	for _, tc := range []struct {
		mode        string
		disposition PublishDisposition
		status      int
		message     string
	}{
		{"ack", PublishAcknowledged, 0, ""},
		{"rejection", PublishRejected, 422, diagnostic},
		{"empty rejection", PublishRejected, 403, ""},
		{"drop", PublishAmbiguous, 0, ""},
		{"partial upload", PublishAmbiguous, 0, ""},
		{"partial diagnostic", PublishAmbiguous, 0, ""},
		{"noncontract status", PublishAmbiguous, 0, ""},
		{"noncontract body", PublishAmbiguous, 0, ""},
		{"bad UTF-8", PublishAmbiguous, 0, ""},
		{"redirect", PublishAmbiguous, 0, ""},
	} {
		t.Run(tc.mode, func(t *testing.T) {
			mode.Store(tc.mode)
			before := requests.Load()
			got := client.Publish(t.Context(), publication, pack)
			if got.Disposition != tc.disposition || got.Status != tc.status || got.Message != tc.message ||
				requests.Load()-before != 1 || redirected.Load() != 0 {
				t.Fatalf("Publish = %+v, sends %d, redirect calls %d", got, requests.Load()-before, redirected.Load())
			}
		})
	}
	before := requests.Load()
	untrusted := clientAt(peer.URL, "wrong.fixture.test")
	if got := untrusted.Publish(t.Context(), publication, pack); got.Disposition != PublishUnsent || requests.Load() != before {
		t.Fatalf("unverified SNI connected or dispatched Publish: %+v", got)
	}
	peer.Close()
	if got := client.Publish(t.Context(), publication, pack); got.Disposition != PublishUnsent || requests.Load() != before {
		t.Fatalf("refused connection dispatched Publish: %+v", got)
	}
}

func TestValidateCancelsPendingTLSHandshake(t *testing.T) {
	const dns = "execution-engine.loomspan-engine.svc"
	ca := newCloudTestAuthority(t, 210)
	leaf := ca.issue(t, 211, x509.ExtKeyUsageClientAuth, "", "spiffe://loomspan-cloud/management/backend")
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	address, err := NormalizeAddress("https://" + listener.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	policy := testPolicy()
	policy.CABundlePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.certificate.Raw})
	policy.CloudTLS = &CloudTLS{ServerName: dns, Certificate: leaf}
	client, err := New(address, policy, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	result := make(chan error, 1)
	go func() {
		_, err := client.Validate(ctx, "u1-sales", []byte("original ZIP"), RuntimeSettings{})
		result <- err
	}()
	if err := listener.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	peer, err := listener.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer peer.Close()
	if err := peer.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
		t.Fatal(err)
	}
	var initialByte [1]byte
	if _, err := io.ReadFull(peer, initialByte[:]); err != nil {
		t.Fatalf("await TLS ClientHello: %v", err)
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Validate returned %v after cancellation", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Validate did not return after cancellation")
	}
	if _, err := io.Copy(io.Discard, peer); err != nil {
		t.Fatalf("pending TLS handshake remained open after Validate cancellation: %v", err)
	}
}

func TestValidateWireProtocol(t *testing.T) {
	const dns = "execution-engine.loomspan-engine.svc"
	const managementURI = "spiffe://loomspan-cloud/management/backend"
	pack := []byte("PK\x03\x04original ZIP\x00binary\xff")
	settings := RuntimeSettings{
		Session: SessionSettings{
			MissionTimeout: "60s", MaxDepth: 32, Attachments: AttachmentSettings{MaxSize: "20971520B"},
			Quotas: RuntimeQuotas{64, 128, 32, 64, 192, 200000},
		},
		ExecutionTrace: TraceSettings{Persistence: "ALWAYS"},
	}
	const expectedMetadata = `{
		"namespace":"u1-sales",
		"runtimeSettings":{
			"session":{
				"mission-timeout":"60s","max-depth":32,"attachments":{"max-size":"20971520B"},
				"quotas":{"max-skill-invocations":64,"max-tool-invocations":128,"max-linter-retries":32,
					"max-model-calls":64,"max-provider-attempts":192,"max-usage-units":200000}
			},
			"execution-trace":{"persistence":"ALWAYS"}
		}
	}`
	var wantMetadata any
	if err := json.Unmarshal([]byte(expectedMetadata), &wantMetadata); err != nil {
		t.Fatal(err)
	}

	ca := newCloudTestAuthority(t, 200)
	untrusted := newCloudTestAuthority(t, 201)
	serverLeaf := ca.issue(t, 202, x509.ExtKeyUsageServerAuth, dns, "")
	correctLeaf := ca.issue(t, 203, x509.ExtKeyUsageClientAuth, "", managementURI)
	wrongLeaf := ca.issue(t, 204, x509.ExtKeyUsageClientAuth, "", "spiffe://loomspan-cloud/engine/readiness")
	pool := x509.NewCertPool()
	pool.AddCert(ca.certificate)

	type response struct {
		status int
		body   string
	}
	var next atomic.Pointer[response]
	var redirects atomic.Int32
	peer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path == "/redirect-target" {
			redirects.Add(1)
			w.WriteHeader(http.StatusOK)
			return
		}
		if req.Method != http.MethodPost || req.URL.Path != "/internal/v1/validate" || req.TLS.ServerName != dns ||
			req.Header.Get(APIKeyHeader) != "" {
			t.Error("Validate request did not use the management path, DNS or credential boundary")
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		uris := req.TLS.PeerCertificates[0].URIs
		if len(uris) != 1 || uris[0].String() != managementURI {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		parts, err := req.MultipartReader()
		if err != nil {
			t.Error(err)
			return
		}
		first, err := parts.NextPart()
		if err != nil {
			t.Error(err)
			return
		}
		actual, err := io.ReadAll(first)
		if err != nil || first.FormName() != "pack" || first.Header.Get("Content-Type") != "application/zip" || !bytes.Equal(actual, pack) {
			t.Errorf("Validate pack part shape or bytes differ: %v", err)
			return
		}
		second, err := parts.NextPart()
		if err != nil {
			t.Error(err)
			return
		}
		var metadata any
		if second.FormName() != "metadata" || second.Header.Get("Content-Type") != "application/json" ||
			json.NewDecoder(second).Decode(&metadata) != nil || !reflect.DeepEqual(metadata, wantMetadata) {
			t.Errorf("Validate metadata = %#v, want %#v", metadata, wantMetadata)
			return
		}
		if _, err := parts.NextPart(); err != io.EOF {
			t.Errorf("Validate multipart has extra or malformed parts: %v", err)
			return
		}
		reply := next.Load()
		if reply.status == http.StatusTemporaryRedirect {
			w.Header().Set("Location", "/redirect-target")
		}
		w.WriteHeader(reply.status)
		fmt.Fprint(w, reply.body)
	}))
	peer.TLS = &tls.Config{Certificates: []tls.Certificate{serverLeaf}, ClientCAs: pool, ClientAuth: tls.RequireAndVerifyClientCert}
	peer.StartTLS()
	t.Cleanup(peer.Close)
	address, err := NormalizeAddress(peer.URL)
	if err != nil {
		t.Fatal(err)
	}
	connect := func(t *testing.T, cert tls.Certificate, ca cloudTestAuthority) *Client {
		t.Helper()
		policy := testPolicy()
		policy.CABundlePEM = pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.certificate.Raw})
		policy.CloudTLS = &CloudTLS{ServerName: dns, Certificate: cert}
		client, err := New(address, policy, "fixture")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	client := connect(t, correctLeaf, ca)
	large := strings.Repeat("diagnostic ", 8000)
	valid := `{"valid":true,"issues":[],"skills":[{"namespace":"u1-sales","localName":"echo","kind":"EXECUTOR"}]}`
	invalid := `{"valid":false,"issues":[{"severity":"ERROR","sourceName":"loomspan/execution.yaml","message":"%s","fieldPath":"loomspan.connections"}],"skills":[]}`
	for _, tc := range []struct {
		name           string
		response       response
		success, valid bool
	}{
		{"completed valid", response{200, valid}, true, true},
		{"completed empty", response{200, `{"valid":true,"issues":[],"skills":[]}`}, true, true},
		{"completed warning with empty strings", response{200, `{"valid":true,"issues":[{"severity":"WARNING","sourceName":"","message":""}],"skills":[]}`}, true, true},
		{"completed invalid over Console limit", response{200, fmt.Sprintf(invalid, large)}, true, false},
		{"completed at Validate limit", response{200, valid + strings.Repeat(" ", maxValidationReportBytes-len(valid))}, true, true},
		{"one byte over Validate limit", response{200, valid + strings.Repeat(" ", maxValidationReportBytes-len(valid)+1)}, false, false},
		{"redirect", response{307, ""}, false, false},
		{"engine rejected metadata", response{400, "metadata rejected"}, false, false},
		{"malformed", response{200, `{"valid":false`}, false, false},
		{"second object", response{200, valid + " {}"}, false, false},
		{"missing valid", response{200, `{"issues":[],"skills":[]}`}, false, false},
		{"null issue array", response{200, `{"valid":false,"issues":null,"skills":[]}`}, false, false},
		{"missing skill array", response{200, `{"valid":false,"issues":[]}`}, false, false},
		{"missing issue source", response{200, `{"valid":false,"issues":[{"severity":"ERROR","message":"invalid"}],"skills":[]}`}, false, false},
		{"missing skill kind", response{200, `{"valid":true,"issues":[],"skills":[{"namespace":"u1-sales","localName":"echo"}]}`}, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			next.Store(&tc.response)
			report, err := client.Validate(t.Context(), "u1-sales", pack, settings)
			if tc.success {
				if err != nil || report.Valid != tc.valid || report.Issues == nil || report.Skills == nil {
					t.Fatalf("report = %+v, %v", report, err)
				}
				if !tc.valid && (len(report.Issues) != 1 || report.Issues[0].Message != large || len(report.Skills) != 0) {
					t.Fatal("large invalid report lost data")
				}
			} else if err == nil || report.Issues != nil || report.Skills != nil {
				t.Fatal("malformed or rejected report counted as completed")
			}
		})
	}
	next.Store(&response{200, valid})
	if _, err := connect(t, wrongLeaf, ca).Validate(t.Context(), "u1-sales", pack, settings); err == nil {
		t.Fatal("readiness leaf passed the management credential check")
	}
	if _, err := connect(t, correctLeaf, untrusted).Validate(t.Context(), "u1-sales", pack, settings); err == nil {
		t.Fatal("untrusted engine passed the management CA check")
	}
	if redirects.Load() != 0 {
		t.Fatal("Validate followed a redirect")
	}
}
