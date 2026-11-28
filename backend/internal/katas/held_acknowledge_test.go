package katas

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// adminItems lists the admin submissions at query as admin sees them.
func adminItems(t *testing.T, e *checkEnv, admin *identity.User, query string) []AdminAiItem {
	t.Helper()
	w := call(e.s, admin, "GET", "/api/v1/admin/ai/submissions"+query, "")
	var out struct {
		Items []AdminAiItem `json:"items"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return out.Items
}

// An acknowledged held version stays held, leaves the overview and the default list, is found with
// acknowledged=true, can be un-acknowledged, and loses the acknowledgement when released
// (held-acknowledge Decisions 1 to 3).
func TestAcknowledgeHeld(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerFlagged))
	runWorker(t, e)
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StateHeld {
		t.Fatalf("%+v", v)
	}
	ack := "/api/v1/admin/katas/alice/go-worker-pool/versions/v1.0.0/acknowledge"
	if w := call(e.s, alice, "POST", ack, `{}`); w.Code != 403 {
		t.Fatal("author acknowledged", w.Code)
	}
	w := call(e.s, admin, "POST", ack, `{"note":"author knows, fix coming"}`)
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"handle":"carol"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StateHeld || v.AcknowledgedAt == nil {
		t.Fatalf("%+v", v)
	}
	if items := adminItems(t, e, admin, "?kind=kata_check"); len(items) != 0 {
		t.Fatalf("acknowledged in the default list: %+v", items)
	}
	items := adminItems(t, e, admin, "?kind=kata_check&acknowledged=true")
	if len(items) != 1 || items[0].Status != "acknowledged" || items[0].Acknowledged == nil ||
		items[0].Acknowledged.Note == nil || *items[0].Acknowledged.Note != "author knows, fix coming" {
		t.Fatalf("%+v", items)
	}
	if w := call(e.s, admin, "GET", "/api/v1/admin/ai/overview", ""); strings.Contains(w.Body.String(), `"flagged":[{`) {
		t.Fatal("acknowledged on the overview", w.Body.String())
	}
	// The author's view is unchanged.
	if w := call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/checks", ""); strings.Contains(w.Body.String(), "acknowledg") {
		t.Fatal(w.Body.String())
	}
	// Un-acknowledge: back on the lists.
	if w := call(e.s, admin, "DELETE", ack, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if items := adminItems(t, e, admin, "?status=held"); len(items) != 1 || items[0].Acknowledged != nil {
		t.Fatalf("%+v", items)
	}
	// Acknowledged again, then released: the acknowledgement is gone with the hold.
	if w := call(e.s, admin, "POST", ack, ``); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/versions/v1.0.0/release", `{}`); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePublished || v.AcknowledgedAt != nil {
		t.Fatalf("%+v", v)
	}
	if w := call(e.s, admin, "POST", ack, `{}`); w.Code != 409 || errorCode(t, w) != "not_held" {
		t.Fatal(w.Code, w.Body.String())
	}
	// A new version needs attention again.
	e.f.tag("refs/tags/v1.1.0", kataDir(t, func(dir string) {
		replaceIn(t, filepath.Join(dir, "katalog.yaml"), "title:", "title: Changed")
	}))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerFlagged))
	runWorker(t, e)
	if items := adminItems(t, e, admin, "?status=held"); len(items) != 1 || items[0].Subject.Version == nil || *items[0].Subject.Version != "v1.1.0" {
		t.Fatalf("%+v", items)
	}
}

// A version tagged at a dry run's commit reuses the dry run's result: the checks list and the admin list
// show one check, the dry run, naming the version it was used for; the version filter and a reuse's id
// still find it (held-acknowledge Decision 4).
func TestReuseListedOnce(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.main(kataDir(t, nil))
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	e.fake.Push(provider.Answer(answerFlagged))
	runWorker(t, e)
	e.f.mu.Lock()
	var mainObj string
	for _, ref := range e.f.refs {
		if ref.Name == "refs/heads/main" {
			mainObj = ref.Object
		}
	}
	e.f.refs = append(e.f.refs, repos.Ref{Name: "refs/tags/v1.0.0", Object: mainObj})
	e.f.mu.Unlock()
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StateHeld || len(e.fake.Requests()) != 1 {
		t.Fatalf("%+v, %d requests", v, len(e.fake.Requests()))
	}
	cv := checkViews(t, e, alice)
	if len(cv) != 1 || cv[0].Trigger != TriggerDryRun || len(cv[0].UsedFor) != 1 ||
		cv[0].UsedFor[0].Version == nil || *cv[0].UsedFor[0].Version != "v1.0.0" {
		t.Fatalf("%+v", cv)
	}
	w := call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/checks?version=v1.0.0", "")
	var list CheckList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Checks) != 1 || list.Checks[0].ID != cv[0].ID {
		t.Fatal(err, w.Body.String())
	}
	reuse := cv[0].UsedFor[0].ID
	w = call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/checks/"+reuse.String(), "")
	var st CheckState
	if err := json.Unmarshal(w.Body.Bytes(), &st); err != nil || st.Check.Original == nil || st.Check.Original.ID != cv[0].ID {
		t.Fatal(err, w.Body.String())
	}
	items := adminItems(t, e, admin, "?kind=kata_check")
	if len(items) != 1 || items[0].ID != cv[0].ID || items[0].Status != "held" || items[0].Subject.Version == nil ||
		*items[0].Subject.Version != "v1.0.0" || len(items[0].UsedFor) != 1 {
		t.Fatalf("%+v", items)
	}
	w = call(e.s, admin, "GET", "/api/v1/admin/ai/submissions/kata_check/"+reuse.String(), "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"id":"`+cv[0].ID.String()+`"`) || !strings.Contains(w.Body.String(), `"state":"held"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	// The same commit again: the dry run answers, nothing is queued or counted.
	w = call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", "")
	if err := json.Unmarshal(w.Body.Bytes(), &st); w.Code != 200 || err != nil || st.Check.ID != cv[0].ID || st.Quota.UsedToday != 1 {
		t.Fatal(w.Code, w.Body.String())
	}
}
