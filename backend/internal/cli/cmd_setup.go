package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

func init() {
	commands["setup"] = command{run: runSetup, usage: "[<owner>/<workspace> [<dir>]]\tlog in, configure git, set up your workspace and start your coding agent (asks only what it does not know)"}
}

// workspaceItem is the part of an entry of GET /api/v1/workspaces setup and learn read.
type workspaceItem struct {
	ID              string  `json:"id"`
	Owner           string  `json:"owner"`
	Name            string  `json:"name"`
	CloneURL        string  `json:"cloneUrl"`
	GeneratedCommit *string `json:"generatedCommit"`
	Agent           refView `json:"agent"`
	raw             json.RawMessage
}

func (w *workspaceItem) agentRef() string { return w.Agent.Owner + "/" + w.Agent.Name }

// agentTitle is the workspace's agent as shown, never empty.
func (w *workspaceItem) agentTitle() string {
	if w.Agent.Title != "" {
		return w.Agent.Title
	}
	return "your coding agent"
}

// listWorkspaces is the user's workspaces.
func listWorkspaces(s *session) ([]*workspaceItem, error) {
	var list struct{ Workspaces []json.RawMessage }
	if err := s.do(s.c.Ctx, http.MethodGet, "/api/v1/workspaces", nil, nil, &list); err != nil {
		return nil, err
	}
	out := make([]*workspaceItem, 0, len(list.Workspaces))
	for _, raw := range list.Workspaces {
		var w workspaceItem
		if json.Unmarshal(raw, &w) == nil {
			w.raw = raw
			out = append(out, &w)
		}
	}
	return out, nil
}

func findByName(list []*workspaceItem, name string) *workspaceItem {
	for _, w := range list {
		if w.Name == name {
			return w
		}
	}
	return nil
}

// setupOpts are setup's flags.
type setupOpts struct {
	noBrowser, yes, ask, noStart     bool
	dir, base, harness, workspace    string
	create, persona, objective       string
	editor                           string
	grant                            *bool
	personaSet, objectiveSet, dirSet bool
}

// answered says where an answer came from: only answers from a flag, a question or --yes are
// remembered; a default taken without a terminal is not, so a later run on a terminal still asks.
type answered int

const (
	fromRemembered answered = iota
	fromFlag
	fromQuestion
	fromYes
	fromDefault
)

func (a answered) remember() bool { return a == fromFlag || a == fromQuestion || a == fromYes }

// runSetup is katalog setup (guided-setup design.md Decisions 1–3): git preflight, login (device
// flow), owner check, setup-git, then the five answers (base, harness, workspace, editor, grant),
// each from its flag, the remembered value, a question on a terminal or its default; then create,
// clone and link the workspace, write the grants, and start the editor and the harness.
func runSetup(c *ctx, args []string) error {
	fs := newFlags(c, "setup")
	var o setupOpts
	fs.BoolVar(&o.noBrowser, "no-browser", false, "print the login URL instead of opening a browser")
	fs.StringVar(&o.dir, "dir", "", "clone the workspace into this `directory` instead of the base folder's layout")
	fs.StringVar(&o.base, "base-dir", "", "keep workspaces, attempts and katas under this `directory` (remembered per instance)")
	fs.StringVar(&o.harness, "harness", "", "the coding `agent` to start: claude-code, codex, opencode or none (remembered)")
	fs.StringVar(&o.workspace, "workspace", "", "set up your existing workspace `name` (remembered)")
	fs.StringVar(&o.create, "create", "", "create a new workspace `name` for the chosen coding agent")
	fs.StringVar(&o.persona, "persona", "", "the teaching style of a new workspace (`ref`, e.g. katalog/beginner-coach)")
	fs.StringVar(&o.objective, "objective", "", "what you want to achieve with a new workspace, one line of `text` (optional)")
	fs.StringVar(&o.editor, "editor", "", "the editor `command` to open the workspace in, or none (remembered)")
	grant := fs.Bool("grant", false, "let the coding agent run katalog and routine git commands in the workspace without asking")
	noGrant := fs.Bool("no-grant", false, "write no permission entries")
	fs.BoolVar(&o.yes, "yes", false, "take the default for every question not answered otherwise (grant included)")
	fs.BoolVar(&o.ask, "ask", false, "ask every question again, the remembered answers being the defaults")
	fs.BoolVar(&o.noStart, "no-start", false, "stop before opening the editor and starting the coding agent")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	fs.Visit(func(f *flag.Flag) {
		o.personaSet = o.personaSet || f.Name == "persona"
		o.objectiveSet = o.objectiveSet || f.Name == "objective"
	})
	if len(pos) > 2 {
		return usageErr("setup takes at most <owner>/<workspace> and a directory")
	}
	switch {
	case *grant && *noGrant:
		return usageErr("--grant and --no-grant exclude each other")
	case *grant:
		o.grant = boolPtr(true)
	case *noGrant:
		o.grant = boolPtr(false)
	}
	var owner string
	if len(pos) > 0 {
		var name string
		var ok bool
		owner, name, ok = strings.Cut(pos[0], "/")
		if !ok || !isSlug(owner) || !isSlug(name) {
			return usageErr("invalid workspace %q: want <owner>/<name> (lowercase), as shown on the workspace page", pos[0])
		}
		if o.workspace != "" && o.workspace != name {
			return usageErr("give the workspace once: as <owner>/<name> or --workspace")
		}
		o.workspace = name
	}
	switch {
	case o.workspace != "" && !isSlug(o.workspace):
		return usageErr("invalid workspace name %q (lowercase letters, digits and single hyphens)", o.workspace)
	case o.create != "" && !isSlug(o.create):
		return usageErr("invalid workspace name %q for --create (lowercase letters, digits and single hyphens)", o.create)
	case o.create != "" && o.workspace != "":
		return usageErr("--create names a new workspace; leave out --workspace and <owner>/<workspace>")
	case o.harness != "" && o.harness != harnessNone:
		if _, ok := harnessFor(o.harness); !ok {
			return usageErr("unknown --harness %q: want claude-code, codex, opencode or none", o.harness)
		}
	}
	if len(pos) == 2 {
		if o.dir != "" {
			return usageErr("give the directory once: as --dir or after the workspace")
		}
		o.dir = pos[1]
	}
	var target string
	if o.dir != "" {
		if o.workspace == "" && o.create == "" {
			return usageErr("--dir needs <owner>/<workspace>, --workspace or --create")
		}
		if target, err = c.absPath(o.dir); err != nil {
			return err
		}
		o.dirSet = true
	}
	if err := c.gitPreflight(); err != nil {
		return err
	}
	out := c.Stdout // human progress; with --json stdout carries only the result
	if c.json {
		out = c.Stderr
	}
	res := map[string]any{"login": "existing", "git": "unchanged", "workspace": nil, "dir": nil, "cloned": false, "baseDir": nil,
		"created": false, "harness": nil, "editor": nil, "grant": nil}

	// 1. Login.
	s, err := c.session(false)
	if err != nil {
		return err
	}
	res["instance"] = s.instance
	var me struct{ Handle string }
	if s.entry != nil && s.entry.Kind == "bridged" { // bridged: signed in through the browser
		me.Handle, res["login"] = s.entry.Handle, "bridged"
		fmt.Fprintf(out, "Signed in to %s as %s through your browser.\n", s.instance, me.Handle)
		if o.editor == "" {
			o.editor = editorNone
		}
	} else if s.entry != nil {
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
		tok, err := deviceLogin(c, s.instance, md, o.noBrowser)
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
		return failErr("wrong_account", "%s/%s belongs to %s, but the CLI is logged in to %s as %s", owner, o.workspace, owner, s.instance, me.Handle).
			withHint("run katalog logout --instance %s and run the setup again", s.instance)
	}

	// 3. git: bridged clones carry their own configuration; the global one stays untouched.
	origin := originOf(s.instance)
	changed := false
	if !c.isBridged() {
		if changed, err = c.globalHelper(origin); err != nil {
			return err
		}
	}
	if c.isBridged() {
		res["git"] = "bridged"
	} else if changed {
		res["git"] = "configured"
		fmt.Fprintf(out, "Configured git to use katalog for %s (in ~/.gitconfig).\n", origin)
	} else {
		fmt.Fprintf(out, "git already uses katalog for %s.\n", origin)
	}

	// 4. The answers.
	mem, err := instanceSettings(s.dir, s.instance)
	if err != nil {
		return err
	}
	ask := c.interactive() && !o.yes // questions are asked
	base, err := c.setupBase(s, &o, ask)
	if err != nil {
		return err
	}
	res["baseDir"] = base.dir
	fmt.Fprintln(out, base.line)
	l := newLayout(base.dir, s.instance)
	hostFolder := filepath.Join(base.dir, l.host)

	h, hFrom, err := c.setupHarness(&o, mem, ask)
	if err != nil {
		return err
	}
	list, err := listWorkspaces(s)
	if err != nil {
		return err
	}
	pick, err := c.setupWorkspace(s, &o, mem, ask, list, &h, &hFrom)
	if err != nil {
		return err
	}
	editor, eFrom := editorNone, fromDefault
	grantOK, gFrom := false, fromDefault
	if h != nil {
		if editor, eFrom, err = c.setupEditor(&o, mem, ask); err != nil {
			return err
		}
		if grantOK, gFrom, err = c.setupGrant(&o, mem, ask, *h, hostFolder); err != nil {
			return err
		}
	}
	want := mem
	if hFrom.remember() {
		want.Harness = harnessNone
		if h != nil {
			want.Harness = h.ref
		}
	}
	if pick.from.remember() {
		want.Workspace = pick.name()
	}
	if eFrom.remember() {
		want.Editor = editor
	}
	if gFrom.remember() {
		want.Grant = boolPtr(grantOK)
	}
	if want.Harness != mem.Harness || want.Workspace != mem.Workspace || want.Editor != mem.Editor ||
		(want.Grant == nil) != (mem.Grant == nil) || want.Grant != nil && *want.Grant != *mem.Grant {
		err = rememberInstance(s.dir, s.instance, c.Now, func(e *instanceConfig) {
			e.Harness, e.Workspace, e.Editor, e.Grant = want.Harness, want.Workspace, want.Editor, want.Grant
		})
		if err != nil {
			return err
		}
	}

	// 5. Create or regenerate the workspace on the instance.
	ws := pick.ws
	if ws == nil {
		agent := harnesses[0].ref // harness none: a workspace still needs an agent
		if h != nil {
			agent = h.ref
		}
		body := map[string]string{"name": pick.create, "persona": pick.persona, "agent": agent, "objective": pick.objective}
		var raw json.RawMessage
		if err := s.do(c.Ctx, http.MethodPost, "/api/v1/workspaces", nil, body, &raw); err != nil {
			return err
		}
		ws = &workspaceItem{raw: raw}
		if err := json.Unmarshal(raw, ws); err != nil {
			return unreachableErr("unexpected workspace answer: %s", err)
		}
		res["created"] = true
		fmt.Fprintf(out, "Created workspace %s/%s (persona %s, agent %s).\n", ws.Owner, ws.Name, orNone(pick.personaTitle), ws.agentTitle())
	} else if pick.regenerate {
		var raw json.RawMessage
		if err := s.do(c.Ctx, http.MethodPost, "/api/v1/workspaces/"+url.PathEscape(ws.ID)+"/regenerate", nil, map[string]string{"agent": h.ref}, &raw); err != nil {
			return err
		}
		ws = &workspaceItem{raw: raw}
		if err := json.Unmarshal(raw, ws); err != nil {
			return unreachableErr("unexpected workspace answer: %s", err)
		}
		fmt.Fprintf(out, "Regenerated %s/%s for %s.\n", ws.Owner, ws.Name, h.title)
	} else if ws.GeneratedCommit == nil {
		c.warn("the workspace has not been generated yet; regenerate it on its page")
	}
	res["workspace"] = ws.raw

	// 6. Clone and link.
	if target == "" {
		target = filepath.Join(l.workspaces(me.Handle), ws.Name)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return failErr("mkdir", "%s", err)
	}
	cloned, err := c.cloneWorkspace(s, ws, target, out)
	if err != nil {
		return err
	}
	if pick.regenerate && !cloned {
		fmt.Fprintf(out, "Run git pull --ff-only in %s to bring the regenerated files in.\n", target)
	}
	if inLayoutWorkspace(l, me.Handle, target) {
		if linked, err := c.ensureLinks(l, me.Handle, target); err != nil {
			return err
		} else if linked {
			fmt.Fprintln(out, "Linked attempts and katas in the workspace.")
		}
	}
	res["dir"], res["cloned"] = target, cloned

	// 7. Grants, then the final line or the start.
	if h != nil {
		res["harness"], res["editor"] = h.ref, editor
	} else {
		res["harness"] = harnessNone
	}
	res["grant"] = grantOK
	if grantOK && h != nil {
		if err := c.grant(*h, target, hostFolder, out); err != nil {
			return err
		}
	}
	if c.json {
		if err := c.printJSON(res); err != nil {
			return err
		}
	}
	c.setupWarnings(s, out)
	if c.json {
		return nil
	}
	return c.finishWorkspace(s, h, ws, target, hostFolder, editor, res["created"] == true, !o.noStart, out)
}

// grant writes h's entries into ws and marks the folder trusted, reporting what it wrote.
func (c *ctx) grant(h harness, ws, hostFolder string, out io.Writer) error {
	file, err := writeGrants(h, ws, hostFolder)
	if err != nil {
		return err
	}
	trusted, err := c.trustFolder(h, ws)
	if err != nil {
		return err
	}
	switch {
	case file != "" && trusted:
		fmt.Fprintf(out, "Allowed the commands above in %s; trusted the folder for %s.\n", file, h.title)
	case file != "":
		fmt.Fprintf(out, "Allowed the commands above in %s.\n", file)
	case trusted:
		fmt.Fprintf(out, "Trusted the folder for %s.\n", h.title)
	}
	return nil
}

// finishWorkspace ends setup and learn: start the editor and the harness on a terminal, else
// the final line naming the folder, the agent and katalog learn.
func (c *ctx) finishWorkspace(s *session, h *harness, ws *workspaceItem, target, hostFolder, editor string, created, start bool, out io.Writer) error {
	if h == nil {
		if _, known := harnessFor(ws.agentRef()); !known {
			fmt.Fprintf(out, "\nDone. Start your coding agent in %s.\n", target)
			return nil
		}
		fmt.Fprintf(out, "\nDone. %s is ready for %s. Start it there, or run: %s learn\n", target, ws.agentTitle(), progName)
		return nil
	}
	if !start || !c.interactive() {
		fmt.Fprintf(out, "\nDone. %s is ready for %s. To start: %s learn\n", target, h.title, progName)
		if editor != editorNone && editor != "" && !isGUIEditor(editor) {
			fmt.Fprintf(out, "Open it yourself with: %s %s\n", editor, target)
		}
		return nil
	}
	if editor != editorNone && editor != "" && !isGUIEditor(editor) {
		fmt.Fprintf(out, "Open it yourself with: %s %s\n", editor, target)
	} else if isGUIEditor(editor) {
		fmt.Fprintf(out, "Opening %s... ", editorTitle(editor))
	}
	return c.startHarness(*h, target, hostFolder, editor, c.firstMessage(s, created))
}

// setupWarnings: katalog not on PATH, another CLI version served.
func (c *ctx) setupWarnings(s *session, out io.Writer) {
	if c.isBridged() {
		return // git never runs the helper, and the image ships the CLI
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
}

// baseAnswer is the base and setup's line about it.
type baseAnswer struct{ dir, line string }

// setupBase is question 1: --base-dir, KATALOG_BASE_DIR, remembered, else asked with the guess
// first, else the guess. It creates the base with its marker and remembers it.
func (c *ctx) setupBase(s *session, o *setupOpts, ask bool) (baseAnswer, error) {
	base, from, err := c.resolveBase(s.dir, s.instance, o.base, true)
	if err != nil {
		return baseAnswer{}, err
	}
	if ask && from != baseFromFlag && from != baseFromEnv && (from != baseFromConfig || o.ask) {
		guesses, err := baseGuesses(c.Getenv)
		if err != nil {
			return baseAnswer{}, err
		}
		home, _ := homeDir(c.Getenv)
		opts := []string{base}
		for _, g := range guesses {
			if !slices.Contains(opts, g) && (g == guesses[0] || strings.HasSuffix(g, filepath.Join("Documents", "Katalog"))) {
				opts = append(opts, g)
			}
		}
		choices := make([]choice, 0, len(opts)+1)
		for i, p := range opts {
			ch := choice{label: tildePath(p, home)}
			if i == 0 {
				ch.note = "(default)"
			}
			choices = append(choices, ch)
		}
		choices = append(choices, choice{label: "another folder"})
		i, err := c.choose("Where should Katalog keep your work?", choices, 0)
		if err != nil {
			return baseAnswer{}, err
		}
		if i == len(opts) {
			p, err := c.ask("Folder:", "")
			if err != nil {
				return baseAnswer{}, err
			}
			if p == "" {
				p = base
			}
			if opts[0], err = c.absPath(p); err != nil {
				return baseAnswer{}, err
			}
			i = 0
		}
		if opts[i] != base || from != baseFromConfig {
			base, from = opts[i], baseFromQuestion
		}
		if runtime.GOOS == "darwin" && strings.HasPrefix(base, filepath.Join(home, "Documents")+string(filepath.Separator)) {
			fmt.Fprintln(c.Stderr, "If iCloud syncs your Documents folder, it can damage git repositories; ~/Katalog is safer.")
		}
	}
	if err := ensureBase(base); err != nil {
		return baseAnswer{}, err
	}
	if from != baseFromConfig {
		if err := rememberBase(s.dir, s.instance, base, c.Now); err != nil {
			return baseAnswer{}, err
		}
	}
	return baseAnswer{dir: base, line: fmtBase(base, from, s.instance)}, nil
}

// tildePath shows p under home as ~/….
func tildePath(p, home string) string {
	if home != "" {
		if rel, err := filepath.Rel(home, p); err == nil && !strings.HasPrefix(rel, "..") && rel != "." {
			return "~/" + filepath.ToSlash(rel)
		}
	}
	return p
}

// setupHarness is question 2. nil is "none".
func (c *ctx) setupHarness(o *setupOpts, mem instanceConfig, ask bool) (*harness, answered, error) {
	if o.harness != "" {
		if o.harness == harnessNone {
			return nil, fromFlag, nil
		}
		h, _ := harnessFor(o.harness)
		if h.find(c.Getenv) == "" {
			c.warn("%s (%s) is not installed; install it with: %s", h.title, h.command, h.install)
		}
		return &h, fromFlag, nil
	}
	remembered := func() (*harness, bool) {
		if mem.Harness == harnessNone {
			return nil, true
		}
		if h, ok := harnessFor(mem.Harness); ok {
			return &h, true
		}
		return nil, false
	}
	if !o.ask {
		if h, ok := remembered(); ok {
			return h, fromRemembered, nil
		}
	}
	// Found ones first; the default is the remembered one if installed, else the first found.
	type cand struct {
		h     harness
		found bool
	}
	var cands []cand
	for _, h := range harnesses {
		if h.find(c.Getenv) != "" {
			cands = append(cands, cand{h, true})
		}
	}
	for _, h := range harnesses {
		if h.find(c.Getenv) == "" {
			cands = append(cands, cand{h, false})
		}
	}
	def := -1
	if h, ok := remembered(); ok && h != nil {
		for i, cd := range cands {
			if cd.h.id == h.id && cd.found {
				def = i
			}
		}
	}
	if def < 0 && len(cands) > 0 && cands[0].found {
		def = 0
	}
	if !ask {
		from := fromDefault
		if o.yes {
			from = fromYes
		}
		if def < 0 {
			return nil, from, nil
		}
		return &cands[def].h, from, nil
	}
	choices := make([]choice, 0, len(cands)+1)
	for _, cd := range cands {
		if cd.found {
			choices = append(choices, choice{label: cd.h.title, note: cd.h.command + ", found"})
		} else {
			choices = append(choices, choice{label: cd.h.title, note: "not installed: " + cd.h.install, disabled: true})
		}
	}
	choices = append(choices, choice{label: "none", note: "set up the workspace, start nothing"})
	if def < 0 {
		def = len(cands)
	}
	i, err := c.choose("Which coding agent should run your lessons?", choices, def)
	if err != nil || i == len(cands) {
		return nil, fromQuestion, err
	}
	return &cands[i].h, fromQuestion, nil
}

// workspacePick is the answer to question 3: an existing workspace, or one to create.
type workspacePick struct {
	ws                                       *workspaceItem
	create, persona, personaTitle, objective string
	regenerate                               bool
	from                                     answered
}

func (p workspacePick) name() string {
	if p.ws != nil {
		return p.ws.Name
	}
	return p.create
}

// setupWorkspace is question 3; it may change the harness to the chosen workspace's agent.
func (c *ctx) setupWorkspace(s *session, o *setupOpts, mem instanceConfig, ask bool, list []*workspaceItem, h **harness, hFrom *answered) (workspacePick, error) {
	explicit := o.workspace != "" || o.create != ""
	reask := o.ask
	for {
		pick, err := c.pickWorkspace(s, o, mem, ask, reask, list, *h)
		if err != nil {
			return pick, err
		}
		if pick.ws == nil || *h == nil || pick.ws.agentRef() == (*h).ref {
			return pick, nil
		}
		// A workspace generated for another agent (design.md Decision 2).
		other, known := harnessFor(pick.ws.agentRef())
		if known && other.find(c.Getenv) != "" {
			fmt.Fprintf(c.Stderr, "%s is a workspace for %s; using %s.\n", pick.ws.Name, other.title, other.title)
			*h, *hFrom = &other, fromQuestion
			return pick, nil
		}
		if ask {
			ok, err := c.confirm(fmt.Sprintf("Regenerate %s for %s? It changes the workspace on every computer.", pick.ws.Name, (*h).title), false)
			if err != nil {
				return pick, err
			}
			if ok {
				pick.regenerate = true
				return pick, nil
			}
			if !explicit {
				reask = true // pick again, from the question
				continue
			}
		}
		if known {
			c.warn("%s is a workspace for %s, which is not installed (install it with: %s)", pick.ws.Name, other.title, other.install)
			*h = &other
		} else {
			c.warn("%s is a workspace for the agent %s, which katalog cannot start", pick.ws.Name, pick.ws.agentRef())
			*h = nil
		}
		return pick, nil
	}
}

func (c *ctx) pickWorkspace(s *session, o *setupOpts, mem instanceConfig, ask, reask bool, list []*workspaceItem, h *harness) (workspacePick, error) {
	if o.workspace != "" {
		ws := findByName(list, o.workspace)
		if ws == nil {
			return workspacePick{}, failErr("not_found", "You have no workspace %s/%s on %s", s.entryHandle(), o.workspace, s.instance).
				withHint("create it with: %s setup --create %s", progName, o.workspace)
		}
		return workspacePick{ws: ws, from: fromFlag}, nil
	}
	if o.create != "" {
		if ws := findByName(list, o.create); ws != nil { // a re-run of the same command
			return workspacePick{ws: ws, from: fromFlag}, nil
		}
		return c.newWorkspace(s, o, ask, o.create, fromFlag)
	}
	if mem.Workspace != "" && !reask {
		if ws := findByName(list, mem.Workspace); ws != nil {
			return workspacePick{ws: ws, from: fromRemembered}, nil
		}
		c.warn("the remembered workspace %s no longer exists on %s", mem.Workspace, s.instance)
	}
	// Those for the harness's agent first, the remembered one as default.
	sorted := slices.Clone(list)
	if h != nil {
		slices.SortStableFunc(sorted, func(a, b *workspaceItem) int {
			am, bm := a.agentRef() == h.ref, b.agentRef() == h.ref
			switch {
			case am && !bm:
				return -1
			case bm && !am:
				return 1
			}
			return 0
		})
	}
	if !ask {
		switch {
		case o.yes && len(sorted) == 0:
			return c.newWorkspace(s, o, false, freeName(list), fromYes)
		case o.yes:
			if ws := findByName(sorted, mem.Workspace); ws != nil {
				return workspacePick{ws: ws, from: fromYes}, nil
			}
			return workspacePick{ws: sorted[0], from: fromYes}, nil
		case len(sorted) == 1:
			return workspacePick{ws: sorted[0], from: fromDefault}, nil
		}
		have := fmt.Sprintf("You have %d workspaces on %s", len(sorted), s.instance)
		if len(sorted) == 0 {
			have = fmt.Sprintf("You have no workspace on %s yet", s.instance)
		}
		return workspacePick{}, newErr("needs_answer", 2, "which workspace? %s, and without a terminal nothing is asked", have).
			withHint("pass --workspace <name> for an existing one or --create <name> for a new one")
	}
	if len(sorted) == 0 {
		name, err := c.askNewName(fmt.Sprintf("You have no workspace on %s yet. Name for a new one?", s.instance), list)
		if err != nil {
			return workspacePick{}, err
		}
		return c.newWorkspace(s, o, true, name, fromQuestion)
	}
	choices := make([]choice, 0, len(sorted)+1)
	def := 0
	for i, w := range sorted {
		choices = append(choices, choice{label: w.Name, note: w.agentTitle()})
		if w.Name == mem.Workspace {
			def = i
		}
	}
	choices = append(choices, choice{label: "create a new one"})
	i, err := c.choose("Which workspace?", choices, def)
	if err != nil {
		return workspacePick{}, err
	}
	if i < len(sorted) {
		return workspacePick{ws: sorted[i], from: fromQuestion}, nil
	}
	name, err := c.askNewName("Name for the new workspace?", list)
	if err != nil {
		return workspacePick{}, err
	}
	return c.newWorkspace(s, o, true, name, fromQuestion)
}

// freeName is my-workspace, else my-workspace-2, -3 … whichever is not taken.
func freeName(list []*workspaceItem) string {
	name := "my-workspace"
	for n := 2; findByName(list, name) != nil; n++ {
		name = fmt.Sprintf("my-workspace-%d", n)
	}
	return name
}

func (c *ctx) askNewName(question string, list []*workspaceItem) (string, error) {
	for {
		name, err := c.ask(question, freeName(list))
		if err != nil {
			return "", err
		}
		switch {
		case !isSlug(name):
			fmt.Fprintln(c.Stderr, "Use lowercase letters, digits and single hyphens, e.g. go-practice.")
		case findByName(list, name) != nil:
			fmt.Fprintf(c.Stderr, "You already have a workspace %s.\n", name)
		default:
			return name, nil
		}
	}
}

// newWorkspace completes a workspace to create: persona (flag, question, else the first
// platform persona) and objective (flag, question, else none).
func (c *ctx) newWorkspace(s *session, o *setupOpts, ask bool, name string, from answered) (workspacePick, error) {
	p := workspacePick{create: name, persona: o.persona, objective: o.objective, from: from}
	if !o.personaSet {
		var res struct {
			Personas []struct{ Owner, Name, Title string }
		}
		if err := s.do(c.Ctx, http.MethodGet, "/api/v1/personas", nil, nil, &res); err != nil {
			return p, err
		}
		if len(res.Personas) == 0 {
			return p, failErr("no_persona", "%s offers no persona to create a workspace with", s.instance)
		}
		i := 0
		if ask {
			choices := make([]choice, len(res.Personas))
			for j, x := range res.Personas {
				choices[j] = choice{label: x.Title}
			}
			var err error
			if i, err = c.choose("Teaching style?", choices, 0); err != nil {
				return p, err
			}
		}
		p.persona, p.personaTitle = res.Personas[i].Owner+"/"+res.Personas[i].Name, res.Personas[i].Title
	}
	if !o.objectiveSet && ask {
		var err error
		if p.objective, err = c.ask("What do you want to achieve? (optional, Enter to skip)", ""); err != nil {
			return p, err
		}
	}
	if p.personaTitle == "" {
		p.personaTitle = p.persona
	}
	return p, nil
}

// setupEditor is question 4.
func (c *ctx) setupEditor(o *setupOpts, mem instanceConfig, ask bool) (string, answered, error) {
	if o.editor != "" {
		return o.editor, fromFlag, nil
	}
	if mem.Editor != "" && !o.ask {
		return mem.Editor, fromRemembered, nil
	}
	cands := editorCandidates(c.Getenv)
	def := defaultEditor(cands)
	if mem.Editor != "" {
		def = mem.Editor
	}
	if !ask {
		if o.yes {
			return def, fromYes, nil
		}
		return def, fromDefault, nil
	}
	if def != editorNone && !slices.Contains(cands, def) {
		cands = append([]string{def}, cands...)
	}
	opts := append(cands, editorNone)
	choices := make([]choice, len(opts))
	di := len(opts) - 1
	for i, e := range opts {
		choices[i] = choice{label: editorTitle(e)}
		if e != editorNone && !isGUIEditor(e) {
			choices[i].note = "terminal; not opened"
		}
		if e == def {
			di = i
		}
	}
	i, err := c.choose("Which editor should open the workspace?", choices, di)
	if err != nil {
		return "", fromQuestion, err
	}
	return opts[i], fromQuestion, nil
}

// setupGrant is question 5: the full list, one yes.
func (c *ctx) setupGrant(o *setupOpts, mem instanceConfig, ask bool, h harness, hostFolder string) (bool, answered, error) {
	if o.grant != nil {
		return *o.grant, fromFlag, nil
	}
	if mem.Grant != nil && !o.ask {
		return *mem.Grant, fromRemembered, nil
	}
	if !ask {
		if o.yes {
			return true, fromYes, nil
		}
		return false, fromDefault, nil
	}
	home, _ := homeDir(c.Getenv)
	fmt.Fprintln(c.Stderr, grantText(h, tildePath(hostFolder, home)))
	ok, err := c.confirm("", mem.Grant == nil || *mem.Grant)
	return ok, fromQuestion, err
}

func boolPtr(b bool) *bool { return &b }

// entryHandle is the stored login's handle, for messages.
func (s *session) entryHandle() string {
	if s.entry == nil {
		return "you"
	}
	return s.entry.Handle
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
		if c.isBridged() { // a clone made elsewhere gets the bridge rewrite
			if err := c.configureClone(target, originOf(s.instance)); err != nil {
				return false, err
			}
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
