package app

import (
	"errors"
	"fmt"
	"net"
	"net/url"
)

// Config is everything the server reads from its environment.
type Config struct {
	Host       string // empty: every interface
	Port       string
	EnvType    string
	AuthMode   string
	CORSOrigin string

	DBHost, DBPort, DBName, DBUser, DBPassword string

	// RedisAddr is empty when REDIS_HOST is unset: the server then reads without a cache.
	RedisAddr string

	LoginUser, LoginPassword string
	SessionSigningKey        []byte
	StandinOrgID             string

	ClerkSecretKey string
}

const (
	AuthModeStandin = "standin"
	AuthModeClerk   = "clerk"
)

// Local reports whether this is a developer's or QA's machine, the only place where test
// tokens and the stand-in login are accepted.
func (c Config) Local() bool { return c.EnvType == "local" }

// LoadConfig reads the configuration and refuses one the server must not start with.
func LoadConfig(getenv func(string) string) (Config, error) {
	get := func(name, fallback string) string {
		if v := getenv(name); v != "" {
			return v
		}
		return fallback
	}
	c := Config{
		Host:           getenv("HOST"),
		Port:           get("PORT", "8082"),
		EnvType:        getenv("ENV_TYPE"),
		AuthMode:       get("AUTH_MODE", AuthModeStandin),
		CORSOrigin:     getenv("CORS_ORIGIN"),
		DBHost:         get("DB_HOST", "127.0.0.1"),
		DBPort:         get("DB_PORT", "5432"),
		DBName:         get("DB_NAME", "sandbox"),
		DBUser:         get("DB_USER", "rls_user"),
		DBPassword:     getenv("DB_PASSWORD"),
		LoginUser:      getenv("QA_LOGIN_USER"),
		LoginPassword:  getenv("QA_LOGIN_PASSWORD"),
		StandinOrgID:   getenv("STANDIN_ORG_ID"),
		ClerkSecretKey: getenv("CLERK_SECRET_KEY"),
	}
	if host := getenv("REDIS_HOST"); host != "" {
		c.RedisAddr = net.JoinHostPort(host, get("REDIS_PORT", "6379"))
	}
	c.SessionSigningKey = []byte(getenv("SESSION_SIGNING_KEY"))

	switch c.AuthMode {
	case AuthModeStandin:
		if !c.Local() {
			return Config{}, errors.New("AUTH_MODE=standin is refused unless ENV_TYPE=local")
		}
		if len(c.SessionSigningKey) < 32 {
			return Config{}, errors.New("AUTH_MODE=standin needs SESSION_SIGNING_KEY, at least 32 characters")
		}
		if c.LoginUser == "" || c.LoginPassword == "" {
			return Config{}, errors.New("AUTH_MODE=standin needs QA_LOGIN_USER and QA_LOGIN_PASSWORD")
		}
		if !isUUID(c.StandinOrgID) {
			return Config{}, errors.New("AUTH_MODE=standin needs STANDIN_ORG_ID, an organization id")
		}
	case AuthModeClerk:
		if c.ClerkSecretKey == "" {
			return Config{}, errors.New("AUTH_MODE=clerk needs CLERK_SECRET_KEY")
		}
		if c.CORSOrigin == "" {
			return Config{}, errors.New("AUTH_MODE=clerk needs CORS_ORIGIN: a token's authorized party must be the frontend's origin")
		}
	default:
		return Config{}, fmt.Errorf("unknown AUTH_MODE %q (standin or clerk)", c.AuthMode)
	}
	return c, nil
}

// DatabaseURL is the application role's connection string. Row-level security applies to it.
func (c Config) DatabaseURL() string {
	u := url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(c.DBUser, c.DBPassword),
		Host:     net.JoinHostPort(c.DBHost, c.DBPort),
		Path:     "/" + c.DBName,
		RawQuery: "sslmode=disable",
	}
	return u.String()
}
