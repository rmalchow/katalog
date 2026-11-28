package cli

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func abandonFixture(t *testing.T) (*fakeAPI, func() []string) {
	t.Helper()
	f, cfg, _ := setupFixture(t)
	storeLoginAs(t, cfg, f.URL, "bob")
	f.state(func() {
		f.attempts = append(f.attempts,
			&fakeAttempt{id: "0193d1aa-0000-7000-8000-000000000001", name: "go-worker-pool-1", status: "in_progress"},
			&fakeAttempt{id: "0193d1aa-0000-7000-8000-000000000002", name: "go-worker-pool-2", status: "needs_corrections",
				subs: []*fakeSub{{id: "0193d1bb-0000-7000-8000-000000000001", commit: strings.Repeat("a", 40), at: time.Now()}}})
	})
	return f, func() (r []string) { f.state(func() { r = slices.Clone(f.attemptReqs) }); return r }
}

func TestAttemptAbandonDeletesWithoutSubmissions(t *testing.T) {
	f, reqs := abandonFixture(t)
	if _, errOut, code := run(t, Env{}, "attempt", "abandon", "go-worker-pool-1"); code != 2 || !strings.Contains(errOut, "--yes") || len(reqs()) != 0 {
		t.Errorf("no terminal: exit %d %s %q", code, errOut, reqs())
	}
	out, errOut, code := run(t, Env{Stdin: ttyReader{strings.NewReader("go-worker\n")}}, "attempt", "abandon", "go-worker-pool-1", "--json")
	if code != 1 || !strings.Contains(out, `"code":"not_confirmed"`) || len(reqs()) != 0 {
		t.Errorf("mismatch: exit %d %s%s %q", code, out, errOut, reqs())
	}
	out, errOut, code = run(t, Env{Stdin: ttyReader{strings.NewReader("go-worker-pool-1\n")}}, "attempt", "abandon", "go-worker-pool-1")
	if code != 0 {
		t.Fatalf("abandon: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "prompt", errOut, "Nothing was submitted in go-worker-pool-1", "Type go-worker-pool-1 to delete it")
	wantAll(t, "out", out, "Deleted the attempt go-worker-pool-1")
	if r := reqs(); len(r) != 1 || r[0] != "DELETE 0193d1aa-0000-7000-8000-000000000001" {
		t.Errorf("requests %q", r)
	}
	var left int
	f.state(func() { left = len(f.attempts) })
	if left != 1 {
		t.Errorf("%d attempts left", left)
	}
}

func TestAttemptAbandonHidesWithSubmissionsAndRestores(t *testing.T) {
	_, reqs := abandonFixture(t)
	out, errOut, code := run(t, Env{Stdin: noStdin{t}}, "attempt", "abandon", "go-worker-pool-2")
	if code != 0 {
		t.Fatalf("abandon: exit %d\n%s%s", code, out, errOut)
	}
	wantAll(t, "out", out, "Abandoned the attempt go-worker-pool-2", "1 submission", "katalog attempt restore go-worker-pool-2")
	if out, _, _ := run(t, Env{}, "attempts", "--all"); strings.Contains(out, "go-worker-pool-2") {
		t.Errorf("abandoned attempt listed:\n%s", out)
	}
	if out, _, _ := run(t, Env{}, "attempts", "--abandoned"); !strings.Contains(out, "go-worker-pool-2") || strings.Contains(out, "go-worker-pool-1") {
		t.Errorf("--abandoned:\n%s", out)
	}
	out, errOut, code = run(t, Env{}, "attempt", "restore", "go-worker-pool-2")
	if code != 0 || !strings.Contains(out, "Restored the attempt go-worker-pool-2") {
		t.Fatalf("restore: exit %d\n%s%s", code, out, errOut)
	}
	want := []string{"PUT 0193d1aa-0000-7000-8000-000000000002/abandoned", "DELETE 0193d1aa-0000-7000-8000-000000000002/abandoned"}
	if r := reqs(); !slices.Equal(r, want) {
		t.Errorf("requests %q, want %q", r, want)
	}
}
