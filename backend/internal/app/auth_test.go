package app

import (
	"context"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestParseTestToken(t *testing.T) {
	tests := []struct {
		token   string
		local   bool
		want    TestToken
		wantErr error
	}{
		{"test-org_qa_test-user", true, TestToken{"org_qa_test", "user"}, nil},
		{"test-org_qa_test-admin", true, TestToken{"org_qa_test", "admin"}, nil},
		{"test-org_qa_test-unauthorized", true, TestToken{"org_qa_test", "unauthorized"}, nil},
		{"test-org-with-dashes-user", true, TestToken{"org-with-dashes", "user"}, nil},
		{"test-org_qa_test-owner", true, TestToken{}, errBadTestRole},
		{"test-org_qa_test-", true, TestToken{}, errBadTestRole},
		{"test-org_qa_test", true, TestToken{}, errBadToken},
		{"test--user", true, TestToken{}, errBadToken},
		{"org_qa_test-user", true, TestToken{}, errBadToken},
		{"test-org_qa_test-user", false, TestToken{}, errTestNotLocal},
		{"test-org_qa_test-admin", false, TestToken{}, errTestNotLocal},
		{"test-org_qa_test-unauthorized", false, TestToken{}, errTestNotLocal},
	}
	for _, tt := range tests {
		got, err := ParseTestToken(tt.token, tt.local)
		if !errors.Is(err, tt.wantErr) || got != tt.want {
			t.Errorf("ParseTestToken(%q, local=%v) = %+v, %v; want %+v, %v",
				tt.token, tt.local, got, err, tt.want, tt.wantErr)
		}
	}
}

const (
	orgA = "00000000-0000-4000-8000-00000000a001"
	orgB = "00000000-0000-4000-8000-00000000a002"
)

type fixedClock struct{ t time.Time }

func (c *fixedClock) Now() time.Time { return c.t }

func newSessions(clock *fixedClock) *StandinSessions {
	return &StandinSessions{
		User: "qa-tester@example.test", Password: "a-long-test-password",
		Key: []byte(strings.Repeat("k", 32)), OrgID: orgA, Now: clock.Now,
	}
}

func TestStandinLogin(t *testing.T) {
	clock := &fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	s := newSessions(clock)

	if _, _, ok := s.Login("qa-tester@example.test", "wrong"); ok {
		t.Fatal("wrong password accepted")
	}
	if _, _, ok := s.Login("someone@example.test", "a-long-test-password"); ok {
		t.Fatal("wrong username accepted")
	}
	if _, _, ok := s.Login("", ""); ok {
		t.Fatal("empty credentials accepted")
	}

	token, exp, ok := s.Login("qa-tester@example.test", "a-long-test-password")
	if !ok {
		t.Fatal("right credentials refused")
	}
	if want := clock.t.Add(8 * time.Hour); !exp.Equal(want) {
		t.Fatalf("expiry = %v, want %v", exp, want)
	}
	if org, err := s.Verify(token); err != nil || org != orgA {
		t.Fatalf("Verify = %q, %v; want %q", org, err, orgA)
	}

	other := newSessions(clock)
	other.Key = []byte(strings.Repeat("x", 32))
	if _, err := other.Verify(token); !errors.Is(err, errBadToken) {
		t.Fatalf("token signed with another key: err = %v", err)
	}
	body, sig, _ := strings.Cut(token, ".")
	if _, err := s.Verify(body + "x." + sig); !errors.Is(err, errBadToken) {
		t.Fatalf("tampered token: err = %v", err)
	}

	clock.t = clock.t.Add(8*time.Hour - time.Second)
	if _, err := s.Verify(token); err != nil {
		t.Fatalf("token refused before expiry: %v", err)
	}
	clock.t = clock.t.Add(time.Second)
	if _, err := s.Verify(token); !errors.Is(err, errSessionExpiry) {
		t.Fatalf("expired token: err = %v", err)
	}
}

type fakeOrgs map[string]string

func (f fakeOrgs) OrgIDByExternalID(_ context.Context, ext string) (string, error) {
	if id, ok := f[ext]; ok {
		return id, nil
	}
	return "", errNotFound
}

type fakeVerifier map[string]string // token -> external org id

func (f fakeVerifier) ExternalOrgID(_ context.Context, token string) (string, error) {
	if ext, ok := f[token]; ok {
		return ext, nil
	}
	return "", errors.New("bad signature")
}

func TestAuthenticate(t *testing.T) {
	clock := &fixedClock{time.Date(2030, 1, 2, 3, 4, 5, 0, time.UTC)}
	sessions := newSessions(clock)
	session, _, _ := sessions.Login("qa-tester@example.test", "a-long-test-password")
	orgs := fakeOrgs{"org_qa_test": orgB, "org_clerk": orgA}

	standin := &Authenticator{Local: true, Orgs: orgs, Sessions: sessions}
	remote := &Authenticator{Local: false, Orgs: orgs, Sessions: sessions}
	clerkAuth := &Authenticator{Local: true, Orgs: orgs,
		Verifier: fakeVerifier{"clerk-ok": "org_clerk", "clerk-no-org": "", "clerk-unknown": "org_nope"}}

	tests := []struct {
		name    string
		auth    *Authenticator
		header  string
		want    Principal
		wantErr error
	}{
		{"no header", standin, "", Principal{}, errNoToken},
		{"not bearer", standin, "Basic abc", Principal{}, errNoToken},
		{"test user", standin, "Bearer test-org_qa_test-user", Principal{orgB, true}, nil},
		{"test admin", standin, "Bearer test-org_qa_test-admin", Principal{orgB, true}, nil},
		{"test unauthorized", standin, "Bearer test-org_qa_test-unauthorized", Principal{}, errForbidden},
		{"test bad role", standin, "Bearer test-org_qa_test-root", Principal{}, errBadToken},
		{"test unknown org", standin, "Bearer test-org_nope-user", Principal{}, errBadToken},
		{"test outside local", remote, "Bearer test-org_qa_test-user", Principal{}, errBadToken},
		{"stand-in session", standin, "Bearer " + session, Principal{orgA, false}, nil},
		{"stand-in garbage", standin, "Bearer abc.def", Principal{}, errBadToken},
		{"clerk session", clerkAuth, "Bearer clerk-ok", Principal{orgA, false}, nil},
		{"clerk test user", clerkAuth, "Bearer test-org_qa_test-user", Principal{orgB, true}, nil},
		{"clerk bad token", clerkAuth, "Bearer tampered", Principal{}, errBadToken},
		{"clerk no organization", clerkAuth, "Bearer clerk-no-org", Principal{}, errForbidden},
		{"clerk unknown organization", clerkAuth, "Bearer clerk-unknown", Principal{}, errForbidden},
		{"clerk stand-in token", clerkAuth, "Bearer " + session, Principal{}, errBadToken},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest("GET", "/v1/creatives", nil)
			if tt.header != "" {
				r.Header.Set("Authorization", tt.header)
			}
			got, err := tt.auth.Authenticate(r)
			if !errors.Is(err, tt.wantErr) || got != tt.want {
				t.Fatalf("Authenticate = %+v, %v; want %+v, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}
