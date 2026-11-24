package katas

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

func versions(t *testing.T, s *Service, r *repos.Repository) []string {
	t.Helper()
	var vs []KataVersion
	if err := s.DB.Where("kata_id = ?", r.ID).Order("major, minor, patch").Find(&vs).Error; err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, v := range vs {
		out = append(out, v.Semver().String())
	}
	return out
}

func latest(t *testing.T, s *Service, r *repos.Repository) string {
	t.Helper()
	var k Kata
	if err := s.DB.Take(&k, "id = ?", r.ID).Error; err != nil {
		t.Fatal(err)
	}
	if k.LatestVersionID == nil {
		return ""
	}
	var v KataVersion
	if err := s.DB.Take(&v, "id = ?", *k.LatestVersionID).Error; err != nil {
		t.Fatal(err)
	}
	return v.Semver().String()
}

func visibility(t *testing.T, s *Service, r *repos.Repository) repos.Visibility {
	t.Helper()
	var got repos.Repository
	if err := s.DB.Take(&got, "id = ?", r.ID).Error; err != nil {
		t.Fatal(err)
	}
	return got.Visibility
}

func TestSyncIndexesMissingVersionsOnly(t *testing.T) {
	s, f := newTestService(t)
	_, r := newKata(t, s)
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	f.tag("refs/tags/draft", kataDir(t, nil))
	f.tag("refs/tags/v1.0.0-rc1", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if got := versions(t, s, r); !reflect.DeepEqual(got, []string{"v1.0.0"}) {
		t.Fatalf("versions %v", got)
	}
	var before KataVersion
	s.DB.Take(&before, "kata_id = ?", r.ID)

	// Second run with one new tag: v1.0.0 is not re-read (its tree is now broken) nor rewritten.
	f.trees[oid(1)] = t.TempDir()
	f.tag("refs/tags/v1.1.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if err := s.Sync(t.Context(), r); err != nil { // idempotent
		t.Fatal(err)
	}
	if got := versions(t, s, r); !reflect.DeepEqual(got, []string{"v1.0.0", "v1.1.0"}) {
		t.Fatalf("versions %v", got)
	}
	var after KataVersion
	s.DB.Take(&after, "id = ?", before.ID)
	if !after.UpdatedAt.Equal(before.UpdatedAt) {
		t.Error("v1.0.0 was rewritten")
	}
	if l := latest(t, s, r); l != "v1.1.0" {
		t.Errorf("latest %s", l)
	}
}

func TestSyncSkipsInvalidTag(t *testing.T) {
	s, f := newTestService(t)
	_, r := newKata(t, s)
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	f.tag("refs/tags/v1.1.0", kataDir(t, func(dir string) {
		replaceIn(t, filepath.Join(dir, "katalog.yaml"), "license: MIT", "license: mit")
	}))
	f.refs = append(f.refs, repos.Ref{Name: "refs/tags/v1.2.0", Object: oid(999)}) // not a commit
	f.tag("refs/tags/v2.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if got := versions(t, s, r); !reflect.DeepEqual(got, []string{"v1.0.0", "v2.0.0"}) {
		t.Fatalf("versions %v", got)
	}
}

func TestSyncLatestByPrecedence(t *testing.T) {
	s, f := newTestService(t)
	_, r := newKata(t, s)
	f.tag("refs/tags/v2.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	f.tag("refs/tags/v1.0.1", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if l := latest(t, s, r); l != "v2.0.0" {
		t.Errorf("latest %s", l)
	}
}

func TestSyncPublishesDraft(t *testing.T) {
	s, f := newTestService(t)
	_, r := newKata(t, s)
	if err := s.Sync(t.Context(), r); err != nil { // no versions: stays a draft
		t.Fatal(err)
	}
	if v := visibility(t, s, r); v != repos.VisibilityPrivate {
		t.Fatalf("visibility without versions %s", v)
	}
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if v := visibility(t, s, r); v != repos.VisibilitySignedIn || r.Visibility != repos.VisibilitySignedIn {
		t.Fatalf("visibility %s / %s", v, r.Visibility)
	}
}

func TestSyncCreatesMissingKataRow(t *testing.T) {
	s, f := newTestService(t)
	u, _ := newKata(t, s)
	r, err := s.Repos.Create(t.Context(), u, "admin-made", repos.KindKata, repos.VisibilityPrivate)
	if err != nil {
		t.Fatal(err)
	}
	f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if l := latest(t, s, r); l != "v1.0.0" {
		t.Errorf("latest %q", l)
	}
}

func TestSyncStoresManifestAndInstructions(t *testing.T) {
	s, f := newTestService(t)
	_, r := newKata(t, s)
	dir := kataDir(t, nil)
	id := f.tag("refs/tags/v1.0.0", dir)
	if err := s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	var v KataVersion
	if err := s.DB.Take(&v, "kata_id = ?", r.ID).Error; err != nil {
		t.Fatal(err)
	}
	want, err := manifest.Load(os.DirFS(dir))
	if err != nil {
		t.Fatal(err)
	}
	if v.CommitSHA != id || v.SearchText != want.SearchText() {
		t.Errorf("commit %s, search text %q", v.CommitSHA, v.SearchText)
	}
	readme, _ := os.ReadFile(filepath.Join(dir, "README.md"))
	teacher, _ := os.ReadFile(filepath.Join(dir, "TEACHER.md"))
	if v.LearnerInstructions != string(readme) || v.TeacherInstructions == nil || *v.TeacherInstructions != string(teacher) {
		t.Error("instructions do not match the files")
	}
	got := v.Loaded()
	got.File = want.File // not stored
	if !reflect.DeepEqual(got, want) {
		t.Errorf("manifest round trip:\n got %+v\nwant %+v", got, want)
	}
}
