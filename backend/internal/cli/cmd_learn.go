package cli

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	commands["learn"] = command{run: runLearn, usage: "[<workspace>]\tgo into your workspace: open the editor and start your coding agent"}
	commands["work"] = command{run: runLearn, usage: "[<workspace>]\tsynonym of learn"}
}

// runLearn is katalog learn and katalog work (guided-setup design.md Decision 10): the last steps
// of setup, each only if needed, without login and without questions.
func runLearn(c *ctx, args []string) error {
	fs := newFlags(c, c.name)
	noStart := fs.Bool("no-start", false, "make the workspace ready, start nothing")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usageErr("%s takes at most one workspace", c.name)
	}
	var owner, name string
	if len(pos) == 1 {
		var ok bool
		if owner, name, ok = strings.Cut(pos[0], "/"); !ok {
			owner, name = "", pos[0]
		}
		if owner != "" && !isSlug(owner) || !isSlug(name) {
			return usageErr("invalid workspace %q: want <name> or <owner>/<name> (lowercase)", pos[0])
		}
	}
	// The workspace of the current directory, when no argument names one.
	target := ""
	if name == "" {
		root, wf, err := findWorkspace(c.Dir)
		if err != nil {
			return err
		}
		if wf != nil {
			o, n, ok := strings.Cut(wf.Workspace, "/")
			if !ok || !isSlug(o) || !isSlug(n) {
				return failErr("bad_workspace", ".katalog/workspace.json: invalid workspace %q: want <owner>/<name>", wf.Workspace)
			}
			owner, name, target = o, n, root
		}
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var me struct{ Handle string }
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me); err != nil {
		return err
	}
	mem, err := instanceSettings(s.dir, s.instance)
	if err != nil {
		return err
	}
	if name == "" {
		name = mem.Workspace
	}
	if name == "" {
		return newErr("needs_answer", 2, "which workspace? None is named, this folder is not one, and none is remembered for %s", s.instance).
			withHint("run: %s %s <name>, or %s setup to choose one", progName, c.name, progName)
	}
	if owner != "" && owner != me.Handle {
		return failErr("wrong_account", "%s/%s belongs to %s, but the CLI is logged in to %s as %s", owner, name, owner, s.instance, me.Handle).
			withHint("run katalog logout --instance %s and log in as %s", s.instance, owner)
	}
	l, haveBase, err := c.knownLayout(s)
	if err != nil {
		return err
	}
	if target == "" {
		if !haveBase {
			return newErr("needs_answer", 2, "no base folder is remembered for %s", s.instance).
				withHint("run: %s setup", progName)
		}
		target = filepath.Join(l.workspaces(me.Handle), name)
	}
	list, err := listWorkspaces(s)
	if err != nil {
		return err
	}
	ws := findByName(list, name)
	if ws == nil {
		return failErr("not_found", "You have no workspace %s/%s on %s", me.Handle, name, s.instance).
			withHint("create one with: %s setup", progName)
	}
	out := c.Stdout

	// Clone and links, only if needed.
	if !exists(filepath.Join(target, ".git")) {
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return failErr("mkdir", "%s", err)
		}
		if _, err := c.cloneWorkspace(s, ws, target, out); err != nil {
			return err
		}
	}
	hostFolder := ""
	if haveBase {
		hostFolder = filepath.Join(l.base, l.host)
		if inLayoutWorkspace(l, me.Handle, target) {
			if linked, err := c.ensureLinks(l, me.Handle, target); err != nil {
				return err
			} else if linked {
				fmt.Fprintln(out, "Linked attempts and katas in the workspace.")
			}
		}
	}

	// The harness: the workspace's agent's, unless none is remembered.
	var h *harness
	if mem.Harness != harnessNone {
		if wh, ok := harnessFor(ws.agentRef()); ok {
			h = &wh
		}
	}
	if h != nil && mem.Grant != nil && *mem.Grant {
		if err := c.grant(*h, target, hostFolder, out); err != nil {
			return err
		}
	}
	editor := mem.Editor
	if editor == "" {
		editor = editorNone
	}
	return c.finishWorkspace(s, h, ws, target, hostFolder, editor, false, !*noStart, out)
}
