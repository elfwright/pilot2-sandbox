// Command server is the sandbox's HTTP API.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/redis/go-redis/v9"

	"example.com/sandbox/backend/internal/app"
)

func main() {
	log := slog.New(slog.NewTextHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := app.LoadConfig(os.Getenv)
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL())
	if err != nil {
		return err
	}
	defer pool.Close()
	store := &app.PGStore{Pool: pool}

	srv := &app.Server{
		Store:      store,
		Auth:       &app.Authenticator{Local: cfg.Local(), Orgs: store},
		CORSOrigin: cfg.CORSOrigin,
		Log:        log,
	}
	if cfg.RedisAddr != "" {
		rdb := redis.NewClient(&redis.Options{Addr: cfg.RedisAddr})
		defer rdb.Close()
		srv.Cache = &app.RedisCache{Client: rdb, TTL: app.CacheTTL}
	}
	switch cfg.AuthMode {
	case app.AuthModeStandin:
		srv.Sessions = &app.StandinSessions{
			User: cfg.LoginUser, Password: cfg.LoginPassword,
			Key: cfg.SessionSigningKey, OrgID: cfg.StandinOrgID, Now: time.Now,
		}
		srv.Auth.Sessions = srv.Sessions
	case app.AuthModeClerk:
		srv.Auth.Verifier = app.NewClerkVerifier(cfg.ClerkSecretKey, cfg.CORSOrigin)
	}

	httpServer := &http.Server{
		Addr:              net.JoinHostPort(cfg.Host, cfg.Port),
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
	errc := make(chan error, 1)
	go func() { errc <- httpServer.ListenAndServe() }()
	log.Info("listening", "port", cfg.Port, "auth_mode", cfg.AuthMode, "env_type", cfg.EnvType,
		"cache", cfg.RedisAddr != "")

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}
