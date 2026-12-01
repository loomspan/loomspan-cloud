package cloudbackend

import (
	"bytes"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"
)

type issuerOAuthFixture struct {
	t                               *testing.T
	client                          *http.Client
	issuer, site, origin, publicKey string
}

func (fixture issuerOAuthFixture) request(method, endpoint string, body io.Reader, contentType, token string) *http.Response {
	fixture.t.Helper()
	request, err := http.NewRequestWithContext(fixture.t.Context(), method, endpoint, body)
	if err != nil {
		fixture.t.Fatal("build issuer fixture request")
	}
	if contentType != "" {
		request.Header.Set("Content-Type", contentType)
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
		request.Header.Set("Origin", fixture.site)
	}
	request.Header.Set("apikey", fixture.publicKey)
	response, err := fixture.client.Do(request)
	if err != nil {
		fixture.t.Fatal("issuer fixture request was unavailable")
	}
	fixture.t.Cleanup(func() { _ = response.Body.Close() })
	return response
}

func issuerFixtureDecode(t *testing.T, response *http.Response, out any) {
	t.Helper()
	defer response.Body.Close()
	if response.StatusCode < 200 || response.StatusCode > 299 {
		t.Fatalf("issuer fixture request returned HTTP %d", response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, 1<<20)).Decode(out); err != nil {
		t.Fatal("issuer fixture returned an invalid JSON response")
	}
}

func (fixture issuerOAuthFixture) connect(browserToken string) [2]string {
	t := fixture.t
	t.Helper()
	issuer, err := url.Parse(fixture.issuer)
	if err != nil || issuer.Scheme != "https" || issuer.Host == "" || issuer.User != nil {
		t.Fatal("invalid configured HTTPS issuer")
	}
	issuerOrigin := issuer.Scheme + "://" + issuer.Host
	var metadata struct {
		Issuer       string `json:"issuer"`
		Registration string `json:"registration_endpoint"`
		Authorize    string `json:"authorization_endpoint"`
		Token        string `json:"token_endpoint"`
	}
	issuerFixtureDecode(t, fixture.request(http.MethodGet, issuerOrigin+"/.well-known/oauth-authorization-server"+issuer.EscapedPath(), nil, "", ""), &metadata)
	if metadata.Issuer != fixture.issuer || !strings.HasPrefix(metadata.Registration, fixture.issuer+"/") ||
		!strings.HasPrefix(metadata.Authorize, fixture.issuer+"/") || !strings.HasPrefix(metadata.Token, fixture.issuer+"/") {
		t.Fatal("issuer metadata did not advertise its own endpoints")
	}
	clientLabel := "Loomspan local OAuth test"
	callbackURL := fixture.site + "/callback"
	registeredClient := struct {
		ID string `json:"client_id"`
	}{}
	registration, _ := json.Marshal(map[string]any{
		"client_name": clientLabel, "redirect_uris": []string{callbackURL},
		"token_endpoint_auth_method": "none", "grant_types": []string{"authorization_code", "refresh_token"},
		"response_types": []string{"code"},
	})
	issuerFixtureDecode(t, fixture.request(http.MethodPost, metadata.Registration, bytes.NewReader(registration), "application/json", ""), &registeredClient)
	if registeredClient.ID == "" {
		t.Fatal("public dynamic registration returned no client")
	}
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		t.Fatal("could not generate the fixture PKCE verifier")
	}
	verifier := base64.RawURLEncoding.EncodeToString(random)
	digest := sha256.Sum256([]byte(verifier))
	values := url.Values{
		"client_id": {registeredClient.ID}, "redirect_uri": {callbackURL}, "response_type": {"code"},
		"scope": {"openid email"}, "state": {"original-state"}, "resource": {fixture.origin + mcpPath},
		"code_challenge_method": {"S256"}, "code_challenge": {base64.RawURLEncoding.EncodeToString(digest[:])},
	}
	authorize := fixture.request(http.MethodGet, metadata.Authorize+"?"+values.Encode(), nil, "", "")
	consent, err := authorize.Location()
	if authorize.StatusCode != 302 || err != nil ||
		consent.Scheme+"://"+consent.Host+consent.Path != fixture.site+"/oauth/consent" {
		t.Fatal("issuer did not redirect to the installation consent page")
	}
	handle := consent.Query().Get("authorization_id")
	if !regexp.MustCompile(`^[a-z2-7]{32}$`).MatchString(handle) {
		t.Fatal("invalid issuer authorization handle")
	}
	assertPendingName := func(id string, want bool) {
		t.Helper()
		nameRequest, _ := json.Marshal(map[string]string{"requested_authorization_id": id})
		var rows []map[string]string
		issuerFixtureDecode(t, fixture.request(http.MethodPost, issuerOrigin+companionNameRPCPath, bytes.NewReader(nameRequest), "application/json", ""), &rows)
		if want && (len(rows) != 1 || len(rows[0]) != 1 || rows[0]["client_name"] != clientLabel) ||
			!want && len(rows) != 0 {
			t.Fatal("issuer returned the wrong pending companion name")
		}
	}
	assertPendingName(handle, true)
	assertPendingName(strings.ToUpper(handle), false)
	path := fixture.issuer + "/oauth/authorizations/" + handle
	var details struct {
		Handle string                `json:"authorization_id"`
		Client struct{ Name string } `json:"client"`
	}
	issuerFixtureDecode(t, fixture.request(http.MethodGet, path, nil, "", browserToken), &details)
	if details.Handle != handle || details.Client.Name != clientLabel {
		t.Fatal("signed-in native consent details do not match the pending client")
	}
	var approval struct {
		Redirect string `json:"redirect_url"`
	}
	issuerFixtureDecode(t, fixture.request(http.MethodPost, path+"/consent", strings.NewReader(`{"action":"approve"}`), "application/json", browserToken), &approval)
	callback, err := url.Parse(approval.Redirect)
	if err != nil || callback.Scheme+"://"+callback.Host+callback.Path != callbackURL ||
		callback.Query().Get("state") != "original-state" || callback.Query().Get("code") == "" {
		t.Fatal("issuer returned an invalid OAuth callback")
	}
	assertPendingName(handle, false)
	exchange := func(fields url.Values) struct {
		Access  string `json:"access_token"`
		Refresh string `json:"refresh_token"`
	} {
		t.Helper()
		fields.Set("client_id", registeredClient.ID)
		var result struct {
			Access  string `json:"access_token"`
			Refresh string `json:"refresh_token"`
		}
		issuerFixtureDecode(t, fixture.request(http.MethodPost, metadata.Token, strings.NewReader(fields.Encode()),
			"application/x-www-form-urlencoded", ""), &result)
		if result.Access == "" || result.Refresh == "" {
			t.Fatal("issuer did not return an access and refresh token")
		}
		return result
	}
	issued := exchange(url.Values{"grant_type": {"authorization_code"}, "code": {callback.Query().Get("code")},
		"redirect_uri": {callbackURL}, "code_verifier": {verifier}})
	renewed := exchange(url.Values{"grant_type": {"refresh_token"}, "refresh_token": {issued.Refresh}})
	return [2]string{issued.Access, renewed.Access}
}

func issuerFixtureClient(transport http.RoundTripper) *http.Client {
	return &http.Client{
		Transport: transport,
		Timeout:   5 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
