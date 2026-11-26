package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
)

func init() {
	commands["workspace status"] = command{run: runWorkspaceStatus, usage: "\tshow whether this workspace is up to date"}
	commands["workspace regenerate"] = command{run: runWorkspaceRegenerate, usage: "\tregenerate this workspace on the server (then: git pull)"}
}

type workspaceView struct {
	ID              string  `json:"id"`
	Owner           string  `json:"owner"`
	Name            string  `json:"name"`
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
	return nil, nil, nil, failErr("not_found", "You have no workspace %s/%s on %s", owner, name, s.instance)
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
		outdated = "yes (persona, agent or templates changed since). Run: katalog workspace regenerate"
	}
	fmt.Fprintf(c.Stdout, "Workspace %s/%s on %s\nPersona:    %s\nAgent:      %s\nGenerated:  %s\nOutdated:   %s\n",
		w.Owner, w.Name, s.instance, w.Persona, w.Agent, gen, outdated)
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
