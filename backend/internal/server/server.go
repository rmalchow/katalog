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

// Options configures Run. Ready, if non-nil, is called by /readyz.
type Options struct {
	Name  string
	Addr  string
	Grace time.Duration
	Ready func(context.Context) error
	// OnShutdown, if non-nil, runs when the drain starts, so long-lived handlers (streams) can
	// return instead of holding the drain open until Grace.
	OnShutdown func()
}

// Run serves mux on o.Addr until SIGINT or SIGTERM, then drains for o.Grace.
// It logs through slog.Default; the caller sets that.
func Run(o Options, mux *http.ServeMux) error {
	log := slog.Default()

	mux.HandleFunc("GET /livez", ok)
	mux.HandleFunc("GET /readyz", readyz(o.Ready))

	srv := &http.Server{Addr: o.Addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	if o.OnShutdown != nil {
		srv.RegisterOnShutdown(o.OnShutdown)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("listening", "addr", o.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Info("draining", "grace", o.Grace)
	sctx, cancel := context.WithTimeout(context.Background(), o.Grace)
	defer cancel()
	if err := srv.Shutdown(sctx); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Logger builds a logger writing to stderr: format "text" or JSON otherwise.
func Logger(format string, level slog.Level) *slog.Logger {
	opts := &slog.HandlerOptions{Level: level}
	if strings.EqualFold(format, "text") {
		return slog.New(slog.NewTextHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewJSONHandler(os.Stderr, opts))
}

// readyz answers 200 when ready is nil or returns nil within 2s, else 503.
func readyz(ready func(context.Context) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ready != nil {
			ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
			defer cancel()
			if err := ready(ctx); err != nil {
				w.Header().Set("Content-Type", "text/plain; charset=utf-8")
				w.WriteHeader(http.StatusServiceUnavailable)
				_, _ = w.Write([]byte("not ready\n"))
				return
			}
		}
		ok(w, r)
	}
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}
