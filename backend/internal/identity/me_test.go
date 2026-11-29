package identity

import (
	"bufio"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/events"
)

// meMux mounts the /me routes the way group 11 will.
func meMux(s *Service) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /me", RequireUser(http.HandlerFunc(s.GetMe)))
	m.Handle("PATCH /me", RequireUser(http.HandlerFunc(s.PatchMe)))
	m.Handle("POST /me/password", RequireUser(http.HandlerFunc(s.ChangePassword)))
	m.Handle("DELETE /me/identities/{id}", RequireUser(http.HandlerFunc(s.UnlinkIdentity)))
	return Authenticate(s, m)
}

func meJSON(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("body %q: %v", w.Body.String(), err)
	}
	return m
}

func meWantCode(t *testing.T, w *httptest.ResponseRecorder, status int, code string) {
	t.Helper()
	if w.Code != status {
		t.Fatalf("status %d, want %d (%s)", w.Code, status, w.Body.String())
	}
	if code != "" {
		if got := meJSON(t, w)["error"].(map[string]any)["code"]; got != code {
			t.Fatalf("code %v, want %s", got, code)
		}
	}
}

func meLink(t *testing.T, s *Service, u *User, provider string) *OIDCIdentity {
	t.Helper()
	i := &OIDCIdentity{UserID: u.ID, Provider: provider, Subject: uuid.NewString(), Email: "x@example.com"}
	if err := s.DB.Create(i).Error; err != nil {
		t.Fatal(err)
	}
	return i
}

func meSessions(t *testing.T, s *Service, u *User) int64 {
	t.Helper()
	var n int64
	s.DB.Model(&Session{}).Where("user_id = ?", u.ID).Count(&n)
	return n
}

func TestMeGetAndAuth(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	meWantCode(t, serve(h, "GET", "/me", "", nil), 401, "unauthorized")

	u := createUser(t, s, "a@example.com", withPassword("correct horse battery"))
	meLink(t, s, u, "dex")
	m := meJSON(t, serve(h, "GET", "/me", "", signedInClient(t, s, u)))
	if m["handle"] != u.Handle || m["email"] != "a@example.com" || m["emailVerified"] != true ||
		m["role"] != "user" || m["tagline"] != "" || m["hasPassword"] != true || m["profileVisibility"] != nil ||
		m["profileVisibilityDefault"] != "public" || len(m["identities"].([]any)) != 1 {
		t.Fatalf("unexpected body %v", m)
	}
	if _, ok := m["status"]; ok {
		t.Fatal("status must be omitted")
	}
}

func TestMePatch(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com")
	other := createUser(t, s, "b@example.com")
	c := signedInClient(t, s, u)

	w := serve(h, "PATCH", "/me", `{"handle":" Alice ","displayName":" Al ","profileVisibility":"private"}`, c)
	m := meJSON(t, w)
	if w.Code != 200 || m["handle"] != "alice" || m["displayName"] != "Al" || m["profileVisibility"] != "private" {
		t.Fatalf("%d %v", w.Code, m)
	}
	// absent leaves visibility alone; null clears it
	m = meJSON(t, serve(h, "PATCH", "/me", `{"displayName":"Al2"}`, c))
	if m["profileVisibility"] != "private" {
		t.Fatalf("absent changed visibility: %v", m)
	}
	m = meJSON(t, serve(h, "PATCH", "/me", `{"profileVisibility":null}`, c))
	if m["profileVisibility"] != nil {
		t.Fatalf("null did not clear: %v", m)
	}

	meWantCode(t, serve(h, "PATCH", "/me", `{"handle":"`+other.Handle+`"}`, c), 409, "handle_taken")
	meWantCode(t, serve(h, "PATCH", "/me", `{"handle":"admin"}`, c), 400, "invalid_handle")
	meWantCode(t, serve(h, "PATCH", "/me", `{"profileVisibility":"everyone"}`, c), 400, "bad_request")
	meWantCode(t, serve(h, "PATCH", "/me", `{"displayName":"a\u0007b"}`, c), 400, "bad_request")
	long := make([]byte, 101)
	for i := range long {
		long[i] = 'x'
	}
	meWantCode(t, serve(h, "PATCH", "/me", `{"displayName":"`+string(long)+`"}`, c), 400, "bad_request")
}

func TestMePatchTagline(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com")
	c := signedInClient(t, s, u)
	want := func(body, tagline string) {
		t.Helper()
		w := serve(h, "PATCH", "/me", body, c)
		if m := meJSON(t, w); w.Code != 200 || m["tagline"] != tagline {
			t.Fatalf("%s: %d %v", body, w.Code, m)
		}
		if m := meJSON(t, serve(h, "GET", "/me", "", c)); m["tagline"] != tagline {
			t.Fatalf("%s: GET /me tagline %v", body, m["tagline"])
		}
	}
	want(`{"tagline":"I like trains"}`, "I like trains")
	want(`{"tagline":"  I like trains, too  "}`, "I like trains, too")
	want(`{"displayName":"Al"}`, "I like trains, too") // absent leaves it alone
	for _, bad := range []string{strings.Repeat("ä", 81), `a\nb`, `a\tb`} {
		meWantCode(t, serve(h, "PATCH", "/me", `{"tagline":"`+bad+`"}`, c), 400, "bad_request")
	}
	want(`{"displayName":"Al"}`, "I like trains, too") // rejected leaves it unchanged
	want(`{"tagline":"`+strings.Repeat("ä", 80)+`"}`, strings.Repeat("ä", 80))
	want(`{"tagline":"   "}`, "")
}

func TestMePassword(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com", withPassword("old password 123"))
	c := signedInClient(t, s, u)
	signedInClient(t, s, u) // second session

	meWantCode(t, serve(h, "POST", "/me/password", `{"currentPassword":"wrong","newPassword":"new password 123"}`, c), 401, "invalid_credentials")
	meWantCode(t, serve(h, "POST", "/me/password", `{"currentPassword":"old password 123","newPassword":"short"}`, c), 400, "weak_password")
	if w := serve(h, "POST", "/me/password", `{"currentPassword":"old password 123","newPassword":"new password 123"}`, c); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := meSessions(t, s, u); n != 1 {
		t.Fatalf("%d sessions left, want only the current one", n)
	}
	if w := serve(h, "GET", "/me", "", c); w.Code != 200 {
		t.Fatal("current session must survive")
	}
	var got User
	s.DB.First(&got, "id = ?", u.ID)
	if ok, _ := CheckPassword(*got.PasswordHash, "new password 123"); !ok {
		t.Fatal("password not changed")
	}
}

func TestMeFirstPassword(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com")
	meLink(t, s, u, "dex")
	c := signedInClient(t, s, u)
	if w := serve(h, "POST", "/me/password", `{"newPassword":"first password 1"}`, c); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if m := meJSON(t, serve(h, "GET", "/me", "", c)); m["hasPassword"] != true {
		t.Fatal("no password after set")
	}

	// password auth off
	s.DB.Exec("UPDATE instance_settings SET self_signup = false, password_auth = false")
	v := createUser(t, s, "v@example.com")
	meWantCode(t, serve(h, "POST", "/me/password", `{"newPassword":"first password 1"}`, signedInClient(t, s, v)), 403, "password_auth_disabled")
	s.DB.Exec("UPDATE instance_settings SET password_auth = true")

	// no email
	n := createUser(t, s, "")
	meLink(t, s, n, "dex")
	meWantCode(t, serve(h, "POST", "/me/password", `{"newPassword":"first password 1"}`, signedInClient(t, s, n)), 409, "email_required")
}

func TestMeUnlink(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com")
	i1, i2 := meLink(t, s, u, "dex"), meLink(t, s, u, "github")
	c := signedInClient(t, s, u)
	del := func(id string) *httptest.ResponseRecorder { return serve(h, "DELETE", "/me/identities/"+id, "", c) }

	meWantCode(t, del("nope"), 404, "not_found")
	stranger := createUser(t, s, "b@example.com")
	foreign := meLink(t, s, stranger, "dex")
	meWantCode(t, del(foreign.ID.String()), 404, "not_found")

	if w := del(i1.ID.String()); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	// last identity, no password -> refused and kept
	meWantCode(t, del(i2.ID.String()), 409, "last_identity")
	var n int64
	s.DB.Model(&OIDCIdentity{}).Where("user_id = ?", u.ID).Count(&n)
	if n != 1 {
		t.Fatalf("%d identities, want 1", n)
	}
	// with a password and password auth on it is allowed
	hash, _ := HashPassword("some password 12")
	s.DB.Model(u).Update("password_hash", hash)
	if w := del(i2.ID.String()); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestMePasswordEmitsSessionEnded(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com", withPassword("old password 123"))
	c := signedInClient(t, s, u)
	other := signedInClient(t, s, u)
	ws := watch(t, s, u.ID)

	if w := serve(h, "POST", "/me/password", `{"currentPassword":"old password 123","newPassword":"new password 123"}`, c); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	ws[0].want("session.ended", map[string]any{})
	// what the streams do on that event: the other session is gone, the own one lives
	for cookie, want := range map[*http.Cookie]int{c: 200, other: 401} {
		if w := serve(h, "GET", "/me", "", cookie); w.Code != want {
			t.Fatalf("session %s: %d, want %d", cookie.Name, w.Code, want)
		}
	}
}

// openStream opens GET /events on srv with cookie and returns a reader of its "event:" names.
func openStream(t *testing.T, srv *httptest.Server, c *http.Cookie) <-chan string {
	t.Helper()
	req, _ := http.NewRequestWithContext(t.Context(), "GET", srv.URL, nil)
	req.AddCookie(c)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	names := make(chan string, 16)
	go func() {
		defer resp.Body.Close()
		defer close(names)
		sc := bufio.NewScanner(resp.Body)
		for sc.Scan() {
			if n, ok := strings.CutPrefix(sc.Text(), "event: "); ok {
				names <- n
			}
		}
	}()
	return names
}

func streamNext(t *testing.T, ch <-chan string) (string, bool) {
	t.Helper()
	select {
	case n, ok := <-ch:
		return n, ok
	case <-time.After(5 * time.Second):
		t.Fatal("nothing on the stream within 5 s")
		return "", false
	}
}

// Changing the password ends the other session's stream at once; the own session's stream carries on.
func TestMePasswordEndsOtherStreams(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com", withPassword("old password 123"))
	own, other := signedInClient(t, s, u), signedInClient(t, s, u)

	hub := events.NewHub(dbtest.URL(t, s.DB), slog.New(slog.DiscardHandler))
	probe := hub.Subscribe(uuid.New())
	ctx, cancel := context.WithCancel(context.Background())
	stopped := make(chan struct{})
	go func() { hub.Run(ctx); close(stopped) }()
	t.Cleanup(func() { cancel(); <-stopped })
	<-probe.C // resync: the hub listens

	srv := httptest.NewServer(Authenticate(s, events.Handler(hub, s, nil, time.Hour)))
	t.Cleanup(srv.Close)
	ownCh, otherCh := openStream(t, srv, own), openStream(t, srv, other)
	for _, ch := range []<-chan string{ownCh, otherCh} {
		if n, _ := streamNext(t, ch); n != "hello" {
			t.Fatalf("first event %q", n)
		}
	}

	body := `{"currentPassword":"old password 123","newPassword":"new password 123"}`
	if w := serve(meMux(s), "POST", "/me/password", body, own); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	if n, _ := streamNext(t, otherCh); n != "session.ended" {
		t.Fatalf("other stream got %q", n)
	}
	if n, ok := streamNext(t, otherCh); ok {
		t.Fatalf("other stream continued with %q", n)
	}
	// the own stream saw the same notification, found its session alive and stays open and live
	if err := events.Publish(t.Context(), s.DB, events.Event{Type: "ping.test", Users: []uuid.UUID{u.ID}}); err != nil {
		t.Fatal(err)
	}
	if n, ok := streamNext(t, ownCh); !ok || n != "ping.test" {
		t.Fatalf("own stream got %q (open %v)", n, ok)
	}
}

func TestMePatchShowActivity(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	h := meMux(s)
	u := createUser(t, s, "a@example.com")
	c := signedInClient(t, s, u)
	want := func(body string, show bool) {
		t.Helper()
		w := serve(h, "PATCH", "/me", body, c)
		if m := meJSON(t, w); w.Code != 200 || m["showActivity"] != show {
			t.Fatalf("%s: %d %v", body, w.Code, m)
		}
		if m := meJSON(t, serve(h, "GET", "/me", "", c)); m["showActivity"] != show {
			t.Fatalf("%s: GET /me showActivity %v", body, m["showActivity"])
		}
	}
	want(`{}`, true) // a new user shares by default
	want(`{"showActivity":false}`, false)
	for _, bad := range []string{`null`, `"no"`, `0`, `"false"`} {
		meWantCode(t, serve(h, "PATCH", "/me", `{"showActivity":`+bad+`,"tagline":"x"}`, c), 400, "bad_request")
	}
	want(`{"displayName":"Al"}`, false) // absent, and the rejected patches, left it unchanged
	if m := meJSON(t, serve(h, "GET", "/me", "", c)); m["tagline"] != "" {
		t.Fatalf("rejected patch changed the tagline: %v", m)
	}
	want(`{"showActivity":true}`, true)
}
