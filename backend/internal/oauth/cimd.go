package oauth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"syscall"
	"time"

	"gorm.io/gorm/clause"
)

const (
	metadataTimeout  = 5 * time.Second
	metadataMaxBytes = 10 << 10
	metadataCacheTTL = 24 * time.Hour // ponytail: fixed; upgrade path: honour Cache-Control max-age clamped to [5 min, 24 h]
)

// Address ranges refused besides what netip.Addr's methods catch.
var nonPublicPrefixes = []netip.Prefix{
	netip.MustParsePrefix("100.64.0.0/10"), // CGNAT
	netip.MustParsePrefix("0.0.0.0/8"),     // "this network"
}

// publicAddr reports whether a is a public unicast address.
func publicAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsGlobalUnicast() || a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast() {
		return false
	}
	return !slices.ContainsFunc(nonPublicPrefixes, func(p netip.Prefix) bool { return p.Contains(a) })
}

// guardedClient fetches metadata documents: public addresses only (checked per connection after DNS
// resolution, which defeats DNS rebinding), no proxy, no redirects, 5 s timeout.
func guardedClient() *http.Client {
	d := &net.Dialer{
		Timeout: metadataTimeout,
		Control: func(_, address string, _ syscall.RawConn) error {
			ap, err := netip.ParseAddrPort(address)
			if err != nil {
				return err
			}
			if !publicAddr(ap.Addr()) {
				return fmt.Errorf("refusing to connect to non-public address %s", ap.Addr())
			}
			return nil
		},
	}
	return &http.Client{
		Timeout:       metadataTimeout,
		Transport:     &http.Transport{DialContext: d.DialContext, TLSHandshakeTimeout: metadataTimeout}, // Proxy nil on purpose
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// metadataError means the client's metadata document could not be used; URL is safe to show.
type metadataError struct {
	URL string
	Err error
}

func (e *metadataError) Error() string { return fmt.Sprintf("client metadata %s: %v", e.URL, e.Err) }
func (e *metadataError) Unwrap() error { return e.Err }

// checkMetadataURL enforces the URL shape of a metadata-document client_id.
func checkMetadataURL(raw string) (*url.URL, error) {
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return nil, errors.New("not a URL")
	case u.Scheme != "https" || u.Host == "":
		return nil, errors.New("must be an https URL with a host")
	case u.User != nil:
		return nil, errors.New("must not contain userinfo")
	case strings.Contains(raw, "#"):
		return nil, errors.New("must not contain a fragment")
	case u.Path == "" || u.Path == "/":
		return nil, errors.New("must have a path")
	}
	for _, seg := range strings.Split(u.Path, "/") {
		if seg == "." || seg == ".." {
			return nil, errors.New("must not contain . or .. segments")
		}
	}
	return u, nil
}

// metadataClient returns the client whose client_id is the metadata document URL raw, from a cache
// row fresher than 24 h or by fetching and upserting it. A stale row is never used when the fetch fails.
func (s *Server) metadataClient(ctx context.Context, raw string) (*Client, error) {
	c, err := s.loadMetadataClient(ctx, raw)
	if err != nil {
		var me *metadataError
		if errors.As(err, &me) {
			slog.Warn("client metadata document rejected", "url", raw, "err", me.Err)
		}
		return nil, err
	}
	return c, nil
}

func (s *Server) loadMetadataClient(ctx context.Context, raw string) (*Client, error) {
	u, err := checkMetadataURL(raw)
	if err != nil {
		return nil, &metadataError{raw, err}
	}
	if c, err := s.lookupClient(ctx, raw); err == nil && c.Kind == KindMetadataDocument &&
		c.MetadataFetchedAt != nil && time.Since(*c.MetadataFetchedAt) < metadataCacheTTL {
		return c, nil
	} else if err != nil && !errors.Is(err, errUnknownClient) {
		return nil, err
	}

	m, err := s.fetchMetadata(ctx, raw)
	if err != nil {
		return nil, &metadataError{raw, err}
	}
	now := time.Now()
	row := Client{ClientID: raw, Kind: KindMetadataDocument, Name: cleanName(m.ClientName, u.Hostname()),
		RedirectURIs: m.RedirectURIs, MetadataFetchedAt: &now}
	err = s.DB.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "client_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"kind", "name", "redirect_uris", "metadata_fetched_at", "updated_at"}),
	}).Create(&row).Error
	if err != nil {
		return nil, err
	}
	return s.lookupClient(ctx, raw) // the conflicting row keeps its own id
}

// fetchMetadata downloads and validates the document at raw.
func (s *Server) fetchMetadata(ctx context.Context, raw string) (*clientMetadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/json")
	hc := *s.MetadataClient // never follow redirects, whatever client is configured
	hc.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, metadataMaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > metadataMaxBytes {
		return nil, errors.New("document larger than 10 KiB")
	}
	var m clientMetadata
	if err := json.Unmarshal(body, &m); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}
	if m.ClientID != raw {
		return nil, fmt.Errorf("document client_id %q does not equal its URL", m.ClientID)
	}
	if m.TokenEndpointAuthMethod != "" && m.TokenEndpointAuthMethod != "none" {
		return nil, fmt.Errorf("unsupported token_endpoint_auth_method %q", m.TokenEndpointAuthMethod)
	}
	if rerr := m.check(); rerr != nil {
		return nil, rerr
	}
	return &m, nil
}
