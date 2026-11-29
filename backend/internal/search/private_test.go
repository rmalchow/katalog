package search

import (
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// A published kata made private is found neither by full text, nor semantically (Qdrant still
// returns its vector; the database re-check drops it), nor in facets, also for its owner.
func TestPrivateKataNotFound(t *testing.T) {
	t.Parallel()
	e := newSearchEnv(t, true)
	id := e.ids["go-for-pythonistas"] // bob's; a full-text and a semantic hit of erikQ
	if err := e.gdb.Exec(`UPDATE repositories SET visibility = 'private' WHERE id = ?`, id).Error; err != nil {
		t.Fatal(err)
	}
	bob := &identity.User{Handle: "bob", Status: identity.StatusActive}
	bob.ID = *ownerID(t, e.gdb, "bob")

	for _, u := range []*identity.User{nil, bob} {
		for _, q := range []string{erikQ, erikQ + "&owner=bob", "/api/v1/search/katas?owner=bob"} {
			code, b, raw := e.do(t, u, "GET", q)
			if code != 200 || strings.Contains(raw, id.String()) || (strings.Contains(q, "q=") && b.Semantic != "used") {
				t.Errorf("%v %s: %d %q", u, q, code, e.lines(t, b))
			}
		}
	}
	for _, u := range []*identity.User{nil, bob} {
		r := httptest.NewRequest("GET", "/api/v1/search/katas/facets?field=owner&term=bob", nil)
		if u != nil {
			r = r.WithContext(identity.WithUser(r.Context(), u))
		}
		w := httptest.NewRecorder()
		e.mux.ServeHTTP(w, r)
		if w.Code != 200 || !strings.Contains(w.Body.String(), `"values":[]`) {
			t.Errorf("%v facets: %d %s", u, w.Code, w.Body)
		}
	}
}
