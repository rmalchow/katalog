package questionnaires

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const base = "/api/v1/questionnaires"

func TestCreation(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// Created by an agent through an OAuth client.
	r := f.call(t, f.bob, claudeCode, "POST", base, fourQuestions)
	if r.Code != 201 || r.str("status") != "open" || r.str("client") != "Claude Code" || r.str("url") != publicURL+"/q/"+r.str("id") {
		t.Fatalf("agent: %d %s", r.Code, r.Raw)
	}
	created, _ := time.Parse(time.RFC3339Nano, r.str("createdAt"))
	expires, _ := time.Parse(time.RFC3339Nano, r.str("expiresAt"))
	if d := expires.Sub(created); d < 24*time.Hour-time.Second || d > 24*time.Hour+time.Second {
		t.Errorf("expiresAt %s createdAt %s", r.str("expiresAt"), r.str("createdAt"))
	}
	qs, _ := r.Body["questions"].([]any)
	first, _ := qs[0].(map[string]any)
	if len(qs) != 4 || first["label"] != "Goroutines" || r.Body["attempt"] != nil || r.Body["kata"] != nil {
		t.Errorf("body %s", r.Raw)
	}
	if _, ok := r.Body["answers"]; ok {
		t.Errorf("bearer create carries answers: %s", r.Raw)
	}

	// A personal access token; a session.
	if r := f.call(t, f.bob, laptopPAT, "POST", base, fourQuestions); r.str("client") != `token "laptop"` {
		t.Errorf("pat: %s", r.Raw)
	}
	r = f.call(t, f.bob, nil, "POST", base, fourQuestions)
	if r.Code != 201 || r.Body["client"] != nil || r.Body["answered"] == nil {
		t.Errorf("session: %d %s", r.Code, r.Raw)
	}

	// Expiry out of range, too large, invalid, both links, anonymous.
	for _, e := range []string{"2m", "8d"} {
		r := f.call(t, f.bob, nil, "POST", base, strings.Replace(fourQuestions, `"24h"`, `"`+e+`"`, 1))
		if r.Code != 400 || r.errCode() != "bad_request" || !strings.Contains(r.Raw, "expiresIn") {
			t.Errorf("expiresIn %s: %d %s", e, r.Code, r.Raw)
		}
	}
	big := `{"intro":"` + strings.Repeat("x", 70<<10) + `",` + fourQuestions[1:]
	if r := f.call(t, f.bob, nil, "POST", base, big); r.Code != 413 || r.errCode() != "too_large" {
		t.Errorf("70 KiB: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.bob, nil, "POST", base, `{"title":"T","questions":[{"id":"s","type":"scale","prompt":"?","min":1,"max":5,"options":[]}]}`); r.Code != 400 || r.errCode() != "bad_request" {
		t.Errorf("field of another type: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.bob, nil, "POST", base, `{"attempt":"`+f.bobAttempt.String()+`","kata":"alice/go-worker-pool",`+fourQuestions[1:]); r.Code != 400 || r.errCode() != "bad_request" {
		t.Errorf("both links: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, nil, nil, "POST", base, fourQuestions); r.Code != 401 {
		t.Errorf("anonymous: %d", r.Code)
	}
}

func TestOpenLimit(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	small := `{"title":"T","questions":[{"id":"q","type":"text","prompt":"?"}]}`
	var first string
	for i := range MaxOpenPerUser {
		r := f.call(t, f.bob, claudeCode, "POST", base, small)
		if r.Code != 201 {
			t.Fatalf("#%d: %d %s", i+1, r.Code, r.Raw)
		}
		if i == 0 {
			first = r.str("id")
		}
	}
	if r := f.call(t, f.bob, claudeCode, "POST", base, small); r.Code != 429 || r.errCode() != "too_many_questionnaires" {
		t.Fatalf("21st: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.alice, claudeCode, "POST", base, small); r.Code != 201 {
		t.Fatalf("another user: %d", r.Code)
	}
	// One past its expiry no longer counts, even before it is recorded so.
	f.pastExpiry(t, first)
	if r := f.call(t, f.bob, claudeCode, "POST", base, small); r.Code != 201 {
		t.Fatalf("after an expiry: %d %s", r.Code, r.Raw)
	}
}

func TestOwnership(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, claudeCode, "")
	for _, u := range []string{"alice", "admin"} {
		other := f.alice
		if u == "admin" {
			other = f.admin
		}
		for _, c := range []struct{ method, path, body string }{
			{"GET", base + "/" + id, ""},
			{"GET", base + "/" + id + "/result", ""},
			{"PUT", base + "/" + id + "/answers/notes", `{"value":"x"}`},
			{"POST", base + "/" + id + "/submit", ""},
			{"POST", base + "/" + id + "/decline", ""},
			{"POST", base + "/" + id + "/cancel", ""},
			{"DELETE", base + "/" + id, ""},
		} {
			if r := f.call(t, other, nil, c.method, c.path, c.body); r.Code != 404 || r.errCode() != "not_found" {
				t.Errorf("%s %s %s: %d %s", u, c.method, c.path, r.Code, r.Raw)
			}
		}
		if r := f.call(t, other, nil, "GET", base, ""); r.Body["total"] != nil && fmt.Sprint(r.Body["total"]) != "0" {
			t.Errorf("%s lists %s", u, r.Raw)
		}
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/not-a-uuid", ""); r.Code != 404 {
		t.Errorf("garbage id: %d", r.Code)
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.Code != 200 || r.str("status") != "open" {
		t.Errorf("still open for bob: %d %s", r.Code, r.Raw)
	}
}

func TestLifecycle(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// Agent cancels; a later draft is closed; cancel repeated answers it unchanged.
	id := f.create(t, f.bob, claudeCode, "")
	if r := f.call(t, f.bob, claudeCode, "POST", base+"/"+id+"/cancel", ""); r.Code != 200 || r.str("status") != "cancelled" || r.str("endedAt") == "" {
		t.Fatalf("cancel: %d %s", r.Code, r.Raw)
	}
	if r := f.answer(t, f.bob, id, "notes", `"x"`); r.Code != 409 || r.errCode() != "questionnaire_closed" {
		t.Fatalf("draft after cancel: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.bob, claudeCode, "POST", base+"/"+id+"/cancel", ""); r.Code != 200 || r.str("status") != "cancelled" {
		t.Fatalf("cancel again: %d %s", r.Code, r.Raw)
	}
	for _, act := range []string{"submit", "decline"} {
		if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/"+act, ""); r.Code != 409 || r.errCode() != "questionnaire_closed" {
			t.Errorf("%s cancelled: %d %s", act, r.Code, r.Raw)
		}
	}

	// Cancelling a declined one is closed.
	id = f.create(t, f.bob, nil, "")
	if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/decline", ""); r.Code != 200 || r.str("status") != "declined" {
		t.Fatalf("decline: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.bob, claudeCode, "POST", base+"/"+id+"/cancel", ""); r.Code != 409 || r.errCode() != "questionnaire_closed" {
		t.Errorf("cancel declined: %d %s", r.Code, r.Raw)
	}

	// Submit after expiry: closed, and recorded as expired.
	id = f.create(t, f.bob, nil, "")
	f.answer(t, f.bob, id, "goroutines", "4")
	f.answer(t, f.bob, id, "focus", `["sync","ctx"]`)
	f.pastExpiry(t, id)
	if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", ""); r.Code != 409 || r.errCode() != "questionnaire_closed" {
		t.Fatalf("submit after expiry: %d %s", r.Code, r.Raw)
	}
	var st string
	if err := f.db.Raw(`SELECT status FROM questionnaires WHERE id = ?`, id).Scan(&st).Error; err != nil || st != "expired" {
		t.Fatalf("stored status %q %v", st, err)
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.str("status") != "expired" || fmt.Sprint(r.Body["answered"]) != "2" {
		t.Errorf("expired read: %s", r.Raw)
	}
}

func TestAnswering(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, claudeCode, "")

	// Drafts from two tabs: both kept.
	r := f.answer(t, f.bob, id, "goroutines", "2")
	if r.Code != 200 || r.str("question") != "goroutines" || fmt.Sprint(r.Body["value"]) != "2" || r.str("updatedAt") == "" {
		t.Fatalf("save: %d %s", r.Code, r.Raw)
	}
	f.answer(t, f.bob, id, "notes", `"I mostly write Python."`)
	r = f.call(t, f.bob, nil, "GET", base+"/"+id, "")
	answers, _ := r.Body["answers"].(map[string]any)
	if len(answers) != 2 || answers["notes"] != "I mostly write Python." || fmt.Sprint(r.Body["answered"]) != "2" {
		t.Fatalf("two drafts: %s", r.Raw)
	}
	// Clearing with null, "" and [].
	f.answer(t, f.bob, id, "focus", `["ctx"]`)
	for q, v := range map[string]string{"notes": `""`, "focus": `[]`} {
		if r := f.answer(t, f.bob, id, q, v); r.Code != 200 || r.Body["value"] != nil {
			t.Errorf("clear %s: %d %s", q, r.Code, r.Raw)
		}
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); fmt.Sprint(r.Body["answered"]) != "1" {
		t.Errorf("after clearing: %s", r.Raw)
	}

	// Upper bounds at save; unknown question; bad body.
	for q, v := range map[string]string{"closed": `"z"`, "goroutines": `9`, "focus": `["ctx","ctx"]`, "notes": `3`} {
		if r := f.answer(t, f.bob, id, q, v); r.Code != 400 || r.errCode() != "bad_request" {
			t.Errorf("%s=%s: %d %s", q, v, r.Code, r.Raw)
		}
	}
	if r := f.answer(t, f.bob, id, "nope", `"x"`); r.Code != 404 {
		t.Errorf("unknown question: %d", r.Code)
	}
	if r := f.call(t, f.bob, nil, "PUT", base+"/"+id+"/answers/notes", `{"answer":"x"}`); r.Code != 400 {
		t.Errorf("bad body: %d", r.Code)
	}

	// Required question missing, then partial multiple choice: incomplete, naming them.
	f.exec(t, `DELETE FROM questionnaire_answers WHERE questionnaire_id = ?`, id)
	f.answer(t, f.bob, id, "focus", `["ctx"]`)
	r = f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", "")
	if r.Code != 409 || r.errCode() != "answers_incomplete" || !strings.Contains(r.Raw, "goroutines") || !strings.Contains(r.Raw, "focus") {
		t.Fatalf("incomplete: %d %s", r.Code, r.Raw)
	}
	f.answer(t, f.bob, id, "goroutines", "5")
	f.answer(t, f.bob, id, "focus", `["ctx","sync"]`)
	if r := f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", ""); r.Code != 200 || r.str("status") != "submitted" || r.str("submittedAt") == "" {
		t.Fatalf("submit: %d %s", r.Code, r.Raw)
	}
}

func TestAnswersWithheldFromTokens(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, claudeCode, "")
	f.answer(t, f.bob, id, "goroutines", "2")
	f.answer(t, f.bob, id, "focus", `["ctx","sync"]`)
	f.answer(t, f.bob, id, "notes", `"n"`)

	// The agent reads drafts: neither answers nor a count, in the object and the result.
	r := f.call(t, f.bob, claudeCode, "GET", base+"/"+id, "")
	if _, ok := r.Body["answers"]; ok || r.Body["answered"] != nil || r.str("status") != "open" {
		t.Fatalf("bearer open: %s", r.Raw)
	}
	r = f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result", "")
	if len(r.Body) != 3 || r.str("status") != "open" || r.str("expiresAt") == "" {
		t.Fatalf("result open: %s", r.Raw)
	}
	// The learner reads drafts.
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); fmt.Sprint(r.Body["answered"]) != "3" || r.Body["answers"] == nil {
		t.Fatalf("session open: %s", r.Raw)
	}
	// Submitted: the token gets the answers, still no count.
	f.call(t, f.bob, nil, "POST", base+"/"+id+"/submit", "")
	r = f.call(t, f.bob, claudeCode, "GET", base+"/"+id, "")
	if a, _ := r.Body["answers"].(map[string]any); len(a) != 3 || r.Body["answered"] != nil {
		t.Fatalf("bearer submitted: %s", r.Raw)
	}
	r = f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result", "")
	if a, _ := r.Body["answers"].(map[string]any); len(a) != 3 || r.str("submittedAt") == "" || r.str("status") != "submitted" {
		t.Fatalf("result submitted: %s", r.Raw)
	}

	// Declined after drafting: status only.
	id = f.create(t, f.bob, claudeCode, "")
	f.answer(t, f.bob, id, "notes", `"n"`)
	f.call(t, f.bob, nil, "POST", base+"/"+id+"/decline", "")
	r = f.call(t, f.bob, claudeCode, "GET", base+"/"+id, "")
	if _, ok := r.Body["answers"]; ok || r.str("status") != "declined" {
		t.Fatalf("bearer declined: %s", r.Raw)
	}
	r = f.call(t, f.bob, claudeCode, "GET", base+"/"+id+"/result", "")
	if len(r.Body) != 3 || r.str("endedAt") == "" {
		t.Fatalf("result declined: %s", r.Raw)
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); fmt.Sprint(r.Body["answered"]) != "1" {
		t.Fatalf("session declined keeps drafts: %s", r.Raw)
	}
}

func TestListing(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	linked := f.create(t, f.bob, claudeCode, `"attempt":"`+f.bobAttempt.String()+`"`)
	open := f.create(t, f.bob, claudeCode, "")
	declined := f.create(t, f.bob, nil, "")
	f.answer(t, f.bob, declined, "notes", `"n"`)
	f.call(t, f.bob, nil, "POST", base+"/"+declined+"/decline", "")
	f.create(t, f.alice, nil, "")

	ids := func(r res) []string {
		items, _ := r.Body["items"].([]any)
		var out []string
		for _, it := range items {
			m := it.(map[string]any)
			if _, ok := m["answers"]; ok || m["answered"] != nil {
				t.Errorf("list item carries answers: %v", m)
			}
			out = append(out, m["id"].(string))
		}
		return out
	}
	r := f.call(t, f.bob, nil, "GET", base, "")
	if got := ids(r); strings.Join(got, ",") != declined+","+open+","+linked || fmt.Sprint(r.Body["total"]) != "3" || r.Body["nextOffset"] != nil {
		t.Fatalf("all (newest first): %s", r.Raw)
	}
	if got := ids(f.call(t, f.bob, claudeCode, "GET", base+"?status=open", "")); strings.Join(got, ",") != open+","+linked {
		t.Fatalf("open: %v", got)
	}
	if got := ids(f.call(t, f.bob, nil, "GET", base+"?attempt="+f.bobAttempt.String(), "")); strings.Join(got, ",") != linked {
		t.Fatalf("by attempt: %v", got)
	}
	r = f.call(t, f.bob, nil, "GET", base+"?limit=2", "")
	if len(ids(r)) != 2 || fmt.Sprint(r.Body["nextOffset"]) != "2" || fmt.Sprint(r.Body["total"]) != "3" {
		t.Fatalf("page 1: %s", r.Raw)
	}
	if got := ids(f.call(t, f.bob, nil, "GET", base+"?limit=2&offset=2", "")); strings.Join(got, ",") != linked {
		t.Fatalf("page 2: %v", got)
	}
	for _, q := range []string{"status=done", "attempt=x", "limit=0", "limit=101", "offset=-1"} {
		if r := f.call(t, f.bob, nil, "GET", base+"?"+q, ""); r.Code != 400 {
			t.Errorf("%s: %d", q, r.Code)
		}
	}
}

func TestLinks(t *testing.T) {
	t.Parallel()
	f := newFixture(t)

	// Linked to bob's attempt: listed under it, invisible to alice (the kata's author).
	r := f.call(t, f.bob, claudeCode, "POST", base, `{"attempt":"`+f.bobAttempt.String()+`",`+fourQuestions[1:])
	if r.Code != 201 || r.str("attempt") != f.bobAttempt.String() {
		t.Fatalf("attempt link: %d %s", r.Code, r.Raw)
	}
	if c := f.call(t, f.alice, nil, "GET", base+"/"+r.str("id"), "").Code; c != 404 {
		t.Errorf("alice reads bob's: %d", c)
	}
	// Someone else's attempt, an unknown attempt.
	for _, a := range []string{f.carolAttempt.String(), f.kata.String()} {
		if r := f.call(t, f.bob, claudeCode, "POST", base, `{"attempt":"`+a+`",`+fourQuestions[1:]); r.Code != 400 || r.errCode() != "unknown_attempt" {
			t.Errorf("attempt %s: %d %s", a, r.Code, r.Raw)
		}
	}

	// Kata links: unknown, private to someone else, not a kata; alice may link her private kata.
	for _, k := range []string{"alice/nope", "nobody/go-worker-pool", "alice/secret", "bob/go-worker-pool-1"} {
		if r := f.call(t, f.bob, nil, "POST", base, `{"kata":"`+k+`",`+fourQuestions[1:]); r.Code != 400 || r.errCode() != "unknown_kata" {
			t.Errorf("kata %s: %d %s", k, r.Code, r.Raw)
		}
	}
	if r := f.call(t, f.alice, nil, "POST", base, `{"kata":"alice/secret",`+fourQuestions[1:]); r.Code != 201 || r.str("kata") != "alice/secret" {
		t.Errorf("own private kata: %d %s", r.Code, r.Raw)
	}

	// Renamed kata: the old address still links, and every read answers the current one.
	f.exec(t, `UPDATE repositories SET name = 'go-pool' WHERE id = ?`, f.kata)
	r = f.call(t, f.bob, nil, "POST", base, `{"kata":"alice/go-pool",`+fourQuestions[1:])
	if r.Code != 201 || r.str("kata") != "alice/go-pool" {
		t.Fatalf("kata link: %d %s", r.Code, r.Raw)
	}
	id := r.str("id")
	f.exec(t, `UPDATE repositories SET name = 'go-worker-pool' WHERE id = ?`, f.kata)
	f.exec(t, `INSERT INTO repository_redirects (id, owner_id, name, repository_id, created_at, updated_at)
		VALUES (gen_random_uuid(), ?, 'go-pool', ?, now(), now())`, f.alice.ID, f.kata)
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.str("kata") != "alice/go-worker-pool" {
		t.Errorf("renamed kata: %s", r.Raw)
	}
	r = f.call(t, f.bob, nil, "GET", base, "")
	if items, _ := r.Body["items"].([]any); items[0].(map[string]any)["kata"] != "alice/go-worker-pool" {
		t.Errorf("renamed kata in list: %s", r.Raw)
	}
	if r := f.call(t, f.bob, nil, "POST", base, `{"kata":"alice/go-pool",`+fourQuestions[1:]); r.Code != 201 || r.str("kata") != "alice/go-worker-pool" {
		t.Errorf("old address: %d %s", r.Code, r.Raw)
	}
}

func TestDelete(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, nil, "")
	f.answer(t, f.bob, id, "notes", `"n"`)
	if r := f.call(t, f.bob, nil, "DELETE", base+"/"+id, ""); r.Code != 409 || r.errCode() != "questionnaire_open" {
		t.Fatalf("delete while open: %d %s", r.Code, r.Raw)
	}
	f.call(t, f.bob, nil, "POST", base+"/"+id+"/decline", "")
	if r := f.call(t, f.bob, nil, "DELETE", base+"/"+id, ""); r.Code != 204 {
		t.Fatalf("delete declined: %d %s", r.Code, r.Raw)
	}
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.Code != 404 {
		t.Fatalf("after delete: %d", r.Code)
	}
	var n int
	if err := f.db.Raw(`SELECT count(*) FROM questionnaire_answers WHERE questionnaire_id = ?`, id).Scan(&n).Error; err != nil || n != 0 {
		t.Fatalf("answers left: %d %v", n, err)
	}
	// Past its expiry counts as final.
	id = f.create(t, f.bob, nil, "")
	f.pastExpiry(t, id)
	if r := f.call(t, f.bob, nil, "DELETE", base+"/"+id, ""); r.Code != 204 {
		t.Fatalf("delete expired: %d %s", r.Code, r.Raw)
	}
}
