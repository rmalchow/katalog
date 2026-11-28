// Package oauth is Katalog's OAuth 2.1 authorization server, personal access tokens and the
// bearer authentication of the api.
package oauth

import (
	"context"
	"net/http"
	"strings"
	"time"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// Provider is an OIDC provider offered on the sign-in page.
type Provider struct{ ID, Name string }

// Config is the part of config.API the oauth package reads.
type Config struct {
	PublicURL  string // no trailing slash
	AccessTTL  time.Duration
	RefreshTTL time.Duration
	Providers  []Provider
}

// Server holds what every oauth handler needs.
type Server struct {
	DB             *gorm.DB
	Cfg            Config
	MetadataClient *http.Client // fetches client metadata documents; guarded default is set by cimd.go
	Sessions       Sessions     // the sign-in and sign-out forms of the OAuth pages; identity.Service in cmd/api
}

// Sessions signs a browser in and out; *identity.Service implements it.
type Sessions interface {
	PasswordSignIn(w http.ResponseWriter, r *http.Request, email, password string) error
	SignOut(w http.ResponseWriter, r *http.Request) error
}

func New(gdb *gorm.DB, cfg Config) *Server {
	return &Server{DB: gdb, Cfg: cfg, MetadataClient: guardedClient()}
}

func (s *Server) issuer() string      { return s.Cfg.PublicURL }
func (s *Server) resourceMCP() string { return s.Cfg.PublicURL + "/mcp" }
func (s *Server) resourceAPI() string { return s.Cfg.PublicURL + "/api" }

// normalizeResource trims one trailing "/" and reports whether the result is one of our resources.
func (s *Server) normalizeResource(r string) (string, bool) {
	r = strings.TrimSuffix(r, "/")
	return r, r == s.resourceMCP() || r == s.resourceAPI()
}

func (s *Server) instanceName(ctx context.Context) (string, error) {
	st, err := instance.Get(ctx, s.DB)
	return st.Name, err
}
