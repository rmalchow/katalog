package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"
	"unicode"
)

func init() {
	commands["kata check"] = command{run: runKataCheck, usage: "[<owner>/<name>]\tcheck the kata's pushed main with the instance's AI kata check before publishing (default: the kata of this folder; --no-wait, --timeout, default 100s; 0 waits until it ends)"}
	commands["kata checks"] = command{run: runKataChecks, usage: "[<owner>/<name>]\tlist the kata's versions waiting for or held by their check, its checks, and the findings with recommendations of the newest (--version <tag|main>; --wait with a tag waits until it is published or held, --timeout; --limit; --json: {versions, checks})"}
}

// kataCheckFinding is one finding of a kata check (kata-checks design.md Decision 7).
type kataCheckFinding struct {
	Source   string  `json:"source"` // precheck | model
	Rule     string  `json:"rule"`
	Category string  `json:"category"`
	Severity string  `json:"severity"` // flag | advice | info
	Path     *string `json:"path"`
	Line     *int    `json:"line"`
	Ref      *string `json:"ref"`
	Message  string  `json:"message"`
	// Recommendation is one concrete change for the author (a string for advice and flag).
	Recommendation *string `json:"recommendation"`
}

// kataVersionState is a CheckView's versionState (null for main).
type kataVersionState struct {
	State      string  `json:"state"` // pending_check | published | held
	WaitReason *string `json:"waitReason"`
	Unchecked  bool    `json:"unchecked"`
}

// kataCheckView is the CheckView as far as the CLI prints it.
type kataCheckView struct {
	ID     string `json:"id"`
	Kata   struct{ Owner, Name string }
	Target struct {
		Type    string  `json:"type"` // version | main
		Version *string `json:"version"`
		Commit  string  `json:"commit"`
	} `json:"target"`
	Trigger      string             `json:"trigger"` // publish | dry_run | recheck
	State        string             `json:"state"`   // queued | running | done | failed
	BudgetWait   bool               `json:"budgetWait"`
	Outcome      *string            `json:"outcome"`    // ok | advice | flagged
	HoldReason   *string            `json:"holdReason"` // safety | quality for flagged
	Counts       kataCheckCounts    `json:"counts"`
	VersionState *kataVersionState  `json:"versionState"`
	Summary      *string            `json:"summary"`
	Findings     []kataCheckFinding `json:"findings"`
	ModelLabel   *string            `json:"modelLabel"`
	Escalation   *aiEscalation      `json:"escalation"`
	ReusedFrom   json.RawMessage    `json:"reusedFrom"`
	Original     *kataCheckRef      `json:"original"` // the check whose result this one reuses
	UsedFor      []kataCheckRef     `json:"usedFor"`  // the checks that reuse this one's result
	Error        *aiReviewError     `json:"error"`
	CreatedAt    time.Time          `json:"createdAt"`
	FinishedAt   *time.Time         `json:"finishedAt"`
}

// kataCheckRef names another check of the same result (held-acknowledge Decision 4).
type kataCheckRef struct {
	ID        string    `json:"id"`
	Trigger   string    `json:"trigger"`
	Version   *string   `json:"version"`
	Commit    string    `json:"commit"`
	CreatedAt time.Time `json:"createdAt"`
}

// usedForText is "also used for publishing v1.0.0" ("" without reuses).
func usedForText(refs []kataCheckRef) string {
	var tags []string
	for _, r := range refs {
		if r.Version != nil {
			tags = append(tags, plainText(*r.Version))
		}
	}
	if len(tags) == 0 {
		return ""
	}
	return "also used for publishing " + strings.Join(tags, ", ")
}

// reuseNote is "v1.0.0 published from commit 02e5d46 — no changes since the dry run of 22:19; result
// reused (flagged)" for a check that reuses orig's result.
func (v *kataCheckView) reuseNote() string {
	o := v.Original
	if o == nil {
		return ""
	}
	name := "main"
	if v.Target.Version != nil {
		name = plainText(*v.Target.Version) + " published"
	}
	of := map[string]string{"dry_run": "dry run", "publish": "publish check", "recheck": "re-check", "deferred": "deferred check"}[o.Trigger]
	if of == "" {
		of = "check"
	}
	since := fmt.Sprintf("the %s of %s", of, o.CreatedAt.Local().Format("15:04"))
	if o.Version != nil {
		since = fmt.Sprintf("the %s of %s at %s", of, plainText(*o.Version), o.CreatedAt.Local().Format("15:04"))
	}
	note := fmt.Sprintf("%s from commit %s — no changes since %s; result reused", name, short(v.Target.Commit), since)
	if out := v.outcome(); out != "" {
		note += " (" + plainText(out) + ")"
	}
	return note
}

// categoryLabels are the human names of the finding categories of katacheck (Categories).
var categoryLabels = map[string]string{
	"checkability": "Checkability",
	"coherence":    "Coherence",
	"plausibility": "Plausibility",
	"licence":      "Licence",
	"safety":       "Safety",
}

// categoryLabel is the category's human name; an unknown category as it came.
func categoryLabel(c string) string {
	if l, ok := categoryLabels[c]; ok {
		return l
	}
	return plainText(c)
}

type kataCheckCounts struct {
	Flag   int `json:"flag"`
	Advice int `json:"advice"`
	Info   int `json:"info"`
}

// kataVersionItem is one entry of GET /api/v1/katas/{owner}/{name}/versions as writers see it
// (Decision 7: state, unchecked and the version's check).
type kataVersionItem struct {
	Version   string `json:"version"`
	Commit    string `json:"commit"`
	State     string `json:"state"` // pending_check | published | held
	Unchecked bool   `json:"unchecked"`
	Check     *struct {
		ID         string          `json:"id"`
		State      string          `json:"state"`
		Outcome    *string         `json:"outcome"`
		HoldReason *string         `json:"holdReason"` // safety | quality for flagged
		Counts     kataCheckCounts `json:"counts"`
		WaitReason *string         `json:"waitReason"`
	} `json:"check"`
}

// qualityText is how the CLI names the hold reason quality (kata-check-quality-gate).
const qualityText = "does not meet our quality criteria"

// quality reports whether a hold reason is quality.
func quality(reason *string) bool { return reason != nil && *reason == "quality" }

// heldForQuality reports whether the version is held because its check found it not achievable.
func (v *kataVersionItem) heldForQuality() bool { return v.Check != nil && quality(v.Check.HoldReason) }

func (v *kataVersionItem) waitReason() string {
	if v.Check == nil || v.Check.WaitReason == nil {
		return ""
	}
	return *v.Check.WaitReason
}

// waitTexts are the author texts of a pending version's waitReason (Decision 11), after
// "<version> is waiting for the check: ".
var waitTexts = map[string]string{
	"budget_exhausted":     "the checking service is unavailable (AI budget used up); an admin can release it",
	"provider_unavailable": "the checking service is unavailable; an admin can release it",
	"check_failed":         "the last attempt failed and is retried automatically; an admin can release it",
	"checks_off":           "kata checks were switched off; an admin can release it",
}

// stateText is the version's state in words: "being checked …", "waiting for the check: …", "held for
// an admin (flagged)", "published without a check".
func (v *kataVersionItem) stateText() string {
	switch v.State {
	case "pending_check":
		if t, ok := waitTexts[v.waitReason()]; ok {
			return "waiting for the check: " + t
		}
		return "being checked …"
	case "held":
		if v.heldForQuality() {
			return "held for an admin (" + qualityText + ")"
		}
		return "held for an admin (flagged)"
	case "published":
		if v.Unchecked {
			return "published without a check"
		}
		return "published"
	}
	return plainText(v.State)
}

type kataCheckQuota struct {
	PerDay    int `json:"perDay"`
	UsedToday int `json:"usedToday"`
}

// kataCheckState is the answer of POST …/checks and GET …/checks/{id}.
type kataCheckState struct {
	Check      kataCheckView   `json:"check"`
	KataChecks string          `json:"kataChecks"` // on | off
	Disclosure *string         `json:"disclosure"`
	Quota      *kataCheckQuota `json:"quota"`
}

// kataCheckList is the answer of GET …/checks.
type kataCheckList struct {
	Checks     []kataCheckView `json:"checks"`
	Total      int             `json:"total"`
	NextOffset *int            `json:"nextOffset"`
	KataChecks string          `json:"kataChecks"`
}

func (v *kataCheckView) pending() bool { return v.State == "queued" || v.State == "running" }

func (v *kataCheckView) reused() bool {
	r := strings.TrimSpace(string(v.ReusedFrom))
	return v.Original != nil || r != "" && r != "null"
}

func (v *kataCheckView) outcome() string {
	if v.Outcome == nil {
		return ""
	}
	return *v.Outcome
}

// targetLabel is "main (3f9ab27)" or "v1.2.0 (8c1d0e4)".
func (v *kataCheckView) targetLabel() string {
	name := "main"
	if v.Target.Type == "version" && v.Target.Version != nil {
		name = *v.Target.Version
	}
	return fmt.Sprintf("%s (%s)", plainText(name), short(v.Target.Commit))
}

func (v *kataCheckView) countsText() string { return v.Counts.text() }

// text is "2 flags, 3 advice" ("" without findings).
func (n kataCheckCounts) text() string {
	var parts []string
	if n.Flag > 0 {
		parts = append(parts, plural(n.Flag, "flag"))
	}
	if n.Advice > 0 {
		parts = append(parts, fmt.Sprintf("%d advice", n.Advice))
	}
	if n.Info > 0 {
		parts = append(parts, fmt.Sprintf("%d info", n.Info))
	}
	return strings.Join(parts, ", ")
}

// plainText puts model or user text on one line and replaces control and format characters (cursor
// movement, direction overrides), so the text cannot rearrange the terminal.
func plainText(s string) string {
	s = oneLine(s)
	return strings.Map(func(r rune) rune {
		if unicode.IsControl(r) || unicode.Is(unicode.Cf, r) {
			return '�'
		}
		return r
	}, s)
}

// kataArg resolves [<owner>/<name>], else the kata whose clone contains the working directory.
// top is that clone's top level when the kata is the one of the working directory ("" otherwise).
func (c *ctx) kataArg(s *session, pos []string, cmd string) (owner, name, top string, err error) {
	if len(pos) == 1 {
		if owner, name, _, err = parseKataRef(pos[0]); err != nil || strings.Contains(pos[0], "@") {
			return "", "", "", usageErr("invalid kata reference %q: want <owner>/<name> (lowercase)", pos[0])
		}
	}
	t, oOwner, oName, gitErr := c.originRepo(s.instance, c.Dir)
	if owner == "" {
		if gitErr != nil {
			return "", "", "", gitErr
		}
		if oOwner == "" {
			return "", "", "", failErr("not_in_kata", "this folder is not a clone of a kata on %s (not_in_kata)", s.instance).
				withHint("run this inside the kata's clone, or pass the kata: katalog %s <owner>/<name>", cmd)
		}
		// A workspace's clone has an origin too, but it is no kata (held-acknowledge Decision 6).
		if _, wf, _ := findWorkspace(t); wf != nil && strings.EqualFold(wf.Workspace, oOwner+"/"+oName) {
			return "", "", "", failErr("not_in_kata", "This folder is the workspace %s/%s, not a kata. Run it inside katas/<name> or pass <owner>/<name>.",
				oOwner, oName)
		}
		return oOwner, oName, t, nil
	}
	if gitErr == nil && oOwner == owner && oName == name {
		top = t
	}
	return owner, name, top, nil
}

// kataNotFound names the instance and the kata in a 404 of a kata check request (held-acknowledge
// Decision 6): "smoke/x was not found as a kata on https://…".
func kataNotFound(err error, owner, name, instance string) error {
	var e *Error
	if errors.As(err, &e) && (e.Code == "not_found" || e.Status == http.StatusNotFound) {
		e.Message = fmt.Sprintf("%s/%s was not found as a kata on %s", owner, name, instance)
		e.withHint("check the name with katalog katas, or that you are logged in to the right instance")
	}
	return err
}

// kataCheckRefusal adds the next step to the api's refusals of a kata check (Decision 18).
func kataCheckRefusal(err error, reading bool) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "ai_off":
		e.Message = "Kata checks are not enabled on this instance."
		e.withHint("versions you tag are published without a check")
	case "manifest_invalid":
		e.withHint("run katalog kata validate")
	case "empty_repository":
		e.withHint("git push origin main")
	case "forbidden":
		if reading {
			e.Message = "only the kata's authors and admins can read its checks"
		} else {
			e.Message = "only the kata's authors can check it"
		}
	}
	return err
}

func runKataCheck(c *ctx, args []string) error {
	fs := newFlags(c, "kata check")
	noWait := fs.Bool("no-wait", false, "do not wait for the result")
	timeout := fs.Duration("timeout", reviewWaitTimeout, "stop waiting after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(pos) > 1:
		return usageErr("kata check takes at most one kata reference <owner>/<name>")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	owner, name, top, err := c.kataArg(s, pos, "kata check")
	if err != nil {
		return err
	}
	base := "/api/v1/katas/" + owner + "/" + name + "/checks"
	var raw json.RawMessage
	status, err := s.doStatus(c.Ctx, http.MethodPost, base, nil, nil, &raw)
	if err != nil {
		return kataNotFound(kataCheckRefusal(err, false), owner, name, s.instance)
	}
	var st kataCheckState
	if err := json.Unmarshal(raw, &st); err != nil {
		return unreachableErr("unexpected kata check answer: %s", err)
	}
	ch := &st.Check
	if !c.json {
		switch {
		case status == http.StatusOK && !ch.pending():
			fmt.Fprintf(c.Stdout, "No changes since the check at %s (commit %s); showing that result.\n",
				ch.CreatedAt.Local().Format("15:04"), short(ch.Target.Commit))
		case status == http.StatusOK:
			fmt.Fprintf(c.Stdout, "%s is already being checked (%s).\n", ch.targetLabel(), ch.State)
		default:
			fmt.Fprintf(c.Stdout, "Checking %s/%s at %s.\n", owner, name, ch.targetLabel())
		}
		if st.Disclosure != nil && *st.Disclosure != "" {
			fmt.Fprintln(c.Stdout, *st.Disclosure)
		}
	}
	c.warnLocalMain(top, ch.Target.Commit)
	if ch.pending() && !*noWait {
		if !c.json {
			line := strings.ToUpper(ch.State[:1]) + ch.State[1:]
			if st.Quota != nil {
				line += fmt.Sprintf(" (%d of %d dry runs used in the last 24 hours)", st.Quota.UsedToday, st.Quota.PerDay)
			}
			if *timeout > 0 {
				line += fmt.Sprintf(". Waiting up to %d s …", int(timeout.Seconds()))
			} else {
				line += ". Waiting until it ends …"
			}
			fmt.Fprintln(c.Stdout, line)
		}
		raw, st, err = c.waitKataCheck(s, base+"/"+url.PathEscape(ch.ID), *timeout)
		if err != nil {
			return err
		}
	}
	return c.finishKataCheck(raw, st)
}

// warnLocalMain warns when the clone's local main is not the checked commit (Decision 18).
func (c *ctx) warnLocalMain(top, checked string) {
	if top == "" || checked == "" {
		return
	}
	out, err := c.quietGit(top, "rev-parse", "--verify", "-q", "refs/heads/main")
	local := strings.TrimSpace(out)
	if err != nil || local == "" || strings.EqualFold(local, checked) {
		return
	}
	c.warn("your local main (%s) differs from the checked commit %s; local commits are not checked. Push them first: git push origin main", short(local), short(checked))
}

// waitKataCheck long-polls GET path?wait= in rounds of at most 50 s until the check is done or failed
// or timeout has passed (0: no limit), as waitAIReview does for platform reviews.
func (c *ctx) waitKataCheck(s *session, path string, timeout time.Duration) (json.RawMessage, kataCheckState, error) {
	start := time.Now()
	var raw json.RawMessage
	var st kataCheckState
	for {
		round := reviewWaitRound
		if timeout > 0 {
			round = min(round, max(timeout-time.Since(start), time.Second))
		}
		secs := int((round + time.Second - 1) / time.Second)
		api := *s.api
		hc := http.Client{}
		if s.api.http != nil {
			hc = *s.api.http
		}
		hc.Timeout = time.Duration(secs)*time.Second + reviewWaitSlack
		api.http = &hc
		began := time.Now()
		if err := api.do(c.Ctx, http.MethodGet, path, url.Values{"wait": {strconv.Itoa(secs)}}, nil, &raw); err != nil {
			return nil, st, kataCheckRefusal(err, true)
		}
		st = kataCheckState{}
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, st, unreachableErr("unexpected kata check answer: %s", err)
		}
		if !st.Check.pending() || timeout > 0 && time.Since(start) >= timeout {
			return raw, st, nil
		}
		if time.Since(began) < time.Second { // a server that does not hold the request: do not spin
			select {
			case <-c.Ctx.Done():
				return nil, st, c.Ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
}

// finishKataCheck prints the check and maps it to the exit code of Decision 18: done ok/warnings 0,
// flagged 1 (kata_check_flagged), failed 1 (the check's error code), still pending 0.
func (c *ctx) finishKataCheck(raw json.RawMessage, st kataCheckState) error {
	ch := &st.Check
	switch ch.State {
	case "done":
		if ch.outcome() == "flagged" {
			e := failErr("kata_check_flagged", "%s has %s", ch.targetLabel(), plural(ch.Counts.Flag, "flagged finding"))
			footer := "A version with flagged findings is held for an admin instead of being published. Fix them before you tag."
			if quality(ch.HoldReason) {
				e = failErr("kata_check_flagged", "%s would be held: %s (%s)", ch.targetLabel(), qualityText,
					plural(ch.Counts.Flag, "flagged finding"))
				footer = "A version like this would be held for an admin instead of being published: it " + qualityText +
					". Fix the flagged findings before you tag."
			}
			if c.json {
				if err := c.printJSON(map[string]any{"error": e, "check": raw}); err != nil {
					return err
				}
				return e
			}
			printKataCheck(c.Stdout, *ch)
			fmt.Fprintln(c.Stdout, footer)
			return e
		}
		if c.json {
			return c.printJSON(raw)
		}
		printKataCheck(c.Stdout, *ch)
		return nil
	case "failed":
		e := failErr("kata_check_failed", "the kata check of %s failed", ch.targetLabel())
		if ch.Error != nil {
			e = failErr(ch.Error.Code, "%s", plainText(ch.Error.Message))
		}
		return e.withHint("try again later: katalog kata check")
	}
	if c.json {
		return c.printJSON(raw)
	}
	budget := ""
	if ch.BudgetWait {
		budget = " (waiting for the instance's AI budget)"
	}
	fmt.Fprintf(c.Stdout, "The check of %s is not finished yet%s. Run katalog kata check again, or katalog kata checks later.\n", ch.targetLabel(), budget)
	return nil
}

// printKataCheck prints the result line, every finding, and the summary.
func printKataCheck(w io.Writer, ch kataCheckView) {
	head := ch.targetLabel() + ": " + ch.outcome()
	if quality(ch.HoldReason) {
		head += " (" + qualityText + ")"
	}
	parts := []string{head}
	if n := ch.countsText(); n != "" {
		parts = append(parts, n)
	}
	if ch.ModelLabel != nil && *ch.ModelLabel != "" {
		parts = append(parts, plainText(*ch.ModelLabel))
	}
	if e := ch.Escalation.text(); e != "" {
		parts = append(parts, e)
	}
	fmt.Fprintln(w, strings.Join(parts, " · "))
	if n := ch.reuseNote(); n != "" {
		fmt.Fprintln(w, n+".")
	}
	if u := usedForText(ch.UsedFor); u != "" {
		fmt.Fprintln(w, strings.ToUpper(u[:1])+u[1:]+".")
	}
	printFindings(w, ch.Findings)
	if ch.Summary != nil && strings.TrimSpace(*ch.Summary) != "" {
		fmt.Fprintf(w, "Summary: %s\n", plainText(*ch.Summary))
	}
}

// printFindings prints one aligned line per finding (severity, category, path:line, message) and
// under it the recommendation, "→ …".
func printFindings(w io.Writer, findings []kataCheckFinding) {
	type row struct{ sev, cat, loc, msg, rec string }
	rows := make([]row, len(findings))
	sw, cw, lw := 0, 0, 0
	for i, f := range findings {
		r := row{sev: strings.ToUpper(plainText(f.Severity)), cat: categoryLabel(f.Category), msg: plainText(f.Message)}
		if f.Path != nil {
			r.loc = plainText(*f.Path)
			if f.Line != nil {
				r.loc += ":" + strconv.Itoa(*f.Line)
			}
		}
		switch {
		case f.Source == "precheck":
			r.msg = "pre-check " + plainText(f.Rule) + ": " + r.msg
		case f.Ref != nil && *f.Ref != "":
			r.msg = plainText(*f.Ref) + ": " + r.msg
		}
		if f.Recommendation != nil {
			r.rec = plainText(*f.Recommendation)
		}
		rows[i] = r
		sw, cw, lw = max(sw, len(r.sev)), max(cw, len([]rune(r.cat))), max(lw, len([]rune(r.loc)))
	}
	for _, r := range rows {
		fmt.Fprintf(w, "  %s  %s  %s  %s\n", pad(r.sev, sw), pad(r.cat, cw), pad(r.loc, lw), r.msg)
		if r.rec != "" {
			fmt.Fprintf(w, "  %s  → %s\n", strings.Repeat(" ", sw), r.rec)
		}
	}
}

// pad right-pads s with spaces to n runes.
func pad(s string, n int) string {
	if k := len([]rune(s)); k < n {
		return s + strings.Repeat(" ", n-k)
	}
	return s
}

var kataCheckTriggers = map[string]string{"publish": "publish", "dry_run": "dry run", "recheck": "re-check", "deferred": "deferred check"}

func runKataChecks(c *ctx, args []string) error {
	fs := newFlags(c, "kata checks")
	version := fs.String("version", "", "only the checks of this version `tag` (v1.2.0) or of main (dry runs)")
	limit := fs.Int("limit", 10, "list at most this many `checks` (1 to 100)")
	wait := fs.Bool("wait", false, "with --version <tag>: wait while the version is being checked; exit 1 (version_held) when it is held")
	timeout := fs.Duration("timeout", reviewWaitTimeout, "with --wait: stop waiting after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	switch {
	case len(pos) > 1:
		return usageErr("kata checks takes at most one kata reference <owner>/<name>")
	case *version != "" && *version != "main" && !versionRE.MatchString(*version):
		return usageErr("--version %q: want a version tag like v1.2.0, or main", *version)
	case *limit < 1 || *limit > 100:
		return usageErr("--limit %d: want 1 to 100", *limit)
	case *wait && !versionRE.MatchString(*version):
		return usageErr("--wait needs --version with a version tag, like --version v1.1.0")
	case set["timeout"] && !*wait:
		return usageErr("--timeout goes with --wait")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	owner, name, _, err := c.kataArg(s, pos, "kata checks")
	if err != nil {
		return err
	}
	base := "/api/v1/katas/" + owner + "/" + name
	read := func() (*kataChecksRead, error) { return c.readKataChecks(s, base, *version, *limit) }
	r, err := read()
	if err != nil {
		return err
	}
	if !*wait {
		if c.json {
			return c.printJSON(map[string]any{"versions": r.versionsRaw, "checks": r.checksRaw})
		}
		r.print(c.Stdout, owner, name, *version)
		return nil
	}

	v := r.version(*version)
	if v == nil {
		return failErr("not_found", "%s/%s has no version %s", owner, name, *version).
			withHint("push the tag first: git push origin %s", *version)
	}
	if !c.json {
		r.printHeader(c.Stdout, owner, name)
		fmt.Fprintf(c.Stdout, "  %s  %s  %s\n", plainText(v.Version), plainText(v.State), v.stateText())
	}
	if v.State == "pending_check" && v.waitReason() == "checking" && v.Check != nil && v.Check.ID != "" {
		if _, _, err := c.waitKataCheck(s, base+"/checks/"+url.PathEscape(v.Check.ID), *timeout); err != nil {
			return err
		}
		if r, err = read(); err != nil {
			return err
		}
		if v = r.version(*version); v == nil {
			return failErr("not_found", "%s/%s has no version %s", owner, name, *version)
		}
	}
	return c.finishVersionWait(r, v)
}

// kataChecksRead is what kata checks reads: the versions (writers see every state) and the checks.
type kataChecksRead struct {
	versionsRaw json.RawMessage
	checksRaw   json.RawMessage
	versions    []kataVersionItem
	list        kataCheckList
}

func (c *ctx) readKataChecks(s *session, base, version string, limit int) (*kataChecksRead, error) {
	var vs struct {
		Versions json.RawMessage `json:"versions"`
	}
	if err := s.do(c.Ctx, http.MethodGet, base+"/versions", nil, nil, &vs); err != nil {
		owner, name, _ := strings.Cut(strings.TrimPrefix(base, "/api/v1/katas/"), "/")
		return nil, kataNotFound(err, owner, name, s.instance)
	}
	r := &kataChecksRead{versionsRaw: vs.Versions}
	if len(r.versionsRaw) == 0 || string(r.versionsRaw) == "null" {
		r.versionsRaw = json.RawMessage("[]")
	}
	if err := json.Unmarshal(r.versionsRaw, &r.versions); err != nil {
		return nil, unreachableErr("unexpected versions answer: %s", err)
	}
	q := url.Values{"limit": {strconv.Itoa(limit)}}
	if version != "" {
		q.Set("version", version)
	}
	if err := s.do(c.Ctx, http.MethodGet, base+"/checks", q, nil, &r.checksRaw); err != nil {
		return nil, kataCheckRefusal(err, true)
	}
	if err := json.Unmarshal(r.checksRaw, &r.list); err != nil {
		return nil, unreachableErr("unexpected kata checks answer: %s", err)
	}
	return r, nil
}

func (r *kataChecksRead) version(tag string) *kataVersionItem {
	for i := range r.versions {
		if r.versions[i].Version == tag {
			return &r.versions[i]
		}
	}
	return nil
}

// newestDone is the newest finished check of the list (which is newest first).
func (r *kataChecksRead) newestDone() *kataCheckView {
	for i := range r.list.Checks {
		if r.list.Checks[i].State == "done" {
			return &r.list.Checks[i]
		}
	}
	return nil
}

func (r *kataChecksRead) printHeader(w io.Writer, owner, name string) {
	state := r.list.KataChecks
	if state == "" {
		state = "off"
	}
	fmt.Fprintf(w, "%s/%s: kata checks %s\n", owner, name, state)
}

// print is kata checks without --wait: the versions that are not plainly published, one line per
// check, then the findings of the newest finished check.
func (r *kataChecksRead) print(w io.Writer, owner, name, version string) {
	r.printHeader(w, owner, name)
	for _, v := range r.versions {
		if v.State == "published" && !v.Unchecked {
			continue
		}
		fmt.Fprintf(w, "  %s  %s  %s\n", plainText(v.Version), plainText(v.State), v.stateText())
	}
	if len(r.list.Checks) == 0 {
		if version != "" {
			fmt.Fprintf(w, "No kata checks of %s yet.\n", version)
		} else {
			fmt.Fprintln(w, "No kata checks yet.")
		}
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for i := range r.list.Checks {
		ch := &r.list.Checks[i]
		target := "main"
		if ch.Target.Type == "version" && ch.Target.Version != nil {
			target = plainText(*ch.Target.Version)
		}
		extra := ""
		if ch.Target.Type != "version" {
			extra = short(ch.Target.Commit)
		}
		if u := usedForText(ch.UsedFor); u != "" {
			extra = strings.TrimSpace(extra + " " + u)
		}
		note := ch.countsText()
		switch {
		case ch.State == "failed" && ch.Error != nil:
			note = plainText(ch.Error.Code)
		case ch.pending() && ch.BudgetWait:
			note = "waiting for the instance's AI budget"
		}
		trigger := kataCheckTriggers[ch.Trigger]
		if trigger == "" {
			trigger = plainText(ch.Trigger)
		}
		fmt.Fprintf(tw, "  %s\t%s\t%s\t%s\t%s\t%s\t%s\n", target, trigger, ch.State, orDash(ch.outcome()), fmtTime(ch.CreatedAt), extra, note)
	}
	tw.Flush()
	if r.list.NextOffset != nil {
		fmt.Fprintf(w, "Showing %d of %d checks (--limit for more).\n", len(r.list.Checks), r.list.Total)
	}
	if newest := r.newestDone(); newest != nil {
		line := "Newest: " + newest.targetLabel()
		if e := newest.Escalation.text(); e != "" {
			line += " · " + e
		}
		fmt.Fprintln(w, line)
		if len(newest.Findings) == 0 {
			fmt.Fprintln(w, "  No findings.")
		}
		printFindings(w, newest.Findings)
	}
}

// finishVersionWait reports the version after kata checks --wait (Decision 18): published exit 0, held
// exit 1 (version_held), pending exit 0 with the reason.
func (c *ctx) finishVersionWait(r *kataChecksRead, v *kataVersionItem) error {
	newest := r.newestDone()
	var findings []kataCheckFinding
	escalated := ""
	if newest != nil {
		findings = newest.Findings
		if e := newest.Escalation.text(); e != "" {
			escalated = "; " + e
		}
	}
	tag := plainText(v.Version)
	if v.State == "held" {
		flags := 0
		if v.Check != nil {
			flags = v.Check.Counts.Flag
		}
		e := failErr("version_held", "%s is held: %s", tag, plural(flags, "flagged finding"))
		if v.heldForQuality() {
			e = failErr("version_held", "%s is held: %s (%s)", tag, qualityText, plural(flags, "flagged finding"))
		}
		if c.json {
			if err := c.printJSON(map[string]any{"error": e, "versions": r.versionsRaw, "checks": r.checksRaw}); err != nil {
				return err
			}
			return e
		}
		held := "held for an admin instead of being published"
		if v.heldForQuality() {
			held += ": it " + qualityText
		}
		if escalated != "" {
			held += " (" + strings.TrimPrefix(escalated, "; ") + ")"
		}
		fmt.Fprintf(c.Stdout, "%s is %s.\n", tag, held)
		printFindings(c.Stdout, findings)
		fmt.Fprintln(c.Stdout, "An admin can release it, or fix the findings and push a new version.")
		return e
	}
	if c.json {
		return c.printJSON(map[string]any{"versions": r.versionsRaw, "checks": r.checksRaw})
	}
	switch {
	case v.State == "published" && v.Unchecked:
		fmt.Fprintf(c.Stdout, "%s is published without a check.\n", tag)
	case v.State == "published":
		recs := 0
		for _, f := range findings {
			if f.Recommendation != nil && strings.TrimSpace(*f.Recommendation) != "" {
				recs++
			}
		}
		outcome := "checked"
		if v.Check != nil && v.Check.Outcome != nil {
			outcome = plainText(*v.Check.Outcome)
		}
		fmt.Fprintf(c.Stdout, "%s is published (%s, %s%s).\n", tag, outcome, plural(recs, "recommendation"), escalated)
		printFindings(c.Stdout, findings)
	case v.State == "pending_check":
		if t, ok := waitTexts[v.waitReason()]; ok {
			fmt.Fprintf(c.Stdout, "%s is waiting for the check: %s.\n", tag, t)
		} else {
			fmt.Fprintf(c.Stdout, "%s is still being checked. Run katalog kata checks --version %s --wait again later.\n", tag, tag)
		}
	default:
		fmt.Fprintf(c.Stdout, "%s: %s\n", tag, v.stateText())
	}
	return nil
}
