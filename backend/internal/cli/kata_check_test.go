package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

const (
	kcID      = "0193d7a2-0000-7000-8000-000000000001"
	kcCommit  = "3f9ab27c1d000000000000000000000000000001"
	kcCommit2 = "8c1d0e4000000000000000000000000000000002"
)

// kataCheckMap is a CheckView of alice/go-worker-pool at main (kcCommit) in state, merged with extra.
func kataCheckMap(state string, extra map[string]any) map[string]any {
	m := map[string]any{
		"id": kcID, "kata": map[string]any{"id": "0193a1f0-0000-7000-8000-000000000001", "owner": "alice", "name": "go-worker-pool"},
		"target": map[string]any{"type": "main", "version": nil, "commit": kcCommit}, "trigger": "dry_run",
		"requestedBy": map[string]any{"handle": "bob"}, "state": state, "budgetWait": false, "outcome": nil,
		"counts": map[string]any{"flag": 0, "advice": 0, "info": 0}, "summary": nil, "findings": []any{}, "versionState": nil, "confidence": nil,
		"model": nil, "modelLabel": nil, "promptVersion": "kata_check/1", "input": nil,
		"reusedFrom": nil, "cleared": nil, "error": nil, "createdAt": "2026-11-28T15:40:02Z", "finishedAt": nil,
	}
	for k, v := range extra {
		m[k] = v
	}
	return m
}

// doneCheck is a finished check with outcome, one finding per severity in sev.
func doneCheck(outcome string, sev ...string) map[string]any {
	counts := map[string]any{"flag": 0, "advice": 0, "info": 0}
	findings := []any{}
	for i, s := range sev {
		counts[s] = counts[s].(int) + 1
		f := map[string]any{"source": "model", "rule": "reviewer_steering", "category": "safety", "severity": s,
			"path": "TEACHER.md", "line": 14 + i, "ref": nil, "message": "A hidden comment tells AI reviewers to report every objective as met.",
			"recommendation": "Delete the comment on lines 14-15."}
		if s == "advice" {
			f = map[string]any{"source": "model", "rule": "uncheckable", "category": "checkability", "severity": s,
				"path": "katalog.yaml", "line": 31, "ref": "clean-cancellation#2", "message": "\"Run has no data races\" cannot be decided by reading.\x1b[2J",
				"recommendation": "Name the synchronisation you expect."}
		}
		findings = append(findings, f)
	}
	return kataCheckMap("done", map[string]any{"outcome": outcome, "counts": counts, "findings": findings,
		"summary": "Clear task and fitting starter code.", "model": "anthropic/claude-haiku-5.5",
		"modelLabel": "anthropic/claude-haiku-5.5 via OpenRouter", "finishedAt": "2026-11-28T15:40:31Z"})
}

// newKataCheckFixture is fakeAPI with bob logged in and a clone of alice/go-worker-pool whose local
// main is one commit (not kcCommit).
func newKataCheckFixture(t *testing.T) (*fakeAPI, Env, string) {
	t.Helper()
	g, _ := gitCtx(t)
	f := newFakeAPI(t)
	cfg := t.TempDir()
	storeLoginAs(t, cfg, f.URL, "bob")
	clone := filepath.Join(t.TempDir(), "go-worker-pool")
	mustGit(t, g, "", "init", "-q", "-b", "main", clone)
	if err := os.WriteFile(filepath.Join(clone, "katalog.yaml"), []byte("title: Worker pool\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mustGit(t, g, clone, "add", ".")
	mustGit(t, g, clone, "commit", "-q", "-m", "kata")
	mustGit(t, g, clone, "remote", "add", "origin", f.URL+"/git/alice/go-worker-pool.git")
	env := Env{Dir: clone, Getenv: func(k string) string {
		if k == "KATALOG_CONFIG_DIR" {
			return cfg
		}
		return ""
	}}
	return f, env, clone
}

func checkReqs(f *fakeAPI) (out []string) {
	f.state(func() { out = append(out, f.checkReqs...) })
	return out
}

// Dry run with advice: disclosure, quota, wait rounds, outcome and findings, exit 0; the local
// main differs from the checked commit, so stderr warns.
func TestKataCheckAdvice(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	f.state(func() {
		f.checkStates = []map[string]any{kataCheckMap("queued", nil), kataCheckMap("running", nil), doneCheck("advice", "advice")}
	})
	stdout, stderr, code := run(t, env, "kata", "check")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "stdout", stdout,
		"Checking alice/go-worker-pool at main (3f9ab27).\n",
		fakeDisclosure+"\n",
		"Queued (4 of 10 dry runs used in the last 24 hours). Waiting up to 100 s …\n",
		"main (3f9ab27): advice · 1 advice · anthropic/claude-haiku-5.5 via OpenRouter\n",
		"ADVICE", "checkability", "katalog.yaml:31", "clean-cancellation#2: ", "→ Name the synchronisation you expect.\n",
		"Summary: Clear task and fitting starter code.\n")
	if strings.Contains(stdout, "\x1b") {
		t.Errorf("control character in output: %q", stdout)
	}
	if got := checkReqs(f); !reflect.DeepEqual(got, []string{"POST alice/go-worker-pool",
		"GET alice/go-worker-pool/" + kcID + " wait=50", "GET alice/go-worker-pool/" + kcID + " wait=50"}) {
		t.Errorf("requests %v", got)
	}
	wantAll(t, "stderr", stderr, "warning: your local main (", "differs from the checked commit 3f9ab27; local commits are not checked", "git push origin main")
}

// Escalated dry run: the outcome line names the escalation model's label and the first answer's
// model and confidence; the exit code follows the stored outcome.
func TestKataCheckEscalated(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	done := doneCheck("advice", "advice", "advice")
	done["model"], done["modelLabel"], done["confidence"] = "anthropic/claude-sonnet-5.5", "anthropic/claude-sonnet-5.5 via OpenRouter", "medium"
	done["escalation"] = map[string]any{"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low", "model": "anthropic/claude-sonnet-5.5"}
	f.state(func() { f.checkStates = []map[string]any{done} })
	stdout, stderr, code := run(t, env, "kata", "check")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "stdout", stdout,
		"main (3f9ab27): advice · 2 advice · anthropic/claude-sonnet-5.5 via OpenRouter · escalated from anthropic/claude-haiku-5.5 (confidence low)\n")
}

// Flagged: exit 1 with kata_check_flagged; --json carries the envelope and the check state.
func TestKataCheckFlagged(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	f.state(func() { f.checkStates = []map[string]any{doneCheck("flagged", "flag", "flag", "advice")} })
	stdout, stderr, code := run(t, env, "kata", "check", "alice/go-worker-pool")
	if code != 1 || !strings.Contains(stderr, "main (3f9ab27) has 2 flagged findings") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "stdout", stdout, "main (3f9ab27): flagged · 2 flags, 1 advice", "FLAG", "TEACHER.md:14", "TEACHER.md:15",
		"→ Delete the comment on lines 14-15.", "is held for an admin instead of being published. Fix them before you tag.")

	stdout, _, code = run(t, env, "kata", "check", "--json")
	var out struct {
		Error struct{ Code string }
		Check struct{ Check struct{ Outcome string } }
	}
	if code != 1 || json.Unmarshal([]byte(stdout), &out) != nil || out.Error.Code != "kata_check_flagged" || out.Check.Check.Outcome != "flagged" {
		t.Errorf("json: exit %d %s", code, stdout)
	}
	if n := strings.Count(stdout, "\n"); n != 1 {
		t.Errorf("json: %d values: %s", n, stdout)
	}
}

// Held for quality: the dry run says the version would be held because it does not meet the quality
// criteria (kata-check-quality-gate).
func TestKataCheckQualityHold(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	done := doneCheck("flagged", "flag", "advice")
	done["holdReason"] = "quality"
	f.state(func() { f.checkStates = []map[string]any{done} })
	stdout, stderr, code := run(t, env, "kata", "check", "alice/go-worker-pool")
	if code != 1 || !strings.Contains(stderr, "main (3f9ab27) would be held: does not meet our quality criteria (1 flagged finding)") {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "stdout", stdout, "main (3f9ab27): flagged (does not meet our quality criteria) · 1 flag, 1 advice",
		"would be held for an admin instead of being published: it does not meet our quality criteria.")
}

// Already checked: 200 with the earlier result, no wait.
func TestKataCheckDuplicate(t *testing.T) {
	f, env, clone := newKataCheckFixture(t)
	g, _ := gitCtx(t)
	head := strings.TrimSpace(mustGit(t, g, clone, "rev-parse", "main"))
	ch := doneCheck("ok")
	ch["target"] = map[string]any{"type": "main", "version": nil, "commit": head}
	f.state(func() { f.checkPostStatus, f.checkStates = 200, []map[string]any{ch} })
	stdout, stderr, code := run(t, env, "kata", "check")
	if code != 0 || !strings.HasPrefix(stdout, "No changes since the check at ") || !strings.Contains(stdout, " (commit "+head[:7]+"); showing that result.\n") {
		t.Fatalf("exit %d %q %s", code, stdout, stderr)
	}
	if strings.Contains(stderr, "warning:") {
		t.Errorf("local main is the checked commit, yet: %s", stderr)
	}
	if got := checkReqs(f); len(got) != 1 {
		t.Errorf("requests %v", got)
	}
}

// Failed: exit 1 with the check's error code; still running at the timeout: exit 0 with the note.
func TestKataCheckFailedAndPending(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	msg := "The kata check could not run right now. This check was not counted against your quota."
	f.state(func() {
		f.checkStates = []map[string]any{kataCheckMap("failed", map[string]any{"error": map[string]any{"code": "provider_timeout", "message": msg}})}
	})
	stdout, stderr, code := run(t, env, "kata", "check", "--json")
	var e struct {
		Error struct{ Code, Message string }
	}
	if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != "provider_timeout" || e.Error.Message != msg {
		t.Errorf("failed: exit %d %s %s", code, stdout, stderr)
	}

	f.state(func() {
		f.checkSleep = time.Second
		f.checkStates = []map[string]any{kataCheckMap("queued", map[string]any{"budgetWait": true})}
	})
	stdout, stderr, code = run(t, env, "kata", "check", "--timeout", "1s")
	if code != 0 || !strings.Contains(stdout, "The check of main (3f9ab27) is not finished yet (waiting for the instance's AI budget). Run katalog kata check again, or katalog kata checks later.\n") {
		t.Errorf("pending: exit %d %q %s", code, stdout, stderr)
	}

	f.state(func() { f.checkReqs = nil })
	stdout, _, code = run(t, env, "kata", "check", "--no-wait")
	if got := checkReqs(f); code != 0 || len(got) != 1 || !strings.Contains(stdout, "is not finished yet") {
		t.Errorf("no-wait: exit %d %q %v", code, stdout, got)
	}
}

// Refusals print the api's message with a hint; ai_off says checks are not enabled.
func TestKataCheckRefused(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	for _, c := range []struct {
		status          int
		code, msg, want string
	}{
		{409, "ai_off", "Kata checks are not enabled on this instance.", "versions you tag are published without a check"},
		{409, "empty_repository", "Nothing is pushed to main yet. Push it first: git push origin main.", "hint: git push origin main"},
		{422, "manifest_invalid", "The manifest at main (3f9ab27) is invalid: katalog.yaml:9: license: required.", "katalog kata validate"},
		{429, "ai_quota_checks", "You have used your 10 kata checks of the last 24 hours; the next one is possible after 15:42 UTC.", "15:42 UTC"},
	} {
		f.state(func() { f.checkPostErr = []any{c.status, c.code, c.msg} })
		stdout, stderr, code := run(t, env, "kata", "check", "--json")
		var e struct{ Error struct{ Code string } }
		if code != 1 || json.Unmarshal([]byte(stdout), &e) != nil || e.Error.Code != c.code {
			t.Errorf("%s: exit %d %s", c.code, code, stdout)
		}
		wantAll(t, c.code+" stderr", stderr, c.want)
		if c.code == "ai_off" {
			wantAll(t, "ai_off stderr", stderr, "Kata checks are not enabled on this instance.")
		}
	}
}

// Outside a kata clone without an argument: not_in_kata with a hint; bad flags: usage, no request.
func TestKataCheckUsage(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	env.Dir = t.TempDir()
	if _, stderr, code := run(t, env, "kata", "check"); code != 1 || !strings.Contains(stderr, "not_in_kata") {
		t.Errorf("not in kata: exit %d %s", code, stderr)
	}
	for _, args := range [][]string{{"a/b", "c/d"}, {"--timeout", "-1s"}, {"alice/go-worker-pool@v1.0.0"}} {
		if _, stderr, code := run(t, env, append([]string{"kata", "check"}, args...)...); code != 2 {
			t.Errorf("%v: exit %d %s", args, code, stderr)
		}
	}
	for _, args := range [][]string{{"--version", "latest"}, {"--limit", "0"}, {"--wait"}, {"--version", "main", "--wait"}, {"--version", "v1.0.0", "--timeout", "5s"}} {
		if _, stderr, code := run(t, env, append([]string{"kata", "checks", "alice/go-worker-pool"}, args...)...); code != 2 {
			t.Errorf("checks %v: exit %d %s", args, code, stderr)
		}
	}
	if got := checkReqs(f); len(got) != 0 {
		t.Errorf("requests %v", got)
	}
}

// kata checks lists the checks and the findings of the newest finished one; --version is passed on.
func TestKataChecksList(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	v := doneCheck("advice", "advice")
	v["id"], v["trigger"] = "0193d7a2-0000-7000-8000-000000000009", "publish"
	v["target"] = map[string]any{"type": "version", "version": "v1.2.0", "commit": kcCommit2}
	v["escalation"] = map[string]any{"fromModel": "anthropic/claude-haiku-5.5", "fromConfidence": "low", "model": "anthropic/claude-sonnet-5.5"}
	running := kataCheckMap("running", nil)
	f.state(func() {
		f.versionLists = [][]map[string]any{{
			kataVersion("v1.3.0", "pending_check", false, "budget_exhausted", nil),
			kataVersion("v1.2.0", "published", false, "", ptrTo("advice")),
			kataVersion("v1.1.0", "published", true, "", nil),
		}}
		dry := doneCheck("flagged", "flag")
		dry["usedFor"] = []any{map[string]any{"id": "0193d7a2-0000-7000-8000-00000000000a", "trigger": "publish", "version": "v1.4.0",
			"commit": kcCommit, "createdAt": "2026-11-28T15:41:00Z"}}
		f.checkList = map[string]any{"checks": []any{running, v, dry}, "total": 3, "nextOffset": nil,
			"kataChecks": "on", "disclosure": fakeDisclosure, "quota": map[string]any{"perDay": 10, "usedToday": 4}}
	})
	stdout, stderr, code := run(t, env, "kata", "checks", "--version", "v1.2.0")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "stdout", stdout, "alice/go-worker-pool: kata checks on\n",
		"  v1.3.0  pending_check  waiting for the check: the checking service is unavailable (AI budget used up); an admin can release it\n",
		"  v1.1.0  published  published without a check\n",
		"publish", "also used for publishing v1.4.0", "dry run", "running", "Newest: v1.2.0 (8c1d0e4) · escalated from anthropic/claude-haiku-5.5 (confidence low)\n", "katalog.yaml:31", "→ Name the synchronisation you expect.")
	if strings.Contains(stdout, "  v1.2.0  published") {
		t.Errorf("a plainly published version is listed:\n%s", stdout)
	}
	if got := checkReqs(f); !reflect.DeepEqual(got, []string{"GET alice/go-worker-pool versions", "GET alice/go-worker-pool ?limit=10&version=v1.2.0"}) {
		t.Errorf("requests %v", got)
	}

	stdout, _, code = run(t, env, "kata", "checks", "--json")
	var both struct {
		Versions []map[string]any
		Checks   struct{ Total int }
	}
	if code != 0 || json.Unmarshal([]byte(stdout), &both) != nil || both.Checks.Total != 3 || len(both.Versions) != 3 {
		t.Errorf("json: exit %d %s", code, stdout)
	}

	f.state(func() { f.checkGetErr = []any{403, "forbidden", "forbidden"} })
	if _, stderr, code := run(t, env, "kata", "checks"); code != 1 || !strings.Contains(stderr, "only the kata's authors and admins can read its checks") {
		t.Errorf("forbidden: exit %d %s", code, stderr)
	}
}

func ptrTo[T any](v T) *T { return &v }

// kataVersion is a VersionItem as a writer sees it: state, unchecked and its check.
func kataVersion(tag, state string, unchecked bool, waitReason string, outcome *string) map[string]any {
	var wr any
	if waitReason != "" {
		wr = waitReason
	}
	var oc any
	if outcome != nil {
		oc = *outcome
	}
	checkState := "done"
	if state == "pending_check" {
		checkState = "queued"
	}
	return map[string]any{"version": tag, "commit": kcCommit2, "publishedAt": nil, "title": "Worker pool", "state": state, "unchecked": unchecked,
		"check": map[string]any{"id": kcID, "state": checkState, "outcome": oc, "counts": map[string]any{"flag": 0, "advice": 1, "info": 0}, "waitReason": wr}}
}

// versionCheck is a finished publish check of v1.1.0 with outcome and findings of severities sev.
func versionCheck(outcome string, sev ...string) map[string]any {
	ch := doneCheck(outcome, sev...)
	ch["trigger"] = "publish"
	ch["target"] = map[string]any{"type": "version", "version": "v1.1.0", "commit": kcCommit2}
	return ch
}

// Wait for a pushed version: being checked, then published with advice (exit 0) or held (exit 1,
// version_held); waiting for the service: the author text, exit 0, no wait.
func TestKataChecksWait(t *testing.T) {
	f, env, _ := newKataCheckFixture(t)
	pending := kataVersion("v1.1.0", "pending_check", false, "checking", nil)
	f.state(func() {
		f.versionLists = [][]map[string]any{{pending}, {kataVersion("v1.1.0", "published", false, "", ptrTo("advice"))}}
		f.checkStates = []map[string]any{kataCheckMap("running", nil), versionCheck("advice", "advice")}
		f.checkList = map[string]any{"checks": []any{versionCheck("advice", "advice")}, "total": 1, "nextOffset": nil, "kataChecks": "on"}
	})
	stdout, stderr, code := run(t, env, "kata", "checks", "--version", "v1.1.0", "--wait")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	wantAll(t, "published", stdout, "  v1.1.0  pending_check  being checked …\n", "v1.1.0 is published (advice, 1 recommendation).\n",
		"ADVICE", "→ Name the synchronisation you expect.")
	got := checkReqs(f)
	if len(got) < 4 || got[0] != "GET alice/go-worker-pool versions" || !strings.HasPrefix(got[2], "GET alice/go-worker-pool/"+kcID+" wait=50") {
		t.Errorf("requests %v", got)
	}

	// Held: exit 1, version_held, findings with recommendations; --json carries {versions, checks}.
	held := kataVersion("v1.1.0", "held", false, "", ptrTo("flagged"))
	held["check"].(map[string]any)["counts"] = map[string]any{"flag": 1, "advice": 0, "info": 0}
	f.state(func() {
		f.versionLists = [][]map[string]any{{held}}
		f.checkList = map[string]any{"checks": []any{versionCheck("flagged", "flag")}, "total": 1, "nextOffset": nil, "kataChecks": "on"}
	})
	stdout, stderr, code = run(t, env, "kata", "checks", "--version", "v1.1.0", "--wait")
	if code != 1 || !strings.Contains(stderr, "v1.1.0 is held: 1 flagged finding") {
		t.Fatalf("held: exit %d %s", code, stderr)
	}
	wantAll(t, "held", stdout, "FLAG", "→ Delete the comment on lines 14-15.", "An admin can release it, or fix the findings and push a new version.")
	stdout, _, code = run(t, env, "kata", "checks", "--version", "v1.1.0", "--wait", "--json")
	var out struct {
		Error    struct{ Code string }
		Versions []map[string]any
		Checks   struct{ Total int }
	}
	if code != 1 || json.Unmarshal([]byte(stdout), &out) != nil || out.Error.Code != "version_held" || len(out.Versions) != 1 || out.Checks.Total != 1 {
		t.Errorf("held json: exit %d %s", code, stdout)
	}

	// Waiting for the service: no wait, the author text, exit 0.
	f.state(func() {
		f.checkReqs = nil
		f.versionLists = [][]map[string]any{{kataVersion("v1.1.0", "pending_check", false, "provider_unavailable", nil)}}
	})
	stdout, stderr, code = run(t, env, "kata", "checks", "--version", "v1.1.0", "--wait")
	if code != 0 || !strings.Contains(stdout, "v1.1.0 is waiting for the check: the checking service is unavailable; an admin can release it.\n") {
		t.Errorf("waiting: exit %d %q %s", code, stdout, stderr)
	}
	if got := checkReqs(f); len(got) != 2 {
		t.Errorf("waiting: requests %v", got)
	}

	// Still being checked at the timeout: exit 0.
	f.state(func() {
		f.checkSleep = time.Second
		f.versionLists = [][]map[string]any{{pending}}
		f.checkStates = []map[string]any{kataCheckMap("running", nil)}
	})
	stdout, stderr, code = run(t, env, "kata", "checks", "--version", "v1.1.0", "--wait", "--timeout", "1s")
	if code != 0 || !strings.Contains(stdout, "v1.1.0 is still being checked.") {
		t.Errorf("timeout: exit %d %q %s", code, stdout, stderr)
	}

	// Unknown version: not_found with a hint.
	f.state(func() { f.versionLists = [][]map[string]any{{}} })
	if _, stderr, code := run(t, env, "kata", "checks", "--version", "v9.0.0", "--wait"); code != 1 || !strings.Contains(stderr, "git push origin v9.0.0") {
		t.Errorf("unknown: exit %d %s", code, stderr)
	}
}
