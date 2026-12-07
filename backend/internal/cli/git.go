package cli

import (
	"bytes"
	"context"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
)

// helperValue is git's credential helper entry: this client, by the name it is installed as.
const helperValue = "!" + progName + " git-credential"

// git runs git in dir ("" = the current directory) and returns its stdout; git's stderr goes to
// c.Stderr. Use it for commands whose output is parsed (rev-parse, status, remote get-url).
func (c *ctx) git(dir string, args ...string) (string, error) {
	var out bytes.Buffer
	err := c.gitTo(&out, dir, args...)
	return out.String(), err
}

// gitStream runs git with both stdout and stderr sent to c.Stderr (clone, push, pull).
func (c *ctx) gitStream(dir string, args ...string) error {
	return c.gitTo(c.Stderr, dir, args...)
}

func (c *ctx) gitTo(stdout io.Writer, dir string, args ...string) error {
	if err := c.gitPreflight(); err != nil {
		return err
	}
	cmd := exec.CommandContext(c.Ctx, "git", append(c.rewriteArgs(), args...)...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0") // fail instead of asking for a password nobody can type
	cmd.Stdout, cmd.Stderr = stdout, c.Stderr
	if err := cmd.Run(); err != nil {
		return failErr("git_failed", "git %s failed: %v", args[0], err)
	}
	return nil
}

// minGitMinor is the oldest git 2.x the CLI works with: status --porcelain=v2 needs 2.11, an
// empty credential.helper resetting the list 2.9 (one-step-setup design.md Decision 20).
const minGitMinor = 11

var gitVersionRE = regexp.MustCompile(`^git version (\d+)\.(\d+)\S*`)

// gitPreflight checks, once per invocation, that git is on PATH and new enough: git_missing or
// git_too_old (exit 1) with a hint for this platform. Every git run goes through it.
func (c *ctx) gitPreflight() error {
	if !c.gitChecked {
		c.gitChecked, c.gitErr = true, checkGit(c.Ctx, runtime.GOOS, "/etc/os-release")
	}
	return c.gitErr
}

func checkGit(ctx context.Context, goos, osRelease string) error {
	hint := func(e *Error, verb string) *Error {
		h := gitHint(goos, osRelease)
		if strings.HasPrefix(h, "https://") {
			return e.withHint("%s git from %s", verb, h)
		}
		return e.withHint("%s git with: %s", verb, h)
	}
	path, err := exec.LookPath("git")
	if err != nil {
		return hint(failErr("git_missing", "git is required but was not found on PATH (git_missing)"), "install")
	}
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return hint(failErr("git_missing", "%s does not run: %v (git_missing)", path, err), "install")
	}
	m := gitVersionRE.FindStringSubmatch(strings.TrimSpace(string(out)))
	if m == nil {
		return nil // ponytail: an unknown version format is let through; git itself fails loudly if unusable
	}
	major, _ := strconv.Atoi(m[1])
	minor, _ := strconv.Atoi(m[2])
	if major < 2 || major == 2 && minor < minGitMinor {
		ver := strings.TrimPrefix(m[0], "git version ")
		return hint(failErr("git_too_old", "git %s is too old; katalog needs 2.%d or newer (git_too_old)", ver, minGitMinor), "upgrade")
	}
	return nil
}

// gitHint is how to install git on goos: a command, or the download page. On Linux the
// distribution comes from ID and ID_LIKE in the os-release file.
func gitHint(goos, osRelease string) string {
	switch goos {
	case "darwin":
		return "xcode-select --install (or: brew install git)"
	case "linux":
		b, _ := os.ReadFile(osRelease)
		var ids []string
		for _, line := range strings.Split(string(b), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok && (k == "ID" || k == "ID_LIKE") {
				ids = append(ids, strings.Fields(strings.Trim(v, `"'`))...)
			}
		}
		for _, id := range ids {
			switch id {
			case "debian", "ubuntu":
				return "sudo apt install git"
			case "fedora":
				return "sudo dnf install git"
			case "arch":
				return "sudo pacman -S git"
			}
		}
	}
	return "https://git-scm.com/downloads"
}

// helperArgs are the two -c pairs of design.md Decision 10: an empty helper resets the list git
// built from system/global config, the second one is ours. Valid after "git clone".
func helperArgs(origin string) []string {
	key := "credential." + origin + ".helper="
	return []string{"-c", key, "-c", key + helperValue}
}

// cloneRepo clones url into dir with the clone's configuration written before the fetch: the
// helper lines, or in bridged mode the bridge rewrite (which gitTo also puts in front of the clone).
func (c *ctx) cloneRepo(origin, url, dir string) error {
	args := append([]string{"clone"}, helperArgs(origin)...)
	if c.isBridged() {
		args = []string{"clone", "-c", c.rewriteKey() + "=" + rewriteValue(origin)}
	}
	return c.gitStream("", append(args, url, dir)...)
}

// configureClone (re)applies the clone's configuration in the repository at dir, one way only:
// the helper lines and no bridge rewrite of origin, or in bridged mode the bridge rewrite and no
// helper lines for origin (workbench-bridged-cli design.md Decision 3).
func (c *ctx) configureClone(dir, origin string) error {
	key := "credential." + origin + ".helper"
	if c.isBridged() {
		if err := c.unsetAll(dir, key); err != nil {
			return err
		}
		return c.gitStream(dir, "config", "--replace-all", c.rewriteKey(), rewriteValue(origin))
	}
	if err := c.dropRewrites(dir, origin); err != nil {
		return err
	}
	if err := c.gitStream(dir, "config", "--replace-all", key, ""); err != nil {
		return err
	}
	return c.gitStream(dir, "config", "--add", key, helperValue)
}

// unsetAll removes every value of key from dir's own configuration; a missing key is fine.
func (c *ctx) unsetAll(dir, key string) error {
	if out, _ := c.quietGit(dir, "config", "--local", "--get-all", key); out == "" {
		return nil
	}
	return c.gitStream(dir, "config", "--local", "--unset-all", key)
}

// dropRewrites removes the insteadOf entries of dir's own configuration that rewrite origin's
// /git/ URLs (left by a bridged CLI, e.g. in a clone copied out of the workbench).
func (c *ctx) dropRewrites(dir, origin string) error {
	out, _ := c.quietGit(dir, "config", "--local", "--get-regexp", `^url\..*\.insteadof$`)
	for _, line := range strings.Split(out, "\n") {
		key, val, ok := strings.Cut(line, " ")
		if !ok || val != rewriteValue(origin) {
			continue
		}
		if err := c.gitStream(dir, "config", "--local", "--unset-all", key, "^"+regexp.QuoteMeta(val)+"$"); err != nil {
			return err
		}
	}
	return nil
}

// originOf is scheme://host[:port] of an instance URL.
func originOf(instance string) string {
	u, err := url.Parse(instance)
	if err != nil || u.Host == "" {
		return strings.TrimRight(instance, "/")
	}
	return u.Scheme + "://" + u.Host
}

// parseOrigin splits a remote URL of the form <instance>/git/<owner>/<name>[.git].
func parseOrigin(instance, remoteURL string) (owner, name string, ok bool) {
	rest, found := strings.CutPrefix(remoteURL, strings.TrimRight(instance, "/")+"/git/")
	if !found {
		return "", "", false
	}
	owner, name, found = strings.Cut(strings.TrimSuffix(strings.TrimRight(rest, "/"), ".git"), "/")
	if !found || owner == "" || name == "" || strings.Contains(name, "/") {
		return "", "", false
	}
	return owner, name, true
}

// localState is a clone's branch and how it differs from its upstream and working tree.
type localState struct {
	branch        string // "(detached)" when HEAD is detached
	ahead, behind int    // against the upstream; 0 without one
	dirty         int    // changed, staged or untracked paths
}

func (c *ctx) localState(dir string) (localState, error) {
	out, err := c.git(dir, "status", "--porcelain=v2", "--branch")
	if err != nil {
		return localState{}, err
	}
	var s localState
	for _, line := range strings.Split(out, "\n") {
		switch f := strings.Fields(line); {
		case len(f) == 0:
		case strings.HasPrefix(line, "# branch.head "):
			s.branch = f[2]
		case strings.HasPrefix(line, "# branch.ab "):
			s.ahead, _ = strconv.Atoi(strings.TrimPrefix(f[2], "+"))
			s.behind, _ = strconv.Atoi(strings.TrimPrefix(f[3], "-"))
		case line[0] != '#':
			s.dirty++
		}
	}
	return s, nil
}

// ensureExclude lists /.katalog/ once in the clone's own exclude file (Decision 7).
func (c *ctx) ensureExclude(dir string) error {
	out, err := c.quietGit(dir, "rev-parse", "--git-path", "info/exclude")
	if err != nil {
		return err
	}
	p := strings.TrimSpace(out)
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	old, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	for _, line := range strings.Split(string(old), "\n") {
		if strings.TrimSpace(line) == "/.katalog/" {
			return nil
		}
	}
	add := "/.katalog/\n"
	if len(old) > 0 {
		add = "\n" + add
		if old[len(old)-1] == '\n' {
			add = add[1:]
		}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(add); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}
