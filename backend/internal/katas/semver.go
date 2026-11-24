package katas

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// Semver is MAJOR.MINOR.PATCH with plain numbers; no pre-release or build parts.
type Semver struct{ Major, Minor, Patch int }

var semverRe = regexp.MustCompile(`^v(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})$`)

var errBadVersion = errors.New("not a valid version tag: use vMAJOR.MINOR.PATCH with plain numbers, e.g. v1.0.0")

// ParseVersion parses "v1.2.0".
func ParseVersion(s string) (Semver, error) {
	m := semverRe.FindStringSubmatch(s)
	if m == nil {
		return Semver{}, errBadVersion
	}
	var n [3]int
	for i := range n {
		n[i], _ = strconv.Atoi(m[i+1]) // at most nine digits, fits int
	}
	return Semver{n[0], n[1], n[2]}, nil
}

// ParseTag reads a ref name. isVersion is true when it is refs/tags/v followed by a digit; err is
// set when such a tag is malformed.
func ParseTag(ref string) (v Semver, isVersion bool, err error) {
	name, ok := strings.CutPrefix(ref, "refs/tags/")
	if !ok || len(name) < 2 || name[0] != 'v' || name[1] < '0' || name[1] > '9' {
		return Semver{}, false, nil
	}
	v, err = ParseVersion(name)
	return v, true, err
}

func (v Semver) String() string { return fmt.Sprintf("v%d.%d.%d", v.Major, v.Minor, v.Patch) }

func (v Semver) Less(o Semver) bool {
	if v.Major != o.Major {
		return v.Major < o.Major
	}
	if v.Minor != o.Minor {
		return v.Minor < o.Minor
	}
	return v.Patch < o.Patch
}
