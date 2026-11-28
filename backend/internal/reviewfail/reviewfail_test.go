package reviewfail

import "testing"

func TestFailed(t *testing.T) {
	for _, c := range []struct{ code, msg, want string }{
		{"provider_timeout", "The platform reviewer is unavailable right now. This request was not counted against your quota.",
			"The platform review failed: The platform reviewer is unavailable right now. This request was not counted against your quota."},
		{"interrupted", "The review was interrupted (server restart). Request it again.",
			"The platform review failed: The review was interrupted (server restart)."},
		{"interrupted", "The review was interrupted (server restart). Request it again. This request was not counted against your quota.",
			"The platform review failed: The review was interrupted (server restart). This request was not counted against your quota."},
		{"internal", "Unavailable, try again later", "The platform review failed: Unavailable, try again later."},
		{"internal", "  Try again later.  ", "The platform review failed (internal)."},
		{"provider_timeout", "", "The platform review failed (provider_timeout)."},
		{"", "", "The platform review failed."},
		{"internal", "Unavailable.", "The platform review failed: Unavailable."},
	} {
		if got := Failed("The platform review", c.code, c.msg); got != c.want {
			t.Errorf("Failed(%q, %q)\n got %q\nwant %q", c.code, c.msg, got, c.want)
		}
	}
}

func TestFailedSubject(t *testing.T) {
	if got := Failed("The platform review of submission/2", "x", "Down."); got != "The platform review of submission/2 failed: Down." {
		t.Errorf("got %q", got)
	}
}
