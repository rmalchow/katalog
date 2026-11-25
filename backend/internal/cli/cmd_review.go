package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

func init() {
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
