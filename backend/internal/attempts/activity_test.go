package attempts

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// saturday is "now" in these tests: Saturday 2026-11-28, midday UTC.
var saturday = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

func ts(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		panic(err)
	}
	return t
}

func days(ds ...string) []event {
	var es []event
	for _, d := range ds {
		es = append(es, event{"submitted", ts(d + "T12:00:00Z")})
	}
	return es
}

func TestBucketWindowAndZones(t *testing.T) {
	t.Parallel()
	var a Activity
	bucket(&a, []event{
		{"submitted", ts("2026-11-24T23:30:00Z")},
		{"submitted", ts("2026-11-25T03:00:00Z")},
		{"started", ts("2025-11-23T23:59:59Z")}, // Sunday before the window
		{"started", ts("2025-11-24T00:00:00Z")}, // its first Monday
	}, saturday, time.UTC)
	if a.From != "2025-11-24" || a.To != "2026-11-28" {
		t.Fatalf("window %s..%s", a.From, a.To)
	}
	want := []ActivityDay{{Date: "2025-11-24", Started: 1}, {Date: "2026-11-24", Submitted: 1}, {Date: "2026-11-25", Submitted: 1}}
	if !reflect.DeepEqual(a.Days, want) {
		t.Fatalf("utc days %+v", a.Days)
	}

	// Design Decision 3's table.
	for tz, want := range map[string][]string{
		"Europe/Berlin":    {"2026-11-25", "2026-11-25"},
		"America/New_York": {"2026-11-24", "2026-11-24"},
	} {
		loc, _ := time.LoadLocation(tz)
		var a Activity
		bucket(&a, []event{{"submitted", ts("2026-11-24T23:30:00Z")}, {"submitted", ts("2026-11-25T03:00:00Z")}}, saturday, loc)
		if len(a.Days) != 1 || a.Days[0].Date != want[0] || a.Days[0].Submitted != 2 {
			t.Fatalf("%s: %+v", tz, a.Days)
		}
	}

	// On a Monday the window starts exactly 52 weeks earlier; late Sunday in Berlin is already Monday.
	berlin, _ := time.LoadLocation("Europe/Berlin")
	bucket(&a, nil, ts("2026-11-29T23:30:00Z"), berlin)
	if a.From != "2025-12-01" || a.To != "2026-11-30" || a.Days == nil || len(a.Days) != 0 {
		t.Fatalf("monday window %s..%s %v", a.From, a.To, a.Days)
	}
}

func TestBucketStreaks(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name             string
		events           []event
		current, longest int
	}{
		{"through today", days("2026-11-25", "2026-11-26", "2026-11-27", "2026-11-28"), 4, 4},
		{"quiet morning", days("2026-11-25", "2026-11-26", "2026-11-27"), 3, 3},
		{"broken", days("2026-11-24", "2026-11-25", "2026-11-26"), 0, 3},
		{"longest outside the window", append(days("2024-01-01", "2024-01-02", "2024-01-03", "2024-01-04", "2024-01-05"),
			days("2026-11-27", "2026-11-28")...), 2, 5},
		{"two kinds one day", []event{{"started", ts("2026-11-28T08:00:00Z")}, {"passed", ts("2026-11-28T09:00:00Z")}}, 1, 1},
		{"nothing", nil, 0, 0},
	} {
		var a Activity
		bucket(&a, c.events, saturday, time.UTC)
		if a.Streaks != (Streaks{c.current, c.longest}) {
			t.Errorf("%s: %+v, want current %d longest %d", c.name, a.Streaks, c.current, c.longest)
		}
	}
}

// --- DB-backed scenarios ---

// stamp sets column col of row id in table to t.
func stamp(t *testing.T, f *fixture, table string, id uuid.UUID, col string, when string) {
	t.Helper()
	if err := f.s.DB.Exec(`UPDATE `+table+` SET `+col+` = ? WHERE id = ?`, ts(when), id).Error; err != nil {
		t.Fatal(err)
	}
}

// attempt inserts owner's attempt at v started at started, passed at passed unless that is "".
func (f *fixture) attempt(t *testing.T, owner *identity.User, v *katas.KataVersion, started, passed string) uuid.UUID {
	t.Helper()
	r := &repos.Repository{OwnerID: &owner.ID, Name: "attempt-" + uuid.NewString()[:8], Kind: repos.KindAttempt,
		Visibility: repos.VisibilitySignedIn}
	if err := f.s.DB.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	a := &Attempt{KataID: v.KataID, KataVersionID: v.ID, Status: StatusInProgress}
	a.ID = r.ID
	if passed != "" {
		p := ts(passed)
		trust := "self_reported" // attempts_passed_trust: a passed attempt has a trust
		a.Status, a.PassedAt, a.PassedTrust = StatusPassed, &p, &trust
	}
	if err := f.s.DB.Create(a).Error; err != nil {
		t.Fatal(err)
	}
	stamp(t, f, "attempts", a.ID, "created_at", started)
	return a.ID
}

func (f *fixture) submission(t *testing.T, attempt uuid.UUID, n int, when string) uuid.UUID {
	t.Helper()
	s := &Submission{AttemptID: attempt, Number: n, CommitSHA: strings.Repeat(fmt.Sprint(n), 40)}
	if err := f.s.DB.Create(s).Error; err != nil {
		t.Fatal(err)
	}
	stamp(t, f, "submissions", s.ID, "created_at", when)
	return s.ID
}

func (f *fixture) review(t *testing.T, sub uuid.UUID, by *identity.User, kind ReviewerKind, when string) {
	t.Helper()
	r := &Review{SubmissionID: sub, ReviewerID: &by.ID, ReviewerKind: kind, Verdict: VerdictNeedsWork, Objectives: []ObjectiveResult{}}
	if err := f.s.DB.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	stamp(t, f, "reviews", r.ID, "created_at", when)
}

// setManifest overwrites fields of version v's stored manifest.
func setManifest(t *testing.T, f *fixture, v *katas.KataVersion, change func(*manifest.Manifest)) {
	t.Helper()
	m := v.Manifest
	change(&m)
	b, _ := json.Marshal(m)
	if err := f.s.DB.Exec(`UPDATE kata_versions SET manifest = ?::jsonb WHERE id = ?`, string(b), v.ID).Error; err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) activity(t *testing.T, u *identity.User, tz string) *Activity {
	t.Helper()
	loc, err := time.LoadLocation(tz)
	if err != nil {
		t.Fatal(err)
	}
	a, err := f.s.Activity(t.Context(), u.ID, loc, saturday)
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func day(a *Activity, date string) ActivityDay {
	for _, d := range a.Days {
		if d.Date == date {
			return d
		}
	}
	return ActivityDay{Date: date}
}

func newActivityFixture(t *testing.T) *fixture {
	f := newFixture(t)
	stamp(t, f, "kata_versions", f.v1.ID, "created_at", "2020-01-01T00:00:00Z")   // alice's 1.0.0, long ago
	stamp(t, f, "kata_versions", f.v1.ID, "published_at", "2020-01-01T00:00:00Z") // activity counts publishing by published_at
	return f
}

func TestActivityDayInLearnersZone(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	a := f.attempt(t, f.bob, f.v1, "2026-11-01T10:00:00Z", "")
	f.submission(t, a, 1, "2026-11-24T23:30:00Z")

	got := f.activity(t, f.bob, "Europe/Berlin")
	if got.TimeZone != "Europe/Berlin" || day(got, "2026-11-25").Submitted != 1 || day(got, "2026-11-24").Submitted != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestActivitySeveralKindsOnOneDay(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	a := f.attempt(t, f.bob, f.v1, "2026-11-20T08:00:00Z", "2026-11-20T11:00:00Z")
	f.submission(t, a, 1, "2026-11-20T09:00:00Z")
	f.submission(t, a, 2, "2026-11-20T10:00:00Z")

	got := f.activity(t, f.bob, "UTC")
	want := []ActivityDay{{Date: "2026-11-20", Started: 1, Submitted: 2, Passed: 1}}
	if !reflect.DeepEqual(got.Days, want) {
		t.Fatalf("%+v", got.Days)
	}
	if got.Totals != (ActivityTotals{KatasPassed: 1, Submissions: 2, PracticeMinutes: 60}) {
		t.Fatalf("totals %+v", got.Totals)
	}
}

func TestActivityWindow(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	f.attempt(t, f.bob, f.v1, "2025-11-23T12:00:00Z", "")
	f.attempt(t, f.bob, f.v1, "2025-11-24T12:00:00Z", "")

	got := f.activity(t, f.bob, "UTC")
	if got.From != "2025-11-24" || got.To != "2026-11-28" ||
		!reflect.DeepEqual(got.Days, []ActivityDay{{Date: "2025-11-24", Started: 1}}) {
		t.Fatalf("%+v", got)
	}
	if got.Totals.OpenAttempts != 2 { // totals are all-time
		t.Fatalf("totals %+v", got.Totals)
	}
}

// An abandoned attempt keeps its days but is no open attempt.
func TestActivityAbandonedNotOpen(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	a := f.attempt(t, f.bob, f.v1, "2026-11-20T12:00:00Z", "")
	f.attempt(t, f.bob, f.v1, "2026-11-21T12:00:00Z", "")
	stamp(t, f, "attempts", a, "abandoned_at", "2026-11-22T12:00:00Z")

	got := f.activity(t, f.bob, "UTC")
	if got.Totals.OpenAttempts != 1 || day(got, "2026-11-20").Started != 1 {
		t.Fatalf("%+v", got.Totals)
	}
}

func TestActivityAuthorAndReviewer(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	a := f.attempt(t, f.bob, f.v1, "2026-11-10T10:00:00Z", "")
	sub := f.submission(t, a, 1, "2026-11-10T11:00:00Z")
	v11 := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 1, Minor: 1}, strings.Repeat("2", 40), true)
	stamp(t, f, "kata_versions", v11.ID, "created_at", "2026-11-26T10:00:00Z")
	stamp(t, f, "kata_versions", v11.ID, "published_at", "2026-11-26T10:00:00Z") // activity counts publishing by published_at
	f.review(t, sub, f.alice, ReviewerHuman, "2026-11-26T11:00:00Z")

	alice := f.activity(t, f.alice, "UTC")
	if !reflect.DeepEqual(alice.Days, []ActivityDay{{Date: "2026-11-26", Published: 1, Reviewed: 1}}) {
		t.Fatalf("alice %+v", alice.Days)
	}
	if alice.Totals.VersionsPublished != 2 || alice.Totals.ReviewsPosted != 1 {
		t.Fatalf("alice totals %+v", alice.Totals)
	}
	bob := f.activity(t, f.bob, "UTC")
	if d := day(bob, "2026-11-26"); d.Published != 0 || d.Reviewed != 0 ||
		bob.Totals.VersionsPublished != 0 || bob.Totals.ReviewsPosted != 0 {
		t.Fatalf("bob %+v", bob)
	}
}

func TestActivityOwnAIReviewNotCounted(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	a := f.attempt(t, f.bob, f.v1, "2026-11-10T10:00:00Z", "")
	sub := f.submission(t, a, 1, "2026-11-10T11:00:00Z")
	f.review(t, sub, f.bob, ReviewerAI, "2026-11-10T11:05:00Z")

	got := f.activity(t, f.bob, "UTC")
	if day(got, "2026-11-10").Reviewed != 0 || got.Totals.ReviewsPosted != 0 {
		t.Fatalf("%+v", got)
	}
}

func TestActivityKataPassedTwice(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	setManifest(t, f, f.v1, func(m *manifest.Manifest) { m.EstimatedMinutes = 45 })
	v11 := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 1, Minor: 1}, strings.Repeat("2", 40), true) // 60 min
	f.attempt(t, f.bob, f.v1, "2026-10-01T10:00:00Z", "2026-10-02T10:00:00Z")
	f.attempt(t, f.bob, v11, "2026-11-01T10:00:00Z", "2026-11-02T10:00:00Z")

	got := f.activity(t, f.bob, "UTC")
	if got.Totals.KatasPassed != 1 || got.Totals.PracticeMinutes != 60 || got.Totals.OpenAttempts != 0 {
		t.Fatalf("totals %+v", got.Totals)
	}
}

func TestActivityCoverage(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)
	_, v2 := publishKata(t, f.s.DB, f.alice, "other-go")
	_, v3 := publishKata(t, f.s.DB, f.alice, "typed-events")
	setManifest(t, f, v3, func(m *manifest.Manifest) {
		m.Languages, m.Tools, m.Topics, m.Difficulty = []string{"typescript"}, []string{"docker"}, []string{"testing"}, manifest.Beginner
	})
	for _, v := range []*katas.KataVersion{f.v1, v2, v3} {
		f.attempt(t, f.bob, v, "2026-11-01T10:00:00Z", "2026-11-02T10:00:00Z")
	}
	f.attempt(t, f.bob, f.v1, "2026-11-03T10:00:00Z", "") // open attempts cover nothing

	c := f.activity(t, f.bob, "UTC").Coverage
	sc := func(pairs ...any) []SlugCount {
		out := []SlugCount{}
		for i := 0; i < len(pairs); i += 2 {
			out = append(out, SlugCount{pairs[i].(string), pairs[i+1].(int)})
		}
		return out
	}
	if !reflect.DeepEqual(c.Languages, sc("go", 2, "typescript", 1)) || !reflect.DeepEqual(c.Tools, sc("docker", 1)) ||
		!reflect.DeepEqual(c.Topics, sc("channels", 2, "concurrency", 2, "context", 2, "goroutines", 2, "testing", 1)) ||
		!reflect.DeepEqual(c.Difficulty, map[string]int{"beginner": 1, "intermediate": 2, "advanced": 0}) {
		t.Fatalf("%+v", c)
	}
}

func TestActivityHTTP(t *testing.T) {
	t.Parallel()
	f := newActivityFixture(t)

	// Nothing passed: carol's coverage is empty lists and zero counts, never null.
	code, m := f.do(f.carol, "GET", "/api/v1/me/activity", "")
	if code != 200 || m["timeZone"] != "UTC" || m["from"] == nil || m["to"] == nil {
		t.Fatalf("carol: %d %v", code, m)
	}
	wantCov := map[string]any{"languages": []any{}, "tools": []any{}, "topics": []any{},
		"difficulty": map[string]any{"beginner": 0.0, "intermediate": 0.0, "advanced": 0.0}}
	if !reflect.DeepEqual(m["coverage"], wantCov) || !reflect.DeepEqual(m["days"], []any{}) {
		t.Fatalf("carol coverage/days: %v", m)
	}
	for _, k := range []string{"katasPassed", "openAttempts", "submissions", "versionsPublished", "reviewsPosted", "practiceMinutes"} {
		if m["totals"].(map[string]any)[k] != 0.0 {
			t.Fatalf("totals %v", m["totals"])
		}
	}
	if s := m["streaks"].(map[string]any); s["current"] != 0.0 || s["longest"] != 0.0 {
		t.Fatalf("streaks %v", s)
	}

	if code, m := f.do(f.bob, "GET", "/api/v1/me/activity?tz=Europe/Berlin", ""); code != 200 || m["timeZone"] != "Europe/Berlin" {
		t.Fatalf("berlin: %d %v", code, m)
	}
	for _, tz := range []string{"Mars/Olympus", "Local", "../etc"} {
		if code, m := f.do(f.bob, "GET", "/api/v1/me/activity?tz="+tz, ""); code != 400 || errCode(m) != "bad_request" {
			t.Fatalf("%s: %d %v", tz, code, m)
		}
	}
	if code, _ := f.do(nil, "GET", "/api/v1/me/activity", ""); code != 401 {
		t.Fatalf("anonymous: %d", code)
	}
}
