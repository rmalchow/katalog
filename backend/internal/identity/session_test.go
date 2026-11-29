package identity

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
)

// whoami answers 200 with the user's handle, or 204 when anonymous.
func whoami(s *Service) http.Handler {
	return Authenticate(s, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, ok := UserFrom(r.Context()); ok {
			_, _ = w.Write([]byte(u.Handle))
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
}

func signInRecorded(t *testing.T, s *Service, u *User) (*httptest.ResponseRecorder, error) {
	t.Helper()
	w := httptest.NewRecorder()
	err := s.signIn(w, httptest.NewRequest("POST", "https://www.katalog.test/", nil), u)
	return w, err
}

func TestSignInSetsCookie(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	for _, tc := range []struct {
		url    string
		secure bool
	}{{"http://katalog.test", false}, {"https://katalog.test", true}} {
		s.Cfg.PublicURL = tc.url
		w, err := signInRecorded(t, s, u)
		if err != nil {
			t.Fatal(err)
		}
		c := responseCookie(w, sessionCookie)
		if c == nil || len(c.Value) != 43 || !c.HttpOnly || c.SameSite != http.SameSiteLaxMode ||
			c.Path != "/" || c.Domain != "" || c.MaxAge != 2592000 || c.Secure != tc.secure {
			t.Fatalf("%s: cookie %+v", tc.url, c)
		}
		if got := serve(whoami(s), "GET", "/", "", c); got.Body.String() != u.Handle {
			t.Fatalf("%s: authenticated request saw %d %q", tc.url, got.Code, got.Body)
		}
	}
}

// sessionCookies returns every Set-Cookie of the session cookie in a response.
func sessionCookies(w *httptest.ResponseRecorder) []*http.Cookie {
	var out []*http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			out = append(out, c)
		}
	}
	return out
}

func TestCookieDomain(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	logout := Authenticate(s, http.HandlerFunc(s.Logout))
	for _, domain := range []string{"", "katalog.test"} {
		s.Cfg.CookieDomain = domain
		w, err := signInRecorded(t, s, u)
		if err != nil {
			t.Fatal(err)
		}
		live := responseCookie(w, sessionCookie)
		if live.Domain != domain {
			t.Fatalf("domain %q: sign-in cookie domain %q", domain, live.Domain)
		}

		// Sign-out deletes the domain cookie and a host-only leftover; without a domain only the one.
		got := sessionCookies(serve(logout, "POST", "/", "", live))
		want := []string{""}
		if domain != "" {
			want = []string{domain, ""}
		}
		if len(got) != len(want) {
			t.Fatalf("domain %q: sign-out sent %d cookies, want %d", domain, len(got), len(want))
		}
		for i, c := range got {
			if c.MaxAge != -1 || c.Domain != want[i] {
				t.Errorf("domain %q: deletion %d %+v", domain, i, c)
			}
		}
	}
}

// TestCookieDomainByHost: a sign-in on a host outside the cookie domain (an extra origin such as
// www.katalog.localhost) gets a host-only cookie, which the browser would otherwise reject.
func TestCookieDomainByHost(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	s.Cfg.CookieDomain = "katalog.test"
	u := createUser(t, s, "a@example.com")
	for host, want := range map[string]string{
		"katalog.test": "katalog.test", "www.katalog.test": "katalog.test", "ADMIN.katalog.test:8443": "katalog.test",
		"www.katalog.localhost": "", "127.0.0.1:8280": "", "evilkatalog.test": "",
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.Host = host
		w := httptest.NewRecorder()
		if err := s.signIn(w, r, u); err != nil {
			t.Fatal(err)
		}
		if c := responseCookie(w, sessionCookie); c == nil || c.Domain != want {
			t.Errorf("host %q: cookie %+v, want domain %q", host, c, want)
		}
	}
}

func TestStaleAndLiveCookies(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	s.Cfg.CookieDomain = "katalog.test"
	u := createUser(t, s, "a@example.com")
	live := signedInClient(t, s, u).Value
	for _, order := range [][]string{{"stale", live}, {live, "stale"}} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Header.Set("Cookie", sessionCookie+"="+order[0]+"; "+sessionCookie+"="+order[1])
		w := httptest.NewRecorder()
		whoami(s).ServeHTTP(w, r)
		if w.Body.String() != u.Handle || len(sessionCookies(w)) != 0 {
			t.Errorf("order %v: got %d %q, cookies %v", order, w.Code, w.Body, sessionCookies(w))
		}
	}
}

func TestAnonymousSessions(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)

	expired := createUser(t, s, "e@example.com")
	ce := signedInClient(t, s, expired)
	s.DB.Model(&Session{}).Where("user_id = ?", expired.ID).Update("expires_at", time.Now().Add(-time.Minute))

	disabled := createUser(t, s, "d@example.com")
	cd := signedInClient(t, s, disabled)
	s.DB.Model(disabled).Update("status", StatusDisabled)

	for name, c := range map[string]*http.Cookie{
		"expired": ce, "disabled": cd, "unknown": {Name: sessionCookie, Value: "nope"},
	} {
		w := serve(whoami(s), "GET", "/", "", c)
		if w.Code != http.StatusNoContent {
			t.Errorf("%s: got %d %q, want anonymous", name, w.Code, w.Body)
		}
		if sc := responseCookie(w, sessionCookie); sc == nil || sc.MaxAge != -1 {
			t.Errorf("%s: stale cookie not cleared: %+v", name, sc)
		}
	}
	if w := serve(whoami(s), "GET", "/", "", nil); w.Code != http.StatusNoContent || len(w.Result().Cookies()) != 0 {
		t.Errorf("no cookie: got %d with cookies %v", w.Code, w.Result().Cookies())
	}
}

func TestSlidingRefresh(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	c := signedInClient(t, s, u)

	// Fresh session: no write, no new cookie.
	if w := serve(whoami(s), "GET", "/", "", c); responseCookie(w, sessionCookie) != nil {
		t.Fatal("fresh session re-sent the cookie")
	}

	old := time.Now().Add(-2 * time.Hour)
	s.DB.Exec("UPDATE sessions SET updated_at = ?, expires_at = ? WHERE user_id = ?", old, time.Now().Add(time.Hour), u.ID)
	w := serve(whoami(s), "GET", "/", "", c)
	if sc := responseCookie(w, sessionCookie); sc == nil || sc.Value != c.Value || sc.MaxAge != 2592000 {
		t.Fatalf("refresh cookie %+v", sc)
	}
	var sess Session
	s.DB.First(&sess, "user_id = ?", u.ID)
	if time.Until(sess.ExpiresAt) < 719*time.Hour || !sess.UpdatedAt.After(old) {
		t.Fatalf("expires_at %v updated_at %v not moved", sess.ExpiresAt, sess.UpdatedAt)
	}
}

func TestSignInRefusesPendingAndDisabled(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	for st, want := range map[Status]error{StatusPending: ErrPending, StatusDisabled: ErrDisabled} {
		u := createUser(t, s, string(st)+"@example.com", withStatus(st))
		w, err := signInRecorded(t, s, u)
		if !errors.Is(err, want) || responseCookie(w, sessionCookie) != nil {
			t.Errorf("%s: err %v, cookies %v", st, err, w.Result().Cookies())
		}
	}
	var n int64
	s.DB.Model(&Session{}).Count(&n)
	if n != 0 {
		t.Fatalf("%d sessions created", n)
	}
}

func TestBootstrapAdmin(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	s.Cfg.BootstrapAdmins = []string{"ops@example.com", "second@example.com"}
	role := func(u *User) Role {
		var got User
		s.DB.First(&got, "id = ?", u.ID)
		return got.Role
	}

	notListed := createUser(t, s, "other@example.com")
	unver := createUser(t, s, "second@example.com", unverified)
	for _, u := range []*User{notListed, unver} {
		if _, err := signInRecorded(t, s, u); err != nil || role(u) != RoleUser {
			t.Fatalf("%s promoted (err %v)", *u.Email, err)
		}
	}
	if !s.bootstrapAdmits(t.Context(), "OPS@example.com") || s.bootstrapAdmits(t.Context(), "other@example.com") {
		t.Fatal("bootstrapAdmits before any admin")
	}

	ops := createUser(t, s, "ops@example.com")
	if _, err := signInRecorded(t, s, ops); err != nil || role(ops) != RoleAdmin || ops.Role != RoleAdmin {
		t.Fatalf("ops not promoted (err %v)", err)
	}

	// An active admin exists now: the list has no effect.
	s.DB.Model(unver).Update("email_verified_at", time.Now())
	unver.EmailVerifiedAt = new(time.Now())
	if _, err := signInRecorded(t, s, unver); err != nil || role(unver) != RoleUser {
		t.Fatalf("second promoted while an admin exists (err %v)", err)
	}
	if s.bootstrapAdmits(t.Context(), "second@example.com") {
		t.Fatal("bootstrapAdmits while an admin exists")
	}
}

func TestRequireUserAndAdmin(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	ok := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })
	user := signedInClient(t, s, createUser(t, s, "u@example.com"))
	admin := signedInClient(t, s, createUser(t, s, "a@example.com", withRole(RoleAdmin)))

	for _, tc := range []struct {
		name string
		h    http.Handler
		c    *http.Cookie
		want int
	}{
		{"user/anon", RequireUser(ok), nil, 401},
		{"user/user", RequireUser(ok), user, 200},
		{"admin/anon", RequireAdmin(ok), nil, 401},
		{"admin/user", RequireAdmin(ok), user, 403},
		{"admin/admin", RequireAdmin(ok), admin, 200},
	} {
		if w := serve(Authenticate(s, tc.h), "GET", "/", "", tc.c); w.Code != tc.want {
			t.Errorf("%s: got %d %s, want %d", tc.name, w.Code, w.Body, tc.want)
		}
	}
}

func TestDeleteSessions(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	keep, drop := signedInClient(t, s, u), signedInClient(t, s, u)

	var keepID uuid.UUID
	h := Authenticate(s, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		keepID, _ = currentSessionID(r.Context())
	}))
	serve(h, "GET", "/", "", keep)
	if err := s.deleteSessions(t.Context(), u.ID, &keepID); err != nil {
		t.Fatal(err)
	}
	if serve(whoami(s), "GET", "/", "", keep).Code != 200 || serve(whoami(s), "GET", "/", "", drop).Code != 204 {
		t.Fatal("except: wrong sessions deleted")
	}
	if err := s.deleteSessions(t.Context(), u.ID, nil); err != nil {
		t.Fatal(err)
	}
	if serve(whoami(s), "GET", "/", "", keep).Code != 204 {
		t.Fatal("nil except left a session")
	}
}

func TestWithUser(t *testing.T) {
	t.Parallel()
	u := &User{Handle: "x"}
	r := httptest.NewRequest("GET", "/", nil).WithContext(WithUser(t.Context(), u))
	if got, ok := UserFrom(r.Context()); !ok || got != u {
		t.Fatalf("UserFrom = %v, %v", got, ok)
	}
	w := httptest.NewRecorder()
	RequireUser(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})).ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("RequireUser = %d", w.Code)
	}
}

func TestAliveAndCurrent(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	u := createUser(t, s, "a@example.com")
	w, err := signInRecorded(t, s, u)
	if err != nil {
		t.Fatal(err)
	}
	c := responseCookie(w, sessionCookie)
	var sess Session
	if err := s.DB.Where("token_hash = ?", hashToken(c.Value)).First(&sess).Error; err != nil {
		t.Fatal(err)
	}
	// Back-date updated_at so a sliding lookup would move expires_at; Alive must not.
	s.DB.Model(&sess).UpdateColumn("updated_at", time.Now().Add(-2*refreshAfter))
	before := sess.ExpiresAt

	if ok, err := s.Alive(t.Context(), sess.ID); err != nil || !ok {
		t.Fatalf("live session: %v %v", ok, err)
	}
	var after Session
	s.DB.First(&after, "id = ?", sess.ID)
	if !after.ExpiresAt.Equal(before) {
		t.Fatalf("Alive slid expires_at %v -> %v", before, after.ExpiresAt)
	}

	// Current: session cookie yes, bearer-style WithUser and anonymous no.
	var gu, gs uuid.UUID
	var gok bool
	h := Authenticate(s, http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) { gu, gs, gok = s.Current(r) }))
	h.ServeHTTP(httptest.NewRecorder(), func() *http.Request { r := httptest.NewRequest("GET", "/", nil); r.AddCookie(c); return r }())
	if !gok || gu != u.ID || gs != sess.ID {
		t.Fatalf("Current = %v %v %v", gu, gs, gok)
	}
	br := httptest.NewRequest("GET", "/", nil)
	br = br.WithContext(WithUser(br.Context(), u))
	if _, _, ok := s.Current(br); ok {
		t.Fatal("Current true for a bearer request")
	}
	if _, _, ok := s.Current(httptest.NewRequest("GET", "/", nil)); ok {
		t.Fatal("Current true for an anonymous request")
	}

	dead := func(name string) {
		t.Helper()
		if ok, err := s.Alive(t.Context(), sess.ID); err != nil || ok {
			t.Fatalf("%s: Alive = %v %v", name, ok, err)
		}
	}
	s.DB.Model(&Session{}).Where("id = ?", sess.ID).UpdateColumn("expires_at", time.Now().Add(-time.Minute))
	dead("expired")
	s.DB.Model(&Session{}).Where("id = ?", sess.ID).UpdateColumn("expires_at", before)
	if ok, _ := s.Alive(t.Context(), sess.ID); !ok {
		t.Fatal("restored session not alive")
	}
	s.DB.Model(&User{}).Where("id = ?", u.ID).Update("status", StatusDisabled)
	dead("disabled user")
	s.DB.Model(&User{}).Where("id = ?", u.ID).Update("status", StatusActive)
	if err := s.deleteSessions(t.Context(), u.ID, nil); err != nil {
		t.Fatal(err)
	}
	dead("signed out")
}

func TestActiveAdminIDs(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	a := createUser(t, s, "", withRole(RoleAdmin))
	off := createUser(t, s, "", withRole(RoleAdmin), withStatus(StatusDisabled))
	u := createUser(t, s, "")
	ids, err := ActiveAdminIDs(t.Context(), s.DB)
	if err != nil {
		t.Fatal(err)
	}
	has := func(id uuid.UUID) bool {
		for _, x := range ids {
			if x == id {
				return true
			}
		}
		return false
	}
	if !has(a.ID) || has(off.ID) || has(u.ID) {
		t.Fatalf("ids %v", ids)
	}
}
