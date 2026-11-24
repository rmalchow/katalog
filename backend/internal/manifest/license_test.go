package manifest

import (
	"fmt"
	"strings"
	"testing"
)

func TestKnownLicense(t *testing.T) {
	for _, id := range []string{"MIT", "Apache-2.0", "CC-BY-SA-4.0"} {
		if c, exact := knownLicense(id); c != id || !exact {
			t.Errorf("%s: got %q, %v", id, c, exact)
		}
	}
	if c, exact := knownLicense("mit"); c != "MIT" || exact {
		t.Errorf("mit: got %q, %v", c, exact)
	}
	for _, id := range []string{"MTI", "GPL-2.0"} { // GPL-2.0 is deprecated
		if c, _ := knownLicense(id); c != "" {
			t.Errorf("%s should be unknown, got %q", id, c)
		}
	}
}

func TestLicenseList(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(spdxLicenses), "\n")
	if !strings.HasPrefix(lines[0], "# SPDX License List ") {
		t.Fatalf("first line %q", lines[0])
	}
	seen := map[string]bool{}
	for _, l := range lines[1:] {
		if seen[l] {
			t.Errorf("duplicate %s", l)
		}
		seen[l] = true
	}
}

func TestCheckLicenseMessages(t *testing.T) {
	for id, want := range map[string]string{
		"MTI": `unknown SPDX license id "MTI"`,
		"mit": `unknown SPDX license id "mit" (did you mean "MIT"?)`,
		"MIT": "",
	} {
		var got string
		checkLicense(&Manifest{License: id}, func(path, f string, a ...any) {
			if path != "license" {
				t.Errorf("path %q", path)
			}
			got = fmt.Sprintf(f, a...)
		})
		if got != want {
			t.Errorf("%s: got %q want %q", id, got, want)
		}
	}
}
