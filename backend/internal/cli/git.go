package cli

import (
	"bytes"
	"io"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

const helperValue = "!katalog git-credential"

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
	path, err := exec.LookPath("git")
	if err != nil {
		return failErr("git_missing", "git is not installed or not on PATH").withHint("install git: https://git-scm.com/downloads")
	}
	cmd := exec.CommandContext(c.Ctx, path, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0") // fail instead of asking for a password nobody can type
	cmd.Stdout, cmd.Stderr = stdout, c.Stderr
	if err := cmd.Run(); err != nil {
		return failErr("git_failed", "git %s failed: %v", args[0], err)
	}
	return nil
}

// helperArgs are the two -c pairs of design.md Decision 10: an empty helper resets the list git
// built from system/global config, the second one is ours. Valid after "git clone".
func helperArgs(origin string) []string {
	key := "credential." + origin + ".helper="
	return []string{"-c", key, "-c", key + helperValue}
}

// cloneRepo clones url into dir with the helper configuration written before the fetch.
func (c *ctx) cloneRepo(origin, url, dir string) error {
	args := append([]string{"clone"}, helperArgs(origin)...)
	return c.gitStream("", append(args, url, dir)...)
}

// configureHelper (re)applies the helper lines in the repository at dir.
func (c *ctx) configureHelper(dir, origin string) error {
	key := "credential." + origin + ".helper"
	if err := c.gitStream(dir, "config", "--replace-all", key, ""); err != nil {
		return err
	}
	return c.gitStream(dir, "config", "--add", key, helperValue)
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
