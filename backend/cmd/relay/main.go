// Command relay is the browser workbench's network relay: Wisp tunnels at /relay/wisp, the egress
// policy and the auth bridge for katalog.internal (openspec change workbench-relay). It reaches
// Katalog only through the api, with the learner's session, and holds no database credentials and
// no internal secret.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/relay"
	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	cfg, err := config.LoadRelay()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	slog.SetDefault(server.Logger(cfg.LogFormat, cfg.LogLevel).With("service", "relay"))
	if err := run(cfg); err != nil {
		slog.Error("relay", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Relay) error {
	srv, err := relay.New(relay.Options{
		PublicURL: cfg.PublicURL, ExtraOrigins: cfg.ExtraOrigins,
		APIInternalURL: cfg.APIInternalURL, GitInternalURL: cfg.GitInternalURL, MCPInternalURL: cfg.MCPInternalURL,
		Egress: cfg.Egress, Log: slog.Default(),
	})
	if err != nil {
		return err
	}
	egress := cfg.Egress
	if egress == nil {
		egress = relay.DefaultEgress
	}
	slog.Info("egress allowlist", "hosts", egress)
	mux := http.NewServeMux()
	srv.Mount(mux)
	err = server.Run(server.Options{Name: "relay", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace}, mux)
	// Tunnels are hijacked connections, which the HTTP server's drain does not wait for: close them
	// here and give their token revocations the rest of the grace period.
	ctx, cancel := context.WithTimeout(context.Background(), max(cfg.ShutdownGrace, 2*time.Second))
	defer cancel()
	srv.Shutdown(ctx)
	return err
}
