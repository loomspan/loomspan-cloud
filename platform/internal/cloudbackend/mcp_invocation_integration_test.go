package cloudbackend

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"reflect"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
	"github.com/loomspan/loomspan-cloud/platform/internal/mcpadapter/mcptest"
	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

type observedInvoke struct {
	Namespace     string
	Skill         string
	Input         json.RawMessage
	Caller        applicationclient.InvokeCaller
	ExecutionView string
	Files         []applicationclient.InvokeFileMapping
	Parts         map[string]observedInvokePart `json:"-"`
}

type observedInvokePart struct {
	Filename    string
	ContentType string
	Size        int64
	Digest      [32]byte
}

func observeInvoke(request *http.Request) (observedInvoke, error) {
	var call observedInvoke
	media, params, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil {
		return call, err
	}
	if media == "application/json" {
		err := json.NewDecoder(request.Body).Decode(&call)
		return call, err
	}
	reader := multipart.NewReader(request.Body, params["boundary"])
	if part, err := reader.NextPart(); err != nil {
		return call, err
	} else if part.FormName() != "request" {
		return call, fmt.Errorf("unexpected metadata name %q", part.FormName())
	} else if err := json.NewDecoder(part).Decode(&call); err != nil {
		return call, err
	}
	call.Parts = make(map[string]observedInvokePart)
	for {
		part, err := reader.NextPart()
		if err == io.EOF {
			return call, nil
		}
		if err != nil {
			return call, err
		}
		_, disposition, err := mime.ParseMediaType(part.Header.Get("Content-Disposition"))
		if err != nil {
			return call, err
		}
		hash := sha256.New()
		size, err := io.Copy(hash, part)
		if err != nil {
			return call, err
		}
		if _, exists := call.Parts[part.FormName()]; exists {
			return call, fmt.Errorf("duplicate part %q", part.FormName())
		}
		call.Parts[part.FormName()] = observedInvokePart{
			disposition["filename"], part.Header.Get("Content-Type"), size, [32]byte(hash.Sum(nil)),
		}
	}
}

func startInvokeFixture(t *testing.T, suffix string, receive http.HandlerFunc) reviewedPackFixture {
	t.Helper()
	fixture := startReviewedPackFixtureWithInvoke(t, suffix, func() string {
		return `[{"namespace":"u1-sales","generationId":"gen-a","publicationVersion":"version-a","tracePersistencePolicy":"ONERROR","missionTimeout":"60s","priorGenerationsDrained":true}]`
	}, receive)
	return confirmInvokeFixturePublication(t, fixture)
}

func confirmInvokeFixturePublication(t *testing.T, fixture reviewedPackFixture) reviewedPackFixture {
	t.Helper()
	pack := stageArchive(t, fixture.namespace, "loomspan: {}\n")
	revision, _, err := (postgresStagingStore{db: fixture.db, packs: packStore{fixture.root}}).accept(fixture.ctx,
		Application{Namespace: fixture.namespace}, testissuer.OwnerEmail, sha256.Sum256(pack), pack)
	if err != nil {
		t.Fatal(err)
	}
	seedConfirmedPublication(t, fixture.db, fixture.namespace, revision.ID, "version-a")
	eventually(t, "eligible invocation namespace", func() bool { _, ok := fixture.backend.InvokeTarget(fixture.namespace); return ok })
	return fixture
}

func invokeMCPFixtureBearer(t *testing.T, fixture reviewedPackFixture, email string) string {
	t.Helper()
	claims := fixture.issuer.claims(email)
	claims["aud"] = "https://cloud.example.test/mcp"
	return signREST(t, fixture.issuer.key, claims)
}

func invokeHTTPBody(ctx context.Context, base, app, bearer, mediaType string, payload []byte) publishHTTPResult {
	request, err := http.NewRequestWithContext(ctx, http.MethodPost,
		base+createApplicationPath+"/"+app+"/invoke", bytes.NewReader(payload))
	if err != nil {
		return publishHTTPResult{err: err}
	}
	request.Header.Set("Authorization", bearer)
	request.Header.Set("Content-Type", mediaType)
	return readPublishHTTPResponse(http.DefaultClient.Do(request))
}

func readPublishHTTPResponse(response *http.Response, err error) publishHTTPResult {
	if err != nil {
		return publishHTTPResult{err: err}
	}
	defer response.Body.Close()
	body, err := io.ReadAll(response.Body)
	return publishHTTPResult{response.StatusCode, body, err}
}

func restInvokeMultipart(t *testing.T, metadata string, files []applicationclient.InvokeFile) (string, []byte) {
	t.Helper()
	var data bytes.Buffer
	multipartWriter := multipart.NewWriter(&data)
	write := func(disposition, contentType string, payload []byte) {
		t.Helper()
		part, err := multipartWriter.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {disposition}, "Content-Type": {contentType},
		})
		if err == nil {
			_, err = part.Write(payload)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	write(`form-data; name="request"`, "application/json", []byte(metadata))
	for i, file := range files {
		disposition := mime.FormatMediaType("form-data", map[string]string{"name": fmt.Sprintf("part-%02d", i+1), "filename": file.Filename})
		write(disposition, file.ContentType, file.Data)
	}
	if err := multipartWriter.Close(); err != nil {
		t.Fatal(err)
	}
	return multipartWriter.FormDataContentType(), data.Bytes()
}

func fixtureIssuedInvokeKey(t *testing.T, fixture reviewedPackFixture) (string, string) {
	t.Helper()
	manage := func(route, body string) publishHTTPResult {
		return membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPost, route, body)
	}
	integration := decodeIntegrationResponse[applicationIntegration](t, manage("/integrations", `{"name":"fixture backend"}`), 201)
	key := decodeIntegrationResponse[issuedIntegrationKey](t, manage("/integrations/"+integration.ID+"/keys", ""), 201)
	return "Bearer " + key.Secret, "loomspan-cloud-integration:" + integration.ID
}

func TestCloudMCPInvokeFilesIntegration(t *testing.T) {
	var dispatches atomic.Int32
	calls := make(chan observedInvoke, 12)
	fixture := startInvokeFixture(t, "invoke_mcp_files", func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		call, err := observeInvoke(request)
		if err != nil {
			t.Errorf("invalid engine request: %v", err)
		}
		calls <- call
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"result":"ok","sessionId":"fixture"}`)
	})
	session := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, testissuer.OwnerEmail))
	tools, err := session.Tools(fixture.ctx)
	if err != nil {
		t.Fatal(err)
	}
	schemas := make(map[string]string)
	for _, tool := range tools {
		schemas[tool.Name] = string(tool.InputSchema)
	}
	for _, name := range []string{"invoke_skill", "get_execution_views", "set_execution_views", "list_applications"} {
		if schemas[name] == "" {
			t.Fatalf("missing tool %s", name)
		}
	}
	for _, field := range []string{`"arguments":{"type":"object"}`, `"required":["filename","contentType","dataBase64","path"]`,
		`"required":["applicationId","skill","arguments"]`, `"files"`} {
		if !strings.Contains(schemas["invoke_skill"], field) {
			t.Fatalf("invoke_skill schema missing %s: %s", field, schemas["invoke_skill"])
		}
	}
	if !strings.Contains(schemas["set_execution_views"], `"required":["applicationId","executionViewsEnabled"]`) {
		t.Fatalf("invalid setter schema: %s", schemas["set_execution_views"])
	}
	file := applicationclient.InvokeFile{Filename: `docs/niño "final".bin`, ContentType: "application/octet-stream",
		Data: []byte{0, 1, 2, 127, 255}, Path: "/documents/0/media~1file~0original"}
	const ordinary = `{"precise":9007199254740993,"decimal":1.200e-15}`
	fileArguments := cloudInvokeFile{file.Filename, file.ContentType, base64.StdEncoding.EncodeToString(file.Data), file.Path}
	mcpCall := func(args any, wantError bool, expected ...string) mcptest.ToolResult {
		t.Helper()
		got, err := session.CallResult(fixture.ctx, "invoke_skill", args)
		if err != nil || got.IsError != wantError {
			t.Fatalf("MCP Invoke = %+v, %v", got, err)
		}
		for _, text := range expected {
			if !strings.Contains(got.Text+string(got.Structured), text) {
				t.Fatalf("MCP Invoke omitted %q: %+v", text, got)
			}
		}
		return got
	}
	arguments := cloudInvokeInput{cloudApplicationInput{fixture.namespace}, "echo", json.RawMessage(ordinary), []cloudInvokeFile{fileArguments}}
	metadata := `{"skill":"echo","input":` + ordinary + `,"files":[{"part":"part-01","path":` + strconv.Quote(file.Path) + `}]}`
	media, body := restInvokeMultipart(t, metadata, []applicationclient.InvokeFile{file})
	invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, fixture.owner, media, body).want(t, 200)
	mcpCall(arguments, false, "sessionId")
	rest, mcp := <-calls, <-calls
	if !reflect.DeepEqual(rest, mcp) || string(rest.Input) != ordinary || rest.Namespace != fixture.namespace ||
		rest.Caller.Issuer != "loomspan-cloud" || len(rest.Files) != 1 || rest.Files[0].Path != file.Path ||
		rest.Parts[rest.Files[0].Part] != (observedInvokePart{file.Filename, file.ContentType, int64(len(file.Data)), sha256.Sum256(file.Data)}) {
		t.Fatalf("REST and MCP engine inputs differ from requested inputs: REST %+v MCP %+v", rest, mcp)
	}
	media, body = restInvokeMultipart(t, `{"skill":"echo","input":`+ordinary+`}`, nil)
	invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, fixture.owner, media, body).want(t, 200)
	arguments.Files = nil
	mcpCall(arguments, false)
	metadataOnly, jsonOnly := <-calls, <-calls
	if !reflect.DeepEqual(metadataOnly, jsonOnly) || metadataOnly.Parts != nil || string(metadataOnly.Input) != ordinary {
		t.Fatalf("metadata-only multipart did not match ordinary JSON: %+v %+v", metadataOnly, jsonOnly)
	}
	key, issuer := fixtureIssuedInvokeKey(t, fixture)
	media, body = restInvokeMultipart(t, strings.Replace(metadata, ordinary, `{},"caller":{"subject":"file user","roles":["reviewer"]}`, 1),
		[]applicationclient.InvokeFile{file})
	invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, key, media, body).want(t, 200)
	integration := <-calls
	if string(integration.Input) != "{}" || integration.Caller.Issuer != issuer ||
		integration.Caller.Subject != "file user" || !reflect.DeepEqual(integration.Caller.Roles, []string{"reviewer"}) {
		t.Fatalf("integration Invoke identity was changed: %+v", integration.Caller)
	}
	for _, tc := range []struct {
		metadata string
		files    []string
	}{
		{`{"skill":"echo","input":{},"files":[{"part":"missing","path":"/a"}]}`, []string{"present"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","path":"/a"},{"part":"same","path":"/b"}]}`, []string{"same", "other"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","path":"/a"},{"part":"other","path":"/a"}]}`, []string{"same", "other"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","path":"/a~2"}]}`, []string{"same"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","path":"/a"}]}`, []string{"same", "same"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","path":"/a"}]}`, []string{"request"}},
		{`{"skill":"echo","input":{},"files":[{"part":"same","part":"other","path":"/a"}]}`, []string{"other"}},
	} {
		media, raw := rawInvokeMultipart(t, tc.metadata, tc.files...)
		invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, fixture.owner, media, raw).want(t, 400)
	}
	invalid64 := fileArguments
	invalid64.DataBase64 = "not-base64!"
	arguments.Files = []cloudInvokeFile{invalid64}
	mcpCall(arguments, true, "standard padded base64")
	invalidPointer := fileArguments
	invalidPointer.Path = "/bad~2pointer"
	arguments.Files = []cloudInvokeFile{invalidPointer}
	mcpCall(arguments, true, "distinct JSON Pointer")
	arguments.Files = []cloudInvokeFile{fileArguments, fileArguments}
	mcpCall(arguments, true, "distinct JSON Pointer")
	if dispatches.Load() != 5 {
		t.Fatalf("invalid invocation inputs reached the engine: dispatches %d", dispatches.Load())
	}
	if unexpected, err := mcptest.Connect(fixture.ctx, fixture.base+mcpPath, fixture.owner); err == nil {
		unexpected.Close()
		t.Fatal("REST bearer accepted by MCP")
	}
}

func TestCloudMCPInvokeFileLimitsIntegration(t *testing.T) {
	var dispatches atomic.Int32
	partCounts := make(chan int, 12)
	fixture := startInvokeFixture(t, "invoke_mcp_limits", func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		call, err := observeInvoke(request)
		if err != nil || len(call.Parts) != len(call.Files) {
			t.Errorf("invalid engine file invocation: %v", err)
		}
		partCounts <- len(call.Parts)
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"result":"accepted","sessionId":"fixture"}`)
	})
	session := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, testissuer.OwnerEmail))
	for _, tc := range []struct {
		name         string
		size, count  int
		limitMessage string
	}{
		{"twenty-five files including empty files", 0, invokeFileLimit, ""},
		{"twenty-six files", 0, invokeFileLimit + 1, "25 uploaded files"},
		{"exact complete multipart body", invokeBodyLimit, 1, ""},
		{"one over complete multipart body", invokeBodyLimit + 1, 1, "20,971,520 bytes"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := make([]applicationclient.InvokeFile, tc.count)
			mappings := make([]applicationclient.InvokeFileMapping, tc.count)
			for i := range files {
				path := fmt.Sprintf("/documents/%d", i)
				files[i] = applicationclient.InvokeFile{Path: path, Filename: "document.bin", ContentType: "application/octet-stream"}
				mappings[i] = applicationclient.InvokeFileMapping{Part: fmt.Sprintf("part-%02d", i+1), Path: path}
			}
			rawMappings, err := json.Marshal(mappings)
			if err != nil {
				t.Fatal(err)
			}
			metadata := `{"skill":"echo","input":{},"files":` + string(rawMappings) + "}"
			if tc.size != 0 {
				// net/multipart uses a 60-byte boundary. Independent REST part
				// IDs have the same width as the adapter's generated ones.
				_, empty := restInvokeMultipart(t, metadata, files)
				files[0].Data = bytes.Repeat([]byte{0x61}, tc.size-len(empty))
			}
			media, body := restInvokeMultipart(t, metadata, files)
			if tc.size != 0 && len(body) != tc.size {
				t.Fatalf("fixture generated %d bytes, want %d", len(body), tc.size)
			}
			before := dispatches.Load()
			rest := invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, fixture.owner, media, body)
			expect := 200
			if tc.limitMessage != "" {
				expect = 413
				rest.want(t, expect, tc.limitMessage, "The skill did not start.")
			} else {
				rest.want(t, expect)
			}
			arguments := cloudInvokeInput{
				cloudApplicationInput: cloudApplicationInput{fixture.namespace},
				Skill:                 "echo", Arguments: json.RawMessage("{}"), Files: make([]cloudInvokeFile, tc.count),
			}
			for i, file := range files {
				arguments.Files[i] = cloudInvokeFile{file.Filename, file.ContentType, base64.StdEncoding.EncodeToString(file.Data), file.Path}
			}
			if tc.size != 0 && len(arguments.Files[0].DataBase64) <= 2<<20 {
				t.Fatal("large fixture did not exceed the interim MCP HTTP gate")
			}
			mcp, err := session.CallResult(fixture.ctx, "invoke_skill", arguments)
			if err != nil || mcp.IsError != (expect != 200) {
				t.Fatalf("MCP boundary = %+v, %v", mcp, err)
			}
			if expect != 200 {
				if dispatches.Load() != before || !strings.Contains(mcp.Text, tc.limitMessage) ||
					!strings.Contains(mcp.Text, "The skill did not start.") || !strings.Contains(string(mcp.Structured), `"status":413`) {
					t.Fatalf("oversized requests reached engine or lost reason, got %+v", mcp)
				}
			} else if count := dispatches.Load() - before; count != 2 || <-partCounts != tc.count || <-partCounts != tc.count {
				t.Fatalf("allowed REST and MCP requests dispatched %d times", count)
			}
		})
	}
	tooLarge := cloudInvokeInput{cloudApplicationInput{fixture.namespace}, "echo", json.RawMessage("{}"),
		[]cloudInvokeFile{{"document.bin", "application/octet-stream", strings.Repeat("A", fullCloudMCPBodyLimit), "/document"}}}
	before := dispatches.Load()
	_, err := session.CallResult(fixture.ctx, "invoke_skill", tooLarge)
	if err == nil || dispatches.Load() != before {
		t.Fatal("encoded HTTP MCP requests over 32 MiB must fail before dispatch")
	}
}

func TestInvokeAssertionLimitsIntegration(t *testing.T) {
	type identity struct {
		issuer, subject string
		roles           []string
	}
	callers := make(chan identity, 8)
	var dispatches atomic.Int32
	fixture := startInvokeFixture(t, "invoke_assertion_limits", func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		got, err := observeInvoke(request)
		if err != nil {
			t.Errorf("invalid trusted engine identity: %v", err)
		}
		callers <- identity{got.Caller.Issuer, got.Caller.Subject, got.Caller.Roles}
		writer.Header().Set("Content-Type", "application/json")
		fmt.Fprint(writer, `{"result":"accepted","sessionId":"fixture"}`)
	})
	key, integrationIssuer := fixtureIssuedInvokeKey(t, fixture)
	const email = "invoke-fixture@example.test"
	manage := func(route, body string) {
		membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, route, body).want(t, 204)
	}
	manage("/members", memberBody(email, CallerRole))
	manage("/skill-roles", skillRoleNameBody("reviewer"))
	manage("/skill-role-grants", skillRoleGrantBody(email, "reviewer"))
	for _, multipart := range []bool{false, true} {
		makePayload := func(subject string) (string, []byte) {
			metadata := `{"skill":"echo","input":{},"caller":{"subject":"` + subject + `","roles":["backend-role"]}`
			if !multipart {
				return "application/json", []byte(metadata + "}")
			}
			return restInvokeMultipart(t, metadata+`,"files":[{"part":"part-01","path":"/attachment"}]}`,
				[]applicationclient.InvokeFile{{Filename: "x", ContentType: "application/octet-stream", Data: []byte("abc")}})
		}
		_, overhead := makePayload("")
		subject := strings.Repeat("x", invokeBodyLimit-len(overhead))
		media, exact := makePayload(subject)
		overMedia, oversized := makePayload(subject + "x")
		if len(exact) != invokeBodyLimit || len(oversized) != invokeBodyLimit+1 {
			t.Fatal("could not create independently sized request envelopes")
		}
		tests := []struct {
			bearer string
			want   identity
		}{
			{key, identity{integrationIssuer, subject, []string{"backend-role"}}},
			{fixture.issuer.bearer(t, " Invoke-FIXTURE@Example.test "), identity{"loomspan-cloud", email, []string{"reviewer"}}},
		}
		for _, test := range tests {
			before := dispatches.Load()
			invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, test.bearer, media, exact).want(t, 200)
			if got := <-callers; !reflect.DeepEqual(got, test.want) {
				t.Fatal("admitted identity did not match trusted source")
			}
			invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, test.bearer, overMedia, oversized).
				want(t, 413, "20,971,520 bytes", "The skill did not start.")
			if dispatches.Load() != before+1 {
				t.Fatal("an oversized invocation reached the engine")
			}
		}
	}
}

func TestCloudInvokeExecutionViewsIntegration(t *testing.T) {
	var dispatches atomic.Int32
	engineModes := make(chan string, 32)
	finish := make(chan struct{})
	fixture := startInvokeFixture(t, "invoke_execution_views", func(writer http.ResponseWriter, request *http.Request) {
		dispatches.Add(1)
		call, err := observeInvoke(request)
		if err != nil || call.Caller.Issuer != "loomspan-cloud" || call.Namespace != "u1-sales" {
			t.Errorf("engine request metadata untrusted: %+v, %v", call, err)
		}
		engineModes <- call.ExecutionView
		var args struct{ Case string }
		if err := json.Unmarshal(call.Input, &args); err != nil {
			t.Error(err)
		}
		writer.Header().Set("Content-Type", "application/json")
		switch args.Case {
		case "wait":
			if !waitSignal(request.Context(), finish) {
				return
			}
			fallthrough
		case "success":
			fmt.Fprint(writer, `{"result":"  {\"é\":1}\n","sessionId":"root","executionView":{"events":[1]},"debug":"unexpected success debug","diagnosis":{"extra":true}}`)
		case "started":
			writer.WriteHeader(500)
			fmt.Fprint(writer, `{"message":"  Échec  ","sessionId":"failure-root","issues":[],"executionView":{"events":[1]},"debug":"complete stack","diagnosis":{"test":true}}`)
		case "early":
			writer.WriteHeader(400)
			fmt.Fprint(writer, `{"message":"early","issues":[{"field":"document"}],"debug":"early stack","diagnosis":{"test":true}}`)
		case "missing":
			fmt.Fprint(writer, `{"result":"","sessionId":"root","executionView":null}`)
		case "unavailable":
			writer.WriteHeader(503)
			fmt.Fprint(writer, `{"message":"Shutting down the engine.  ","debug":"shutdown stack","diagnosis":{}}`)
		case "partial503":
			writer.Header().Set("Content-Length", "100")
			writer.WriteHeader(503)
			fmt.Fprint(writer, `{"message":"body cut short"}`)
		case "lost":
			conn, _, err := writer.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
			} else {
				conn.Close()
			}
		case "precise-success":
			fmt.Fprint(writer, `{"result":"precise","sessionId":"root","executionView":{"count":9007199254740993}}`)
		case "precise-failure":
			writer.WriteHeader(500)
			fmt.Fprint(writer, `{"message":"precise","diagnosis":{"count":9007199254740993}}`)
		default:
			t.Errorf("unknown invocation case %q", args.Case)
			writer.WriteHeader(500)
		}
	})
	const managerEmail = "invoke-manager@example.test"
	const callerEmail = "invoke-caller@example.test"
	const path = "/settings/execution-views"
	manageREST := func(bearer, method, body string) publishHTTPResult {
		return membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, bearer, method, path, body)
	}
	for _, grant := range []struct {
		email string
		role  ApplicationRole
	}{{managerEmail, ManagerRole}, {callerEmail, CallerRole}} {
		membershipCall(t, fixture.ctx, fixture.base, fixture.namespace, fixture.owner, http.MethodPut, "/members", memberBody(grant.email, grant.role)).want(t, 204)
	}
	managerREST := fixture.issuer.bearer(t, managerEmail)
	callerREST := fixture.issuer.bearer(t, callerEmail)
	managerMCP := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, managerEmail))
	callerMCP := cloudMCPSession(t, fixture.base, invokeMCPFixtureBearer(t, fixture, callerEmail))
	tool := func(session *mcptest.Session, name string, args any, failure bool) mcptest.ToolResult {
		t.Helper()
		got, err := session.CallResult(fixture.ctx, name, args)
		if err != nil || got.IsError != failure {
			t.Fatalf("%s tool error = %+v, %v", name, got, err)
		}
		return got
	}
	checkSetting := func(want bool) {
		t.Helper()
		encoded := fmt.Sprintf(`{"executionViewsEnabled":%t}`, want)
		manageREST(managerREST, http.MethodGet, "").want(t, 200, encoded)
		if got := tool(managerMCP, "get_execution_views", cloudApplicationInput{fixture.namespace}, false); string(got.Structured) != encoded {
			t.Fatalf("unexpected execution views setting: %+v", got)
		}
	}
	checkSetting(false)
	manageREST(callerREST, http.MethodGet, "").want(t, 403)
	manageREST(callerREST, http.MethodPut, `{"executionViewsEnabled":true}`).want(t, 403)
	tool(callerMCP, "get_execution_views", cloudApplicationInput{fixture.namespace}, true)
	tool(callerMCP, "set_execution_views", cloudExecutionViewsInput{cloudApplicationInput{fixture.namespace}, true}, true)
	for _, invalid := range []string{`{}`, `{"executionViewsEnabled":null}`, `{"executionViewsEnabled":"true"}`} {
		manageREST(managerREST, http.MethodPut, invalid).want(t, 400)
	}
	tool(managerMCP, "set_execution_views", cloudApplicationInput{fixture.namespace}, true)
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)

	for _, enabled := range []bool{false, true} {
		if enabled {
			manageREST(managerREST, http.MethodPut, `{"executionViewsEnabled":true}`).want(t, 204)
			checkSetting(true)
		}
		for _, tc := range []struct {
			name, valueField, value, session, issues string
			status                                   int
			view, debug, diagnosis                   string
		}{
			{"success", "result", `"  {\"é\":1}\n"`, `"root"`, "", 200, `{"events":[1]}`, "", ""},
			{"started", "message", `"  Échec  "`, `"failure-root"`, "[]", 500, `{"events":[1]}`, `"complete stack"`, `{"test":true}`},
			{"early", "message", `"early"`, "", `[{"field":"document"}]`, 400, "null", `"early stack"`, `{"test":true}`},
			{"missing", "result", `""`, `"root"`, "", 200, "null", "", ""},
			{"unavailable", "message", `"Shutting down the engine.  "`, "", "", 503, "null", `"shutdown stack"`, "{}"},
			{"partial503", "message", `"The engine rejected the request before execution."`, "", "", 503, "null", "", ""},
			{"lost", "message", `"The skill may have run. Retrying could repeat side effects."`, "", "", 502, "", "", ""},
		} {
			run := func(raw []byte) {
				t.Helper()
				var got map[string]json.RawMessage
				if err := json.Unmarshal(raw, &got); err != nil {
					t.Fatal(err)
				}
				if string(got[tc.valueField]) != tc.value || string(got["sessionId"]) != tc.session || string(got["issues"]) != tc.issues {
					t.Fatalf("%s outcome changed: %s", tc.name, raw)
				}
				view, debug, diagnosis := "", "", ""
				if enabled {
					view, debug, diagnosis = tc.view, tc.debug, tc.diagnosis
				}
				if string(got["executionView"]) != view || string(got["debug"]) != debug || string(got["diagnosis"]) != diagnosis {
					t.Fatalf("%s visibility changed (enabled %t): %s", tc.name, enabled, raw)
				}
				if tc.status == 503 && string(got["reason"]) != `"engine_rejected"` || tc.name == "lost" && string(got["outcome"]) != `"unknown"` {
					t.Fatalf("%s disposition changed: %s", tc.name, raw)
				}
				mode := ""
				if enabled {
					mode = "always"
				}
				if got := <-engineModes; got != mode {
					t.Fatalf("engine execution view mode = %q, want %q", got, mode)
				}
			}
			before := dispatches.Load()
			payload := fmt.Sprintf(`{"skill":"echo","input":{"case":%q},"namespace":"other","executionView":"caller override"}`, tc.name)
			rest := invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, callerREST, "application/json", []byte(payload))
			rest.want(t, tc.status)
			run(rest.body)
			mcp := tool(callerMCP, "invoke_skill", cloudInvokeInput{
				cloudApplicationInput: cloudApplicationInput{fixture.namespace}, Skill: "echo",
				Arguments: json.RawMessage(fmt.Sprintf(`{"case":%q}`, tc.name)),
			}, tc.status != 200)
			if tc.status != 200 && !strings.Contains(string(mcp.Structured), fmt.Sprintf(`"status":%d`, tc.status)) {
				t.Fatalf("MCP failure lost engine status: %+v", mcp)
			}
			run(mcp.Structured)
			if dispatches.Load() != before+2 {
				t.Fatal("an invocation was retried or skipped")
			}
		}
	}
	// Keep one request active while switching the option through MCP.
	active := make(chan publishHTTPResult, 1)
	go func() {
		active <- invokeHTTPBody(fixture.ctx, fixture.base, fixture.namespace, callerREST, "application/json",
			[]byte(`{"skill":"echo","input":{"case":"wait"}}`))
	}()
	select {
	case mode := <-engineModes:
		if mode != "always" {
			t.Fatal("running call missed admitted view setting")
		}
	case <-fixture.ctx.Done():
		t.Fatal("waiting invocation did not reach the engine")
	}
	tool(managerMCP, "set_execution_views", cloudExecutionViewsInput{cloudApplicationInput{fixture.namespace}, false}, false)
	close(finish)
	(<-active).want(t, 200, `"executionView":{"events":[1]}`)
	checkSetting(false)
	next := tool(callerMCP, "invoke_skill", cloudInvokeInput{
		cloudApplicationInput: cloudApplicationInput{fixture.namespace}, Skill: "echo", Arguments: json.RawMessage(`{"case":"success"}`),
	}, false)
	if strings.Contains(string(next.Structured), "executionView") || <-engineModes != "" {
		t.Fatalf("new invocation did not use the updated setting: %+v", next)
	}
	assertCount(t, fixture.db, "SELECT count(*) FROM cloud_publication_requests", 1)

	// Inspect the raw response so a client decoder cannot hide a float64
	// coercion of an exact integer in the engine's diagnostic JSON.
	manageREST(managerREST, http.MethodPut, `{"executionViewsEnabled":true}`).want(t, 204)
	mcpBearer := invokeMCPFixtureBearer(t, fixture, callerEmail)
	for _, operation := range []struct{ name, field string }{
		{"precise-success", "executionView"}, {"precise-failure", "diagnosis"},
	} {
		payload := fmt.Sprintf(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"invoke_skill","arguments":{"applicationId":%q,"skill":"echo","arguments":{"case":%q}}}}`,
			fixture.namespace, operation.name)
		request, err := http.NewRequestWithContext(fixture.ctx, http.MethodPost, fixture.base+mcpPath, strings.NewReader(payload))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Accept", "application/json, text/event-stream")
		request.Header.Set("Authorization", mcpBearer)
		request.Header.Set("Content-Type", "application/json")
		result := readPublishHTTPResponse(http.DefaultClient.Do(request))
		result.want(t, 200)
		var rpc struct {
			Result struct{ StructuredContent map[string]json.RawMessage }
		}
		if err := json.Unmarshal(result.body, &rpc); err != nil ||
			string(rpc.Result.StructuredContent[operation.field]) != `{"count":9007199254740993}` {
			t.Fatalf("exact diagnostic JSON did not reach the MCP HTTP response: %s", result.body)
		}
		if mode := <-engineModes; mode != "always" {
			t.Fatalf("fixture expected enabled views, got %q", mode)
		}
	}

	before := dispatches.Load()
	for _, tc := range []struct {
		change, reason string
		status         int
	}{
		{"requests_enabled=false", "requests_disabled", 503},
		{"requests_enabled=true, lifecycle_state='Deleting'", "Deleting", 409},
		{"lifecycle_state='Active', current_publication_request_id=NULL", "not_yet_published", 409},
	} {
		sqlExec(t, fixture.db, "UPDATE cloud_applications SET "+tc.change+" WHERE namespace=$1", fixture.namespace)
		denied := tool(callerMCP, "invoke_skill", cloudInvokeInput{
			cloudApplicationInput: cloudApplicationInput{fixture.namespace}, Skill: "echo", Arguments: json.RawMessage(`{"case":"success"}`),
		}, true)
		if !strings.Contains(string(denied.Structured), fmt.Sprintf(`"status":%d`, tc.status)) ||
			!strings.Contains(string(denied.Structured), fmt.Sprintf(`"reason":%q`, tc.reason)) || dispatches.Load() != before {
			t.Fatalf("invalid lifecycle approached engine or changed outcome: %+v", denied)
		}
	}
}
