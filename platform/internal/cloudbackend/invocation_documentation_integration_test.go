package cloudbackend

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/platform/internal/cloudconfig"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type catalogApplicationFixture struct {
	ctx                    context.Context
	pg                     cloudconfig.Postgres
	deps                   StartupDependencies
	peer                   *catalogTestPeer
	issuer                 *restIssuer
	backend                *Backend
	source                 stagePodSource
	stop                   func()
	base, namespace, owner string
}

func newCatalogApplicationFixture(t *testing.T, suffix string, invoke http.HandlerFunc) *catalogApplicationFixture {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	t.Cleanup(cancel)
	issuer := newRESTIssuer(t)
	fixture := &catalogApplicationFixture{
		ctx: ctx, pg: postgresIsolate(t, ctx, postgresFixtureSettings(t))(t, suffix),
		deps: StartupDependencies{PublicOrigin: fixtureCloudOrigin, IssuerTransport: issuer.server.Client().Transport,
			PackRoot: t.TempDir(), ApplicationHistoryPath: newHistoryFixturePath(t, t.TempDir())},
		peer: newCatalogTestPeer(t, invoke), issuer: issuer, owner: issuer.bearer(t, testissuer.OwnerEmail),
	}
	fixture.launch(t)
	fixture.namespace = createStageApplication(t, ctx, fixture.base, fixture.owner, "sales")
	fixture.reconnect(t)
	return fixture
}

func (f *catalogApplicationFixture) launch(t *testing.T) {
	t.Helper()
	f.backend = New()
	f.source = f.peer.connect(t, f.backend)
	address, stop := serveFixture(t, f.ctx, f.backend, f.pg, f.deps, slog.New(slog.DiscardHandler), f.issuer.url)
	f.stop = stop
	waitForStatus(t, f.ctx, address, http.StatusOK)
	f.base = strings.TrimSuffix(address, ReadinessPath)
}

func (f *catalogApplicationFixture) disconnect(t *testing.T) {
	t.Helper()
	f.source.update(t, false)
	eventually(t, "offline catalog fixture", func() bool {
		_, current := f.backend.proxy.observer.recoveryTarget()
		return !current
	})
}

func (f *catalogApplicationFixture) reconnect(t *testing.T) {
	t.Helper()
	f.source.update(t, true)
	waitCatalogPeer(t, f.backend, f.peer.state.Load().instance)
}

func (f *catalogApplicationFixture) call(t *testing.T, method, bearer, suffix, body string) publishHTTPResult {
	t.Helper()
	return membershipCall(t, f.ctx, f.base, f.namespace, bearer, method, suffix, body)
}

func (f *catalogApplicationFixture) read(t *testing.T, bearer string) publishHTTPResult {
	t.Helper()
	return f.call(t, http.MethodGet, bearer, applicationDocumentationSuffix, "")
}

func (f *catalogApplicationFixture) stage(t *testing.T, asset string, entries ...stageEntry) stageResult {
	t.Helper()
	entries = append([]stageEntry{{"asset", asset}}, entries...)
	data := stageArchive(t, f.namespace, "loomspan: {}\n", entries...)
	request := stageRequest(f.ctx, stageURL(f.base, f.namespace), f.owner, bytes.NewReader(data))
	return sendStage(http.DefaultClient, request).revision(t, "completed")
}

func (f *catalogApplicationFixture) publish(t *testing.T, revisionID string) publicationReceipt {
	t.Helper()
	return f.call(t, http.MethodPost, f.owner, "/publish", fmt.Sprintf(`{"selectedRevisionId":%q}`, revisionID)).
		receipt(t, http.StatusOK, publicationSucceeded)
}

func (f *catalogApplicationFixture) mcp(t *testing.T, email string) *mcptest.Session {
	t.Helper()
	claims := f.issuer.claims(email)
	claims["aud"] = fixtureCloudOrigin + mcpPath
	return cloudMCPSession(t, f.base, signREST(t, f.issuer.key, claims))
}

func (f *catalogApplicationFixture) readMCP(t *testing.T, session *mcptest.Session, namespace string, wantError bool) []byte {
	t.Helper()
	result, err := session.CallResult(f.ctx, "get_invocation_documentation", map[string]any{"applicationId": namespace})
	if err != nil || result.IsError != wantError {
		t.Fatalf("MCP documentation of %q: %s, tool error=%v, error=%v", namespace, result.Text, result.IsError, err)
	}
	if result.IsError {
		return []byte(result.Text)
	}
	return result.Structured
}

func compareCatalogDocuments(t *testing.T, first, second []byte) {
	t.Helper()
	canonical := func(body []byte) []byte {
		var decoded any
		decoder := json.NewDecoder(bytes.NewReader(body))
		decoder.UseNumber()
		if err := decoder.Decode(&decoded); err != nil {
			t.Fatal(err)
		}
		data, err := json.Marshal(decoded)
		if err != nil {
			t.Fatal(err)
		}
		return data
	}
	if !bytes.Equal(canonical(first), canonical(second)) {
		t.Fatalf("different REST and MCP documents:\n%s\n%s", first, second)
	}
}

func TestCloudMCPInvocationDocumentationIntegration(t *testing.T) {
	f := newCatalogApplicationFixture(t, "catalog_parity", nil)
	a := f.publish(t, f.stage(t, "A").RevisionID)
	callers := []string{"granted@example.test", "caller@example.test", "manager@example.test"}
	for i, email := range callers {
		role := CallerRole
		if i == 2 {
			role = ManagerRole
		}
		f.call(t, http.MethodPut, f.owner, "/members", memberBody(email, role)).want(t, 204)
	}
	for _, role := range []string{"SALES", "DATABASE_WRITE"} {
		f.call(t, http.MethodPut, f.owner, "/skill-roles", skillRoleNameBody(role)).want(t, 204)
		f.call(t, http.MethodPut, f.owner, "/skill-role-grants", skillRoleGrantBody(callers[0], role)).want(t, 204)
	}

	var first []byte
	probes := f.peer.probes.Load()
	for _, email := range callers {
		signed := f.issuer.bearer(t, email)
		discovery := membershipCall(t, f.ctx, f.base, "", signed, http.MethodGet, "", "")
		var options applicationDiscoveryResult
		if discovery.status != 200 || json.Unmarshal(discovery.body, &options) != nil || len(options.Applications) != 1 {
			t.Fatalf("signed discovery %s: %d %s", email, discovery.status, discovery.body)
		}
		advertised := options.Applications[0].DocumentationURL
		want := fixtureCloudOrigin + createApplicationPath + "/" + f.namespace + applicationDocumentationSuffix
		if advertised != want {
			t.Fatalf("discovery URL = %q, want %q", advertised, want)
		}
		request, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.base+strings.TrimPrefix(advertised, fixtureCloudOrigin), nil)
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", signed)
		count := f.peer.requests.Load()
		response := sendStage(http.DefaultClient, request)
		if response.status != 200 || response.header.Get("Cache-Control") != "no-store" {
			t.Fatalf("documentation response %d %s", response.status, response.body)
		}
		if f.peer.requests.Load() != count+1 {
			t.Fatal("REST documentation must fetch one catalog")
		}
		session := f.mcp(t, email)
		tools, err := session.Tools(f.ctx)
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, tool := range tools {
			if tool.Name == "get_invocation_documentation" {
				found = strings.Contains(string(tool.InputSchema), `"required":["applicationId"]`)
			}
		}
		if !found {
			t.Fatal("documentation tool lacks its required application ID")
		}
		compareCatalogDocuments(t, response.body, f.readMCP(t, session, f.namespace, false))
		if f.peer.requests.Load() != count+2 {
			t.Fatal("MCP documentation must fetch one catalog")
		}
		if first == nil {
			first = response.body
		} else {
			compareCatalogDocuments(t, first, response.body)
		}
	}
	if f.peer.probes.Load() != probes || !bytes.Contains(first, []byte(a.TargetVersion)) ||
		!bytes.Contains(first, []byte("DATABASE_WRITE")) || !bytes.Contains(first, []byte("Exact description ☃")) {
		t.Fatal("published documentation omitted serving metadata or probed the engine instance")
	}
	state := stateOf(t, f.backend)
	caller := verifiedFixtureMember(t, f.ctx, state, f.issuer.bearer(t, callers[1]))
	direct, err := f.backend.InvocationDocumentation(f.ctx, &state, caller, f.namespace)
	if err != nil {
		t.Fatal(err)
	}
	directJSON, _ := json.Marshal(direct)
	compareCatalogDocuments(t, first, directJSON)

	b := f.stage(t, "B", stageEntry{"loomspan/skills/leaf.yaml", `name: leaf
description: New description ☃
executor: leaf
input_schema: {type: object, properties: {newParameter: {type: string}}, additionalProperties: false}
`})
	compareCatalogDocuments(t, first, f.read(t, f.issuer.bearer(t, callers[1])).body)
	compareCatalogDocuments(t, first, f.readMCP(t, f.mcp(t, callers[2]), f.namespace, false))
	f.peer.publish(f.namespace, jvmOne, "P-next-observed", "generation-B")
	replacement := bytes.ReplaceAll(f.peer.state.Load().body, []byte("Exact description"), []byte("New description"))
	replacement = bytes.ReplaceAll(replacement, []byte(`\"value\"`), []byte(`\"newParameter\"`))
	f.peer.wireOverride(func(state *catalogPeerState) { state.body = nil })
	f.read(t, f.owner).want(t, 503)
	f.readMCP(t, f.mcp(t, callers[1]), f.namespace, true)
	f.peer.wireOverride(func(state *catalogPeerState) { state.body = replacement })
	observedB := f.read(t, f.owner)
	observedB.want(t, 200, "P-next-observed", "New description", "newParameter")
	compareCatalogDocuments(t, observedB.body, f.readMCP(t, f.mcp(t, callers[1]), f.namespace, false))
	if current, err := f.backend.CurrentConfirmedPublication(f.ctx, f.namespace); err != nil || current.Version != a.TargetVersion ||
		currentStage(t, state.DB, f.namespace) != b.RevisionID {
		t.Fatal("the catalog read altered durable publication or used staged metadata")
	}

	before := f.peer.requests.Load()
	beforeProbe := f.peer.probes.Load()
	foreign := f.issuer.bearer(t, "outside@example.test")
	f.read(t, foreign).want(t, 404)
	membershipCall(t, f.ctx, f.base, "missing", foreign, http.MethodGet, applicationDocumentationSuffix, "").want(t, 404)
	f.readMCP(t, f.mcp(t, "outside@example.test"), f.namespace, true)
	f.readMCP(t, f.mcp(t, "outside@example.test"), "missing", true)
	f.call(t, http.MethodDelete, f.owner, "/members?email="+url.QueryEscape(callers[1]), "").want(t, 204)
	f.read(t, f.issuer.bearer(t, callers[1])).want(t, 404)
	f.readMCP(t, f.mcp(t, callers[1]), f.namespace, true)
	integration := decodeIntegrationResponse[applicationIntegration](t, f.call(t, http.MethodPost, f.owner, "/integrations", `{"name":"credential test"}`), 201)
	key := decodeIntegrationResponse[issuedIntegrationKey](t, f.call(t, http.MethodPost, f.owner, "/integrations/"+integration.ID+"/keys", ""), 201)
	f.read(t, "Bearer "+key.Secret).want(t, 401)
	args := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"get_invocation_documentation","arguments":{"applicationId":%q}}}`, f.namespace)
	req, err := http.NewRequestWithContext(f.ctx, http.MethodPost, f.base+mcpPath, strings.NewReader(args))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+key.Secret)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if response := sendStage(http.DefaultClient, req); response.status != 401 {
		t.Fatalf("MCP credential response: %d %s, %v", response.status, response.body, response.err)
	}
	wrongAudience := f.issuer.claims(callers[0])
	wrongAudience["aud"] = fixtureCloudOrigin + mcpPath
	f.read(t, signREST(t, f.issuer.key, wrongAudience)).want(t, 401)
	if f.peer.requests.Load() != before || f.peer.probes.Load() != beforeProbe {
		t.Fatal("a denied document read reached the engine or catalog")
	}
}

func TestInvocationDocumentationAvailabilityIntegration(t *testing.T) {
	f := newCatalogApplicationFixture(t, "catalog_availability", nil)
	ownerSession := func() *mcptest.Session { return f.mcp(t, testissuer.OwnerEmail) }
	check := func(t *testing.T, status int, message string, catalogReads int32) []byte {
		t.Helper()
		before := f.peer.requests.Load()
		rest := f.read(t, f.owner)
		rest.want(t, status, message)
		mcp := f.readMCP(t, ownerSession(), f.namespace, status != 200)
		if status == 200 {
			compareCatalogDocuments(t, rest.body, mcp)
		} else if string(mcp) != "Could not complete the application operation. Retry the request." {
			t.Fatalf("unexpected MCP documentation error: %s", mcp)
		}
		if got := f.peer.requests.Load() - before; got != catalogReads {
			t.Fatalf("REST and MCP made %d catalog GETs, want %d", got, catalogReads)
		}
		return rest.body
	}
	checkUnpublished := func() {
		t.Helper()
		body := check(t, 200, "This application has no published skills yet.", 0)
		if !bytes.Contains(body, []byte(`"paths":{}`)) || bytes.Contains(body, []byte(`"x-loomspan-publication-version"`)) {
			t.Fatalf("unexpected versionless empty document: %s", body)
		}
	}
	unavailable := errInvocationDocumentationUnavailable.Error()
	checkUnpublished()
	staged := f.stage(t, "first")
	checkUnpublished()
	f.disconnect(t)
	check(t, 503, unavailable, 0)
	f.reconnect(t)
	published := f.publish(t, staged.RevisionID)
	f.disconnect(t)
	check(t, 503, unavailable, 0)
	f.reconnect(t)
	valid := f.peer.state.Load().body
	for _, invalid := range []struct {
		name string
		body []byte
	}{
		{"absent", nil},
		{"malformed", []byte(`{"entries":[`)},
		{"wrong namespace", bytes.Replace(valid, []byte(fmt.Sprintf(`"namespace":%q`, f.namespace)), []byte(`"namespace":"foreign"`), 1)},
		{"null version", bytes.Replace(valid, []byte(fmt.Sprintf(`"publicationVersion":%q`, published.TargetVersion)), []byte(`"publicationVersion":null`), 1)},
	} {
		t.Run(invalid.name, func(t *testing.T) {
			f.peer.wireOverride(func(state *catalogPeerState) { state.body = invalid.body })
			check(t, 503, unavailable, 2)
		})
	}
	f.peer.wireOverride(func(state *catalogPeerState) { state.body = valid })
	initial := check(t, 200, published.TargetVersion, 2)
	f.stop()
	f.launch(t)
	check(t, 503, unavailable, 0)
	f.reconnect(t)
	compareCatalogDocuments(t, initial, check(t, 200, published.TargetVersion, 2))

	gate := &catalogPeerGate{arrived: make(chan struct{}, 1), release: make(chan struct{})}
	f.peer.wireOverride(func(state *catalogPeerState) { state.gate = gate })
	request, err := http.NewRequestWithContext(f.ctx, http.MethodGet, f.base+createApplicationPath+"/"+f.namespace+applicationDocumentationSuffix, nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", f.owner)
	resultA := make(chan publishHTTPResult, 1)
	count := f.peer.requests.Load()
	go func() {
		resultA <- reviewedPublicationResponse(sendStage(http.DefaultClient, request))
	}()
	awaitSignal(t, gate.arrived)
	restart := f.call(t, http.MethodPost, f.owner, "/restart", "")
	restart.want(t, http.StatusOK)
	var restarted publicationReceipt
	if err := json.Unmarshal(restart.body, &restarted); err != nil || restarted.Operation != publicationOperationRestart ||
		restarted.Status != publicationSucceeded || restarted.TargetVersion != published.TargetVersion {
		t.Fatalf("same-version Restart receipt: %s, %v", restart.body, err)
	}
	f.peer.wireOverride(func(state *catalogPeerState) {
		state.body = bytes.ReplaceAll(state.body, []byte(`\"value\"`), []byte(`\"restartedValue\"`))
	})
	probes := f.peer.probes.Load()
	close(gate.release)
	select {
	case original := <-resultA:
		original.want(t, 200, published.TargetVersion)
		compareCatalogDocuments(t, initial, original.body)
	case <-f.ctx.Done():
		t.Fatal(f.ctx.Err())
	}
	if f.peer.requests.Load() != count+1 || f.peer.probes.Load() != probes {
		t.Fatal("the request crossing Restart repeated its Console read")
	}
	check(t, 200, "restartedValue", 2)
	f.peer.publish(f.namespace, jvmOne, published.TargetVersion, "generation-empty")
	var wire map[string]json.RawMessage
	if err := json.Unmarshal(f.peer.state.Load().body, &wire); err != nil {
		t.Fatal(err)
	}
	wire["entries"] = json.RawMessage("[]")
	empty, err := json.Marshal(wire)
	if err != nil {
		t.Fatal(err)
	}
	f.peer.wireOverride(func(state *catalogPeerState) { state.body = empty })
	result := check(t, 200, "This publication has no callable skills.", 2)
	if !bytes.Contains(result, []byte(`"paths":{}`)) ||
		!bytes.Contains(result, []byte(`"x-loomspan-publication-version":"`+published.TargetVersion+`"`)) {
		t.Fatalf("a real empty generation lost its publication identity: %s", result)
	}
}
