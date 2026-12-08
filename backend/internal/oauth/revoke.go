package oauth

import (
	"net/http"
	"strings"
)

// Revoke serves POST /oauth/revoke (RFC 7009). It always answers 200 with an empty body so a caller
// cannot learn whether a token existed. Access and refresh tokens delete their whole grant, but only
// for the client that owns it; personal access tokens are deleted whoever asks. A workbench token
// is deleted alone: its grant holds the tokens of the user's other tunnels.
func (s *Server) Revoke(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	r.Body = http.MaxBytesReader(w, r.Body, maxFormBytes)
	if r.ParseForm() == nil {
		s.revoke(r, r.PostForm.Get("token"), r.PostForm.Get("client_id"))
	}
	w.WriteHeader(http.StatusOK)
}

// revoke ignores database errors on purpose: the response must not depend on the token's existence.
func (s *Server) revoke(r *http.Request, token, clientID string) {
	gdb := s.DB.WithContext(r.Context())
	h := hashSecret(token)
	switch {
	case strings.HasPrefix(token, prefixAccess), strings.HasPrefix(token, prefixRefresh):
		if clientID == "" {
			return
		}
		var grantID string
		gdb.Raw(`SELECT g.id FROM oauth_tokens t
			JOIN oauth_grants g ON g.id = t.grant_id
			JOIN oauth_clients c ON c.id = g.client_id
			WHERE t.token_hash = ? AND c.client_id = ?`, h, clientID).Scan(&grantID)
		switch {
		case grantID == "":
		case clientID == WorkbenchClientID:
			gdb.Exec("DELETE FROM oauth_tokens WHERE token_hash = ?", h)
		default:
			gdb.Exec("DELETE FROM oauth_grants WHERE id = ?", grantID)
		}
	case strings.HasPrefix(token, prefixPAT):
		gdb.Delete(&PersonalAccessToken{}, "token_hash = ?", h)
	}
}
