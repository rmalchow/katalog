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
	Hidden       []hiddenField
	Email, Error string // after a failed sign-in: the address typed and what went wrong
}

// authorizeURL is the authorization request as a same-origin URL, rebuilt from the parameters
// the pages carry; sign-in and sign-out return there.
func authorizeURL(p url.Values) string {
	q := url.Values{}
	for _, k := range authParams {
		if v, ok := p[k]; ok {
			q[k] = v
		}
	}
	return "/oauth/authorize?" + q.Encode()
}

// hiddenFields carries the authorization request through a form.
func hiddenFields(p url.Values) []hiddenField {
	var out []hiddenField
	for _, k := range authParams {
		for _, v := range p[k] {
			out = append(out, hiddenField{k, v})
		}
	}
	return out
}

func (s *Server) signInPage(w http.ResponseWriter, r *http.Request, ar *authRequest) {
	s.renderSignIn(w, r, ar, http.StatusOK, "", "")
}

func (s *Server) renderSignIn(w http.ResponseWriter, r *http.Request, ar *authRequest, status int, email, problem string) {
	st, err := instance.Get(r.Context(), s.DB)
	if err != nil {
		slog.ErrorContext(r.Context(), "instance settings", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	d := signInData{ClientName: ar.client.Name, PasswordAuth: st.PasswordAuth, Hidden: hiddenFields(ar.params), Email: email, Error: problem}
	returnTo := url.QueryEscape(authorizeURL(ar.params))
	for _, p := range s.Cfg.Providers {
		d.Providers = append(d.Providers, providerLink{p.Name, "/api/v1/auth/oidc/" + url.PathEscape(p.ID) + "/start?returnTo=" + returnTo})
	}
	if st.SelfSignup {
		d.SignupURL = s.Cfg.PublicURL + "/signup"
	}
	render(w, status, "signin.html", d)
}

type hiddenField struct{ Name, Value string }

// clientOrigin is the line under the client's name: where the client comes from, and whether
// Katalog has verified that (design.md "Verified clients").
type clientOrigin struct {
	Text     string
	Verified bool
}

type permission struct {
	Icon, Text string
	Denied     bool
}

type consentData struct {
	InstanceName, ClientName, Handle, Initial, ResourceName, RedirectTarget, RedirectNote string
	Origin                                                                                clientOrigin
	Unverified                                                                            bool
	Permissions                                                                           []permission
	Hidden                                                                                []hiddenField
}

func (s *Server) consentPage(w http.ResponseWriter, r *http.Request, ar *authRequest, user *identity.User) {
	name, err := s.instanceName(r.Context())
	if err != nil {
		slog.ErrorContext(r.Context(), "instance settings", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	target, note := redirectTarget(ar.redirectURI)
	d := consentData{
		InstanceName: name, ClientName: ar.client.Name, Handle: user.Handle, Initial: initial(user.Handle),
		Origin: originOf(ar.client, name), Unverified: ar.client.Kind == KindDynamic,
		RedirectTarget: target, RedirectNote: note, Hidden: hiddenFields(ar.params),
	}
	if ar.resource != nil {
		d.ResourceName = name + " API"
		if *ar.resource == s.resourceMCP() {
			d.ResourceName = name + " MCP server"
		}
	}
	for _, sc := range ar.scopes {
		d.Permissions = append(d.Permissions, scopePermission(sc, name))
	}
	d.Permissions = append(d.Permissions, permission{Icon: "shield-off", Denied: true,
		Text: "Cannot change your account security: password, sign-in methods, tokens and connected applications"})
	render(w, http.StatusOK, "consent.html", d)
}

// scopePermission is a scope as one line of the consent page's permission list.
func scopePermission(sc, instanceName string) permission {
	switch sc {
	case ScopeKatalog:
		return permission{Icon: "book", Text: "Use " + instanceName + " as you: katas, attempts, reviews and your profile"}
	case ScopeGitRead:
		return permission{Icon: "download", Text: "Clone and fetch the repositories you can read"}
	case ScopeGitWrite:
		return permission{Icon: "upload", Text: "Push to the repositories you can write to"}
	}
	return permission{Icon: "info", Text: scopeDescription(sc)}
}

// originOf says where a client comes from. Only what Katalog itself established counts as verified:
// its own built-in clients, and the host a client ID metadata document was fetched from over https.
// A dynamically registered client asserted everything about itself, so no host is shown for it.
func originOf(c *Client, instanceName string) clientOrigin {
	switch c.Kind {
	case KindBuiltin:
		return clientOrigin{"Built into " + instanceName, true}
	case KindMetadataDocument:
		if u, err := url.Parse(c.ClientID); err == nil && u.Host != "" {
			return clientOrigin{"from " + u.Host, true}
		}
	}
	return clientOrigin{"Unverified application: it registered itself", false}
}

// initial is the avatar letter of a handle.
func initial(handle string) string {
	for _, r := range handle {
		return strings.ToUpper(string(r))
	}
	return "?"
}

// redirectTarget is how the consent page names where the user goes next, and what that is: host and
// port for http(s) ("127.0.0.1:19876"), scheme and host for private-use schemes
// ("cursor://anysphere.cursor-mcp"). Loopback hosts and private-use schemes reach an app on the
// user's own computer; any other https host is a website.
func redirectTarget(raw string) (target, note string) {
	u, err := url.Parse(raw)
	if err != nil {
		return raw, ""
	}
	switch u.Scheme {
	case "http", "https":
		switch u.Hostname() {
		case "localhost", "127.0.0.1", "::1":
			return u.Host, "an app on this computer"
		}
		return u.Host, "a website"
	}
	return u.Scheme + "://" + u.Host, "an app on this computer"
}

// SignIn serves POST /oauth/signin: the sign-in page's password form, carrying the authorization
// request as hidden fields. Success returns to the request (303); failure shows the page again.
// Wrap like Authorize (cross-origin protection).
func (s *Server) SignIn(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		renderError(w, http.StatusBadRequest, "Invalid request", "The sign-in form could not be read.")
		return
	}
	ar, ok := s.parseAuthRequest(w, r, r.PostForm)
	if !ok {
		return
	}
	if s.Sessions == nil {
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	email := r.PostForm.Get("email")
	status, problem := http.StatusForbidden, ""
	switch err := s.Sessions.PasswordSignIn(w, r, email, r.PostForm.Get("password")); {
	case err == nil:
		setPageHeaders(w.Header())
		http.Redirect(w, r, authorizeURL(ar.params), http.StatusSeeOther)
		return
	case errors.Is(err, identity.ErrInvalidCredentials):
		status, problem = http.StatusUnauthorized, "Wrong email or password."
	case errors.Is(err, identity.ErrEmailUnverified):
		problem = "Your email address is not verified yet. Please use the link in the email we sent you."
	case errors.Is(err, identity.ErrPending):
		problem = "Your account is waiting for approval by an administrator."
	case errors.Is(err, identity.ErrDisabled):
		problem = "Your account is disabled."
	case errors.Is(err, identity.ErrPasswordAuthDisabled):
		problem = "Password sign-in is disabled on this instance."
	default:
		slog.ErrorContext(r.Context(), "password sign-in", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	s.renderSignIn(w, r, ar, status, email, problem)
}

// SignOut serves POST /oauth/signout: the consent page's "Not you? Sign out", submitting the consent
// form's hidden fields. It ends the session and returns to the request (303), which then shows the
// sign-in page. Wrap like Authorize (cross-origin protection and session authentication).
func (s *Server) SignOut(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	if err := r.ParseForm(); err != nil {
		renderError(w, http.StatusBadRequest, "Invalid request", "The sign-out form could not be read.")
		return
	}
	ar, ok := s.parseAuthRequest(w, r, r.PostForm)
	if !ok {
		return
	}
	if s.Sessions == nil {
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	if err := s.Sessions.SignOut(w, r); err != nil {
		slog.ErrorContext(r.Context(), "sign out", "err", err)
		renderError(w, http.StatusInternalServerError, "Something went wrong", "Please try again.")
		return
	}
	setPageHeaders(w.Header())
	http.Redirect(w, r, authorizeURL(ar.params), http.StatusSeeOther)
}
