package cloudbackend

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/loomspan/loomspan-cloud/platform/internal/testissuer"
)

func TestPromotionREST(t *testing.T) {
	backend := New()
	issuer := newRESTIssuer(t)
	app := &applicationSpy{app: Application{Namespace: stageNamespace, State: ApplicationActive}}
	owner := issuer.bearer(t, testissuer.OwnerEmail)
	const valid = `{"sourceApplicationId":"u2-source","publicationVersion":"A"}`
	post := func(bearer, body, media string, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := createRequest(http.MethodPost, createApplicationPath+"/"+stageNamespace+"/promotions", bearer, body)
		request.Header.Set("Content-Type", media)
		response := httptest.NewRecorder()
		backend.servingHandler().ServeHTTP(response, request)
		assertMessage(t, response.Code, response.Header().Get("Content-Type"), response.Body.Bytes(), status)
		if response.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("promotion response lacks no-store")
		}
		return response
	}
	post(owner, valid, "application/json", 503)
	routeRuntime(backend, issuer, app)
	post("", valid, "application/json", 401)
	claims := issuer.claims(testissuer.OwnerEmail)
	claims["aud"] = fixtureCloudOrigin + mcpPath
	post(signREST(t, issuer.key, claims), valid, "application/json", 401)
	post(issuer.bearer(t, fixtureCallerEmail), valid, "application/json", 404)
	app.lookupErr = errors.New("fixture application lookup unavailable")
	post(owner, valid, "application/json", 503)
	app.lookupErr = nil
	app.app.State = ApplicationDeleting
	if response := post(owner, valid, "application/json", 409); !strings.Contains(response.Body.String(), `"reason":"Deleting"`) {
		t.Fatalf("invalid deleting response: %s", response.Body)
	}
	app.app.State = ApplicationActive
	post(owner, valid, "application/zip", 400)
	for _, body := range []string{
		`{}`, `null`, `[]`, `{"publicationVersion":"A"}`, `{"sourceApplicationId":"u2-source"}`,
		`{"sourceApplicationId":4,"publicationVersion":"A"}`, `{"sourceApplicationId":"u2-source","publicationVersion":4}`,
		`{"sourceApplicationId":" ","publicationVersion":"A"}`, `{"sourceApplicationId":"u2-source","publicationVersion":" "}`,
		valid + ` {}`, valid + strings.Repeat(" ", publicationBodyLimit),
	} {
		post(owner, body, "application/json", 400)
	}
}
