package cli

import (
	"strings"
	"testing"
	"time"
)

// A reuse names its original; the original names the versions that reused it; categories are shown
// by their human names (held-acknowledge Decisions 4 and 7).
func TestKataCheckReuseNotes(t *testing.T) {
	t.Parallel()
	tag := "v1.0.0"
	v := kataCheckView{Outcome: ptrTo("flagged")}
	v.Target.Type, v.Target.Version, v.Target.Commit = "version", &tag, "02e5d46000000000000000000000000000000000"
	at := time.Date(2026, 11, 28, 22, 19, 0, 0, time.Local)
	v.Original = &kataCheckRef{ID: "x", Trigger: "dry_run", Commit: v.Target.Commit, CreatedAt: at}
	if got, want := v.reuseNote(), "v1.0.0 published from commit 02e5d46 — no changes since the dry run of 22:19; result reused (flagged)"; got != want {
		t.Errorf("reuseNote %q, want %q", got, want)
	}
	if got := usedForText([]kataCheckRef{{Version: &tag}}); got != "also used for publishing v1.0.0" {
		t.Errorf("usedForText %q", got)
	}
	if usedForText(nil) != "" {
		t.Error("usedForText without reuses")
	}
	var b strings.Builder
	printFindings(&b, []kataCheckFinding{{Source: "model", Category: "coherence", Severity: "flag", Message: "m"}})
	if !strings.Contains(b.String(), "FLAG  Coherence") {
		t.Errorf("category label: %q", b.String())
	}
	if categoryLabel("something_new") != "something_new" {
		t.Error("unknown category")
	}
}
