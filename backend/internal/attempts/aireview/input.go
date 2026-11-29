package aireview

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path"
	"sort"
	"strings"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/untrusted"
)

// Objective is one objective of the attempted version with its checks, in manifest order.
type Objective struct {
	ID     string
	Title  string
	Checks []string
}

// Entry is one entry of a commit's tree (repos.Entry without the import).
type Entry struct {
	Path, Mode, Object string
	Size               int64
}

const (
	modeSymlink   = "120000"
	modeSubmodule = "160000"
)

// PreviousReview is the deciding review of an earlier submission, as sent to the model.
type PreviousReview struct {
	Number          int      // the submission's number
	Kind, Verdict   string   // ai | human | server_ai; passed | needs_work
	UnmetObjectives []string // ids
	UnmetChecks     []string // refs "<objective>#<index>", server_ai reviews only
	Summary         string
}

// ChoosePrevious returns the deciding review of the nearest submission before number that has one;
// candidates are the deciding reviews of the attempt's submissions in any order.
func ChoosePrevious(number int, candidates []PreviousReview) *PreviousReview {
	var best *PreviousReview
	for i := range candidates {
		c := &candidates[i]
		if c.Number < number && (best == nil || c.Number > best.Number) {
			best = c
		}
	}
	return best
}

// Material is everything a review reads, already loaded by the shell except the blobs.
type Material struct {
	Kata             string // "alice/go-worker-pool"
	KataTitle        string
	Version          string // "v1.2.0"
	AttemptName      string // "go-worker-pool-1"
	SubmissionNumber int
	VersionCommit    string
	SubmissionCommit string
	Objectives       []Objective
	// LearnerInstructions and TeacherInstructions are the version's resolved instruction texts;
	// TeacherInstructions is "" when the kata has none.
	LearnerInstructions string
	TeacherInstructions string
	// LearnerFile and TeacherFile are the instruction files' paths ("" when inline or absent); they
	// name the fences. SpecialFiles are paths that are never starter files: the manifest names and
	// the instruction files.
	LearnerFile, TeacherFile string
	SpecialFiles             []string
	VersionEntries           []Entry
	SubmissionEntries        []Entry
	// Commits are the commits from the version to the submission, oldest first (the newest
	// MaxCommits of them); CommitsTotal counts them all.
	Commits      []Commit
	CommitsTotal int
	// Blob reads one blob of the attempt repository by id, as bytes.
	Blob      func(object string) ([]byte, error)
	Previous  *PreviousReview
	MaxTokens int
}

// MaxCommits is the most commits the input lists (questionnaires-in-git Decision 12).
const MaxCommits = 100

// Commit is one commit of the attempt's history: short id, author time, subject, changed paths and
// how many changed paths are not listed. Times and subjects are the learner's.
type Commit struct {
	Short   string
	Time    time.Time
	Subject string
	Paths   []string
	More    int
}

// TooLargeError: the required part does not fit the input limit (job code submission_too_large).
type TooLargeError struct {
	Needed, Allowed int
}

func (e *TooLargeError) Error() string {
	return fmt.Sprintf("the changed files need about %s tokens; this instance reviews at most %s",
		Thousands(e.Needed), Thousands(e.Allowed))
}

// Thousands formats n with a space every three digits: 71 200.
func Thousands(n int) string {
	s := fmt.Sprint(n)
	if n < 0 {
		return "-" + Thousands(-n)
	}
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// Input is the prompt of one review and what derivation needs to know about it.
type Input struct {
	Nonce            string
	System           string
	Stable, Volatile string
	Objectives       []Objective
	// Full maps each path sent in full (changed or starter file) to its number of lines.
	Full      map[string]int
	Info      InputInfo // Digest included
	Truncated bool      // optional material omitted or a changed file refused as too_large
	Omitted   []string  // paths and parts left out for the limit, for the input_truncated note
}

// sent is one fenced, numbered file.
type sent struct {
	path   string
	text   string // after StripInvisible, unnumbered
	fenced string
	lines  int
}

// numbered prefixes every line with its 1-based number and "| ".
func numbered(text string) (string, int) {
	lines := splitLines(text)
	var b strings.Builder
	for i, l := range lines {
		fmt.Fprintf(&b, "%5d| %s\n", i+1, l)
	}
	return b.String(), len(lines)
}

// builder collects the input while it is read.
type builder struct {
	m         Material
	nonce     string
	files     map[string]*InputFile
	invisible []Invisible
	read      map[string]string // object → accepted text, so a blob is read once
}

func (b *builder) fence(p, text string) string { return untrusted.Fence(b.nonce, p, text) }

// strip removes invisible characters and records the findings for p.
func (b *builder) strip(p, text string) string {
	clean, found := untrusted.StripInvisible(text)
	for _, f := range found {
		b.invisible = append(b.invisible, Invisible{Path: p, Rune: fmt.Sprintf("U+%04X", f.Rune), Count: f.Count,
			Lines: f.Lines})
	}
	return clean
}

// accept reads entry e when the untrusted-input rules allow it; it returns the text or a skip reason.
// Paths and sizes are checked before anything is downloaded.
func (b *builder) accept(e Entry) (string, string, error) {
	switch e.Mode {
	case modeSymlink:
		return "", SkipSymlink, nil
	case modeSubmodule:
		return "", SkipSubmodule, nil
	}
	if _, skip := untrusted.Accept(e.Path, nil); skip != "" {
		return "", skip, nil
	}
	if e.Size > untrusted.MaxFileBytes {
		return "", untrusted.SkipTooLarge, nil
	}
	if t, ok := b.read[e.Object]; ok {
		return t, "", nil
	}
	data, err := b.m.Blob(e.Object)
	if err != nil {
		return "", "", err
	}
	text, skip := untrusted.Accept(e.Path, data)
	if skip == "" {
		b.read[e.Object] = text
	}
	return text, skip, nil
}

// fullFile fences p's text with numbered lines.
func (b *builder) fullFile(p, text string) sent {
	clean := b.strip(p, text)
	num, n := numbered(clean)
	return sent{path: p, text: clean, fenced: b.fence(p, num), lines: n}
}

// Build turns m into the prompt of one review (design Decision 7): the required part (objectives and
// every accepted added or modified file in full) must fit m.MaxTokens or Build fails with
// *TooLargeError before any model call; optional material is then taken whole in order while it
// fits: the diff, the commit list, the learner instructions, the teacher instructions, the previous
// review and the unchanged files in path order. Nothing is cut within a file. Errors of m.Blob are returned as is.
func Build(m Material) (*Input, error) {
	b := &builder{m: m, nonce: untrusted.Nonce(), files: map[string]*InputFile{}, read: map[string]string{}}
	in := &Input{Nonce: b.nonce, System: System, Objectives: m.Objectives, Full: map[string]int{}}

	special := map[string]bool{}
	for _, p := range m.SpecialFiles {
		if p != "" {
			special[path.Clean(p)] = true
		}
	}
	ver := map[string]Entry{}
	for _, e := range m.VersionEntries {
		ver[e.Path] = e
	}
	sub := map[string]Entry{}
	for _, e := range m.SubmissionEntries {
		sub[e.Path] = e
	}
	var changed, deleted, unchanged []string
	for p, e := range sub {
		v, ok := ver[p]
		switch {
		case !ok:
			changed = append(changed, p)
			b.files[p] = &InputFile{Path: p, Status: StatusAdded}
		case v.Object != e.Object || v.Mode != e.Mode:
			changed = append(changed, p)
			b.files[p] = &InputFile{Path: p, Status: StatusModified}
		case !special[p]:
			unchanged = append(unchanged, p)
			b.files[p] = &InputFile{Path: p, Status: StatusUnchanged}
		}
	}
	for p := range ver {
		if _, ok := sub[p]; !ok {
			deleted = append(deleted, p)
			b.files[p] = &InputFile{Path: p, Status: StatusDeleted, Sent: SentListed}
		}
	}
	sort.Strings(changed)
	sort.Strings(deleted)
	sort.Strings(unchanged)

	// Required: the objectives and every accepted changed file.
	objectives := b.fence(m.Kata+"#objectives", b.strip(m.Kata+"#objectives", objectivesText(m)))
	var changedSent []sent
	for _, p := range changed {
		text, skip, err := b.accept(sub[p])
		if err != nil {
			return nil, err
		}
		if skip != "" {
			b.files[p].Sent, b.files[p].Reason = SentSkipped, skip
			if skip == untrusted.SkipTooLarge {
				in.Truncated = true
				in.Omitted = append(in.Omitted, p)
			}
			continue
		}
		s := b.fullFile(p, text)
		changedSent = append(changedSent, s)
		b.files[p].Sent = SentFull
		in.Full[p] = s.lines
	}
	// The lists name every path; reserve them as if every path were listed with the longest note.
	reserve := 300
	for p := range b.files {
		reserve += untrusted.EstimateTokens(p + ": omitted (input limit)\n")
	}
	needed := untrusted.EstimateTokens(System) + untrusted.EstimateTokens(objectives) + reserve
	for _, s := range changedSent {
		needed += untrusted.EstimateTokens(s.fenced)
	}
	budget := untrusted.Budget{Max: m.MaxTokens}
	if !budget.Take(needed) {
		return nil, &TooLargeError{Needed: needed, Allowed: m.MaxTokens}
	}

	// Optional, in order, each whole or omitted.
	take := func(text string) bool { return budget.Take(untrusted.EstimateTokens(text)) }
	omit := func(what string) { in.Truncated = true; in.Omitted = append(in.Omitted, what) }

	// (a) the diff of every modified file
	stats := map[string]FileDiff{}
	var diffs []FileDiff
	remaining := MaxDiffLines
	for _, s := range changedSent {
		if b.files[s.path].Status != StatusModified {
			continue
		}
		old, skip, err := b.accept(ver[s.path])
		if err != nil {
			return nil, err
		}
		if skip != "" {
			continue // the old side is not text: nothing to diff, the full text is above
		}
		old = b.strip(s.path, old)
		d := Diff(s.path, m.Version, fmt.Sprintf("submission/%d", m.SubmissionNumber), old, s.text, max(remaining, 0))
		if !d.TooManyChanges {
			remaining -= d.Added + d.Removed
		}
		stats[s.path] = d
		diffs = append(diffs, d)
	}
	var diffBlock string
	if len(diffs) > 0 {
		if dt := JoinDiffs(diffs); dt != "" {
			diffBlock = b.fence("diff", dt)
			if take(diffBlock) {
				in.Info.Parts.Diff = true
			} else {
				diffBlock = ""
				omit("diff")
			}
		}
	}
	// (a2) the commits from the version to the submission
	var commitsBlock string
	if len(m.Commits) > 0 {
		commitsBlock = b.fence("commits", b.strip("commits", commitsText(m)))
		if take(commitsBlock) {
			in.Info.Parts.Commits = true
		} else {
			commitsBlock = ""
			omit("commit list")
		}
	}
	// (b) learner and (c) teacher instructions
	var learner, teacher string
	if t := strings.TrimSpace(m.LearnerInstructions); t != "" {
		learner = b.fence(orDefault(m.LearnerFile, "learner-instructions"), b.strip(orDefault(m.LearnerFile, "learner instructions"), m.LearnerInstructions))
		if take(learner) {
			in.Info.Parts.LearnerInstructions = true
		} else {
			learner = ""
			omit("learner instructions")
		}
	}
	if t := strings.TrimSpace(m.TeacherInstructions); t != "" {
		teacher = b.fence(orDefault(m.TeacherFile, "teacher-instructions"), b.strip(orDefault(m.TeacherFile, "teacher instructions"), m.TeacherInstructions))
		if take(teacher) {
			in.Info.Parts.TeacherInstructions = true
		} else {
			teacher = ""
			omit("teacher instructions")
		}
	}
	// (d) the previous deciding review
	var previous string
	if p := m.Previous; p != nil {
		rp := fmt.Sprintf("review/submission-%d", p.Number)
		previous = b.fence(rp, b.strip(rp, previousText(p)))
		if take(previous) {
			in.Info.Parts.PreviousReview = true
		} else {
			previous = ""
			omit("previous review")
		}
	}
	// (e) unchanged starter files in path order; a file that cannot fit is not downloaded
	var starters []sent
	for _, p := range unchanged {
		e := sub[p]
		if _, skip := untrusted.Accept(p, nil); skip == "" && e.Mode != modeSymlink && e.Mode != modeSubmodule &&
			e.Size <= untrusted.MaxFileBytes && estimateBytes(e.Size) > m.MaxTokens-budget.Used() {
			b.files[p].Sent = SentOmitted
			omit(p)
			continue
		}
		text, skip, err := b.accept(e)
		if err != nil {
			return nil, err
		}
		if skip != "" {
			b.files[p].Sent, b.files[p].Reason = SentSkipped, skip
			continue
		}
		s := b.fullFile(p, text)
		if !take(s.fenced) {
			b.files[p].Sent = SentOmitted
			omit(p)
			continue
		}
		starters = append(starters, s)
		b.files[p].Sent = SentFull
		in.Full[p] = s.lines
	}

	in.Stable = stableText(m, objectives, learner, teacher)
	in.Volatile = b.volatileText(changed, deleted, stats, changedSent, diffBlock, commitsBlock, previous, starters)

	// Info: files in path order, invisible findings, digest over what was sent.
	paths := make([]string, 0, len(b.files))
	for p := range b.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	in.Info.Files = make([]InputFile, 0, len(paths))
	for _, p := range paths {
		in.Info.Files = append(in.Info.Files, *b.files[p])
	}
	in.Info.Invisible = b.invisible
	if in.Info.Invisible == nil {
		in.Info.Invisible = []Invisible{}
	}
	in.Info.VersionCommit, in.Info.SubmissionCommit = m.VersionCommit, m.SubmissionCommit
	in.Info.MaxTokens = m.MaxTokens
	in.Info.Tokens = untrusted.EstimateTokens(in.System) + untrusted.EstimateTokens(in.Stable) +
		untrusted.EstimateTokens(in.Volatile)
	in.Info.Digest = digest(m, in)
	return in, nil
}

// digest is sha256 over the prompt version, both commits and the sent texts with the nonce taken
// out, so the same input gives the same digest.
func digest(m Material, in *Input) string {
	h := sha256.New()
	for _, s := range []string{PromptVersion, m.VersionCommit, m.SubmissionCommit, in.System,
		strings.ReplaceAll(in.Stable, in.Nonce, ""), strings.ReplaceAll(in.Volatile, in.Nonce, "")} {
		fmt.Fprintf(h, "%d:%s\n", len(s), s)
	}
	return "sha256:" + hex.EncodeToString(h.Sum(nil))
}

// estimateBytes is untrusted.EstimateTokens of a text of n bytes, before it is read.
func estimateBytes(n int64) int { return int((n*2 + 6) / 7) }

// orDefault is p, or fallback when p is "".
func orDefault(p, fallback string) string {
	if p != "" {
		return p
	}
	return fallback
}

// objectivesText lists the kata title, then each objective with its checks as "<id>#<index>: text".
func objectivesText(m Material) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Title: %s\n", m.KataTitle)
	for _, o := range m.Objectives {
		fmt.Fprintf(&b, "%s: %s\n", o.ID, o.Title)
		for i, c := range o.Checks {
			fmt.Fprintf(&b, "  %s#%d: %s\n", o.ID, i, c)
		}
	}
	return b.String()
}

// commitsText lists the commits one per line: short id, author time, subject and the changed paths in
// brackets, after a note when older commits are left out.
func commitsText(m Material) string {
	var b strings.Builder
	if m.CommitsTotal > len(m.Commits) {
		fmt.Fprintf(&b, "(the newest %d of %d commits; %d older ones are not listed)\n", len(m.Commits), m.CommitsTotal, m.CommitsTotal-len(m.Commits))
	}
	for _, c := range m.Commits {
		paths := strings.Join(c.Paths, ", ")
		if c.More > 0 {
			paths += fmt.Sprintf(", and %d more", c.More)
		}
		fmt.Fprintf(&b, "%s %s %s  [%s]\n", c.Short, c.Time.UTC().Format(time.RFC3339), c.Subject, paths)
	}
	return b.String()
}

func previousText(p *PreviousReview) string {
	var b strings.Builder
	unmet := "none"
	if len(p.UnmetObjectives) > 0 {
		unmet = strings.Join(p.UnmetObjectives, ", ")
	}
	fmt.Fprintf(&b, "Unmet objectives: %s\n", unmet)
	if len(p.UnmetChecks) > 0 {
		fmt.Fprintf(&b, "Unmet checks: %s\n", strings.Join(p.UnmetChecks, ", "))
	}
	fmt.Fprintf(&b, "Summary: %s\n", p.Summary)
	return b.String()
}

// stableText is the kata part: the same for every submission of the version except for the nonce.
// The kata title is author text, so it is inside the objectives fence, not in the heading.
func stableText(m Material, objectives, learner, teacher string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Kata %s, version %s\n\n## Objectives and checks\n%s\n", m.Kata, m.Version, objectives)
	if learner != "" {
		fmt.Fprintf(&b, "\n## Learner instructions\n%s\n", learner)
	}
	if teacher != "" {
		fmt.Fprintf(&b, "\n## Teacher notes\n%s\n", teacher)
	}
	return b.String()
}

// volatileText is the submission part. Paths are learner-chosen, so every list of them is fenced.
func (b *builder) volatileText(changed, deleted []string, stats map[string]FileDiff, changedSent []sent,
	diffBlock, commitsBlock, previous string, starters []sent) string {
	m := b.m
	var sb strings.Builder
	commit := m.SubmissionCommit
	if len(commit) > 12 {
		commit = commit[:12]
	}
	fmt.Fprintf(&sb, "# Submission %d of attempt %s (commit %s)\n\n", m.SubmissionNumber, m.AttemptName, commit)

	var list strings.Builder
	for _, p := range changed {
		f := b.files[p]
		if d, ok := stats[p]; ok && f.Status == StatusModified {
			fmt.Fprintf(&list, "%s %s (+%d −%d)\n", f.Status, p, d.Added, d.Removed)
		} else {
			fmt.Fprintf(&list, "%s %s\n", f.Status, p)
		}
	}
	for _, p := range deleted {
		fmt.Fprintf(&list, "deleted %s\n", p)
	}
	if list.Len() == 0 {
		list.WriteString("no files changed\n")
	}
	fmt.Fprintf(&sb, "## Files changed against %s\n%s\n\n", m.Version, b.fence("files", list.String()))

	sb.WriteString("## Changed files (full text, numbered lines)\n")
	if len(changedSent) == 0 {
		sb.WriteString("(none)\n")
	}
	for _, s := range changedSent {
		sb.WriteString(s.fenced + "\n")
	}
	if diffBlock != "" {
		fmt.Fprintf(&sb, "\n## Diff against %s\n%s\n", m.Version, diffBlock)
	}
	if commitsBlock != "" {
		fmt.Fprintf(&sb, "\n## Commits from %s to submission %d (oldest first; subject lines only; times and subjects are the learner's)\n%s\n",
			m.Version, m.SubmissionNumber, commitsBlock)
	}
	if previous != "" && m.Previous != nil {
		fmt.Fprintf(&sb, "\n## Previous review (submission %d, deciding, %s, %s)\n%s\n", m.Previous.Number,
			m.Previous.Kind, m.Previous.Verdict, previous)
	}
	if len(starters) > 0 {
		fmt.Fprintf(&sb, "\n## Unchanged files of the version\n")
		for _, s := range starters {
			sb.WriteString(s.fenced + "\n")
		}
	}
	var not strings.Builder
	paths := make([]string, 0, len(b.files))
	for p := range b.files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		switch f := b.files[p]; f.Sent {
		case SentSkipped:
			fmt.Fprintf(&not, "- %s: %s\n", p, f.Reason)
		case SentOmitted:
			fmt.Fprintf(&not, "- %s: omitted (input limit)\n", p)
		}
	}
	if not.Len() > 0 {
		fmt.Fprintf(&sb, "\n## Not included\n%s\n", b.fence("not-included", not.String()))
	}
	if len(b.invisible) > 0 {
		var inv strings.Builder
		for _, f := range b.invisible {
			fmt.Fprintf(&inv, "- %s: %s ×%d on %s\n", f.Path, f.Rune, f.Count, linesText(f.Lines))
		}
		fmt.Fprintf(&sb, "\n## Removed invisible characters\n%s\n", b.fence("invisible", inv.String()))
	}
	return sb.String()
}

func linesText(lines []int) string {
	parts := make([]string, len(lines))
	for i, l := range lines {
		parts[i] = fmt.Sprint(l)
	}
	if len(lines) == 1 {
		return "line " + parts[0]
	}
	return "lines " + strings.Join(parts, ", ")
}
