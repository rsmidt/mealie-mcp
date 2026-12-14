package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/rsmidt/mealie-mcp/internal/auth"
	"github.com/rsmidt/mealie-mcp/internal/config"
	"github.com/rsmidt/mealie-mcp/internal/mealie"
	"github.com/rsmidt/mealie-mcp/internal/server"
)

var version = "dev"

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("exiting", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var ready atomic.Bool
	errc := make(chan error, 2)
	ops := newServer(cfg.OpsAddr, opsHandler(&ready))
	go func() { errc <- ops.ListenAndServe() }()

	public, err := newPublicServer(ctx, cfg, log)
	if err != nil {
		return errors.Join(err, ops.Close())
	}
	if public != nil {
		go func() { errc <- public.ListenAndServe() }()
		ready.Store(true)
		log.Info("listening", "addr", cfg.ListenAddr, "ops_addr", cfg.OpsAddr, "resource", cfg.ResourceURL, "version", version)
	}

	select {
	case err = <-errc:
	case <-ctx.Done():
	}
	ready.Store(false)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	for _, srv := range []*http.Server{public, ops} {
		if srv == nil {
			continue
		}
		if serr := srv.Shutdown(shutdownCtx); serr != nil {
			err = errors.Join(err, serr)
		}
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// newPublicServer returns nil without an error if ctx is cancelled while Mealie is being checked.
func newPublicServer(ctx context.Context, cfg *config.Config, log *slog.Logger) (*http.Server, error) {
	verifier, err := auth.NewVerifier(ctx, cfg.Issuer, cfg.ResourceURL, cfg.AllowedClientIDs, log)
	if err != nil {
		return nil, err
	}
	client := mealie.NewClient(cfg.MealieURL, cfg.MealieToken)
	// Tools only become reachable once the token is known not to be an admin token.
	if err := checkMealie(ctx, log, client); err != nil || ctx.Err() != nil {
		return nil, err
	}
	handler, err := server.New(server.Options{
		ResourceURL: cfg.ResourceURL,
		Issuer:      cfg.Issuer,
		Verifier:    verifier,
		Mealie:      client,
		Logger:      log,
		Version:     version,
	})
	if err != nil {
		return nil, err
	}
	return newServer(cfg.ListenAddr, handler), nil
}

func newServer(addr string, h http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           h,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}
}

func opsHandler(ready *atomic.Bool) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /livez", func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNoContent) })
	// Ready once Mealie has been checked; later Mealie outages are reported by the tools
	// themselves, since taking the pod out of rotation would only turn them into connection errors.
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, _ *http.Request) {
		if !ready.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.Handle("GET /metrics", promhttp.Handler())
	return mux
}

// checkMealie retries until Mealie answers, and fails if the configuration is unsafe or unsupported.
func checkMealie(ctx context.Context, log *slog.Logger, c *mealie.Client) error {
	delay := 2 * time.Second
	for {
		status, err := c.Check(ctx)
		switch {
		case err == nil:
			log.Info("connected to mealie", "version", status.Version.String(), "user", status.User.Username)
			if !status.User.CanOrganize {
				log.Warn("the mealie user lacks the 'can organize' permission; creating foods, units and tags will fail")
			}
			return nil
		case errors.Is(err, mealie.ErrAdminToken), status.Version.Raw != "" && !status.Version.AtLeast(mealie.MinVersion):
			return err
		}
		log.Warn("mealie check failed, retrying", "err", err, "in", delay.String())
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(delay):
		}
		delay = min(delay*2, time.Minute)
	}
}
