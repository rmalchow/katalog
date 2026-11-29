// Command api is katalog's HTTP API, served under /api.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // time zones for GET /api/v1/me/activity, whatever the image carries

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/attempts"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db"
	"gitlab.rand0m.me/share/katalog/backend/internal/downloads"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/mail"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/navigate"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
	"gitlab.rand0m.me/share/katalog/backend/internal/profiles"
	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
	"gitlab.rand0m.me/share/katalog/backend/internal/search"
	"gitlab.rand0m.me/share/katalog/backend/internal/server"
	"gitlab.rand0m.me/share/katalog/backend/internal/workspaces"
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
	svc := identity.NewService(gdb, sender, identity.Config{PublicURL: cfg.PublicURL, SessionTTL: cfg.SessionTTL, BootstrapAdmins: cfg.BootstrapAdmins,
		CookieDomain: cfg.CookieDomain, ExtraOrigins: cfg.ExtraOrigins})
	oidc := identity.NewOIDC(svc, cfg.OIDC)

	providers := make([]oauth.Provider, len(cfg.OIDC))
	for i, p := range cfg.OIDC {
		providers[i] = oauth.Provider{ID: p.ID, Name: p.Name}
	}
	oauthSrv := oauth.New(gdb, oauth.Config{PublicURL: cfg.PublicURL, AccessTTL: cfg.OAuthAccessTokenTTL,
		RefreshTTL: cfg.OAuthRefreshTokenTTL, Providers: providers})
	oauthSrv.Sessions = svc
	slog.Info("oauth", "oauthIssuer", cfg.PublicURL)
	slog.Info("origins", "adminURL", cfg.PublicURL+"/admin", "cookieDomain", cfg.CookieDomain, "extraOrigins", cfg.ExtraOrigins)
	if os.Getenv("KATALOG_ADMIN_URL") != "" {
		// admin-path design.md Decision 3: the admin app moved to /admin of the public site.
		slog.Warn("KATALOG_ADMIN_URL is no longer read: the admin app is served at /admin of KATALOG_PUBLIC_URL")
	}

	reposSvc := repos.New(gdb, repos.Config{PublicURL: cfg.PublicURL, GitInternalURL: cfg.GitInternalURL, InternalSecret: cfg.InternalSecret})
	slog.Info("git hosting", "enabled", reposSvc.Enabled())
	if !reposSvc.Enabled() {
		slog.Warn("git hosting disabled: set KATALOG_GIT_INTERNAL_URL and KATALOG_INTERNAL_SECRET to enable it")
	}

	katasSvc := katas.New(gdb, reposSvc)
	attemptsSvc := attempts.New(gdb, reposSvc)

	wsSvc := workspaces.New(gdb, reposSvc, workspaces.Config{PublicURL: cfg.PublicURL, CLIInstall: cfg.CLIInstall})
	wsSvc.Register(reposSvc.Policy)

	searchSvc := search.New(gdb, cfg.Search, katasSvc, attemptsSvc)
	katasSvc.OnVersionsAdded(func(context.Context, uuid.UUID) { searchSvc.Poke() })
	if cfg.Search.Enabled() {
		slog.Info("semantic search", "enabled", true, "model", cfg.Search.EmbeddingsModel, "collection", searchSvc.Collection())
	} else {
		slog.Warn("semantic search disabled: set KATALOG_EMBEDDINGS_URL (and KATALOG_QDRANT_URL) to enable it; full-text search still works")
	}
	runCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	go searchSvc.Run(runCtx)
	go attemptsSvc.RunReminders(runCtx)
	notificationsSvc := notifications.New(gdb, sender, cfg.PublicURL) // instance name read per email
	go notificationsSvc.Run(runCtx)
	hub := events.NewHub(cfg.DatabaseURL, slog.Default())
	go hub.Run(runCtx)
	aiSvc := ai.New(gdb, cfg.AI, cfg.SecretsKey)
	aiDone := make(chan struct{})
	go func() { aiSvc.Run(runCtx); close(aiDone) }()
	attemptsSvc.UseAI(aiSvc, hub, cfg.PublicURL) // platform reviews (platform-reviews design.md Decision 1)
	katasSvc.UseAI(aiSvc, hub, cfg.PublicURL)    // kata checks (kata-checks design.md Decision 1)
	katasSvc.UseReviewItems(attemptsSvc)         // the review side of the admin AI submissions list
	go katasSvc.RunCheckSweep(runCtx)
	if cfg.SecretsKey == nil {
		slog.Info("KATALOG_SECRETS_KEY not set: an AI provider key cannot be stored in the admin app")
	}
	questionnairesSvc := questionnaires.New(gdb, hub, reposSvc, cfg.PublicURL)
	go questionnairesSvc.RunSweep(runCtx)

	dl := downloads.Store{Dir: cfg.DownloadsDir}
	if rel, err := dl.Current(); rel != nil {
		slog.Info("cli downloads", "dir", cfg.DownloadsDir, "version", rel.Version)
	} else {
		slog.Warn("cli downloads: no current build, /install.sh answers 503 until one is published", "dir", cfg.DownloadsDir, "err", err)
	}

	api := http.NewServeMux()
	api.Handle("GET /api/v1/instance", instance.Handler(gdb, cfg.CLIInstall, cfg.PublicURL, dl, instance.WithAI(aiSvc.PublicBlock)))
	identity.Mount(api, svc, oidc)
	profiles.Mount(api, gdb)
	oauth.MountAPI(api, oauthSrv)
	repos.MountAPI(api, reposSvc)
	katas.Mount(api, katasSvc)
	attempts.Mount(api, attemptsSvc)
	search.Mount(api, searchSvc)
	workspaces.Mount(api, wsSvc)
	notifications.Mount(api, notificationsSvc)
	questionnaires.Mount(api, questionnairesSvc)
	ai.Mount(api, aiSvc)
	api.Handle("GET /api/v1/events", events.Handler(hub, svc, events.DBPresence{DB: gdb}, events.Heartbeat))
	navigate.Mount(api, navigate.New(gdb, reposSvc, cfg.PublicURL))
	api.HandleFunc("GET /api/v1/schemas/kata-manifest/v1.json", manifest.ServeSchema)
	api.HandleFunc("GET /api/v1/schemas/kata-manifest/v2.json", manifest.ServeSchemaV2)
	api.HandleFunc("/api/v1/", httpx.NotFound)

	mux := http.NewServeMux()
	oauth.MountRoot(mux, oauthSrv, func(h http.Handler) http.Handler { return identity.CrossOrigin(identity.Authenticate(svc, h)) })
	repos.MountInternal(mux, reposSvc)
	downloads.Mount(mux, dl, cfg.PublicURL) // outside /api/v1: no session, no CORS
	// Short links /k/… on www: the session cookie identifies the requester (drafts), no CORS.
	katas.MountShortLinks(mux, katasSvc, func(h http.Handler) http.Handler { return identity.Authenticate(svc, h) })
	mux.Handle("/api/v1/", identity.CrossOrigin(oauthSrv.Authenticate(identity.Authenticate(svc, api), api)))
	seedCtx, cancelSeed := context.WithCancel(ctx)
	defer cancelSeed()
	if reposSvc.Enabled() {
		go wsSvc.Seed(seedCtx)
	}
	err = server.Run(server.Options{Name: "api", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace, Ready: sqlDB.PingContext, OnShutdown: hub.Shutdown}, mux)
	// Let the AI worker fail the job it was running as interrupted before the process exits
	// (ai-cleanups design.md Decision 1).
	stop()
	select {
	case <-aiDone:
	case <-time.After(10 * time.Second):
	}
	return err
}
