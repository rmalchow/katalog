package oauth

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode"

	"gitlab.rand0m.me/share/katalog/backend/internal/db"
)

const (
	userCodeAlphabet     = "BCDFGHJKLMNPQRSTVWXZ" // RFC 8628 §6.1: no vowels, no look-alikes
	userCodeLen          = 8
	deviceCodeTTL        = 600 * time.Second
	devicePollInterval   = 5 // seconds
	deviceMaxInterval    = 60
	deviceSweepAfter     = time.Hour
	deviceCodeGrantType  = "urn:ietf:params:oauth:grant-type:device_code"
	deviceBuiltinClient  = "katalog-cli"
	userCodeInsertTries  = 5
	userCodeUniqueConstr = "oauth_device_authorizations_user_code_key"
)

// newUserCode returns 8 uniformly random letters from userCodeAlphabet (about 34.6 bits). A variable
// so the collision retry can be tested.
var newUserCode = func() string {
	out := make([]byte, 0, userCodeLen)
	b := make([]byte, 16)
	for len(out) < userCodeLen {
		_, _ = rand.Read(b) // crypto/rand.Read never fails
		for _, c := range b {
			// 240 = 12·20: rejecting larger bytes keeps every letter equally likely.
			if c < 240 && len(out) < userCodeLen {
				out = append(out, userCodeAlphabet[int(c)%len(userCodeAlphabet)])
			}
		}
	}
	return string(out)
}

// normalizeUserCode upper-cases s, drops everything that is not a letter and reports whether exactly
// 8 letters from the alphabet remain: "wdjb mjht" and "WDJB-MJHT" both give "WDJBMJHT".
func normalizeUserCode(s string) (string, bool) {
	s = strings.Map(func(r rune) rune {
		if !unicode.IsLetter(r) {
			return -1
		}
		return unicode.ToUpper(r)
	}, s)
	if len(s) != userCodeLen || strings.Trim(s, userCodeAlphabet) != "" {
		return "", false
	}
	return s, true
}

// formatUserCode presents a normalised code as two groups of four: "WDJB-MJHT".
func formatUserCode(c string) string { return c[:4] + "-" + c[4:] }

// DeviceAuthorization serves POST /oauth/device_authorization (RFC 8628 §3.1). Only katalog-cli may
// use it; scope and resource follow the authorization request rules.
func (s *Server) DeviceAuthorization(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	h.Set("Cache-Control", "no-store")
	h.Set("Pragma", "no-cache")
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if err := r.ParseForm(); err != nil {
		writeOAuthError(w, newOAuthError("invalid_request", "the body must be application/x-www-form-urlencoded"))
		return
	}
	f := r.PostForm
	clientID := f.Get("client_id")
	if clientID == "" {
		writeOAuthError(w, newOAuthError("invalid_request", "client_id is required"))
		return
	}
	ctx := r.Context()
	client, err := s.lookupClient(ctx, clientID)
	switch {
	case errors.Is(err, errUnknownClient):
		writeOAuthError(w, newOAuthError("invalid_client", "unknown client_id"))
		return
	case err != nil:
		writeOAuthError(w, err)
		return
	case client.Kind != KindBuiltin || client.ClientID != deviceBuiltinClient:
		writeOAuthError(w, newOAuthError("unauthorized_client", "only the Katalog CLI may use the device authorization grant"))
		return
	}
	var resource *string
	if rs := f["resource"]; len(rs) > 1 {
		writeOAuthError(w, newOAuthError("invalid_target", "at most one resource is allowed"))
		return
	} else if len(rs) == 1 {
		res, ok := s.normalizeResource(rs[0])
		if !ok {
			writeOAuthError(w, newOAuthError("invalid_target", "unknown resource"))
			return
		}
		resource = &res
	}
	if err := s.sweepDeviceAuthorizations(ctx); err != nil {
		writeOAuthError(w, err)
		return
	}
	deviceCode, hash := newSecret(prefixDevice)
	d := DeviceAuthorization{
		DeviceCodeHash: hash, ClientID: client.ID, Scopes: parseScopes(f.Get("scope")), Resource: resource,
		Status: DevicePending, IntervalSeconds: devicePollInterval, ExpiresAt: time.Now().Add(deviceCodeTTL),
	}
	for try := 1; ; try++ {
		d.UserCode = newUserCode()
		err = s.DB.WithContext(ctx).Create(&d).Error
		if c, dup := db.UniqueViolation(err); !dup || c != userCodeUniqueConstr || try == userCodeInsertTries {
			break
		}
	}
	if err != nil {
		writeOAuthError(w, err)
		return
	}
	verify := s.Cfg.PublicURL + "/device"
	userCode := formatUserCode(d.UserCode)
	h.Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"device_code":               deviceCode,
		"user_code":                 userCode,
		"verification_uri":          verify,
		"verification_uri_complete": verify + "?user_code=" + url.QueryEscape(userCode),
		"expires_in":                int(deviceCodeTTL.Seconds()),
		"interval":                  devicePollInterval,
	})
}

// sweepDeviceAuthorizations deletes device authorizations expired more than an hour ago.
// ponytail: runs on each device authorization request (indexed on expires_at), like the code and
// dynamic client sweeps; upgrade path: a periodic job if requests become rare and rows linger.
func (s *Server) sweepDeviceAuthorizations(ctx context.Context) error {
	return s.DB.WithContext(ctx).Where("expires_at < ?", time.Now().Add(-deviceSweepAfter)).Delete(&DeviceAuthorization{}).Error
}
