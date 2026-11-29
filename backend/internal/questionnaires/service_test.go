package questionnaires

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/oauth"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// No t.Parallel: dbtest.New serialises on the migration lock.

const publicURL = "https://www.katalog.test"

// Credentials as oauth.Authenticate puts them into the request context.
var (
	claudeCode = &oauth.Credential{Kind: "oauth", ClientID: "cc", ClientName: "Claude Code", Scopes: []string{"katalog"}}
	laptopPAT  = &oauth.Credential{Kind: "pat", Name: "laptop", Scopes: []string{"katalog"}}
)

type fixture struct {
	db                       *gorm.DB
	s                        *Service
	bob, alice, carol, admin *identity.User
	kata, privateKata        uuid.UUID // alice/go-worker-pool (signed in), alice/secret (private)
	bobAttempt, carolAttempt uuid.UUID
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	gdb := dbtest.New(t)
	if err := instance.EnsureSeeded(t.Context(), gdb, config.InstanceSeed{Name: "Katalog", ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	user := func(handle string, role identity.Role) *identity.User {
		email := handle + "@example.org"
		u := &identity.User{Handle: handle, Email: &email, EmailVerifiedAt: &now, Role: role, Status: identity.StatusActive}
		if err := gdb.Create(u).Error; err != nil {
			t.Fatal(err)
		}
		return u
	}
	f := &fixture{db: gdb, bob: user("bob", identity.RoleUser), alice: user("alice", identity.RoleUser),
		carol: user("carol", identity.RoleUser), admin: user("root", identity.RoleAdmin)}
	f.kata = f.repo(t, f.alice, "go-worker-pool", "kata", "signed_in")
	f.privateKata = f.repo(t, f.alice, "secret", "kata", "private")
	version := uuid.New()
	f.exec(t, `INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest, learner_instructions,
		search_text, created_at, updated_at, published_at) VALUES (?, ?, 1, 0, 0, ?, '{}', '', '', now(), now(), now())`,
		version, f.kata, strings.Repeat("a", 40))
	f.bobAttempt = f.repo(t, f.bob, "go-worker-pool-1", "attempt", "private")
	f.carolAttempt = f.repo(t, f.carol, "go-worker-pool-1", "attempt", "private")
	for _, a := range []uuid.UUID{f.bobAttempt, f.carolAttempt} {
		f.exec(t, `INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at)
			VALUES (?, ?, ?, 'in_progress', 0, now(), now())`, a, f.kata, version)
	}
	f.s = New(gdb, nil, repos.New(gdb, repos.Config{}), publicURL)
	return f
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if err := f.db.Exec(sql, args...).Error; err != nil {
		t.Fatal(err)
	}
}

// repo inserts a repository (and its katas row for a kata) and returns its id.
func (f *fixture) repo(t *testing.T, owner *identity.User, name, kind, vis string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.exec(t, `INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, now(), now())`, id, owner.ID, name, kind, vis)
	if kind == "kata" {
		f.exec(t, `INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, ?, now(), now())`, id, id.String()[:8])
	}
	return id
}

// res is a decoded api answer.
type res struct {
	Code int
	Body map[string]any
	Raw  string
}

func (r res) str(k string) string { s, _ := r.Body[k].(string); return s }

func (r res) errCode() string {
	e, _ := r.Body["error"].(map[string]any)
	c, _ := e["code"].(string)
	return c
}

// call serves method path body as u, with the bearer credential cred when not nil (a session
// otherwise), through Mount.
func (f *fixture) call(t *testing.T, u *identity.User, cred *oauth.Credential, method, path, body string) res {
	t.Helper()
	return callSvc(t, f.s, u, cred, method, path, body)
}

// callSvc is call on s; parent, when given, is the request's base context.
func callSvc(t *testing.T, s *Service, u *identity.User, cred *oauth.Credential, method, path, body string, parent ...context.Context) res {
	t.Helper()
	mux := http.NewServeMux()
	Mount(mux, s)
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	ctx := r.Context()
	if len(parent) > 0 {
		ctx = parent[0]
	}
	if cred != nil {
		ctx = oauth.WithCredential(ctx, cred)
	}
	if u != nil {
		ctx = identity.WithUser(ctx, u)
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(ctx))
	out := res{Code: w.Code, Raw: w.Body.String()}
	if w.Body.Len() > 0 {
		dec := json.NewDecoder(bytes.NewReader(w.Body.Bytes()))
		dec.UseNumber()
		_ = dec.Decode(&out.Body)
	}
	return out
}

const fourQuestions = `{"title":"Before we pick a kata","expiresIn":"24h","questions":[
	{"id":"goroutines","label":"Goroutines","type":"scale","required":true,"prompt":"How comfortable?","min":1,"max":5},
	{"id":"focus","type":"multiple","min":2,"prompt":"Practise?","options":[{"id":"channels","label":"Channels"},{"id":"sync","label":"sync"},{"id":"ctx","label":"ctx"}]},
	{"id":"closed","type":"single","prompt":"What prints?","options":[{"id":"a","label":"0 false"},{"id":"b","label":"panic"}]},
	{"id":"notes","type":"text","multiline":true,"prompt":"Anything else?"}]}`

// create posts fourQuestions (plus extra top-level fields) as u with cred and returns the id.
func (f *fixture) create(t *testing.T, u *identity.User, cred *oauth.Credential, extra string) string {
	t.Helper()
	body := fourQuestions
	if extra != "" {
		body = "{" + extra + "," + body[1:]
	}
	r := f.call(t, u, cred, "POST", "/api/v1/questionnaires", body)
	if r.Code != 201 {
		t.Fatalf("create: %d %s", r.Code, r.Raw)
	}
	return r.str("id")
}

func (f *fixture) answer(t *testing.T, u *identity.User, id, q, value string) res {
	t.Helper()
	return f.call(t, u, nil, "PUT", "/api/v1/questionnaires/"+id+"/answers/"+q, `{"value":`+value+`}`)
}

// pastExpiry moves questionnaire id's expiry into the past.
func (f *fixture) pastExpiry(t *testing.T, id string) {
	t.Helper()
	f.exec(t, `UPDATE questionnaires SET expires_at = now() - interval '1 second', created_at = now() - interval '1 hour' WHERE id = ?`, id)
}

// startHub runs a hub on the test database until the test ends and waits until it listens.
func startHub(t *testing.T, gdb *gorm.DB) *events.Hub {
	t.Helper()
	h := events.NewHub(dbtest.URL(t, gdb), slog.New(slog.DiscardHandler))
	probe := h.Subscribe(uuid.New())
	defer probe.Close()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })
	select {
	case d := <-probe.C:
		if d.Type != events.Resync {
			t.Fatalf("first delivery %s, want resync", d.Type)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("hub never started listening")
	}
	return h
}

// delivery is a received event with decoded data.
type delivery struct {
	Type string
	Data map[string]any
}

// drain publishes a marker to each sub's user and returns what each sub received before it.
func (f *fixture) drain(t *testing.T, subs map[*events.Sub]uuid.UUID) map[*events.Sub][]delivery {
	t.Helper()
	marker := "test.marker." + uuid.NewString()[:8]
	for _, u := range subs {
		if err := events.Publish(t.Context(), f.db, events.Event{Type: marker, Users: []uuid.UUID{u}}); err != nil {
			t.Fatal(err)
		}
	}
	out := map[*events.Sub][]delivery{}
	for sub := range subs {
		for {
			var d events.Delivery
			select {
			case d = <-sub.C:
			case <-time.After(5 * time.Second):
				t.Fatal("marker not delivered within 5 s")
			}
			if d.Type == marker {
				break
			}
			var data map[string]any
			_ = json.Unmarshal(d.Data, &data)
			out[sub] = append(out[sub], delivery{d.Type, data})
		}
	}
	return out
}

// notification is user's stored notification of questionnaire id, rendered through the inbox api.
type notification struct {
	Exists     bool
	Read       bool
	EmailState string
	Title      string
	Text       string
	Link       struct{ Label, Href string }
}

func (f *fixture) notification(t *testing.T, u *identity.User, id string) notification {
	t.Helper()
	var rows []struct {
		ID         uuid.UUID
		Read       bool
		EmailState string
	}
	if err := f.db.Raw(`SELECT id, read_at IS NOT NULL AS read, email_state FROM notifications WHERE user_id = ? AND idempotency_key = ?`,
		u.ID, "questionnaire:"+id).Scan(&rows).Error; err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		return notification{}
	}
	n := notification{Exists: true, Read: rows[0].Read, EmailState: rows[0].EmailState}
	mux := http.NewServeMux()
	notifications.Mount(mux, notifications.New(f.db, nil, publicURL))
	r := httptest.NewRequest("GET", "/api/v1/me/notifications/"+rows[0].ID.String(), nil)
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r.WithContext(identity.WithUser(r.Context(), u)))
	if err := json.Unmarshal(w.Body.Bytes(), &n); err != nil || w.Code != 200 {
		t.Fatalf("notification view %d %s", w.Code, w.Body)
	}
	return n
}

func TestEventsOfEachStateChange(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	bobSub, aliceSub := f.s.hub.Subscribe(f.bob.ID), f.s.hub.Subscribe(f.alice.ID)
	defer bobSub.Close()
	defer aliceSub.Close()
	subs := map[*events.Sub]uuid.UUID{bobSub: f.bob.ID, aliceSub: f.alice.ID}
	attempt := f.bobAttempt.String()
	expect := func(step string, want ...delivery) {
		t.Helper()
		got := f.drain(t, subs)
		if len(got[aliceSub]) != 0 {
			t.Errorf("%s: alice received %+v", step, got[aliceSub])
		}
		var mine []delivery
		for _, d := range got[bobSub] {
			if strings.HasPrefix(d.Type, "questionnaire.") {
				mine = append(mine, d)
			}
		}
		if len(mine) != len(want) {
			t.Fatalf("%s: bob received %+v, want %+v", step, mine, want)
		}
		for i := range want {
			if mine[i].Type != want[i].Type || len(mine[i].Data) != len(want[i].Data) {
				t.Fatalf("%s: bob received %+v, want %+v", step, mine[i], want[i])
			}
			for k, v := range want[i].Data {
				if mine[i].Data[k] != v {
					t.Fatalf("%s: %s data %+v, want %+v", step, mine[i].Type, mine[i].Data, want[i].Data)
				}
			}
		}
	}

	// Created by the agent, linked to the attempt.
	id := f.create(t, f.bob, claudeCode, `"attempt":"`+attempt+`"`)
	expect("create", delivery{"questionnaire.created", map[string]any{"questionnaire": id, "attempt": attempt}})
	// Draft saved, and cleared.
	f.answer(t, f.bob, id, "notes", `"I mostly write Python."`)
	expect("draft", delivery{"questionnaire.answered", map[string]any{"questionnaire": id, "attempt": attempt, "question": "notes"}})
	f.answer(t, f.bob, id, "notes", `null`)
	expect("clear", delivery{"questionnaire.answered", map[string]any{"questionnaire": id, "attempt": attempt, "question": "notes"}})
	// Submitted.
	f.answer(t, f.bob, id, "goroutines", `2`)
	expect("draft 2", delivery{"questionnaire.answered", map[string]any{"questionnaire": id, "attempt": attempt, "question": "goroutines"}})
	if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit %d %s", r.Code, r.Raw)
	}
	expect("submit", delivery{"questionnaire.submitted", map[string]any{"questionnaire": id, "attempt": attempt}})

	// Without a link: declined, cancelled, expired (lazily, on a read).
	for _, c := range []struct{ act, typ string }{{"decline", "declined"}, {"cancel", "cancelled"}, {"expire", "expired"}} {
		id := f.create(t, f.bob, nil, "")
		expect("create "+c.typ, delivery{"questionnaire.created", map[string]any{"questionnaire": id}})
		if c.act == "expire" {
			f.pastExpiry(t, id)
			f.call(t, f.bob, nil, "GET", "/api/v1/questionnaires/"+id, "")
			f.call(t, f.bob, nil, "GET", "/api/v1/questionnaires/"+id, "") // recorded once, announced once
		} else if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/"+c.act, ""); r.Code != 200 {
			t.Fatalf("%s %d %s", c.act, r.Code, r.Raw)
		}
		expect(c.typ, delivery{"questionnaire." + c.typ, map[string]any{"questionnaire": id}})
	}

	// A refused write publishes nothing; a deletion neither.
	if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/decline", ""); r.Code != 409 {
		t.Fatalf("decline submitted: %d", r.Code)
	}
	if r := f.call(t, f.bob, nil, "DELETE", "/api/v1/questionnaires/"+id, ""); r.Code != 204 {
		t.Fatalf("delete: %d %s", r.Code, r.Raw)
	}
	expect("refused and deleted")
}

func TestInboxNotification(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.s.hub = startHub(t, f.db)
	sub := f.s.hub.Subscribe(f.bob.ID)
	defer sub.Close()

	// Agent's request to its own user: questions arrive in the inbox, unread, no email by default
	// (bob's address is verified).
	id := f.create(t, f.bob, claudeCode, "")
	n := f.notification(t, f.bob, id)
	if !n.Exists || n.Read || n.EmailState != "none" || n.Title != "Claude Code has 4 questions for you" ||
		n.Link.Href != "/q/"+id || n.Link.Label != "Answer" || n.Text != `"Before we pick a kata"` {
		t.Fatalf("created: %+v", n)
	}
	got := f.drain(t, map[*events.Sub]uuid.UUID{sub: f.bob.ID})[sub]
	if len(got) != 2 || got[0].Type != "questionnaire.created" || got[1].Type != "notification.created" {
		t.Fatalf("create events %+v", got)
	}

	// Answered: read, says so, notification.read published.
	f.answer(t, f.bob, id, "goroutines", "3")
	f.answer(t, f.bob, id, "focus", `["channels","ctx"]`)
	if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit %d %s", r.Code, r.Raw)
	}
	n = f.notification(t, f.bob, id)
	if !n.Read || n.Text != `"Before we pick a kata" Answered.` || n.Link.Label != "View" {
		t.Fatalf("answered: %+v", n)
	}
	got = f.drain(t, map[*events.Sub]uuid.UUID{sub: f.bob.ID})[sub]
	var types []string
	for _, d := range got {
		types = append(types, d.Type)
	}
	if strings.Join(types, " ") != "questionnaire.answered questionnaire.answered questionnaire.submitted notification.read" {
		t.Fatalf("submit events %v", types)
	}

	// Deleted with the questionnaire.
	if r := f.call(t, f.bob, nil, "DELETE", "/api/v1/questionnaires/"+id, ""); r.Code != 204 {
		t.Fatalf("delete %d", r.Code)
	}
	if n := f.notification(t, f.bob, id); n.Exists {
		t.Fatalf("notification survived deletion: %+v", n)
	}

	// Created in the browser: none.
	id = f.create(t, f.bob, nil, "")
	if n := f.notification(t, f.bob, id); n.Exists {
		t.Fatalf("session creation notified: %+v", n)
	}

	// A PAT: labelled as the token; one question says "a question".
	r := f.call(t, f.bob, laptopPAT, "POST", "/api/v1/questionnaires",
		`{"title":"One","questions":[{"id":"q","type":"text","prompt":"?"}]}`)
	if n := f.notification(t, f.bob, r.str("id")); n.Title != `token "laptop" has a question for you` {
		t.Fatalf("pat: %+v", n)
	}

	// Expired unanswered, through the lazy expiry; declined and withdrawn say so.
	ends := map[string]string{"expire": "Expired unanswered.", "decline": "You declined.", "cancel": "Withdrawn by Claude Code."}
	for act, text := range ends {
		id := f.create(t, f.bob, claudeCode, "")
		if act == "expire" {
			f.pastExpiry(t, id)
			f.call(t, f.bob, nil, "GET", "/api/v1/questionnaires/"+id, "")
		} else if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/"+act, ""); r.Code != 200 {
			t.Fatalf("%s %d", act, r.Code)
		}
		if n := f.notification(t, f.bob, id); !n.Read || n.Text != `"Before we pick a kata" `+text {
			t.Fatalf("%s: %+v", act, n)
		}
	}
}

func TestPendingEmailDropped(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	f.exec(t, `INSERT INTO notification_preferences (user_id, type, inbox, email) VALUES (?, ?, true, true)`, f.bob.ID, TypeQuestionnaireCreated)
	id := f.create(t, f.bob, claudeCode, "")
	if n := f.notification(t, f.bob, id); n.EmailState != "pending" {
		t.Fatalf("with email on: %+v", n)
	}
	f.call(t, f.bob, claudeCode, "POST", "/api/v1/questionnaires/"+id+"/cancel", "")
	if n := f.notification(t, f.bob, id); n.EmailState != "none" || !n.Read {
		t.Fatalf("after cancel: %+v", n)
	}
}

func TestNothingCommitted(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	id := f.create(t, f.bob, nil, `"attempt":"`+f.bobAttempt.String()+`"`)
	f.answer(t, f.bob, id, "goroutines", "1")
	f.answer(t, f.bob, id, "focus", `["sync","ctx"]`)
	if r := f.call(t, f.bob, nil, "POST", "/api/v1/questionnaires/"+id+"/submit", ""); r.Code != 200 {
		t.Fatalf("submit %d %s", r.Code, r.Raw)
	}
	var pushed sql.NullTime
	if err := f.db.Raw(`SELECT pushed_at FROM repositories WHERE id = ?`, f.bobAttempt).Row().Scan(&pushed); err != nil || pushed.Valid {
		t.Fatalf("attempt repository touched: %v %v", pushed, err)
	}
}
