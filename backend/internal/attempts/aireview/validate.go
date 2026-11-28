package aireview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Answer is the model's answer as the schema describes it.
type Answer struct {
	Objectives      []AnswerObjective      `json:"objectives"`
	Summary         string                 `json:"summary"`
	Recommendations []AnswerRecommendation `json:"recommendations"`
	Confidence      string                 `json:"confidence"`
	Flags           []AnswerFlag           `json:"flags"`
}

type AnswerObjective struct {
	ID      string        `json:"id"`
	Checks  []AnswerCheck `json:"checks"`
	Comment string        `json:"comment"`
}

type AnswerCheck struct {
	Index     int              `json:"index"`
	Satisfied bool             `json:"satisfied"`
	Reasoning string           `json:"reasoning"`
	Evidence  []AnswerEvidence `json:"evidence"`
}

type AnswerEvidence struct {
	Path  string `json:"path"`
	Lines string `json:"lines"`
}

type AnswerRecommendation struct {
	Objective string  `json:"objective"`
	Priority  string  `json:"priority"`
	Hint      string  `json:"hint"`
	Path      *string `json:"path"`
	Lines     *string `json:"lines"`
}

type AnswerFlag struct {
	Kind  string  `json:"kind"`
	Path  *string `json:"path"`
	Lines *string `json:"lines"`
	Note  string  `json:"note"`
}

// Limits of Validate (design Decision 10), in characters or entries.
const (
	maxSummary         = 1500
	maxComment         = 600
	maxReasoning       = 600
	maxHint            = 400
	maxNote            = 300
	maxPath            = 300
	maxRecommendations = 8
	maxFlags           = 10
	maxEvidence        = 5
	maxFenceLines      = 3
)

var linesRe = regexp.MustCompile(`^([1-9][0-9]{0,5})(?:-([1-9][0-9]{0,5}))?$`)

// ParseLines parses "41-52" or "41" into a 1-based inclusive range; ok is false for anything else
// or a range whose start lies after its end.
func ParseLines(s string) (start, end int, ok bool) {
	m := linesRe.FindStringSubmatch(s)
	if m == nil {
		return 0, 0, false
	}
	start, _ = strconv.Atoi(m[1])
	end = start
	if m[2] != "" {
		end, _ = strconv.Atoi(m[2])
	}
	return start, end, start <= end
}

// Validate returns the consistency violations of raw for the version's objectives, as readable
// lines for A1's one repair call; nil when the answer is usable.
func Validate(raw []byte, objectives []Objective) []string {
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return []string{fmt.Sprintf("the answer is not a review object: %v", err)}
	}
	return ValidateAnswer(a, objectives)
}

// ValidateAnswer is Validate on a decoded answer.
func ValidateAnswer(a Answer, objectives []Objective) []string {
	var v []string
	add := func(format string, args ...any) { v = append(v, fmt.Sprintf(format, args...)) }
	length := func(field, s string, minLen, maxLen int) {
		n := utf8.RuneCountInString(s)
		if minLen > 0 && strings.TrimSpace(s) == "" {
			add("%s: must not be empty", field)
		} else if n > maxLen {
			add("%s: %d characters (at most %d)", field, n, maxLen)
		}
	}
	fences := func(field, s string) {
		if n := longestFence(s); n > maxFenceLines {
			add("%s: fenced code block of %d lines (at most %d)", field, n, maxFenceLines)
		}
	}
	lines := func(field string, s string) {
		if _, _, ok := ParseLines(s); !ok {
			add("%s: %q is not a line number or range like \"41\" or \"41-52\" with start <= end", field, s)
		}
	}
	known := map[string]Objective{}
	for _, o := range objectives {
		known[o.ID] = o
	}
	seen := map[string]bool{}
	for i, o := range a.Objectives {
		def, ok := known[o.ID]
		switch {
		case !ok:
			add("objectives[%d]: unknown objective %q", i, o.ID)
			continue
		case seen[o.ID]:
			add("objective %q: listed twice", o.ID)
			continue
		}
		seen[o.ID] = true
		length(fmt.Sprintf("objective %q: comment", o.ID), o.Comment, 0, maxComment)
		fences(fmt.Sprintf("objective %q: comment", o.ID), o.Comment)
		idx := map[int]bool{}
		for _, c := range o.Checks {
			field := fmt.Sprintf("objective %q: check %d", o.ID, c.Index)
			switch {
			case c.Index < 0 || c.Index >= len(def.Checks):
				add("objective %q: check index %d does not exist (indices 0 to %d)", o.ID, c.Index, len(def.Checks)-1)
				continue
			case idx[c.Index]:
				add("objective %q: check index %d listed twice", o.ID, c.Index)
				continue
			}
			idx[c.Index] = true
			length(field+": reasoning", c.Reasoning, 1, maxReasoning)
			fences(field+": reasoning", c.Reasoning)
			if len(c.Evidence) > maxEvidence {
				add("%s: %d evidence entries (at most %d)", field, len(c.Evidence), maxEvidence)
			}
			for j, e := range c.Evidence {
				length(fmt.Sprintf("%s: evidence[%d].path", field, j), e.Path, 1, maxPath)
				lines(fmt.Sprintf("%s: evidence[%d].lines", field, j), e.Lines)
			}
		}
		for i := range def.Checks {
			if !idx[i] {
				add("objective %q: missing check index %d", o.ID, i)
			}
		}
	}
	for _, o := range objectives {
		if !seen[o.ID] {
			add("objective %q: missing", o.ID)
		}
	}
	length("summary", a.Summary, 1, maxSummary)
	fences("summary", a.Summary)
	switch a.Confidence {
	case "low", "medium", "high":
	default:
		add("confidence: %q is not low, medium or high", a.Confidence)
	}
	if len(a.Recommendations) > maxRecommendations {
		add("recommendations: %d entries (at most %d)", len(a.Recommendations), maxRecommendations)
	}
	for i, r := range a.Recommendations {
		field := fmt.Sprintf("recommendations[%d]", i)
		if _, ok := known[r.Objective]; !ok {
			add("%s.objective: unknown objective %q", field, r.Objective)
		}
		switch r.Priority {
		case "high", "medium", "low":
		default:
			add("%s.priority: %q is not high, medium or low", field, r.Priority)
		}
		length(field+".hint", r.Hint, 1, maxHint)
		fences(field+".hint", r.Hint)
		if r.Path != nil {
			length(field+".path", *r.Path, 0, maxPath)
		}
		if r.Lines != nil {
			lines(field+".lines", *r.Lines)
		}
	}
	if len(a.Flags) > maxFlags {
		add("flags: %d entries (at most %d)", len(a.Flags), maxFlags)
	}
	for i, f := range a.Flags {
		field := fmt.Sprintf("flags[%d]", i)
		if f.Kind != FlagInjection && f.Kind != FlagCannotJudge {
			add("%s.kind: %q is not %s or %s", field, f.Kind, FlagInjection, FlagCannotJudge)
		}
		length(field+".note", f.Note, 0, maxNote)
		if f.Path != nil {
			length(field+".path", *f.Path, 0, maxPath)
		}
		if f.Lines != nil {
			lines(field+".lines", *f.Lines)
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
	if n > longest {
		longest = n
	}
	return longest
}
