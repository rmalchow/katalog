package attempts

import (
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const commit1 = "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678"

// fixture: alice's published kata go-worker-pool, learner bob, bystander carol.
type fixture struct {
	s                 *Service
	git               *fakeGit
	alice, bob, carol *identity.User
	kata              *repos.Repository
	v1                *katas.KataVersion
}

func newFixture(t *testing.T) *fixture {
	s, git := newTestService(t)
	f := &fixture{s: s, git: git,
		alice: createUser(t, s.DB, "alice", identity.RoleUser),
		bob:   createUser(t, s.DB, "bob", identity.RoleUser),
		carol: createUser(t, s.DB, "carol", identity.RoleUser)}
	f.kata, f.v1 = publishKata(t, s.DB, f.alice, "go-worker-pool")
	return f
}

func (f *fixture) start(t *testing.T) *Attempt {
	t.Helper()
	a, err := f.s.Start(t.Context(), f.bob, "alice/go-worker-pool", "")
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *fixture) submit(t *testing.T, a *Attempt, commit string) *Submission {
	t.Helper()
	sub, err := f.s.Submit(t.Context(), f.bob, a.ID, commit)
	if err != nil {
		t.Fatal(err)
	}
	return sub
}

func (f *fixture) repoName(t *testing.T, id uuid.UUID) string {
	t.Helper()
	var r repos.Repository
	if err := f.s.DB.Take(&r, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return r.Name
}

func (f *fixture) reload(t *testing.T, id uuid.UUID) Attempt {
	t.Helper()
	var a Attempt
	if err := f.s.DB.Take(&a, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return a
}

func (f *fixture) wantState(t *testing.T, id uuid.UUID, status Status, met int, passed bool) {
	t.Helper()
	a := f.reload(t, id)
	if a.Status != status || a.ObjectivesMet != met || (a.PassedAt != nil) != passed {
		t.Fatalf("got %s %d passedAt=%v, want %s %d passed=%v", a.Status, a.ObjectivesMet, a.PassedAt, status, met, passed)
	}
}

func review(kind, verdict string, met ...bool) ReviewInput {
	ids := []string{"bounded-concurrency", "all-results", "clean-cancellation"}
	in := ReviewInput{ReviewerKind: kind, Verdict: verdict, Summary: "ok"}
	for i, id := range ids {
		in.Objectives = append(in.Objectives, ObjectiveResult{ID: id, Met: met[i]})
	}
	return in
}

func TestStartNamesAndSeeds(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	if got := f.repoName(t, a.ID); got != "go-worker-pool-1" {
		t.Errorf("name %q", got)
	}
	got := f.reload(t, a.ID)
	if got.Status != StatusInProgress || got.ObjectivesMet != 0 || got.KataID != f.kata.ID || got.KataVersionID != f.v1.ID {
		t.Errorf("attempt %+v", got)
	}
	var r repos.Repository
	f.s.DB.Take(&r, "id = ?", a.ID)
	if r.Kind != repos.KindAttempt || r.Visibility != repos.VisibilitySignedIn || *r.OwnerID != f.bob.ID {
		t.Errorf("repo %+v", r)
	}
	fetch := f.git.fetches[0]
	if fetch["source"] != f.kata.ID.String() || fetch["object"] != f.v1.CommitSHA || fetch["ref"] != "refs/heads/main" {
		t.Errorf("fetch body %v", fetch)
	}

	if got := f.repoName(t, f.start(t).ID); got != "go-worker-pool-2" {
		t.Errorf("second name %q", got)
	}
	// Owner segment is case-insensitive.
	a3, err := f.s.Start(t.Context(), f.bob, "Alice/go-worker-pool", "")
	if err != nil || f.repoName(t, a3.ID) != "go-worker-pool-3" {
		t.Errorf("third: %v", err)
	}
}

func TestStartSkipsTakenName(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	publishKata(t, f.s.DB, f.bob, "go-worker-pool-1") // a kata of bob's with an attempt-like name
	if got := f.repoName(t, f.start(t).ID); got != "go-worker-pool-2" {
		t.Errorf("name %q", got)
	}
}

func TestStartVersions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	v11 := addVersion(t, f.s.DB, f.kata, katas.Semver{Major: 1, Minor: 1}, strings.Repeat("2", 40), true)
	if a := f.start(t); a.KataVersionID != v11.ID {
		t.Errorf("default version: got %v want v1.1.0", a.KataVersionID)
	}
	a, err := f.s.Start(t.Context(), f.bob, "alice/go-worker-pool", "v1.0.0")
	if err != nil || a.KataVersionID != f.v1.ID {
		t.Fatalf("explicit: %v %+v", err, a)
	}
	if obj := f.git.fetches[1]["object"]; obj != f.v1.CommitSHA {
		t.Errorf("fetch object %s", obj)
	}
}

func TestStartErrors(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	other := createUser(t, f.s.DB, "dave", identity.RoleUser)
	noVersion := &repos.Repository{OwnerID: &other.ID, Name: "empty", Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	f.s.DB.Create(noVersion)
	k := &katas.Kata{}
	k.ID = noVersion.ID
	f.s.DB.Create(k)
	draft, _ := publishKata(t, f.s.DB, other, "draft")
	f.s.DB.Model(draft).Update("visibility", repos.VisibilityPrivate)
	ws := &repos.Repository{OwnerID: &other.ID, Name: "ws", Kind: repos.KindWorkspace, Visibility: repos.VisibilityPrivate}
	f.s.DB.Create(ws)

	var bad *BadRequestError
	for _, c := range []struct{ ref, version string }{
		{"alice", ""}, {"/go-worker-pool", ""}, {"alice/", ""}, {"alice/a/b", ""}, {"alice/go-worker-pool", "1.0.0"},
	} {
		if _, err := f.s.Start(t.Context(), f.bob, c.ref, c.version); !errors.As(err, &bad) {
			t.Errorf("%q %q: %v, want BadRequestError", c.ref, c.version, err)
		}
	}
	for _, c := range []struct{ ref, version string }{
		{"nobody/go-worker-pool", ""}, {"alice/missing", ""}, {"alice/go-worker-pool", "v9.9.9"},
		{"dave/empty", ""}, {"dave/draft", ""}, {"dave/draft", "v1.0.0"}, {"dave/ws", ""},
	} {
		if _, err := f.s.Start(t.Context(), f.bob, c.ref, c.version); !errors.Is(err, ErrNotFound) {
			t.Errorf("%q %q: %v, want ErrNotFound", c.ref, c.version, err)
		}
	}
	var n int64
	f.s.DB.Model(&Attempt{}).Count(&n)
	if n != 0 {
		t.Errorf("%d attempts created", n)
	}
}

func TestSubmit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	var bad *BadRequestError
	if _, err := f.s.Submit(t.Context(), f.bob, a.ID, "a1b2c3"); !errors.As(err, &bad) {
		t.Errorf("short id: %v", err)
	}
	if _, err := f.s.Submit(t.Context(), f.bob, a.ID, strings.ToUpper(commit1)); !errors.As(err, &bad) {
		t.Errorf("upper case: %v", err)
	}
	if _, err := f.s.Submit(t.Context(), f.carol, a.ID, commit1); !errors.Is(err, ErrForbidden) {
		t.Errorf("carol: %v", err)
	}
	if _, err := f.s.Submit(t.Context(), f.bob, uuid.New(), commit1); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown attempt: %v", err)
	}

	sub := f.submit(t, a, commit1)
	if sub.Number != 1 || sub.CommitSHA != commit1 {
		t.Errorf("submission %+v", sub)
	}
	if ref := f.git.lastRef(); ref["ref"] != "refs/tags/submission/1" || ref["object"] != commit1 || ref["reachableFrom"] != "refs/heads/main" {
		t.Errorf("refs body %v", ref)
	}
	f.wantState(t, a.ID, StatusSubmitted, 0, false)

	if _, err := f.s.Submit(t.Context(), f.bob, a.ID, commit1); !errors.Is(err, ErrAlreadySubmitted) ||
		!strings.Contains(err.Error(), "submission 1") {
		t.Errorf("again: %v", err)
	}

	other := strings.Repeat("c", 40)
	for _, c := range []struct {
		a    answer
		want error
	}{
		{answer{http.StatusUnprocessableEntity, "not_a_commit"}, ErrUnknownCommit},
		{answer{http.StatusUnprocessableEntity, "not_reachable"}, ErrNotOnBranch},
		{answer{http.StatusServiceUnavailable, ""}, repos.ErrGitUnavailable},
	} {
		f.git.answerRefs(c.a)
		if _, err := f.s.Submit(t.Context(), f.bob, a.ID, other); !errors.Is(err, c.want) {
			t.Errorf("%v: got %v want %v", c.a, err, c.want)
		}
	}
	var n int64
	f.s.DB.Model(&Submission{}).Where("attempt_id = ?", a.ID).Count(&n)
	if n != 1 {
		t.Errorf("%d submissions after failures", n)
	}
}

func TestSubmitSkipsStrayTag(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	f.git.answerRefs(answer{status: http.StatusConflict, code: "ref_exists"})
	sub := f.submit(t, a, commit1)
	if sub.Number != 2 || f.git.lastRef()["ref"] != "refs/tags/submission/2" {
		t.Errorf("got %+v, last ref %v", sub, f.git.lastRef())
	}

	conflict := answer{status: http.StatusConflict, code: "ref_exists"}
	f.git.answerRefs(conflict, conflict, conflict, conflict)
	if _, err := f.s.Submit(t.Context(), f.bob, a.ID, strings.Repeat("d", 40)); !errors.Is(err, repos.ErrRefExists) {
		t.Errorf("after retries: %v", err)
	}
}

func TestReviewPermissions(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := createUser(t, f.s.DB, "root", identity.RoleAdmin)
	sub := f.submit(t, f.start(t), commit1)
	var inv *InvalidReviewError
	for _, kind := range []string{"server_ai", "robot", ""} {
		if _, err := f.s.PostReview(t.Context(), f.bob, sub.ID, review(kind, "passed", true, true, true)); !errors.As(err, &inv) {
			t.Errorf("kind %q: %v", kind, err)
		}
	}
	for _, c := range []struct {
		who  *identity.User
		kind string
		ok   bool
	}{
		{f.bob, "ai", true}, {f.carol, "ai", false}, {f.alice, "ai", false},
		{f.alice, "human", true}, {f.bob, "human", false}, {f.carol, "human", false}, {admin, "human", false},
	} {
		_, err := f.s.PostReview(t.Context(), c.who, sub.ID, review(c.kind, "needs_work", true, false, false))
		if c.ok && err != nil || !c.ok && !errors.Is(err, ErrForbidden) {
			t.Errorf("%s %s: %v", c.who.Handle, c.kind, err)
		}
	}
	if _, err := f.s.PostReview(t.Context(), f.bob, uuid.New(), review("ai", "passed", true, true, true)); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown submission: %v", err)
	}
}

func TestReviewPlatformKataByAdmin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	admin := createUser(t, f.s.DB, "root", identity.RoleAdmin)
	r := &repos.Repository{Name: "platform-kata", Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	f.s.DB.Create(r)
	k := &katas.Kata{}
	k.ID = r.ID
	f.s.DB.Create(k)
	addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("1", 40), true)
	a, err := f.s.Start(t.Context(), f.bob, "katalog/platform-kata", "")
	if err != nil {
		t.Fatal(err)
	}
	sub := f.submit(t, a, commit1)
	if _, err := f.s.PostReview(t.Context(), admin, sub.ID, review("human", "passed", true, true, true)); err != nil {
		t.Errorf("admin on platform kata: %v", err)
	}
}

func TestReviewValidation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sub := f.submit(t, f.start(t), commit1)
	edit := func(mod func(*ReviewInput)) ReviewInput {
		in := review("ai", "needs_work", true, true, false)
		mod(&in)
		return in
	}
	cases := []struct {
		name, msg string
		in        ReviewInput
	}{
		{"verdict", "verdict", edit(func(in *ReviewInput) { in.Verdict = "maybe" })},
		{"missing", "clean-cancellation", edit(func(in *ReviewInput) { in.Objectives = in.Objectives[:2] })},
		{"unknown", "error-handling", edit(func(in *ReviewInput) { in.Objectives[2].ID = "error-handling" })},
		{"duplicate", "all-results", edit(func(in *ReviewInput) { in.Objectives[2].ID = "all-results" })},
		{"comment", "bounded-concurrency", edit(func(in *ReviewInput) { in.Objectives[0].Comment = strings.Repeat("é", 2001) })},
		{"empty summary", "summary", edit(func(in *ReviewInput) { in.Summary = " " })},
		{"long summary", "summary", edit(func(in *ReviewInput) { in.Summary = strings.Repeat("x", 20001) })},
		{"passed unmet", "clean-cancellation", edit(func(in *ReviewInput) { in.Verdict = "passed" })},
	}
	for _, c := range cases {
		var inv *InvalidReviewError
		if _, err := f.s.PostReview(t.Context(), f.bob, sub.ID, c.in); !errors.As(err, &inv) || !strings.Contains(inv.Msg, c.msg) {
			t.Errorf("%s: %v", c.name, err)
		}
	}

	// Limits are inclusive; objectives are stored sorted by id.
	in := edit(func(in *ReviewInput) {
		in.Objectives[0].Comment = strings.Repeat("é", 2000)
		in.Summary = strings.Repeat("x", 20000)
	})
	rev, err := f.s.PostReview(t.Context(), f.bob, sub.ID, in)
	if err != nil {
		t.Fatal(err)
	}
	var stored Review
	f.s.DB.Take(&stored, "id = ?", rev.ID)
	ids := []string{stored.Objectives[0].ID, stored.Objectives[1].ID, stored.Objectives[2].ID}
	if strings.Join(ids, ",") != "all-results,bounded-concurrency,clean-cancellation" || stored.ObjectivesMet != 2 ||
		stored.ReviewerID == nil || *stored.ReviewerID != f.bob.ID || stored.ReviewerKind != ReviewerAI {
		t.Errorf("stored %v met %d", ids, stored.ObjectivesMet)
	}
	f.wantState(t, sub.AttemptID, StatusNeedsCorrections, 2, false)
	// needs_work with every objective met is allowed.
	if _, err := f.s.PostReview(t.Context(), f.bob, sub.ID, review("ai", "needs_work", true, true, true)); err != nil {
		t.Errorf("needs_work all met: %v", err)
	}
}

// The worked example of design.md: status and progress after each step.
func TestWorkedExample(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	f.wantState(t, a.ID, StatusInProgress, 0, false)

	s1 := f.submit(t, a, commit1)
	f.wantState(t, a.ID, StatusSubmitted, 0, false)

	if _, err := f.s.PostReview(t.Context(), f.bob, s1.ID, review("ai", "needs_work", true, true, false)); err != nil {
		t.Fatal(err)
	}
	f.wantState(t, a.ID, StatusNeedsCorrections, 2, false)

	s2 := f.submit(t, a, strings.Repeat("d", 40))
	if s2.Number != 2 {
		t.Errorf("number %d", s2.Number)
	}
	f.wantState(t, a.ID, StatusSubmitted, 2, false)

	if _, err := f.s.PostReview(t.Context(), f.bob, s2.ID, review("ai", "passed", true, true, true)); err != nil {
		t.Fatal(err)
	}
	f.wantState(t, a.ID, StatusPassed, 3, true)

	// Alice's human review outranks the self-report.
	if _, err := f.s.PostReview(t.Context(), f.alice, s2.ID, review("human", "needs_work", true, false, true)); err != nil {
		t.Fatal(err)
	}
	f.wantState(t, a.ID, StatusNeedsCorrections, 2, false)
}
