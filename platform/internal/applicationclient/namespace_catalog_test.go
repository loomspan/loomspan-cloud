package applicationclient

import (
	"bytes"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const namespaceCatalogFixtureInstance = "11111111-1111-4111-8111-111111111111"

func readNamespaceCatalogFixture(t *testing.T) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", ".framework-inputs", "loomspan-console-fixtures", "application-rest", "namespace-catalog.json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestClientReadsNamespaceCatalogFixture(t *testing.T) {
	fixture := readNamespaceCatalogFixture(t)
	for _, test := range []struct {
		name, instance string
		body           []byte
		valid          bool
	}{
		{"exact fixture", namespaceCatalogFixtureInstance, fixture, true},
		{"another JVM header", "22222222-2222-4222-8222-222222222222", fixture, false},
		{"another namespace", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte(`"namespace":"fixture"`), []byte(`"namespace":"foreign"`), 1), false},
		{"foreign entry", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte("fixture:leaf"), []byte("foreign:leaf"), 1), false},
		{"duplicate entry", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte("fixture:model"), []byte("fixture:leaf"), 1), false},
		{"missing version", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte(`"publicationVersion":null,`), nil, 1), false},
		{"malformed input", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte(`{\"type\":\"object\"`), []byte(`[{\"type\":\"object\"`), 1), false},
		{"malformed policy", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte("UNRESTRICTED"), []byte("UNKNOWN"), 1), false},
		{"non-string policy role", namespaceCatalogFixtureInstance, bytes.Replace(fixture, []byte(`"SALES"`), []byte("null"), 1), false},
		{"truncated", namespaceCatalogFixtureInstance, fixture[:len(fixture)-4], false},
	} {
		t.Run(test.name, func(t *testing.T) {
			key := strings.Repeat("k", 32)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.Method != http.MethodGet || r.URL.RequestURI() != "/_loomspan/observability/v1/namespaces/fixture/catalog" ||
					!reflect.DeepEqual(r.Header.Values(APIKeyHeader), []string{key}) {
					t.Errorf("unexpected catalog read %s %s", r.Method, r.URL.RequestURI())
				}
				w.Header().Set(InstanceIDHeader, test.instance)
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write(test.body)
			}))
			t.Cleanup(server.Close)
			address, _ := NormalizeAddress(server.URL)
			client, err := New(address, testPolicy(), "locked")
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			catalog, stored, err := client.NamespaceCatalog(t.Context(), testCredential(key), "fixture")
			if !test.valid {
				var failure *Failure
				if !errors.As(err, &failure) || failure.Kind != FailureProtocol {
					t.Fatalf("invalid catalog result: %v", err)
				}
				return
			}
			if err != nil || !bytes.Equal(stored, fixture) || catalog.Namespace != "fixture" ||
				catalog.InstanceID != namespaceCatalogFixtureInstance || catalog.GenerationID != "generation-fixture" ||
				catalog.PublicationVersion != nil || len(catalog.Entries) != 2 {
				t.Fatalf("unexpected catalog: %+v, %v", catalog, err)
			}
			leaf, model := catalog.Entries[0], catalog.Entries[1]
			if leaf.LocalName != "leaf" || leaf.Description != "Exact description ☃" ||
				!strings.Contains(string(leaf.InputSchema), `"value"`) || !strings.Contains(string(leaf.OutputSchema), `"result"`) ||
				!reflect.DeepEqual(leaf.AccessPolicy.AllOf, []NamespaceCatalogAccessClause{
					{Kind: "ROLES", Roles: []string{"SALES", "SUPPORT"}}, {Kind: "ROLES", Roles: []string{"DATABASE_WRITE"}},
				}) || model.LocalName != "model" || model.OutputSchema != nil ||
				!reflect.DeepEqual(model.AccessPolicy.AllOf, []NamespaceCatalogAccessClause{{Kind: "UNRESTRICTED", Roles: []string{}}}) {
				t.Fatalf("catalog entries did not preserve metadata: %+v", catalog.Entries)
			}
		})
	}
}

func TestNamespaceCatalogPreservesExactPublicationLabels(t *testing.T) {
	fixture := readNamespaceCatalogFixture(t)
	for _, label := range []string{"", " \t\n", "<P7>\"☃"} {
		value, err := json.Marshal(label)
		if err != nil {
			t.Fatal(err)
		}
		body := bytes.Replace(fixture, []byte(`"publicationVersion":null`), append([]byte(`"publicationVersion":`), value...), 1)
		catalog, err := DecodeNamespaceCatalog(body, "fixture")
		if err != nil || catalog.PublicationVersion == nil || *catalog.PublicationVersion != label {
			t.Fatalf("publication label %q did not round trip: %+v, %v", label, catalog, err)
		}
	}
}

func TestNamespaceCatalogEmptyVersusAbsent(t *testing.T) {
	for _, state := range []struct {
		name   string
		status int
		body   string
	}{
		{"empty", 200, `{"namespace":"fixture","instanceId":"11111111-1111-4111-8111-111111111111","generationId":"empty","publicationVersion":"P1","entries":[]}`},
		{"absent", 404, `{"status":404,"code":"NOT_FOUND","message":"No active generation"}`},
	} {
		t.Run(state.name, func(t *testing.T) {
			peer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.Header().Set(InstanceIDHeader, namespaceCatalogFixtureInstance)
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(state.status)
				_, _ = w.Write([]byte(state.body))
			}))
			t.Cleanup(peer.Close)
			address, _ := NormalizeAddress(peer.URL)
			client, err := New(address, testPolicy(), "locked")
			if err != nil {
				t.Fatal(err)
			}
			defer client.Close()
			catalog, _, err := client.NamespaceCatalog(t.Context(), testCredential(strings.Repeat("k", 32)), "fixture")
			if state.status == 200 {
				if err != nil || catalog.Entries == nil || len(catalog.Entries) != 0 || catalog.PublicationVersion == nil ||
					*catalog.PublicationVersion != "P1" {
					t.Fatalf("empty active catalog: %+v, %v", catalog, err)
				}
			} else {
				var failure *Failure
				if !errors.As(err, &failure) || failure.Kind != FailureNotFound {
					t.Fatalf("catalog absence: %v", err)
				}
			}
		})
	}
}
