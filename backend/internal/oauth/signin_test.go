package oauth

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// fakeSessions stands in for identity.Service: it accepts one password and records sign-outs.
type fakeSessions struct {
	signIns, signOuts int
	err               error // what PasswordSignIn answers for any password but "right"
}

func (f *fakeSessions) PasswordSignIn(w http.ResponseWriter, _ *http.Request, _, password string) error {
	if password != "right" {
		return f.err
	}
	f.signIns++
	http.SetCookie(w, &http.Cookie{Name: "katalog_session", Value: "new"})
	return nil
}

func (f *fakeSessions) SignOut(w http.ResponseWriter, _ *http.Request) error {
	f.signOuts++
	http.SetCookie(w, &http.Cookie{Name: "katalog_session", MaxAge: -1})
	return nil
}

func TestSignInForm(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	createClient(t, s, "app")
	fake := &fakeSessions{err: identity.ErrInvalidCredentials}
	s.Sessions = fake
	h := routesHandler(s, nil)
	q := authQuery()
	back := "/oauth/authorize?" + q.Encode()

	f := authQuery(func(v url.Values) { v.Set("email", "ruben@example.com"); v.Set("password", "right") })
	w := routesDo(h, "POST", "/oauth/signin", "", form, f.Encode(), "Sec-Fetch-Site", "same-origin")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != back || fake.signIns != 1 || w.Header().Get("Set-Cookie") == "" {
		t.Fatalf("sign-in: %d %q (want %q), %d sign-ins", w.Code, w.Header().Get("Location"), back, fake.signIns)
	}

	f.Set("password", "wrong")
	w = routesDo(h, "POST", "/oauth/signin", "", form, f.Encode())
	body := w.Body.String()
	if w.Code != http.StatusUnauthorized || !strings.Contains(body, "Wrong email or password.") || !strings.Contains(body, `value="ruben@example.com"`) ||
		!strings.Contains(body, `name="state" value="xyz"`) || w.Header().Get("Content-Security-Policy") != pageCSP {
		t.Errorf("wrong password: %d\n%s", w.Code, body)
	}

	fake.err = identity.ErrPending
	if w = routesDo(h, "POST", "/oauth/signin", "", form, f.Encode()); w.Code != http.StatusForbidden || !strings.Contains(w.Body.String(), "waiting for approval") {
		t.Errorf("pending: %d", w.Code)
	}

	f.Set("password", "right")
	if w = routesDo(h, "POST", "/oauth/signin", "", form, f.Encode(), "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden || fake.signIns != 1 {
		t.Errorf("cross-site sign-in: %d, %d sign-ins", w.Code, fake.signIns)
	}

	f.Set("client_id", "nope")
	if w = routesDo(h, "POST", "/oauth/signin", "", form, f.Encode()); w.Code != http.StatusBadRequest || fake.signIns != 1 || w.Header().Get("Location") != "" {
		t.Errorf("unknown client: %d", w.Code)
	}
}

func TestSignOutForm(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	createClient(t, s, "app")
	fake := &fakeSessions{}
	s.Sessions = fake
	h := routesHandler(s, createUser(t, s, "ruben"))
	q := authQuery()

	w := routesDo(h, "POST", "/oauth/signout", "", form, q.Encode(), "Sec-Fetch-Site", "same-origin")
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/oauth/authorize?"+q.Encode() || fake.signOuts != 1 {
		t.Fatalf("sign-out: %d %q, %d sign-outs", w.Code, w.Header().Get("Location"), fake.signOuts)
	}
	if w.Header().Get("X-Frame-Options") != "DENY" {
		t.Error("sign-out redirect lacks the page headers")
	}
	if w = routesDo(h, "POST", "/oauth/signout", "", form, q.Encode(), "Sec-Fetch-Site", "cross-site"); w.Code != http.StatusForbidden || fake.signOuts != 1 {
		t.Errorf("cross-site sign-out: %d, %d sign-outs", w.Code, fake.signOuts)
	}
	if w = routesDo(h, "GET", "/oauth/signout?"+q.Encode(), "", "", ""); w.Code != http.StatusMethodNotAllowed || fake.signOuts != 1 {
		t.Errorf("GET sign-out: %d", w.Code)
	}
}
