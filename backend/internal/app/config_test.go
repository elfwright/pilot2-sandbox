package app

import (
	"strings"
	"testing"
)

func env(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func standinEnv() map[string]string {
	return map[string]string{
		"ENV_TYPE":            "local",
		"AUTH_MODE":           "standin",
		"SESSION_SIGNING_KEY": strings.Repeat("a", 64),
		"QA_LOGIN_USER":       "qa-tester@example.test",
		"QA_LOGIN_PASSWORD":   "a-long-test-password",
		"STANDIN_ORG_ID":      orgA,
	}
}

func TestLoadConfig(t *testing.T) {
	tests := []struct {
		name    string
		change  map[string]string
		wantErr string
	}{
		{"stand-in, local", nil, ""},
		{"stand-in outside local", map[string]string{"ENV_TYPE": "production"}, "unless ENV_TYPE=local"},
		{"stand-in, no ENV_TYPE", map[string]string{"ENV_TYPE": ""}, "unless ENV_TYPE=local"},
		{"stand-in without signing key", map[string]string{"SESSION_SIGNING_KEY": ""}, "SESSION_SIGNING_KEY"},
		{"stand-in with a short key", map[string]string{"SESSION_SIGNING_KEY": "short"}, "SESSION_SIGNING_KEY"},
		{"stand-in without password", map[string]string{"QA_LOGIN_PASSWORD": ""}, "QA_LOGIN_PASSWORD"},
		{"stand-in without organization", map[string]string{"STANDIN_ORG_ID": "qa"}, "STANDIN_ORG_ID"},
		{"clerk without secret", map[string]string{"AUTH_MODE": "clerk"}, "CLERK_SECRET_KEY"},
		{"clerk without CORS_ORIGIN", map[string]string{"AUTH_MODE": "clerk", "CLERK_SECRET_KEY": "sk_test_x"}, "CORS_ORIGIN"},
		{"clerk", map[string]string{"AUTH_MODE": "clerk", "CLERK_SECRET_KEY": "sk_test_x",
			"CORS_ORIGIN": "http://localhost:9000", "ENV_TYPE": "production"}, ""},
		{"unknown mode", map[string]string{"AUTH_MODE": "none"}, "unknown AUTH_MODE"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kv := standinEnv()
			for k, v := range tt.change {
				kv[k] = v
			}
			_, err := LoadConfig(env(kv))
			if tt.wantErr == "" && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if tt.wantErr != "" && (err == nil || !strings.Contains(err.Error(), tt.wantErr)) {
				t.Fatalf("error = %v, want one naming %q", err, tt.wantErr)
			}
		})
	}
}

func TestLoadConfigRedisAndDatabase(t *testing.T) {
	kv := standinEnv()
	c, err := LoadConfig(env(kv))
	if err != nil {
		t.Fatal(err)
	}
	if c.RedisAddr != "" {
		t.Fatalf("RedisAddr = %q without REDIS_HOST, want empty (no cache)", c.RedisAddr)
	}
	if c.Port != "8082" {
		t.Fatalf("Port = %q, want 8082", c.Port)
	}
	kv["REDIS_HOST"] = "127.0.0.1"
	kv["DB_PASSWORD"] = "p@ss word"
	c, _ = LoadConfig(env(kv))
	if c.RedisAddr != "127.0.0.1:6379" {
		t.Fatalf("RedisAddr = %q", c.RedisAddr)
	}
	if want := "postgres://rls_user:p%40ss%20word@127.0.0.1:5432/sandbox?sslmode=disable"; c.DatabaseURL() != want {
		t.Fatalf("DatabaseURL = %q, want %q", c.DatabaseURL(), want)
	}
}
