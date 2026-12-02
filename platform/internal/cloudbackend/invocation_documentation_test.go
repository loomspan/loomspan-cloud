package cloudbackend

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/applicationclient"
)

func TestInvocationDocumentationRESTRequiresSignedUser(t *testing.T) {
	backend, issuer, store := New(), newRESTIssuer(t), &applicationSpy{}
	path := createApplicationPath + "/fixture" + applicationDocumentationSuffix
	startup := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(startup, httptest.NewRequest(http.MethodGet, path, nil))
	if startup.Code != http.StatusServiceUnavailable || startup.Header().Get("Content-Type") != "application/json" ||
		!strings.Contains(startup.Body.String(), "Cloud is starting. Retry the request.") {
		t.Fatalf("documentation startup response: %d %s", startup.Code, startup.Body)
	}
	routeRuntime(backend, issuer, store)
	response := httptest.NewRecorder()
	backend.servingHandler().ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusUnauthorized || response.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatalf("documentation required no signed user challenge: %d %s", response.Code, response.Body)
	}
	if issuer.fetches.Load() != 0 || store.lookups != 0 {
		t.Fatal("unauthenticated documentation request reached the issuer or application store")
	}
}

func TestInvocationDocumentationOpenAPI(t *testing.T) {
	peer := newCatalogTestPeer(t, nil)
	peer.publish("sales", jvmOne, "P7", "generation-A")
	catalog, err := applicationclient.DecodeNamespaceCatalog(peer.state.Load().body, "sales")
	if err != nil {
		t.Fatal(err)
	}
	document := invocationOpenAPI("sales", catalog)
	path := createApplicationPath + "/sales/invoke"
	if document.OpenAPI != "3.1.0" || document.Info["version"] != "1" ||
		document.PublicationVersion == nil || *document.PublicationVersion != "P7" ||
		len(document.Paths) != 1 || len(document.Paths[path]) != 1 {
		t.Fatalf("invalid versioned invocation document: %+v", document)
	}
	post := document.Paths[path]["post"].(openAPIObject)
	if body, err := json.Marshal(document); err != nil ||
		!strings.Contains(string(body), `"securitySchemes":{"cloudBearer":{"scheme":"bearer","type":"http"}}`) ||
		!strings.Contains(string(body), `"security":[{"cloudBearer":[]}]`) {
		t.Fatalf("Invoke documentation omits the HTTP bearer requirement: %s, %v", body, err)
	}
	media := post["requestBody"].(openAPIObject)["content"].(openAPIObject)
	variants := media["application/json"].(openAPIObject)["schema"].(openAPIObject)["oneOf"].([]openAPIObject)
	if len(variants) != 2 {
		t.Fatalf("got %d variants", len(variants))
	}
	for i, entry := range catalog.Entries {
		variant := variants[i]
		props := variant["properties"].(openAPIObject)
		if props["skill"].(openAPIObject)["const"] != entry.LocalName ||
			!reflect.DeepEqual(variant["required"], []string{"skill", "input"}) ||
			variant["description"] != entry.Description ||
			!reflect.DeepEqual(variant["x-loomspan-access-policy"], entry.AccessPolicy) ||
			!reflect.DeepEqual(props["input"], entry.InputSchema) {
			t.Fatalf("variant does not describe %q: %+v", entry.LocalName, variant)
		}
	}
	if !reflect.DeepEqual(variants[0]["x-loomspan-output-schema"], catalog.Entries[0].OutputSchema) ||
		variants[1]["x-loomspan-output-schema"] != nil {
		t.Fatal("unexpected output-schema metadata")
	}
	multipart := media["multipart/form-data"].(openAPIObject)
	schema := multipart["schema"].(openAPIObject)
	parts := schema["properties"].(openAPIObject)
	fields := parts["request"].(openAPIObject)["properties"].(openAPIObject)
	files := fields["files"].(openAPIObject)
	if !reflect.DeepEqual(schema["required"], []string{"request"}) ||
		multipart["encoding"].(openAPIObject)["request"].(openAPIObject)["contentType"] != "application/json" ||
		schema["additionalProperties"].(openAPIObject)["format"] != "binary" ||
		files["maxItems"] != 25 || fields["caller"] == nil ||
		!strings.Contains(schema["description"].(string), "20,971,520") {
		t.Fatalf("multipart request contract is incomplete: %+v", multipart)
	}
	response := post["responses"].(openAPIObject)["200"].(openAPIObject)["content"].(openAPIObject)["application/json"].(openAPIObject)["schema"].(openAPIObject)
	if response["properties"].(openAPIObject)["result"].(openAPIObject)["type"] != "string" {
		t.Fatal("ordinary invocation result is not a string")
	}
	for _, published := range []bool{false, true} {
		emptyCatalog := applicationclient.NamespaceCatalog{}
		description := "This application has no published skills yet."
		if published {
			emptyCatalog.PublicationVersion = catalog.PublicationVersion
			description = "This publication has no callable skills."
		}
		body, err := json.Marshal(invocationOpenAPI("sales", emptyCatalog))
		if err != nil || !strings.Contains(string(body), `"paths":{}`) ||
			!strings.Contains(string(body), description) ||
			strings.Contains(string(body), `"x-loomspan-publication-version"`) != published {
			t.Fatalf("unexpected empty document: %s, %v", body, err)
		}
	}
}
