package attempts

import (
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

const commit2 = "b2c3d4e5f60718293a4b5c6d7e8f9012345678a1"

func (f *fixture) request(t *testing.T, u *identity.User, sub uuid.UUID, msg string) (*ReviewRequest, bool) {
	t.Helper()
	rr, created, err := f.s.Request(t.Context(), u, sub, msg)
	if err != nil {
		t.Fatal(err)
	}
	return rr, created
}

func (f *fixture) requestState(t *testing.T, id uuid.UUID) ReviewRequest {
	t.Helper()
	var rr ReviewRequest
	if err := f.s.DB.Take(&rr, "id = ?", id).Error; err != nil {
		t.Fatal(err)
	}
	return rr
}

// notes counts notifications of type typ per recipient handle.
func (f *fixture) notes(t *testing.T, typ string) map[string]int {
	t.Helper()
	var rows []struct {
		Handle string
		N      int
	}
	if err := f.s.DB.Raw(`SELECT u.handle, count(*) AS n FROM notifications n JOIN users u ON u.id = n.user_id
		WHERE n.type = ? GROUP BY u.handle`, typ).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, r := range rows {
		out[r.Handle] = r.N
	}
	return out
}

func wantNotes(t *testing.T, got map[string]int, want map[string]int) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("notifications %v, want %v", got, want)
	}
	for k, v := range want {
		if got[k] != v {
			t.Fatalf("notifications %v, want %v", got, want)
		}
	}
}

func noteID(t *testing.T, f *fixture, typ string, u *identity.User) string {
	t.Helper()
	var id string
	f.s.DB.Raw(`SELECT id FROM notifications WHERE type = ? AND user_id = ? ORDER BY id DESC LIMIT 1`, typ, u.ID).Scan(&id)
	return id
}

// TestRequestWalkthrough follows the table of design Decision 3 step by step.
func TestRequestWalkthrough(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	// Step 1: bob submits; his agent posts an AI review needs_work.
	sub1 := f.submit(t, a, commit1)
	if _, err := f.s.PostReview(t.Context(), f.bob, sub1.ID, review("ai", "needs_work", true, false, false)); err != nil {
		t.Fatal(err)
	}
	subs := f.subscribe(t, f.bob, f.alice, f.carol)
	bob, alice, carol := subs[0], subs[1], subs[2]
	ev := func(rr *ReviewRequest) map[string]any {
		return map[string]any{"reviewRequest": rr.ID.String(), "attempt": a.ID.String(),
			"submission": rr.SubmissionID.String(), "kata": "alice/go-worker-pool"}
	}

	// Step 2: request R1 with a message.
	r1, created := f.request(t, f.bob, sub1.ID, "Is the feeder leak real?")
	if !created || r1.State != RequestOpen || r1.Message != "Is the feeder leak real?" || r1.KataID != f.kata.ID {
		t.Fatalf("R1 %+v created=%v", r1, created)
	}
	wantNotes(t, f.notes(t, TypeReviewRequested), map[string]int{"alice": 1})
	var data struct{ Actor, Message, Attempt string }
	f.s.DB.Raw(`SELECT data->>'actor' AS actor, data->>'message' AS message, data->>'attempt' AS attempt
		FROM notifications WHERE type = ?`, TypeReviewRequested).Scan(&data)
	if data.Actor != "bob" || data.Message != "Is the feeder leak real?" || data.Attempt != "go-worker-pool-1" {
		t.Fatalf("notification data %+v", data)
	}
	want(t, bob, "review.requested", ev(r1))
	want(t, alice, "notification.created", map[string]any{"notification": noteID(t, f, TypeReviewRequested, f.alice)})
	want(t, alice, "review.requested", ev(r1))

	// Step 3: same request again: the existing one, nothing new.
	again, created := f.request(t, f.bob, sub1.ID, "other text")
	if created || again.ID != r1.ID || again.Message != r1.Message {
		t.Fatalf("again %+v created=%v", again, created)
	}
	wantNotes(t, f.notes(t, TypeReviewRequested), map[string]int{"alice": 1})

	// Step 4: submission/2 and a request on it withdraw R1 silently.
	sub2 := f.submit(t, a, commit2)
	for _, s := range []int{0, 1} {
		want(t, subs[s], "submission.created", map[string]any{"attempt": a.ID.String(), "submission": sub2.ID.String(),
			"kata": "alice/go-worker-pool"})
	}
	r2, created := f.request(t, f.bob, sub2.ID, "")
	if !created || r2.State != RequestOpen {
		t.Fatalf("R2 %+v", r2)
	}
	if got := f.requestState(t, r1.ID); got.State != RequestWithdrawn || got.ClosedAt == nil {
		t.Fatalf("R1 after R2: %+v", got)
	}
	wantNotes(t, f.notes(t, TypeReviewRequested), map[string]int{"alice": 2})
	wantNotes(t, f.notes(t, TypeRequestWithdrawn), nil)
	want(t, bob, "review.request.withdrawn", ev(r1))
	want(t, bob, "review.requested", ev(r2))
	want(t, alice, "review.request.withdrawn", ev(r1))
	want(t, alice, "notification.created", map[string]any{"notification": noteID(t, f, TypeReviewRequested, f.alice)})
	want(t, alice, "review.requested", ev(r2))

	// An AI review does not answer R2.
	if _, err := f.s.PostReview(t.Context(), f.bob, sub2.ID, review("ai", "passed", true, true, true)); err != nil {
		t.Fatal(err)
	}
	if got := f.requestState(t, r2.ID); got.State != RequestOpen {
		t.Fatalf("R2 after AI review: %+v", got)
	}
	st := map[string]any{"attempt": a.ID.String(), "submission": sub2.ID.String(), "kata": "alice/go-worker-pool"}
	want(t, bob, "review.posted", st)
	want(t, alice, "review.posted", st)

	// Step 5: requesting on submission/1 is refused.
	if _, _, err := f.s.Request(t.Context(), f.bob, sub1.ID, ""); !errors.Is(err, ErrNotLatest) {
		t.Fatalf("step 5: %v", err)
	}

	// Step 6: alice's human review answers R2 and tells bob.
	rev, err := f.s.PostReview(t.Context(), f.alice, sub2.ID, review("human", "passed", true, true, true))
	if err != nil {
		t.Fatal(err)
	}
	got := f.requestState(t, r2.ID)
	if got.State != RequestAnswered || got.ClosedAt == nil || got.AnswerReviewID == nil || *got.AnswerReviewID != rev.ID {
		t.Fatalf("R2 after human review: %+v", got)
	}
	f.wantState(t, a.ID, StatusPassed, 3, true)
	wantNotes(t, f.notes(t, TypeReviewPosted), map[string]int{"bob": 1})
	want(t, bob, "review.posted", st)
	want(t, bob, "notification.created", map[string]any{"notification": noteID(t, f, TypeReviewPosted, f.bob)})
	want(t, alice, "review.posted", st)

	// Step 7: already reviewed by a human.
	if _, _, err := f.s.Request(t.Context(), f.bob, sub2.ID, ""); !errors.Is(err, ErrAlreadyReviewed) {
		t.Fatalf("step 7: %v", err)
	}
	f.wantNothing(t, bob, f.bob)
	f.wantNothing(t, alice, f.alice)
	f.wantNothing(t, carol, f.carol)
}

func TestRequestConcurrentDoublePost(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	sub := f.submit(t, f.start(t), commit1)
	var wg sync.WaitGroup
	results := make([]bool, 2)
	errs := make([]error, 2)
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, results[i], errs[i] = f.s.Request(t.Context(), f.bob, sub.ID, "")
		}()
	}
	wg.Wait()
	if errs[0] != nil || errs[1] != nil || results[0] == results[1] {
		t.Fatalf("created %v errors %v", results, errs)
	}
	var n int
	f.s.DB.Raw(`SELECT count(*) FROM review_requests`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d rows", n)
	}
	wantNotes(t, f.notes(t, TypeReviewRequested), map[string]int{"alice": 1})
}

func TestRequestWithdraw(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	sub := f.submit(t, a, commit1)
	rr, _ := f.request(t, f.bob, sub.ID, "please")
	if _, err := f.s.Withdraw(t.Context(), f.carol, rr.ID); !errors.Is(err, ErrForbidden) {
		t.Fatalf("carol: %v", err)
	}
	if _, err := f.s.Withdraw(t.Context(), f.bob, uuid.New()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown: %v", err)
	}
	got, err := f.s.Withdraw(t.Context(), f.bob, rr.ID)
	if err != nil || got.State != RequestWithdrawn || got.ClosedAt == nil {
		t.Fatalf("withdraw: %+v %v", got, err)
	}
	wantNotes(t, f.notes(t, TypeRequestWithdrawn), map[string]int{"alice": 1})
	var email string
	f.s.DB.Raw(`SELECT email_state FROM notifications WHERE type = ?`, TypeRequestWithdrawn).Scan(&email)
	if email != "none" {
		t.Fatalf("request_withdrawn email %s", email)
	}
	if _, err := f.s.Withdraw(t.Context(), f.bob, rr.ID); !errors.Is(err, ErrRequestClosed) {
		t.Fatalf("again: %v", err)
	}
	// A withdrawn request can be followed by a new one on the same submission.
	if _, created := f.request(t, f.bob, sub.ID, ""); !created {
		t.Fatal("no new request after withdrawal")
	}
}

func TestRequestNoReviewer(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a, err := f.s.Start(t.Context(), f.alice, "alice/go-worker-pool", "")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := f.s.Submit(t.Context(), f.alice, a.ID, commit1)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.Request(t.Context(), f.alice, sub.ID, ""); !errors.Is(err, ErrNoReviewer) {
		t.Fatalf("own kata: %v", err)
	}
	if _, _, err := f.s.Request(t.Context(), f.bob, sub.ID, ""); !errors.Is(err, ErrForbidden) {
		t.Fatalf("not the learner: %v", err)
	}
	if _, _, err := f.s.Request(t.Context(), f.alice, sub.ID, strings.Repeat("x", 2001)); err == nil {
		t.Fatal("long message accepted")
	}
}

func TestRequestPlatformKataOtherAdmins(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	createUser(t, f.s.DB, "root", identity.RoleAdmin)
	ops := createUser(t, f.s.DB, "ops", identity.RoleAdmin)
	r := &repos.Repository{Name: "platform-kata", Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	f.s.DB.Create(r)
	k := &katas.Kata{}
	k.ID = r.ID
	f.s.DB.Create(k)
	addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("1", 40), true)
	a, err := f.s.Start(t.Context(), ops, "katalog/platform-kata", "")
	if err != nil {
		t.Fatal(err)
	}
	sub, err := f.s.Submit(t.Context(), ops, a.ID, commit1)
	if err != nil {
		t.Fatal(err)
	}
	f.request(t, ops, sub.ID, "")
	wantNotes(t, f.notes(t, TypeReviewRequested), map[string]int{"root": 1})
}

// TestRequestRollback: a failure late in the transaction leaves no request, no withdrawal, no answer.
func TestRequestRollback(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	sub1 := f.submit(t, a, commit1)
	r1, _ := f.request(t, f.bob, sub1.ID, "")
	sub2 := f.submit(t, a, commit2)
	if err := f.s.DB.Exec(`CREATE FUNCTION fail_notify() RETURNS trigger LANGUAGE plpgsql AS
		$$ BEGIN RAISE EXCEPTION 'boom'; END $$;
		CREATE TRIGGER fail_notify BEFORE INSERT ON notifications FOR EACH ROW EXECUTE FUNCTION fail_notify();`).Error; err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.s.Request(t.Context(), f.bob, sub2.ID, ""); err == nil {
		t.Fatal("request succeeded")
	}
	var n int
	f.s.DB.Raw(`SELECT count(*) FROM review_requests`).Scan(&n)
	if got := f.requestState(t, r1.ID); n != 1 || got.State != RequestOpen {
		t.Fatalf("after failed request: %d rows, R1 %s", n, got.State)
	}
	if _, err := f.s.PostReview(t.Context(), f.alice, sub1.ID, review("human", "needs_work", true, false, false)); err == nil {
		t.Fatal("review succeeded")
	}
	if got := f.requestState(t, r1.ID); got.State != RequestOpen || got.AnswerReviewID != nil {
		t.Fatalf("after failed review: %+v", got)
	}
}

func TestRequestHandlers(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	a := f.start(t)
	sub1 := f.submit(t, a, commit1)
	path := func(s *Submission) string { return "/api/v1/submissions/" + s.ID.String() + "/review-requests" }

	code, m := f.do(f.bob, "POST", path(sub1), `{"message":"Is the feeder leak real?"}`)
	if code != 201 || m["state"] != "open" || m["message"] != "Is the feeder leak real?" || m["learner"] != "bob" ||
		m["closedAt"] != nil || m["createdAt"] == nil {
		t.Fatalf("post: %d %v", code, m)
	}
	if at := m["attempt"].(map[string]any); at["id"] != a.ID.String() || at["name"] != "go-worker-pool-1" {
		t.Fatalf("attempt %v", at)
	}
	if s := m["submission"].(map[string]any); s["id"] != sub1.ID.String() || s["number"] != 1.0 {
		t.Fatalf("submission %v", s)
	}
	if k := m["kata"].(map[string]any); k["owner"] != "alice" || k["name"] != "go-worker-pool" || k["title"] != f.v1.Manifest.Title {
		t.Fatalf("kata %v", k)
	}
	r1 := m["id"].(string)
	if code, again := f.do(f.bob, "POST", path(sub1), ""); code != 200 || again["id"] != r1 {
		t.Fatalf("again (empty body): %d %v", code, again)
	}

	for _, c := range []struct {
		u            *identity.User
		method, path string
		body         string
		status       int
		code         string
	}{
		{f.carol, "POST", path(sub1), `{}`, 403, "forbidden"},
		{f.bob, "POST", "/api/v1/submissions/" + uuid.NewString() + "/review-requests", `{}`, 404, "not_found"},
		{f.bob, "POST", path(sub1), `{"message":"` + strings.Repeat("x", 2001) + `"}`, 400, "bad_request"},
		{f.carol, "DELETE", "/api/v1/review-requests/" + r1, "", 403, "forbidden"},
		{f.bob, "DELETE", "/api/v1/review-requests/" + uuid.NewString(), "", 404, "not_found"},
		{f.bob, "GET", "/api/v1/review-requests", "", 400, "bad_request"},
		{f.bob, "GET", "/api/v1/review-requests?for=all", "", 400, "bad_request"},
		{f.bob, "GET", "/api/v1/katas/alice/go-worker-pool/review-requests?state=closed", "", 400, "bad_request"},
		{nil, "GET", "/api/v1/katas/alice/go-worker-pool/review-requests", "", 401, ""},
	} {
		code, m := f.do(c.u, c.method, c.path, c.body)
		if code != c.status || (c.code != "" && errCode(m) != c.code) {
			t.Errorf("%s %s: %d %v, want %d %s", c.method, c.path, code, m, c.status, c.code)
		}
	}

	// Detail: reviewRequest per submission and humanReviewers.
	sub2 := f.submit(t, a, commit2)
	code, d := f.do(f.alice, "GET", "/api/v1/attempts/"+a.ID.String(), "")
	if code != 200 || d["kata"].(map[string]any)["humanReviewers"] != true {
		t.Fatalf("detail: %d %v", code, d["kata"])
	}
	subs := d["submissions"].([]any)
	if rq := subs[0].(map[string]any)["reviewRequest"].(map[string]any); rq["id"] != r1 || rq["state"] != "open" ||
		rq["message"] != "Is the feeder leak real?" {
		t.Fatalf("submission 1 request %v", rq)
	}
	if subs[1].(map[string]any)["reviewRequest"] != nil {
		t.Fatalf("submission 2 request %v", subs[1])
	}
	if _, l := f.do(f.bob, "GET", "/api/v1/attempts", ""); l["attempts"].([]any)[0].(map[string]any)["kata"].(map[string]any)["humanReviewers"] != nil {
		t.Fatal("humanReviewers in a list")
	}

	// 409s.
	if code, m := f.do(f.bob, "POST", path(sub1), `{}`); code != 409 || errCode(m) != "not_latest_submission" {
		t.Fatalf("not latest: %d %v", code, m)
	}
	_, r2 := f.do(f.bob, "POST", path(sub2), `{}`)
	if code, m := f.do(f.bob, "DELETE", "/api/v1/review-requests/"+r1, ""); code != 409 || errCode(m) != "request_closed" {
		t.Fatalf("withdrawn R1: %d %v", code, m)
	}
	if code, m := f.do(f.bob, "DELETE", "/api/v1/review-requests/"+r2["id"].(string), ""); code != 200 || m["state"] != "withdrawn" || m["closedAt"] == nil {
		t.Fatalf("withdraw: %d %v", code, m)
	}
	_, r3 := f.do(f.bob, "POST", path(sub2), `{"message":"third"}`)
	f.do(f.alice, "POST", "/api/v1/submissions/"+sub2.ID.String()+"/reviews",
		`{"reviewerKind":"human","verdict":"needs_work","summary":"s","objectives":[{"id":"bounded-concurrency","met":true},{"id":"all-results","met":false},{"id":"clean-cancellation","met":false}]}`)
	if code, m := f.do(f.bob, "POST", path(sub2), `{}`); code != 409 || errCode(m) != "already_reviewed" {
		t.Fatalf("already reviewed: %d %v", code, m)
	}
	own, _ := f.s.Start(t.Context(), f.alice, "alice/go-worker-pool", "")
	ownSub, _ := f.s.Submit(t.Context(), f.alice, own.ID, commit1)
	if code, m := f.do(f.alice, "POST", path(ownSub), `{}`); code != 409 || errCode(m) != "no_reviewer" {
		t.Fatalf("no reviewer: %d %v", code, m)
	}
	if _, d := f.do(f.alice, "GET", "/api/v1/attempts/"+own.ID.String(), ""); d["kata"].(map[string]any)["humanReviewers"] != false {
		t.Fatalf("own attempt kata %v", d["kata"])
	}

	// Queue: R1 and R2 withdrawn, R3 answered; a fresh attempt adds two open ones.
	b := f.start(t)
	f.do(f.bob, "POST", path(f.submit(t, b, commit1)), `{}`)
	c := f.start(t)
	_, r5 := f.do(f.bob, "POST", path(f.submit(t, c, commit1)), `{}`)
	ids := func(m map[string]any) []string {
		var out []string
		for _, it := range m["items"].([]any) {
			out = append(out, it.(map[string]any)["id"].(string))
		}
		return out
	}
	q := "/api/v1/katas/alice/go-worker-pool/review-requests"
	code, open := f.do(f.carol, "GET", q, "")
	if code != 200 || len(ids(open)) != 2 || ids(open)[0] != r5["id"] || open["next"] != nil {
		t.Fatalf("open queue: %d %v", code, open)
	}
	if _, m := f.do(f.carol, "GET", q+"?state=answered", ""); len(ids(m)) != 1 || ids(m)[0] != r3["id"] {
		t.Fatalf("answered: %v", m)
	}
	if _, m := f.do(f.carol, "GET", q+"?state=withdrawn", ""); len(ids(m)) != 2 {
		t.Fatalf("withdrawn: %v", m)
	}
	_, p1 := f.do(f.carol, "GET", q+"?state=all&limit=3", "")
	_, p2 := f.do(f.carol, "GET", q+"?state=all&limit=3&after="+p1["next"].(string), "")
	if len(ids(p1)) != 3 || p1["next"] != ids(p1)[2] || len(ids(p2)) != 2 || p2["next"] != nil || ids(p2)[1] != r1 {
		t.Fatalf("paging: %v / %v", p1, p2)
	}

	// for=me: alice sees the open ones of her kata, bob none.
	if _, m := f.do(f.alice, "GET", "/api/v1/review-requests?for=me", ""); len(ids(m)) != 2 ||
		m["items"].([]any)[0].(map[string]any)["kata"].(map[string]any)["name"] != "go-worker-pool" {
		t.Fatalf("alice for=me: %v", m)
	}
	if _, m := f.do(f.bob, "GET", "/api/v1/review-requests?for=me", ""); len(ids(m)) != 0 {
		t.Fatalf("bob for=me: %v", m)
	}

	// A private kata is 404 to non-writers.
	f.s.DB.Model(&repos.Repository{}).Where("id = ?", f.kata.ID).Update("visibility", repos.VisibilityPrivate)
	if code, _ := f.do(f.carol, "GET", q, ""); code != 404 {
		t.Fatalf("private kata: %d", code)
	}
	if code, _ := f.do(f.alice, "GET", q, ""); code != 200 {
		t.Fatalf("private kata, writer: %d", code)
	}
}

func TestRequestForMeAdmin(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	root := createUser(t, f.s.DB, "root", identity.RoleAdmin)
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
	rr, _ := f.request(t, f.bob, f.submit(t, a, commit1).ID, "")
	code, m := f.do(root, "GET", "/api/v1/review-requests?for=me", "")
	items := m["items"].([]any)
	if code != 200 || len(items) != 1 || items[0].(map[string]any)["id"] != rr.ID.String() ||
		items[0].(map[string]any)["kata"].(map[string]any)["owner"] != "katalog" {
		t.Fatalf("admin for=me: %d %v", code, m)
	}
	if _, m := f.do(f.alice, "GET", "/api/v1/review-requests?for=me", ""); len(m["items"].([]any)) != 0 {
		t.Fatalf("alice for=me: %v", m)
	}
}
