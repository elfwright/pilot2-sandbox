package app

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/clerk/clerk-sdk-go/v2/jwks"
	"github.com/clerk/clerk-sdk-go/v2/jwt"
	"golang.org/x/sync/singleflight"
)

const (
	// KeyRefreshInterval is the least time between two fetches of the instance's key set.
	KeyRefreshInterval = 10 * time.Minute
	// keyRetryInterval is the least time before retrying a fetch that failed.
	keyRetryInterval = 30 * time.Second
	keyFetchTimeout  = 10 * time.Second
)

var errUnknownKey = errors.New("token signed with an unknown key")

// ClerkVerifier verifies Clerk session tokens. It fetches the instance's key set when it first
// needs it, and fetches it again at most once per KeyRefreshInterval: a token naming a key it
// does not hold is refused without a fetch until the interval has passed. A request never holds
// a lock across a fetch: concurrent requests share one fetch, and a request whose key is known
// never waits for it.
type ClerkVerifier struct {
	// AuthorizedParty is the only accepted `azp`: the frontend's origin.
	AuthorizedParty string
	// Fetch returns the instance's key set; tests replace it.
	Fetch func(ctx context.Context) ([]*clerk.JSONWebKey, error)
	Now   func() time.Time

	mu        sync.RWMutex
	keys      map[string]*clerk.JSONWebKey
	nextFetch time.Time
	fetches   singleflight.Group
}

func NewClerkVerifier(secretKey, authorizedParty string) *ClerkVerifier {
	client := jwks.NewClient(&clerk.ClientConfig{BackendConfig: clerk.BackendConfig{Key: clerk.String(secretKey)}})
	return &ClerkVerifier{
		AuthorizedParty: authorizedParty,
		Fetch: func(ctx context.Context) ([]*clerk.JSONWebKey, error) {
			set, err := client.Get(ctx, &jwks.GetParams{})
			if err != nil {
				return nil, err
			}
			return set.Keys, nil
		},
		Now: time.Now,
	}
}

func (v *ClerkVerifier) clock() clerk.Clock { return clockFunc(v.Now) }

type clockFunc func() time.Time

func (f clockFunc) Now() time.Time { return f() }

// ExternalOrgID returns the session's active organization id (`org_…`), empty when none is active.
func (v *ClerkVerifier) ExternalOrgID(ctx context.Context, token string) (string, error) {
	unverified, err := jwt.Decode(ctx, &jwt.DecodeParams{Token: token})
	if err != nil {
		return "", err
	}
	key, err := v.key(unverified.KeyID)
	if err != nil {
		return "", err
	}
	// Verify reads the organization from either session token version ("org_id" or "o.id").
	claims, err := jwt.Verify(ctx, &jwt.VerifyParams{
		Token:                  token,
		JWK:                    key,
		Clock:                  v.clock(),
		AuthorizedPartyHandler: func(azp string) bool { return azp != "" && azp == v.AuthorizedParty },
	})
	if err != nil {
		return "", err
	}
	return claims.ActiveOrganizationID, nil
}

func (v *ClerkVerifier) key(kid string) (*clerk.JSONWebKey, error) {
	if kid == "" {
		return nil, errors.New("token has no key id")
	}
	refresh := func() (any, error) { return nil, v.refresh() }
	if k, ok := v.cached(kid); ok {
		// A stale set is refreshed in the background, so a key the instance has dropped stops
		// being accepted, while this request goes on with the key it holds.
		if v.mayFetch() {
			v.fetches.DoChan("keys", refresh)
		}
		return k, nil
	}
	if !v.mayFetch() {
		return nil, errUnknownKey
	}
	if _, err, _ := v.fetches.Do("keys", refresh); err != nil {
		return nil, err
	}
	if k, ok := v.cached(kid); ok {
		return k, nil
	}
	return nil, errUnknownKey
}

func (v *ClerkVerifier) cached(kid string) (*clerk.JSONWebKey, bool) {
	v.mu.RLock()
	defer v.mu.RUnlock()
	k, ok := v.keys[kid]
	return k, ok
}

func (v *ClerkVerifier) mayFetch() bool {
	v.mu.RLock()
	defer v.mu.RUnlock()
	return !v.Now().Before(v.nextFetch)
}

// refresh fetches the key set, unless another request's fetch has just done so. It runs on
// its own timeout, so one caller's cancelled request does not fail the others sharing it.
func (v *ClerkVerifier) refresh() error {
	if !v.mayFetch() {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), keyFetchTimeout)
	defer cancel()
	keys, err := v.Fetch(ctx)

	v.mu.Lock()
	defer v.mu.Unlock()
	if err != nil {
		v.nextFetch = v.Now().Add(keyRetryInterval)
		return fmt.Errorf("fetching the key set: %w", err)
	}
	v.keys = make(map[string]*clerk.JSONWebKey, len(keys))
	for _, k := range keys {
		if k != nil && k.KeyID != "" {
			v.keys[k.KeyID] = k
		}
	}
	v.nextFetch = v.Now().Add(KeyRefreshInterval)
	return nil
}
