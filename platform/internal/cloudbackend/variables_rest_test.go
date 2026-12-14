package cloudbackend

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"sort"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestApplicationVariablesREST(t *testing.T) {
	issuer := newRESTIssuer(t)
	backend := New()
	path := createApplicationPath + "/" + stageNamespace + "/variables"
	applications := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	other := issuer.bearer(t, "other@example.test")
	send := func(method, target, actor, body string, streamed bool, want int) string {
		t.Helper()
		request := httptest.NewRequest(method, target, strings.NewReader(body))
		request.Header.Set("Authorization", actor)
		request.Header.Set("Content-Type", "application/json")
		if streamed {
			request.ContentLength = -1
		}
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, request)
		if want == 200 || want == 204 {
			if response.Code != want || want == 204 && response.Body.Len() != 0 {
				t.Fatalf("%s variable route status = %d, want %d with expected body shape", method, response.Code, want)
			}
		} else if want == 409 {
			if response.Code != want || !strings.Contains(response.Body.String(), `"reason":"Deleting"`) {
				t.Fatal("deleting variable request must return the Deleting conflict")
			}
		} else {
			assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), want)
		}
		return response.Body.String()
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		send(method, path, owner, "", false, 503)
	}
	state := routeRuntime(backend, issuer, applications)
	variables := fixtureVariableSettings{}
	state.variables = variables
	if body := send("GET", path, owner, "", false, 200); body != "{\"variables\":[]}\n" {
		t.Fatal("list must use an empty array")
	}
	for _, method := range []string{"GET", "PUT", "DELETE"} {
		send(method, path, "", "", false, 401)
		send(method, path, tamperSignature(t, owner), "", false, 401)
		send(method, path, other, "", false, 404)
		applications.lookupErr = errors.New("fixture")
		send(method, path, owner, "", false, 503)
		applications.lookupErr = nil
	}
	applications.app.State = ApplicationDeleting
	send("PUT", path, owner, `{"name":"A","value":"blocked"}`, false, 409)
	send("DELETE", path+"?name=A", owner, "", false, 409)
	applications.app.State = ApplicationActive
	if len(variables) != 0 {
		t.Fatal("denied writes mutated settings")
	}
	edit := func(name, value string) string {
		t.Helper()
		data, err := json.Marshal(map[string]string{"name": name, "value": value})
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	for _, name := range []string{strings.Repeat("x", 256), strings.Repeat("é", 128), "x+y z", "A\x00B", "a", "A"} {
		send("PUT", path, owner, edit(name, " exact \t"), false, 204)
		if variables[name] != " exact \t" {
			t.Fatal("accepted string changed")
		}
	}
	for _, name := range []string{"", "A ", " A", strings.Repeat("x", 257), strings.Repeat("é", 128) + "x"} {
		send("PUT", path, owner, edit(name, "bad"), false, 400)
	}
	for _, body := range []string{`{"name":"A","value":1}`, `{"name":"A","value":null}`, `{"name":null,"value":"x"}`,
		`{"name":"A"}`, `{"value":"x"}`, `{"name":"A","value":"x"} {}`, "{", edit("A", " \t\n"), edit("A", ""),
		`{"name":"A","value":"\uD800"}`, `{"name":"A","value":"\udc00"}`, `{"name":"A","value":"\uD800\uD800"}`,
		`{"name":"\uD800","value":"x"}`} {
		send("PUT", path, owner, body, false, 400)
	}
	send("PUT", path, owner, `{"name":"x+y z","value":"\uD83D\uDE00\uFFFD\\uD800"}`, false, 204)
	if variables["x+y z"] != "😀�\\uD800" {
		t.Fatal("valid Unicode and literal escape text must be preserved")
	}
	media := httptest.NewRequest("PUT", path, strings.NewReader(edit("A", "bad")))
	media.Header.Set("Authorization", owner)
	media.Header.Set("Content-Type", "text/plain")
	rejected := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(rejected, media)
	if rejected.Code != http.StatusBadRequest || variables["A"] != " exact \t" {
		t.Fatal("invalid edit changed the previous value")
	}
	template := edit("budget", "")
	exact := edit("budget", strings.Repeat("z", variableEditBodyLimit-len(template)))
	for _, streamed := range []bool{false, true} {
		send("PUT", path, owner, exact, streamed, 204)
		send("PUT", path, owner, exact+" ", streamed, 413)
		send("PUT", path, owner, strings.Repeat("{", variableEditBodyLimit+1), streamed, 413)
	}
	if len(variables["budget"]) != variableEditBodyLimit-len(template) {
		t.Fatal("invalid oversized edit changed the previous value")
	}
	for _, query := range []string{"", "?name", "?name=A&name=a", "?name=%", "?other=A", "?name=A&other=x"} {
		send("DELETE", path+query, owner, "", false, 400)
	}
	send("DELETE", path+"?name="+url.QueryEscape("x+y z"), owner, "", false, 204)
	send("DELETE", path+"?name="+url.QueryEscape("x+y z"), owner, "", false, 204)
	body := send("GET", path, owner, "", false, 200)
	if !strings.Contains(body, `{"name":"A","configured":true}`) || strings.Contains(body, `"value"`) ||
		strings.Contains(body, "x+y z") || len(variables) != 6 {
		t.Fatal("list response did not preserve the configurations-only schema")
	}
	// A companion sees exactly the status returned to the browser after REST edits.
	state.setPublicOrigin(fixtureCloudOrigin)
	server := httptest.NewServer(backend.servingHandler())
	t.Cleanup(server.Close)
	fixture := reviewedPackFixture{ctx: t.Context(), base: server.URL, issuer: issuer}
	session := fixtureMCP(t, fixture, testissuer.OwnerEmail)
	list := mcpTool(t, fixture, session, "list_variables", mcpArgs{"applicationId": stageNamespace})
	var browser map[string]any
	companion := mcpDecode[map[string]any](t, list)
	if json.Unmarshal([]byte(body), &browser) != nil || !reflect.DeepEqual(companion, browser) {
		t.Fatal("MCP and REST variable listings differ")
	}
}

type fixtureVariableSettings map[string]string

func (store fixtureVariableSettings) configuredNames(context.Context, string) ([]string, error) {
	names := make([]string, 0, len(store))
	for name := range store {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, nil
}

func (store fixtureVariableSettings) set(_ context.Context, _ Application, _, name, value string) error {
	store[name] = value
	return nil
}

func (store fixtureVariableSettings) remove(_ context.Context, _ Application, _, name string) error {
	delete(store, name)
	return nil
}

func (store fixtureVariableSettings) readValues(_ context.Context, _ string, names []string) (map[string]string, error) {
	result := map[string]string{}
	for _, name := range names {
		if value, found := store[name]; found {
			result[name] = value
		}
	}
	return result, nil
}
