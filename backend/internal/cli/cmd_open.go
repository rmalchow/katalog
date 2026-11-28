package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

func init() {
	commands["open"] = command{run: runOpen, usage: "[target] [ref]\tshow a Katalog page in your following browser tab, else open it here " +
		"(targets: dashboard, katas, kata, my-katas, attempts, attempt, workspaces, workspace, questionnaires, questionnaire, profile; --tab, --print)"}
}

// navigateAnswer is the api's answer to POST /api/v1/navigate.
type navigateAnswer struct {
	URL   string `json:"url"`
	Path  string `json:"path"`
	Label string `json:"label"`
	Shown bool   `json:"shown"`
	Tabs  int    `json:"tabs"`
}

// navigate asks the api to show target in the user's following tabs (follow-agent design.md Decision 8).
func navigate(c *ctx, s *session, target map[string]string) (*navigateAnswer, json.RawMessage, error) {
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/navigate", nil, target, &raw); err != nil {
		return nil, nil, err
	}
	var a navigateAnswer
	if err := json.Unmarshal(raw, &a); err != nil {
		return nil, nil, unreachableErr("unexpected navigate answer: %s", err)
	}
	return &a, raw, nil
}

func runOpen(c *ctx, args []string) error {
	fs := newFlags(c, "open")
	tab := fs.String("tab", "", "kata: the `tab` to show (overview, files or reviews)")
	printOnly := fs.Bool("print", false, "only print the URL when no tab follows; do not open a browser")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	target := "dashboard"
	if len(pos) > 0 {
		target, pos = pos[0], pos[1:]
	}
	body := map[string]string{"target": target}
	one := func(field string, required bool) error {
		switch {
		case len(pos) > 1:
			return usageErr("open %s takes at most one reference", target)
		case len(pos) == 1:
			body[field] = pos[0]
		case required:
			return usageErr("open %s needs a reference", target)
		}
		return nil
	}
	if *tab != "" && target != "kata" {
		return usageErr("--tab is only for open kata")
	}
	var s *session
	switch target {
	case "dashboard", "my-katas", "attempts", "workspaces", "questionnaires":
		if len(pos) > 0 {
			return usageErr("open %s takes no reference", target)
		}
	case "katas":
		if q := strings.TrimSpace(strings.Join(pos, " ")); q != "" {
			body["q"] = q
		}
	case "kata":
		if err := one("kata", true); err != nil {
			return err
		}
		switch *tab {
		case "", "overview", "files", "reviews":
			if *tab != "" {
				body["tab"] = *tab
			}
		default:
			return usageErr("--tab must be overview, files or reviews")
		}
	case "questionnaire":
		if err := one("id", true); err != nil {
			return err
		}
	case "profile":
		if err := one("handle", false); err != nil {
			return err
		}
	case "attempt":
		if len(pos) > 1 {
			return usageErr("open attempt takes at most one attempt")
		}
		if s, err = c.session(true); err != nil {
			return err
		}
		var a attemptItem
		if len(pos) == 1 {
			a, err = c.findAttempt(s, pos[0])
		} else {
			a, _, err = c.attemptHere(s)
		}
		if err != nil {
			return err
		}
		body["id"] = a.ID
	case "workspace":
		if len(pos) > 1 {
			return usageErr("open workspace takes at most one workspace id")
		}
		if len(pos) == 1 {
			body["id"] = pos[0]
		} else {
			var w *workspaceView
			if s, w, _, err = findOwnWorkspace(c); err != nil {
				return err
			}
			body["id"] = w.ID
		}
	default:
		return usageErr("unknown target %q: want dashboard, katas, kata, my-katas, attempts, attempt, workspaces, workspace, questionnaires, questionnaire or profile", target)
	}
	if s == nil {
		if s, err = c.session(true); err != nil {
			return err
		}
	}
	a, raw, err := navigate(c, s, body)
	if err != nil {
		return err
	}
	opened := false
	if !a.Shown && !*printOnly && c.Browser != nil {
		if err := c.Browser(a.URL); err != nil {
			fmt.Fprintf(c.Stderr, "note: could not open the browser (%s); open %s yourself\n", err, a.URL)
		} else {
			opened = true
		}
	}
	if c.json {
		return c.printJSON(raw)
	}
	switch {
	case a.Shown && a.Tabs == 1:
		fmt.Fprintf(c.Stdout, "Shown in your following tab: %s\n", a.Label)
	case a.Shown:
		fmt.Fprintf(c.Stdout, "Shown in your %d following tabs: %s\n", a.Tabs, a.Label)
	case opened:
		fmt.Fprintf(c.Stdout, "Opened %s in your browser:\n%s\n", a.Label, a.URL)
	default:
		fmt.Fprintf(c.Stdout, "%s:\n%s\n", a.Label, a.URL)
	}
	return nil
}
