// Command api is katalog's HTTP API, served under /api.
package main

import (
	"log/slog"
	"net/http"
	"os"

	"gitlab.rand0m.me/share/katalog/backend/internal/server"
)

func main() {
	mux := http.NewServeMux()
	if err := server.Run("api", ":8080", mux); err != nil {
		slog.Error("api", "err", err)
		os.Exit(1)
	}
}
