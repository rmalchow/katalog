package mcpserver

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

const (
	cacheTTL     = 60 * time.Second
	cacheMax     = 10000
	tokenTimeout = 5 * time.Second
)

var errTokenCheck = errors.New("token check unavailable")

// tokenDescription is the answer of GET /api/v1/auth/token.
type tokenDescription struct {
	Kind string `json:"kind"`
	User struct {
		ID     string `json:"id"`
		Handle string `json:"handle"`
	} `json:"user"`
	Scopes    []string  `json:"scopes"`
	Resource  *string   `json:"resource"`
	ClientID  *string   `json:"clientId"`
	Name      string    `json:"name,omitempty"`
	ExpiresAt time.Time `json:"expiresAt"`
}

type cacheEntry struct {
	info  *auth.TokenInfo
	until time.Time
}

// verifier checks bearer tokens against the api and caches successes briefly.
type verifier struct {
	api      *apiClient
	resource string
	now      func() time.Time
	mu       sync.Mutex
	cache    map[[32]byte]cacheEntry
}

func newVerifier(api *apiClient, resource string) *verifier {
	return &verifier{api: api, resource: resource, now: time.Now, cache: map[[32]byte]cacheEntry{}}
}

// Verify is an auth.TokenVerifier.
func (v *verifier) Verify(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
	key := sha256.Sum256([]byte(token))
	v.mu.Lock()
	e, ok := v.cache[key]
	v.mu.Unlock()
	if ok && v.now().Before(e.until) {
		return e.info, nil
	}

	d, err := v.check(ctx, token)
	if err != nil {
		return nil, err
	}
	if d.Kind == "oauth" && d.Resource != nil && *d.Resource != v.resource {
		return nil, fmt.Errorf("%w: token is for %s", auth.ErrInvalidToken, *d.Resource)
	}
	info := &auth.TokenInfo{Scopes: d.Scopes, Expiration: d.ExpiresAt, UserID: d.User.ID, Extra: map[string]any{"description": d}}

	now := v.now()
	until := now.Add(cacheTTL)
	if d.ExpiresAt.Before(until) {
		until = d.ExpiresAt
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(v.cache) >= cacheMax {
		for k, e := range v.cache {
			if !now.Before(e.until) {
				delete(v.cache, k)
			}
		}
		// ponytail: clear-when-full, not LRU; a burst of over 10 000 distinct live tokens per minute
		// costs one extra api call each, which is fine at our scale. Upgrade: an LRU if metrics ever show churn.
		if len(v.cache) >= cacheMax {
			clear(v.cache)
		}
	}
	v.cache[key] = cacheEntry{info, until}
	return info, nil
}

// check asks the api to describe the token. Never logs the token.
func (v *verifier) check(ctx context.Context, token string) (*tokenDescription, error) {
	ctx, cancel := context.WithTimeout(ctx, tokenTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, v.api.base+"/api/v1/auth/token", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "katalog-mcp")
	resp, err := v.api.http.Do(req)
	if err != nil {
		slog.Warn("token check failed", "err", err)
		return nil, errTokenCheck
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized {
		return nil, auth.ErrInvalidToken
	}
	if resp.StatusCode != http.StatusOK {
		slog.Warn("token check answered unexpectedly", "status", resp.StatusCode)
		return nil, errTokenCheck
	}
	var d tokenDescription
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&d); err != nil || d.User.ID == "" {
		slog.Warn("token check answer unusable", "err", err)
		return nil, errTokenCheck
	}
	return &d, nil
}

// evict drops the cached check of the token in an Authorization header value.
func (v *verifier) evict(authorization string) {
	token := authorization
	if len(token) >= 7 && strings.EqualFold(token[:7], "Bearer ") {
		token = token[7:]
	}
	key := sha256.Sum256([]byte(token))
	v.mu.Lock()
	delete(v.cache, key)
	v.mu.Unlock()
}
