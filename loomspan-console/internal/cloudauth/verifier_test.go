package cloudauth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/loomspan/loomspan-cloud/loomspan-console/internal/testissuer"
)

func fixtureKey(t *testing.T) testissuer.Key {
	t.Helper()
	key, err := testissuer.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func bearer(t *testing.T, key testissuer.Key, issuer string, now time.Time) string {
	t.Helper()
	token, err := key.Sign(testissuer.Claims(issuer, " Owner@example.TEST ", now, 40*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	return "Bearer " + token
}

type keyServer struct {
	*httptest.Server
	issuer   string
	calls    atomic.Int32
	response atomic.Pointer[http.Handler]
}

func newKeyServer(t *testing.T) *keyServer {
	t.Helper()
	fixture := &keyServer{}
	fixture.Server = httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		fixture.calls.Add(1)
		if handler := fixture.response.Load(); handler != nil {
			(*handler).ServeHTTP(writer, request)
		} else {
			writer.WriteHeader(http.StatusServiceUnavailable)
		}
	}))
	fixture.issuer = fixture.URL + "/auth/v1"
	t.Cleanup(fixture.Close)
	return fixture
}

func (server *keyServer) publish(t *testing.T, keys ...testissuer.Key) {
	t.Helper()
	handler, err := testissuer.JWKSHandler(server.issuer, keys...)
	if err != nil {
		t.Fatal(err)
	}
	server.response.Store(&handler)
}

func assertVerification(t *testing.T, verifier *Verifier, token string, want error) {
	t.Helper()
	caller, err := verifier.VerifyBearer(t.Context(), token, RESTAudience)
	if !errors.Is(err, want) || (err == nil && caller.Email() != "owner@example.test") {
		t.Fatalf("verification = %q, %v, want %v", caller.Email(), err, want)
	}
}

func TestVerifierKeyCacheWindow(t *testing.T) {
	server := newKeyServer(t)
	key := fixtureKey(t)
	server.publish(t, key)
	now := time.Unix(1_800_000_000, 0)
	var elapsed atomic.Int64
	token := bearer(t, key, server.issuer, now)
	verifier := New(server.issuer, server.Client().Transport)
	verifier.now = func() time.Time { return now.Add(time.Duration(elapsed.Load())) }
	published := *server.response.Load()
	var first http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elapsed.Store(int64(time.Minute))
		published.ServeHTTP(w, r)
	})
	server.response.Store(&first)
	assertVerification(t, verifier, token, nil)
	server.response.Store(nil)
	elapsed.Store(int64(10*time.Minute + 59*time.Second))
	assertVerification(t, verifier, token, nil)
	if calls := server.calls.Load(); calls != 1 {
		t.Fatalf("before cutoff: %d requests", calls)
	}
	elapsed.Store(int64(11 * time.Minute))
	assertVerification(t, verifier, token, ErrIssuerUnavailable)
	if calls := server.calls.Load(); calls != 2 || !verifier.keys.Load().fetchedAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("at cutoff: %d requests and last success %v", calls, verifier.keys.Load().fetchedAt)
	}
	server.publish(t, key)
	assertVerification(t, verifier, token, nil)
	server.response.Store(nil)
	elapsed.Store(int64(20*time.Minute + 59*time.Second))
	assertVerification(t, verifier, token, nil)
	elapsed.Store(int64(21 * time.Minute))
	assertVerification(t, verifier, token, ErrIssuerUnavailable)
	if calls := server.calls.Load(); calls != 4 {
		t.Fatalf("after recovery window: %d requests", calls)
	}
}

func TestVerifierUnknownKeyRefresh(t *testing.T) {
	server := newKeyServer(t)
	original, rotated := fixtureKey(t), fixtureKey(t)
	now := time.Now()
	old, fresh := bearer(t, original, server.issuer, now), bearer(t, rotated, server.issuer, now)
	verifier := New(server.issuer, server.Client().Transport)
	server.publish(t, original)
	assertVerification(t, verifier, old, nil)
	server.response.Store(nil)
	assertVerification(t, verifier, fresh, ErrIssuerUnavailable)
	server.publish(t, original)
	assertVerification(t, verifier, fresh, ErrInvalidCredential)
	server.publish(t, rotated)
	assertVerification(t, verifier, fresh, nil)
	assertVerification(t, verifier, old, ErrInvalidCredential)
	server.publish(t)
	assertVerification(t, verifier, old, ErrInvalidCredential)
	assertVerification(t, verifier, fresh, ErrInvalidCredential)
	if calls := server.calls.Load(); calls != 7 {
		t.Fatalf("got %d fetches, want one per missing key verification", calls)
	}
}

func TestVerifierRefreshConcurrency(t *testing.T) {
	server := newKeyServer(t)
	oldKey, newKey := fixtureKey(t), fixtureKey(t)
	old := bearer(t, oldKey, server.issuer, time.Now())
	fresh := bearer(t, newKey, server.issuer, time.Now())
	server.publish(t, oldKey)
	verifier := New(server.issuer, server.Client().Transport)
	assertVerification(t, verifier, old, nil)
	server.publish(t, newKey)
	published := *server.response.Load()
	started, release := make(chan struct{}, 1), make(chan struct{})
	var held http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-release:
			published.ServeHTTP(w, r)
		case <-r.Context().Done():
		}
	})
	server.response.Store(&held)
	results := make(chan error, 8)
	for range cap(results) {
		go func() {
			_, err := verifier.VerifyBearer(t.Context(), fresh, RESTAudience)
			results <- err
		}()
	}
	select {
	case <-started:
	case <-time.After(time.Second):
		t.Fatal("refresh was not attempted")
	}
	ctx, cancel := context.WithTimeout(t.Context(), 100*time.Millisecond)
	defer cancel()
	if _, err := verifier.VerifyBearer(ctx, old, RESTAudience); err != nil {
		t.Fatal("fresh known key blocked by rotated key refresh:", err)
	}
	if _, err := verifier.VerifyBearer(ctx, fresh, RESTAudience); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("waiting for refresh did not respect cancellation:", err)
	}
	close(release)
	for range cap(results) {
		select {
		case err := <-results:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("overlapping refresh stalled")
		}
	}
	if calls := server.calls.Load(); calls != 2 {
		t.Fatalf("overlapping verification fetched %d times", calls)
	}
}

func TestVerifierSharesOverlappingFailedRefresh(t *testing.T) {
	server := newKeyServer(t)
	key := fixtureKey(t)
	token := bearer(t, key, server.issuer, time.Now())
	verifier := New(server.issuer, server.Client().Transport)
	started, release := make(chan struct{}), make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	var unavailable http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if server.calls.Load() == 1 {
			close(started)
			<-release
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	server.response.Store(&unavailable)
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	results := make(chan error, 2)
	verify := func(ctx context.Context) {
		_, err := verifier.VerifyBearer(ctx, token, RESTAudience)
		results <- err
	}
	go verify(ctx)
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("issuer fetch did not start")
	}
	waiter := &refreshWaitContext{Context: ctx, waiting: make(chan struct{})}
	go verify(waiter)
	select {
	case <-waiter.waiting:
	case <-ctx.Done():
		t.Fatal("the second verification did not wait for the issuer")
	}
	close(release)
	for range cap(results) {
		select {
		case err := <-results:
			if !errors.Is(err, ErrIssuerUnavailable) {
				t.Fatalf("overlapping verification = %v, want issuer unavailable", err)
			}
		case <-ctx.Done():
			t.Fatal("overlapping verification did not finish")
		}
	}
	if calls := server.calls.Load(); calls != 1 {
		t.Errorf("overlapping failed verification made %d fetches, want one", calls)
	}
	server.publish(t, key)
	assertVerification(t, verifier, token, nil)
}

type refreshWaitContext struct {
	context.Context
	waiting chan struct{}
	once    sync.Once
}

func (ctx *refreshWaitContext) Done() <-chan struct{} {
	ctx.once.Do(func() { close(ctx.waiting) })
	return ctx.Context.Done()
}
