package identity

import (
	"net/http"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
)

func TestInstanceHistory(t *testing.T) {
	t.Parallel()
	s, _ := newTestService(t)
	a := createUser(t, s, "a@example.com", withRole(RoleAdmin))
	c := signedInClient(t, s, a)
	m := http.NewServeMux()
	m.Handle("PATCH /admin/instance", RequireAdmin(http.HandlerFunc(s.PatchInstance)))
	m.Handle("GET /admin/instance/history", RequireAdmin(instance.HistoryHandler(s.DB)))
	h := Authenticate(s, m)

	if w := serve(h, "PATCH", "/admin/instance", `{"name":"Dojo"}`, c); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	serve(h, "PATCH", "/admin/instance", `{"name":"Dojo"}`, c) // no-op: nothing recorded
	if err := instance.Record(t.Context(), s.DB, a.ID, a.Handle, []instance.Change{{Field: "ai.provider", Old: "off", New: "openai"}}); err != nil {
		t.Fatal(err)
	}

	w := serve(h, "GET", "/admin/instance/history?area=instance", "", c)
	body := w.Body.String()
	if w.Code != 200 || // jsonb orders the keys of a change by length: {"new":…,"old":…,"field":…}
		!strings.Contains(body, `{"new":"Dojo","old":"Katalog","field":"name"}`) ||
		!strings.Contains(body, `"handle":"`+a.Handle+`"`) || !strings.Contains(body, `"total":1`) || strings.Contains(body, "ai.provider") {
		t.Fatal(body)
	}
	if body = serve(h, "GET", "/admin/instance/history?area=ai", "", c).Body.String(); !strings.Contains(body, "ai.provider") ||
		!strings.Contains(body, `"total":1`) {
		t.Fatal(body)
	}
	if body = serve(h, "GET", "/admin/instance/history?limit=1", "", c).Body.String(); !strings.Contains(body, `"nextOffset":1`) {
		t.Fatal(body)
	}
	meWantCode(t, serve(h, "GET", "/admin/instance/history?limit=0", "", c), 400, "bad_request")
}
