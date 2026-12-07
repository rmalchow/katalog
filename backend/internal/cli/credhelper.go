package cli

import (
	"bufio"
	"errors"
	"fmt"
	"strings"
	"time"
)

func init() {
	commands["git-credential"] = command{run: runGitCredential, hidden: true}
	commands["setup-git"] = command{run: runSetupGit, usage: "\tmake plain git use katalog for the instance's repositories (writes ~/.gitconfig)"}
}

// runGitCredential is git's credential helper protocol (design.md Decision 10). Stdout carries
// protocol lines only; every human message goes to stderr.
func runGitCredential(c *ctx, args []string) error {
	fs := newFlags(c, "git-credential")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return nil
	}
	switch pos[0] {
	case "get", "erase":
	default: // store and anything else: the CLI is the store
		return nil
	}
	req := map[string]string{}
	sc := bufio.NewScanner(c.Stdin)
	for sc.Scan() && sc.Text() != "" {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			req[k] = v
		}
	}
	if c.isBridged() { // the bridge adds the token; git must not wait for one from us
		if pos[0] == "get" {
			fmt.Fprintln(c.Stdout, "quit=1")
		}
		return nil
	}
	dir, err := configDir(c.Getenv)
	if err != nil {
		return err
	}
	creds, err := loadCredentials(dir, nil)
	if err != nil {
		return err
	}
	origin := req["protocol"] + "://" + req["host"]
	inst := ""
	for k := range creds.Instances {
		if originOf(k) == origin && (inst == "" || k == creds.Current) {
			inst = k
		}
	}
	if pos[0] == "erase" {
		return eraseCredential(c, dir, inst, req["password"])
	}
	quit := func(format string, a ...any) error {
		fmt.Fprintf(c.Stderr, "katalog: "+format+"\n", a...)
		fmt.Fprintln(c.Stdout, "quit=1")
		return nil
	}
	if inst == "" {
		return quit("not logged in to %s; run: katalog login --instance %s", origin, origin)
	}
	e, err := freshToken(c.Ctx, dir, inst, c.Now, refresherFor(inst), false)
	var ce *Error
	if errors.As(err, &ce) && ce.Exit == 3 { // not_logged_in, session_expired
		return quit("%s; run: katalog login --instance %s", ce.Message, inst)
	}
	if err != nil {
		return err
	}
	fmt.Fprintf(c.Stdout, "username=katalog\npassword=%s\n", e.AccessToken)
	return nil
}

// eraseCredential marks the stored access token expired when git says the server rejected it, so
// the next get refreshes. A PAT is left alone.
func eraseCredential(c *ctx, dir, inst, password string) error {
	if inst == "" || password == "" {
		return nil
	}
	unlock, err := lockCredentials(dir, c.Now)
	if err != nil {
		return err
	}
	defer unlock()
	creds, err := loadCredentials(dir, nil)
	if err != nil {
		return err
	}
	e := creds.Instances[inst]
	if e == nil || e.Kind == "pat" || e.AccessToken != password {
		return nil
	}
	e.ExpiresAt = time.Time{}
	return saveCredentials(dir, creds)
}

// runSetupGit writes the helper lines to the global git config (design.md Decision 11).
func runSetupGit(c *ctx, args []string) error {
	fs := newFlags(c, "setup-git")
	if _, err := parseArgs(fs, args); err != nil {
		return err
	}
	if err := c.refuseBridged("configure for git"); err != nil {
		return err
	}
	if err := c.gitPreflight(); err != nil {
		return err
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	origin := originOf(s.instance)
	if _, err := c.globalHelper(origin); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]string{"instance": s.instance, "origin": origin})
	}
	fmt.Fprintf(c.Stdout, "Configured git to use katalog for %s (in ~/.gitconfig).\n", origin)
	return nil
}

// globalHelper writes the helper lines for origin to the global git config, unless they are
// already exactly there. It reports whether it wrote them.
func (c *ctx) globalHelper(origin string) (bool, error) {
	key := "credential." + origin + ".helper"
	if out, _ := c.quietGit("", "config", "--global", "--get-all", key); out == "\n"+helperValue+"\n" {
		return false, nil
	}
	if _, err := c.git("", "config", "--global", "--replace-all", key, ""); err != nil {
		return false, err
	}
	_, err := c.git("", "config", "--global", "--add", key, helperValue)
	return err == nil, err
}
