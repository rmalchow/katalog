package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

func init() {
	commands["login"] = command{run: runLogin, usage: "\tlog in with a code confirmed in any browser, or --with-token from stdin"}
	commands["logout"] = command{run: runLogout, usage: "\tforget the login and revoke it on the server"}
	commands["whoami"] = command{run: runWhoami, usage: "\tshow who you are logged in as"}
}

// tokenInfo is GET /api/v1/auth/token.
type tokenInfo struct {
	Kind      string                      `json:"kind"`
	User      struct{ ID, Handle string } `json:"user"`
	Scopes    []string                    `json:"scopes"`
	ExpiresAt time.Time                   `json:"expiresAt"`
	Name      string                      `json:"name"`
}

func staticToken(tok string) func(context.Context, bool) (string, error) {
	return func(context.Context, bool) (string, error) { return tok, nil }
}

func runLogin(c *ctx, args []string) error {
	fs := newFlags(c, "login")
	noBrowser := fs.Bool("no-browser", false, "print the URL instead of opening a browser")
	withToken := fs.Bool("with-token", false, "read a personal access token from stdin instead")
	device := fs.Bool("device", false, "accepted for compatibility: logging in with a code is the default")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("login takes no arguments; the token is read from stdin with --with-token")
	}
	if err := c.refuseBridged("log in to"); err != nil {
		return err
	}
	dir, err := configDir(c.Getenv)
	if err != nil {
		return err
	}
	creds, err := loadCredentials(dir, c.warn)
	if err != nil {
		return err
	}
	inst, err := c.instance(creds.Current)
	if err != nil {
		return err
	}
	if *withToken && *noBrowser {
		return usageErr("--with-token and --no-browser exclude each other")
	}
	if *withToken && *device {
		return usageErr("--with-token and --device exclude each other")
	}

	md, err := fetchMetadata(c.Ctx, tokenHTTP, inst) // the issuer check guards a token login too
	if err != nil {
		return err
	}
	var e *entry
	var tokenName string
	if *withToken {
		line, _ := bufio.NewReader(c.Stdin).ReadString('\n')
		pat := strings.TrimSpace(line)
		if !strings.HasPrefix(pat, "katalog_pat_") {
			return failErr("invalid_token", "stdin does not hold a personal access token (katalog_pat_…)")
		}
		var info tokenInfo
		if err := newAPIClient(inst, staticToken(pat)).do(c.Ctx, http.MethodGet, "/api/v1/auth/token", nil, nil, &info); err != nil {
			var ae *Error
			if errors.As(err, &ae) && ae.Status == http.StatusUnauthorized {
				return loginErr("login_failed", "%s did not accept the token (expired or deleted?)", inst)
			}
			return err
		}
		if !slices.Contains(info.Scopes, "katalog") {
			c.warn("the token lacks the scope katalog; api commands will fail with 403")
		}
		if !slices.Contains(info.Scopes, "git:write") {
			c.warn("the token lacks the scope git:write; submit and git push will fail")
		}
		e = &entry{Handle: info.User.Handle, Kind: "pat", AccessToken: pat, ExpiresAt: info.ExpiresAt.UTC(), Scopes: info.Scopes}
		tokenName = info.Name
		if err := saveLogin(c, dir, inst, md, e); err != nil {
			return err
		}
	} else {
		tok, err := deviceLogin(c, inst, md, *noBrowser)
		if err != nil {
			return err
		}
		if e, err = completeLogin(c, dir, inst, md, tok); err != nil {
			return err
		}
	}
	hint := ""
	if out, err := c.git(c.Dir, "config", "--global", "--get-all", "credential."+originOf(inst)+".helper"); err != nil || !strings.Contains(out, helperValue) {
		hint = "To use plain git clone with this instance, run: katalog setup-git"
	}
	if c.json {
		if hint != "" {
			fmt.Fprintln(c.Stderr, hint)
		}
		return c.printJSON(map[string]string{"instance": inst, "handle": e.Handle})
	}
	if e.Kind == "pat" {
		fmt.Fprintf(c.Stdout, "Logged in to %s as %s (personal access token %q, %s).\n", inst, e.Handle, tokenName, expiresText(e.ExpiresAt))
	} else {
		fmt.Fprintf(c.Stdout, "Logged in to %s as %s.\n", inst, e.Handle)
	}
	if hint != "" {
		fmt.Fprintln(c.Stdout, hint)
	}
	return nil
}

func expiresText(t time.Time) string {
	if t.IsZero() {
		return "no expiry"
	}
	return "expires " + t.Local().Format("2006-01-02")
}

// saveLogin stores e for inst (making it current) and revokes the refresh token it replaces.
func saveLogin(c *ctx, dir, inst string, md *metadata, e *entry) error {
	old, err := storeLogin(c, dir, inst, e)
	if err != nil {
		return err
	}
	if old != nil && old.Kind == "oauth" && old.RefreshToken != "" {
		_ = revoke(c.Ctx, md, old.RefreshToken) // best-effort: keeps connected applications from piling up
	}
	return nil
}

// storeLogin saves e for inst under the lock, makes inst current and returns the replaced entry.
func storeLogin(c *ctx, dir, inst string, e *entry) (*entry, error) {
	unlock, err := lockCredentials(dir, c.Now)
	if err != nil {
		return nil, err
	}
	defer unlock()
	creds, err := loadCredentials(dir, nil)
	if err != nil {
		return nil, err
	}
	old := creds.Instances[inst]
	creds.Instances[inst], creds.Current = e, inst
	return old, saveCredentials(dir, creds)
}

func runLogout(c *ctx, args []string) error {
	fs := newFlags(c, "logout")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("logout takes no arguments")
	}
	if err := c.refuseBridged("log out of"); err != nil {
		return err
	}
	dir, err := configDir(c.Getenv)
	if err != nil {
		return err
	}
	creds, err := loadCredentials(dir, c.warn)
	if err != nil {
		return err
	}
	inst, err := c.instance(creds.Current)
	if err != nil {
		return err
	}

	// Forget first, so the entry is gone whatever happens to the revocation.
	unlock, err := lockCredentials(dir, c.Now)
	if err != nil {
		return err
	}
	if creds, err = loadCredentials(dir, nil); err != nil {
		unlock()
		return err
	}
	e := creds.Instances[inst]
	if e != nil {
		delete(creds.Instances, inst)
		err = saveCredentials(dir, creds)
	}
	unlock()
	if err != nil {
		return err
	}

	revoked := false
	switch {
	case e == nil:
		if !c.json {
			fmt.Fprintf(c.Stdout, "Not logged in to %s.\n", inst)
		}
	case e.Kind == "pat":
		if !c.json {
			fmt.Fprintf(c.Stdout, "Logged out of %s.\n", inst)
		}
		fmt.Fprintln(c.Stderr, "The token itself still exists; delete it in your account settings if you no longer need it.")
	default:
		tok := e.RefreshToken
		if tok == "" {
			tok = e.AccessToken
		}
		md, err := fetchMetadata(c.Ctx, tokenHTTP, inst)
		if err == nil {
			err = revoke(c.Ctx, md, tok)
		}
		if err != nil {
			c.warn("the login on the server could not be revoked (%s); disconnect \"Katalog CLI\" under connected applications in your account settings", err.Error())
		}
		revoked = err == nil
		if !c.json {
			fmt.Fprintf(c.Stdout, "Logged out of %s.\n", inst)
		}
	}
	if c.json {
		return c.printJSON(map[string]any{"instance": inst, "revoked": revoked})
	}
	return nil
}

func runWhoami(c *ctx, args []string) error {
	fs := newFlags(c, "whoami")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("whoami takes no arguments")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	// Only these fields are kept: the email is never shown (design.md Decision 16).
	var me struct {
		ID          string `json:"id"`
		Handle      string `json:"handle"`
		DisplayName string `json:"displayName"`
		Role        string `json:"role"`
	}
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me); err != nil {
		return err
	}
	if s.entry.Kind == "bridged" { // the token lives in the bridge; there is nothing more to show
		if c.json {
			return c.printJSON(map[string]any{"instance": s.instance, "user": me, "token": map[string]string{"kind": "bridged"}})
		}
		fmt.Fprintf(c.Stdout, "%s on %s\n", whoName(me.Handle, me.DisplayName), s.instance)
		fmt.Fprintln(c.Stdout, "token: bridged (through your browser session)")
		return nil
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/auth/token", nil, nil, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]any{"instance": s.instance, "user": me, "token": raw})
	}
	var info tokenInfo
	if err := json.Unmarshal(raw, &info); err != nil {
		return unreachableErr("GET /api/v1/auth/token: unexpected answer: %s", err.Error())
	}
	fmt.Fprintf(c.Stdout, "%s on %s\n", whoName(me.Handle, me.DisplayName), s.instance)
	kind := info.Kind
	if kind == "pat" {
		kind = fmt.Sprintf("personal access token %q", info.Name)
	}
	fmt.Fprintf(c.Stdout, "token: %s, scopes %s, expires %s\n", kind, strings.Join(info.Scopes, " "), fmtTime(info.ExpiresAt))
	return nil
}

// whoName is "handle (Display Name)", or the handle alone.
func whoName(handle, display string) string {
	if display == "" {
		return handle
	}
	return handle + " (" + display + ")"
}
