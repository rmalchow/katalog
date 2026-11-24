// Command mcp is katalog's MCP server, served under /mcp.
package main

import (
	"log/slog"
	"net/http"
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	mux := http.NewServeMux()
	if err := server.Run("mcp", ":8081", mux); err != nil {
		slog.Error("mcp", "err", err)
		os.Exit(1)
	}
}
