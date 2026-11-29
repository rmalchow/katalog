package search

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

type quickBody struct {
	Katas []struct{ Name string }
	Users []quickUser
}

// TestQuickSearch covers the "Quick search" scenarios of the global-search change.
func TestQuickSearch(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true) // semantic configured: the fake provider must still see no call
	if err := instance.EnsureSeeded(t.Context(), e.gdb, config.InstanceSeed{Name: "K", ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	mk := func(handle, display, status string, vis any) *identity.User {
		t.Helper()
		id := ownerID(t, e.gdb, handle)
		if err := e.gdb.Exec(`UPDATE users SET display_name = ?, status = ?, profile_visibility = ? WHERE id = ?`,
			display, status, vis, *id).Error; err != nil {
			t.Fatal(err)
		}
		u := &identity.User{Handle: handle, Status: identity.Status(status), Role: identity.RoleUser}
		u.ID = *id
		return u
	}
	mk("chandra", "Chandra Rao", "active", nil)
	mk("carol", "Carol King", "active", "signed_in")
	mk("marcar", "Marc Arnaud", "active", nil)
	prue := mk("prue", "Prue Private", "active", "private")
	mk("chanpending", "", "pending", nil)
	mk("chandisabled", "", "disabled", nil)
	mk("abc", "", "active", nil)
	mk("zz-display", "Bea Chandler-Smith", "active", nil) // display-name word match, sorts after handle matches
	viewer := e.user(t, "viewer", identity.RoleUser)
	admin := e.user(t, "root", identity.RoleAdmin)

	get := func(u *identity.User, query string) (int, quickBody, string) {
		t.Helper()
		code, _, raw := e.do(t, u, "GET", "/api/v1/search?"+query)
		var b quickBody
		_ = json.Unmarshal([]byte(raw), &b)
		return code, b, raw
	}
	handles := func(b quickBody) []string {
		out := []string{}
		for _, u := range b.Users {
			out = append(out, u.Handle)
		}
		return out
	}
	kataNames := func(b quickBody) []string {
		out := []string{}
		for _, k := range b.Katas {
			out = append(out, k.Name)
		}
		return out
	}

	// Grouped answer, prefix on the last word, handle matches before display-name word matches.
	code, b, raw := get(nil, "q=chan")
	if code != 200 || !slices.Contains(kataNames(b), "go-worker-pool") ||
		!slices.Equal(handles(b), []string{"chandra", "zz-display"}) {
		t.Fatalf("q=chan: %d %s", code, raw)
	}
	if b.Users[0] != (quickUser{"chandra", "Chandra Rao"}) {
		t.Errorf("user entry = %+v", b.Users[0])
	}

	for _, c := range []struct {
		u     *identity.User
		q     string
		want  []string
		label string
	}{
		{viewer, "rao", []string{"chandra"}, "display-name word"},
		{nil, "car", []string{}, "signed_in hidden from anonymous; marcar only contains car"},
		{viewer, "car", []string{"carol"}, "signed_in visible when signed in"},
		{viewer, "CAR", []string{"carol"}, "case-insensitive"},
		{viewer, "prue", []string{}, "private hidden from others"},
		{prue, "prue", []string{"prue"}, "own private profile"},
		{admin, "prue", []string{"prue"}, "admin sees private"},
		{admin, "chan", []string{"chandra", "zz-display"}, "pending and disabled never, also for admins"},
		{nil, "smith", []string{"zz-display"}, "word after a hyphen"},
		{nil, "a%25_", []string{}, "% and _ are literal"},
	} {
		code, b, raw := get(c.u, "q="+c.q)
		if code != 200 || !slices.Equal(handles(b), c.want) {
			t.Errorf("%s (q=%s): %d %s, want users %v", c.label, c.q, code, raw, c.want)
		}
	}

	// Draft and private katas never appear, also for their owner.
	insertDraft(t, e.gdb, "prue", "quokka-draft")
	pid, _ := insertKata(t, e.gdb, fixture{Owner: "prue", Name: "quokka-private", Title: "Quokka habits",
		Summary: "Quokkas.", Languages: []string{"go"}, Difficulty: manifest.Beginner, Minutes: 5})
	if err := e.gdb.Exec(`UPDATE repositories SET visibility = 'private' WHERE id = ?`, pid).Error; err != nil {
		t.Fatal(err)
	}
	for _, u := range []*identity.User{nil, prue} {
		if code, b, raw := get(u, "q=quok"); code != 200 || len(b.Katas) != 0 {
			t.Errorf("draft/private kata for %v: %d %s", u, code, raw)
		}
	}

	// Limit applies per group.
	for i := range 12 {
		insertKata(t, e.gdb, fixture{Owner: "katalog", Name: fmt.Sprintf("zebra-%d", i), Title: fmt.Sprintf("Zebra stripes %d", i),
			Summary: "Stripes.", Languages: []string{"go"}, Difficulty: manifest.Beginner, Minutes: 5})
	}
	for i := range 8 {
		mk(fmt.Sprintf("zebra%d", i), "", "active", nil)
	}
	if code, b, raw := get(nil, "q=zebr&limit=3"); code != 200 || len(b.Katas) != 3 || len(b.Users) != 3 {
		t.Errorf("limit=3: %d %s", code, raw)
	}
	if code, b, raw := get(nil, "q=zebr"); code != 200 || len(b.Katas) != 5 || len(b.Users) != 5 {
		t.Errorf("default limit: %d %s", code, raw)
	}

	// Invalid parameters.
	long := strings.Repeat("x", 101)
	for _, q := range []string{"q=%20%20", "", "q=x&limit=11", "q=x&limit=0", "q=x&limit=a", "q=" + long} {
		if code, _, raw := get(nil, q); code != 400 || !json.Valid([]byte(raw)) || !strings.Contains(raw, `"bad_request"`) {
			t.Errorf("%q: %d %s", q, code, raw)
		}
	}

	e.prov.mu.Lock()
	defer e.prov.mu.Unlock()
	if len(e.prov.inputs) != 0 {
		t.Errorf("embeddings called: %v", e.prov.inputs)
	}
}
