package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/questionnaires/form"
)

// Kata quizzes and the workspace journal (questionnaires-in-git): the CLI copies a version's
// quizzes into the attempt as answers/<id>.yaml, sends a quiz from its answer file, writes the
// answers back and commits that file alone, checks answer files in status and submit, and writes
// ad-hoc questionnaires to journal/ of the workspace. The server writes into no repository.

// versionQuiz is one entry of a version's quizzes as the api serves it.
type versionQuiz struct {
	ID   string        `json:"id"`
	When manifest.When `json:"when"`
	File string        `json:"file"`
	manifest.QuizBody
}

func (q versionQuiz) quiz() manifest.Quiz {
	body := q.QuizBody
	return manifest.Quiz{ID: q.ID, File: q.File, When: q.When, Body: &body}
}

// versionQuizzes reads the quizzes of the version a is at.
func (c *ctx) versionQuizzes(s *session, a attemptItem) ([]manifest.Quiz, error) {
	var v struct {
		Quizzes []versionQuiz `json:"quizzes"`
	}
	path := "/api/v1/katas/" + url.PathEscape(a.Kata.Owner) + "/" + url.PathEscape(a.Kata.Name) + "/versions/" + url.PathEscape(a.Version)
	if err := s.do(c.Ctx, http.MethodGet, path, nil, nil, &v); err != nil {
		return nil, err
	}
	out := make([]manifest.Quiz, len(v.Quizzes))
	for i, q := range v.Quizzes {
		out[i] = q.quiz()
	}
	return out, nil
}

// whenText is a quiz's moment as output says it.
func whenText(w manifest.When) string {
	switch w {
	case manifest.BeforeWork:
		return "asked before work"
	case manifest.BeforeSubmit:
		return "asked before the first submission"
	case manifest.AfterPass:
		return "asked after the attempt passed"
	}
	return "asked " + string(w)
}

// quizDue reports whether q's moment has come for a: before_work always, before_submit before the
// attempt's first submission, after_pass once it passed.
func quizDue(q manifest.Quiz, a attemptItem) bool {
	switch q.When {
	case manifest.BeforeWork:
		return true
	case manifest.BeforeSubmit:
		return a.SubmissionCount == 0
	case manifest.AfterPass:
		return a.Status == "passed"
	}
	return false
}

func sendCommand(quizID string) string {
	return "katalog questionnaire create --from " + manifest.AnswerPath(quizID)
}

// writeAnswerFiles writes answers/<id>.yaml with empty answers for every quiz of the version that
// has no such file in the clone at dir, and commits the new files as one commit. Failures are
// warnings: the clone stays usable. It returns the version's quizzes (nil when unreadable).
func (c *ctx) writeAnswerFiles(s *session, a attemptItem, dir string) []manifest.Quiz {
	if a.Kata.Available != nil && !*a.Kata.Available {
		return nil
	}
	quizzes, err := c.versionQuizzes(s, a)
	if err != nil {
		c.warn("could not read the quizzes of %s %s: %s", a.kataRef(), a.Version, err)
		return nil
	}
	var wrote []string
	for _, q := range quizzes {
		rel := manifest.AnswerPath(q.ID)
		p := filepath.Join(dir, filepath.FromSlash(rel))
		if _, err := os.Lstat(p); err == nil || !errors.Is(err, fs.ErrNotExist) {
			continue // never overwrite, also not an empty file
		}
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			c.warn("could not write %s: %s", rel, err)
			continue
		}
		if err := os.WriteFile(p, manifest.NewAnswerFile(q, a.kataRef(), a.Version).Render(), 0o644); err != nil {
			c.warn("could not write %s: %s", rel, err)
			continue
		}
		wrote = append(wrote, rel)
	}
	if len(wrote) == 0 {
		return quizzes
	}
	if err := c.commitOnly(dir, "Add quiz answer files", "", wrote...); err != nil {
		c.warn("wrote %s but could not commit them (%s); commit them yourself: git add answers && git commit -m 'Add quiz answer files'",
			strings.Join(wrote, ", "), err)
	}
	return quizzes
}

// commitOnly commits exactly paths (relative to the clone's top dir) with subject and an optional
// trailer, leaving every other change of the working tree and the index as it was. It does not
// push. Git's output goes to stderr only on failure.
func (c *ctx) commitOnly(dir, subject, trailer string, paths ...string) error {
	add := append([]string{"add", "--"}, paths...)
	if _, err := c.quietGit(dir, add...); err != nil {
		return err
	}
	args := []string{"commit", "-q", "--only", "-m", subject}
	if trailer != "" {
		args = append(args, "-m", trailer)
	}
	args = append(append(args, "--"), paths...)
	var errb bytes.Buffer
	q := *c
	q.Stderr = &errb
	if _, err := q.git(dir, args...); err != nil {
		if msg := strings.TrimSpace(errb.String()); msg != "" {
			return fmt.Errorf("%s", lastLine(msg))
		}
		return err
	}
	return nil
}

func lastLine(s string) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// quizCheck is one quiz's answer file as status and submit report it.
type quizCheck struct {
	ID       string               `json:"id"`
	When     manifest.When        `json:"when"`
	Path     string               `json:"path"`
	State    manifest.AnswerState `json:"state"`
	Due      bool                 `json:"due"` // its moment has come and it is not answered
	Problems []manifest.Problem   `json:"problems"`
}

// checkQuizzes checks every quiz's answer file in the clone at dir against the version's quizzes.
// A failure to read the quizzes is a warning and yields nil.
func (c *ctx) checkQuizzes(s *session, a attemptItem, dir string) []quizCheck {
	if dir == "" {
		return nil
	}
	if a.Kata.Available != nil && !*a.Kata.Available {
		return nil // the kata was made private: its version, and so its quizzes, cannot be read
	}
	quizzes, err := c.versionQuizzes(s, a)
	if err != nil {
		c.warn("could not read the quizzes of %s %s: %s", a.kataRef(), a.Version, err)
		return nil
	}
	out := []quizCheck{}
	for _, q := range quizzes {
		rel := manifest.AnswerPath(q.ID)
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			data = nil
		}
		r := manifest.CheckAnswerFile(rel, data, q, a.kataRef(), a.Version)
		qc := quizCheck{ID: q.ID, When: q.When, Path: rel, State: r.State, Problems: r.Problems}
		if qc.Problems == nil {
			qc.Problems = []manifest.Problem{}
		}
		qc.Due = r.State != manifest.StateAnswered && quizDue(q, a)
		out = append(out, qc)
	}
	return out
}

// quizLines renders the checks: each problem with file, line and question, and each due quiz that
// is not answered with the command that sends it.
func quizLines(checks []quizCheck) []string {
	var lines []string
	for _, q := range checks {
		for _, p := range q.Problems {
			lines = append(lines, p.Error())
		}
		if q.Due {
			what := "is not answered"
			switch q.State {
			case manifest.StateMissing:
				what = "has no answer file (katalog resume writes it)"
			case manifest.StatePartial:
				what = "is not fully answered"
			}
			lines = append(lines, fmt.Sprintf("quiz %s (%s) %s: %s", q.ID, whenText(q.When), what, sendCommand(q.ID)))
		}
	}
	return lines
}

// dueQuizLines names the quizzes due for a after start or resume, from the clone at dir.
func dueQuizLines(quizzes []manifest.Quiz, a attemptItem, dir string) []string {
	var lines []string
	for _, q := range quizzes {
		if !quizDue(q, a) {
			continue
		}
		rel := manifest.AnswerPath(q.ID)
		data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			data = nil
		}
		if manifest.CheckAnswerFile(rel, data, q, a.kataRef(), a.Version).State == manifest.StateAnswered {
			continue
		}
		lines = append(lines, fmt.Sprintf("Quiz %s (%s) is not answered yet; send it: %s", q.ID, whenText(q.When), sendCommand(q.ID)))
	}
	return lines
}

// ---- answer files: send and write back ----

// answerFileAt reads the answer file at p (relative to the working directory) and the top dir of
// the git working tree holding it; errors are the command's.
func (c *ctx) answerFileAt(p string) (abs, top string, f *manifest.AnswerFile, err error) {
	abs = p
	if !filepath.IsAbs(abs) {
		abs = filepath.Join(c.Dir, p)
	}
	data, err := os.ReadFile(abs)
	if err != nil {
		return "", "", nil, failErr("not_found", "cannot read the answer file: %s", err)
	}
	f, err = manifest.ParseAnswerFile(data)
	if err != nil {
		return "", "", nil, failErr("bad_answer_file", "%s: %s", c.relPath(abs), err).
			withHint("fix it, or delete it and run katalog resume <attempt> to write it again")
	}
	out, gerr := c.quietGit(filepath.Dir(abs), "rev-parse", "--show-toplevel")
	if gerr != nil {
		if isGitMissing(gerr) {
			return "", "", nil, gerr
		}
		return abs, "", f, nil
	}
	return abs, strings.TrimSpace(out), f, nil
}

// attemptOfClone is the learner's attempt whose clone has its top level at top.
func (c *ctx) attemptOfClone(s *session, top string) (attemptItem, error) {
	if top == "" {
		return attemptItem{}, errNotInAttempt()
	}
	_, owner, name, err := c.originRepo(s.instance, top)
	if err != nil {
		return attemptItem{}, err
	}
	if owner == "" {
		return attemptItem{}, errNotInAttempt()
	}
	_, items, err := listAttempts(s, "", "include")
	if err != nil {
		return attemptItem{}, err
	}
	for _, a := range items {
		if a.Learner == owner && a.Name == name {
			return a, nil
		}
	}
	return attemptItem{}, errNotInAttempt()
}

// fullQuestionnaire is the api's questionnaire object as write-back and the journal need it.
type fullQuestionnaire struct {
	ID          string                     `json:"id"`
	Title       string                     `json:"title"`
	Intro       string                     `json:"intro"`
	Status      string                     `json:"status"`
	Client      *string                    `json:"client"`
	Quiz        *string                    `json:"quiz"`
	Attempt     *string                    `json:"attempt"`
	Kata        *string                    `json:"kata"`
	Questions   []form.Question            `json:"questions"`
	CreatedAt   time.Time                  `json:"createdAt"`
	SubmittedAt *time.Time                 `json:"submittedAt"`
	Answers     map[string]json.RawMessage `json:"answers"`
}

func (c *ctx) getQuestionnaire(s *session, id string) (json.RawMessage, *fullQuestionnaire, error) {
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodGet, "/api/v1/questionnaires/"+url.PathEscape(id), nil, nil, &raw); err != nil {
		return nil, nil, err
	}
	var q fullQuestionnaire
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, nil, unreachableErr("unexpected questionnaire answer: %s", err)
	}
	return raw, &q, nil
}

// writeResult is what a write-back or journal entry did, for the output and --json.
type writeResult struct {
	File   string `json:"file"`
	Commit string `json:"commit,omitempty"`
}

// writeBack applies the final questionnaire q to the answer file at abs in the working tree top:
// submitted → every answer, submittedAt and the questionnaire id, then a commit of that file alone
// (unless noCommit); ended without answers → questionnaire null; still open → nothing. It refuses,
// leaving the file as it was, when the quiz differs, when the file already holds an answer, and
// when the file is not in a git working tree.
func (c *ctx) writeBack(abs, top string, q *fullQuestionnaire, noCommit bool) (*writeResult, error) {
	data, err := os.ReadFile(abs)
	if err != nil {
		return nil, failErr("not_found", "cannot read the answer file: %s", err)
	}
	f, err := manifest.ParseAnswerFile(data)
	if err != nil {
		return nil, failErr("bad_answer_file", "%s: %s", c.relPath(abs), err)
	}
	rel := c.relPath(abs)
	switch {
	case top == "":
		return nil, failErr("not_in_git", "%s is not in a git working tree; nothing was written", rel)
	case q.Quiz == nil || *q.Quiz != f.Quiz:
		other := "no kata quiz"
		if q.Quiz != nil {
			other = "the quiz " + *q.Quiz
		}
		return nil, failErr("quiz_mismatch", "%s is the answer file of the quiz %s, but questionnaire %s is %s; nothing was written", rel, f.Quiz, q.ID, other)
	}
	switch q.Status {
	case "submitted":
	case "open":
		return nil, nil
	default: // declined, cancelled, expired: the file stays unanswered
		if f.Questionnaire == "" {
			return nil, nil
		}
		f.Questionnaire = ""
		if err := replaceFile(abs, f.Render()); err != nil {
			return nil, failErr("write_failed", "%s: %s", rel, err)
		}
		return &writeResult{File: rel}, nil
	}
	var typed []string
	for _, aq := range f.Questions {
		if manifest.HasAnswer(aq.Answer) {
			typed = append(typed, fmt.Sprintf("  %s  %s", aq.ID, answerText(aq.Answer)))
		}
	}
	if typed != nil {
		var sent []string
		for _, aq := range f.Questions {
			if v, ok := q.Answers[aq.ID]; ok {
				sent = append(sent, fmt.Sprintf("  %s  %s", aq.ID, answerText(v)))
			}
		}
		return nil, failErr("answers_present", "%s already holds answers; nothing was written.\nIn the file:\n%s\nSubmitted in questionnaire %s:\n%s",
			rel, strings.Join(typed, "\n"), q.ID, strings.Join(sent, "\n")).
			withHint("keep one set: clear the answer fields and run katalog questionnaire get %s --write %s, or keep the file as it is", q.ID, rel)
	}
	for i := range f.Questions {
		if v, ok := q.Answers[f.Questions[i].ID]; ok && manifest.HasAnswer(v) {
			f.Questions[i].Answer = v
		}
	}
	f.Questionnaire, f.SubmittedAt = q.ID, q.SubmittedAt
	if err := replaceFile(abs, f.Render()); err != nil {
		return nil, failErr("write_failed", "%s: %s", rel, err)
	}
	res := &writeResult{File: rel}
	if noCommit {
		return res, nil
	}
	inTree, err := filepath.Rel(top, abs)
	if err != nil {
		return nil, failErr("not_in_git", "%s: %s", rel, err)
	}
	if err := c.commitOnly(top, "Answer quiz "+f.Quiz, "Katalog-Questionnaire: "+q.ID, filepath.ToSlash(inTree)); err != nil {
		return nil, failErr("commit_failed", "wrote %s but could not commit it: %s", rel, err).
			withHint("commit it yourself before any other change: git commit --only -m 'Answer quiz %s' -- %s", f.Quiz, filepath.ToSlash(inTree))
	}
	if out, err := c.quietGit(top, "rev-parse", "--short", "HEAD"); err == nil {
		res.Commit = strings.TrimSpace(out)
	}
	return res, nil
}

// replaceFile replaces p by data atomically, keeping p's permissions (0644 for a new file).
func replaceFile(p string, data []byte) error {
	perm := os.FileMode(0o644)
	if fi, err := os.Stat(p); err == nil {
		perm = fi.Mode().Perm()
	}
	return writeFileAtomic(filepath.Dir(p), filepath.Base(p), data, perm)
}

// recordQuestionnaire sets the answer file's questionnaire to id (not committed), so that a later
// questionnaire wait --from finds it.
func recordQuestionnaire(abs, id string) error {
	data, err := os.ReadFile(abs)
	if err != nil {
		return err
	}
	f, err := manifest.ParseAnswerFile(data)
	if err != nil {
		return err
	}
	if f.Questionnaire == id {
		return nil
	}
	f.Questionnaire = id
	return replaceFile(abs, f.Render())
}

// ---- journal ----

var topicRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

// journalTarget checks --journal's preconditions before any api request: the nearest workspace
// clone, and the topics.
func (c *ctx) journalTarget(topics []string) (string, error) {
	if len(topics) > manifest.MaxJournalTopics {
		return "", usageErr("at most %d --topic", manifest.MaxJournalTopics)
	}
	for _, t := range topics {
		if len(t) > 40 || !topicRE.MatchString(t) {
			return "", usageErr("--topic %q: want a slug of lowercase letters, digits and single hyphens, at most 40 characters", t)
		}
	}
	root, ws, err := findWorkspace(c.Dir)
	if err != nil {
		return "", err
	}
	if ws == nil {
		return "", failErr("not_in_workspace", "not_in_workspace: --journal needs a Katalog workspace clone (no .katalog/workspace.json here or above); nothing was created").
			withHint("run it in your workspace folder")
	}
	return root, nil
}

// titleSlug is the title's lowercase letters and digits joined by single hyphens, at most 40
// characters.
func titleSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		ok := r >= 'a' && r <= 'z' || r >= '0' && r <= '9'
		switch {
		case ok:
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
		default:
			dash = true
		}
	}
	s := b.String()
	if len(s) > 40 {
		s = strings.TrimRight(s[:40], "-")
	}
	if s == "" {
		s = "questionnaire"
	}
	return s
}

// journalPath is journal/<date of submission, UTC>-<first 8 hex digits of the id>-<title slug>.yaml.
func journalPath(q *fullQuestionnaire) string {
	at := q.CreatedAt
	if q.SubmittedAt != nil {
		at = *q.SubmittedAt
	}
	id := strings.ReplaceAll(q.ID, "-", "")
	if len(id) > 8 {
		id = id[:8]
	}
	return "journal/" + at.UTC().Format("2006-01-02") + "-" + id + "-" + titleSlug(q.Title) + ".yaml"
}

// journal writes the submitted questionnaire q to the workspace clone at root and commits that file
// alone. Other states are not journaled (nil result).
func (c *ctx) journal(s *session, root string, q *fullQuestionnaire, topics []string) (*writeResult, error) {
	if q.Status != "submitted" {
		return nil, nil
	}
	e := &manifest.JournalEntry{FormatVersion: 1, Questionnaire: q.ID, Title: q.Title, Intro: q.Intro,
		Topics: append([]string{}, topics...), CreatedAt: q.CreatedAt}
	if q.Client != nil {
		e.Client = *q.Client
	}
	if q.SubmittedAt != nil {
		e.SubmittedAt = *q.SubmittedAt
	}
	if q.Kata != nil {
		e.Kata = *q.Kata
	}
	if q.Attempt != nil {
		e.Attempt = *q.Attempt
		if _, items, err := listAttempts(s, "", "include"); err == nil {
			for _, a := range items {
				if strings.EqualFold(a.ID, *q.Attempt) {
					e.Attempt = a.Name
					if e.Kata == "" {
						e.Kata = a.kataRef()
					}
				}
			}
		}
	}
	for _, qq := range q.Questions {
		aq := manifest.AnsweredQuestion{Question: qq}
		if v, ok := q.Answers[qq.ID]; ok && manifest.HasAnswer(v) {
			aq.Answer = v
		}
		e.Questions = append(e.Questions, aq)
	}
	rel := journalPath(q)
	abs := filepath.Join(root, filepath.FromSlash(rel))
	if old, err := os.ReadFile(abs); err == nil && bytes.Equal(old, e.Render()) {
		return &writeResult{File: c.relPath(abs)}, nil // journaled before
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
		return nil, failErr("write_failed", "%s", err)
	}
	if err := replaceFile(abs, e.Render()); err != nil {
		return nil, failErr("write_failed", "%s: %s", rel, err)
	}
	res := &writeResult{File: c.relPath(abs)}
	if err := c.commitOnly(root, "Journal: "+q.Title, "", rel); err != nil {
		return nil, failErr("commit_failed", "wrote %s but could not commit it: %s", res.File, err).
			withHint("commit it yourself: git commit --only -m 'Journal: %s' -- %s", q.Title, rel)
	}
	if out, err := c.quietGit(root, "rev-parse", "--short", "HEAD"); err == nil {
		res.Commit = strings.TrimSpace(out)
	}
	return res, nil
}
