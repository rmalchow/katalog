package katas

import (
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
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
	*Meta
	LatestVersion *LatestRef `json:"latestVersion"`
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
	CloneURL  string    `json:"cloneUrl"`
	CreatedAt time.Time `json:"createdAt"`
	*DetailMeta
}

type VersionItem struct {
	Version     string    `json:"version"`
	Commit      string    `json:"commit"`
	PublishedAt time.Time `json:"publishedAt"`
	Title       string    `json:"title"`
}

type InstructionsView struct {
	Learner string  `json:"learner"`
	Teacher *string `json:"teacher,omitempty"`
}

// VersionView is one version with its content (signed-in only, so authors and checks are full).
type VersionView struct {
	Version     string    `json:"version"`
	Commit      string    `json:"commit"`
	PublishedAt time.Time `json:"publishedAt"`
	Meta
	*DetailMeta
	Instructions InstructionsView `json:"instructions"`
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
	out := VersionView{Version: v.Semver().String(), Commit: v.CommitSHA, PublishedAt: v.CreatedAt, Meta: *newMeta(m),
		DetailMeta: newDetailMeta(m, true), Instructions: InstructionsView{Learner: m.Instructions.Learner.Content}}
	if t := m.Instructions.Teacher; t != nil {
		out.Instructions.Teacher = &t.Content
	}
	return out
}
