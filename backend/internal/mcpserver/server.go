package mcpserver

import (
	"errors"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Options configure the MCP handler. Both URLs are absolute and carry no trailing slash.
type Options struct {
	PublicURL string // the resource is PublicURL + "/mcp"
	APIURL    string // the api's internal address

	// Test hooks (zero: production values): per-call api limit, and the unit and grace of the wait tool's limit.
	timeout, waitUnit, waitGrace time.Duration
}

// New returns the handler to mount at exactly "/mcp".
func New(o Options) (http.Handler, error) {
	if o.PublicURL == "" || o.APIURL == "" {
		return nil, errors.New("mcpserver: PublicURL and APIURL are required")
	}
	srv := mcp.NewServer(&mcp.Implementation{Name: "katalog", Title: "Katalog", Version: version()},
		&mcp.ServerOptions{Instructions: instructions})
	api := newAPIClient(o.APIURL)
	if o.timeout > 0 {
		api.timeout, api.waitUnit, api.waitGrace = o.timeout, o.waitUnit, o.waitGrace
	}
	v := newVerifier(api, o.PublicURL+"/mcp")
	registerTools(srv, api, v, o.PublicURL)
	registerPrompt(srv)

	// The SDK's DNS-rebinding check only fires when the connection's local address is loopback and
	// the Host is not; behind Traefik the container address is never loopback, so the default stays.
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv },
		&mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, Logger: slog.Default()})
	return auth.RequireBearerToken(v.Verify, &auth.RequireBearerTokenOptions{
		ResourceMetadataURL: o.PublicURL + "/.well-known/oauth-protected-resource/mcp",
		Scopes:              []string{"katalog"},
	})(h), nil
}

func version() string {
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}
