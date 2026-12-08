package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

func init() {
	commands["search"] = command{run: runSearch, usage: "[words...]\tsearch the kata catalogue"}
	commands["attempts"] = command{run: runAttempts, usage: "\tlist your attempts (open ones by default; --abandoned: the abandoned ones)"}
	commands["start"] = command{run: runStart, usage: "<owner>/<kata>[@<version>]\tstart an attempt and clone it"}
	commands["resume"] = command{run: runResume, usage: "<attempt>\tclone or update one of your attempts and show its status"}
	commands["submit"] = command{run: runSubmit, usage: "\tpush the attempt's branch and submit HEAD (run inside the attempt folder)"}
	commands["status"] = command{run: runStatus, usage: "\tshow the attempt's objectives, submissions and local state"}
}

// The L3 attempt fields the CLI reads (backend/internal/attempts/views.go); --json output passes
// the api's object through instead.
type attemptItem struct {
	ID      string `json:"id"`
	Learner string `json:"learner"`
	Kata    struct {
		Owner string `json:"owner"`
		Name  string `json:"name"`
		Title string `json:"title"`
		// Available is false once the kata's author made it private; nil from an api without it.
		Available *bool `json:"available"`
	} `json:"kata"`
	Version  string `json:"version"`
	Name     string `json:"name"`
	Branch   string `json:"branch"`
	CloneURL string `json:"cloneUrl"`
	Status   string `json:"status"`
	Progress struct {
		Met   int `json:"met"`
		Total int `json:"total"`
	} `json:"progress"`
	LastActivityAt  time.Time  `json:"lastActivityAt"`
	PassedTrust     *string    `json:"passedTrust"` // self_reported | trusted | reviewer; null unless passed
	SubmissionCount int        `json:"submissionCount"`
	AbandonedAt     *time.Time `json:"abandonedAt"` // null unless abandoned (hidden from the default listing)
	// Workspace is the workspace the attempt is worked in ("<owner>/<name>"); nil without one, and
	// from an api without workspace links (page-breadcrumbs).
	Workspace *string `json:"workspace"`
}

type attemptDetail struct {
	attemptItem
	Objectives []struct {
		ID    string `json:"id"`
		Title string `json:"title"`
		Met   *bool  `json:"met"` // nil before any review
	} `json:"objectives"`
	Submissions []submissionView `json:"submissions"`
}

type submissionView struct {
	ID          string       `json:"id"`
	Number      int          `json:"number"`
	Tag         string       `json:"tag"`
	Commit      string       `json:"commit"`
	SubmittedAt time.Time    `json:"submittedAt"`
	Reviews     []reviewView `json:"reviews"`
	// AIReview is the submission's most recent platform review job (attempt detail only).
	AIReview *aiReviewSummary `json:"aiReview"`
}

// aiReviewSummary is submissions[].aiReview: {"state","jobId","error"} or null.
type aiReviewSummary struct {
	State string         `json:"state"` // queued | running | done | failed
	JobID string         `json:"jobId"`
	Error *aiReviewError `json:"error"`
}

type reviewView struct {
	ID           string            `json:"id"`
	ReviewerKind string            `json:"reviewerKind"`
	Reviewer     string            `json:"reviewer"`
	Trust        string            `json:"trust"`
	Verdict      string            `json:"verdict"`
	Met          int               `json:"met"`
	Total        int               `json:"total"`
	Objectives   []reviewObjective `json:"objectives"`
	Summary      string            `json:"summary"`
	CreatedAt    time.Time         `json:"createdAt"`
	Deciding     bool              `json:"deciding"`
	Details      *reviewDetails    `json:"details"` // server_ai only

	raw json.RawMessage // the review object exactly as the api sent it (for the .json review file)
}

// UnmarshalJSON keeps the api's object next to the decoded fields.
func (r *reviewView) UnmarshalJSON(b []byte) error {
	type plain reviewView
	if err := json.Unmarshal(b, (*plain)(r)); err != nil {
		return err
	}
	r.raw = append(json.RawMessage(nil), b...)
	return nil
}

func (a attemptItem) kataRef() string { return a.Kata.Owner + "/" + a.Kata.Name }

// withFields adds the CLI's local facts next to the api object's fields (design.md Decision 3).
func withFields(raw json.RawMessage, extra map[string]any) (map[string]any, error) {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, unreachableErr("unexpected answer: %s", err)
	}
	for k, v := range extra {
		m[k] = v
	}
	return m, nil
}

// ---- search ----

func runSearch(c *ctx, args []string) error {
	fs := newFlags(c, "search")
	params := map[string]*string{}
	for _, f := range []struct{ flag, param, help string }{
		{"language", "language", "only katas in this programming `language`"},
		{"tool", "tool", "only katas for this `tool`"},
		{"topic", "topic", "only katas on this `topic`"},
		{"difficulty", "difficulty", "beginner, intermediate or advanced"},
		{"max-minutes", "maxMinutes", "only katas estimated at most this many `minutes`"},
		{"owner", "owner", "only katas of this `owner`"},
		{"limit", "limit", "at most this many `results` (default 20)"},
		{"offset", "offset", "skip this many `results` (0–500)"},
		{"sort", "sort", "without search words: newest (default), title or popular"},
	} {
		params[f.param] = fs.String(f.flag, "", f.help)
	}
	forMe := fs.Bool("for-me", false, "leave out katas you already passed (needs login)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	s, err := c.session(*forMe)
	if err != nil {
		return err
	}
	q := url.Values{}
	if len(pos) > 0 {
		q.Set("q", strings.Join(pos, " "))
	}
	for k, v := range params { // the api validates the values
		if *v != "" {
			q.Set(k, *v)
		}
	}
	if *forMe {
		q.Set("forMe", "true")
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/search/katas", q, nil, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var res struct {
		Results []struct {
			Kata struct {
				Owner, Name, Title, Difficulty string
				EstimatedMinutes               int
				LatestVersion                  *struct{ Version string }
			}
		}
		Semantic   string
		Total      int
		NextOffset *int
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return unreachableErr("unexpected search answer: %s", err)
	}
	offset, _ := strconv.Atoi(q.Get("offset")) // the api validated it
	if len(res.Results) == 0 {
		fmt.Fprintln(c.Stdout, "no katas found")
		if res.Total > 0 {
			fmt.Fprintf(c.Stdout, "0 of %d katas at offset %d\n", res.Total, offset)
		}
		return nil
	}
	rows := make([][]string, 0, len(res.Results))
	for _, r := range res.Results {
		k := r.Kata
		version, minutes := "-", "-"
		if k.LatestVersion != nil {
			version = k.LatestVersion.Version
		}
		if k.EstimatedMinutes > 0 {
			minutes = fmt.Sprintf("%d min", k.EstimatedMinutes)
		}
		rows = append(rows, []string{k.Owner + "/" + k.Name, version, orDash(k.Difficulty), minutes, k.Title})
	}
	c.table([]string{"KATA", "VERSION", "DIFFICULTY", "TIME", "TITLE"}, rows)
	fmt.Fprintf(c.Stdout, "katas %d–%d of %d (semantic search: %s)\n", offset+1, offset+len(rows), res.Total, res.Semantic)
	switch {
	case res.NextOffset != nil:
		fmt.Fprintf(c.Stdout, "more results: --offset %d\n", *res.NextOffset)
	case offset+len(rows) < res.Total:
		fmt.Fprintln(c.Stdout, "no further pages; narrow the search to see the rest")
	}
	return nil
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}
	return fmt.Sprintf("%d %ss", n, word)
}

// ---- attempts ----

func runAttempts(c *ctx, args []string) error {
	fs := newFlags(c, "attempts")
	all := fs.Bool("all", false, "list open and completed attempts")
	completed := fs.Bool("completed", false, "list passed attempts only")
	abandoned := fs.Bool("abandoned", false, "list abandoned attempts only (restore one with katalog attempt restore <name>)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("attempts takes no arguments")
	}
	if *all && *completed {
		return usageErr("--all and --completed exclude each other")
	}
	state, empty, which := "open", "no open attempts", ""
	switch {
	case *abandoned && (*all || *completed):
		return usageErr("--abandoned lists every abandoned attempt; leave out --all and --completed")
	case *abandoned:
		state, empty, which = "", "no abandoned attempts", "only"
	case *all:
		state, empty = "", "no attempts"
	case *completed:
		state, empty = "completed", "no completed attempts"
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	raw, items, err := listAttempts(s, state, which)
	if err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	if len(items) == 0 {
		fmt.Fprintln(c.Stdout, empty)
		return nil
	}
	root, ws, err := findWorkspace(c.Dir)
	if err != nil {
		return err
	}
	marked := false
	rows := make([][]string, 0, len(items))
	for _, a := range items {
		row := []string{a.Name, a.kataRef(), a.Version, a.Status,
			fmt.Sprintf("%d/%d", a.Progress.Met, a.Progress.Total), fmtTime(a.LastActivityAt)}
		if ws != nil {
			if fi, err := os.Stat(filepath.Join(root, "attempts", a.Name)); err == nil && fi.IsDir() {
				row, marked = append(row, "*"), true
			}
		}
		rows = append(rows, row)
	}
	c.table([]string{"NAME", "KATA", "VERSION", "STATUS", "PROGRESS", "LAST ACTIVITY"}, rows)
	if marked {
		fmt.Fprintln(c.Stdout, "* cloned in this workspace (attempts/<name>/)")
	}
	return nil
}

// listAttempts is GET /api/v1/attempts; state "" lists all; abandoned is the api's parameter ("":
// abandoned attempts left out, "include", "only").
func listAttempts(s *session, state, abandoned string) (json.RawMessage, []attemptItem, error) {
	q := url.Values{}
	if state != "" {
		q.Set("state", state)
	}
	if abandoned != "" {
		q.Set("abandoned", abandoned)
	}
	var raw json.RawMessage
	if err := s.do(s.c.Ctx, http.MethodGet, "/api/v1/attempts", q, nil, &raw); err != nil {
		return nil, nil, err
	}
	var res struct {
		Attempts []attemptItem `json:"attempts"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return nil, nil, unreachableErr("unexpected attempts answer: %s", err)
	}
	return raw, res.Attempts, nil
}

// findAttempt is the caller's attempt by repository name or id, abandoned ones included.
func (c *ctx) findAttempt(s *session, ref string) (attemptItem, error) {
	_, items, err := listAttempts(s, "", "include")
	if err != nil {
		return attemptItem{}, err
	}
	for _, a := range items {
		if a.Name == ref || strings.EqualFold(a.ID, ref) {
			return a, nil
		}
	}
	return attemptItem{}, failErr("not_found", "you have no attempt %q", ref).withHint("katalog attempts --all lists them")
}

func errNotInAttempt() *Error {
	return failErr("not_in_attempt", "run this inside an attempt folder (attempts/<name>/) or pass --attempt <name>")
}

// quietGit is c.git with git's stderr discarded, for probes whose failure is an answer.
func (c *ctx) quietGit(dir string, args ...string) (string, error) {
	q := *c
	q.Stderr = io.Discard
	return q.git(dir, args...)
}

func isGitMissing(err error) bool {
	var e *Error
	return errors.As(err, &e) && e.Code == "git_missing"
}

// originRepo reads the repository containing dir: its top level and the <owner>/<name> its origin
// names on instance (empty when dir is not in a repository or origin is elsewhere).
func (c *ctx) originRepo(instance, dir string) (top, owner, name string, err error) {
	out, err := c.quietGit(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		if isGitMissing(err) {
			return "", "", "", err
		}
		return "", "", "", nil
	}
	top = strings.TrimSpace(out)
	// The configured URL, not get-url's: a bridged clone's insteadOf would rewrite it to the bridge.
	if out, err = c.quietGit(top, "config", "--get", "remote.origin.url"); err != nil {
		return top, "", "", nil
	}
	owner, name, _ = parseOrigin(instance, strings.TrimSpace(out))
	return top, owner, name, nil
}

// attemptHere recognises the attempt whose clone contains the working directory (design.md
// Decision 12) and returns it with the clone's top level.
func (c *ctx) attemptHere(s *session) (attemptItem, string, error) {
	top, owner, name, err := c.originRepo(s.instance, c.Dir)
	if err != nil {
		return attemptItem{}, "", err
	}
	if owner == "" {
		return attemptItem{}, "", errNotInAttempt()
	}
	if owner != s.entry.Handle {
		return attemptItem{}, "", failErr("not_in_attempt", "this is %s's attempt; only the learner can submit", owner)
	}
	_, items, err := listAttempts(s, "", "include")
	if err != nil {
		return attemptItem{}, "", err
	}
	for _, a := range items {
		if a.Learner == owner && a.Name == name {
			return a, top, nil
		}
	}
	return attemptItem{}, "", errNotInAttempt()
}

// attemptArg is the attempt named by --attempt (with its local clone, "" if none) or the one
// the working directory is in.
func (c *ctx) attemptArg(s *session, ref string) (attemptItem, string, error) {
	if ref == "" {
		return c.attemptHere(s)
	}
	a, err := c.findAttempt(s, ref)
	if err != nil {
		return a, "", err
	}
	target, err := c.cloneTarget(s, a)
	if err != nil {
		return a, "", err
	}
	for _, dir := range []string{c.Dir, target} {
		if top, owner, name, err := c.originRepo(s.instance, dir); err == nil && owner == a.Learner && name == a.Name {
			return a, top, nil
		}
	}
	return a, "", nil
}

// cloneTarget is where start and resume clone a: the learner's attempts folder of the local
// layout when a base is known, else <workspace>/attempts/<name>, else ./<name>.
func (c *ctx) cloneTarget(s *session, a attemptItem) (string, error) {
	l, ok, err := c.knownLayout(s)
	if err != nil {
		return "", err
	}
	if ok {
		return filepath.Join(l.attempts(a.Learner), a.Name), nil
	}
	if root, ws, err := findWorkspace(c.Dir); err == nil && ws != nil {
		return filepath.Join(root, "attempts", a.Name), nil
	}
	return filepath.Join(c.Dir, a.Name), nil
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// relPath is p relative to the working directory when that is shorter to read.
func (c *ctx) relPath(p string) string {
	if r, err := filepath.Rel(c.Dir, p); err == nil && !strings.HasPrefix(r, "..") {
		return r
	}
	return p
}

// ---- start ----

func runStart(c *ctx, args []string) error {
	fs := newFlags(c, "start")
	noClone := fs.Bool("no-clone", false, "start the attempt without cloning it (katalog resume clones it later)")
	noEditor := fs.Bool("no-editor", false, "do not open the remembered editor on the clone")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("start takes one kata reference: <owner>/<kata>[@<version>]")
	}
	owner, name, version, err := parseKataRef(pos[0])
	if err != nil {
		return err
	}
	if err := c.gitPreflight(); err != nil {
		return err
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	body := map[string]string{"kata": owner + "/" + name}
	if version != "" {
		body["version"] = version
	}
	// page-breadcrumbs design.md Decision 11: link the attempt to the workspace it is started in; a
	// workspace the api does not know (deleted, another account's) must not stop the start.
	if ws := c.workspaceHere(s); ws != "" {
		body["workspace"] = ws
	}
	var raw json.RawMessage
	err = s.do(c.Ctx, http.MethodPost, "/api/v1/attempts", nil, body, &raw)
	if e := (*Error)(nil); body["workspace"] != "" && errors.As(err, &e) && e.Code == "unknown_workspace" {
		c.warn("the attempt is not linked to the workspace %s: the instance does not know it as yours", body["workspace"])
		delete(body, "workspace")
		err = s.do(c.Ctx, http.MethodPost, "/api/v1/attempts", nil, body, &raw)
	}
	if err != nil {
		return err
	}
	var a attemptDetail
	if err := json.Unmarshal(raw, &a); err != nil {
		return unreachableErr("unexpected attempt answer: %s", err)
	}
	if !c.json {
		fmt.Fprintf(c.Stdout, "Started attempt %s at %s %s.\n", a.Name, a.kataRef(), a.Version)
	}
	var path any // null with --no-clone
	target := ""
	if !*noClone {
		if target, err = c.cloneTarget(s, a.attemptItem); err != nil {
			return err
		}
		if exists(target) {
			return failErr("exists", "%s already exists, so the attempt was started but not cloned", target).
				withHint("move it away, then run: katalog resume %s", a.Name)
		}
		if err := c.cloneAttempt(s, a.attemptItem, target); err != nil {
			var e *Error
			if errors.As(err, &e) && e.Hint == "" {
				e.withHint("the attempt exists; katalog resume %s clones it again", a.Name)
			}
			return err
		}
		path = target
	}
	var kataLine string
	var kataPath any // null without a reference
	var quizzes []manifest.Quiz
	if target != "" {
		quizzes = c.writeAnswerFiles(s, a.attemptItem, target)
		if kataLine, err = c.afterAttemptClone(s, a.attemptItem); err != nil {
			return err
		}
		if d := c.kataRefHere(s, a.attemptItem); d != "" {
			kataPath = d
		}
	}
	if c.json {
		opened := target != "" && c.openWork(s, target, *noEditor)
		out, err := withFields(raw, map[string]any{"path": path, "kataDir": kataPath, "editorOpened": opened})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	fmt.Fprintf(c.Stdout, "\n%s: %s\n", a.Kata.Title, plural(len(a.Objectives), "objective"))
	w := 0
	for _, o := range a.Objectives {
		w = max(w, len(o.ID))
	}
	for _, o := range a.Objectives {
		fmt.Fprintf(c.Stdout, "  %-*s  %s\n", w, o.ID, o.Title)
	}
	if target == "" {
		fmt.Fprintf(c.Stdout, "\nNext: katalog resume %s clones it.\n", a.Name)
		return nil
	}
	rel := c.relPath(target)
	if kataLine != "" {
		fmt.Fprintln(c.Stdout, kataLine)
	}
	if m, err := manifest.Load(os.DirFS(target)); err == nil {
		if f := m.Instructions.Learner.File; f != "" {
			fmt.Fprintf(c.Stdout, "Learner instructions: %s\n", filepath.Join(rel, f))
		} else {
			fmt.Fprintf(c.Stdout, "Learner instructions: inline in %s\n", m.File)
		}
	}
	if due := dueQuizLines(quizzes, a.attemptItem, target); len(due) > 0 {
		fmt.Fprintln(c.Stdout)
		for _, l := range due {
			fmt.Fprintln(c.Stdout, l)
		}
		fmt.Fprintf(c.Stdout, "(run it in %s)\n", rel)
	}
	c.openWork(s, target, *noEditor)
	fmt.Fprintf(c.Stdout, "\nNext: cd %s\n", rel)
	return nil
}

// cloneAttempt clones a into target (parents created) with a fresh token for git's helper child.
func (c *ctx) cloneAttempt(s *session, a attemptItem, target string) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return failErr("mkdir", "%s", err)
	}
	if _, err := s.fresh(c.Ctx, false); err != nil {
		return err
	}
	if err := c.cloneRepo(originOf(s.instance), a.CloneURL, target); err != nil {
		return err
	}
	if err := c.ensureExclude(target); err != nil { // review files never show in git status
		c.warn("could not add /.katalog/ to the clone's git exclude file: %s", err)
	}
	return nil
}

// ---- resume ----

func runResume(c *ctx, args []string) error {
	fs := newFlags(c, "resume")
	noEditor := fs.Bool("no-editor", false, "do not open the remembered editor on the clone")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("resume takes one attempt: its name or id (see katalog attempts)")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, err := c.findAttempt(s, pos[0])
	if err != nil {
		return err
	}
	c.linkWorkspace(s, a)
	target, err := c.cloneTarget(s, a)
	if err != nil {
		return err
	}
	if top, owner, name, err := c.originRepo(s.instance, c.Dir); err != nil {
		return err
	} else if owner == a.Learner && name == a.Name && !exists(target) {
		target = top // the working directory is a clone of the attempt
	}
	if exists(target) {
		top, owner, name, err := c.originRepo(s.instance, target)
		if err != nil {
			return err
		}
		if owner != a.Learner || name != a.Name || !sameDir(top, target) {
			return failErr("exists", "%s exists and is not a clone of %s", target, a.Name).withHint("move it away and run katalog resume %s again", a.Name)
		}
		if _, err := s.fresh(c.Ctx, false); err != nil {
			return err
		}
		if err := c.configureClone(target, originOf(s.instance)); err != nil {
			return err
		}
		if err := c.ensureExclude(target); err != nil {
			c.warn("could not add /.katalog/ to the clone's git exclude file: %s", err)
		}
		if err := c.gitStream(target, "pull", "--ff-only"); err != nil {
			return err
		}
	} else if err := c.cloneAttempt(s, a, target); err != nil {
		return err
	}
	c.writeAnswerFiles(s, a, target)
	if _, err := c.afterAttemptClone(s, a); err != nil {
		return err
	}
	opened := c.openWork(s, target, *noEditor)
	return c.showStatus(s, a, target, map[string]any{"editorOpened": opened})
}

// workspaceHere is the "<owner>/<name>" of the workspace clone the command runs in when that clone
// belongs to s's instance, else "".
func (c *ctx) workspaceHere(s *session) string {
	_, wf, err := findWorkspace(c.Dir)
	if err != nil || wf == nil {
		return ""
	}
	if inst, err := normalizeInstance(wf.InstanceURL); err != nil || inst != s.instance {
		return ""
	}
	owner, name, ok := strings.Cut(wf.Workspace, "/")
	if !ok || !isSlug(owner) || !isSlug(name) {
		return ""
	}
	return wf.Workspace
}

// linkWorkspace links a, when it has no workspace, to the workspace clone the command runs in
// (page-breadcrumbs design.md Decision 11); a failure only warns.
func (c *ctx) linkWorkspace(s *session, a attemptItem) {
	if a.Workspace != nil {
		return
	}
	ws := c.workspaceHere(s)
	if ws == "" {
		return
	}
	if err := s.do(c.Ctx, http.MethodPut, "/api/v1/attempts/"+a.ID+"/workspace", nil, map[string]string{"workspace": ws}, nil); err != nil {
		c.warn("could not link %s to the workspace %s: %s", a.Name, ws, err)
	}
}

// afterAttemptClone links the workspace the command runs in and keeps the kata reference, when a
// base is known; it returns the reference's line for start ("" without one).
func (c *ctx) afterAttemptClone(s *session, a attemptItem) (string, error) {
	l, ok, err := c.knownLayout(s)
	if err != nil || !ok {
		return "", err
	}
	c.linkWorkspaceHere(l, a.Learner)
	return c.ensureKataRef(s, l, a), nil
}

func sameDir(a, b string) bool {
	ra, err1 := filepath.EvalSymlinks(a)
	rb, err2 := filepath.EvalSymlinks(b)
	return err1 == nil && err2 == nil && ra == rb
}

// ---- submit ----

func runSubmit(c *ctx, args []string) error {
	fs := newFlags(c, "submit")
	commit := fs.String("commit", "HEAD", "the `rev` to submit; it must be on the attempt's branch")
	noWait := fs.Bool("no-wait", false, "do not wait for a platform review queued on submit")
	timeout := fs.Duration("timeout", reviewWaitTimeout, "stop waiting for the platform review after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(pos) > 0:
		return usageErr("submit takes no arguments (use --commit <rev>)")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, dir, err := c.attemptHere(s)
	if err != nil {
		return err
	}
	out, err := c.quietGit(dir, "symbolic-ref", "--short", "-q", "HEAD")
	if isGitMissing(err) {
		return err
	}
	if branch := strings.TrimSpace(out); branch != a.Branch {
		where := "on " + branch
		if branch == "" {
			where = "on a detached HEAD"
		}
		return failErr("wrong_branch", "submissions must be on the attempt's branch %s; you are %s (git switch %s)", a.Branch, where, a.Branch)
	}
	if out, err := c.git(dir, "status", "--porcelain"); err != nil {
		return err
	} else if strings.TrimSpace(out) != "" {
		c.warn("uncommitted changes are not part of this submission")
	}
	// Quiz answer files are checked, never a gate (questionnaires-in-git Decision 10).
	quizChecks := c.checkQuizzes(s, a, dir)
	for _, l := range quizLines(quizChecks) {
		c.warn("%s", l)
	}
	if _, err := s.fresh(c.Ctx, false); err != nil {
		return err
	}
	fmt.Fprintf(c.Stderr, "Pushing %s to origin...\n", a.Branch)
	if err := c.gitStream(dir, "push", "origin", a.Branch); err != nil {
		var e *Error
		if errors.As(err, &e) {
			e.withHint("if the remote has commits you do not have: git pull --rebase, then katalog submit again")
		}
		return err
	}
	out, err = c.git(dir, "rev-parse", "--verify", *commit+"^{commit}")
	if err != nil {
		return err
	}
	full := strings.TrimSpace(out)
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/attempts/"+url.PathEscape(a.ID)+"/submissions", nil, map[string]string{"commit": full}, &raw); err != nil {
		var e *Error
		if errors.As(err, &e) {
			switch e.Code {
			case "already_submitted":
				e.withHint("this commit is already a submission; commit your corrections first")
			case "unknown_commit":
				e.withHint("the commit is not on the server; is it on %s and pushed?", a.Branch)
			case "commit_not_on_branch":
				e.withHint("the commit is not on %s", a.Branch)
			}
		}
		return err
	}
	var sub submissionView
	if err := json.Unmarshal(raw, &sub); err != nil {
		return unreachableErr("unexpected submission answer: %s", err)
	}
	// One look at the new submission's platform review state (review-delivery Decision 5).
	var stRaw json.RawMessage
	var st *aiReviewState
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/submissions/"+url.PathEscape(sub.ID)+"/ai-review", url.Values{"wait": {"0"}}, nil, &stRaw); err != nil {
		c.warn("could not read the platform review state: %s", err)
	} else if err := json.Unmarshal(stRaw, &st); err != nil {
		c.warn("could not read the platform review state: %s", err)
		st = nil
	}
	// A platform review queued on submit is waited for (review-on-submit Decision 4).
	wait := st != nil && st.pending() && !*noWait
	if !c.json {
		fmt.Fprintf(c.Stdout, "Submitted %s as %s of %s (%s %s).\n", short(full), sub.Tag, a.Name, a.kataRef(), a.Version)
		if wait && st.Disclosure != nil && *st.Disclosure != "" {
			fmt.Fprintln(c.Stdout, *st.Disclosure)
		}
	}
	var reviewFiles []string
	if wait {
		if !c.json {
			fmt.Fprintf(c.Stdout, "A platform review of %s is %s. Waiting for it (%s; --no-wait skips this)...\n", sub.Tag, st.State, waitLimit(*timeout))
		}
		d := attemptDetail{attemptItem: a}
		fRaw, fSt, err := c.pollAIReview(s, sub, st.State, *timeout)
		if err != nil {
			// The submission stands; only the wait failed.
			c.warn("could not wait for the platform review: %s (katalog review wait waits again)", err)
		} else {
			stRaw, st = fRaw, &fSt
			if fSt.State == "done" {
				if !c.json {
					return c.showDoneAIReview(s, d, sub, dir, fRaw, fSt)
				}
				_, _, _, reviewFiles = c.doneAIReview(s, d, sub, dir, fSt)
			}
		}
	}
	if c.json {
		var aiReview any // null when the state could not be read
		if st != nil {
			aiReview = stRaw
		}
		var quizzes any // null when the quizzes could not be read
		if quizChecks != nil {
			quizzes = quizChecks
		}
		extra := map[string]any{"attempt": map[string]string{"id": a.ID, "name": a.Name}, "pushed": true, "aiReview": aiReview, "quizzes": quizzes}
		if reviewFiles != nil {
			extra["reviewFiles"] = reviewFiles
		}
		out, err := withFields(raw, extra)
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	for _, line := range submitNext(st, sub.Number, wait) {
		fmt.Fprintln(c.Stdout, line)
	}
	return nil
}

// waitLimit is "up to 1m40s", or "until it ends" for 0.
func waitLimit(d time.Duration) string {
	if d == 0 {
		return "until it ends"
	}
	return "up to " + d.String()
}

// submitNext is what submit prints after "Submitted …" when no review was shown, by the platform
// review state of the new submission (review-on-submit Decision 4); st nil when it could not be
// read, number the new submission's number, waited whether submit waited for a queued review.
func submitNext(st *aiReviewState, number int, waited bool) []string {
	const ownReview = "Next: review it against the kata's checks (katalog review post), or wait for a review."
	if st == nil {
		return []string{ownReview}
	}
	switch st.State {
	case "queued", "running":
		if waited {
			return []string{fmt.Sprintf("The platform review is not ready yet (%s). Wait for it: katalog review wait", st.State)}
		}
		var lines []string
		if st.Disclosure != nil && *st.Disclosure != "" {
			lines = append(lines, *st.Disclosure)
		}
		return append(lines, "A platform review was queued. Wait for it: katalog review wait")
	case "failed":
		// The submission stands: say so first, then the reason and how to get a review (exit 0).
		return []string{fmt.Sprintf("Submission %d pushed. %s", number, st.failedText("The platform review")), st.failedNext()}
	case "done":
		return []string{"The platform review is stored: katalog review show"}
	}
	// none: say why no review is coming.
	why := st.noReviewText()
	if why == "" {
		why = "No platform review is coming for this submission."
	}
	switch {
	case st.CanRequest:
		return []string{why, "Next: request a platform review (katalog review request --ai --wait), or review it yourself (katalog review post)."}
	case st.Reason != nil:
		return []string{"No platform review is coming: " + why, "Next: review it yourself (katalog review post)."}
	}
	return []string{ownReview}
}

func short(commit string) string {
	if len(commit) > 7 {
		return commit[:7]
	}
	return commit
}

// ---- status ----

func runStatus(c *ctx, args []string) error {
	fs := newFlags(c, "status")
	ref := fs.String("attempt", "", "the attempt's `name or id` (default: the attempt folder you are in)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("status takes no arguments (use --attempt <name>)")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, dir, err := c.attemptArg(s, *ref)
	if err != nil {
		return err
	}
	return c.showStatus(s, a, dir, nil)
}

// showStatus prints the attempt's detail and the clone at dir ("" = not cloned here). For resume
// (resume: its extra fields, non-nil) the JSON is the attempt plus "path" and resume; for status
// {"attempt","local"}.
func (c *ctx) showStatus(s *session, a attemptItem, dir string, resume map[string]any) error {
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/attempts/"+url.PathEscape(a.ID), nil, nil, &raw); err != nil {
		return err
	}
	var d attemptDetail
	if err := json.Unmarshal(raw, &d); err != nil {
		return unreachableErr("unexpected attempt answer: %s", err)
	}
	// Review files of every submission's newest platform review, when cloned here (Decision 5).
	reviewFiles := []string{}
	newestMD, newestRecs := "", 0
	if dir != "" {
		for _, sub := range d.Submissions {
			r := newestPlatformReview(sub)
			if r == nil {
				continue
			}
			for _, p := range c.writeReviewFiles(dir, d, sub, r.raw, *r) {
				reviewFiles = append(reviewFiles, c.relPath(p))
				if strings.HasSuffix(p, ".md") {
					newestMD, newestRecs = c.relPath(p), 0
					if r.Details != nil {
						newestRecs = len(r.Details.Recommendations)
					}
				}
			}
		}
	}
	var ls *localState
	if dir != "" {
		l, err := c.localState(dir)
		if err != nil {
			return err
		}
		ls = &l
	}
	var kataPath any // null without a kata reference
	if k := c.kataRefHere(s, a); k != "" {
		kataPath = k
	}
	// The answer files of the clone, checked against the version's quizzes (Decision 10); the
	// attempt's own status decides which quizzes are due.
	var quizChecks []quizCheck
	if dir != "" {
		cur := d.attemptItem
		quizChecks = c.checkQuizzes(s, cur, dir)
	}
	if c.json {
		if resume != nil {
			fields := map[string]any{"path": dir, "reviewFiles": reviewFiles, "kataDir": kataPath}
			for k, v := range resume {
				fields[k] = v
			}
			out, err := withFields(raw, fields)
			if err != nil {
				return err
			}
			return c.printJSON(out)
		}
		var local any // null when not cloned here
		if ls != nil {
			local = map[string]any{"path": dir, "branch": ls.branch, "ahead": ls.ahead, "behind": ls.behind, "dirty": ls.dirty}
		}
		var quizzes any // null when not cloned here or unreadable
		if quizChecks != nil {
			quizzes = quizChecks
		}
		return c.printJSON(map[string]any{"attempt": raw, "local": local, "reviewFiles": reviewFiles, "kataDir": kataPath, "quizzes": quizzes})
	}

	w := c.Stdout
	status := d.Status
	if d.Status == "passed" && d.PassedTrust != nil && *d.PassedTrust != "" {
		status += " (" + trustLabel(*d.PassedTrust) + ")"
	}
	fmt.Fprintf(w, "%s: %s %s, %s, %d of %d objectives\n", d.Name, d.kataRef(), d.Version, status, d.Progress.Met, d.Progress.Total)
	// Comments come from the review that decides the objectives: the deciding review of the
	// highest-numbered submission that has one (as the api derives "met").
	comments := map[string]string{}
	for _, sub := range d.Submissions {
		if r := decidingReview(sub); r != nil {
			clear(comments)
			for _, o := range r.Objectives {
				comments[o.ID] = o.Comment
			}
		}
	}
	idw := 0
	for _, o := range d.Objectives {
		idw = max(idw, len(o.ID))
	}
	for _, o := range d.Objectives {
		mark := "[-]"
		if o.Met != nil {
			mark = map[bool]string{true: "[x]", false: "[ ]"}[*o.Met]
		}
		fmt.Fprintf(w, "  %s %-*s  %s\n", mark, idw, o.ID, o.Title)
		if o.Met != nil && !*o.Met && comments[o.ID] != "" {
			fmt.Fprintf(w, "      %s\n", comments[o.ID])
		}
	}
	rows := make([][]string, 0, len(d.Submissions))
	for _, sub := range d.Submissions {
		review := "not reviewed yet"
		if r := decidingReview(sub); r != nil {
			review = r.ReviewerKind + " " + r.Verdict + " (deciding)"
		}
		if ar := sub.AIReview; ar != nil {
			switch {
			case ar.State == "queued" || ar.State == "running":
				review += ", platform review " + ar.State
			case ar.State == "failed":
				code := "internal"
				if ar.Error != nil && ar.Error.Code != "" {
					code = ar.Error.Code
				}
				review += ", platform review failed: " + code
			}
		}
		rows = append(rows, []string{sub.Tag, short(sub.Commit), fmtTime(sub.SubmittedAt), review})
	}
	if len(rows) > 0 {
		tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
		for _, r := range rows {
			fmt.Fprintln(tw, strings.Join(r, "\t"))
		}
		tw.Flush()
	}
	if newestMD != "" {
		fmt.Fprintf(w, "platform review: %s (%s)\n", newestMD, plural(newestRecs, "recommendation"))
	}
	fmt.Fprintf(w, "local: %s\n", localText(ls))
	if kataPath != nil {
		fmt.Fprintf(w, "Kata reference: %s\n", kataPath)
	}
	if lines := quizLines(quizChecks); len(lines) > 0 {
		fmt.Fprintln(w, "quizzes:")
		for _, l := range lines {
			fmt.Fprintf(w, "  %s\n", l)
		}
	}
	return nil
}

func decidingReview(s submissionView) *reviewView {
	for i := range s.Reviews {
		if s.Reviews[i].Deciding {
			return &s.Reviews[i]
		}
	}
	return nil
}

func localText(ls *localState) string {
	if ls == nil {
		return "not cloned here"
	}
	var dist string
	switch {
	case ls.ahead == 0 && ls.behind == 0:
		dist = "up to date with origin"
	case ls.behind == 0:
		dist = fmt.Sprintf("%d ahead of origin", ls.ahead)
	case ls.ahead == 0:
		dist = fmt.Sprintf("%d behind origin", ls.behind)
	default:
		dist = fmt.Sprintf("%d ahead, %d behind origin", ls.ahead, ls.behind)
	}
	tree := "clean"
	if ls.dirty > 0 {
		tree = plural(ls.dirty, "file") + " changed"
	}
	return fmt.Sprintf("branch %s, %s, %s", ls.branch, dist, tree)
}
