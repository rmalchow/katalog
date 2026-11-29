package katas

import "testing"

func TestParseTag(t *testing.T) {
	t.Parallel()
	good := map[string]Semver{
		"refs/tags/v1.0.0":         {1, 0, 0},
		"refs/tags/v0.0.0":         {0, 0, 0},
		"refs/tags/v12.34.56":      {12, 34, 56},
		"refs/tags/v999999999.0.1": {999999999, 0, 1},
	}
	for ref, want := range good {
		v, is, err := ParseTag(ref)
		if v != want || !is || err != nil {
			t.Errorf("%s = %v %v %v", ref, v, is, err)
		}
		if v.String() != ref[len("refs/tags/"):] {
			t.Errorf("String round trip %s = %s", ref, v)
		}
	}
	for _, tag := range []string{"v1", "v1.0", "v01.0.0", "v1.00.0", "v1.0.0-rc1", "v1.0.0+b", "v1.0.0.0", "v1234567890.0.0"} {
		_, is, err := ParseTag("refs/tags/" + tag)
		if !is || err == nil {
			t.Errorf("%s: isVersion=%v err=%v, want version with error", tag, is, err)
		}
		if _, err := ParseVersion(tag); err == nil {
			t.Errorf("ParseVersion(%s) accepted", tag)
		}
	}
	for _, ref := range []string{"refs/tags/draft", "refs/tags/vendor", "refs/tags/v", "refs/heads/v1.0.0", "v1.0.0"} {
		if _, is, err := ParseTag(ref); is || err != nil {
			t.Errorf("%s: isVersion=%v err=%v, want ignored", ref, is, err)
		}
	}
}

func TestLess(t *testing.T) {
	t.Parallel()
	a, b := Semver{1, 9, 0}, Semver{1, 10, 0}
	if !a.Less(b) || b.Less(a) || a.Less(a) {
		t.Error("v1.9.0 must be below v1.10.0")
	}
	if !(Semver{1, 9, 9}).Less(Semver{2, 0, 0}) || !(Semver{1, 0, 1}).Less(Semver{1, 1, 0}) {
		t.Error("precedence wrong")
	}
}
