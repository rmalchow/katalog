// Command api is katalog's HTTP API, served under /api.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	cfg, err := config.LoadAPI()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	slog.SetDefault(server.Logger(cfg.LogFormat, cfg.LogLevel).With("service", "api"))
	if err := run(cfg); err != nil {
		slog.Error("api", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.API) error {
	ctx := context.Background()
	gdb, err := db.Open(cfg.DatabaseURL, cfg.LogLevel)
	if err != nil {
		return fmt.Errorf("open database: %w", err)
	}
	sqlDB, err := gdb.DB()
	if err != nil {
		return err
	}
	if cfg.Migrate {
		if err := db.Migrate(ctx, sqlDB); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	if err := instance.EnsureSeeded(ctx, gdb, cfg.Instance); err != nil {
		return fmt.Errorf("seed instance settings: %w", err)
	}
	s, err := instance.Get(ctx, gdb)
	if err != nil {
		return fmt.Errorf("read instance settings: %w", err)
	}
	slog.Info("instance settings", "name", s.Name, "passwordAuth", s.PasswordAuth, "selfSignup", s.SelfSignup,
		"profile", cfg.Profile, "note", "stored in the database; KATALOG_* seeds apply only on first start")

	mux := http.NewServeMux()
	mux.Handle("GET /api/v1/instance", instance.Handler(gdb))
	mux.HandleFunc("/api/v1/", httpx.NotFound)
	return server.Run(server.Options{Name: "api", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace, Ready: sqlDB.PingContext}, mux)
}
