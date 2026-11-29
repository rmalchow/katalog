package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

func init() {
	commands["setup"] = command{run: runSetup, usage: "[<owner>/<workspace> [<dir>]]\tlog in, configure git and clone your workspace into the base folder (each step only if needed)"}
}

// workspaceItem is the part of an entry of GET /api/v1/workspaces setup reads.
type workspaceItem struct {
	Owner           string  `json:"owner"`
	Name            string  `json:"name"`
	CloneURL        string  `json:"cloneUrl"`
	GeneratedCommit *string `json:"generatedCommit"`
	Agent           struct {
		Title string `json:"title"`
	} `json:"agent"`
}

// runSetup is katalog setup (one-step-setup design.md Decision 10): git preflight, login (device
// flow), owner check, setup-git, base folder (local-layout), workspace lookup, clone and links,
// final line. Every step that is already done is skipped and said so. It never reads stdin: the
// install script runs it with </dev/null.
func runSetup(c *ctx, args []string) error {
	fs := newFlags(c, "setup")
	noBrowser := fs.Bool("no-browser", false, "print the login URL instead of opening a browser")
	dirFlag := fs.String("dir", "", "clone the workspace into this `directory` instead of the base folder's layout")
	baseFlag := fs.String("base-dir", "", "keep workspaces, attempts and katas under this `directory` (remembered per instance)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 2 {
		return usageErr("setup takes at most <owner>/<workspace> and a directory")
	}
	var owner, name, target string
	if len(pos) > 0 {
		var ok bool
		owner, name, ok = strings.Cut(pos[0], "/")
		if !ok || !isSlug(owner) || !isSlug(name) {
			return usageErr("invalid workspace %q: want <owner>/<name> (lowercase), as shown on the workspace page", pos[0])
		}
	}
	if len(pos) == 2 {
		if *dirFlag != "" {
			return usageErr("give the directory once: as --dir or after the workspace")
		}
		*dirFlag = pos[1]
	}
	if *dirFlag != "" {
		if owner == "" {
			return usageErr("--dir needs <owner>/<workspace>")
		}
		if target, err = c.absPath(*dirFlag); err != nil {
			return err
		}
	}
	if err := c.gitPreflight(); err != nil {
		return err
	}
	out := c.Stdout // human progress; with --json stdout carries only the result
	if c.json {
		out = c.Stderr
	}
	res := map[string]any{"login": "existing", "git": "unchanged", "workspace": nil, "dir": nil, "cloned": false, "baseDir": nil}

	// 1. Login.
	s, err := c.session(false)
	if err != nil {
		return err
	}
	res["instance"] = s.instance
	var me struct{ Handle string }
	if s.entry != nil {
		err = s.do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me)
		var e *Error
		if err != nil && (!errors.As(err, &e) || e.Exit != 3) {
			return err
		}
		if err == nil {
			fmt.Fprintf(out, "Already logged in to %s as %s.\n", s.instance, me.Handle)
		}
	}
	if me.Handle == "" {
		md, err := fetchMetadata(c.Ctx, tokenHTTP, s.instance)
		if err != nil {
			return err
		}
		tok, err := deviceLogin(c, s.instance, md, *noBrowser)
		if err != nil {
			return err
		}
		e, err := completeLogin(c, s.dir, s.instance, md, tok)
		if err != nil {
			return err
		}
		if s, err = c.session(true); err != nil {
			return err
		}
		me.Handle, res["login"] = e.Handle, "new"
		fmt.Fprintf(out, "Logged in to %s as %s.\n", s.instance, me.Handle)
	}
	res["handle"] = me.Handle

	// 2. Owner check, before anything else changes.
	if owner != "" && owner != me.Handle {
		return failErr("wrong_account", "%s/%s belongs to %s, but the CLI is logged in to %s as %s", owner, name, owner, s.instance, me.Handle).
			withHint("run katalog logout --instance %s and run the setup again", s.instance)
	}

	// 3. git.
	origin := originOf(s.instance)
	changed, err := c.globalHelper(origin)
	if err != nil {
		return err
	}
	if changed {
		res["git"] = "configured"
		fmt.Fprintf(out, "Configured git to use katalog for %s (in ~/.gitconfig).\n", origin)
	} else {
		fmt.Fprintf(out, "git already uses katalog for %s.\n", origin)
	}

	// 4. Base folder (local-layout design.md Decision 2), created with its marker and remembered.
	base, from, err := c.resolveBase(s.dir, s.instance, *baseFlag, true)
	if err != nil {
		return err
	}
	if err := ensureBase(base); err != nil {
		return err
	}
	if from != baseFromConfig {
		if err := rememberBase(s.dir, s.instance, base, c.Now); err != nil {
			return err
		}
	}
	fmt.Fprintln(out, fmtBase(base, from, s.instance))
	res["baseDir"] = base
	l := newLayout(base, s.instance)
	if target == "" && owner != "" {
		target = filepath.Join(l.workspaces(me.Handle), name)
	}

	var final string
	if owner == "" {
		final = fmt.Sprintf("Done. Create a workspace at %s/workspaces/new, then run katalog setup %s/<name>.", s.instance, me.Handle)
	} else {
		// 5. Workspace.
		var list struct{ Workspaces []json.RawMessage }
		if err := s.do(c.Ctx, http.MethodGet, "/api/v1/workspaces", nil, nil, &list); err != nil {
			return err
		}
		var ws *workspaceItem
		for _, raw := range list.Workspaces {
			var w workspaceItem
			if json.Unmarshal(raw, &w) == nil && w.Name == name {
				ws, res["workspace"] = &w, raw
				break
			}
		}
		if ws == nil {
			return failErr("not_found", "You have no workspace %s/%s on %s", owner, name, s.instance).
				withHint("create it at %s/workspaces/new", s.instance)
		}
		if ws.GeneratedCommit == nil {
			c.warn("the workspace has not been generated yet; regenerate it on its page")
		}

		// 6. Clone and link.
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return failErr("mkdir", "%s", err)
		}
		cloned, err := c.cloneWorkspace(s, ws, target, out)
		if err != nil {
			return err
		}
		if inLayoutWorkspace(l, me.Handle, target) {
			if linked, err := c.ensureLinks(l, me.Handle, target); err != nil {
				return err
			} else if linked {
				fmt.Fprintln(out, "Linked attempts and katas in the workspace.")
			}
		}
		res["dir"], res["cloned"] = target, cloned
		agent := ws.Agent.Title
		if agent == "" {
			agent = "your coding agent"
		}
		final = fmt.Sprintf("Done. Open %s in %s and say: \"start a kata\".", target, agent)
	}

	// 7.–9. Final line, PATH warning, version note.
	if c.json {
		if err := c.printJSON(res); err != nil {
			return err
		}
	} else {
		fmt.Fprintf(out, "\n%s\n", final)
	}
	if _, err := exec.LookPath(progName); err != nil {
		where := "the directory " + progName + " is installed in"
		if exe, err := os.Executable(); err == nil {
			where = filepath.Dir(exe)
		}
		c.warn("%s is not on your PATH, but git needs it there to run \"%s\"; add %s to PATH", progName, helperValue, where)
	}
	if info, err := fetchInstanceInfo(c, s.instance); err == nil {
		if note := versionNote(s.instance, info); note != "" {
			fmt.Fprintln(out, note)
		}
	}
	return nil
}

// cloneWorkspace clones ws into target unless target already is that clone. An existing empty
// directory is cloned into; anything else there is dir_exists and stays untouched.
func (c *ctx) cloneWorkspace(s *session, ws *workspaceItem, target string, out io.Writer) (bool, error) {
	ref := ws.Owner + "/" + ws.Name
	if entries, err := os.ReadDir(target); err == nil && len(entries) > 0 || err != nil && exists(target) {
		top, o, n, err := c.originRepo(s.instance, target)
		if err != nil {
			return false, err
		}
		if !sameDir(top, target) || o != ws.Owner || n != ws.Name {
			return false, failErr("dir_exists", "%s already exists and is not a clone of %s; nothing was changed", target, ref).
				withHint("pass another directory: katalog setup %s --dir <dir>", ref)
		}
		fmt.Fprintf(out, "%s is already a clone of %s; skipped (git pull updates it).\n", target, ref)
		return false, nil
	}
	if _, err := s.fresh(c.Ctx, false); err != nil { // a fresh token for git's helper child
		return false, err
	}
	if err := c.cloneRepo(originOf(s.instance), ws.CloneURL, target); err != nil {
		return false, err
	}
	fmt.Fprintf(out, "Cloned %s into %s.\n", ref, target)
	return true, nil
}
