package cli

import (
	"os"
	"path/filepath"
	"testing"
)

// TestMain lets the test binary act as the katalog CLI when started through a symlink named
// katalog: e2e_test.go puts one on PATH so git's "!katalog git-credential" runs this code.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "katalog" {
		os.Exit(Main(os.Args[1:], OS()))
	}
	os.Exit(m.Run())
}
