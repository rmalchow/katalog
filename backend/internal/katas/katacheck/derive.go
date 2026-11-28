package katacheck

import (
	"slices"
	"sort"
)

// Outcomes of a check.
const (
	OutcomeOK      = "ok"
	OutcomeAdvice  = "advice"
	OutcomeFlagged = "flagged"
)

// Counts are the findings per severity.
type Counts struct {
	Flag   int `json:"flag"`
	Advice int `json:"advice"`
	Info   int `json:"info"`
}

// Derived is what the server makes of an answer (Decision 6).
type Derived struct {
	Findings   []Finding
	Outcome    string
	Summary    string
	Confidence string
	Counts     Counts
}

// Escalation says that the stored answer was made by the escalation model after a first answer of
// low confidence (review-escalation design.md Decision 7).
type Escalation struct {
	FromModel      string `json:"fromModel"`      // requested model of the first answer
	FromConfidence string `json:"fromConfidence"` // its confidence
	Model          string `json:"model"`          // the escalation model, as configured
}

// Details is the details column of a kata_checks row.
type Details struct {
	Model      string      `json:"model"`
	ModelLabel string      `json:"modelLabel"`
	Confidence string      `json:"confidence"`
	Escalation *Escalation `json:"escalation"` // nil unless the answer replaced a low-confidence one
	Batch      bool        `json:"batch"`
	Input      InputInfo   `json:"input"`
}

var severityRank = map[string]int{SeverityFlag: 0, SeverityAdvice: 1, SeverityInfo: 2}

// Derive merges the pre-check findings and the model's findings and derives the outcome: a path not
// sent in full, a line outside its file (or without a path), an unknown ref and a kind that does not
// fit the category are dropped from the finding; an info finding whose recommendation asks for no
// change is dropped whole; the summary loses leaked JSON punctuation; findings are sorted flag,
// advice, info, then pre-checks before the model, then path and line; the outcome is flagged with any
// flag, advice with any advice, else ok.
func Derive(a Answer, in *Input) Derived {
	out := Derived{Summary: SanitizeSummary(a.Summary), Confidence: a.Confidence, Findings: append([]Finding{}, in.Prechecks...)}
	for _, f := range a.Findings {
		if f.Severity == SeverityInfo && NoOpRecommendation(f.Recommendation) {
			continue // "No change needed": noise for the author (kata-check-quality-gate design.md Decision 6)
		}
		mf := Finding{Source: SourceModel, Category: f.Category, Severity: f.Severity, Message: f.Message,
			Recommendation: f.Recommendation}
		if f.Kind != nil && kindFits(f.Category, f.Severity, *f.Kind) {
			mf.Rule = strp(*f.Kind)
		}
		if f.Path != nil {
			if lines, ok := in.Full[*f.Path]; ok {
				mf.Path = strp(*f.Path)
				if f.Line != nil && *f.Line >= 1 && *f.Line <= lines {
					mf.Line = intp(*f.Line)
				}
			}
		}
		if f.Ref != nil && slices.Contains(in.Refs, *f.Ref) {
			mf.Ref = strp(*f.Ref)
		}
		out.Findings = append(out.Findings, mf)
	}
	Sort(out.Findings)
	out.Counts = Count(out.Findings)
	out.Outcome = Outcome(out.Counts)
	return out
}

// kindFits: safety kinds belong to safety findings, quality kinds to quality flags.
func kindFits(category, severity, kind string) bool {
	if category == CategorySafety {
		return slices.Contains(SafetyKinds, kind)
	}
	return severity == SeverityFlag && slices.Contains(FlagCategories, category) && slices.Contains(QualityKinds, kind)
}

// Count counts findings per severity.
func Count(fs []Finding) Counts {
	var c Counts
	for _, f := range fs {
		switch f.Severity {
		case SeverityFlag:
			c.Flag++
		case SeverityAdvice:
			c.Advice++
		default:
			c.Info++
		}
	}
	return c
}

// Outcome is flagged with any flag, advice with any advice, else ok.
func Outcome(c Counts) string {
	switch {
	case c.Flag > 0:
		return OutcomeFlagged
	case c.Advice > 0:
		return OutcomeAdvice
	}
	return OutcomeOK
}

// Sort orders findings by severity, source (pre-checks first), path and line, stably.
func Sort(fs []Finding) {
	deref := func(p *string) string {
		if p == nil {
			return ""
		}
		return *p
	}
	line := func(p *int) int {
		if p == nil {
			return 0
		}
		return *p
	}
	sort.SliceStable(fs, func(i, j int) bool {
		a, b := fs[i], fs[j]
		if severityRank[a.Severity] != severityRank[b.Severity] {
			return severityRank[a.Severity] < severityRank[b.Severity]
		}
		if a.Source != b.Source {
			return a.Source == SourcePrecheck
		}
		if deref(a.Path) != deref(b.Path) {
			return deref(a.Path) < deref(b.Path)
		}
		return line(a.Line) < line(b.Line)
	})
}
