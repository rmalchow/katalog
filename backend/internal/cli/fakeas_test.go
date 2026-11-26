package cli

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeAS is an httptest.Server playing the instance's authorization server and the two api
// endpoints login and whoami read (design.md Decision 19).
type fakeAS struct {
	*httptest.Server
	t *testing.T

	mu sync.Mutex
	// knobs
	issuer   string // metadata issuer; default the server URL
	deny     bool   // authorize answers error=access_denied
	wrongIss bool   // authorize answers with another iss
	device   bool   // metadata names the device authorization endpoint
	// deviceAnswers are the device-code polls' error codes in order; once used up, polls succeed
	deviceAnswers []string
	deviceExpires int // expires_in of the device authorization; default 600
	// state
	codes   map[string]fakeCode
	access  map[string]fakeGrant // access token → grant
	refresh map[string]fakeGrant // refresh token → grant
	used    map[string]fakeGrant // refresh tokens already presented
	revoked map[string]bool      // grant ids
	pats    map[string]tokenInfo
	n       int
	// counters and records
	tokenCalls, refreshCalls int
	deviceForms              []url.Values // device authorization requests
	polls                    []time.Time  // device-code polls
	revocations              []url.Values
}

type fakeCode struct{ challenge, redirect string }
type fakeGrant struct {
	id      string
	expires time.Time
}

func newFakeAS(t *testing.T) *fakeAS {
	f := &fakeAS{t: t, codes: map[string]fakeCode{}, access: map[string]fakeGrant{}, refresh: map[string]fakeGrant{},
		used: map[string]fakeGrant{}, revoked: map[string]bool{}, pats: map[string]tokenInfo{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/oauth-authorization-server", f.metadata)
	mux.HandleFunc("GET /oauth/authorize", f.authorize)
	mux.HandleFunc("POST /oauth/token", f.token)
	mux.HandleFunc("POST /oauth/device_authorization", f.deviceAuthorization)
	mux.HandleFunc("POST /oauth/revoke", f.revoke)
	mux.HandleFunc("GET /api/v1/me", f.me)
	mux.HandleFunc("GET /api/v1/auth/token", f.tokenInfo)
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeAS) metadata(w http.ResponseWriter, _ *http.Request) {
	f.mu.Lock()
	iss, device := f.issuer, f.device
	f.mu.Unlock()
	if iss == "" {
		iss = f.URL
	}
	md := map[string]any{
		"issuer": iss, "authorization_endpoint": f.URL + "/oauth/authorize", "token_endpoint": f.URL + "/oauth/token",
		"revocation_endpoint": f.URL + "/oauth/revoke", "authorization_response_iss_parameter_supported": true,
	}
	if device {
		md["device_authorization_endpoint"] = f.URL + "/oauth/device_authorization"
	}
	writeJSON(w, 200, md)
}

// deviceAuthorization answers like design.md Decision 3, with a 1 s interval to keep tests short.
func (f *fakeAS) deviceAuthorization(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	f.deviceForms = append(f.deviceForms, r.PostForm)
	if p := r.PostForm; p.Get("client_id") != "katalog-cli" || p.Get("scope") != "katalog git:write" || p.Get("resource") != f.URL+"/api" {
		f.t.Errorf("bad device authorization request: %v", p)
		writeJSON(w, 400, map[string]string{"error": "invalid_request"})
		return
	}
	exp := f.deviceExpires
	if exp == 0 {
		exp = 600
	}
	w.Header().Set("Cache-Control", "no-store")
	writeJSON(w, 200, map[string]any{"device_code": "katalog_dc_test", "user_code": "WDJB-MJHT",
		"verification_uri": f.URL + "/device", "verification_uri_complete": f.URL + "/device?user_code=WDJB-MJHT",
		"expires_in": exp, "interval": 1})
}

func (f *fakeAS) authorize(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	ru, err := url.Parse(q.Get("redirect_uri"))
	switch {
	case q.Get("client_id") != "katalog-cli", err != nil, ru.Scheme != "http", ru.Hostname() != "127.0.0.1", ru.Path != "/callback":
		http.Error(w, "bad client or redirect_uri", 400)
		return
	case q.Get("response_type") != "code", q.Get("code_challenge_method") != "S256", len(q.Get("code_challenge")) != 43,
		q.Get("resource") != f.URL+"/api", q.Get("scope") != "katalog git:write", q.Get("state") == "":
		f.t.Errorf("bad authorization request: %s", r.URL.RawQuery)
		http.Error(w, "bad request", 400)
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	back := url.Values{"state": {q.Get("state")}, "iss": {f.URL}}
	if f.wrongIss {
		back.Set("iss", "https://evil.example")
	}
	if f.deny {
		back.Set("error", "access_denied")
		back.Set("error_description", "the user denied the request")
	} else {
		f.n++
		code := fmt.Sprintf("code%d", f.n)
		f.codes[code] = fakeCode{q.Get("code_challenge"), q.Get("redirect_uri")}
		back.Set("code", code)
	}
	ru.RawQuery = back.Encode()
	http.Redirect(w, r, ru.String(), http.StatusFound)
}

func (f *fakeAS) token(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.tokenCalls++
	r.ParseForm()
	p := r.PostForm
	oauthErr := func(code string) { writeJSON(w, 400, map[string]string{"error": code, "error_description": code}) }
	if p.Get("client_id") != "katalog-cli" || r.Header.Get("Authorization") != "" {
		oauthErr("invalid_client")
		return
	}
	var grant string
	switch p.Get("grant_type") {
	case "authorization_code":
		c, ok := f.codes[p.Get("code")]
		delete(f.codes, p.Get("code"))
		sum := sha256.Sum256([]byte(p.Get("code_verifier")))
		if !ok || c.redirect != p.Get("redirect_uri") || base64.RawURLEncoding.EncodeToString(sum[:]) != c.challenge {
			oauthErr("invalid_grant")
			return
		}
		f.n++
		grant = fmt.Sprintf("grant%d", f.n)
	case "urn:ietf:params:oauth:grant-type:device_code":
		f.polls = append(f.polls, time.Now())
		if p.Get("device_code") != "katalog_dc_test" {
			oauthErr("invalid_grant")
			return
		}
		if len(f.deviceAnswers) > 0 {
			code := f.deviceAnswers[0]
			f.deviceAnswers = f.deviceAnswers[1:]
			oauthErr(code)
			return
		}
		f.n++
		grant = fmt.Sprintf("grant%d", f.n)
	case "refresh_token":
		f.refreshCalls++
		rt := p.Get("refresh_token")
		if g, reused := f.used[rt]; reused { // reuse detection revokes the whole grant
			f.revoked[g.id] = true
		}
		g, ok := f.refresh[rt]
		if !ok || f.revoked[g.id] {
			oauthErr("invalid_grant")
			return
		}
		delete(f.refresh, rt)
		f.used[rt] = g
		grant = g.id
	default:
		oauthErr("unsupported_grant_type")
		return
	}
	f.n++
	at, rt := fmt.Sprintf("katalog_at_%d", f.n), fmt.Sprintf("katalog_rt_%d", f.n)
	f.access[at] = fakeGrant{grant, time.Now().Add(time.Hour)}
	f.refresh[rt] = fakeGrant{grant, time.Now().Add(720 * time.Hour)}
	writeJSON(w, 200, map[string]any{"access_token": at, "token_type": "Bearer", "expires_in": 3600,
		"refresh_token": rt, "scope": "katalog git:write"})
}

func (f *fakeAS) revoke(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	r.ParseForm()
	f.revocations = append(f.revocations, r.PostForm)
	if g, ok := f.refresh[r.PostForm.Get("token")]; ok && r.PostForm.Get("client_id") == "katalog-cli" {
		f.revoked[g.id] = true
	}
	w.WriteHeader(200)
}

// auth returns the presented bearer's description, or false (after writing 401).
func (f *fakeAS) auth(w http.ResponseWriter, r *http.Request) (tokenInfo, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tok, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if info, ok := f.pats[tok]; ok {
		return info, true
	}
	if g, ok := f.access[tok]; ok && !f.revoked[g.id] && time.Now().Before(g.expires) {
		info := tokenInfo{Kind: "oauth", Scopes: []string{"katalog", "git:write"}, ExpiresAt: g.expires}
		info.User.ID, info.User.Handle = "0193b000-0000-7000-8000-0000000000b0", "bob"
		return info, true
	}
	writeJSON(w, 401, map[string]any{"error": map[string]string{"code": "unauthorized", "message": "bearer token required"}})
	return tokenInfo{}, false
}

func (f *fakeAS) me(w http.ResponseWriter, r *http.Request) {
	info, ok := f.auth(w, r)
	if !ok {
		return
	}
	writeJSON(w, 200, map[string]any{"id": info.User.ID, "handle": info.User.Handle, "displayName": "Bob Example",
		"email": "bob@example.org", "emailVerified": true, "role": "user"})
}

func (f *fakeAS) tokenInfo(w http.ResponseWriter, r *http.Request) {
	info, ok := f.auth(w, r)
	if !ok {
		return
	}
	out := map[string]any{"kind": info.Kind, "user": map[string]string{"id": info.User.ID, "handle": info.User.Handle},
		"scopes": info.Scopes, "resource": f.URL + "/api", "clientId": "katalog-cli", "expiresAt": info.ExpiresAt.UTC()}
	if info.Kind == "pat" {
		out["name"], out["clientId"], out["resource"] = info.Name, nil, nil
	}
	writeJSON(w, 200, out)
}

// addPAT registers a personal access token for bob.
func (f *fakeAS) addPAT(tok, name string, scopes ...string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	info := tokenInfo{Kind: "pat", Scopes: scopes, Name: name, ExpiresAt: time.Date(2027, 2, 24, 12, 0, 0, 0, time.UTC)}
	info.User.ID, info.User.Handle = "0193b000-0000-7000-8000-0000000000b0", "bob"
	f.pats[tok] = info
}

func (f *fakeAS) set(fn func(f *fakeAS)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
