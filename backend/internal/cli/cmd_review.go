package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/reviewfail"
)

func init() {
	commands["review request"] = command{run: runReviewRequest, usage: "[<attempt>]\task the kata's authors for a human review of the latest submission (--message), or the platform's AI reviewer (--ai, --wait)"}
	commands["review wait"] = command{run: runReviewWait, usage: "[<attempt>]\twait for the platform review of the latest submission (--submission, --timeout, default 100s; 0 waits until it ends)"}
	commands["review show"] = command{run: runReviewShow, usage: "[<attempt>]\tshow the reviews of the latest submission, the platform review with its checks and recommendations (--submission)"}
	commands["review requests"] = command{run: runReviewRequests, usage: "\tlist open human review requests (yours to answer; --kata <owner>/<name> for one kata)"}
	commands["review post"] = command{run: runReviewPost, usage: "\tpost an AI review of the attempt's latest submission (--file - for JSON on stdin)"}
}

type reviewObjective struct {
	ID      string `json:"id"`
	Met     bool   `json:"met"`
	Comment string `json:"comment,omitempty"`
}

// reviewBody is what POST /api/v1/submissions/{id}/reviews takes.
type reviewBody struct {
	ReviewerKind string            `json:"reviewerKind"`
	Verdict      string            `json:"verdict"`
	Summary      string            `json:"summary"`
	Objectives   []reviewObjective `json:"objectives"`
}

var uuidRE = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

// buildReview reads the review from file ("-" = stdin) or from the flags, never both
// (design.md Decision 14). Validation of ids and verdict is the api's.
func buildReview(c *ctx, file, verdict, summary string, met, unmet []string) (*reviewBody, error) {
	flagsGiven := verdict != "" || summary != "" || len(met) > 0 || len(unmet) > 0
	switch {
	case file != "" && flagsGiven:
		return nil, usageErr("give the review either with --file or with --verdict/--summary/--met/--unmet, not both")
	case file == "" && !flagsGiven:
		return nil, usageErr("no review given: use --file <path> (or --file - for stdin) or --verdict, --summary, --met, --unmet")
	}
	if file == "" {
		b := &reviewBody{ReviewerKind: "ai", Verdict: verdict, Summary: summary, Objectives: []reviewObjective{}}
		for _, id := range met {
			b.Objectives = append(b.Objectives, reviewObjective{ID: id, Met: true})
		}
		for _, u := range unmet {
			id, comment, _ := strings.Cut(u, "=")
			b.Objectives = append(b.Objectives, reviewObjective{ID: id, Comment: comment})
		}
		return b, nil
	}
	var data []byte
	var err error
	if file == "-" {
		data, err = io.ReadAll(c.Stdin)
	} else {
		if !filepath.IsAbs(file) {
			file = filepath.Join(c.Dir, file)
		}
		data, err = os.ReadFile(file)
	}
	if err != nil {
		return nil, failErr("read_failed", "reading the review: %s", err)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var b reviewBody
	if err := dec.Decode(&b); err != nil {
		return nil, usageErr("the review is not valid JSON of {verdict, summary, objectives}: %s", err)
	}
	if dec.More() {
		return nil, usageErr("the review must be one JSON object")
	}
	if b.ReviewerKind != "" && b.ReviewerKind != "ai" {
		return nil, usageErr("reviewerKind %q: the CLI posts AI reviews only", b.ReviewerKind)
	}
	b.ReviewerKind = "ai"
	return &b, nil
}

func runReviewPost(c *ctx, args []string) error {
	fs := newFlags(c, "review post")
	file := fs.String("file", "", "read the review JSON from this `path` (- for stdin)")
	verdict := fs.String("verdict", "", "passed or needs_work")
	summary := fs.String("summary", "", "the review's summary `text`")
	var met, unmet multiFlag
	fs.Var(&met, "met", "an objective `id` that is met (repeatable)")
	fs.Var(&unmet, "unmet", "an objective that is not met, as `id[=comment]` (repeatable)")
	subRef := fs.String("submission", "", "the submission's `number or id` (default: the latest)")
	attemptRef := fs.String("attempt", "", "the attempt's `name or id` (default: the attempt folder you are in)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("review post takes no arguments")
	}
	n, numErr := strconv.Atoi(*subRef)
	if *subRef != "" && numErr != nil && !uuidRE.MatchString(*subRef) {
		return usageErr("--submission %q: want a submission number or id", *subRef)
	}
	body, err := buildReview(c, *file, *verdict, *summary, met, unmet)
	if err != nil {
		return err
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, _, err := c.attemptArg(s, *attemptRef)
	if err != nil {
		return err
	}
	var d attemptDetail
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/attempts/"+url.PathEscape(a.ID), nil, nil, &d); err != nil {
		return err
	}
	var sub *submissionView
	for i := range d.Submissions {
		x := &d.Submissions[i]
		switch {
		case *subRef == "":
			if sub == nil || x.Number > sub.Number {
				sub = x
			}
		case numErr == nil && x.Number == n, strings.EqualFold(x.ID, *subRef):
			sub = x
		}
	}
	switch {
	case len(d.Submissions) == 0:
		return failErr("no_submission", "nothing to review: submit first (katalog submit)")
	case sub == nil:
		return failErr("not_found", "%s has no submission %s", a.Name, *subRef)
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/submissions/"+url.PathEscape(sub.ID)+"/reviews", nil, body, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var r reviewView
	if err := json.Unmarshal(raw, &r); err != nil {
		return unreachableErr("unexpected review answer: %s", err)
	}
	trust := ""
	if r.Trust != "" {
		trust = " (" + strings.ReplaceAll(r.Trust, "_", "-") + ")"
	}
	fmt.Fprintf(c.Stdout, "Posted AI review of %s: %s, %d of %d objectives met%s.\n", sub.Tag, r.Verdict, r.Met, r.Total, trust)
	return nil
}

// reviewRequestView is one review request as the api answers it (design.md Decision 4).
type reviewRequestView struct {
	ID         string                       `json:"id"`
	State      string                       `json:"state"`
	Message    string                       `json:"message"`
	CreatedAt  time.Time                    `json:"createdAt"`
	Learner    string                       `json:"learner"`
	Attempt    struct{ Name string }        `json:"attempt"`
	Submission struct{ Number int }         `json:"submission"`
	Kata       struct{ Owner, Name string } `json:"kata"`
}

func runReviewRequest(c *ctx, args []string) error {
	fs := newFlags(c, "review request")
	message := fs.String("message", "", "a plain-text `note` for the authors (visible to signed-in users)")
	aiReview := fs.Bool("ai", false, "request a platform review by the instance's AI reviewer instead of a human review")
	wait := fs.Bool("wait", false, "with --ai: then wait for the review, as review wait does")
	timeout := fs.Duration("timeout", reviewWaitTimeout, "with --ai --wait: stop waiting after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	switch {
	case len(pos) > 1:
		return usageErr("review request takes at most one attempt")
	case *aiReview && set["message"]:
		return usageErr("--message is for human reviews; a platform review (--ai) takes no message")
	case !*aiReview && (*wait || set["timeout"]):
		return usageErr("--wait and --timeout go with --ai (waiting for a platform review)")
	case set["timeout"] && !*wait:
		return usageErr("--timeout goes with --wait")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	ref := ""
	if len(pos) == 1 {
		ref = pos[0]
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, dir, err := c.attemptArg(s, ref)
	if err != nil {
		return err
	}
	var d attemptDetail
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/attempts/"+url.PathEscape(a.ID), nil, nil, &d); err != nil {
		return err
	}
	sub := latestSubmission(d)
	if sub == nil {
		return failErr("no_submission", "nothing to review: submit first (katalog submit)")
	}
	if *aiReview {
		return c.requestAIReview(s, d, *sub, dir, *wait, *timeout)
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/submissions/"+url.PathEscape(sub.ID)+"/review-requests", nil, map[string]string{"message": *message}, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	fmt.Fprintf(c.Stdout, "Requested a human review of %s of %s. The kata's authors were notified.\n", sub.Tag, a.Name)
	return nil
}

func runReviewRequests(c *ctx, args []string) error {
	fs := newFlags(c, "review requests")
	kata := fs.String("kata", "", "only the open requests of this `owner/name`")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("review requests takes no arguments")
	}
	path := "/api/v1/review-requests"
	q := url.Values{"for": {"me"}}
	if *kata != "" {
		owner, name, _, err := parseKataRef(*kata)
		if err != nil {
			return err
		}
		path, q = "/api/v1/katas/"+owner+"/"+name+"/review-requests", url.Values{"state": {"open"}}
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, path, q, nil, &raw); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(raw)
	}
	var list struct{ Items []reviewRequestView }
	if err := json.Unmarshal(raw, &list); err != nil {
		return unreachableErr("unexpected review requests answer: %s", err)
	}
	if len(list.Items) == 0 {
		fmt.Fprintln(c.Stdout, "No open review requests.")
		return nil
	}
	tw := tabwriter.NewWriter(c.Stdout, 0, 0, 2, ' ', 0)
	for _, r := range list.Items {
		msg, _, _ := strings.Cut(r.Message, "\n")
		if rs := []rune(msg); len(rs) > 60 {
			msg = string(rs[:59]) + "…"
		}
		fmt.Fprintf(tw, "%s/%s\t@%s\t%s\tsubmission/%d\t%s\t%s\n", r.Kata.Owner, r.Kata.Name, r.Learner, r.Attempt.Name, r.Submission.Number, age(time.Since(r.CreatedAt)), msg)
	}
	return tw.Flush()
}

// age renders a duration as "5m", "3h" or "2d".
func age(d time.Duration) string {
	switch {
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// ---- platform reviews (review-delivery design.md Decisions 1–4) ----

const (
	reviewWaitRound   = 50 * time.Second  // longest wait of one api request
	reviewWaitQueued  = 10 * time.Second  // longest wait while queued: the api answers only at the end
	reviewWaitSlack   = 10 * time.Second  // what a request is allowed beyond its wait
	reviewWaitTimeout = 100 * time.Second // default --timeout, below agents' shell limits
)

// aiReviewError is a failed platform review's code and the message the learner reads.
type aiReviewError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// aiReviewState is the platform review state, the answer of GET and POST
// /api/v1/submissions/{id}/ai-review (attempts.AIReviewResponse), as far as the CLI prints it.
type aiReviewState struct {
	Submission struct {
		ID     string `json:"id"`
		Number int    `json:"number"`
	} `json:"submission"`
	State      string         `json:"state"` // none | queued | running | done | failed
	Review     *reviewView    `json:"review"`
	Error      *aiReviewError `json:"error"`
	Mode       string         `json:"mode"` // off | on_request | on_submit
	Disclosure *string        `json:"disclosure"`
	CanRequest bool           `json:"canRequest"`
	Quota      *struct {
		PerDay            int `json:"perDay"`
		UsedToday         int `json:"usedToday"`
		PerSubmission     int `json:"perSubmission"`
		UsedForSubmission int `json:"usedForSubmission"`
	} `json:"quota"`
	// Reason says why no platform review is coming or none may be requested (review-on-submit
	// Decision 3); nil from an older api.
	Reason *aiReviewReason `json:"reason"`
}

// aiReviewReason is the state's reason: ai_off, on_request, not_latest_submission,
// ai_quota_submission, ai_quota_daily, ai_budget_exhausted or not_queued, and a sentence.
type aiReviewReason struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// noReviewText is the sentence saying why no platform review is coming, "" when the state does not say.
func (st *aiReviewState) noReviewText() string {
	if st.Reason == nil {
		return ""
	}
	return plainText(st.Reason.Message)
}

func (st *aiReviewState) pending() bool { return st.State == "queued" || st.State == "running" }

// failedText is "<subject> failed: <reason>", the reason being the state's error message without
// its own retry sentence (reviewfail.Reason), since failedNext names the next step.
func (st *aiReviewState) failedText(subject string) string {
	var code, msg string
	if st.Error != nil {
		code, msg = st.Error.Code, plainText(st.Error.Message)
	}
	return reviewfail.Failed(subject, code, msg)
}

// failedNext is the next step after a failed platform review: request it again when the user may,
// else why not and how to review it oneself.
func (st *aiReviewState) failedNext() string {
	const yourself = "Review it yourself with katalog review post."
	switch {
	case st.CanRequest:
		return "Request it again with katalog review request --ai."
	case st.noReviewText() != "":
		return "It cannot be requested again: " + st.noReviewText() + " " + yourself
	}
	return yourself
}

// reviewDetails is the CLI's copy of the aireview.Details fields it renders (the CLI does not
// import internal/attempts: it is distributed to learners without the api's packages).
type reviewDetails struct {
	ModelLabel      string                  `json:"modelLabel"`
	Confidence      string                  `json:"confidence"` // high | medium | low
	Escalation      *aiEscalation           `json:"escalation"` // null unless a low-confidence answer was escalated
	Notice          *string                 `json:"notice"`
	Objectives      []reviewDetailObjective `json:"objectives"`
	Recommendations []reviewRecommendation  `json:"recommendations"`
	Flags           []reviewFlag            `json:"flags"`
	Input           struct {
		Files []reviewInputFile `json:"files"`
	} `json:"input"`
}

// aiEscalation is details.escalation of a platform review or kata check: the stored answer is the
// escalation model's (model), made again after the first model (fromModel) answered with
// fromConfidence. A missing key reads as nil, so older apis show nothing.
type aiEscalation struct {
	FromModel      string `json:"fromModel"`
	FromConfidence string `json:"fromConfidence"`
	Model          string `json:"model"`
}

// text is "escalated from <fromModel> (confidence <fromConfidence>)", model text made plain; "" for nil.
func (e *aiEscalation) text() string {
	if e == nil || strings.TrimSpace(e.FromModel) == "" {
		return ""
	}
	s := "escalated from " + plainText(e.FromModel)
	if c := plainText(e.FromConfidence); c != "" {
		s += " (confidence " + c + ")"
	}
	return s
}

type reviewDetailObjective struct {
	ID      string        `json:"id"`
	Met     bool          `json:"met"`
	Comment string        `json:"comment"`
	Checks  []reviewCheck `json:"checks"`
}

type reviewCheck struct {
	Index     int              `json:"index"`
	Ref       string           `json:"ref"`
	Text      string           `json:"text"`
	Satisfied bool             `json:"satisfied"`
	Claimed   bool             `json:"claimed"`
	Reasoning string           `json:"reasoning"`
	Evidence  []reviewEvidence `json:"evidence"`
}

type reviewEvidence struct {
	Path  string `json:"path"`
	Lines string `json:"lines"`
	Valid bool   `json:"valid"`
}

type reviewRecommendation struct {
	Objective string  `json:"objective"`
	Priority  string  `json:"priority"`
	Hint      string  `json:"hint"`
	Path      *string `json:"path"`
	Lines     *string `json:"lines"`
}

type reviewFlag struct {
	Kind   string  `json:"kind"`
	Source string  `json:"source"`
	Path   *string `json:"path"`
	Lines  *string `json:"lines"`
	Note   string  `json:"note"`
}

type reviewInputFile struct {
	Path   string `json:"path"`
	Status string `json:"status"`
	Sent   string `json:"sent"`
	Reason string `json:"reason"`
}

// latestSubmission is the highest-numbered submission, or nil.
func latestSubmission(d attemptDetail) *submissionView {
	var sub *submissionView
	for i := range d.Submissions {
		if sub == nil || d.Submissions[i].Number > sub.Number {
			sub = &d.Submissions[i]
		}
	}
	return sub
}

// checkSubmissionRef validates --submission before any request.
func checkSubmissionRef(ref string) error {
	if _, err := strconv.Atoi(ref); ref != "" && err != nil && !uuidRE.MatchString(ref) {
		return usageErr("--submission %q: want a submission number or id", ref)
	}
	return nil
}

// pickSubmission is the submission ref names (number or id), or the latest for "".
func pickSubmission(d attemptDetail, ref string) (*submissionView, error) {
	if len(d.Submissions) == 0 {
		return nil, failErr("no_submission", "nothing to review: submit first (katalog submit)")
	}
	if ref == "" {
		return latestSubmission(d), nil
	}
	n, numErr := strconv.Atoi(ref)
	for i := range d.Submissions {
		x := &d.Submissions[i]
		if numErr == nil && x.Number == n || strings.EqualFold(x.ID, ref) {
			return x, nil
		}
	}
	return nil, failErr("not_found", "%s has no submission %s", d.Name, ref)
}

// aiRefusalHint adds the next step to the api's platform review refusals (Decision 2).
func aiRefusalHint(err error) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	switch e.Code {
	case "ai_off":
		e.withHint("review it yourself against the kata's checks (katalog review post)")
	case "ai_quota_daily", "ai_quota_submission", "ai_budget_exhausted":
		e.withHint("review it yourself (katalog review post), or ask the kata's authors (katalog review request)")
	case "submission_too_large":
		e.withHint("review it yourself (katalog review post)")
	}
	return err
}

// requestAIReview is review request --ai: POST to the latest submission, the state and the
// disclosure line, then optionally the wait.
func (c *ctx) requestAIReview(s *session, d attemptDetail, sub submissionView, dir string, wait bool, timeout time.Duration) error {
	var raw json.RawMessage
	status, err := s.doStatus(c.Ctx, http.MethodPost, "/api/v1/submissions/"+url.PathEscape(sub.ID)+"/ai-review", nil, nil, &raw)
	if err != nil {
		return aiRefusalHint(err)
	}
	var st aiReviewState
	if err := json.Unmarshal(raw, &st); err != nil {
		return unreachableErr("unexpected platform review answer: %s", err)
	}
	if c.json && !wait {
		return c.printJSON(raw)
	}
	if !c.json {
		if status == http.StatusOK && st.pending() {
			fmt.Fprintf(c.Stdout, "A platform review of %s is already %s.\n", sub.Tag, st.State)
		} else {
			fmt.Fprintf(c.Stdout, "Requested a platform review of %s of %s (%s).\n", sub.Tag, d.Name, st.State)
		}
		if st.Disclosure != nil && *st.Disclosure != "" {
			fmt.Fprintln(c.Stdout, *st.Disclosure)
		}
	}
	if !wait {
		return nil
	}
	return c.waitAIReview(s, d, sub, dir, timeout)
}

// waitAIReview long-polls the platform review state of sub until it is done or failed or timeout
// has passed (0: no limit), showing progress on stderr, then reports it (Decision 3). dir is the
// attempt's clone ("" when not cloned here), where the review files go.
func (c *ctx) waitAIReview(s *session, d attemptDetail, sub submissionView, dir string, timeout time.Duration) error {
	raw, st, err := c.pollAIReview(s, sub, "", timeout)
	if err != nil {
		return err
	}
	return c.reportAIReview(s, d, sub, dir, raw, st)
}

// pollAIReview asks for the state of sub's platform review in rounds of at most 50 s (10 s while
// queued, so the start shows) until it is no longer queued or running or timeout has passed (0: no
// limit). known is the state already read ("" when none was). Without --json it shows
// "Review queued… / Review running… (12 s)" on stderr (review-on-submit Decision 4).
func (c *ctx) pollAIReview(s *session, sub submissionView, known string, timeout time.Duration) (json.RawMessage, aiReviewState, error) {
	start := time.Now()
	path := "/api/v1/submissions/" + url.PathEscape(sub.ID) + "/ai-review"
	var raw json.RawMessage
	var st aiReviewState
	p := c.newReviewProgress(start, known)
	defer p.stop()
	last := known
	for {
		round := reviewWaitRound
		if last == "queued" {
			round = reviewWaitQueued
		}
		if timeout > 0 {
			round = min(round, max(timeout-time.Since(start), time.Second))
		}
		secs := int((round + time.Second - 1) / time.Second)
		// The waiting request outlives the api client's 30 s: a copy of the client, per round.
		api := *s.api
		hc := http.Client{}
		if s.api.http != nil {
			hc = *s.api.http
		}
		hc.Timeout = time.Duration(secs)*time.Second + reviewWaitSlack
		api.http = &hc
		began := time.Now()
		if err := api.do(c.Ctx, http.MethodGet, path, url.Values{"wait": {strconv.Itoa(secs)}}, nil, &raw); err != nil {
			return nil, st, err
		}
		st = aiReviewState{}
		if err := json.Unmarshal(raw, &st); err != nil {
			return nil, st, unreachableErr("unexpected platform review answer: %s", err)
		}
		if !st.pending() || timeout > 0 && time.Since(start) >= timeout {
			break
		}
		last = st.State
		p.set(st.State)
		if time.Since(began) < time.Second { // a server that does not hold the request: do not spin
			select {
			case <-c.Ctx.Done():
				return nil, st, c.Ctx.Err()
			case <-time.After(time.Second):
			}
		}
	}
	return raw, st, nil
}

// reportAIReview prints the outcome of a wait: the review and its files when done, an error when
// failed or when there is none (with the state's reason), "not ready" while still pending.
func (c *ctx) reportAIReview(s *session, d attemptDetail, sub submissionView, dir string, raw json.RawMessage, st aiReviewState) error {
	switch st.State {
	case "done":
		return c.showDoneAIReview(s, d, sub, dir, raw, st)
	case "failed":
		// The awaited review is not there: exit 1 with the state's error code, as for kata check.
		code := "ai_review_failed"
		if st.Error != nil && st.Error.Code != "" {
			code = st.Error.Code
		}
		return failErr(code, "%s", st.failedText("The platform review of "+sub.Tag)).withHint("%s", st.failedNext())
	case "none":
		why := st.noReviewText()
		if st.Mode == "off" || st.Reason != nil && st.Reason.Code == "ai_off" {
			if why == "" {
				why = "platform reviews are not enabled on this instance"
			}
			return failErr("no_platform_review", "%s has no platform review: %s", sub.Tag, why).
				withHint("review it yourself against the kata's checks (katalog review post)")
		}
		if why != "" {
			e := failErr("no_platform_review", "%s has no platform review: %s", sub.Tag, why)
			if st.CanRequest {
				return e.withHint("request one with katalog review request --ai")
			}
			return e.withHint("review it yourself (katalog review post)")
		}
		return failErr("no_platform_review", "%s has no platform review; request one with katalog review request --ai", sub.Tag)
	}
	if c.json {
		out, err := withFields(raw, map[string]any{"reviewFiles": []string{}})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	fmt.Fprintf(c.Stdout, "The platform review of %s is not ready yet (%s). Run katalog review wait again, or check later with katalog status.\n", sub.Tag, st.State)
	return nil
}

// reviewProgress shows the waiting state on stderr: on a terminal one line rewritten every second,
// otherwise a line when the state changes and every 30 s. Nothing with --json.
type reviewProgress struct {
	c     *ctx
	start time.Time
	tty   bool
	mu    sync.Mutex
	state string
	done  chan struct{}
	shown bool
}

func (c *ctx) newReviewProgress(start time.Time, state string) *reviewProgress {
	p := &reviewProgress{c: c, start: start, tty: isTerminal(c.Stderr), state: state, done: make(chan struct{})}
	if c.json {
		return p
	}
	p.print()
	go func() {
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		for n := 1; ; n++ {
			select {
			case <-p.done:
				return
			case <-tick.C:
				if p.tty || n%30 == 0 {
					p.mu.Lock()
					p.print()
					p.mu.Unlock()
				}
			}
		}
	}()
	return p
}

// print writes the current line; the caller holds mu (or no goroutine runs yet).
func (p *reviewProgress) print() {
	label := "Waiting for the platform review…"
	switch p.state {
	case "queued":
		label = "Review queued…"
	case "running":
		label = "Review running…"
	}
	line := fmt.Sprintf("%s (%d s)", label, int(time.Since(p.start).Seconds()))
	if p.tty {
		fmt.Fprintf(p.c.Stderr, "\r\033[K%s", line)
	} else {
		fmt.Fprintln(p.c.Stderr, line)
	}
	p.shown = true
}

// set records a new state, printing it at once when it changed.
func (p *reviewProgress) set(state string) {
	if p.c.json {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if state != p.state {
		p.state = state
		p.print()
	}
}

func (p *reviewProgress) stop() {
	if p.c.json {
		return
	}
	close(p.done)
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.tty && p.shown {
		fmt.Fprintln(p.c.Stderr)
	}
}

// showDoneAIReview prints a finished platform review and writes its files. The review is taken
// from a fresh attempt detail (deciding flag, objective titles), else from the state.
func (c *ctx) showDoneAIReview(s *session, d attemptDetail, sub submissionView, dir string, raw json.RawMessage, st aiReviewState) error {
	d, sub, r, files := c.doneAIReview(s, d, sub, dir, st)
	if c.json {
		out, err := withFields(raw, map[string]any{"reviewFiles": files})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	c.printSubmissionHeader(d, sub)
	if r != nil {
		printPlatformReview(c.Stdout, *r)
	}
	c.printWritten(files)
	return nil
}

// doneAIReview reads the fresh attempt detail, picks the finished platform review and writes its
// files when the attempt is cloned at dir; it returns what it read and the written paths.
func (c *ctx) doneAIReview(s *session, d attemptDetail, sub submissionView, dir string, st aiReviewState) (attemptDetail, submissionView, *reviewView, []string) {
	var fresh attemptDetail
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/attempts/"+url.PathEscape(d.ID), nil, nil, &fresh); err == nil {
		d = fresh
		for _, x := range fresh.Submissions {
			if x.ID == sub.ID {
				sub = x
			}
		}
	}
	r := st.Review
	if r != nil {
		for i := range sub.Reviews {
			if sub.Reviews[i].ID == r.ID {
				r = &sub.Reviews[i]
			}
		}
	} else {
		r = newestPlatformReview(sub)
	}
	files := []string{}
	if r != nil && dir != "" {
		for _, p := range c.writeReviewFiles(dir, d, sub, r.raw, *r) {
			files = append(files, c.relPath(p))
		}
	}
	return d, sub, r, files
}

func (c *ctx) printSubmissionHeader(d attemptDetail, sub submissionView) {
	fmt.Fprintf(c.Stdout, "%s of %s (%s, %s)\n", sub.Tag, d.Name, short(sub.Commit), fmtTime(sub.SubmittedAt))
}

// printWritten names the Markdown review file among the written files.
func (c *ctx) printWritten(files []string) {
	md, js := "", false
	for _, f := range files {
		switch {
		case strings.HasSuffix(f, ".md"):
			md = f
		case strings.HasSuffix(f, ".json"):
			js = true
		}
	}
	switch {
	case md != "" && js:
		fmt.Fprintf(c.Stdout, "Written: %s (and .json)\n", md)
	case md != "":
		fmt.Fprintf(c.Stdout, "Written: %s\n", md)
	}
}

func runReviewWait(c *ctx, args []string) error {
	fs := newFlags(c, "review wait")
	subRef := fs.String("submission", "", "the submission's `number or id` (default: the latest)")
	timeout := fs.Duration("timeout", reviewWaitTimeout, "stop waiting after this `duration` (0 = until it ends)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	switch {
	case len(pos) > 1:
		return usageErr("review wait takes at most one attempt")
	case *timeout < 0:
		return usageErr("--timeout %s: want a duration of 0 or more", *timeout)
	}
	if err := checkSubmissionRef(*subRef); err != nil {
		return err
	}
	s, _, dir, d, err := c.reviewTarget(pos)
	if err != nil {
		return err
	}
	sub, err := pickSubmission(d, *subRef)
	if err != nil {
		return err
	}
	return c.waitAIReview(s, d, *sub, dir, *timeout)
}

// reviewTarget resolves [<attempt>] (else the attempt folder) and reads its detail.
func (c *ctx) reviewTarget(pos []string) (*session, attemptItem, string, attemptDetail, error) {
	ref := ""
	if len(pos) == 1 {
		ref = pos[0]
	}
	s, err := c.session(true)
	if err != nil {
		return nil, attemptItem{}, "", attemptDetail{}, err
	}
	a, dir, err := c.attemptArg(s, ref)
	if err != nil {
		return nil, a, "", attemptDetail{}, err
	}
	var d attemptDetail
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/attempts/"+url.PathEscape(a.ID), nil, nil, &d); err != nil {
		return nil, a, "", d, err
	}
	return s, a, dir, d, nil
}

func runReviewShow(c *ctx, args []string) error {
	fs := newFlags(c, "review show")
	subRef := fs.String("submission", "", "the submission's `number or id` (default: the latest)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 1 {
		return usageErr("review show takes at most one attempt")
	}
	if err := checkSubmissionRef(*subRef); err != nil {
		return err
	}
	s, _, dir, d, err := c.reviewTarget(pos)
	if err != nil {
		return err
	}
	sub, err := pickSubmission(d, *subRef)
	if err != nil {
		return err
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/submissions/"+url.PathEscape(sub.ID)+"/ai-review", url.Values{"wait": {"0"}}, nil, &raw); err != nil {
		return err
	}
	var st aiReviewState
	if err := json.Unmarshal(raw, &st); err != nil {
		return unreachableErr("unexpected platform review answer: %s", err)
	}
	platform := newestPlatformReview(*sub)
	files := []string{}
	if platform != nil && dir != "" {
		for _, p := range c.writeReviewFiles(dir, d, *sub, platform.raw, *platform) {
			files = append(files, c.relPath(p))
		}
	}
	if c.json {
		reviews := make([]json.RawMessage, 0, len(sub.Reviews))
		for _, r := range sub.Reviews {
			reviews = append(reviews, r.raw)
		}
		out, err := withFields(raw, map[string]any{"reviews": reviews, "reviewFiles": files})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	w := c.Stdout
	c.printSubmissionHeader(d, *sub)
	if len(sub.Reviews) == 0 {
		fmt.Fprintln(w, "No reviews yet.")
	}
	for _, r := range sub.Reviews {
		if r.ReviewerKind == "server_ai" && r.Details != nil {
			printPlatformReview(w, r)
		} else {
			fmt.Fprintln(w, reviewLine(r))
		}
	}
	switch {
	case st.pending():
		fmt.Fprintf(w, "Platform review %s. Wait for it: katalog review wait\n", st.State)
	case st.State == "failed" && st.Error != nil:
		fmt.Fprintf(w, "Platform review failed: %s\n", st.Error.Message)
	case st.State == "none" && platform == nil && st.CanRequest:
		fmt.Fprintln(w, "No platform review yet; request one: katalog review request --ai --wait")
	}
	c.printWritten(files)
	return nil
}

func trustLabel(trust string) string { return strings.ReplaceAll(trust, "_", "-") }

// reviewLine is the one-line form of a review: "AI review (ai, self-reported): passed, 3 of 3 objectives met".
func reviewLine(r reviewView) string {
	kind := map[string]string{"ai": "AI review", "human": "Human review", "server_ai": "Platform review"}[r.ReviewerKind]
	if kind == "" {
		kind = "Review"
	}
	line := fmt.Sprintf("%s (%s, %s): %s, %d of %d objectives met", kind, r.ReviewerKind, trustLabel(r.Trust), r.Verdict, r.Met, r.Total)
	if r.Deciding {
		line += ", deciding"
	}
	return line
}

// oneLine joins model text into one line for terminal output.
func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// printPlatformReview is Decision 4's block: verdict, model, summary, objectives (unmet ones with
// every check), recommendations, low confidence and input notes.
func printPlatformReview(w io.Writer, r reviewView) {
	fmt.Fprintln(w, reviewLine(r))
	d := r.Details
	if d == nil {
		d = &reviewDetails{}
	}
	meta := []string{}
	if d.ModelLabel != "" {
		meta = append(meta, d.ModelLabel)
	}
	if d.Confidence != "" {
		meta = append(meta, "confidence "+d.Confidence)
	}
	if e := d.Escalation.text(); e != "" {
		meta = append(meta, e)
	}
	meta = append(meta, fmtTime(r.CreatedAt))
	fmt.Fprintf(w, "  %s\n", strings.Join(meta, " · "))
	if d.Notice != nil && strings.TrimSpace(*d.Notice) != "" {
		fmt.Fprintf(w, "  Notice from the platform: %s\n", oneLine(*d.Notice))
	}
	for _, line := range strings.Split(strings.TrimSpace(r.Summary), "\n") {
		if strings.TrimSpace(line) != "" {
			fmt.Fprintf(w, "  %s\n", strings.TrimSpace(line))
		}
	}
	for _, o := range d.Objectives {
		mark := map[bool]string{true: "[x]", false: "[ ]"}[o.Met]
		fmt.Fprintf(w, "  %s %s\n", mark, o.ID)
		if o.Met {
			continue
		}
		for _, ch := range o.Checks {
			cm := map[bool]string{true: "[x]", false: "[ ]"}[ch.Satisfied]
			valid, invalid := splitEvidence(ch.Evidence)
			text := oneLine(ch.Reasoning)
			if ch.Claimed && !ch.Satisfied && len(invalid) > 0 {
				why := "not part of the input"
				if d.sentInFull(invalid[0].Path) {
					why = "outside the file"
				}
				text = "claimed, but the evidence was " + why
			}
			ev := []string{}
			for _, e := range valid {
				ev = append(ev, evidenceText(e))
			}
			for _, e := range invalid {
				ev = append(ev, evidenceText(e)+" (rejected)")
			}
			line := fmt.Sprintf("      %s #%d  %s", cm, ch.Index, text)
			if len(ev) > 0 {
				line += "  " + strings.Join(ev, ", ")
			}
			fmt.Fprintln(w, line)
		}
	}
	if len(d.Recommendations) > 0 {
		fmt.Fprintln(w, "  Recommendations:")
		pw, ow, lw := 0, 0, 0
		locs := make([]string, len(d.Recommendations))
		for i, rec := range d.Recommendations {
			if rec.Path != nil {
				locs[i] = pathLines(*rec.Path, rec.Lines)
			}
			pw, ow, lw = max(pw, len(rec.Priority)), max(ow, len(rec.Objective)), max(lw, len(locs[i]))
		}
		for i, rec := range d.Recommendations {
			line := fmt.Sprintf("    %d. %-*s  %-*s  ", i+1, pw, rec.Priority, ow, rec.Objective)
			if lw > 0 {
				line += fmt.Sprintf("%-*s  ", lw, locs[i])
			}
			fmt.Fprintln(w, line+oneLine(rec.Hint))
		}
	}
	if d.Confidence == "low" {
		fmt.Fprintln(w, "  The reviewer was not sure about some checks; a human review can settle them (katalog review request).")
	}
	var omitted []string
	for _, f := range d.Input.Files {
		if f.Sent == "omitted" {
			omitted = append(omitted, f.Path)
		}
	}
	if len(omitted) > 0 {
		fmt.Fprintf(w, "  Not sent (input limit): %s\n", strings.Join(omitted, ", "))
	}
}
