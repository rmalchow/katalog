package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const exampleKata = "../../../examples/katas/go-worker-pool"

func TestKataInitValidate(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "go-channels")
	env := Env{Dir: t.TempDir()}
	if _, se, code := run(t, env, "kata", "init", dir); code != 0 {
		t.Fatalf("init: %d %s", code, se)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "katalog.yaml"))
	if !strings.Contains(string(b), "title: Go channels") || !strings.Contains(string(b), "# license: MIT") {
		t.Fatalf("scaffold:\n%s", b)
	}
	if _, err := os.Stat(filepath.Join(dir, "README.md")); err != nil {
		t.Fatal(err)
	}

	// without a licence: exactly one error, at license
	out, se, code := run(t, env, "kata", "validate", dir, "--json")
	if code != 1 {
		t.Fatalf("validate code %d, %s", code, se)
	}
	var res struct {
		Valid  bool
		Errors []struct{ File, Path, Message string }
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil { // exactly one JSON value
		t.Fatal(err, out)
	}
	if res.Valid || len(res.Errors) != 1 || res.Errors[0].Path != "license" || res.Errors[0].File != "katalog.yaml" {
		t.Fatalf("got %+v", res)
	}

	// init twice
	if _, se, code := run(t, env, "kata", "init", dir); code != 1 || !strings.Contains(se, "already exists") {
		t.Fatalf("second init: %d %s", code, se)
	}
}

func TestKataInitLicenseValid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	env := Env{Dir: dir}
	if _, se, code := run(t, env, "kata", "init", "--license", "MIT", "--title", "Odd: title"); code != 0 {
		t.Fatalf("init: %d %s", code, se)
	}
	out, se, code := run(t, env, "kata", "validate")
	if code != 0 || !strings.Contains(out, "is valid") {
		t.Fatalf("validate: %d %s %s", code, out, se)
	}
}

func TestKataValidateExample(t *testing.T) {
	t.Parallel()
	out, se, code := run(t, Env{Dir: exampleKata}, "kata", "validate", "--json")
	if code != 0 || strings.TrimSpace(out) != `{"file":"katalog.yaml","valid":true}` {
		t.Fatalf("%d %s %s", code, out, se)
	}
}
