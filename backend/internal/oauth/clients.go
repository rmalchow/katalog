package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

const (
	maxRedirectURIs   = 10
	maxClientName     = 100
	maxRegisterBody   = 16 << 10
	dynamicClientTTL  = 7 * 24 * time.Hour
	defaultClientName = "Unnamed application"
)

// Schemes a redirect URI may never use: they execute or embed content, or name local resources.
var blockedSchemes = []string{"javascript", "data", "file", "vbscript", "about", "blob"}

// validRedirectURI accepts https URLs with a host, http loopback URLs and private-use schemes, never a fragment.
func validRedirectURI(s string) error {
	u, err := url.Parse(s)
	if err != nil {
		return fmt.Errorf("redirect URI %q is not a URL", s)
	}
	if strings.Contains(s, "#") {
		return fmt.Errorf("redirect URI %q must not contain a fragment", s)
	}
	switch scheme := strings.ToLower(u.Scheme); {
	case scheme == "":
		return fmt.Errorf("redirect URI %q has no scheme", s)
	case scheme == "https":
		if u.Hostname() == "" {
			return fmt.Errorf("redirect URI %q has no host", s)
		}
	case scheme == "http":
		if !isLoopbackHost(u.Hostname()) {
			return fmt.Errorf("redirect URI %q: http is allowed only for localhost, 127.0.0.1 and [::1]", s)
		}
	case slices.Contains(blockedSchemes, scheme):
		return fmt.Errorf("redirect URI %q uses a forbidden scheme", s)
	}
	return nil
}

func isLoopbackHost(h string) bool { return h == "localhost" || h == "127.0.0.1" || h == "::1" }

// matchRedirectURI compares exactly, except that the port is ignored when both are http loopback URIs
// with the same host (RFC 8252 §7.3).
func matchRedirectURI(registered []string, requested string) bool {
	if slices.Contains(registered, requested) {
		return true
	}
	req, ok := loopbackWithoutPort(requested)
	if !ok {
		return false
	}
	for _, r := range registered {
		if reg, ok := loopbackWithoutPort(r); ok && reg == req {
			return true
		}
	}
	return false
}

// loopbackWithoutPort returns an http loopback URI with its port removed.
func loopbackWithoutPort(s string) (string, bool) {
	u, err := url.Parse(s)
	if err != nil || u.Scheme != "http" || !isLoopbackHost(u.Hostname()) {
		return "", false
	}
	u.Host = u.Hostname()
	if strings.Contains(u.Host, ":") {
		u.Host = "[" + u.Host + "]"
	}
	return u.String(), true
}

// registrationError is an RFC 7591 error ({"error","error_description"}).
type registrationError struct{ Code, Description string }

func (e *registrationError) Error() string { return e.Code + ": " + e.Description }

func writeRegistrationError(w http.ResponseWriter, err *registrationError) {
	httpx.WriteJSON(w, http.StatusBadRequest, map[string]string{"error": err.Code, "error_description": err.Description})
}

// clientMetadata is the part of RFC 7591 client metadata we read, shared by registration and
// metadata documents. Unknown fields are ignored.
type clientMetadata struct {
	ClientID                string   `json:"client_id"`
	ClientName              string   `json:"client_name"`
	RedirectURIs            []string `json:"redirect_uris"`
	GrantTypes              []string `json:"grant_types"`
	ResponseTypes           []string `json:"response_types"`
	TokenEndpointAuthMethod string   `json:"token_endpoint_auth_method"`
}

// check validates redirect URIs, grant types and response types.
func (m *clientMetadata) check() *registrationError {
	if n := len(m.RedirectURIs); n < 1 || n > maxRedirectURIs {
		return &registrationError{"invalid_redirect_uri", fmt.Sprintf("between 1 and %d redirect_uris are required", maxRedirectURIs)}
	}
	for _, u := range m.RedirectURIs {
		if err := validRedirectURI(u); err != nil {
			return &registrationError{"invalid_redirect_uri", err.Error()}
		}
	}
	if m.GrantTypes != nil {
		if !slices.Contains(m.GrantTypes, "authorization_code") {
			return &registrationError{"invalid_client_metadata", "grant_types must include authorization_code"}
		}
		for _, g := range m.GrantTypes {
			if g != "authorization_code" && g != "refresh_token" {
				return &registrationError{"invalid_client_metadata", fmt.Sprintf("unsupported grant type %q", g)}
			}
		}
	}
	if m.ResponseTypes != nil && !slices.Equal(m.ResponseTypes, []string{"code"}) {
		return &registrationError{"invalid_client_metadata", `response_types must be ["code"]`}
	}
	return nil
}

// cleanName trims, drops control characters and cuts to 100 characters; empty becomes def.
func cleanName(s, def string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, s)
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > maxClientName {
		s = strings.TrimSpace(string(r[:maxClientName]))
	}
	if s == "" {
		return def
	}
	return s
}

// Register handles POST /oauth/register (RFC 7591), unauthenticated.
func (s *Server) Register(w http.ResponseWriter, r *http.Request) {
	var m clientMetadata
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxRegisterBody)).Decode(&m); err != nil {
		writeRegistrationError(w, &registrationError{"invalid_client_metadata", "request body must be a JSON object of at most 16 KiB"})
		return
	}
	if rerr := m.check(); rerr != nil {
		writeRegistrationError(w, rerr)
		return
	}
	id, err := uuid.NewV7()
	if err != nil {
		httpx.Internal(w, err)
		return
	}
	c := Client{ClientID: id.String(), Kind: KindDynamic, Name: cleanName(m.ClientName, defaultClientName), RedirectURIs: m.RedirectURIs}
	c.ID = id
	ctx := r.Context()
	if err := s.sweepDynamicClients(ctx); err != nil {
		httpx.Internal(w, err)
		return
	}
	if err := s.DB.WithContext(ctx).Create(&c).Error; err != nil {
		httpx.Internal(w, err)
		return
	}
	// RFC 7591 §3.2.1: the server may replace requested values; every client is public and gets refresh tokens.
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"client_id":                  c.ClientID,
		"client_id_issued_at":        c.CreatedAt.Unix(),
		"client_name":                c.Name,
		"redirect_uris":              []string(c.RedirectURIs),
		"grant_types":                []string{"authorization_code", "refresh_token"},
		"response_types":             []string{"code"},
		"token_endpoint_auth_method": "none",
	})
}

// sweepDynamicClients deletes dynamic clients older than 7 days that never got a grant.
// ponytail: unindexed sweep on each registration; upgrade path: periodic job.
func (s *Server) sweepDynamicClients(ctx context.Context) error {
	return s.DB.WithContext(ctx).Exec(`DELETE FROM oauth_clients c WHERE c.kind = ? AND c.created_at < ?
		AND NOT EXISTS (SELECT 1 FROM oauth_grants g WHERE g.client_id = c.id)`,
		KindDynamic, time.Now().Add(-dynamicClientTTL)).Error
}

// errUnknownClient means the client_id names no client.
var errUnknownClient = errors.New("unknown client")

// resolveClient finds a client for the authorization endpoint: https URLs are metadata documents
// (fetched when not freshly cached, error *metadataError), anything else is looked up.
func (s *Server) resolveClient(ctx context.Context, clientID string) (*Client, error) {
	if strings.HasPrefix(clientID, "https://") {
		return s.metadataClient(ctx, clientID)
	}
	return s.lookupClient(ctx, clientID)
}

// lookupClient reads a client row by client_id without fetching anything (for the token endpoint).
// The workbench client is unknown here: authorization, device and token requests naming it are
// refused as for an unknown client (its tokens come only from the workbench token endpoint).
func (s *Server) lookupClient(ctx context.Context, clientID string) (*Client, error) {
	if clientID == WorkbenchClientID {
		return nil, errUnknownClient
	}
	var c Client
	err := s.DB.WithContext(ctx).Where("client_id = ?", clientID).Take(&c).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, errUnknownClient
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}
