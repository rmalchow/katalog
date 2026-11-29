package attempts

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// raw requests path as u (nil: anonymous) and returns the status and the body as sent.
func (f *fixture) raw(u *identity.User, path string) (int, string) {
	mux := http.NewServeMux()
	Mount(mux, f.s)
	r := httptest.NewRequest("GET", path, nil)
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w.Code, w.Body.String()
}

// newSharedFixture: instance default signed_in; alice public, carol signed_in (default), dave
// private, pat pending (public), an admin.
func newSharedFixture(t *testing.T) (f *fixture, dave, pat, admin *identity.User) {
	t.Helper()
	f = newFixture(t)
	if err := instance.EnsureSeeded(t.Context(), f.s.DB, config.InstanceSeed{Name: "K", ProfileVisibility: "signed_in"}); err != nil {
		t.Fatal(err)
	}
	dave = createUser(t, f.s.DB, "dave", identity.RoleUser)
	pat = createUser(t, f.s.DB, "pat", identity.RoleUser)
	admin = createUser(t, f.s.DB, "root", identity.RoleAdmin)
	set := func(u *identity.User, col string, v any) {
		if err := f.s.DB.Model(&identity.User{}).Where("id = ?", u.ID).Update(col, v).Error; err != nil {
			t.Fatal(err)
		}
	}
	set(f.alice, "profile_visibility", "public")
	set(dave, "profile_visibility", "private")
	set(pat, "profile_visibility", "public")
	set(pat, "status", identity.StatusPending)
	return f, dave, pat, admin
}

func TestSharedActivityVisibility(t *testing.T) {
	t.Parallel()
	f, dave, pat, admin := newSharedFixture(t)
	_, nobody := f.raw(nil, "/api/v1/users/nobody/activity")
	if !strings.Contains(nobody, `"not_found"`) {
		t.Fatalf("nobody: %s", nobody)
	}
	// Decision 3: requester anonymous, signed-in bob, the user themself, admin.
	for _, c := range []struct {
		target *identity.User
		want   [4]int
	}{
		{f.alice, [4]int{200, 200, 200, 200}},
		{f.carol, [4]int{404, 200, 200, 200}},
		{dave, [4]int{404, 404, 200, 200}},
		{pat, [4]int{404, 404, 404, 200}},
	} {
		for i, viewer := range []*identity.User{nil, f.bob, c.target, admin} {
			code, body := f.raw(viewer, "/api/v1/users/"+c.target.Handle+"/activity")
			if code != c.want[i] || (code == 404 && body != nobody) {
				t.Errorf("%s viewer %d: %d %s", c.target.Handle, i, code, body)
			}
		}
	}
	if code, _ := f.raw(nil, "/api/v1/users/ALICE/activity"); code != 200 {
		t.Fatalf("case-insensitive handle: %d", code)
	}
}

func TestSharedActivityOptOut(t *testing.T) {
	t.Parallel()
	f, _, _, admin := newSharedFixture(t)
	erin := createUser(t, f.s.DB, "erin", identity.RoleUser)
	share := func(on bool) {
		if err := f.s.DB.Model(&identity.User{}).Where("id = ?", erin.ID).Update("show_activity", on).Error; err != nil {
			t.Fatal(err)
		}
	}
	_, nobody := f.raw(nil, "/api/v1/users/nobody/activity")
	share(false)
	for _, v := range []*identity.User{f.bob, admin} {
		if code, body := f.raw(v, "/api/v1/users/erin/activity"); code != 404 || body != nobody {
			t.Fatalf("%s: %d %s", v.Handle, code, body)
		}
	}
	if code, _ := f.raw(erin, "/api/v1/users/erin/activity"); code != 200 {
		t.Fatalf("erin herself: %d", code)
	}
	share(true)
	if code, _ := f.raw(f.bob, "/api/v1/users/erin/activity"); code != 200 {
		t.Fatalf("back on: %d", code)
	}
}

func TestSharedActivityNoKataData(t *testing.T) {
	t.Parallel()
	f, _, _, _ := newSharedFixture(t)
	when := time.Now().Add(-48 * time.Hour).UTC()
	at := when.Format(time.RFC3339)
	a := f.attempt(t, f.bob, f.v1, at, "")
	sub := f.submission(t, a, 1, at)
	f.review(t, sub, f.alice, ReviewerHuman, at)
	// alice's private kata, published on the same day: counted, not named.
	r := &repos.Repository{OwnerID: &f.alice.ID, Name: "rust-threads", Kind: repos.KindKata, Visibility: repos.VisibilityPrivate}
	if err := f.s.DB.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	k := &katas.Kata{}
	k.ID = r.ID
	if err := f.s.DB.Create(k).Error; err != nil {
		t.Fatal(err)
	}
	pv := addVersion(t, f.s.DB, r, katas.Semver{Major: 1}, strings.Repeat("3", 40), true)
	stamp(t, f, "kata_versions", pv.ID, "created_at", at)
	stamp(t, f, "kata_versions", pv.ID, "published_at", at) // activity counts publishing by published_at
	stamp(t, f, "kata_versions", f.v1.ID, "created_at", at)
	stamp(t, f, "kata_versions", f.v1.ID, "published_at", at) // activity counts publishing by published_at

	var secrets []string
	for _, q := range []string{"SELECT id::text FROM katas", "SELECT short_id FROM katas WHERE short_id IS NOT NULL",
		"SELECT id::text FROM kata_versions", "SELECT id::text FROM attempts", "SELECT id::text FROM submissions",
		"SELECT id::text FROM reviews"} {
		var ss []string
		if err := f.s.DB.Raw(q).Scan(&ss).Error; err != nil {
			t.Fatal(err)
		}
		secrets = append(secrets, ss...)
	}
	if len(secrets) < 8 {
		t.Fatalf("fixture too small: %v", secrets)
	}
	secrets = append(secrets, "go-worker-pool", "rust-threads")

	for _, u := range []*identity.User{f.alice, f.bob} {
		code, body := f.raw(f.carol, "/api/v1/users/"+u.Handle+"/activity")
		if code != 200 {
			t.Fatalf("%s: %d %s", u.Handle, code, body)
		}
		for _, s := range secrets {
			if strings.Contains(body, s) {
				t.Fatalf("%s: body leaks %q: %s", u.Handle, s, body)
			}
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(body), &m); err != nil {
			t.Fatal(err)
		}
		if k := keys(m); !slices.Equal(k, []string{"days", "from", "streaks", "timeZone", "to"}) {
			t.Fatalf("top-level keys %v", k)
		}
		days := m["days"].([]any)
		if len(days) != 1 {
			t.Fatalf("%s days %v", u.Handle, days)
		}
		d := days[0].(map[string]any)
		if k := keys(d); !slices.Equal(k, []string{"date", "passed", "published", "reviewed", "started", "submitted"}) {
			t.Fatalf("day keys %v", k)
		}
		if u == f.alice && (d["published"] != 2.0 || d["reviewed"] != 1.0) {
			t.Fatalf("alice's day %v", d)
		}
		if u == f.bob && (d["started"] != 1.0 || d["submitted"] != 1.0) {
			t.Fatalf("bob's day %v", d)
		}
	}
}

func keys(m map[string]any) []string {
	var k []string
	for s := range m {
		k = append(k, s)
	}
	slices.Sort(k)
	return k
}

func TestSharedActivityMatchesOwn(t *testing.T) {
	t.Parallel()
	f, dave, _, _ := newSharedFixture(t)
	now := time.Now().UTC()
	for _, d := range []int{1, 2, 3, 9} {
		at := now.Add(-time.Duration(d) * 24 * time.Hour).Format(time.RFC3339)
		a := f.attempt(t, f.bob, f.v1, at, at)
		f.submission(t, a, 1, at)
	}
	const q = "?tz=Pacific/Kiritimati"
	_, own := f.do(f.bob, "GET", "/api/v1/me/activity"+q, "")
	code, shared := f.do(f.carol, "GET", "/api/v1/users/bob/activity"+q, "")
	if code != 200 || len(shared["days"].([]any)) != 4 {
		t.Fatalf("%d %v", code, shared)
	}
	for _, k := range []string{"timeZone", "from", "to", "days", "streaks"} {
		if !reflect.DeepEqual(own[k], shared[k]) {
			t.Fatalf("%s: own %v shared %v", k, own[k], shared[k])
		}
	}

	// tz is checked before the handle: the same 400 for visible, hidden and missing users.
	for _, h := range []string{"alice", dave.Handle, "nobody"} {
		if code, m := f.do(nil, "GET", "/api/v1/users/"+h+"/activity?tz=Mars/Olympus", ""); code != 400 || errCode(m) != "bad_request" {
			t.Fatalf("%s: %d %v", h, code, m)
		}
	}
}
