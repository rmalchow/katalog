package identity

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func adminMux(s *Service) http.Handler {
	m := http.NewServeMux()
	for pat, f := range map[string]http.HandlerFunc{
		"GET /admin/users":               s.ListUsers,
		"GET /admin/users/{id}":          s.GetUser,
		"POST /admin/users":              s.InviteUser,
		"PATCH /admin/users/{id}":        s.PatchUser,
		"POST /admin/users/{id}/approve": s.ApproveUser,
		"POST /admin/users/{id}/reject":  s.RejectUser,
	} {
		m.Handle(pat, RequireAdmin(f))
	}
	return Authenticate(s, m)
}

func adminSetup(t *testing.T) (*Service, http.Handler, *User, *http.Cookie) {
	s, _ := newTestService(t)
	a := createUser(t, s, "admin@example.com", withRole(RoleAdmin))
	return s, adminMux(s), a, signedInClient(t, s, a)
}

func adminUsers(t *testing.T, w *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	var b struct{ Users []map[string]any }
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	return b.Users
}

func TestAdminAccess(t *testing.T) {
	t.Parallel()
	s, h, _, _ := adminSetup(t)
	meWantCode(t, serve(h, "GET", "/admin/users", "", nil), 401, "unauthorized")
	u := createUser(t, s, "u@example.com")
	meWantCode(t, serve(h, "GET", "/admin/users", "", signedInClient(t, s, u)), 403, "forbidden")
}

func TestAdminListPagination(t *testing.T) {
	t.Parallel()
	s, h, _, c := adminSetup(t)
	createUser(t, s, "p1@example.com", withStatus(StatusPending))
	createUser(t, s, "p2@example.com", withStatus(StatusPending))
	createUser(t, s, "p3@example.com", withStatus(StatusPending))
	meLink(t, s, createUser(t, s, "o@example.com"), "dex")

	pend := adminUsers(t, serve(h, "GET", "/admin/users?status=pending", "", c))
	if len(pend) != 3 {
		t.Fatalf("%d pending", len(pend))
	}
	p1 := adminUsers(t, serve(h, "GET", "/admin/users?status=pending&limit=2", "", c))
	p2 := adminUsers(t, serve(h, "GET", fmt.Sprintf("/admin/users?status=pending&limit=2&after=%v", p1[1]["id"]), "", c))
	if len(p1) != 2 || len(p2) != 1 || p2[0]["id"] != pend[2]["id"] || p1[0]["id"] != pend[0]["id"] {
		t.Fatalf("pages %v %v", p1, p2)
	}
	all := adminUsers(t, serve(h, "GET", "/admin/users", "", c))
	last := all[len(all)-1]
	if last["email"] != "o@example.com" || fmt.Sprint(last["providers"]) != "[dex]" || last["hasPassword"] != false {
		t.Fatalf("item %v", last)
	}
	for _, q := range []string{"limit=0", "limit=101", "limit=x", "status=bogus", "after=zzz", "offset=-1", "offset=x",
		fmt.Sprintf("offset=0&after=%v", p1[0]["id"])} {
		meWantCode(t, serve(h, "GET", "/admin/users?"+q, "", c), 400, "bad_request")
	}

	// Offset paging: total and nextOffset over the same filters, in the cursor order.
	var o1, o2 struct {
		Users      []map[string]any
		Total      int
		NextOffset *int
	}
	w := serve(h, "GET", "/admin/users?status=pending&offset=0&limit=2", "", c)
	if err := json.Unmarshal(w.Body.Bytes(), &o1); err != nil || w.Code != 200 {
		t.Fatalf("offset page 1: %d %v", w.Code, err)
	}
	w = serve(h, "GET", "/admin/users?status=pending&offset=2&limit=2", "", c)
	if err := json.Unmarshal(w.Body.Bytes(), &o2); err != nil || w.Code != 200 {
		t.Fatalf("offset page 2: %d %v", w.Code, err)
	}
	if o1.Total != 3 || o1.NextOffset == nil || *o1.NextOffset != 2 || o2.NextOffset != nil || len(o2.Users) != 1 || o2.Users[0]["id"] != pend[2]["id"] {
		t.Fatalf("offset pages %+v %+v", o1, o2)
	}
	if !strings.Contains(serve(h, "GET", "/admin/users?limit=1", "", c).Body.String(), `"users"`) ||
		strings.Contains(serve(h, "GET", "/admin/users?limit=1", "", c).Body.String(), `"total"`) {
		t.Fatal("cursor answer must not carry total")
	}
}

func TestAdminApproveReject(t *testing.T) {
	t.Parallel()
	s, h, _, c := adminSetup(t)
	rec := func() int { return 0 }
	_ = rec
	p := createUser(t, s, "p@example.com", withStatus(StatusPending))
	q := createUser(t, s, "q@example.com", withStatus(StatusPending))
	act := createUser(t, s, "act@example.com")

	if w := serve(h, "POST", "/admin/users/"+p.ID.String()+"/approve", "", c); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	var got User
	s.DB.First(&got, "id = ?", p.ID)
	if got.Status != StatusActive {
		t.Fatal("not active")
	}
	meWantCode(t, serve(h, "POST", "/admin/users/"+p.ID.String()+"/approve", "", c), 409, "not_pending")
	meWantCode(t, serve(h, "POST", "/admin/users/"+act.ID.String()+"/reject", "", c), 409, "not_pending")
	meWantCode(t, serve(h, "POST", "/admin/users/bad/approve", "", c), 404, "not_found")
	meWantCode(t, serve(h, "POST", "/admin/users/00000000-0000-7000-8000-000000000000/reject", "", c), 404, "not_found")

	meLink(t, s, q, "dex")
	if w := serve(h, "POST", "/admin/users/"+q.ID.String()+"/reject", "", c); w.Code != 204 {
		t.Fatal(w.Code, w.Body.String())
	}
	var n int64
	s.DB.Model(&User{}).Where("id = ?", q.ID).Count(&n)
	var k int64
	s.DB.Model(&OIDCIdentity{}).Where("user_id = ?", q.ID).Count(&k)
	if n != 0 || k != 0 {
		t.Fatalf("user %d identities %d remain", n, k)
	}
}

func TestAdminApproveMail(t *testing.T) {
	t.Parallel()
	s, rec := newTestService(t)
	a := createUser(t, s, "admin@example.com", withRole(RoleAdmin))
	p := createUser(t, s, "p@example.com", withStatus(StatusPending))
	w := serve(adminMux(s), "POST", "/admin/users/"+p.ID.String()+"/approve", "", signedInClient(t, s, a))
	if w.Code != 204 {
		t.Fatal(w.Code)
	}
	if _, ok := rec.Last("p@example.com"); !ok {
		t.Fatal("no approval mail")
	}
}

func TestAdminInviteThenSetPassword(t *testing.T) {
	t.Parallel()
	s, rec := newTestService(t)
	a := createUser(t, s, "admin@example.com", withRole(RoleAdmin))
	h, c := adminMux(s), signedInClient(t, s, a)

	w := serve(h, "POST", "/admin/users", `{"handle":"Bob","email":"Bob@Example.com"}`, c)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body.String())
	}
	var item map[string]any
	json.Unmarshal(w.Body.Bytes(), &item)
	if item["handle"] != "bob" || item["email"] != "bob@example.com" || item["status"] != "active" ||
		item["hasPassword"] != false || item["emailVerified"] != false {
		t.Fatalf("item %v", item)
	}
	m, ok := rec.Last("bob@example.com")
	if !ok {
		t.Fatal("no invite mail")
	}
	tok := regexp.MustCompile(`token=([^\s]+)`).FindStringSubmatch(m.Body)
	if tok == nil {
		t.Fatalf("no link in %q", m.Body)
	}

	// What POST /auth/password-reset/confirm does (group 6), done by hand with the same primitives.
	u, err := consumeToken(t.Context(), s.DB, PurposeResetPassword, tok[1])
	if err != nil {
		t.Fatal(err)
	}
	hash, _ := HashPassword("bobs new password")
	if err := s.DB.Model(u).Updates(map[string]any{"password_hash": hash, "email_verified_at": u.CreatedAt}).Error; err != nil {
		t.Fatal(err)
	}
	var bob User
	s.DB.First(&bob, "id = ?", u.ID)
	if ok, _ := CheckPassword(*bob.PasswordHash, "bobs new password"); !ok || bob.EmailVerifiedAt == nil {
		t.Fatal("bob cannot log in")
	}

	meWantCode(t, serve(h, "POST", "/admin/users", `{"handle":"bob","email":"other@example.com"}`, c), 409, "handle_taken")
	meWantCode(t, serve(h, "POST", "/admin/users", `{"handle":"bob2","email":"bob@example.com"}`, c), 409, "email_taken")
	meWantCode(t, serve(h, "POST", "/admin/users", `{"handle":"admin","email":"z@example.com"}`, c), 400, "invalid_handle")
	meWantCode(t, serve(h, "POST", "/admin/users", `{"handle":"zed","email":"nope"}`, c), 400, "bad_request")

	s.DB.Exec("UPDATE instance_settings SET self_signup = false, password_auth = false")
	meWantCode(t, serve(h, "POST", "/admin/users", `{"handle":"zed","email":"z@example.com"}`, c), 409, "password_auth_disabled")
}

func TestAdminPatch(t *testing.T) {
	t.Parallel()
	s, h, a, c := adminSetup(t)
	u := createUser(t, s, "u@example.com")
	uc := signedInClient(t, s, u)
	path := "/admin/users/" + u.ID.String()

	if w := serve(h, "PATCH", path, `{"status":"disabled"}`, c); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if n := meSessions(t, s, u); n != 0 {
		t.Fatalf("%d sessions after disable", n)
	}
	if w := serve(meMux(s), "GET", "/me", "", uc); w.Code != 401 {
		t.Fatal("disabled user still signed in")
	}
	if w := serve(h, "PATCH", path, `{"status":"active","role":"admin"}`, c); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	meWantCode(t, serve(h, "PATCH", path, `{"status":"pending"}`, c), 400, "bad_request")
	meWantCode(t, serve(h, "PATCH", path, `{"role":"root"}`, c), 400, "bad_request")
	meWantCode(t, serve(h, "PATCH", "/admin/users/nope", `{}`, c), 404, "not_found")

	// two admins: demoting self is fine, then the remaining one is the last
	if w := serve(h, "PATCH", "/admin/users/"+a.ID.String(), `{"role":"user"}`, c); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	c2 := signedInClient(t, s, u)
	meWantCode(t, serve(h, "PATCH", path, `{"role":"user"}`, c2), 409, "last_admin")
	meWantCode(t, serve(h, "PATCH", path, `{"status":"disabled"}`, c2), 409, "last_admin")
}

func TestAdminSearch(t *testing.T) {
	t.Parallel()
	s, h, _, c := adminSetup(t)
	mk := func(email, handle, name string, mods ...func(*User)) {
		createUser(t, s, email, append(mods, func(u *User) { u.Handle, u.DisplayName = handle, name })...)
	}
	mk("zed@example.com", "zed", "Alice Wonder")
	mk("bob@example.com", "bobby", "Bob")
	mk("carol@acme.org", "carol", "Carol")
	mk("pct@example.com", "pct", "100% done", withStatus(StatusPending))
	mk("u@example.com", "unders", "under_score")
	mk("v@example.com", "underx", "underXscore")
	names := func(q string) []string {
		var out []string
		for _, u := range adminUsers(t, serve(h, "GET", "/admin/users?"+q, "", c)) {
			out = append(out, u["handle"].(string))
		}
		return out
	}
	for q, want := range map[string]string{
		"q=wonder": "zed", "q=BOBBY": "bobby", "q=acme.org": "carol", "q=%25+done": "pct", "q=100%25": "pct",
		"q=under_score": "unders", "q=%25": "pct",
	} {
		if got := names(q); len(got) != 1 || got[0] != want {
			t.Errorf("%s: %v, want [%s]", q, got, want)
		}
	}
	if got := names("q=example.com&status=pending"); len(got) != 1 || got[0] != "pct" {
		t.Errorf("q+status: %v", got)
	}
	meWantCode(t, serve(h, "GET", "/admin/users?q="+strings.Repeat("a", 101), "", c), 400, "bad_request")
	if got := names("q=" + strings.Repeat("a", 100)); len(got) != 0 {
		t.Errorf("100 chars: %v", got)
	}
}

func TestAdminGetUser(t *testing.T) {
	t.Parallel()
	s, h, a, c := adminSetup(t)
	w := serve(h, "GET", "/admin/users/"+a.ID.String(), "", c)
	var it map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &it); err != nil || w.Code != 200 || it["id"] != a.ID.String() || it["role"] != "admin" {
		t.Fatal(w.Code, w.Body.String())
	}
	meWantCode(t, serve(h, "GET", "/admin/users/"+uuid.NewString(), "", c), 404, "not_found")
	meWantCode(t, serve(h, "GET", "/admin/users/nope", "", c), 404, "not_found")
	u := createUser(t, s, "u@example.com")
	meWantCode(t, serve(h, "GET", "/admin/users/"+a.ID.String(), "", signedInClient(t, s, u)), 403, "forbidden")
}

func TestAdminEmitters(t *testing.T) {
	t.Parallel()
	s, h, a, c := adminSetup(t)
	user := createUser(t, s, "u@example.com")
	p := createUser(t, s, "p@example.com", withStatus(StatusPending))
	q := createUser(t, s, "q@example.com", withStatus(StatusPending))
	ws := watch(t, s, a.ID, user.ID)
	adm, usr := ws[0], ws[1]
	id := func(u *User) map[string]any { return map[string]any{"user": u.ID.String()} }

	serve(h, "POST", "/admin/users/"+p.ID.String()+"/approve", "", c)
	adm.want("admin.users.changed", id(p))
	serve(h, "POST", "/admin/users/"+q.ID.String()+"/reject", "", c)
	adm.want("admin.users.changed", id(q))

	serve(h, "POST", "/admin/users", `{"handle":"bob","email":"bob@example.com"}`, c)
	var bob User
	s.DB.First(&bob, "handle = ?", "bob")
	adm.want("admin.users.changed", id(&bob))

	serve(h, "PATCH", "/admin/users/"+user.ID.String(), `{}`, c) // nothing changed
	serve(h, "PATCH", "/admin/users/"+user.ID.String(), `{"role":"admin"}`, c)
	adm.want("admin.users.changed", id(user))
	usr.want("admin.users.changed", id(user)) // now an admin itself
	serve(h, "PATCH", "/admin/users/"+user.ID.String(), `{"role":"user","status":"disabled"}`, c)
	adm.want("admin.users.changed", id(user))
	usr.want("session.ended", map[string]any{})
	adm.none()
	usr.none()
}

func TestAdminListRoleAndStats(t *testing.T) {
	t.Parallel()
	s, h, a, c := adminSetup(t)
	bob := createUser(t, s, "bob@example.com")
	quiet := createUser(t, s, "quiet@example.com")
	signedInClient(t, s, bob) // a live session: bob was seen

	// bob owns one kata (a draft would count the same) and has two attempts at it.
	gdb := s.DB
	exec := func(q string, args ...any) {
		t.Helper()
		if err := gdb.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	kata, ver := uuid.New(), uuid.New()
	exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at) VALUES (?, ?, 'k', 'kata', 'signed_in', now(), now())`, kata, bob.ID)
	exec(`INSERT INTO katas (id, short_id, created_at, updated_at) VALUES (?, 'abcdefgh', now(), now())`, kata)
	exec(`INSERT INTO kata_versions (id, kata_id, major, minor, patch, commit_sha, manifest, learner_instructions, search_text, created_at, updated_at, published_at)
	      VALUES (?, ?, 1, 0, 0, ?, '{}', '', '', now(), now(), now())`, ver, kata, strings.Repeat("a", 40))
	for _, n := range []string{"a1", "a2"} {
		id := uuid.New()
		exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at) VALUES (?, ?, ?, 'attempt', 'private', now(), now())`, id, bob.ID, n)
		exec(`INSERT INTO attempts (id, kata_id, kata_version_id, status, objectives_met, created_at, updated_at) VALUES (?, ?, ?, 'in_progress', 0, now(), now())`, id, kata, ver)
	}

	byHandle := map[string]map[string]any{}
	for _, u := range adminUsers(t, serve(h, "GET", "/admin/users", "", c)) {
		byHandle[u["handle"].(string)] = u
	}
	if b := byHandle[bob.Handle]; b["katas"] != float64(1) || b["attempts"] != float64(2) || b["lastSeenAt"] == nil {
		t.Fatalf("bob %v", b)
	}
	if q := byHandle[quiet.Handle]; q["katas"] != float64(0) || q["attempts"] != float64(0) || q["lastSeenAt"] != nil {
		t.Fatalf("quiet %v", q)
	}

	admins := adminUsers(t, serve(h, "GET", "/admin/users?role=admin", "", c))
	if len(admins) != 1 || admins[0]["id"] != a.ID.String() {
		t.Fatalf("role=admin: %v", admins)
	}
	if n := len(adminUsers(t, serve(h, "GET", "/admin/users?role=user", "", c))); n != 2 {
		t.Fatalf("role=user: %d", n)
	}
	meWantCode(t, serve(h, "GET", "/admin/users?role=root", "", c), 400, "bad_request")
}
