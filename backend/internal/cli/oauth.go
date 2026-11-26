package cli

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/oauth2"
)

const cliClientID = "katalog-cli" // the AS's built-in client (design.md Context)

var (
	cliScopes = []string{"katalog", "git:write"}
	// tokenHTTP is for token, revocation and metadata requests (design.md Decision 17): 15 s stays
	// below the 30 s after which another process takes the credentials lock over.
	tokenHTTP = &http.Client{Timeout: 15 * time.Second}
	// loginTimeout is how long login waits for the browser; tests shorten it.
	loginTimeout = 5 * time.Minute
)

// metadata is the part of the RFC 8414 document the CLI reads.
type metadata struct {
	Issuer                string `json:"issuer"`
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	TokenEndpoint         string `json:"token_endpoint"`
	RevocationEndpoint    string `json:"revocation_endpoint"`
	DeviceEndpoint        string `json:"device_authorization_endpoint"` // empty: no device login
	IssParameterSupported bool   `json:"authorization_response_iss_parameter_supported"`
}

// fetchMetadata reads instance's authorization server metadata and requires its issuer to be
// instance exactly: following a redirect to another host silently would hand that host the login.
func fetchMetadata(ctx context.Context, client *http.Client, instance string) (*metadata, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, instance+"/.well-known/oauth-authorization-server", nil)
	if err != nil {
		return nil, failErr("request", "%s", err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "katalog-cli/"+buildVersion())
	resp, err := client.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, unreachableErr("cannot reach %s: %s", instance, err.Error())
	}
	defer resp.Body.Close()
	var md metadata
	if resp.StatusCode != http.StatusOK || json.NewDecoder(io.LimitReader(resp.Body, maxBody)).Decode(&md) != nil ||
		md.AuthorizationEndpoint == "" || md.TokenEndpoint == "" {
		return nil, unreachableErr("%s has no usable OAuth metadata (HTTP %d); is this a Katalog instance?", instance, resp.StatusCode)
	}
	if md.Issuer != instance {
		return nil, failErr("issuer_mismatch", "this instance calls itself %s", md.Issuer).
			withHint("run: katalog login --instance %s", md.Issuer)
	}
	return &md, nil
}

// oauthConfig is the katalog-cli public client: client_id in the form body, no secret.
func oauthConfig(md *metadata, redirect string) *oauth2.Config {
	return &oauth2.Config{
		ClientID: cliClientID,
		Endpoint: oauth2.Endpoint{AuthURL: md.AuthorizationEndpoint, TokenURL: md.TokenEndpoint,
			DeviceAuthURL: md.DeviceEndpoint, AuthStyle: oauth2.AuthStyleInParams},
		RedirectURL: redirect,
		Scopes:      cliScopes,
	}
}

// tokenCtx makes x/oauth2 use tokenHTTP.
func tokenCtx(ctx context.Context) context.Context {
	return context.WithValue(ctx, oauth2.HTTPClient, tokenHTTP)
}

// browserLogin runs the authorization code flow with PKCE over a loopback redirect (design.md
// Decision 6) and returns the exchanged token. ln is the loopback listener (listenLoopback); it is
// closed when the login ends.
func browserLogin(c *ctx, instance string, md *metadata, ln net.Listener, noBrowser bool, timeout time.Duration) (*oauth2.Token, error) {
	cfg := oauthConfig(md, fmt.Sprintf("http://127.0.0.1:%d/callback", ln.Addr().(*net.TCPAddr).Port))
	verifier, state := oauth2.GenerateVerifier(), rand.Text()
	authURL := cfg.AuthCodeURL(state, oauth2.S256ChallengeOption(verifier),
		oauth2.SetAuthURLParam("resource", instance+"/api"))

	type result struct {
		code string
		err  error
	}
	done := make(chan result, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if q.Get("state") != state { // a stray request must not abort a login it cannot complete
			callbackPage(w, http.StatusBadRequest, "This is not the login katalog is waiting for.")
			return
		}
		var res result
		switch iss := q.Get("iss"); {
		case iss != md.Issuer && (iss != "" || md.IssParameterSupported):
			res.err = loginErr("login_failed", "the login answer came from %q, not from %s", iss, md.Issuer)
		case q.Get("error") == "access_denied":
			res.err = loginErr("login_failed", "the login was denied in the browser")
		case q.Get("error") != "":
			res.err = loginErr("login_failed", "the login failed: %s", strings.TrimSpace(q.Get("error")+": "+q.Get("error_description")))
		case q.Get("code") == "":
			res.err = loginErr("login_failed", "the login answer carried no code")
		default:
			res.code = q.Get("code")
		}
		if res.err != nil {
			callbackPage(w, http.StatusBadRequest, "Login failed: "+res.err.Error()+".")
		} else {
			callbackPage(w, http.StatusOK, "Logged in to Katalog.")
		}
		select {
		case done <- res:
		default: // a second answer with our state: the first one decides
		}
	})
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	defer func() { // let the page reach the browser, then stop listening
		sctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		srv.Shutdown(sctx)
	}()

	if noBrowser {
		fmt.Fprintf(c.Stderr, "To log in to %s, open this URL in a browser on this computer:\n", instance)
	} else {
		fmt.Fprintf(c.Stderr, "Opening your browser to log in to %s.\nIf it does not open, visit this URL on this computer:\n", instance)
	}
	fmt.Fprintf(c.Stderr, "\n  %s\n\nWaiting for the browser (Ctrl-C to cancel)...\n", authURL)
	if !noBrowser && c.Browser != nil {
		_ = c.Browser(authURL) // errors ignored: the URL is printed
	}

	var res result
	select {
	case res = <-done:
	case <-time.After(timeout):
		return nil, loginErr("login_failed", "no answer from the browser within %s", timeout)
	case <-c.Ctx.Done():
		return nil, c.Ctx.Err()
	}
	if res.err != nil {
		return nil, res.err
	}
	tok, err := cfg.Exchange(tokenCtx(c.Ctx), res.code, oauth2.VerifierOption(verifier))
	if err != nil {
		return nil, tokenErr(c.Ctx, instance, err)
	}
	return tok, nil
}

// listenLoopback opens the browser login's callback port.
func listenLoopback() (net.Listener, error) {
	return net.Listen("tcp", "127.0.0.1:0") // never "localhost": the AS compares the host exactly
}

// deviceLogin runs the device authorization grant (RFC 8628, one-step-setup design.md Decision 10):
// it prints the verification URI and the user code to stderr, opens the complete URI unless
// noBrowser, and polls until the code is approved, denied or expired. Callers finish with
// completeLogin, as after browserLogin.
func deviceLogin(c *ctx, instance string, md *metadata, noBrowser bool) (*oauth2.Token, error) {
	if md.DeviceEndpoint == "" {
		return nil, failErr("device_unsupported", "%s does not support logging in with a code (device_unsupported)", instance).
			withHint("run katalog login without --device on a computer with a browser")
	}
	cfg := oauthConfig(md, "")
	da, err := cfg.DeviceAuth(tokenCtx(c.Ctx), oauth2.SetAuthURLParam("resource", instance+"/api"))
	if err != nil {
		return nil, tokenErr(c.Ctx, instance, err)
	}
	fmt.Fprintf(c.Stderr, "\nTo log in, open this page in a browser (on this or any other device):\n\n  %s\n\n"+
		"and check that it shows the code\n\n  %s\n\n", da.VerificationURI, da.UserCode)
	opened := ""
	if open := da.VerificationURIComplete; !noBrowser && c.Browser != nil {
		if open == "" {
			open = da.VerificationURI
		}
		if c.Browser(open) == nil { // errors ignored: the URL is printed
			opened = "Opened your browser. "
		}
	}
	expires := ""
	if !da.Expiry.IsZero() {
		expires = fmt.Sprintf("the code expires in %d minutes; ", max(1, int(time.Until(da.Expiry).Round(time.Minute).Minutes())))
	}
	fmt.Fprintf(c.Stderr, "%sWaiting for approval (%sCtrl-C to cancel)...\n", opened, expires)

	tok, err := cfg.DeviceAccessToken(tokenCtx(c.Ctx), da)
	var re *oauth2.RetrieveError
	switch {
	case err == nil:
		return tok, nil
	case c.Ctx.Err() != nil:
		return nil, c.Ctx.Err()
	case errors.As(err, &re) && re.ErrorCode == "access_denied":
		return nil, loginErr("login_failed", "the login was denied in the browser")
	case errors.As(err, &re) && re.ErrorCode == "expired_token", errors.Is(err, context.DeadlineExceeded):
		return nil, loginErr("login_failed", "the code expired before it was approved")
	}
	return nil, tokenErr(c.Ctx, instance, err)
}

// completeLogin finishes a browser or device login: it reads the handle, stores the tokens for
// instance (making it current) and revokes the refresh token they replace.
func completeLogin(c *ctx, dir, instance string, md *metadata, tok *oauth2.Token) (*entry, error) {
	e := entryFromToken(tok)
	var me struct{ Handle string }
	if err := newAPIClient(instance, staticToken(e.AccessToken)).do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me); err != nil {
		return nil, err
	}
	e.Handle = me.Handle
	return e, saveLogin(c, dir, instance, md, e)
}

// tokenErr maps an x/oauth2 error: an OAuth error answer fails the login, anything else is unreachable.
func tokenErr(ctx context.Context, instance string, err error) error {
	var re *oauth2.RetrieveError
	switch {
	case errors.As(err, &re) && re.ErrorCode != "":
		return loginErr("login_failed", "the login failed: %s", strings.TrimSpace(re.ErrorCode+": "+re.ErrorDescription))
	case ctx.Err() != nil:
		return ctx.Err()
	}
	return unreachableErr("cannot get a token from %s: %s", instance, err.Error())
}

// callbackPage is the tiny page the browser shows after the redirect: no links, no scripts,
// nothing that could leak the code through a referrer.
func callbackPage(w http.ResponseWriter, status int, msg string) {
	h := w.Header()
	h.Set("Content-Type", "text/html; charset=utf-8")
	h.Set("Content-Security-Policy", "default-src 'none'")
	h.Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	fmt.Fprintf(w, "<!doctype html><html><head><meta charset=\"utf-8\"><title>katalog</title></head>"+
		"<body><p>%s</p><p>You can close this tab.</p></body></html>\n", html.EscapeString(msg))
}

// entryFromToken turns a token answer into a stored OAuth entry (handle filled by the caller).
func entryFromToken(tok *oauth2.Token) *entry {
	e := &entry{Kind: "oauth", AccessToken: tok.AccessToken, RefreshToken: tok.RefreshToken, ExpiresAt: tok.Expiry.UTC()}
	if s, ok := tok.Extra("scope").(string); ok {
		e.Scopes = strings.Fields(s)
	}
	return e
}

// refresh trades refreshToken for a new pair; invalid_grant becomes errInvalidGrant.
func refresh(ctx context.Context, md *metadata, refreshToken string) (*entry, error) {
	expired := &oauth2.Token{RefreshToken: refreshToken, Expiry: time.Unix(1, 0)}
	tok, err := oauthConfig(md, "").TokenSource(tokenCtx(ctx), expired).Token()
	var re *oauth2.RetrieveError
	if errors.As(err, &re) && re.ErrorCode == "invalid_grant" {
		return nil, errInvalidGrant
	}
	if err != nil {
		return nil, err
	}
	return entryFromToken(tok), nil
}

// revoke revokes token at the revocation endpoint (RFC 7009). For an OAuth token the AS deletes
// the whole grant, but only when client_id names the grant's client.
func revoke(ctx context.Context, md *metadata, token string) error {
	if md.RevocationEndpoint == "" {
		return errors.New("the instance has no revocation endpoint")
	}
	form := url.Values{"token": {token}, "client_id": {cliClientID}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, md.RevocationEndpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("User-Agent", "katalog-cli/"+buildVersion())
	resp, err := tokenHTTP.Do(req)
	if err != nil {
		return err
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("revocation answered HTTP %d", resp.StatusCode)
	}
	return nil
}
