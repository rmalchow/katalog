// Package release is the CLI's release format shared by the CLI and the katalog-dist tool: the
// signed manifest, its signature lines and the order of versions (cli-self-update design.md
// Decisions 3, 4 and 10). It imports nothing of the api.
package release

import (
	"fmt"
	"regexp"
	"strings"
)

// Kind is the kind of a version string: an official release, a dev build, or neither.
type Kind int

const (
	KindUnknown Kind = iota
	KindRelease      // v<major>.<minor>.<patch>[-<pre-release>]
	KindDev          // dev-<yyyymmddTHHMMSS>-<commit>[-dirty]
)

func (k Kind) String() string {
	switch k {
	case KindRelease:
		return "release"
	case KindDev:
		return "dev"
	}
	return "unknown"
}

var (
	releaseRe = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(?:-([0-9A-Za-z-]+(?:\.[0-9A-Za-z-]+)*))?$`)
	devRe     = regexp.MustCompile(`^dev-([0-9]{8}T[0-9]{6})-[0-9a-z]+(?:-dirty)?$`)
	// pseudoRe matches the pre-release part of a Go module pseudo-version
	// (v0.0.0-20261201120000-abcdef123456 and its .0. variants): a build of a commit, not a release.
	pseudoRe = regexp.MustCompile(`(?:^|[.-])(?:0\.)?[0-9]{14}-[0-9a-f]{12}$`)
)

// KindOf classifies v. Module pseudo-versions and versions with build metadata are KindUnknown.
func KindOf(v string) Kind {
	if m := releaseRe.FindStringSubmatch(v); m != nil {
		if m[4] != "" && pseudoRe.MatchString(m[4]) {
			return KindUnknown
		}
		for _, id := range splitPre(m[4]) {
			if len(id) > 1 && id[0] == '0' && isNum(id) { // SemVer forbids leading zeros
				return KindUnknown
			}
		}
		return KindRelease
	}
	if devRe.MatchString(v) {
		return KindDev
	}
	return KindUnknown
}

// Compare returns -1, 0 or 1 as a is older than, equal to or newer than b. Both must be of the same
// known kind; anything else is an error.
func Compare(a, b string) (int, error) {
	ka, kb := KindOf(a), KindOf(b)
	if ka == KindUnknown || kb == KindUnknown {
		return 0, fmt.Errorf("release: cannot order %q and %q", a, b)
	}
	if ka != kb {
		return 0, fmt.Errorf("release: %q is a %s version, %q a %s version", a, ka, b, kb)
	}
	if ka == KindDev {
		return strings.Compare(devRe.FindStringSubmatch(a)[1], devRe.FindStringSubmatch(b)[1]), nil
	}
	ma, mb := releaseRe.FindStringSubmatch(a), releaseRe.FindStringSubmatch(b)
	for i := 1; i <= 3; i++ {
		if c := cmpNum(ma[i], mb[i]); c != 0 {
			return c, nil
		}
	}
	return cmpPre(ma[4], mb[4]), nil
}

// Newer reports whether target is strictly newer than running for a build of kind. target must be of
// that kind (an error otherwise); a running version not of that kind (dev, a pseudo-version) ranks
// below every target.
func Newer(running, target string, kind Kind) (bool, error) {
	if k := KindOf(target); k != kind {
		return false, fmt.Errorf("%s is a %s version, this is a %s build", target, k, kind)
	}
	if KindOf(running) != kind {
		return true, nil
	}
	c, err := Compare(target, running)
	return c > 0, err
}

func splitPre(p string) []string {
	if p == "" {
		return nil
	}
	return strings.Split(p, ".")
}

func isNum(s string) bool {
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return s != ""
}

// cmpNum compares decimal strings without leading zeros of any length.
func cmpNum(a, b string) int {
	if len(a) != len(b) {
		if len(a) < len(b) {
			return -1
		}
		return 1
	}
	return strings.Compare(a, b)
}

// cmpPre orders pre-release parts as SemVer 2.0 §11: none ranks above any; identifiers left to
// right, numeric ones numerically and below alphanumeric ones; a shorter list ranks lower.
func cmpPre(a, b string) int {
	switch {
	case a == b:
		return 0
	case a == "":
		return 1
	case b == "":
		return -1
	}
	pa, pb := splitPre(a), splitPre(b)
	for i := 0; i < len(pa) && i < len(pb); i++ {
		na, nb := isNum(pa[i]), isNum(pb[i])
		var c int
		switch {
		case na && nb:
			c = cmpNum(pa[i], pb[i])
		case na:
			c = -1
		case nb:
			c = 1
		default:
			c = strings.Compare(pa[i], pb[i])
		}
		if c != 0 {
			return c
		}
	}
	switch {
	case len(pa) < len(pb):
		return -1
	case len(pa) > len(pb):
		return 1
	}
	return 0
}
