package identity

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

func mux(s *Service, pat string, f http.HandlerFunc) http.Handler {
	m := http.NewServeMux()
	m.Handle(pat, RequireAdmin(f))
	return Authenticate(s, m)
}

func instanceMux(s *Service) http.Handler {
	m := http.NewServeMux()
	m.Handle("GET /admin/instance", RequireAdmin(http.HandlerFunc(s.GetInstance)))
	m.Handle("PATCH /admin/instance", RequireAdmin(http.HandlerFunc(s.PatchInstance)))
	return Authenticate(s, m)
}

func TestAdminInstance(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	a := createUser(t, s, "a@example.com", withRole(RoleAdmin))
	h, c := instanceMux(s), signedInClient(t, s, a)

	w := serve(h, "GET", "/admin/instance", "", c)
	want := `{"name":"Katalog","passwordAuth":true,"selfSignup":true,"legal":{"imprint":"","privacy":""},"profileVisibility":"public"}`
	if w.Code != 200 || w.Body.String() != want+"\n" {
		t.Fatalf("get %d %q", w.Code, w.Body.String())
	}
	meWantCode(t, serve(h, "GET", "/admin/instance", "", signedInClient(t, s, createUser(t, s, "u@example.com"))), 403, "forbidden")

	patch := func(body string) *httptest.ResponseRecorder { return serve(h, "PATCH", "/admin/instance", body, c) }
	for _, body := range []string{
		`{"name":""}`, `{"name":"a\nb"}`, `{"name":"` + `x` + strings.Repeat("x", 100) + `"}`,
		`{"legal":{"imprint":"ftp://x"}}`, `{"legal":{"privacy":"nope"}}`, `{"profileVisibility":"friends"}`, `{"bogus":1}`,
	} {
		meWantCode(t, patch(body), 400, "bad_request")
	}
	meWantCode(t, patch(`{"passwordAuth":false}`), 400, "invalid_settings") // self-signup stays on
	if st, _ := instance.Get(t.Context(), s.DB); !st.PasswordAuth {
		t.Fatal("rejected patch changed settings")
	}

	w = patch(`{"name":"Dojo","legal":{"imprint":"https://x.example/i"},"profileVisibility":"private"}`)
	var got adminInstance
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != 200 ||
		got.Name != "Dojo" || got.Legal.Imprint != "https://x.example/i" || got.ProfileVisibility != "private" || !got.PasswordAuth {
		t.Fatal(w.Code, w.Body.String())
	}
	if st, _ := instance.Get(t.Context(), s.DB); st.Name != "Dojo" || st.ImprintURL != "https://x.example/i" {
		t.Fatalf("not stored: %+v", st)
	}

	// Password sign-in off: self-signup first, no admin with an OIDC identity yet.
	meWantCode(t, patch(`{"passwordAuth":false,"selfSignup":false}`), 409, "last_sign_in_method")
	meLink(t, s, a, "dex")
	if w = patch(`{"passwordAuth":false,"selfSignup":false}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	meWantCode(t, patch(`{"selfSignup":true}`), 400, "invalid_settings")
	if w = patch(`{"name":"Still ok"}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
}
