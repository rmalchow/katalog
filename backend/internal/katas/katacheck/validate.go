package katacheck

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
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

// Limits of Validate (Decision 6), in characters or entries.
const (
	MaxSummary        = 1000
	MaxMessage        = 400
	MaxRecommendation = 400
	MaxFindings       = 30
	maxFenceLines     = 3
)

// Validate returns the repairable violations of raw, as readable lines for the one repair call; nil
// when the answer is usable. Paths, lines and refs that do not fit are not violations: Derive drops
// them.
func Validate(raw []byte) []string {
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return []string{fmt.Sprintf("the answer is not a kata check object: %v", err)}
	}
	return ValidateAnswer(a)
}

// ValidateAnswer is Validate on a decoded answer.
func ValidateAnswer(a Answer) []string {
	var v []string
	add := func(format string, args ...any) { v = append(v, fmt.Sprintf(format, args...)) }
	summary := SanitizeSummary(a.Summary)
	n := utf8.RuneCountInString(summary)
	switch {
	case summary == "":
		add("summary: must not be empty")
	case n > MaxSummary:
		add("summary: %d characters (at most %d)", n, MaxSummary)
	}
	if l := longestFence(summary); l > maxFenceLines {
		add("summary: fenced code block of %d lines (at most %d)", l, maxFenceLines)
	}
	if frag := jsonFragment.FindString(summary); frag != "" {
		add("summary: contains JSON (%q); write the summary as plain prose", frag)
	}
	switch a.Confidence {
	case "low", "medium", "high":
	default:
		add("confidence: %q is not low, medium or high", a.Confidence)
	}
	if len(a.Findings) > MaxFindings {
		add("findings: %d entries (at most %d)", len(a.Findings), MaxFindings)
	}
	for i, f := range a.Findings {
		field := fmt.Sprintf("findings[%d]", i)
		if !slices.Contains(Categories, f.Category) {
			add("%s.category: %q is not one of %s", field, f.Category, strings.Join(Categories, ", "))
		}
		if !slices.Contains(Severities, f.Severity) {
			add("%s.severity: %q is not info, advice or flag", field, f.Severity)
		}
		if f.Severity == SeverityFlag && slices.Contains(Categories, f.Category) && !slices.Contains(FlagCategories, f.Category) {
			add("%s: severity flag is only allowed for categories %s", field, strings.Join(FlagCategories, ", "))
		}
		// A kind that does not fit the category is no violation: Derive drops it.
		if f.Kind != nil && !slices.Contains(Kinds, *f.Kind) {
			add("%s.kind: %q is not one of %s", field, *f.Kind, strings.Join(Kinds, ", "))
		}
		m := utf8.RuneCountInString(f.Message)
		switch {
		case strings.TrimSpace(f.Message) == "":
			add("%s.message: must not be empty", field)
		case m > MaxMessage:
			add("%s.message: %d characters (at most %d)", field, m, MaxMessage)
		}
		if l := longestFence(f.Message); l > maxFenceLines {
			add("%s.message: fenced code block of %d lines (at most %d)", field, l, maxFenceLines)
		}
		switch {
		case f.Recommendation == nil || strings.TrimSpace(*f.Recommendation) == "":
			// An info finding without a recommendation is no violation: Derive drops it.
			if f.Severity == SeverityAdvice || f.Severity == SeverityFlag {
				add("%s: severity %s needs a recommendation", field, f.Severity)
			}
		default:
			if r := utf8.RuneCountInString(*f.Recommendation); r > MaxRecommendation {
				add("%s.recommendation: %d characters (at most %d)", field, r, MaxRecommendation)
			}
			if l := longestFence(*f.Recommendation); l > maxFenceLines {
				add("%s.recommendation: fenced code block of %d lines (at most %d)", field, l, maxFenceLines)
			}
		}
	}
	return v
}

// longestFence returns the number of content lines of the longest fenced code block (``` or ~~~,
// indented at most 3 spaces) in s; an unclosed block runs to the end.
func longestFence(s string) int {
	longest, n := 0, -1
	marker := ""
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimLeft(line, " ")
		indented := len(line)-len(t) > 3
		if n < 0 {
			if !indented && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
				marker, n = t[:3], 0
			}
			continue
		}
		if !indented && strings.HasPrefix(t, marker) && strings.TrimSpace(strings.TrimLeft(t, marker[:1])) == "" {
			longest, n = max(longest, n), -1
			continue
		}
		n++
	}
	return max(longest, n)
}
