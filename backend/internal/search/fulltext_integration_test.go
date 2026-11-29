package search

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

const ftErik = "concurrency for someone coming from Python"

// ftOlderVersion adds a version v0.1.0 built from f to kataID without moving latest_version_id.
func ftOlderVersion(t *testing.T, gdb *gorm.DB, kataID uuid.UUID, f fixture) {
	t.Helper()
	m := manifest.Manifest{FormatVersion: 1, Title: f.Title, Summary: f.Summary, License: "MIT",
		Languages: f.Languages, Topics: f.Topics, Difficulty: f.Difficulty, EstimatedMinutes: f.Minutes}
	m.Instructions.Learner.Content = f.Readme
	mj, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	id := newID(t)
	if err := gdb.Exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest,
		learner_instructions, search_text, created_at, updated_at, published_at)
		VALUES (?, ?, 0, 1, 0, ?, ?::jsonb, ?, ?, now(), now(), now())`,
		id, kataID, fmt.Sprintf("%x%08x", id[:], 1), string(mj), f.Readme, m.SearchText()).Error; err != nil {
		t.Fatal(err)
	}
}

func ftNames(ids map[string]uuid.UUID, got []uuid.UUID) []string {
	byID := map[uuid.UUID]string{}
	for n, id := range ids {
		byID[id] = n
	}
	out := []string{}
	for _, id := range got {
		out = append(out, byID[id])
	}
	return out
}

// ftIDs drops fullText's ranks and match count.
func ftIDs(hits []hit, _ int, err error) ([]uuid.UUID, error) {
	out := []uuid.UUID{}
	for _, h := range hits {
		out = append(out, h.ID)
	}
	return out, err
}

func ftSorted(s []string) []string { s = slices.Clone(s); slices.Sort(s); return s }

func TestFullTextWorkedExample(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	ids := workedExample(t, gdb)
	ctx := t.Context()

	// Drafts never match, and an old version mentioning "python" does not make its kata match.
	ids["python-draft"] = insertDraft(t, gdb, "erik", "python-draft")
	ids["k8s-basics"], _ = insertKata(t, gdb, fixture{Owner: "erik", Name: "k8s-basics", Title: "Kubernetes basics",
		Summary: "Deploy a pod.", Tools: []string{"kubectl"}, Topics: []string{"kubernetes"},
		Difficulty: manifest.Beginner, Minutes: 20, Readme: "Apply a manifest."}, "v1.0.0")
	ftOlderVersion(t, gdb, ids["k8s-basics"], fixture{Title: "Python and Kubernetes", Summary: "Python everywhere.",
		Languages: []string{"python"}, Difficulty: manifest.Beginner, Minutes: 20, Readme: "python"})

	got, err := ftIDs(fullText(ctx, gdb, filter{}, ftErik, 50, nil))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"go-for-pythonistas", "go-worker-pool", "python-generators", "rust-threads"}
	if names := ftNames(ids, got); !slices.Equal(ftSorted(names), want) {
		t.Fatalf("full-text hits = %v, want %v (no asyncio, draft or old-version kata)", names, want)
	}

	// The migration's generated column is filled on insert, weights included.
	var tsv string
	if err := gdb.Raw(`SELECT v.search_tsv::text FROM katas k JOIN kata_versions v ON v.id = k.latest_version_id
		WHERE k.id = ?`, ids["go-worker-pool"]).Scan(&tsv).Error; err != nil {
		t.Fatal(err)
	}
	for _, lex := range []string{"'concurr':", "'pool':", "A"} {
		if !strings.Contains(tsv, lex) {
			t.Errorf("search_tsv %q lacks %q", tsv, lex)
		}
	}

	// recheck keeps matching published ids and drops filtered-out, draft and unknown ones.
	f := filter{Params: Params{Language: "go"}}
	ok, err := recheck(ctx, gdb, f, []uuid.UUID{ids["go-worker-pool"], ids["rust-threads"], ids["python-draft"], newID(t)})
	if err != nil {
		t.Fatal(err)
	}
	if len(ok) != 1 || !ok[ids["go-worker-pool"]] {
		t.Errorf("recheck = %v, want only go-worker-pool", ok)
	}
	if ok, err := recheck(ctx, gdb, f, nil); err != nil || len(ok) != 0 {
		t.Errorf("recheck(nil) = %v, %v", ok, err)
	}

	// Empty q: filter matches, newest kata first.
	got, _, err = byFilters(ctx, gdb, filter{}, "newest", 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	want = []string{"k8s-basics", "goroutines-for-asyncio-users", "rust-threads", "python-generators", "go-worker-pool", "go-for-pythonistas"}
	if names := ftNames(ids, got); !slices.Equal(names, want) {
		t.Errorf("byFilters = %v, want %v", names, want)
	}
	if got, _, _ := byFilters(ctx, gdb, filter{}, "newest", 0, 2); len(got) != 2 {
		t.Errorf("byFilters limit 2 gave %d", len(got))
	}

	// No query words or an unknown owner: nothing, not an error.
	for _, c := range []struct {
		f filter
		q string
	}{{filter{}, "!!"}, {filter{}, ""}, {filter{NoMatch: true}, ftErik}} {
		if got, n, err := fullText(ctx, gdb, c.f, c.q, 50, nil); err != nil || len(got) != 0 || got == nil || n != 0 {
			t.Errorf("fullText(%+v, %q) = %v, %v; want empty", c.f, c.q, got, err)
		}
	}
	if got, n, err := byFilters(ctx, gdb, filter{NoMatch: true}, "newest", 0, 50); err != nil || len(got) != 0 || n != 0 {
		t.Errorf("byFilters(NoMatch) = %v, %v", got, err)
	}

	// Each filter, with q (fullText) and without (byFilters).
	bob := ownerID(t, gdb, "bob")
	for _, c := range []struct {
		name    string
		f       filter
		ft, byF []string // sorted
	}{
		{"language", filter{Params: Params{Language: "go"}},
			[]string{"go-for-pythonistas", "go-worker-pool"},
			[]string{"go-for-pythonistas", "go-worker-pool", "goroutines-for-asyncio-users"}},
		{"tool", filter{Params: Params{Tool: "kubectl"}}, []string{}, []string{"k8s-basics"}},
		{"topic", filter{Params: Params{Topic: "concurrency"}},
			[]string{"go-worker-pool", "rust-threads"}, []string{"go-worker-pool", "rust-threads"}},
		{"difficulty", filter{Params: Params{Difficulty: "beginner"}},
			[]string{"go-for-pythonistas", "python-generators"},
			[]string{"go-for-pythonistas", "k8s-basics", "python-generators"}},
		{"maxMinutes", filter{Params: Params{MaxMinutes: 45}},
			[]string{"go-for-pythonistas", "python-generators"},
			[]string{"go-for-pythonistas", "goroutines-for-asyncio-users", "k8s-basics", "python-generators"}},
		{"owner katalog", filter{Platform: true}, []string{"go-worker-pool"}, []string{"go-worker-pool"}},
		{"owner bob", filter{OwnerID: bob}, []string{"go-for-pythonistas"}, []string{"go-for-pythonistas"}},
		{"exclude", filter{Params: Params{Language: "go", MaxMinutes: 50}, Exclude: []uuid.UUID{ids["go-worker-pool"]}},
			[]string{"go-for-pythonistas"}, []string{"go-for-pythonistas", "goroutines-for-asyncio-users"}},
	} {
		got, err := ftIDs(fullText(ctx, gdb, c.f, ftErik, 50, nil))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if names := ftSorted(ftNames(ids, got)); !slices.Equal(names, c.ft) {
			t.Errorf("%s: fullText = %v, want %v", c.name, names, c.ft)
		}
		got, _, err = byFilters(ctx, gdb, c.f, "newest", 0, 50)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if names := ftSorted(ftNames(ids, got)); !slices.Equal(names, c.byF) {
			t.Errorf("%s: byFilters = %v, want %v", c.name, names, c.byF)
		}
	}
}

func TestFullTextTitleOutranksReadme(t *testing.T) {
	t.Parallel()
	gdb := dbtest.New(t)
	// Inserted title kata first, so k.id DESC alone would put the README kata first.
	title, _ := insertKata(t, gdb, fixture{Owner: "ann", Name: "title", Title: "Python decorators",
		Summary: "Wrap functions.", Difficulty: manifest.Beginner, Minutes: 10, Readme: "Write a timing wrapper."})
	readme, _ := insertKata(t, gdb, fixture{Owner: "ann", Name: "readme", Title: "Shell loops",
		Summary: "Iterate in bash.", Difficulty: manifest.Beginner, Minutes: 10, Readme: "Port it from Python later."})
	got, err := ftIDs(fullText(t.Context(), gdb, filter{}, "python", 50, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, []uuid.UUID{title, readme}) {
		t.Errorf("order = %v, want title %v then readme %v", got, title, readme)
	}
}
