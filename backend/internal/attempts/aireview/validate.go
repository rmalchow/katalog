package aireview

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/tidy"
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

// Limits of an answer (design Decision 10), in characters or entries; Normalize holds an answer to them.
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

// NormalizeLines reads a line reference the way a model may write it ("41", "41-52", "L41-L52",
// "lines 41–52", "41 - 52", "52-41", "18,32") as "41" or "41-52"; ok is false when no line number
// can be read. Of a list only the first item is kept: it is a line the model named.
func NormalizeLines(s string) (string, bool) {
	t := strings.ToLower(strings.TrimSpace(s))
	for _, p := range []string{"lines", "line", "l."} {
		t = strings.TrimSpace(strings.TrimPrefix(t, p))
	}
	for _, d := range []string{"–", "—", "..", " to "} {
		t = strings.ReplaceAll(t, d, "-")
	}
	if i := strings.IndexAny(t, ",;"); i >= 0 {
		t = t[:i]
	}
	t = strings.ReplaceAll(strings.ReplaceAll(t, " ", ""), "l", "")
	start, end, ok := ParseLines(t)
	if !ok {
		a, b, found := strings.Cut(t, "-")
		x, ex := strconv.Atoi(a)
		y, ey := strconv.Atoi(b)
		if !found || ex != nil || ey != nil || x < 1 || y < 1 {
			return s, false
		}
		start, end = min(x, y), max(x, y)
	}
	if start == end {
		return strconv.Itoa(start), true
	}
	return fmt.Sprintf("%d-%d", start, end), true
}

// Normalize is the request's Normalize hook: raw decoded, NormalizeAnswer, encoded again; nil when raw
// is not a review object.
func Normalize(raw []byte, objectives []Objective) []byte {
	var a Answer
	if json.Unmarshal(raw, &a) != nil {
		return nil
	}
	b, err := json.Marshal(NormalizeAnswer(a, objectives))
	if err != nil {
		return nil
	}
	return b
}

// text is the treatment of every prose field: trimmed, fenced code cut to 3 lines, shortened.
func text(s string, maxLen int) string { return tidy.Text(s, maxLen, maxFenceLines) }

// optLines normalises an optional line reference; one that cannot be read becomes null.
func optLines(l *string) *string {
	if l == nil {
		return nil
	}
	n, ok := NormalizeLines(*l)
	if !ok {
		return nil
	}
	return &n
}

// optPath trims an optional path; an empty or overlong one becomes null.
func optPath(p *string) *string {
	if p == nil {
		return nil
	}
	t := strings.TrimSpace(*p)
	if t == "" || utf8.RuneCountInString(t) > maxPath {
		return nil
	}
	return &t
}

// NormalizeAnswer makes usable what the server can (ai-answer-tolerance design.md Decision 2): every
// text trimmed, fenced code cut to 3 lines and shortened to its limit; line references read leniently;
// evidence beyond 5 per check dropped; recommendations naming an unknown objective or without a hint
// dropped, an unknown priority medium, an unreadable path or lines null, beyond 8 the lowest
// priorities dropped; flag notes shortened, beyond 10 flags injection flags kept first; confidence
// lower-cased, unknown low; hints and summary sentences that send the learner to a questionnaire
// dropped (review-sees-files Decision 3); an empty summary derived from the checks and comments. Objectives, check
// indices, reasoning and evidence paths are left for Validate to judge.
func NormalizeAnswer(a Answer, objectives []Objective) Answer {
	known := map[string]bool{}
	for _, o := range objectives {
		known[o.ID] = true
	}
	out := Answer{Confidence: strings.ToLower(strings.TrimSpace(a.Confidence)), Objectives: []AnswerObjective{},
		Recommendations: []AnswerRecommendation{}, Flags: []AnswerFlag{}}
	if out.Confidence != "low" && out.Confidence != "medium" && out.Confidence != "high" {
		out.Confidence = "low"
	}
	satisfied, total := 0, 0
	var comments []string
	for _, o := range a.Objectives {
		o.ID = strings.TrimSpace(o.ID)
		o.Comment = text(o.Comment, maxComment)
		if o.Comment != "" {
			comments = append(comments, o.Comment)
		}
		checks := make([]AnswerCheck, 0, len(o.Checks))
		for _, c := range o.Checks {
			c.Reasoning = text(c.Reasoning, maxReasoning)
			if len(c.Evidence) > maxEvidence {
				c.Evidence = c.Evidence[:maxEvidence]
			}
			ev := make([]AnswerEvidence, 0, len(c.Evidence))
			for _, e := range c.Evidence {
				e.Path = strings.TrimSpace(e.Path)
				if n, ok := NormalizeLines(e.Lines); ok {
					e.Lines = n
				}
				ev = append(ev, e)
			}
			c.Evidence = ev
			if c.Satisfied {
				satisfied++
			}
			total++
			checks = append(checks, c)
		}
		o.Checks = checks
		out.Objectives = append(out.Objectives, o)
	}
	rank := map[string]int{"high": 0, "medium": 1, "low": 2}
	for _, r := range a.Recommendations {
		r.Objective = strings.TrimSpace(r.Objective)
		r.Hint = text(r.Hint, maxHint)
		if !known[r.Objective] || r.Hint == "" || sendsToQuestionnaire(r.Hint, r.Path) {
			continue
		}
		r.Priority = strings.ToLower(strings.TrimSpace(r.Priority))
		if _, ok := rank[r.Priority]; !ok {
			r.Priority = "medium"
		}
		r.Path, r.Lines = optPath(r.Path), optLines(r.Lines)
		out.Recommendations = append(out.Recommendations, r)
	}
	if len(out.Recommendations) > maxRecommendations {
		sort.SliceStable(out.Recommendations, func(i, j int) bool {
			return rank[out.Recommendations[i].Priority] < rank[out.Recommendations[j].Priority]
		})
		out.Recommendations = out.Recommendations[:maxRecommendations]
	}
	for _, f := range a.Flags {
		f.Kind = strings.ToLower(strings.TrimSpace(f.Kind))
		f.Note = text(f.Note, maxNote)
		f.Path, f.Lines = optPath(f.Path), optLines(f.Lines)
		out.Flags = append(out.Flags, f)
	}
	if len(out.Flags) > maxFlags {
		sort.SliceStable(out.Flags, func(i, j int) bool {
			return out.Flags[i].Kind == FlagInjection && out.Flags[j].Kind != FlagInjection
		})
		out.Flags = out.Flags[:maxFlags]
	}
	out.Summary = dropQuestionnaireSentences(text(a.Summary, maxSummary))
	if out.Summary == "" {
		s := fmt.Sprintf("%d of %d checks are marked as satisfied.", satisfied, total)
		if len(comments) > 0 {
			s += " " + strings.Join(comments, " ")
		}
		out.Summary = tidy.Shorten(s, maxSummary)
	}
	return out
}

// sendsToQuestionnaire reports whether a hint points the learner at a questionnaire, which the
// reviewer never sees, without naming the answer file under answers/ where its answers land
// (review-sees-files Decision 3).
func sendsToQuestionnaire(hint string, path *string) bool {
	if !strings.Contains(strings.ToLower(hint), "questionnaire") {
		return false
	}
	return !strings.Contains(hint, "answers/") && (path == nil || !strings.HasPrefix(*path, "answers/"))
}

// dropQuestionnaireSentences removes the sentences of s that send the learner to a questionnaire.
// A sentence ends at '.', '!' or '?' followed by white space, or at a line break; the white space after
// a kept sentence is kept, so line breaks and lists survive.
func dropQuestionnaireSentences(s string) string {
	if !strings.Contains(strings.ToLower(s), "questionnaire") {
		return s
	}
	var b strings.Builder
	rs := []rune(s)
	start := 0
	flush := func(end int) {
		// end is the index after the sentence's trailing white space.
		seg := string(rs[start:end])
		if !sendsToQuestionnaire(seg, nil) {
			b.WriteString(seg)
		}
		start = end
	}
	for i := 0; i < len(rs); i++ {
		boundary := rs[i] == '\n' || (strings.ContainsRune(".!?", rs[i]) && i+1 < len(rs) && unicode.IsSpace(rs[i+1]))
		if !boundary {
			continue
		}
		j := i + 1
		for j < len(rs) && unicode.IsSpace(rs[j]) && rs[j] != '\n' {
			j++
		}
		if rs[i] != '\n' && j < len(rs) && rs[j] == '\n' {
			j++
		}
		flush(j)
		i = j - 1
	}
	if start < len(rs) {
		flush(len(rs))
	}
	return strings.TrimSpace(b.String())
}

// Validate returns the violations of raw that the server cannot normalise, for the version's
// objectives, as readable lines for A1's one repair call; nil when the answer is usable. It expects a
// normalised answer (Normalize).
func Validate(raw []byte, objectives []Objective) []string {
	var a Answer
	if err := json.Unmarshal(raw, &a); err != nil {
		return []string{fmt.Sprintf("the answer is not a review object: %v", err)}
	}
	return ValidateAnswer(a, objectives)
}

// ValidateAnswer is Validate on a decoded answer: exactly one result per objective of the version and
// per check of each objective, a reasoning for every check, evidence with a path and readable lines,
// and flags of a known kind (ai-answer-tolerance design.md Decision 2).
func ValidateAnswer(a Answer, objectives []Objective) []string {
	var v []string
	add := func(format string, args ...any) { v = append(v, fmt.Sprintf(format, args...)) }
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
			if strings.TrimSpace(c.Reasoning) == "" {
				add("%s: reasoning: must not be empty", field)
			}
			for j, e := range c.Evidence {
				if strings.TrimSpace(e.Path) == "" {
					add("%s: evidence[%d].path: must not be empty", field, j)
				}
				if _, _, ok := ParseLines(e.Lines); !ok {
					add("%s: evidence[%d].lines: %q is not a line number or range like \"41\" or \"41-52\"", field, j, e.Lines)
				}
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
	for i, f := range a.Flags {
		if f.Kind != FlagInjection && f.Kind != FlagCannotJudge {
			add("flags[%d].kind: %q is not %s or %s", i, f.Kind, FlagInjection, FlagCannotJudge)
		}
	}
	return v
}
