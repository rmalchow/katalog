package oauth

import (
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

// authParams are the request parameters the consent form carries back as hidden inputs.
var authParams = []string{"response_type", "client_id", "redirect_uri", "code_challenge", "code_challenge_method", "state", "scope", "resource"}

// authRequest is a validated authorization request.
type authRequest struct {
	params      url.Values // as sent: query (GET) or form (POST)
	client      *Client
	redirectURI string
	challenge   string
	scopes      []string
	resource    *string
}

// Authorize serves GET /oauth/authorize (sign-in or consent page) and POST /oauth/authorize (the
// consent decision). Wrap in cop and identity.Authenticate.
func (s *Server) Authorize(w http.ResponseWriter, r *http.Request) {
	params := r.URL.Query()
	if r.Method == http.MethodPost {
		r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
		if err := r.ParseForm(); err != nil {
			renderError(w, http.StatusBadRequest, "Invalid request", "The authorization request could not be read.")
			return
		}
		params = r.PostForm
	}
	ar, ok := s.parseAuthRequest(w, r, params)
	if !ok {
		return
	}
	user, _ := identity.UserFrom(r.Context())
	switch {
	case user == nil && r.Method == http.MethodPost:
		renderError(w, http.StatusUnauthorized, "Not signed in", "Your session has ended. Go back to the application and start signing in again.")
	case user == nil:
		s.signInPage(w, r, ar)
	case r.Method == http.MethodGet:
		s.consentPage(w, r, ar, user)
	case params.Get("decision") == "allow":
		code, err := s.issueCode(r.Context(), ar.client, user, ar.redirectURI, ar.challenge, ar.scopes, ar.resource)
		if err != nil {
			slog.ErrorContext(r.Context(), "issue authorization code", "err", err)
			renderError(w, http.StatusInternalServerError, "Something went wrong", "Katalog could not complete the authorization. Please try again.")
			return
		}
		s.redirectBack(w, r, ar, url.Values{"code": {code}})
	case params.Get("decision") == "deny":
		s.redirectBack(w, r, ar, url.Values{"error": {"access_denied"}, "error_description": {"the user denied the request"}})
	default:
		s.redirectBack(w, r, ar, url.Values{"error": {"invalid_request"}, "error_description": {"decision must be allow or deny"}})
	}
}

// parseAuthRequest validates in design.md's order: client and redirect URI problems render the error
// page (never redirect to an unverified URI); later problems redirect back with an error.
func (s *Server) parseAuthRequest(w http.ResponseWriter, r *http.Request, p url.Values) (*authRequest, bool) {
	clientID := p.Get("client_id")
	client, err := s.resolveClient(r.Context(), clientID)
	var me *metadataError
	switch {
	case errors.As(err, &me):
		slog.WarnContext(r.Context(), "client metadata document", "url", me.URL, "err", me.Err)
		renderError(w, http.StatusBadRequest, "Application not available", "Katalog could not load the application's metadata from "+me.URL+".")
		return nil, false
	case errors.Is(err, errUnknownClient) || clientID == "":
		renderError(w, http.StatusBadRequest, "Unknown application", "The application that sent you here is not known to Katalog.")
		return nil, false
	case err != nil:
		slog.ErrorContext(r.Context(), "resolve client", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return nil, false
	}
	ar := &authRequest{params: p, client: client, redirectURI: p.Get("redirect_uri"), challenge: p.Get("code_challenge")}
	if ar.redirectURI == "" || !matchRedirectURI(client.RedirectURIs, ar.redirectURI) {
		renderError(w, http.StatusBadRequest, "Invalid redirect", "The application asked to send you to an address it has not registered.")
		return nil, false
	}
	fail := func(code, desc string) (*authRequest, bool) {
		s.redirectBack(w, r, ar, url.Values{"error": {code}, "error_description": {desc}})
		return nil, false
	}
	if p.Get("response_type") != "code" {
		return fail("unsupported_response_type", "response_type must be code")
	}
	if !isChallenge(ar.challenge) || p.Get("code_challenge_method") != "S256" {
		return fail("invalid_request", "PKCE with S256 is required")
	}
	if rs := p["resource"]; len(rs) > 1 {
		return fail("invalid_target", "at most one resource is allowed")
	} else if len(rs) == 1 {
		res, ok := s.normalizeResource(rs[0])
		if !ok {
			return fail("invalid_target", "unknown resource")
		}
		ar.resource = &res
	}
	ar.scopes = parseScopes(p.Get("scope"))
	return ar, true
}

// isChallenge reports whether c is an S256 code challenge: 43 base64url characters.
func isChallenge(c string) bool {
	const alphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_"
	return len(c) == 43 && strings.Trim(c, alphabet) == ""
}

// redirectBack sends the browser to the request's redirect URI with extra, state and iss added.
func (s *Server) redirectBack(w http.ResponseWriter, r *http.Request, ar *authRequest, extra url.Values) {
	u, err := url.Parse(ar.redirectURI) // validated at registration, cannot fail in practice
	if err != nil {
		renderError(w, http.StatusBadRequest, "Invalid redirect", "The application's redirect address is invalid.")
		return
	}
	q := u.Query()
	for k, v := range extra {
		q[k] = v
	}
	if st := ar.params.Get("state"); st != "" {
		q.Set("state", st)
	}
	q.Set("iss", s.issuer())
	u.RawQuery = q.Encode()
	setPageHeaders(w.Header())
	http.Redirect(w, r, u.String(), http.StatusFound)
}

type providerLink struct{ Name, URL string }

type signInData struct {
	ClientName   string
	PasswordAuth bool
	Providers    []providerLink
	SignupURL    string
}

func (s *Server) signInPage(w http.ResponseWriter, r *http.Request, ar *authRequest) {
	st, err := instance.Get(r.Context(), s.DB)
	if err != nil {
		slog.ErrorContext(r.Context(), "instance settings", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	d := signInData{ClientName: ar.client.Name, PasswordAuth: st.PasswordAuth}
	returnTo := url.QueryEscape(r.URL.RequestURI())
	for _, p := range s.Cfg.Providers {
		d.Providers = append(d.Providers, providerLink{p.Name, "/api/v1/auth/oidc/" + url.PathEscape(p.ID) + "/start?returnTo=" + returnTo})
	}
	if st.SelfSignup {
		d.SignupURL = s.Cfg.PublicURL + "/signup"
	}
	render(w, http.StatusOK, "signin.html", d)
}

type hiddenField struct{ Name, Value string }

type consentData struct {
	InstanceName, ClientName, VerifiedHost, Handle, ResourceName, RedirectTarget string
	Unverified                                                                   bool
	Scopes                                                                       []string
	Hidden                                                                       []hiddenField
}

func (s *Server) consentPage(w http.ResponseWriter, r *http.Request, ar *authRequest, user *identity.User) {
	name, err := s.instanceName(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "instance settings", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	d := consentData{
		InstanceName: name, ClientName: ar.client.Name, Handle: user.Handle,
		Unverified: ar.client.Kind == KindDynamic, RedirectTarget: redirectTarget(ar.redirectURI),
	}
	if ar.client.Kind == KindMetadataDocument {
		if u, err := url.Parse(ar.client.ClientID); err == nil {
			d.VerifiedHost = u.Host
		}
	}
	if ar.resource != nil {
		d.ResourceName = name + " API"
		if *ar.resource == s.resourceMCP() {
			d.ResourceName = name + " MCP server"
		}
	}
	for _, sc := range ar.scopes {
		d.Scopes = append(d.Scopes, scopeDescription(sc))
	}
	for _, k := range authParams {
		for _, v := range ar.params[k] {
			d.Hidden = append(d.Hidden, hiddenField{k, v})
		}
	}
	render(w, http.StatusOK, "consent.html", d)
}

// redirectTarget is how the consent page names where the user goes next: host and port for http(s)
// ("127.0.0.1:19876"), scheme and host for private-use schemes ("cursor://anysphere.cursor-mcp").
func redirectTarget(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	if u.Scheme == "http" || u.Scheme == "https" {
		return u.Host
	}
	return u.Scheme + "://" + u.Host
}
