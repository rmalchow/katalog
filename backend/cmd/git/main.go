// Command git is katalog's git server, served under /git.
package main

import (
	"fmt"
	"log/slog"
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/gitserver"
	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	// git runs the hooks as `<this binary> hook <name>`; they need no config, only the hook environment.
	if len(os.Args) > 1 && os.Args[1] == "hook" {
		if len(os.Args) != 3 {
			fmt.Fprintln(os.Stderr, "usage: git hook <name>")
			os.Exit(2)
		}
		os.Exit(gitserver.RunHook(os.Args[2], os.Stdin, os.Stderr, os.Getenv, nil))
	}
	cfg, err := config.LoadGit()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	slog.SetDefault(server.Logger(cfg.LogFormat, cfg.LogLevel).With("service", "git"))
	if err := run(cfg); err != nil {
		slog.Error("git", "err", err)
		os.Exit(1)
	}
}

func run(cfg config.Git) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	srv, err := gitserver.New(gitserver.Options{RepoRoot: cfg.RepoRoot, APIURL: cfg.APIInternalURL,
		Secret: cfg.InternalSecret, MaxPushBytes: cfg.MaxPushBytes, HookCommand: []string{exe, "hook"}})
	if err != nil {
		return fmt.Errorf("git server: %w", err)
	}
	defer srv.Close()
	return server.Run(server.Options{Name: "git", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace, Ready: srv.Ready}, srv.Mux())
}
