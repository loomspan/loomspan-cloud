package cloudauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/loomspan/loomspan-cloud/platform/internal/cloudidentity"
)

const RESTAudience = "authenticated"

var (
	ErrInvalidCredential = errors.New("invalid bearer credentials")
	ErrIssuerUnavailable = errors.New("issuer signing keys unavailable")
	signatureAlgorithms  = []jose.SignatureAlgorithm{jose.ES256, jose.ES512, jose.RS256, jose.RS512, jose.EdDSA}
)

// Caller represents a user verified by the installation's trusted issuer.
type Caller struct{ email string }

func (caller Caller) Email() string { return caller.email }

const keyLifetime = 10 * time.Minute

// Verifier owns one installation issuer and its process-local signing keys.
type Verifier struct {
	issuer  string
	jwksURL string
	client  http.Client
	now     func() time.Time
	keys    atomic.Pointer[keySnapshot]

	refreshMu sync.Mutex
	refresh   *keyRefresh
}

type keySnapshot struct {
	keys      map[string]jose.JSONWebKey
	fetchedAt time.Time
}

type keyRefresh struct {
	done chan struct{}
	keys map[string]jose.JSONWebKey
	err  error
}

// New uses normal HTTPS verification. The configured transport, when supplied,
// can provide an isolated trust store for tests.
func New(issuer string, transport http.RoundTripper) *Verifier {
	return &Verifier{
		issuer:  issuer,
		jwksURL: issuerJWKSURL(issuer),
		client: http.Client{
			Transport:     transport,
			Timeout:       5 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		now: time.Now,
	}
}

// BearerToken extracts the token using the shared authorization header grammar.
func BearerToken(authorization string) (string, bool) {
	scheme, token, present := strings.Cut(authorization, " ")
	token = strings.TrimLeft(token, " ")
	if !present || !strings.EqualFold(scheme, "Bearer") || token == "" ||
		strings.ContainsAny(token, " \t\r\n") {
		return "", false
	}
	return token, true
}

// VerifyBearer verifies an authorization header for the caller-facing audience
// selected by the interface.
func (verifier *Verifier) VerifyBearer(ctx context.Context, authorization, audience string) (Caller, error) {
	token, ok := BearerToken(authorization)
	if !ok || audience == "" {
		return Caller{}, ErrInvalidCredential
	}
	jws, err := jose.ParseSignedCompact(token, signatureAlgorithms)
	if err != nil || len(jws.Signatures) != 1 {
		return Caller{}, ErrInvalidCredential
	}
	header := jws.Signatures[0].Protected
	if header.KeyID == "" || !slices.Contains(signatureAlgorithms, jose.SignatureAlgorithm(header.Algorithm)) {
		return Caller{}, ErrInvalidCredential
	}
	key, err := verifier.signingKey(ctx, header.KeyID)
	if err != nil {
		return Caller{}, err
	}
	if !matchesAlgorithm(key, header.Algorithm) {
		return Caller{}, ErrInvalidCredential
	}
	payload, err := jws.Verify(key.Key)
	if err != nil {
		return Caller{}, ErrInvalidCredential
	}
	return verifier.caller(payload, audience)
}

func (verifier *Verifier) signingKey(ctx context.Context, kid string) (jose.JSONWebKey, error) {
	if key, ok := verifier.cachedKey(kid); ok {
		return key, nil
	}
	verifier.refreshMu.Lock()
	// The in-flight refresh can finish between the fast path and the lock.
	if key, ok := verifier.cachedKey(kid); ok {
		verifier.refreshMu.Unlock()
		return key, nil
	}
	if err := ctx.Err(); err != nil {
		verifier.refreshMu.Unlock()
		return jose.JSONWebKey{}, fmt.Errorf("%w: %w", ErrIssuerUnavailable, err)
	}
	refresh := verifier.refresh
	if refresh == nil {
		refresh = &keyRefresh{done: make(chan struct{})}
		verifier.refresh = refresh
		// The issuer client bounds the fetch independently of individual waiters.
		go verifier.refreshKeys(context.WithoutCancel(ctx), refresh)
	}
	verifier.refreshMu.Unlock()

	select {
	case <-ctx.Done():
		return jose.JSONWebKey{}, fmt.Errorf("%w: %w", ErrIssuerUnavailable, ctx.Err())
	case <-refresh.done:
		if refresh.err != nil {
			return jose.JSONWebKey{}, fmt.Errorf("%w: %w", ErrIssuerUnavailable, refresh.err)
		}
		if key, ok := refresh.keys[kid]; ok {
			return key, nil
		}
		return jose.JSONWebKey{}, ErrInvalidCredential
	}
}

func (verifier *Verifier) refreshKeys(ctx context.Context, refresh *keyRefresh) {
	keys, err := verifier.fetchKeys(ctx)
	fetchedAt := verifier.now()

	verifier.refreshMu.Lock()
	defer verifier.refreshMu.Unlock()
	if err == nil {
		verifier.keys.Store(&keySnapshot{keys: keys, fetchedAt: fetchedAt})
	}
	refresh.keys, refresh.err = keys, err
	verifier.refresh = nil
	close(refresh.done)
}

func (verifier *Verifier) cachedKey(kid string) (jose.JSONWebKey, bool) {
	if snapshot := verifier.keys.Load(); snapshot != nil && verifier.now().Sub(snapshot.fetchedAt) < keyLifetime {
		key, ok := snapshot.keys[kid]
		return key, ok
	}
	return jose.JSONWebKey{}, false
}

func (verifier *Verifier) caller(payload []byte, expectedAudience string) (Caller, error) {
	var claims map[string]json.RawMessage
	if err := json.Unmarshal(payload, &claims); err != nil {
		return Caller{}, ErrInvalidCredential
	}
	var expiry *float64
	now := verifier.now()
	currentSeconds := float64(now.Unix()) + float64(now.Nanosecond())/float64(time.Second)
	if stringClaim(claims["iss"]) != verifier.issuer ||
		json.Unmarshal(claims["exp"], &expiry) != nil || expiry == nil ||
		*expiry <= currentSeconds ||
		!matchesAudience(claims["aud"], expectedAudience) ||
		string(claims["is_anonymous"]) != "false" {
		return Caller{}, ErrInvalidCredential
	}
	email := cloudidentity.NormalizeEmail(stringClaim(claims["email"]))
	if email == "" {
		return Caller{}, ErrInvalidCredential
	}
	return Caller{email: email}, nil
}

func stringClaim(raw json.RawMessage) string {
	var value string
	if json.Unmarshal(raw, &value) != nil {
		return ""
	}
	return value
}

func matchesAudience(raw json.RawMessage, expected string) bool {
	if stringClaim(raw) == expected {
		return true
	}
	var entries []*string
	if json.Unmarshal(raw, &entries) != nil {
		return false
	}
	matches := false
	for _, entry := range entries {
		if entry == nil {
			return false
		}
		matches = matches || *entry == expected
	}
	return matches
}
