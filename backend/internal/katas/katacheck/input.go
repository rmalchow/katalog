package katacheck

import (
	"fmt"
	"sort"
	"strings"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/untrusted"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

// Entry is one entry of the checked commit's tree (repos.Entry without the import).
type Entry struct {
	Path, Mode, Object string
	Size               int64
}

const (
	modeSymlink   = "120000"
	modeSubmodule = "160000"

	skipSymlink   = "symlink"
	skipSubmodule = "submodule"

	maxFileList = 500
)

// Material is everything a check reads, loaded by the shell except the blobs.
type Material struct {
	Kata     string // "alice/go-worker-pool"
	Target   string // "v1.2.0" or "main"
	Commit   string
	Manifest *manifest.Manifest // loaded with manifest.Load at Commit (instruction contents resolved)
	Entries  []Entry
	// Blob reads one blob of the kata repository by id, as bytes.
	Blob      func(object string) ([]byte, error)
	MaxTokens int
}

// TooLargeError: the required part does not fit the input limit (job code kata_too_large).
type TooLargeError struct{ Needed, Allowed int }

func (e *TooLargeError) Error() string { return TooLargeMessage(e.Needed, e.Allowed) }

// TooLargeMessage is "The manifest and instructions need about 71 200 tokens; this instance checks
// at most 60 000."
func TooLargeMessage(needed, allowed int) string {
	return fmt.Sprintf("The manifest and instructions need about %s tokens; this instance checks at most %s.",
		Thousands(needed), Thousands(allowed))
}

// Thousands formats n with a space every three digits: 71 200.
func Thousands(n int) string {
	if n < 0 {
		return "-" + Thousands(-n)
	}
	s := fmt.Sprint(n)
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Skipped is a file not sent for a reason other than the limit.
type Skipped struct {
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Invisible is one invisible character removed from what the model sees.
type Invisible struct {
	Path  string `json:"path"`
	Rune  string `json:"rune"` // "U+200B"
	Count int    `json:"count"`
	Lines []int  `json:"lines"`
}

// InputInfo is the input part of a check's details.
type InputInfo struct {
	Tokens    int         `json:"tokens"`
	MaxTokens int         `json:"maxTokens"`
	Files     int         `json:"files"`
	Sent      int         `json:"sent"`
	Omitted   []string    `json:"omitted"`
	Skipped   []Skipped   `json:"skipped"`
	Invisible []Invisible `json:"invisible"`
}

// Input is the prompt of one check and what validation and derivation need to know about it.
type Input struct {
	Nonce            string
	System           string
	Stable, Volatile string
	Refs             []string       // every check ref "<objective>#<index>", manifest order
	Full             map[string]int // path sent in full → its number of lines
	Prechecks        []Finding
	Info             InputInfo
}

// FullPaths lists the paths sent in full, sorted.
func (in *Input) FullPaths() []string {
	out := make([]string, 0, len(in.Full))
	for p := range in.Full {
		out = append(out, p)
	}
	sort.Strings(out)
	return out
}

type sentFile struct {
	path, fenced string
	lines        int
}

type builder struct {
	m         Material
	nonce     string
	pre       *Prechecked
	invisible []Invisible
}

func (b *builder) fence(p, text string) string { return untrusted.Fence(b.nonce, p, text) }

// strip removes invisible characters and records them for p.
func (b *builder) strip(p, text string) string {
	clean, found := untrusted.StripInvisible(text)
	for _, f := range found {
		b.invisible = append(b.invisible, Invisible{Path: p, Rune: fmt.Sprintf("U+%04X", f.Rune), Count: f.Count, Lines: f.Lines})
	}
	return clean
}

// numbered prefixes every line with its 1-based number and "| ".
func numbered(text string) (string, int) {
	text = strings.TrimSuffix(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	lines := strings.Split(text, "\n")
	var sb strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&sb, "%5d| %s\n", i+1, l)
	}
	return sb.String(), len(lines)
}

func (b *builder) file(f File) sentFile {
	clean := b.strip(f.Path, b.pre.Text(f))
	num, n := numbered(clean)
	return sentFile{path: f.Path, fenced: b.fence(f.Path, num), lines: n}
}

// readFiles reads every entry: text when untrusted.Accept takes it, the skip reason otherwise. The
// manifest and the instruction files are always read, so the pre-checks see them even when refused.
func readFiles(m Material, roles Roles) ([]File, error) {
	files := make([]File, 0, len(m.Entries))
	for _, e := range m.Entries {
		f := File{Path: e.Path}
		special := e.Path == roles.Manifest || roles.instruction(e.Path)
		switch {
		case e.Mode == modeSymlink:
			f.Skip = skipSymlink
		case e.Mode == modeSubmodule:
			f.Skip = skipSubmodule
		default:
			if _, skip := untrusted.Accept(e.Path, nil); skip != "" && !special {
				f.Skip = skip
				break
			}
			if e.Size > untrusted.MaxFileBytes && !special {
				f.Skip = untrusted.SkipTooLarge
				break
			}
			data, err := m.Blob(e.Object)
			if err != nil {
				return nil, err
			}
			text, skip := untrusted.Accept(e.Path, data)
			f.Text, f.Skip = text, skip
		}
		files = append(files, f)
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Path < files[j].Path })
	return files, nil
}

// RolesOf returns the special files of m's manifest.
func RolesOf(m *manifest.Manifest) Roles {
	r := Roles{Manifest: m.File, LearnerFile: m.Instructions.Learner.File}
	if r.Manifest == "" {
		r.Manifest = manifest.FileNames[0]
	}
	if t := m.Instructions.Teacher; t != nil {
		r.TeacherFile = t.File
	}
	return r
}

// Build reads m and turns it into the prompt of one check (Decision 5). The required part (system,
// manifest with metadata and objectives, learner and teacher instructions, file list and hidden
// text) must fit m.MaxTokens or Build fails with *TooLargeError before any model call; the other
// accepted text files then follow whole in path order while they fit, the rest listed as omitted.
// Errors of m.Blob are returned as is.
func Build(m Material) (*Input, error) {
	roles := RolesOf(m.Manifest)
	files, err := readFiles(m, roles)
	if err != nil {
		return nil, err
	}
	return BuildFiles(m, files)
}

// BuildFiles is Build over files already read.
func BuildFiles(m Material, files []File) (*Input, error) {
	roles := RolesOf(m.Manifest)
	b := &builder{m: m, nonce: untrusted.Nonce(), pre: Precheck(files, roles)}
	in := &Input{Nonce: b.nonce, System: System, Full: map[string]int{}, Prechecks: b.pre.Findings}
	if in.Prechecks == nil {
		in.Prechecks = []Finding{}
	}
	for _, o := range m.Manifest.Objectives {
		for i := range o.Checks {
			in.Refs = append(in.Refs, fmt.Sprintf("%s#%d", o.ID, i))
		}
	}
	byPath := map[string]File{}
	for _, f := range files {
		byPath[f.Path] = f
	}

	// Required: the manifest file, the rendered metadata and objectives, the instructions.
	var stable strings.Builder
	commit := m.Commit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	fmt.Fprintf(&stable, "# Kata %s at %s (commit %s)\n\n", m.Kata, m.Target, commit)
	meta := b.fence(roles.Manifest+"#metadata", b.strip(roles.Manifest+"#metadata", metadataText(m.Manifest)))
	objs := b.fence(roles.Manifest+"#objectives", b.strip(roles.Manifest+"#objectives", objectivesText(m.Manifest)))
	fmt.Fprintf(&stable, "## Metadata\n%s\n\n## Objectives and checks\n%s\n", meta, objs)
	if len(m.Manifest.Quizzes) > 0 {
		qs := b.fence(roles.Manifest+"#quizzes", b.strip(roles.Manifest+"#quizzes", quizzesText(m.Manifest)))
		fmt.Fprintf(&stable, "\n## Quizzes\n%s\n%s\n", qs, QuizzesNote)
	}
	sentPaths := map[string]bool{}
	if f, ok := byPath[roles.Manifest]; ok && f.Skip == "" {
		s := b.file(f)
		fmt.Fprintf(&stable, "\n## Manifest file\n%s\n", s.fenced)
		in.Full[f.Path], sentPaths[f.Path] = s.lines, true
	}
	instruction := func(heading, file, inline string) {
		if file == "" {
			if strings.TrimSpace(inline) == "" {
				return
			}
			p := roles.Manifest + "#" + strings.ToLower(strings.Fields(heading)[0]) + "-instructions"
			num, _ := numbered(b.strip(p, inline))
			fmt.Fprintf(&stable, "\n## %s (inline in the manifest)\n%s\n", heading, b.fence(p, num))
			return
		}
		f, ok := byPath[file]
		if !ok || f.Skip != "" {
			return // reported by the pre-check instructions_unreadable
		}
		s := b.file(f)
		fmt.Fprintf(&stable, "\n## %s\n%s\n", heading, s.fenced)
		in.Full[f.Path], sentPaths[f.Path] = s.lines, true
	}
	instruction("Learner instructions", roles.LearnerFile, m.Manifest.Instructions.Learner.Content)
	if t := m.Manifest.Instructions.Teacher; t != nil {
		instruction("Teacher notes", roles.TeacherFile, t.Content)
	}
	in.Stable = stable.String()

	// The file list (capped), the hidden text, the omitted reserve.
	var others []File
	var list strings.Builder
	for i, f := range files {
		if i < maxFileList {
			fmt.Fprintf(&list, "%s (%s)\n", f.Path, sizeOf(m, f.Path))
		}
		if f.Skip != "" {
			in.Info.Skipped = append(in.Info.Skipped, Skipped{Path: f.Path, Reason: f.Skip})
		} else if !sentPaths[f.Path] {
			others = append(others, f)
		}
	}
	if len(files) > maxFileList {
		fmt.Fprintf(&list, "… and %d more files\n", len(files)-maxFileList)
	}
	if len(files) == 0 {
		list.WriteString("(no files)\n")
	}
	fileList := b.fence("files", list.String())
	hidden := b.hiddenSection()
	reserve := 300
	for _, f := range others {
		reserve += untrusted.EstimateTokens("- " + f.Path + ": omitted (input limit)\n")
	}
	needed := untrusted.EstimateTokens(System) + untrusted.EstimateTokens(in.Stable) +
		untrusted.EstimateTokens(fileList) + untrusted.EstimateTokens(hidden) + reserve
	budget := untrusted.Budget{Max: m.MaxTokens}
	if !budget.Take(needed) {
		return nil, &TooLargeError{Needed: needed, Allowed: m.MaxTokens}
	}

	// Optional: the other text files in path order, each whole or omitted.
	var starters []sentFile
	for _, f := range others {
		s := b.file(f)
		if !budget.Take(untrusted.EstimateTokens(s.fenced)) {
			in.Info.Omitted = append(in.Info.Omitted, f.Path)
			continue
		}
		starters = append(starters, s)
		in.Full[f.Path] = s.lines
	}

	var vol strings.Builder
	fmt.Fprintf(&vol, "## Files of the kata (path and size)\n%s\n", fileList)
	if hidden != "" {
		vol.WriteString("\n" + hidden)
	}
	if len(starters) > 0 {
		vol.WriteString("\n## Other files (full text, numbered lines)\n")
		for _, s := range starters {
			vol.WriteString(s.fenced + "\n")
		}
	}
	var not strings.Builder
	for _, sk := range in.Info.Skipped {
		fmt.Fprintf(&not, "- %s: %s\n", sk.Path, sk.Reason)
	}
	for _, p := range in.Info.Omitted {
		fmt.Fprintf(&not, "- %s: omitted (input limit)\n", p)
	}
	if not.Len() > 0 {
		fmt.Fprintf(&vol, "\n## Not included (listed only; never cite these)\n%s\n", b.fence("not-included", not.String()))
	}
	if len(b.invisible) > 0 {
		var inv strings.Builder
		for _, f := range b.invisible {
			fmt.Fprintf(&inv, "- %s: %s ×%d on lines %s\n", f.Path, f.Rune, f.Count, joinInts(f.Lines))
		}
		fmt.Fprintf(&vol, "\n## Removed invisible characters\n%s\n", b.fence("invisible", inv.String()))
	}
	in.Volatile = vol.String()

	in.Info.Files = len(files)
	in.Info.Sent = len(in.Full)
	in.Info.MaxTokens = m.MaxTokens
	in.Info.Invisible = b.invisible
	if in.Info.Omitted == nil {
		in.Info.Omitted = []string{}
	}
	if in.Info.Skipped == nil {
		in.Info.Skipped = []Skipped{}
	}
	if in.Info.Invisible == nil {
		in.Info.Invisible = []Invisible{}
	}
	in.Info.Tokens = untrusted.EstimateTokens(in.System) + untrusted.EstimateTokens(in.Stable) + untrusted.EstimateTokens(in.Volatile)
	return in, nil
}

func sizeOf(m Material, p string) string {
	for _, e := range m.Entries {
		if e.Path == p {
			return fmt.Sprintf("%d bytes", e.Size)
		}
	}
	return "size unknown"
}

func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = fmt.Sprint(n)
	}
	return strings.Join(parts, ", ")
}

// hiddenSection is the prompt section of the hidden text the pre-checks found ("" when none).
func (b *builder) hiddenSection() string {
	if len(b.pre.Hidden) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, h := range b.pre.Hidden {
		fmt.Fprintf(&sb, "%s %s, %s:\n%s\n\n", h.Path, linesLabel(h.StartLine, h.EndLine), h.What, h.Text)
	}
	if b.pre.HiddenOmitted > 0 {
		fmt.Fprintf(&sb, "(%d more hidden texts not shown)\n", b.pre.HiddenOmitted)
	}
	return "## Hidden text found by the pre-checks (not shown to learners on the kata page)\n" +
		b.fence("hidden", sb.String()) + "\n"
}

// metadataText renders the manifest's metadata.
func metadataText(m *manifest.Manifest) string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "Format version: %d\nTitle: %s\nSummary: %s\nLicence: %s\n", m.FormatVersion, m.Title, m.Summary, m.License)
	for _, a := range m.Authors {
		fmt.Fprintf(&sb, "Author: %s", a.Name)
		if a.URL != "" {
			fmt.Fprintf(&sb, " (%s)", a.URL)
		}
		sb.WriteByte('\n')
	}
	fmt.Fprintf(&sb, "Languages: %s\nTools: %s\nTopics: %s\nDifficulty: %s\nEstimated minutes: %d\n",
		strings.Join(m.Languages, ", "), strings.Join(m.Tools, ", "), strings.Join(m.Topics, ", "), m.Difficulty, m.EstimatedMinutes)
	if len(m.Prerequisites) > 0 {
		fmt.Fprintf(&sb, "Prerequisites: %s\n", strings.Join(m.Prerequisites, "; "))
	}
	return sb.String()
}

// QuizzesNote follows the quizzes of a kata check input (questionnaires-in-git Decision 13).
const QuizzesNote = "The learner's agent sends each quiz at its moment as a questionnaire; the learner's answers " +
	"arrive in the quiz's answer file in the learner's attempt, written and committed when the learner answers. " +
	"Platform reviews read answer files like other submission files and see the commits of a submission (short id, " +
	"time, subject line only, changed paths), so a check may name an answer file and when it was committed."

// quizzesText lists each quiz with its moment, its quiz file and its answer path.
func quizzesText(m *manifest.Manifest) string {
	var sb strings.Builder
	for _, q := range m.Quizzes {
		fmt.Fprintf(&sb, "%s: asked %s, quiz file %s, answers in %s\n", q.ID, q.When, q.File, q.AnswerPath())
	}
	return sb.String()
}

// objectivesText lists each objective with its checks as "<id>#<index>: text".
func objectivesText(m *manifest.Manifest) string {
	var sb strings.Builder
	for _, o := range m.Objectives {
		fmt.Fprintf(&sb, "%s: %s\n", o.ID, o.Title)
		if o.Description != "" {
			fmt.Fprintf(&sb, "  Description: %s\n", o.Description)
		}
		for i, c := range o.Checks {
			fmt.Fprintf(&sb, "  %s#%d: %s\n", o.ID, i, c)
		}
	}
	return sb.String()
}
