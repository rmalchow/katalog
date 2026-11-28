package aireview

import (
	"fmt"
	"path"
	"sort"
	"strings"
)

// ObjectiveResult is one objective of the stored review's regular results.
type ObjectiveResult struct {
	ID      string
	Met     bool
	Comment string
}

// Result is the small summary stored as ai_jobs.result.
type Result struct {
	Verdict    string   `json:"verdict"`
	Met        int      `json:"met"`
	Total      int      `json:"total"`
	Confidence string   `json:"confidence"`
	Flags      []string `json:"flags"`
}

// Derived is the review the server derives from a validated answer (design Decision 11). Details
// lacks the job and model fields, which the shell fills in.
type Derived struct {
	Verdict    string // passed | needs_work
	Met, Total int
	Objectives []ObjectiveResult // sorted by id
	Summary    string            // the model's summary, prefixed with the notice on injection
	Details    Details
	Result     Result
}

// noticeInjection is the notice of a review with a possible_prompt_injection flag.
const noticeInjection = "The platform reviewer found text in the submission addressed to reviewers%s. The verdict is needs work regardless of the checks; remove that text and submit again, or ask for a human review."

// Derive turns a validated answer for in into the stored review: a check counts as satisfied only
// when claimed with at least one valid evidence; an objective is met when all its checks count;
// the verdict is passed exactly when every objective is met, and needs_work with nothing met when
// the model flagged a possible prompt injection. Confidence is copied and never changes the verdict.
func Derive(a Answer, in *Input) Derived {
	byID := map[string]AnswerObjective{}
	for _, o := range a.Objectives {
		byID[o.ID] = o
	}
	var serverFlags []Flag
	d := Derived{Total: len(in.Objectives)}
	det := Details{Version: DetailsVersion, PromptVersion: PromptVersion, Confidence: a.Confidence,
		Objectives: []DetailObjective{}, Recommendations: []Recommendation{}, Flags: []Flag{}, Input: in.Info}

	injection := false
	var where []string
	for _, f := range a.Flags {
		det.Flags = append(det.Flags, Flag{Kind: f.Kind, Source: SourceModel, Path: f.Path, Lines: f.Lines, Note: f.Note})
		if f.Kind == FlagInjection {
			injection = true
			if loc := location(f.Path, f.Lines); loc != "" {
				where = append(where, loc)
			}
		}
	}

	for _, o := range in.Objectives {
		ao := byID[o.ID]
		checks := map[int]AnswerCheck{}
		for _, c := range ao.Checks {
			checks[c.Index] = c
		}
		do := DetailObjective{ID: o.ID, Comment: ao.Comment, Met: true, Checks: []Check{}}
		for i, text := range o.Checks {
			ac := checks[i]
			ref := fmt.Sprintf("%s#%d", o.ID, i)
			c := Check{Index: i, Ref: ref, Text: text, Claimed: ac.Satisfied, Reasoning: ac.Reasoning, Evidence: []Evidence{}}
			anyValid := false
			var firstBad *Evidence
			badWhy := ""
			for _, e := range ac.Evidence {
				ok, why := in.evidenceValid(e)
				ev := Evidence{Path: e.Path, Lines: e.Lines, Valid: ok}
				c.Evidence = append(c.Evidence, ev)
				if ok {
					anyValid = true
				} else if firstBad == nil {
					firstBad, badWhy = &ev, why
				}
			}
			c.Satisfied = c.Claimed && anyValid
			if c.Claimed && !anyValid {
				f := Flag{Kind: FlagEvidenceRejected, Source: SourceServer,
					Note: ref + ": no evidence was given; the check counts as not satisfied."}
				if firstBad != nil {
					p, l := firstBad.Path, firstBad.Lines
					f.Path, f.Lines = &p, &l
					f.Note = ref + ": " + badWhy + "; the check counts as not satisfied."
				}
				serverFlags = append(serverFlags, f)
			}
			if !c.Satisfied {
				do.Met = false
			}
			do.Checks = append(do.Checks, c)
		}
		if injection {
			do.Met = false
		}
		if do.Met {
			d.Met++
		}
		det.Objectives = append(det.Objectives, do)
		d.Objectives = append(d.Objectives, ObjectiveResult{ID: o.ID, Met: do.Met, Comment: ao.Comment})
	}
	sort.Slice(d.Objectives, func(i, j int) bool { return d.Objectives[i].ID < d.Objectives[j].ID })

	d.Verdict = "needs_work"
	if !injection && d.Met == d.Total {
		d.Verdict = "passed"
	}
	d.Summary = a.Summary
	if injection {
		loc := ""
		if len(where) > 0 {
			loc = " (" + strings.Join(where, ", ") + ")"
		}
		n := fmt.Sprintf(noticeInjection, loc)
		det.Notice = &n
		d.Summary = n + "\n\n" + a.Summary
	}

	for _, p := range []string{"high", "medium", "low"} {
		for _, r := range a.Recommendations {
			if r.Priority == p {
				det.Recommendations = append(det.Recommendations, Recommendation{Objective: r.Objective,
					Priority: r.Priority, Hint: r.Hint, Path: r.Path, Lines: r.Lines})
			}
		}
	}

	if in.Truncated {
		serverFlags = append(serverFlags, Flag{Kind: FlagInputTruncated, Source: SourceServer,
			Note: "Not everything fitted the input limit; left out: " + strings.Join(in.Omitted, ", ") + "."})
	}
	if len(in.Info.Invisible) > 0 {
		seen := map[string]bool{}
		var paths []string
		for _, f := range in.Info.Invisible {
			if !seen[f.Path] {
				seen[f.Path] = true
				paths = append(paths, f.Path)
			}
		}
		serverFlags = append(serverFlags, Flag{Kind: FlagInvisibleRemoved, Source: SourceServer,
			Note: "Invisible characters were removed before the review from: " + strings.Join(paths, ", ") + "."})
	}
	det.Flags = append(det.Flags, serverFlags...)
	d.Details = det

	kinds := []string{}
	seenKind := map[string]bool{}
	for _, f := range det.Flags {
		if !seenKind[f.Kind] {
			seenKind[f.Kind] = true
			kinds = append(kinds, f.Kind)
		}
	}
	d.Result = Result{Verdict: d.Verdict, Met: d.Met, Total: d.Total, Confidence: a.Confidence, Flags: kinds}
	return d
}

// evidenceValid: the path was sent in full and the lines lie within it; else why not.
func (in *Input) evidenceValid(e AnswerEvidence) (bool, string) {
	p := strings.TrimPrefix(path.Clean(strings.TrimPrefix(e.Path, "./")), "/")
	n, ok := in.Full[p]
	if !ok {
		return false, "the cited file was not part of the input"
	}
	start, end, okLines := ParseLines(e.Lines)
	if !okLines {
		return false, fmt.Sprintf("%q is not a line range", e.Lines)
	}
	if start > n || end > n {
		return false, fmt.Sprintf("lines %s are past the end of %s (%d lines)", e.Lines, p, n)
	}
	return true, ""
}

// location renders a flag's place as "pool.go line 3" or "pool.go lines 3-5".
func location(p, lines *string) string {
	switch {
	case p == nil || *p == "":
		return ""
	case lines == nil || *lines == "":
		return *p
	case strings.Contains(*lines, "-"):
		return *p + " lines " + *lines
	}
	return *p + " line " + *lines
}
