package oauth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
)

const maxFormBytes = 1 << 16

// Token serves POST /oauth/token (RFC 6749 §3.2): authorization_code, refresh_token and device_code
// grants for public clients. Errors are RFC 6749 §5.2 JSON, not the /api/v1 envelope.
func (s *Server) Token(w http.ResponseWriter, r *http.Request) {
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
	// ponytail: no metadata refetch here; the row exists since the authorize step.
	client, err := s.lookupClient(r.Context(), clientID)
	if err != nil {
		if errors.Is(err, errUnknownClient) {
			writeOAuthError(w, newOAuthError("invalid_client", "unknown client_id"))
			return
		}
		writeOAuthError(w, err)
		return
	}
	var resource *string
	if f.Has("resource") {
		v := f.Get("resource")
		resource = &v
	}
	var pair TokenPair
	switch f.Get("grant_type") {
	case "authorization_code":
		code, redirectURI, verifier := f.Get("code"), f.Get("redirect_uri"), f.Get("code_verifier")
		if code == "" || redirectURI == "" || verifier == "" {
			writeOAuthError(w, newOAuthError("invalid_request", "code, redirect_uri and code_verifier are required"))
			return
		}
		pair, err = s.redeemCode(r.Context(), clientID, code, redirectURI, verifier, resource)
	case "refresh_token":
		rt := f.Get("refresh_token")
		if rt == "" {
			writeOAuthError(w, newOAuthError("invalid_request", "refresh_token is required"))
			return
		}
		scopes := strings.Fields(f.Get("scope")) // nil when not sent
		pair, err = s.refresh(r.Context(), clientID, rt, resource, scopes)
	case deviceCodeGrantType:
		dc := f.Get("device_code")
		if dc == "" {
			writeOAuthError(w, newOAuthError("invalid_request", "device_code is required"))
			return
		}
		pair, err = s.redeemDeviceCode(r.Context(), client.ID, dc)
	default:
		writeOAuthError(w, newOAuthError("unsupported_grant_type", "grant_type must be authorization_code, refresh_token or "+deviceCodeGrantType))
		return
	}
	if err != nil {
		writeOAuthError(w, err)
		return
	}
	h.Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(map[string]any{
		"access_token":  pair.Access,
		"token_type":    "Bearer",
		"expires_in":    pair.ExpiresIn,
		"refresh_token": pair.Refresh,
		"scope":         strings.Join(pair.Scopes, " "),
	})
}

// writeOAuthError answers with the RFC 6749 §5.2 body; anything that is not an *oauthError is a 500.
func writeOAuthError(w http.ResponseWriter, err error) {
	var oe *oauthError
	if !errors.As(err, &oe) {
		oe = &oauthError{Code: "server_error", Description: "internal error", Status: http.StatusInternalServerError}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(oe.Status)
	_ = json.NewEncoder(w).Encode(map[string]string{"error": oe.Code, "error_description": oe.Description})
}
