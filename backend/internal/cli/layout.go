package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// The local layout (local-layout design.md Decisions 2–5): everything the CLI clones lives under a
// base directory, as <base>/<host>/<owner>/{workspaces,attempts,katas}/<name>.

// baseMarker is the empty file that marks a directory as a base, so a reinstall finds it again.
const baseMarker = ".katalog-base"

// layout is a base directory and the host folder of one instance.
type layout struct{ base, host string }

func newLayout(base, instance string) layout { return layout{base: base, host: hostDir(instance)} }

func (l layout) owner(o string) string      { return filepath.Join(l.base, l.host, o) }
func (l layout) workspaces(o string) string { return filepath.Join(l.owner(o), "workspaces") }
func (l layout) attempts(o string) string   { return filepath.Join(l.owner(o), "attempts") }
func (l layout) katas(o string) string      { return filepath.Join(l.owner(o), "katas") }

// hostDir is the instance URL's host folder: the lowercased host without one leading "www.",
// with "_<port>" when the URL names a port (":" is awkward in Finder and invalid on Windows drives).
func hostDir(instance string) string {
	u, err := url.Parse(instance)
	if err != nil || u.Host == "" {
		return strings.ToLower(strings.NewReplacer("://", "_", ":", "_", "/", "_").Replace(instance))
	}
	h := strings.TrimPrefix(strings.ToLower(u.Hostname()), "www.")
	if p := u.Port(); p != "" {
		h += "_" + p
	}
	return h
}

// homeDir is $HOME, else the OS's idea of it.
func homeDir(getenv func(string) string) (string, error) {
	if h := getenv("HOME"); h != "" {
		return h, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", failErr("error", "no home directory: %s", err.Error()).withHint("set KATALOG_BASE_DIR or pass --base-dir")
	}
	return h, nil
}

// baseGuesses are the places a base is looked for by its marker, in order: ~/Katalog, ~/katalog,
// the XDG documents directory's Katalog, ~/Documents/Katalog (duplicates dropped). The first is
// the default base.
func baseGuesses(getenv func(string) string) ([]string, error) {
	home, err := homeDir(getenv)
	if err != nil {
		return nil, err
	}
	var out []string
	add := func(p string) {
		for _, o := range out {
			if o == p {
				return
			}
		}
		out = append(out, p)
	}
	add(filepath.Join(home, "Katalog"))
	add(filepath.Join(home, "katalog"))
	if d := xdgDocumentsDir(getenv, home); d != "" {
		add(filepath.Join(d, "Katalog"))
	}
	add(filepath.Join(home, "Documents", "Katalog"))
	return out, nil
}

// xdgDocumentsDir is $XDG_DOCUMENTS_DIR, else XDG_DOCUMENTS_DIR from user-dirs.dirs read as data
// (never by running xdg-user-dir); "" when neither names an absolute path other than home.
func xdgDocumentsDir(getenv func(string) string, home string) string {
	expand := func(v string) string {
		v = strings.Trim(strings.TrimSpace(v), `"`)
		v = strings.Replace(v, "${HOME}", home, 1)
		v = strings.Replace(v, "$HOME", home, 1)
		if !filepath.IsAbs(v) || filepath.Clean(v) == filepath.Clean(home) {
			return "" // XDG sets a disabled directory to $HOME
		}
		return filepath.Clean(v)
	}
	if v := getenv("XDG_DOCUMENTS_DIR"); v != "" {
		return expand(v)
	}
	cfg := getenv("XDG_CONFIG_HOME")
	if cfg == "" {
		cfg = filepath.Join(home, ".config")
	}
	f, err := os.Open(filepath.Join(cfg, "user-dirs.dirs"))
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if k, v, ok := strings.Cut(strings.TrimSpace(sc.Text()), "="); ok && k == "XDG_DOCUMENTS_DIR" {
			return expand(v)
		}
	}
	return ""
}

// absPath makes p absolute against the working directory, expanding a leading "~/".
func (c *ctx) absPath(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		home, err := homeDir(c.Getenv)
		if err != nil {
			return "", err
		}
		p = filepath.Join(home, strings.TrimPrefix(p, "~"))
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(c.Dir, p)
	}
	return filepath.Clean(p), nil
}

// Where a base came from, as setup reports it.
const (
	baseFromFlag     = "--base-dir"
	baseFromEnv      = "KATALOG_BASE_DIR"
	baseFromConfig   = "remembered"
	baseFromOther    = "remembered for another instance"
	baseFromMarker   = "found by its marker"
	baseFromDefault  = "default"
	baseFromQuestion = "asked"
	baseFromNowhere  = ""
)

// resolveBase finds instance's base (design.md Decision 2): flag, KATALOG_BASE_DIR, config.json
// for this instance, then (only when guess) config.json for the instance written last, a marker
// in one of baseGuesses, the first guess. Without guess and without a base it returns "".
func (c *ctx) resolveBase(cfgDir, instance, flag string, guess bool) (base, from string, err error) {
	switch {
	case flag != "":
		base, err = c.absPath(flag)
		return base, baseFromFlag, err
	case c.Getenv("KATALOG_BASE_DIR") != "":
		base, err = c.absPath(c.Getenv("KATALOG_BASE_DIR"))
		return base, baseFromEnv, err
	}
	conf, err := loadConfig(cfgDir)
	if err != nil {
		return "", "", err
	}
	if e := conf.Instances[instance]; e != nil && e.BaseDir != "" {
		return e.BaseDir, baseFromConfig, nil
	}
	if !guess {
		return "", baseFromNowhere, nil
	}
	var last *instanceConfig
	for k, e := range conf.Instances {
		if k != instance && e.BaseDir != "" && (last == nil || e.UpdatedAt.After(last.UpdatedAt)) {
			last = e
		}
	}
	if last != nil {
		return last.BaseDir, baseFromOther, nil
	}
	guesses, err := baseGuesses(c.Getenv)
	if err != nil {
		return "", "", err
	}
	for _, g := range guesses {
		if fi, err := os.Stat(filepath.Join(g, baseMarker)); err == nil && fi.Mode().IsRegular() {
			return g, baseFromMarker, nil
		}
	}
	return guesses[0], baseFromDefault, nil
}

// knownLayout is the layout start, resume and kata create clone into: a base from
// KATALOG_BASE_DIR or remembered for the instance, never a guess. ok is false without one.
func (c *ctx) knownLayout(s *session) (layout, bool, error) {
	base, _, err := c.resolveBase(s.dir, s.instance, "", false)
	if err != nil || base == "" {
		return layout{}, false, err
	}
	return newLayout(base, s.instance), true, nil
}

// ensureBase creates base and its marker.
func ensureBase(base string) error {
	if err := os.MkdirAll(base, 0o755); err != nil {
		return failErr("mkdir", "%s", err)
	}
	m := filepath.Join(base, baseMarker)
	if _, err := os.Lstat(m); errors.Is(err, fs.ErrNotExist) {
		if err := os.WriteFile(m, nil, 0o644); err != nil {
			return failErr("mkdir", "%s", err)
		}
	}
	return nil
}

// inLayoutWorkspace reports whether ws (a workspace clone's top level) is a folder of me's
// workspaces folder in l.
func inLayoutWorkspace(l layout, me, ws string) bool {
	return sameDir(filepath.Dir(ws), l.workspaces(me))
}

// ensureLinks creates the workspace links (design.md Decision 5) in ws: attempts -> ../../attempts
// and katas -> ../../katas, relative, targets created first. An entry of either name that is not
// a link to its shared folder is left as it is and reported. It returns whether it created a link.
func (c *ctx) ensureLinks(l layout, me, ws string) (bool, error) {
	created := false
	for _, n := range []struct{ name, target string }{{"attempts", l.attempts(me)}, {"katas", l.katas(me)}} {
		if err := os.MkdirAll(n.target, 0o755); err != nil {
			return created, failErr("mkdir", "%s", err)
		}
		p := filepath.Join(ws, n.name)
		fi, err := os.Lstat(p)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Symlink(filepath.Join("..", "..", n.name), p); err != nil {
				return created, failErr("mkdir", "%s", err)
			}
			created = true
		case err != nil:
			return created, failErr("error", "%s", err)
		case fi.Mode()&fs.ModeSymlink == 0 || !sameDir(p, n.target):
			what := "a file"
			if fi.Mode()&fs.ModeSymlink != 0 {
				what = "a link elsewhere"
			} else if fi.IsDir() {
				what = "a directory"
			}
			c.warn("%s in %s is %s, not the shared folder %s; left as it is", n.name, ws, what, n.target)
		}
	}
	return created, nil
}

// linkWorkspaceHere creates the workspace links when the working directory is in a workspace
// clone under l (start and resume); failures are warnings.
func (c *ctx) linkWorkspaceHere(l layout, me string) {
	root, ws, err := findWorkspace(c.Dir)
	if err != nil || ws == nil || !inLayoutWorkspace(l, me, root) {
		return
	}
	if _, err := c.ensureLinks(l, me, root); err != nil {
		c.warn("could not link attempts and katas in %s: %s", root, err)
	}
}

// fmtBase is the "Base folder: …" line of setup.
func fmtBase(base, from, instance string) string {
	if from == baseFromConfig {
		return fmt.Sprintf("Base folder: %s (already remembered for %s).", base, instance)
	}
	return fmt.Sprintf("Base folder: %s (remembered for %s).", base, instance)
}
