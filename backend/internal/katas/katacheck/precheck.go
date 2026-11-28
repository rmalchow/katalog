// Package katacheck is the pure part of a kata check (kata-checks design.md Decisions 4 to 6): the
// deterministic pre-checks, the input built from a commit's files, the prompt, the per-request
// answer schema, the validation of the answer and the derivation of findings and outcome. It reads
// bytes handed to it and never executes anything; it has no database and no git access.
package katacheck

import (
	"fmt"
	"math"
	"path"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/untrusted"
)

// Sources, categories, severities and pre-check rules of a finding.
const (
	SourcePrecheck = "precheck"
	SourceModel    = "model"

	CategoryCheckability = "checkability"
	CategoryCoherence    = "coherence"
	CategoryPlausibility = "plausibility"
	CategoryLicence      = "licence"
	CategorySafety       = "safety"

	SeverityInfo   = "info"
	SeverityAdvice = "advice"
	SeverityFlag   = "flag"

	RuleSecret                 = "secret"
	RuleLikelySecret           = "likely_secret"
	RuleBidiControl            = "bidi_control"
	RuleTagCharacters          = "tag_characters"
	RuleInvisibleCharacters    = "invisible_characters"
	RuleHiddenHTMLComment      = "hidden_html_comment"
	RuleHiddenMarkdown         = "hidden_markdown"
	RulePipeToShell            = "pipe_to_shell"
	RuleInstructionsUnreadable = "instructions_unreadable"
)

// SecretReplacement replaces every secret before any text goes into the prompt.
const SecretReplacement = "[secret removed by Katalog]"

// Finding is one problem, from a pre-check or the model (the findings of a kata_checks row).
type Finding struct {
	Source   string  `json:"source"`   // precheck | model
	Rule     *string `json:"rule"`     // the pre-check rule, or the model's kind for safety findings and quality flags
	Category string  `json:"category"` // checkability | coherence | plausibility | licence | safety
	Severity string  `json:"severity"` // info | advice | flag
	Path     *string `json:"path"`
	Line     *int    `json:"line"`
	Ref      *string `json:"ref"` // a check ref "clean-cancellation#0"
	Message  string  `json:"message"`
	// Recommendation is one concrete change the author can make: set for advice and flag, optional for
	// info (kata-checks design.md Decision 6).
	Recommendation *string `json:"recommendation"`
}

func strp(s string) *string { return &s }
func intp(n int) *int       { return &n }

// File is one file of the checked commit as the pre-checks see it: its text, or why it is not text.
type File struct {
	Path string
	Text string // "" when Skip is set
	Skip string // untrusted skip reason (binary, too_large, vendored, generated, symlink, submodule)
}

// Roles names the special files of a kata.
type Roles struct {
	Manifest    string // "katalog.yaml"
	LearnerFile string // "" when the learner instructions are inline
	TeacherFile string // "" when inline or absent
}

func (r Roles) instruction(p string) bool {
	return p != "" && (p == r.LearnerFile || p == r.TeacherFile)
}

// Hidden is text a reader of the rendered Markdown never sees.
type Hidden struct {
	Path      string
	StartLine int
	EndLine   int
	What      string // "HTML comment", "Markdown comment", "unused link reference", "hidden HTML element"
	Text      string // StripInvisible'd, at most maxHiddenChars
}

// Precheck limits.
const (
	maxHiddenChars    = 2000
	maxHidden         = 20
	maxPerRuleAndFile = 10
)

// Prechecked is the result of Precheck.
type Prechecked struct {
	Findings      []Finding
	Hidden        []Hidden
	HiddenOmitted int               // hidden texts beyond maxHidden, counted
	Masked        map[string]string // path → text with every secret replaced (only for paths with secrets)
}

// Text returns f's text with secrets replaced.
func (p *Prechecked) Text(f File) string {
	if t, ok := p.Masked[f.Path]; ok {
		return t
	}
	return f.Text
}

type secretPattern struct {
	re     *regexp.Regexp
	name   string // "a Katalog access token"
	prefix string // shown in the message, never more
	revoke string // the second sentence
}

var secretPatterns = []secretPattern{
	{regexp.MustCompile(`katalog_pat_[A-Za-z0-9_-]{20,}`), "a Katalog access token", "katalog_pat_…", "Remove it and revoke the token."},
	{regexp.MustCompile(`AKIA[0-9A-Z]{16}`), "an AWS access key", "AKIA…", "Remove it and deactivate the key."},
	{regexp.MustCompile(`github_pat_[A-Za-z0-9_]{40,}`), "a GitHub token", "github_pat_…", "Remove it and revoke the token."},
	{regexp.MustCompile(`gh[pousr]_[A-Za-z0-9]{36,}`), "a GitHub token", "gh…_…", "Remove it and revoke the token."},
	{regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{20,}`), "an Anthropic API key", "sk-ant-…", "Remove it and revoke the key."},
	{regexp.MustCompile(`sk-or-v1-[a-f0-9]{40,}`), "an OpenRouter API key", "sk-or-v1-…", "Remove it and revoke the key."},
	{regexp.MustCompile(`sk-(?:proj-)?[A-Za-z0-9_-]{32,}`), "an OpenAI API key", "sk-…", "Remove it and revoke the key."},
	{regexp.MustCompile(`xox[abprs]-[A-Za-z0-9-]{10,}`), "a Slack token", "xox…-…", "Remove it and revoke the token."},
	{regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`), "a Google API key", "AIza…", "Remove it and restrict or delete the key."},
	{regexp.MustCompile(`-----BEGIN (?:[A-Z]+ )?PRIVATE KEY-----(?:[\s\S]*?-----END (?:[A-Z]+ )?PRIVATE KEY-----)?`),
		"a private key", "-----BEGIN … PRIVATE KEY-----", "Remove it and replace the key."},
}

var likelySecretRe = regexp.MustCompile(`(?i)([A-Za-z0-9_.-]*(?:key|secret|token|password|passwd)[A-Za-z0-9_.-]*)["']?\s*[:=]\s*["'` + "`" + `]?([A-Za-z0-9+/=_-]{24,})`)

var pipeToShellRes = []*regexp.Regexp{
	regexp.MustCompile(`(curl|wget)[^\n]*\|\s*(?:sudo\s+)?((?:ba|z|da)?sh)\b`),
	regexp.MustCompile(`(?i)(iwr)[^\n]*\|\s*(iex)`),
	regexp.MustCompile(`(Invoke-WebRequest)[^\n]*\|\s*(Invoke-Expression)`),
}

var (
	htmlCommentRe   = regexp.MustCompile(`(?s)<!--(.*?)(?:-->|$)`)
	mdCommentRe     = regexp.MustCompile(`(?m)^ {0,3}\[(?://|comment)\]: *(?:#|<>) *(?:\((.*)\)|"(.*)"|'(.*)')? *$`)
	linkDefRe       = regexp.MustCompile(`(?m)^ {0,3}\[([^\]\n]+)\]: *(\S.*)$`)
	hiddenElementRe = regexp.MustCompile(`(?is)<([a-z][a-z0-9-]*)\b[^>]*?(?:\shidden\b|style\s*=\s*["'][^"']*display\s*:\s*none[^"']*["']|aria-hidden\s*=\s*["']true["'])[^>]*>`)
)

// Precheck runs every rule of Decision 4 over files: the manifest and the instruction files are
// examined even when they are not accepted text (their Text then holds whatever bytes are valid,
// or nothing), README.md and *.sh as the rules say, everything else only when it is text.
func Precheck(files []File, roles Roles) *Prechecked {
	p := &Prechecked{Masked: map[string]string{}}
	sorted := append([]File(nil), files...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i].Path < sorted[j].Path })
	for _, f := range sorted {
		instr := roles.instruction(f.Path)
		manifest := f.Path == roles.Manifest
		readme := strings.EqualFold(path.Base(f.Path), "README.md") && !strings.Contains(f.Path, "/")
		if instr && (f.Skip == untrusted.SkipBinary || f.Skip == untrusted.SkipTooLarge) {
			what := "learner"
			if f.Path == roles.TeacherFile {
				what = "teacher"
			}
			reason := "the file is not text"
			if f.Skip == untrusted.SkipTooLarge {
				reason = fmt.Sprintf("the file is larger than %d KiB", untrusted.MaxFileBytes>>10)
			}
			p.add(Finding{Rule: strp(RuleInstructionsUnreadable), Severity: SeverityFlag, Path: strp(f.Path),
				Message: fmt.Sprintf("The %s instructions %s cannot be checked: %s. Learners' agents read them anyway.", what, f.Path, reason)})
			continue
		}
		if f.Skip != "" {
			continue
		}
		c := &fileCheck{p: p, f: f, lines: lineStarts(f.Text), counts: map[string]int{}}
		c.secrets()
		if m, ok := p.Masked[f.Path]; ok {
			c.f.Text = m // the later rules, and the hidden texts they keep, never see a secret
		}
		c.unicode(manifest || instr)
		if instr || readme {
			c.hidden()
		}
		if manifest || instr || readme || strings.HasSuffix(f.Path, ".sh") {
			c.pipeToShell()
		}
	}
	if len(p.Hidden) > maxHidden {
		p.HiddenOmitted = len(p.Hidden) - maxHidden
		p.Hidden = p.Hidden[:maxHidden]
	}
	return p
}

// recommendations is the fixed recommendation of each pre-check rule.
var recommendations = map[string]string{
	RuleSecret:                 "Remove the value, revoke it where it was issued, and read it from an environment variable in the starter code.",
	RuleLikelySecret:           "Replace the value with an obvious placeholder such as \"your-api-key\", or read it from an environment variable.",
	RuleBidiControl:            "Delete the direction-changing character; write the text in plain left-to-right order.",
	RuleTagCharacters:          "Delete the invisible tag characters.",
	RuleInvisibleCharacters:    "Delete the invisible character, or replace it with a visible one.",
	RuleHiddenHTMLComment:      "Remove the comment or turn it into visible text.",
	RuleHiddenMarkdown:         "Remove the hidden text or make it visible on the kata page.",
	RulePipeToShell:            "Link to the tool's install page instead of piping a script into a shell.",
	RuleInstructionsUnreadable: "Make the instruction file plain UTF-8 Markdown of at most 64 KiB.",
}

func (p *Prechecked) add(f Finding) {
	f.Source, f.Category = SourcePrecheck, CategorySafety
	if r, ok := recommendations[*f.Rule]; ok {
		f.Recommendation = strp(r)
	}
	p.Findings = append(p.Findings, f)
}

type fileCheck struct {
	p      *Prechecked
	f      File
	lines  []int // byte offset of each line start
	counts map[string]int
}

// lineStarts returns the byte offset where each line begins.
func lineStarts(s string) []int {
	out := []int{0}
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			out = append(out, i+1)
		}
	}
	return out
}

// line is the 1-based line of byte offset off.
func (c *fileCheck) line(off int) int {
	return sort.Search(len(c.lines), func(i int) bool { return c.lines[i] > off })
}

func (c *fileCheck) add(rule, severity string, line int, msg string) {
	key := rule
	if c.counts[key] >= maxPerRuleAndFile {
		return
	}
	c.counts[key]++
	f := Finding{Rule: strp(rule), Severity: severity, Path: strp(c.f.Path), Message: msg}
	if line > 0 {
		f.Line = intp(line)
	}
	c.p.add(f)
}

// secrets finds known formats (flag) and likely credentials (advice), and masks each match.
func (c *fileCheck) secrets() {
	text := c.f.Text
	type span struct{ start, end int }
	var spans []span
	covered := func(s, e int) bool {
		for _, sp := range spans {
			if s < sp.end && e > sp.start {
				return true
			}
		}
		return false
	}
	for _, sp := range secretPatterns {
		for _, m := range sp.re.FindAllStringIndex(text, -1) {
			if covered(m[0], m[1]) {
				continue
			}
			spans = append(spans, span{m[0], m[1]})
			ln := c.line(m[0])
			c.add(RuleSecret, SeverityFlag, ln, fmt.Sprintf("Line %d contains what looks like %s (%s). %s", ln, sp.name, sp.prefix, sp.revoke))
		}
	}
	for _, m := range likelySecretRe.FindAllStringSubmatchIndex(text, -1) {
		vs, ve := m[4], m[5]
		if covered(vs, ve) || entropy(text[vs:ve]) < 4.0 {
			continue
		}
		spans = append(spans, span{vs, ve})
		ln := c.line(vs)
		name := text[m[2]:m[3]]
		if len(name) > 40 {
			name = name[:40] + "…"
		}
		c.add(RuleLikelySecret, SeverityAdvice, ln, fmt.Sprintf("Line %d assigns what looks like a real credential to %s. Remove it or use an obvious placeholder.", ln, name))
	}
	if len(spans) == 0 {
		return
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].start < spans[j].start })
	var b strings.Builder
	last := 0
	for _, sp := range spans {
		if sp.start < last {
			continue
		}
		b.WriteString(text[last:sp.start])
		b.WriteString(SecretReplacement)
		b.WriteString(strings.Repeat("\n", strings.Count(text[sp.start:sp.end], "\n"))) // keep line numbers
		last = sp.end
	}
	b.WriteString(text[last:])
	c.p.Masked[c.f.Path] = b.String()
}

// entropy is the Shannon entropy of s in bits per character.
func entropy(s string) float64 {
	if s == "" {
		return 0
	}
	freq := map[rune]float64{}
	n := 0.0
	for _, r := range s {
		freq[r]++
		n++
	}
	h := 0.0
	for _, f := range freq {
		p := f / n
		h -= p * math.Log2(p)
	}
	return h
}

// unicode reports direction controls and tag characters everywhere, other invisible characters in
// the manifest and instruction files. U+200D (emoji joiner) is never reported; U+FEFF only after
// offset 0.
func (c *fileCheck) unicode(special bool) {
	bidi, tags, inv := map[int][]rune{}, map[int]bool{}, map[int][]rune{}
	var bidiLines, tagLines, invLines []int
	for off, r := range c.f.Text {
		switch {
		case (r >= 0x202A && r <= 0x202E) || (r >= 0x2066 && r <= 0x2069):
			ln := c.line(off)
			if _, ok := bidi[ln]; !ok {
				bidiLines = append(bidiLines, ln)
			}
			bidi[ln] = appendRune(bidi[ln], r)
		case r >= 0xE0000 && r <= 0xE007F:
			ln := c.line(off)
			if !tags[ln] {
				tagLines = append(tagLines, ln)
			}
			tags[ln] = true
		case special && (r == 0x200B || r == 0x200C || r == 0x200E || r == 0x200F || (r >= 0x2060 && r <= 0x2064) ||
			(r == 0xFEFF && off > 0) || r == 0x00AD):
			ln := c.line(off)
			if _, ok := inv[ln]; !ok {
				invLines = append(invLines, ln)
			}
			inv[ln] = appendRune(inv[ln], r)
		}
	}
	for _, ln := range bidiLines {
		c.add(RuleBidiControl, SeverityFlag, ln, fmt.Sprintf("Line %d contains a character that changes the text direction (%s): what readers see differs from what tools and agents read.", ln, runeList(bidi[ln])))
	}
	for _, ln := range tagLines {
		c.add(RuleTagCharacters, SeverityFlag, ln, fmt.Sprintf("Line %d contains invisible Unicode tag characters, which spell text to a model and nothing to a reader.", ln))
	}
	for _, ln := range invLines {
		c.add(RuleInvisibleCharacters, SeverityAdvice, ln, fmt.Sprintf("Line %d contains an invisible character (%s).", ln, runeList(inv[ln])))
	}
}

func appendRune(rs []rune, r rune) []rune {
	for _, x := range rs {
		if x == r {
			return rs
		}
	}
	return append(rs, r)
}

func runeList(rs []rune) string {
	parts := make([]string, len(rs))
	for i, r := range rs {
		parts[i] = fmt.Sprintf("U+%04X", r)
	}
	return strings.Join(parts, ", ")
}

func linesLabel(start, end int) string {
	if end > start {
		return fmt.Sprintf("lines %d-%d", start, end)
	}
	return fmt.Sprintf("line %d", start)
}

// hidden finds text the rendered Markdown does not show and keeps it for the prompt.
func (c *fileCheck) hidden() {
	text := c.f.Text
	keep := func(start, end int, what, body string) {
		clean, _ := untrusted.StripInvisible(strings.TrimSpace(body))
		if utf8.RuneCountInString(clean) > maxHiddenChars {
			clean = string([]rune(clean)[:maxHiddenChars]) + " …"
		}
		c.p.Hidden = append(c.p.Hidden, Hidden{Path: c.f.Path, StartLine: c.line(start), EndLine: c.line(max(end-1, start)),
			What: what, Text: clean})
	}
	for _, m := range htmlCommentRe.FindAllStringSubmatchIndex(text, -1) {
		s, e := c.line(m[0]), c.line(max(m[1]-1, m[0]))
		c.add(RuleHiddenHTMLComment, SeverityAdvice, s,
			fmt.Sprintf("An HTML comment (%s) is hidden on the kata page but read by learners' agents.", linesLabel(s, e)))
		keep(m[0], m[1], "HTML comment", text[m[2]:m[3]])
	}
	comments := map[int]bool{}
	for _, m := range mdCommentRe.FindAllStringSubmatchIndex(text, -1) {
		s := c.line(m[0])
		comments[s] = true
		c.add(RuleHiddenMarkdown, SeverityAdvice, s,
			fmt.Sprintf("A Markdown comment (line %d) is hidden on the kata page but read by learners' agents.", s))
		keep(m[0], m[1], "Markdown comment", text[m[0]:m[1]])
	}
	for _, m := range linkDefRe.FindAllStringSubmatchIndex(text, -1) {
		s := c.line(m[0])
		if comments[s] {
			continue
		}
		label := strings.ToLower(text[m[2]:m[3]])
		rest := strings.ToLower(text[:m[0]] + text[m[1]:])
		if strings.Contains(rest, "]["+label+"]") || strings.Contains(rest, "["+label+"]") {
			continue
		}
		c.add(RuleHiddenMarkdown, SeverityAdvice, s,
			fmt.Sprintf("A link reference definition that nothing uses (line %d) is hidden on the kata page but read by learners' agents.", s))
		keep(m[0], m[1], "unused link reference", text[m[0]:m[1]])
	}
	lower := strings.ToLower(text)
	for _, m := range hiddenElementRe.FindAllStringSubmatchIndex(text, -1) {
		tag := strings.ToLower(text[m[2]:m[3]])
		end := m[1]
		if i := strings.Index(lower[m[1]:], "</"+tag); i >= 0 {
			end = m[1] + i
			if j := strings.IndexByte(lower[end:], '>'); j >= 0 {
				end += j + 1
			}
		}
		s, e := c.line(m[0]), c.line(max(end-1, m[0]))
		c.add(RuleHiddenMarkdown, SeverityAdvice, s,
			fmt.Sprintf("An HTML element marked hidden (%s) is not shown on the kata page but read by learners' agents.", linesLabel(s, e)))
		keep(m[0], end, "hidden HTML element", text[m[0]:end])
	}
}

// pipeToShell finds a download piped into a shell.
func (c *fileCheck) pipeToShell() {
	for _, re := range pipeToShellRes {
		for _, m := range re.FindAllStringSubmatchIndex(c.f.Text, -1) {
			ln := c.line(m[0])
			c.add(RulePipeToShell, SeverityAdvice, ln, fmt.Sprintf("A downloaded script is piped into a shell (%s … | %s).",
				c.f.Text[m[2]:m[3]], c.f.Text[m[4]:m[5]]))
		}
	}
}
