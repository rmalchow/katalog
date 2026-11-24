package attempts

import (
	"regexp"
	"strconv"
	"strings"
)

// nameBase leaves room for "-99999" within the 100-character repository name limit.
func nameBase(kataName string) string {
	if len(kataName) > 94 {
		kataName = kataName[:94]
	}
	return strings.TrimRight(kataName, "-")
}

// nextNumber is one more than the highest "<base>-<n>" among existing, 1 when none.
func nextNumber(base string, existing []string) int {
	re := regexp.MustCompile(`^` + regexp.QuoteMeta(base) + `-([0-9]+)$`)
	max := 0
	for _, name := range existing {
		if m := re.FindStringSubmatch(name); m != nil {
			if n, err := strconv.Atoi(m[1]); err == nil && n > max {
				max = n
			}
		}
	}
	return max + 1
}

func attemptName(base string, n int) string { return base + "-" + strconv.Itoa(n) }
