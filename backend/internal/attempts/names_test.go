package attempts

import (
	"strings"
	"testing"
)

func TestNameBase(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", 93) + "-" + strings.Repeat("b", 6) // 100 chars, 94th is a hyphen
	for in, want := range map[string]string{
		"go-worker-pool":         "go-worker-pool",
		long:                     strings.Repeat("a", 93),
		strings.Repeat("a", 100): strings.Repeat("a", 94),
	} {
		if got := nameBase(in); got != want {
			t.Errorf("nameBase(%.20q) = %q, want %q", in, got, want)
		}
	}
}

func TestNextNumber(t *testing.T) {
	t.Parallel()
	const b = "go-worker-pool"
	for _, c := range []struct {
		existing []string
		want     int
	}{
		{nil, 1},
		{[]string{"go-worker-pool-x", "other-3", "go-worker-pool-1-2"}, 1},
		{[]string{"go-worker-pool-1", "go-worker-pool-9", "go-worker-pool-10", "go-worker-pool-x"}, 11},
	} {
		if got := nextNumber(b, c.existing); got != c.want {
			t.Errorf("nextNumber(%v) = %d, want %d", c.existing, got, c.want)
		}
	}
	if got := attemptName(b, 3); got != "go-worker-pool-3" {
		t.Errorf("attemptName = %q", got)
	}
}
