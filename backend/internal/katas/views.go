package katas

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// The JSON views of design.md Decisions 9 and 10: camelCase, lists never null.

type LatestRef struct {
	Version     string    `json:"version"`
	Commit      string    `json:"commit"`
	PublishedAt time.Time `json:"publishedAt"`
}

// Meta is the catalogue-card metadata of one version; a draft has none (nil pointer, fields absent).
type Meta struct {
	Title            string   `json:"title"`
	Summary          string   `json:"summary"`
	License          string   `json:"license"`
	Languages        []string `json:"languages"`
	Tools            []string `json:"tools"`
	Topics           []string `json:"topics"`
	Difficulty       string   `json:"difficulty"`
	EstimatedMinutes int      `json:"estimatedMinutes"`
}

type Summary struct {
	ID    uuid.UUID `json:"id"`
	Owner string    `json:"owner"`
	Name  string    `json:"name"`
	Draft bool      `json:"draft"`
	// Visibility: signed_in (published), private (a draft, or a published kata made private).
	Visibility repos.Visibility `json:"visibility"`
	*Meta
	LatestVersion *LatestRef `json:"latestVersion"`
	Stars         int        `json:"stars"`
	Stats         Stats      `json:"stats"`
}

type AuthorView struct {
	Name  string `json:"name"`
	Email string `json:"email,omitempty"`
	URL   string `json:"url,omitempty"`
}

type ObjectiveView struct {
	ID          string   `json:"id"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Checks      []string `json:"checks,omitempty"`
}

// DetailMeta is what a kata page adds to the card; emails and checks only for signed-in callers.
type DetailMeta struct {
	Authors          []AuthorView    `json:"authors"`
	Prerequisites    []string        `json:"prerequisites"`
	Objectives       []ObjectiveView `json:"objectives"`
	SuggestedPersona string          `json:"suggestedPersona,omitempty"`
}

type Detail struct {
	Summary
	ShortID   string    `json:"shortId"`
	ShortURL  string    `json:"shortUrl"`
	CloneURL  string    `json:"cloneUrl"`
	CreatedAt time.Time `json:"createdAt"`
	Starred   bool      `json:"starred,omitempty"` // only for a signed-in requester who starred it
	// Checked: the latest version passed the instance's kata check (kata-checks design.md Decision 11).
	Checked bool `json:"checked"`
	*DetailMeta
}

// Stats counts the attempts at every version of a kata; public, it names no learner.
type Stats struct {
	AttemptsStarted int `json:"attemptsStarted"`
	AttemptsPassed  int `json:"attemptsPassed"`
	// OpenReviewRequests: the kata's review requests in state open.
	OpenReviewRequests int `json:"openReviewRequests"`
}

// VersionItem is one version of the versions list. State and Unchecked for everyone; Check (the
// version's newest check), WaitReason and Released only for writers and admins (kata-checks design.md
// Decision 7). PublishedAt is nil while the version is not published.
type VersionItem struct {
	Version     string          `json:"version"`
	Commit      string          `json:"commit"`
	PublishedAt *time.Time      `json:"publishedAt"`
	Title       string          `json:"title"`
	State       string          `json:"state"`
	Unchecked   bool            `json:"unchecked"`
	Check       *VersionCheck   `json:"check,omitempty"`
	WaitReason  *string         `json:"waitReason,omitempty"`
	Released    *VersionRelease `json:"released,omitempty"`
}

// VersionCheck is a version's newest check, for writers and admins.
type VersionCheck struct {
	ID         uuid.UUID        `json:"id"`
	State      string           `json:"state"`
	Outcome    *string          `json:"outcome"`
	HoldReason *string          `json:"holdReason"` // safety | quality for outcome flagged, else null
	Counts     katacheck.Counts `json:"counts"`
	WaitReason *string          `json:"waitReason"`
}

type InstructionsView struct {
	Learner string  `json:"learner"`
	Teacher *string `json:"teacher,omitempty"`
}

// VersionView is one version with its content (signed-in only, so authors and checks are full).
type VersionView struct {
	Version     string        `json:"version"`
	Commit      string        `json:"commit"`
	PublishedAt *time.Time    `json:"publishedAt"`
	State       string        `json:"state"`
	Unchecked   bool          `json:"unchecked"`
	Check       *VersionCheck `json:"check,omitempty"`
	Meta
	*DetailMeta
	Instructions InstructionsView `json:"instructions"`
	// Quizzes are the version's kata quizzes, [] for none (questionnaires-in-git Decision 6).
	Quizzes []QuizView `json:"quizzes"`
}

// QuizView is a kata quiz of a version: its manifest entry, the answer file the learner's CLI
// writes for it, and its questionnaire body.
type QuizView struct {
	ID         string        `json:"id"`
	When       manifest.When `json:"when"`
	File       string        `json:"file"`
	AnswerPath string        `json:"answerPath"`
	manifest.QuizBody
}

func nz(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func newMeta(m *manifest.Manifest) *Meta {
	return &Meta{Title: m.Title, Summary: m.Summary, License: m.License, Languages: nz(m.Languages),
		Tools: nz(m.Tools), Topics: nz(m.Topics), Difficulty: string(m.Difficulty), EstimatedMinutes: m.EstimatedMinutes}
}

func newDetailMeta(m *manifest.Manifest, full bool) *DetailMeta {
	d := &DetailMeta{Authors: []AuthorView{}, Prerequisites: nz(m.Prerequisites), Objectives: []ObjectiveView{},
		SuggestedPersona: m.SuggestedPersona}
	for _, a := range m.Authors {
		v := AuthorView{Name: a.Name, URL: a.URL}
		if full {
			v.Email = a.Email
		}
		d.Authors = append(d.Authors, v)
	}
	for _, o := range m.Objectives {
		v := ObjectiveView{ID: o.ID, Title: o.Title, Description: o.Description}
		if full {
			v.Checks = nz(o.Checks)
		}
		d.Objectives = append(d.Objectives, v)
	}
	return d
}

func newVersionView(v *KataVersion) VersionView {
	m := v.Loaded()
	out := VersionView{Version: v.Semver().String(), Commit: v.CommitSHA, PublishedAt: v.PublishedAt, State: v.State,
		Unchecked: v.Unchecked, Meta: *newMeta(m),
		DetailMeta: newDetailMeta(m, true), Instructions: InstructionsView{Learner: m.Instructions.Learner.Content}}
	if t := m.Instructions.Teacher; t != nil {
		out.Instructions.Teacher = &t.Content
	}
	out.Quizzes = []QuizView{}
	for _, q := range v.Quizzes {
		out.Quizzes = append(out.Quizzes, QuizView{ID: q.ID, When: q.When, File: q.File, AnswerPath: manifest.AnswerPath(q.ID), QuizBody: q.QuizBody})
	}
	return out
}

// listRow is one catalogue row; Manifest is nil for a draft.
type listRow struct {
	ID                  uuid.UUID
	Name, Owner         string
	Visibility          repos.Visibility
	Draft               bool
	Major, Minor, Patch *int
	CommitSHA           *string
	PublishedAt         *time.Time
	Manifest            []byte
	StarCount           int
	Stats
}

// summarySelect is the catalogue query up to its WHERE; the first argument is the platform owner handle.
const summarySelect = summaryColumns + listFrom + `
		WHERE `

// listFrom joins a kata to its repository, owner (u, NULL for platform katas) and latest version
// (v, NULL for a draft).
const listFrom = `
		FROM katas k JOIN repositories r ON r.id = k.id
		LEFT JOIN users u ON u.id = r.owner_id
		LEFT JOIN kata_versions v ON v.id = k.latest_version_id`

// summaryColumns are the catalogue row's columns over listFrom.
const summaryColumns = `SELECT k.id, r.name, COALESCE(u.handle, ?) AS owner, r.visibility,
			k.latest_version_id IS NULL AS draft,
			v.major, v.minor, v.patch, v.commit_sha, COALESCE(v.published_at, v.created_at) AS published_at, v.manifest, k.star_count,
			(SELECT count(*) FROM attempts a WHERE a.kata_id = k.id) AS attempts_started,
			(SELECT count(*) FROM attempts a WHERE a.kata_id = k.id AND a.passed_at IS NOT NULL) AS attempts_passed,
			(SELECT count(*) FROM review_requests rr WHERE rr.kata_id = k.id AND rr.state = 'open') AS open_review_requests`

func (row listRow) summary() (Summary, error) {
	s := Summary{ID: row.ID, Owner: row.Owner, Name: row.Name, Draft: row.Draft, Visibility: row.Visibility, Stars: row.StarCount, Stats: row.Stats}
	if row.Manifest != nil {
		var m manifest.Manifest
		if err := json.Unmarshal(row.Manifest, &m); err != nil {
			return s, err
		}
		s.Meta = newMeta(&m)
		s.LatestVersion = &LatestRef{Semver{*row.Major, *row.Minor, *row.Patch}.String(), *row.CommitSHA, *row.PublishedAt}
	}
	return s, nil
}

// Summaries loads the published katas among ids (drafts and unknown ids are omitted) in one query.
func (s *Service) Summaries(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]Summary, error) {
	out := map[uuid.UUID]Summary{}
	if len(ids) == 0 {
		return out, nil
	}
	var rows []listRow
	err := s.DB.WithContext(ctx).Raw(summarySelect+"r.kind = 'kata' AND r.visibility = 'signed_in' AND k.id IN ?",
		repos.PlatformOwner, ids).Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		sum, err := row.summary()
		if err != nil {
			return nil, err
		}
		out[row.ID] = sum
	}
	return out, nil
}
