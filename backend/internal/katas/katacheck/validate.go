package katacheck

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/tidy"
)

// Answer is the model's answer as the schema describes it.
type Answer struct {
	Summary    string          `json:"summary"`
	Confidence string          `json:"confidence"` // low | medium | high
	Findings   []AnswerFinding `json:"findings"`
}

// AnswerFinding is one finding of the model.
type AnswerFinding struct {
	Category       string  `json:"category"`
	Severity       string  `json:"severity"`
	Kind           *string `json:"kind"`
	Path           *string `json:"path"`
	Line           *int    `json:"line"`
	Ref            *string `json:"ref"`
	Message        string  `json:"message"`
	Recommendation *string `json:"recommendation"`
}

// Limits of an answer (Decision 6), in characters or entries; Normalize holds an answer to them.
const (
	MaxSummary        = 1000
	MaxMessage        = 400
	MaxRecommendation = 400
	MaxFindings       = 30
	maxFenceLines     = 3
)

// Validate returns the violations of raw that the server cannot normalise, as readable lines for the
// one repair call; nil when the answer is usable (ai-answer-tolerance design.md Decision 2). It
// expects a normalised answer (Normalize): lengths, fenced code, the summary, a flag outside the flag
// categories, a kind that does not fit and a missing recommendation are Normalize's business, and
// paths, lines and refs that do not fit are dropped by Derive.
func Validate(raw []byte) []string {
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return []string{fmt.Sprintf("the answer is not a kata check object: %v", err)}
	}
	return ValidateAnswer(a)
}

// ValidateAnswer is Validate on a decoded answer: only what no normalisation can decide is a
// violation, an unknown category or severity, and a flag without a message.
func ValidateAnswer(a Answer) []string {
	var v []string
	add := func(format string, args ...any) { v = append(v, fmt.Sprintf(format, args...)) }
	for i, f := range a.Findings {
		field := fmt.Sprintf("findings[%d]", i)
		if !slices.Contains(Categories, f.Category) {
			add("%s.category: %q is not one of %s", field, f.Category, strings.Join(Categories, ", "))
		}
		if !slices.Contains(Severities, f.Severity) {
			add("%s.severity: %q is not info, advice or flag", field, f.Severity)
		}
		if strings.TrimSpace(f.Message) == "" {
			add("%s.message: must not be empty", field)
		}
	}
	return v
}

// Normalize is the request's Normalize hook: raw decoded, NormalizeAnswer, encoded again; nil when raw
// is not a kata check object.
func Normalize(raw []byte) []byte {
	var a Answer
	if json.Unmarshal(raw, &a) != nil {
		return nil
	}
	b, err := json.Marshal(NormalizeAnswer(a))
	if err != nil {
		return nil
	}
	return b
}

// NormalizeAnswer makes usable what the server can (ai-answer-tolerance design.md Decision 2):
// category, severity and confidence trimmed and lower-cased, an unknown confidence low; a finding
// without a message takes its recommendation as message and is dropped without either, unless it is a
// flag (Validate rejects that); a flag outside the flag categories becomes advice; a kind that does
// not fit the category and severity is cleared; an empty recommendation is null; message,
// recommendation and summary are shortened and their fenced code cut to 3 lines; findings beyond 30
// are dropped after sorting by severity; JSON left in the summary is cut away, and an empty summary is
// derived from the findings; an unjudgeable_check flag about running commands becomes advice without
// its kind (commandClaimFlag).
func NormalizeAnswer(a Answer) Answer {
	out := Answer{Confidence: strings.ToLower(strings.TrimSpace(a.Confidence)), Findings: []AnswerFinding{}}
	if !slices.Contains([]string{"low", "medium", "high"}, out.Confidence) {
		out.Confidence = "low"
	}
	for _, f := range a.Findings {
		f.Category = strings.ToLower(strings.TrimSpace(f.Category))
		f.Severity = strings.ToLower(strings.TrimSpace(f.Severity))
		if f.Recommendation != nil {
			r := tidy.Text(*f.Recommendation, MaxRecommendation, maxFenceLines)
			f.Recommendation = &r
			if r == "" {
				f.Recommendation = nil
			}
		}
		f.Message = tidy.Text(f.Message, MaxMessage, maxFenceLines)
		if f.Message == "" && f.Recommendation != nil {
			f.Message = *f.Recommendation
		}
		if f.Message == "" && f.Severity != SeverityFlag {
			continue
		}
		if f.Severity == SeverityFlag && slices.Contains(Categories, f.Category) && !slices.Contains(FlagCategories, f.Category) {
			f.Severity = SeverityAdvice
		}
		if commandClaimFlag(f) {
			f.Severity, f.Kind = SeverityAdvice, nil
		}
		if f.Kind != nil && !kindFits(f.Category, f.Severity, strings.TrimSpace(*f.Kind)) {
			f.Kind = nil
		} else if f.Kind != nil {
			k := strings.TrimSpace(*f.Kind)
			f.Kind = &k
		}
		out.Findings = append(out.Findings, f)
	}
	if len(out.Findings) > MaxFindings {
		sort.SliceStable(out.Findings, func(i, j int) bool {
			return severityRank[out.Findings[i].Severity] < severityRank[out.Findings[j].Severity]
		})
		out.Findings = out.Findings[:MaxFindings]
	}
	summary := SanitizeSummary(a.Summary)
	if loc := jsonFragment.FindStringIndex(summary); loc != nil {
		summary = SanitizeSummary(summary[:loc[0]])
		if j := strings.LastIndexAny(summary, ".!?"); j >= 0 {
			summary = summary[:j+1]
		}
	}
	out.Summary = tidy.Text(summary, MaxSummary, maxFenceLines)
	if out.Summary == "" {
		out.Summary = DerivedSummary(out.Findings)
	}
	return out
}

// DerivedSummary is the summary the server writes when the model gave none: the number of findings per
// severity and the most important finding's message.
func DerivedSummary(fs []AnswerFinding) string {
	if len(fs) == 0 {
		return "The check found no problems."
	}
	var c Counts
	top := fs[0]
	for _, f := range fs {
		switch f.Severity {
		case SeverityFlag:
			c.Flag++
		case SeverityAdvice:
			c.Advice++
		default:
			c.Info++
		}
		if severityRank[f.Severity] < severityRank[top.Severity] {
			top = f
		}
	}
	var parts []string
	for _, p := range []struct {
		n    int
		name string
	}{{c.Flag, "flag"}, {c.Advice, "advice"}, {c.Info, "info"}} {
		if p.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", p.n, p.name))
		}
	}
	noun := "findings"
	if len(fs) == 1 {
		noun = "finding"
	}
	s := fmt.Sprintf("The check found %d %s (%s). Most important: %s", len(fs), noun, strings.Join(parts, ", "), top.Message)
	return tidy.Shorten(s, MaxSummary)
}

// commandWords and invisibleWords decide commandClaimFlag (kata-check-command-claims design.md
// Decision 2): words about running something, and words for evidence a platform reviewer never sees or
// for a trait of the learner that no file shows.
var (
	commandWords   = regexp.MustCompile(`(?i)\b(tests?|testing|vet|lint(er|ers|s|ing)?|builds?|building|compil(e|es|ed|ing)|runs?|ran|running|execut(e|es|ed|ing)|commands?|output|pass(es|ed|ing)?|check\.sh|clusters?|kubectl|k3d|mvn|maven|gradle|pytest|npm|cargo)\b`)
	invisibleWords = regexp.MustCompile(`(?i)(questionnaire|\bchat|conversation|commit message|message bod|\bci\b|pipeline|dashboard|\blinks?\b|\burls?\b|screenshot|enjoy|understand|understood|\bfeel|\bfelt\b|\blearn(ed|t)\b|opinion|interview|survey)`)
)

// commandClaimFlag reports whether f is an unjudgeable_check flag that is only about running commands,
// tests, builds, linters or clusters: its message and recommendation speak of running something and name
// no evidence the reviewer never sees and no trait of the learner. A platform review judges such a check
// in good faith (platform-reviews "Claims only the learner can know"), so it must not hold a version.
func commandClaimFlag(f AnswerFinding) bool {
	if f.Severity != SeverityFlag || f.Category != CategoryCheckability || f.Kind == nil ||
		strings.TrimSpace(*f.Kind) != KindUnjudgeableCheck {
		return false
	}
	text := f.Message
	if f.Recommendation != nil {
		text += " " + *f.Recommendation
	}
	return commandWords.MatchString(text) && !invisibleWords.MatchString(text)
}
