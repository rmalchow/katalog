// Command mcp is katalog's MCP server, served under /mcp.
package main

import (
	"fmt"
	"log/slog"
	"net/http"
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	cfg, err := config.LoadMCP()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	slog.SetDefault(server.Logger(cfg.LogFormat, cfg.LogLevel).With("service", "mcp"))
	if err := server.Run(server.Options{Name: "mcp", Addr: cfg.ListenAddr, Grace: cfg.ShutdownGrace}, http.NewServeMux()); err != nil {
		slog.Error("mcp", "err", err)
		os.Exit(1)
	}
}
