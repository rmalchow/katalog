// Package server runs an HTTP server the way every katalog binary does: a
// liveness and a readiness probe beside the binary's own routes, structured
// logs, and a graceful drain on SIGINT/SIGTERM.
package server

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"
)

// Run serves mux on KATALOG_LISTEN_ADDR (default def) until SIGINT or
// SIGTERM, then drains for KATALOG_SHUTDOWN_GRACE (default 5s).
func Run(name, def string, mux *http.ServeMux) error {
	log := Logger().With("service", name)
	slog.SetDefault(log)

	mux.HandleFunc("GET /livez", ok)
	mux.HandleFunc("GET /readyz", ok)

	addr := Env("KATALOG_LISTEN_ADDR", def)
	grace, err := time.ParseDuration(Env("KATALOG_SHUTDOWN_GRACE", "5s"))
	if err != nil {
		return err
	}

	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("draining", "grace", grace)
	sctx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Env returns the environment variable key, or def when it is unset or empty.
func Env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// Logger builds the logger from KATALOG_LOG_FORMAT (text|json) and
// KATALOG_LOG_LEVEL (debug|info|warn|error).
func Logger() *slog.Logger {
	var level slog.Level
	if err := level.UnmarshalText([]byte(Env("KATALOG_LOG_LEVEL", "info"))); err != nil {
		level = slog.LevelInfo
	}
	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(Env("KATALOG_LOG_FORMAT", "json"), "text") {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
