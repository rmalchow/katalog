package notifications

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// call serves method path body as u (nil: anonymous) and decodes the answer into out when given.
func (f *fixture) call(t *testing.T, u *identity.User, method, path, body string, out any) int {
	t.Helper()
	mux := http.NewServeMux()
	Mount(mux, New(f.db, nil, "https://www.katalog.test"))
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	if out != nil {
		if err := json.Unmarshal(w.Body.Bytes(), out); err != nil {
			t.Fatalf("%s %s: %v: %s", method, path, err, w.Body)
		}
	}
	return w.Code
}

type page struct {
	Items  []View  `json:"items"`
	Unread int     `json:"unread"`
	Next   *string `json:"next"`
}

func TestReadingAndMarking(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	for range 5 {
		f.notify(t, "", f.alice)
	}
	var p page
	if c := f.call(t, f.alice, "GET", "/api/v1/me/notifications?limit=2", "", &p); c != 200 || len(p.Items) != 2 || p.Unread != 5 || p.Next == nil {
		t.Fatalf("first page %d %+v", c, p)
	}
	newest := p.Items[0]
	if newest.Title != "@bob did something" || newest.Link.Href != "/katas/alice/go-worker-pool" || newest.Read {
		t.Fatalf("item %+v", newest)
	}
	var rest page
	f.call(t, f.alice, "GET", "/api/v1/me/notifications?after="+*p.Next, "", &rest)
	if len(rest.Items) != 3 || rest.Next != nil || rest.Items[0].ID.String() >= *p.Next {
		t.Fatalf("second page %+v", rest)
	}

	// Offset paging: total and nextOffset, newest first like the cursor pages.
	var o struct {
		Items      []View `json:"items"`
		Total      int    `json:"total"`
		NextOffset *int   `json:"nextOffset"`
	}
	if c := f.call(t, f.alice, "GET", "/api/v1/me/notifications?offset=4&limit=2", "", &o); c != 200 || len(o.Items) != 1 || o.Total != 5 || o.NextOffset != nil {
		t.Fatalf("offset page %d %+v", c, o)
	}
	if f.call(t, f.alice, "GET", "/api/v1/me/notifications?offset=0&limit=2", "", &o); o.NextOffset == nil || *o.NextOffset != 2 || o.Items[0].ID != newest.ID {
		t.Fatalf("offset first page %+v", o)
	}
	for _, q := range []string{"offset=-1", "offset=x", "offset=0&after=" + *p.Next} {
		if c := f.call(t, f.alice, "GET", "/api/v1/me/notifications?"+q, "", nil); c != 400 {
			t.Fatalf("%s: %d", q, c)
		}
	}

	// Mark one read, then unread.
	var u struct{ Unread int }
	if c := f.call(t, f.alice, "PATCH", "/api/v1/me/notifications/"+newest.ID.String(), `{"read":true}`, &u); c != 200 || u.Unread != 4 {
		t.Fatalf("mark one: %d %+v", c, u)
	}
	f.call(t, f.alice, "GET", "/api/v1/me/notifications?state=unread", "", &p)
	if len(p.Items) != 4 || p.Unread != 4 {
		t.Fatalf("unread list %+v", p)
	}
	if f.call(t, f.alice, "PATCH", "/api/v1/me/notifications/"+newest.ID.String(), `{"read":false}`, &u); u.Unread != 5 {
		t.Fatalf("mark unread: %+v", u)
	}

	// Another user's id, garbage ids, anonymous.
	for _, path := range []string{"/api/v1/me/notifications/" + newest.ID.String(), "/api/v1/me/notifications/x"} {
		if c := f.call(t, f.bob, "GET", path, "", nil); c != 404 {
			t.Errorf("bob GET %s: %d, want 404", path, c)
		}
	}
	if c := f.call(t, f.bob, "PATCH", "/api/v1/me/notifications/"+newest.ID.String(), `{"read":true}`, nil); c != 404 {
		t.Errorf("bob PATCH: %d, want 404", c)
	}
	if c := f.call(t, nil, "GET", "/api/v1/me/notifications", "", nil); c != 401 {
		t.Errorf("anonymous: %d, want 401", c)
	}

	// Mark all with until: the newest stays unread.
	if err := f.db.Exec(`UPDATE notifications SET created_at = now() + interval '1 minute' WHERE id = ?`, newest.ID).Error; err != nil {
		t.Fatal(err)
	}
	until, _ := json.Marshal(time.Now().Add(30 * time.Second))
	if c := f.call(t, f.alice, "PATCH", "/api/v1/me/notifications", `{"read":true,"until":`+string(until)+`}`, &u); c != 200 || u.Unread != 1 {
		t.Fatalf("mark all until: %d %+v", c, u)
	}
	for _, body := range []string{`{"read":false}`, `{}`, `{"read":"yes"}`} {
		if c := f.call(t, f.alice, "PATCH", "/api/v1/me/notifications", body, nil); c != 400 {
			t.Errorf("mark all %s: %d, want 400", body, c)
		}
	}
	sub := subscribe(t, f.db, f.alice)
	if f.call(t, f.alice, "PATCH", "/api/v1/me/notifications", `{"read":true}`, &u); u.Unread != 0 {
		t.Fatalf("mark all: %+v", u)
	}
	if d := recv(t, sub); d.Type != "notification.read" || string(d.Data) != `{"user":"`+f.alice.ID.String()+`"}` {
		t.Fatalf("got %s %s", d.Type, d.Data)
	}

	// Email only: not listed, 404.
	f.setPref(t, f.alice, false, true)
	f.notify(t, "", f.alice)
	var id string
	f.db.Raw(`SELECT id FROM notifications WHERE NOT inbox`).Row().Scan(&id)
	if c := f.call(t, f.alice, "GET", "/api/v1/me/notifications/"+id, "", nil); c != 404 {
		t.Errorf("email-only GET: %d, want 404", c)
	}
	f.call(t, f.alice, "GET", "/api/v1/me/notifications", "", &p)
	if len(p.Items) != 5 {
		t.Errorf("%d listed, want 5 (email-only not listed)", len(p.Items))
	}
}

func TestPreferences(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	type pref struct {
		Type         string
		Label        string
		Inbox, Email bool
		Defaults     struct{ Inbox, Email bool }
	}
	var got struct{ Types []pref }
	find := func() pref {
		for _, p := range got.Types {
			if p.Type == testType {
				return p
			}
		}
		t.Fatalf("%s not listed: %+v", testType, got)
		return pref{}
	}
	if c := f.call(t, f.alice, "GET", "/api/v1/me/notification-preferences", "", &got); c != 200 {
		t.Fatal(c)
	}
	if p := find(); !p.Inbox || p.Email || !p.Defaults.Inbox || p.Defaults.Email || p.Label != "Test thing" {
		t.Fatalf("defaults %+v", p)
	}
	if c := f.call(t, f.alice, "PUT", "/api/v1/me/notification-preferences",
		`{"types":[{"type":"`+testType+`","inbox":true,"email":true}]}`, &got); c != 200 {
		t.Fatal(c)
	}
	if p := find(); !p.Inbox || !p.Email || p.Defaults.Email {
		t.Fatalf("after put %+v", p)
	}
	for _, body := range []string{
		`{"types":[{"type":"` + testType + `","inbox":false,"email":false},{"type":"newsletter","inbox":true,"email":true}]}`,
		`{"types":[{"type":"` + testType + `","inbox":false}]}`,
	} {
		if c := f.call(t, f.alice, "PUT", "/api/v1/me/notification-preferences", body, nil); c != 400 {
			t.Errorf("put %s: %d, want 400", body, c)
		}
	}
	f.call(t, f.alice, "GET", "/api/v1/me/notification-preferences", "", &got)
	if p := find(); !p.Inbox || !p.Email {
		t.Fatalf("a rejected put changed %+v", p)
	}
	if c := f.call(t, nil, "GET", "/api/v1/me/notification-preferences", "", nil); c != 401 {
		t.Errorf("anonymous: %d", c)
	}
}
