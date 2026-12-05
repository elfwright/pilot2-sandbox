package app

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Principal is the caller a request acts for. Every database read and write runs inside
// its organization.
type Principal struct {
	OrgID    string
	TestUser bool
}

var (
	errNoToken       = errors.New("missing bearer token")
	errBadToken      = errors.New("invalid token")
	errForbidden     = errors.New("forbidden")
	errTestNotLocal  = errors.New("test tokens are accepted only under ENV_TYPE=local")
	errBadTestRole   = errors.New("test token role must be user, admin or unauthorized")
	errUnknownOrg    = errors.New("unknown organization")
	errSessionExpiry = errors.New("session expired")
)

const testTokenPrefix = "test-"

// TestToken is a parsed `test-<org>-<role>` token, where <org> is an organization's
// external_org_id and <role> is user, admin or unauthorized.
type TestToken struct {
	ExternalOrgID string
	Role          string
}

// IsTestToken reports whether a bearer token claims to be a test user's.
func IsTestToken(token string) bool { return strings.HasPrefix(token, testTokenPrefix) }

// ParseTestToken parses a test user's token. Outside ENV_TYPE=local every test token is refused.
func ParseTestToken(token string, local bool) (TestToken, error) {
	if !IsTestToken(token) {
		return TestToken{}, errBadToken
	}
	if !local {
		return TestToken{}, errTestNotLocal
	}
	rest := strings.TrimPrefix(token, testTokenPrefix)
	i := strings.LastIndex(rest, "-")
	if i <= 0 {
		return TestToken{}, errBadToken
	}
	t := TestToken{ExternalOrgID: rest[:i], Role: rest[i+1:]}
	switch t.Role {
	case "user", "admin", "unauthorized":
		return t, nil
	default:
		return TestToken{}, errBadTestRole
	}
}

// OrgLookup maps an organization's external id to its id.
type OrgLookup interface {
	OrgIDByExternalID(ctx context.Context, externalOrgID string) (string, error)
}

// TokenVerifier checks a login provider's session token and returns the external id of the
// organization the session is active in.
type TokenVerifier interface {
	ExternalOrgID(ctx context.Context, token string) (string, error)
}

// Authenticator turns a request's bearer token into a Principal.
type Authenticator struct {
	Local    bool
	Orgs     OrgLookup
	Sessions *StandinSessions // AUTH_MODE=standin
	Verifier TokenVerifier    // AUTH_MODE=clerk
}

// Authenticate returns the request's principal, or errNoToken/errBadToken (401) or
// errForbidden (403).
func (a *Authenticator) Authenticate(r *http.Request) (Principal, error) {
	token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	token = strings.TrimSpace(token)
	if !ok || token == "" {
		return Principal{}, errNoToken
	}
	ctx := r.Context()
	if IsTestToken(token) {
		t, err := ParseTestToken(token, a.Local)
		if err != nil {
			return Principal{}, errBadToken
		}
		if t.Role == "unauthorized" {
			return Principal{}, errForbidden
		}
		orgID, err := a.Orgs.OrgIDByExternalID(ctx, t.ExternalOrgID)
		if err != nil {
			return Principal{}, errBadToken
		}
		return Principal{OrgID: orgID, TestUser: true}, nil
	}
	switch {
	case a.Sessions != nil:
		orgID, err := a.Sessions.Verify(token)
		if err != nil {
			return Principal{}, errBadToken
		}
		return Principal{OrgID: orgID}, nil
	case a.Verifier != nil:
		ext, err := a.Verifier.ExternalOrgID(ctx, token)
		if err != nil {
			return Principal{}, errBadToken
		}
		if ext == "" {
			return Principal{}, errForbidden // signed in, but no active organization
		}
		orgID, err := a.Orgs.OrgIDByExternalID(ctx, ext)
		if err != nil {
			return Principal{}, errForbidden
		}
		return Principal{OrgID: orgID}, nil
	default:
		return Principal{}, errBadToken
	}
}

// SessionTTL is how long a stand-in session lasts.
const SessionTTL = 8 * time.Hour

// StandinSessions is the stand-in login: one username and password from the environment,
// and HMAC-SHA256 signed session tokens for one organization.
type StandinSessions struct {
	User, Password string
	Key            []byte
	OrgID          string
	Now            func() time.Time
}

type sessionPayload struct {
	Org string `json:"org"`
	Exp int64  `json:"exp"`
}

var b64 = base64.RawURLEncoding

// Login checks the credentials in constant time and, on a match, issues a session token.
func (s *StandinSessions) Login(username, password string) (string, time.Time, bool) {
	// Comparing digests keeps the comparison's time independent of either value's length.
	userOK := digestEqual(username, s.User)
	passOK := digestEqual(password, s.Password)
	if userOK&passOK != 1 {
		return "", time.Time{}, false
	}
	exp := s.Now().Add(SessionTTL).UTC().Truncate(time.Second)
	payload, _ := json.Marshal(sessionPayload{Org: s.OrgID, Exp: exp.Unix()})
	body := b64.EncodeToString(payload)
	return body + "." + b64.EncodeToString(s.sign(body)), exp, true
}

// Verify checks a session token's signature and expiry and returns its organization id.
func (s *StandinSessions) Verify(token string) (string, error) {
	body, sig, ok := strings.Cut(token, ".")
	if !ok {
		return "", errBadToken
	}
	got, err := b64.DecodeString(sig)
	if err != nil || !hmac.Equal(got, s.sign(body)) {
		return "", errBadToken
	}
	raw, err := b64.DecodeString(body)
	if err != nil {
		return "", errBadToken
	}
	var p sessionPayload
	if err := json.Unmarshal(raw, &p); err != nil || !isUUID(p.Org) {
		return "", errBadToken
	}
	if !s.Now().Before(time.Unix(p.Exp, 0)) {
		return "", errSessionExpiry
	}
	return p.Org, nil
}

func (s *StandinSessions) sign(body string) []byte {
	m := hmac.New(sha256.New, s.Key)
	m.Write([]byte(body))
	return m.Sum(nil)
}

func digestEqual(a, b string) int {
	da, db := sha256.Sum256([]byte(a)), sha256.Sum256([]byte(b))
	return subtle.ConstantTimeCompare(da[:], db[:])
}

var uuidPattern = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func isUUID(s string) bool { return uuidPattern.MatchString(s) }
