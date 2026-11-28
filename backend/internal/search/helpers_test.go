package search

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

type fixture struct {
	Owner, Name, Title, Summary string
	Languages, Tools, Topics    []string
	Difficulty                  manifest.Difficulty
	Minutes                     int
	Readme                      string
}

func newID(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := uuid.NewV7()
	if err != nil {
		t.Fatal(err)
	}
	return id
}

// ownerID returns the id of the user with this handle, inserting it if missing; "katalog" is the
// platform (nil owner).
func ownerID(t *testing.T, gdb *gorm.DB, handle string) *uuid.UUID {
	t.Helper()
	if handle == "katalog" {
		return nil
	}
	id := newID(t)
	if err := gdb.Exec(`INSERT INTO users (id, handle, created_at, updated_at) VALUES (?, ?, now(), now())
		ON CONFLICT (handle) DO NOTHING`, id, handle).Error; err != nil {
		t.Fatal(err)
	}
	var got string
	if err := gdb.Raw(`SELECT id FROM users WHERE handle = ?`, handle).Scan(&got).Error; err != nil {
		t.Fatal(err)
	}
	id = uuid.MustParse(got)
	return &id
}

// insertRepo inserts a kata repository and its katas row; published repos are signed_in.
func insertRepo(t *testing.T, gdb *gorm.DB, owner, name string, published bool) uuid.UUID {
	t.Helper()
	id, vis := newID(t), "private"
	if published {
		vis = "signed_in"
	}
	if err := gdb.Exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, ?, ?, 'kata', ?, now(), now())`, id, ownerID(t, gdb, owner), name, vis).Error; err != nil {
		t.Fatal(err)
	}
	// The short id: the UUID's last 8 hex digits (random bits, and hex is a subset of the alphabet).
	if err := gdb.Exec(`INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, right(?::text, 8), now(), now())`, id, id).Error; err != nil {
		t.Fatal(err)
	}
	return id
}

// insertKata inserts a published kata with one version per given tag (default "v1.0.0"); the last
// given is the latest.
func insertKata(t *testing.T, gdb *gorm.DB, f fixture, versions ...string) (kataID, latestVersionID uuid.UUID) {
	t.Helper()
	if len(versions) == 0 {
		versions = []string{"v1.0.0"}
	}
	kataID = insertRepo(t, gdb, f.Owner, f.Name, true)
	m := manifest.Manifest{
		FormatVersion: 1, Title: f.Title, Summary: f.Summary, License: "MIT",
		Languages: f.Languages, Tools: f.Tools, Topics: f.Topics,
		Difficulty: f.Difficulty, EstimatedMinutes: f.Minutes,
	}
	m.Instructions.Learner.Content = f.Readme
	for _, v := range versions {
		var maj, min, pat int
		if _, err := fmt.Sscanf(v, "v%d.%d.%d", &maj, &min, &pat); err != nil {
			t.Fatalf("bad version %q: %v", v, err)
		}
		latestVersionID = newID(t)
		sha := fmt.Sprintf("%x%08x", latestVersionID[:], 0) // 40 hex
		mj, err := json.Marshal(m)
		if err != nil {
			t.Fatal(err)
		}
		if err := gdb.Exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest,
			learner_instructions, search_text, created_at, updated_at, published_at)
			VALUES (?, ?, ?, ?, ?, ?, ?::jsonb, ?, ?, now(), now(), now())`,
			latestVersionID, kataID, maj, min, pat, sha, string(mj), f.Readme, m.SearchText()).Error; err != nil {
			t.Fatal(err)
		}
	}
	if err := gdb.Exec(`UPDATE katas SET latest_version_id = ? WHERE id = ?`, latestVersionID, kataID).Error; err != nil {
		t.Fatal(err)
	}
	return kataID, latestVersionID
}

// insertDraft inserts an unpublished kata (private repo, no versions).
func insertDraft(t *testing.T, gdb *gorm.DB, owner, name string) uuid.UUID {
	t.Helper()
	return insertRepo(t, gdb, owner, name, false)
}

// workedExample inserts the five katas of design.md's worked example, keyed by name.
func workedExample(t *testing.T, gdb *gorm.DB) map[string]uuid.UUID {
	t.Helper()
	ex := []fixture{
		{"bob", "go-for-pythonistas", "Go for Python developers", "Learn Go syntax, errors and slices if you already write Python.",
			[]string{"go"}, nil, []string{"syntax", "errors", "slices"}, manifest.Beginner, 45, "Translate small Python scripts into Go."},
		{"katalog", "go-worker-pool", "Worker pool with channels", "Build a bounded worker pool with channels and context cancellation.",
			[]string{"go"}, nil, []string{"concurrency", "channels", "goroutines", "context"}, manifest.Intermediate, 60, "Implement the pool and shut it down cleanly."},
		{"dave", "python-generators", "Lazy pipelines with Python generators", "Chain generators into lazy data pipelines.",
			[]string{"python"}, nil, []string{"generators", "iterators"}, manifest.Beginner, 30, "Rewrite eager loops as generators."},
		{"carol", "rust-threads", "Share work between threads in Rust", "Split a job across threads and share state safely.",
			[]string{"rust"}, nil, []string{"concurrency", "threads", "ownership"}, manifest.Advanced, 90, "Use std::thread and channels."},
		{"alice", "goroutines-for-asyncio-users", "Goroutines for asyncio users", "You know async/await and the event loop; build the same crawler with goroutines and select.",
			[]string{"go"}, nil, []string{"goroutines", "select"}, manifest.Intermediate, 40, "Port an asyncio crawler to goroutines."},
	}
	ids := map[string]uuid.UUID{}
	for _, f := range ex {
		ids[f.Name], _ = insertKata(t, gdb, f)
	}
	return ids
}
