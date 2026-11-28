package cli

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func init() {
	commands["workspace status"] = command{run: runWorkspaceStatus, usage: "\tshow whether this workspace is up to date"}
	commands["workspace regenerate"] = command{run: runWorkspaceRegenerate, usage: "\tregenerate this workspace on the server (then: git pull)"}
	commands["workspace edit"] = command{run: runWorkspaceEdit, usage: "--objective <text>\tchange this workspace's objective (then: workspace regenerate)"}
	commands["workspace create"] = command{run: runWorkspaceCreate, usage: "<name> --persona <ref> --agent <ref> [--objective <text>]\tcreate a workspace (then: katalog setup <owner>/<name>)"}
	commands["workspace delete"] = command{run: runWorkspaceDelete, usage: "<name>\tdelete one of your workspaces after typing its name (--yes: without asking)"}
}

type workspaceView struct {
	ID              string  `json:"id"`
	Owner           string  `json:"owner"`
	Name            string  `json:"name"`
	Objective       string  `json:"objective"`
	GeneratedCommit *string `json:"generatedCommit"`
	GeneratedAt     *string `json:"generatedAt"`
	Outdated        bool    `json:"outdated"`
	Changed         bool    `json:"changed"`
	Persona         refView `json:"persona"`
	Agent           refView `json:"agent"`
}

type refView struct{ Owner, Name, Title string }

func (r refView) String() string { return fmt.Sprintf("%s (%s/%s)", r.Title, r.Owner, r.Name) }

// findOwnWorkspace is steps 1-4 of workspace-guides design.md Decision 7: the workspace named by
// the nearest .katalog/workspace.json, as the api lists it (raw as well, for --json).
func findOwnWorkspace(c *ctx) (*session, *workspaceView, json.RawMessage, error) {
	_, wf, err := findWorkspace(c.Dir)
	if err != nil {
		return nil, nil, nil, err
	}
	if wf == nil {
		return nil, nil, nil, failErr("not_in_workspace", "not inside a Katalog workspace (no .katalog/workspace.json here or above)")
	}
	owner, name, ok := strings.Cut(wf.Workspace, "/")
	if !ok || !isSlug(owner) || !isSlug(name) {
		return nil, nil, nil, failErr("bad_workspace", ".katalog/workspace.json: invalid workspace %q: want <owner>/<name>", wf.Workspace)
	}
	s, err := c.session(true)
	if err != nil {
		return nil, nil, nil, err
	}
	var me struct{ Handle string }
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/me", nil, nil, &me); err != nil {
		return nil, nil, nil, err
	}
	if owner != me.Handle {
		return nil, nil, nil, failErr("wrong_account", "%s/%s belongs to %s, but the CLI is logged in to %s as %s", owner, name, owner, s.instance, me.Handle).
			withHint("run katalog logout --instance %s and log in as %s", s.instance, owner)
	}
	var list struct{ Workspaces []json.RawMessage }
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/workspaces", nil, nil, &list); err != nil {
		return nil, nil, nil, err
	}
	for _, raw := range list.Workspaces {
		var w workspaceView
		if json.Unmarshal(raw, &w) == nil && w.Name == name {
			return s, &w, raw, nil
		}
	}
	return nil, nil, nil, failErr("not_found", "You have no workspace %s/%s on %s: it was deleted, or it never existed there", owner, name, s.instance).
		withHint("this folder is no longer connected to Katalog; create a new workspace at %s", workspacesPage(s.instance, owner)+"/new")
}

// workspacesPage is the Workspaces tab of handle's profile on inst.
func workspacesPage(inst, handle string) string {
	return strings.TrimRight(inst, "/") + "/" + handle + "/workspaces"
}

// orNone shows "" as "-".
func orNone(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func runWorkspaceStatus(c *ctx, args []string) error {
	fs := newFlags(c, "workspace status")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("workspace status takes no arguments")
	}
	s, w, raw, err := findOwnWorkspace(c)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	gen := "not generated yet"
	if w.GeneratedCommit != nil {
		gen = "commit " + short(*w.GeneratedCommit)
		if t, err := time.Parse(time.RFC3339, deref(w.GeneratedAt)); err == nil {
			gen = t.UTC().Format("2006-01-02 15:04 UTC") + ", " + gen
		}
	}
	outdated := "no"
	if w.Outdated {
		outdated = "yes (objective, persona, agent or templates changed since). Run: katalog workspace regenerate"
	}
	fmt.Fprintf(c.Stdout, "Workspace %s/%s on %s\nObjective:  %s\nPersona:    %s\nAgent:      %s\nGenerated:  %s\nOutdated:   %s\n",
		w.Owner, w.Name, s.instance, orNone(w.Objective), w.Persona, w.Agent, gen, outdated)
	return nil
}

func runWorkspaceRegenerate(c *ctx, args []string) error {
	fs := newFlags(c, "workspace regenerate")
	persona := fs.String("persona", "", "switch to this `persona` (<owner>/<name> or <name>)")
	agent := fs.String("agent", "", "switch to this `agent` definition (<owner>/<name> or <name>)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("workspace regenerate takes no arguments")
	}
	s, w, _, err := findOwnWorkspace(c)
	if err != nil {
		return err
	}
	body := map[string]string{}
	if *persona != "" {
		body["persona"] = *persona
	}
	if *agent != "" {
		body["agent"] = *agent
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/workspaces/"+url.PathEscape(w.ID)+"/regenerate", nil, body, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var res workspaceView
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	if res.Changed {
		fmt.Fprintf(c.Stdout, "Regenerated %s/%s: new commit %s. Run: git pull --ff-only\n", w.Owner, w.Name, short(deref(res.GeneratedCommit)))
	} else {
		fmt.Fprintf(c.Stdout, "%s/%s is already up to date.\n", w.Owner, w.Name)
	}
	return nil
}

func deref(p *string) string {
	if p == nil {
		return ""
	}
	return *p
}

func runWorkspaceEdit(c *ctx, args []string) error {
	fs := newFlags(c, "workspace edit")
	objective := fs.String("objective", "", "the workspace's new `objective`, one line (\"\" clears it)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("workspace edit takes no arguments")
	}
	set := false
	fs.Visit(func(f *flag.Flag) { set = set || f.Name == "objective" })
	if !set {
		return usageErr("workspace edit needs --objective")
	}
	s, w, _, err := findOwnWorkspace(c)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPatch, "/api/v1/workspaces/"+url.PathEscape(w.ID), nil, map[string]string{"objective": *objective}, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var res workspaceView
	if err := json.Unmarshal(raw, &res); err != nil {
		return err
	}
	fmt.Fprintf(c.Stdout, "Objective of %s/%s: %s\n", res.Owner, res.Name, orNone(res.Objective))
	if res.Outdated {
		fmt.Fprintln(c.Stdout, "Run katalog workspace regenerate, then git pull --ff-only, to bring it into this workspace.")
	}
	return nil
}

func runWorkspaceCreate(c *ctx, args []string) error {
	fs := newFlags(c, "workspace create")
	persona := fs.String("persona", "", "the `persona` (<owner>/<name> or <name>; required)")
	agent := fs.String("agent", "", "the `agent` definition (<owner>/<name> or <name>; required)")
	objective := fs.String("objective", "", "what you want to achieve, one line (optional)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || !isSlug(pos[0]) {
		return usageErr("workspace create takes one name: lowercase letters, digits and single hyphens")
	}
	if *persona == "" || *agent == "" {
		return usageErr("workspace create needs --persona and --agent (see %s)", "katalog workspace create --help")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	body := map[string]string{"name": pos[0], "persona": *persona, "agent": *agent, "objective": *objective}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/workspaces", nil, body, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var w workspaceView
	if err := json.Unmarshal(raw, &w); err != nil {
		return err
	}
	fmt.Fprintf(c.Stdout, "Created the workspace %s/%s: %s/%s\nClone it with: katalog setup %s/%s\n",
		w.Owner, w.Name, workspacesPage(s.instance, w.Owner), w.ID, w.Owner, w.Name)
	return nil
}

func runWorkspaceDelete(c *ctx, args []string) error {
	fs := newFlags(c, "workspace delete")
	yes := fs.Bool("yes", false, "delete without asking (for agents and scripts)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 || !isSlug(pos[0]) {
		return usageErr("workspace delete takes one workspace name (lowercase, without owner)")
	}
	name := pos[0]
	if !*yes && !isTerminal(c.Stdin) {
		return usageErr("workspace delete needs --yes when stdin is not a terminal")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var list struct{ Workspaces []workspaceView }
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/workspaces", nil, nil, &list); err != nil {
		return err
	}
	var w *workspaceView
	for i := range list.Workspaces {
		if list.Workspaces[i].Name == name {
			w = &list.Workspaces[i]
		}
	}
	if w == nil {
		return failErr("not_found", "You have no workspace %s on %s", name, s.instance)
	}
	if !*yes {
		fmt.Fprintf(c.Stderr, "Type %s to delete the workspace %s/%s and its repository: ", name, w.Owner, name)
		line, _ := bufio.NewReader(c.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != name {
			return failErr("not_confirmed", "not confirmed; nothing was deleted")
		}
	}
	if err := s.do(c.Ctx, http.MethodDelete, "/api/v1/workspaces/"+url.PathEscape(w.ID), nil, nil, nil); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(map[string]any{"owner": w.Owner, "name": name, "id": w.ID, "deleted": true})
	}
	fmt.Fprintf(c.Stdout, "Deleted the workspace %s/%s. Your attempts and katas are kept. Local clones are untouched; remove them by hand.\n", w.Owner, name)
	return nil
}
