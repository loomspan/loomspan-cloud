package applicationclient

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strconv"
	"sync/atomic"
	"testing"
	"time"
)

func TestInvokeWire(t *testing.T) {
	const dns = "execution-engine.loomspan-engine.svc"
	const managementURI = "spiffe://loomspan-cloud/management/backend"
	const path = "/internal/v1/invoke"
	const creation = "aa3cb1ac-425a-417b-ac78-c206e0a3a9d6"
	const instance = "781d96ac-f876-4982-bf84-a073b10886fb"
	const input = `{"number":9007199254740993,"object":{"decimal":1.200e-15}}`
	const caller = `{"issuer":"loomspan-cloud","subject":"owner@example.com","roles":[]}`
	type reply struct {
		status                 int
		body, kind             string
		incomplete, disconnect bool
	}
	authority := newCloudTestAuthority(t, 231)
	roots := x509.NewCertPool()
	roots.AddCert(authority.certificate)
	management := authority.issue(t, 233, x509.ExtKeyUsageClientAuth, "", managementURI)
	var active atomic.Pointer[reply]
	var calls, redirects, handshakes atomic.Int32
	peer := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != path {
			redirects.Add(1)
			return
		}
		calls.Add(1)
		if r.Method != http.MethodPost || r.ProtoMajor != 1 || r.TLS.ServerName != dns ||
			len(r.TLS.PeerCertificates) == 0 || len(r.TLS.PeerCertificates[0].URIs) != 1 ||
			r.TLS.PeerCertificates[0].URIs[0].String() != managementURI ||
			r.Header.Get(APIKeyHeader) != "" || r.Header.Get("Authorization") != "" ||
			r.Header.Get(ExpectedInstanceIDHeader) != instance ||
			r.Header.Get("Content-Type") != "application/json" {
			t.Error("Invoke did not use the HTTP/1.1 mTLS management boundary")
		}
		var body map[string]json.RawMessage
		err := json.NewDecoder(r.Body).Decode(&body)
		if err != nil || len(body) != 5 || string(body["namespace"]) != `"u1-sales"` || string(body["creationId"]) != strconv.Quote(creation) ||
			string(body["skill"]) != `"echo"` || string(body["input"]) != input || string(body["caller"]) != caller {
			t.Errorf("engine request = %v, %v", body, err)
		}
		spec := active.Load()
		if spec.disconnect {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			conn.Close()
			return
		}
		if spec.status == http.StatusTemporaryRedirect {
			w.Header().Set("Location", "/redirect")
		}
		w.Header().Set("Content-Type", spec.kind)
		if spec.incomplete {
			w.Header().Set("Content-Length", strconv.Itoa(len(spec.body)+8))
		}
		w.WriteHeader(spec.status)
		fmt.Fprint(w, spec.body)
	}))
	peer.TLS = &tls.Config{
		Certificates: []tls.Certificate{authority.issue(t, 232, x509.ExtKeyUsageServerAuth, dns, "")},
		ClientAuth:   tls.RequireAndVerifyClientCert, ClientCAs: roots,
		GetConfigForClient: func(*tls.ClientHelloInfo) (*tls.Config, error) {
			handshakes.Add(1)
			return nil, nil
		},
	}
	peer.StartTLS()
	t.Cleanup(peer.Close)
	newClient := func(endpoint string) *Client {
		address, err := NormalizeAddress(endpoint)
		if err != nil {
			t.Fatal(err)
		}
		client, err := New(address, NetworkPolicy{
			ConnectTimeout: time.Second, ResponseHeaderTimeout: time.Second, RequestTimeout: time.Second,
			CABundlePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: authority.certificate.Raw}),
			CloudTLS:    &CloudTLS{ServerName: dns, Certificate: management},
		}, "test-version")
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(client.Close)
		return client
	}
	request := InvokeRequest{Namespace: "u1-sales", Skill: "echo", CreationID: creation, ExpectedInstanceID: instance,
		Caller: InvokeCaller{Issuer: "loomspan-cloud", Subject: "owner@example.com", Roles: []string{}}, Input: json.RawMessage(input)}
	str := func(value string) *string { return &value }
	client := newClient(peer.URL)
	for _, tc := range []struct {
		name  string
		reply reply
		want  InvokeResult
	}{
		{"success", reply{200, `{"result":"  {\"é\":1}\n","sessionId":" ID ","executionView":{},"debug":"x","diagnosis":{}}`, "application/json", false, false},
			InvokeResult{Disposition: InvokeCompleted, Status: 200, Result: str("  {\"é\":1}\n"), SessionID: str(" ID "),
				ExecutionView: json.RawMessage(`{}`), Debug: json.RawMessage(`"x"`), Diagnosis: json.RawMessage(`{}`)}},
		{"empty result", reply{200, `{"result":"","sessionId":"ID"}`, "application/json", false, false},
			InvokeResult{Disposition: InvokeCompleted, Status: 200, Result: str(""), SessionID: str("ID")}},
		{"started failure", reply{500, `{"message":"  Échec  ","sessionId":"ID","issues":[]}`, "application/json", false, false},
			InvokeResult{Disposition: InvokeCompleted, Status: 500, Message: str("  Échec  "), SessionID: str("ID"), Issues: []json.RawMessage{}}},
		{"pre-session failure", reply{400, `{"message":"invalid","issues":[{"field":"text"}]}`, "application/json", false, false},
			InvokeResult{Disposition: InvokeCompleted, Status: 400, Message: str("invalid"), Issues: []json.RawMessage{json.RawMessage(`{"field":"text"}`)}}},
		{"authenticated rejection", reply{503, `{"message":"  stopping  "}`, "application/json", false, false},
			InvokeResult{Disposition: InvokeRejected, Status: 503, Message: str("  stopping  ")}},
		{"partial rejection", reply{503, `{"message":"clipped"}`, "application/json", true, false},
			InvokeResult{Disposition: InvokeRejected, Status: 503}},
		{"intermediary", reply{502, "<html>", "text/html", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"missing ID", reply{200, `{"result":"ok"}`, "application/json", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"null result", reply{200, `{"result":null,"sessionId":"id"}`, "application/json", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"blank ID", reply{200, `{"result":"ok","sessionId":"  "}`, "application/json", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"incomplete response", reply{400, `{"message":"clipped"}`, "application/json", true, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"trailing JSON", reply{200, `{"result":"ok","sessionId":"id"} {}`, "application/json", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"redirect", reply{307, "", "application/json", false, false}, InvokeResult{Disposition: InvokeUnknown}},
		{"lost response", reply{0, "", "", false, true}, InvokeResult{Disposition: InvokeUnknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			active.Store(&tc.reply)
			before := calls.Load()
			if got := client.Invoke(t.Context(), request, time.Second); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("Invoke = %+v, want %+v", got, tc.want)
			}
			if calls.Load()-before != 1 || calls.Load() != handshakes.Load() || redirects.Load() != 0 {
				t.Fatal("Invoke reused a connection, retried or followed a redirect")
			}
		})
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	done := make(chan struct{})
	var attempts atomic.Int32
	go func() {
		defer close(done)
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			attempts.Add(1)
			_, _ = io.CopyN(io.Discard, conn, 1)
			conn.Close()
		}
	}()
	before := calls.Load()
	got := newClient("https://"+listener.Addr().String()).Invoke(t.Context(), request, time.Second)
	listener.Close()
	<-done
	if got.Disposition != InvokeUnsent || attempts.Load() != 1 || calls.Load() != before {
		t.Fatalf("pre-handoff result %v, connection attempts %d, dispatches %d", got, attempts.Load(), calls.Load()-before)
	}
}
