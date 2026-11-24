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
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
	"gitlab.rand0m.me/share/katalog/backend/internal/profiles"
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
	slog.Info("instance settings", "name", s.Name, "passwordAuth", s.PasswordAuth, "selfSignup", s.SelfSignup, "profileVisibility", s.ProfileVisibility,
		"profile", cfg.Profile, "note", "stored in the database; KATALOG_* seeds apply only on first start")

	var sender mail.Sender
	if cfg.SMTP.Host != "" {
		sender = mail.NewSMTP(mail.SMTPOptions{Host: cfg.SMTP.Host, Port: cfg.SMTP.Port, TLS: cfg.SMTP.TLS,
			Username: cfg.SMTP.Username, Password: cfg.SMTP.Password, From: cfg.SMTP.From})
	} else {
		sender = mail.NewLog()
		slog.Warn("KATALOG_SMTP_HOST not set: emails are written to the log")
	}
	svc := identity.NewService(gdb, sender, identity.Config{PublicURL: cfg.PublicURL, SessionTTL: cfg.SessionTTL, BootstrapAdmins: cfg.BootstrapAdmins})
	oidc := identity.NewOIDC(svc, cfg.OIDC)

	api := http.NewServeMux()
	api.Handle("GET /api/v1/instance", instance.Handler(gdb))
	identity.Mount(api, svc, oidc)
	profiles.Mount(api, gdb)
	api.HandleFunc("/api/v1/", httpx.NotFound)

	mux := http.NewServeMux()
	mux.Handle("/api/v1/", identity.Protect(svc, api))
	return server.Run(server.Options{Name: "api", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace, Ready: sqlDB.PingContext}, mux)
}
