package app

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-jose/go-jose/v3"
	"github.com/go-jose/go-jose/v3/jwt"
)

const frontendOrigin = "http://localhost:9000"

// keyServer stands in for the instance's key set endpoint, so every test stays offline.
type keyServer struct {
	mu      sync.Mutex
	keys    []*clerk.JSONWebKey
	err     error
	calls   atomic.Int32
	entered chan struct{} // when set, receives once per fetch
	release chan struct{} // when set, a fetch waits for it
}

func (s *keyServer) fetch(context.Context) ([]*clerk.JSONWebKey, error) {
	s.calls.Add(1)
	if s.entered != nil {
		s.entered <- struct{}{}
	}
	if s.release != nil {
		<-s.release
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.keys, s.err
}

func (s *keyServer) set(err error, keys ...*clerk.JSONWebKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.keys, s.err = keys, err
}

func rsaKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	k, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func publicJWK(k *rsa.PrivateKey, kid string) *clerk.JSONWebKey {
	return &clerk.JSONWebKey{Key: &k.PublicKey, KeyID: kid, Algorithm: "RS256"}
}

type clerkFixture struct {
	t      *testing.T
	clock  *fixedClock
	server *keyServer
	v      *ClerkVerifier
}

func newClerkFixture(t *testing.T) *clerkFixture {
	clock := &fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	server := &keyServer{}
	v := NewClerkVerifier("sk_test_unused", frontendOrigin)
	v.Fetch, v.Now = server.fetch, clock.Now
	return &clerkFixture{t, clock, server, v}
}

// token signs a session token valid for an hour from the fixture's clock.
func (f *clerkFixture) token(key *rsa.PrivateKey, kid string, extra map[string]any) string {
	f.t.Helper()
	now := f.clock.t
	claims := map[string]any{"iss": "https://clerk.example.test", "sub": "user_1", "sid": "sess_1",
		"azp": frontendOrigin, "iat": now.Unix(), "nbf": now.Add(-time.Minute).Unix(),
		"exp": now.Add(time.Hour).Unix()}
	for k, val := range extra {
		if val == nil {
			delete(claims, k)
		} else {
			claims[k] = val
		}
	}
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.RS256, Key: key},
		(&jose.SignerOptions{}).WithType("JWT").WithHeader("kid", kid))
	if err != nil {
		f.t.Fatal(err)
	}
	token, err := jwt.Signed(signer).Claims(claims).CompactSerialize()
	if err != nil {
		f.t.Fatal(err)
	}
	return token
}

func (f *clerkFixture) verify(token string) (string, error) {
	return f.v.ExternalOrgID(context.Background(), token)
}

func TestClerkVerifierClaims(t *testing.T) {
	f := newClerkFixture(t)
	key, other := rsaKey(t), rsaKey(t)
	f.server.set(nil, publicJWK(key, "kid-1"))

	tests := []struct {
		name    string
		token   string
		want    string
		wantErr bool
	}{
		{"version 1 token", f.token(key, "kid-1", map[string]any{"org_id": "org_v1"}), "org_v1", false},
		{"version 2 token", f.token(key, "kid-1", map[string]any{"v": 2, "o": map[string]any{"id": "org_v2", "rol": "admin", "slg": "qa"}}), "org_v2", false},
		{"no active organization", f.token(key, "kid-1", nil), "", false},
		{"expired", f.token(key, "kid-1", map[string]any{"org_id": "org_v1", "exp": f.clock.t.Add(-time.Hour).Unix()}), "", true},
		{"signed by another key", f.token(other, "kid-1", map[string]any{"org_id": "org_v1"}), "", true},
		{"another authorized party", f.token(key, "kid-1", map[string]any{"org_id": "org_v1", "azp": "https://elsewhere.example.test"}), "", true},
		{"no authorized party", f.token(key, "kid-1", map[string]any{"org_id": "org_v1", "azp": nil}), "", true},
		{"malformed", "not-a-jwt", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := f.verify(tt.token)
			if (err != nil) != tt.wantErr || got != tt.want {
				t.Fatalf("ExternalOrgID = %q, %v; want %q, error %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
	if n := f.server.calls.Load(); n != 1 {
		t.Fatalf("key set fetched %d times, want once", n)
	}
}

func TestClerkUnknownKeyWaitsForTheInterval(t *testing.T) {
	f := newClerkFixture(t)
	key1, key2 := rsaKey(t), rsaKey(t)
	f.server.set(nil, publicJWK(key1, "kid-1"))
	rotated := f.token(key2, "kid-2", map[string]any{"org_id": "org_a"})

	if _, err := f.verify(rotated); !errors.Is(err, errUnknownKey) {
		t.Fatalf("unknown key: err = %v", err)
	}
	f.server.set(nil, publicJWK(key1, "kid-1"), publicJWK(key2, "kid-2")) // the instance rotates
	f.clock.t = f.clock.t.Add(KeyRefreshInterval - time.Second)
	if _, err := f.verify(rotated); !errors.Is(err, errUnknownKey) {
		t.Fatalf("within the interval: err = %v", err)
	}
	if n := f.server.calls.Load(); n != 1 {
		t.Fatalf("fetched %d times within the interval, want once", n)
	}
	f.clock.t = f.clock.t.Add(time.Second)
	if org, err := f.verify(rotated); err != nil || org != "org_a" {
		t.Fatalf("after the interval: %q, %v", org, err)
	}
	if n := f.server.calls.Load(); n != 2 {
		t.Fatalf("fetched %d times, want twice", n)
	}
}

func TestClerkFailedFetchRetriesLater(t *testing.T) {
	f := newClerkFixture(t)
	key := rsaKey(t)
	f.server.set(errors.New("instance unreachable"))
	token := f.token(key, "kid-1", map[string]any{"org_id": "org_a"})

	if _, err := f.verify(token); err == nil {
		t.Fatal("accepted a token with no key set")
	}
	if _, err := f.verify(token); !errors.Is(err, errUnknownKey) {
		t.Fatalf("right after a failed fetch: err = %v", err)
	}
	f.server.set(nil, publicJWK(key, "kid-1"))
	f.clock.t = f.clock.t.Add(keyRetryInterval)
	if org, err := f.verify(token); err != nil || org != "org_a" {
		t.Fatalf("after the retry interval: %q, %v", org, err)
	}
	if n := f.server.calls.Load(); n != 2 {
		t.Fatalf("fetched %d times, want twice", n)
	}
}

func TestClerkConcurrentRequestsShareOneFetch(t *testing.T) {
	f := newClerkFixture(t)
	key := rsaKey(t)
	f.server.set(nil, publicJWK(key, "kid-1"))
	f.server.entered = make(chan struct{}, 1)
	f.server.release = make(chan struct{})
	token := f.token(key, "kid-1", map[string]any{"org_id": "org_a"})

	var wg sync.WaitGroup
	errs := make(chan error, 20)
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := f.verify(token); err != nil {
				errs <- err
			}
		}()
	}
	<-f.server.entered
	close(f.server.release)
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatal(err)
	}
	if n := f.server.calls.Load(); n != 1 {
		t.Fatalf("fetched %d times for 20 concurrent requests, want once", n)
	}
}

func TestClerkStaleKeySetRefreshedInBackground(t *testing.T) {
	f := newClerkFixture(t)
	key := rsaKey(t)
	f.server.set(nil, publicJWK(key, "kid-1"))
	if _, err := f.verify(f.token(key, "kid-1", map[string]any{"org_id": "org_a"})); err != nil {
		t.Fatal(err)
	}

	f.server.set(nil) // the instance drops the key
	f.server.entered = make(chan struct{}, 1)
	f.clock.t = f.clock.t.Add(KeyRefreshInterval)
	token := f.token(key, "kid-1", map[string]any{"org_id": "org_a"})
	if _, err := f.verify(token); err != nil {
		t.Fatalf("a held key waited for the refresh: %v", err)
	}
	select {
	case <-f.server.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("a stale key set was not refreshed")
	}
	deadline := time.Now().Add(5 * time.Second)
	for {
		_, err := f.verify(token)
		if errors.Is(err, errUnknownKey) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("a dropped key is still accepted: err = %v", err)
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := f.server.calls.Load(); n != 2 {
		t.Fatalf("fetched %d times, want twice", n)
	}
}
