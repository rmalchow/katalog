package manifest

import (
	"encoding/json"
	"io/fs"
	"os"
	"reflect"
	"slices"
	"sort"
	"testing"
	"testing/fstest"
)

const exampleDir = "../../../examples/katas/go-worker-pool"

func loadExample(t *testing.T) *Manifest {
	t.Helper()
	m, err := Load(os.DirFS(exampleDir))
	if err != nil {
		t.Fatalf("Load example: %v", err)
	}
	return m
}

// exampleMapFS copies the example tree, leaving out katalog.yaml.
func exampleMapFS(t *testing.T) fstest.MapFS {
	t.Helper()
	files := fstest.MapFS{}
	src := os.DirFS(exampleDir)
	err := fs.WalkDir(src, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || p == "katalog.yaml" {
			return err
		}
		b, err := fs.ReadFile(src, p)
		files[p] = &fstest.MapFile{Data: b}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

func objectiveIDs(m *Manifest) []string {
	var ids []string
	for _, o := range m.Objectives {
		ids = append(ids, o.ID)
	}
	sort.Strings(ids)
	return ids
}

func TestExampleLoads(t *testing.T) {
	m := loadExample(t)
	if m.File != "katalog.yaml" {
		t.Errorf("File = %q", m.File)
	}
	if len(m.Objectives) != 3 {
		t.Errorf("objectives = %d, want 3", len(m.Objectives))
	}
	want, err := os.ReadFile(exampleDir + "/README.md")
	if err != nil {
		t.Fatal(err)
	}
	if m.Instructions.Learner.Content != string(want) {
		t.Error("learner Content differs from README.md")
	}
}

func TestExampleYAMLJSONEquivalence(t *testing.T) {
	m := loadExample(t)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files := exampleMapFS(t)
	files["katalog.json"] = &fstest.MapFile{Data: b}
	j, err := Load(files)
	if err != nil {
		t.Fatalf("Load JSON: %v", err)
	}
	if j.File != "katalog.json" {
		t.Errorf("File = %q", j.File)
	}
	j.File = m.File
	if !reflect.DeepEqual(m, j) {
		t.Errorf("YAML and JSON manifests differ:\n%+v\n%+v", m, j)
	}
}

func TestExampleObjectiveReorder(t *testing.T) {
	m := loadExample(t)
	want := objectiveIDs(m)
	slices.Reverse(m.Objectives)
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	files := exampleMapFS(t)
	files["katalog.json"] = &fstest.MapFile{Data: b}
	r, err := Load(files)
	if err != nil {
		t.Fatalf("Load reordered: %v", err)
	}
	if got := objectiveIDs(r); !slices.Equal(got, want) {
		t.Errorf("ids = %v, want %v", got, want)
	}
}
