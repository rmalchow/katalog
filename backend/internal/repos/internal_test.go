package repos

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func internalMux(s *Service) *http.ServeMux {
	mux := http.NewServeMux()
	MountInternal(mux, s)
	return mux
}

func call(t *testing.T, h http.Handler, path string, body any) (int, map[string]any) {
	t.Helper()
	b, _ := json.Marshal(body)
	w := serve(h, http.MethodPost, path, string(b), "Bearer "+testSecret)
	var out map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
			t.Fatalf("%s: %v: %s", path, err, w.Body)
		}
	}
	return w.Code, out
}

func TestInternalAuth(t *testing.T) {
	t.Parallel()
	h := internalMux(newTestService(t, &fakeGit{}))
	for _, auth := range []string{"", "Bearer wrong-secret-wrong-secret-wrong-secret", "Basic " + testSecret} {
		w := serve(h, http.MethodPost, "/internal/v1/git/access", `{}`, auth)
		if w.Code != http.StatusUnauthorized || !strings.Contains(w.Body.String(), `"unauthorized"`) {
			t.Errorf("auth %q: %d %s", auth, w.Code, w.Body)
		}
	}
}

func TestInternalDisabled(t *testing.T) {
	t.Parallel()
	h := internalMux(newTestService(t, nil))
	if w := serve(h, http.MethodPost, "/internal/v1/git/access", `{}`, "Bearer "+testSecret); w.Code != http.StatusNotFound {
		t.Errorf("status = %d, want 404", w.Code)
	}
}

func TestAccessEndpoint(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	h := internalMux(s)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	admin := createUser(t, s, "", asAdmin)
	pub := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	mustCreate(t, s, alice, "secret", KindWorkspace, VisibilityPrivate)
	plat := mustCreate(t, s, nil, "socratic-questioner", KindPersona, VisibilitySignedIn)

	cases := []struct {
		name     string
		user     uuid.UUID
		owner    string
		repo     string
		status   int
		canWrite bool
		id       uuid.UUID
	}{
		{"owner", alice.ID, "alice", "go-worker-pool", 200, true, pub.ID},
		{"other on signed_in", bob.ID, "alice", "go-worker-pool", 200, false, pub.ID},
		{"other on private", bob.ID, "alice", "secret", 404, false, uuid.Nil},
		{"unknown repo", alice.ID, "alice", "nope", 404, false, uuid.Nil},
		{"unknown owner", alice.ID, "nobody", "go-worker-pool", 404, false, uuid.Nil},
		{"unknown user", uuid.New(), "alice", "go-worker-pool", 404, false, uuid.Nil},
		{"admin on platform", admin.ID, PlatformOwner, "socratic-questioner", 200, true, plat.ID},
	}
	for _, c := range cases {
		code, out := call(t, h, "/internal/v1/git/access", map[string]any{"userId": c.user, "owner": c.owner, "name": c.repo})
		if code != c.status {
			t.Errorf("%s: status %d, want %d (%v)", c.name, code, c.status, out)
			continue
		}
		if code == 200 && (out["canWrite"] != c.canWrite || out["repositoryId"] != c.id.String() || out["kind"] == "") {
			t.Errorf("%s: body %v", c.name, out)
		}
	}
	if w := serve(h, http.MethodPost, "/internal/v1/git/access", `{"userId":"x"}`, "Bearer "+testSecret); w.Code != 400 {
		t.Errorf("bad body: %d", w.Code)
	}
}

const (
	zero = "0000000000000000000000000000000000000000"
	oidA = "1111111111111111111111111111111111111111"
	oidB = "2222222222222222222222222222222222222222"
)

func TestPreReceive(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	s.Policy.Protect(KindAttempt, "refs/tags/submission/*")
	h := internalMux(s)
	alice, bob := createUser(t, s, "alice"), createUser(t, s, "bob")
	gone := createUser(t, s, "")
	repo := mustCreate(t, s, alice, "go-worker-pool", KindAttempt, VisibilitySignedIn)
	goneRepo := mustCreate(t, s, gone, "mine", KindKata, VisibilitySignedIn)
	if err := s.DB.Model(gone).Update("status", "disabled").Error; err != nil {
		t.Fatal(err)
	}
	move := []RefUpdate{{Ref: "refs/heads/main", Old: oidA, New: oidB}}
	body := func(r *Repository, u uuid.UUID, ups []RefUpdate) map[string]any {
		return map[string]any{"repositoryId": r.ID, "userId": u, "updates": ups}
	}
	rejections := func(name string, b map[string]any) []any {
		t.Helper()
		code, out := call(t, h, "/internal/v1/git/pre-receive", b)
		if code != 200 {
			t.Fatalf("%s: status %d (%v)", name, code, out)
		}
		rej, ok := out["rejections"].([]any)
		if !ok {
			t.Fatalf("%s: rejections not a list: %v", name, out)
		}
		return rej
	}

	if r := rejections("accept", body(repo, alice.ID, move)); len(r) != 0 {
		t.Errorf("accept: %v", r)
	}
	if r := rejections("non-owner", body(repo, bob.ID, move)); len(r) != 1 {
		t.Errorf("non-owner: %v", r)
	}
	if r := rejections("disabled", body(goneRepo, gone.ID, move)); len(r) != 1 {
		t.Errorf("disabled user: %v", r)
	}
	prot := []RefUpdate{
		{Ref: "refs/tags/submission/1", Old: oidA, New: oidB}, // moved
		{Ref: "refs/tags/submission/2", Old: oidA, New: zero}, // deleted
		{Ref: "refs/tags/submission/3", Old: zero, New: oidB}, // created: fine
	}
	r := rejections("protected", body(repo, alice.ID, prot))
	if len(r) != 2 || r[0].(map[string]any)["ref"] != "refs/tags/submission/1" || r[1].(map[string]any)["ref"] != "refs/tags/submission/2" {
		t.Errorf("protected: %v", r)
	}
	if code, _ := call(t, h, "/internal/v1/git/pre-receive", body(&Repository{}, alice.ID, move)); code != 404 {
		t.Errorf("unknown repo: %d", code)
	}
	if code, _ := call(t, h, "/internal/v1/git/pre-receive", body(repo, uuid.New(), move)); code != 404 {
		t.Errorf("unknown user: %d", code)
	}
}

func TestPostReceive(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	var seen []Push
	s.Policy.OnPushed(func(context.Context, Push) { panic("boom") })
	s.Policy.OnPushed(func(_ context.Context, p Push) { seen = append(seen, p) })
	h := internalMux(s)
	alice := createUser(t, s, "alice")
	repo := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	ups := []RefUpdate{{Ref: "refs/heads/main", Old: zero, New: oidA}}

	code, _ := call(t, h, "/internal/v1/git/post-receive", map[string]any{"repositoryId": repo.ID, "userId": alice.ID, "updates": ups})
	if code != http.StatusNoContent {
		t.Fatalf("status %d", code)
	}
	got, err := s.byID(t.Context(), repo.ID)
	if err != nil || got.PushedAt == nil {
		t.Fatalf("pushed_at not set: %+v, %v", got, err)
	}
	if len(seen) != 1 || seen[0].Repo.ID != repo.ID || seen[0].User.ID != alice.ID || len(seen[0].Updates) != 1 || seen[0].Updates[0] != ups[0] {
		t.Fatalf("observer saw %+v", seen)
	}
	if code, _ := call(t, h, "/internal/v1/git/post-receive", map[string]any{"repositoryId": uuid.New(), "userId": alice.ID, "updates": ups}); code != 404 {
		t.Errorf("unknown repo: %d", code)
	}
}

func TestPreReceiveQuarantine(t *testing.T) {
	t.Parallel()
	s := newTestService(t, &fakeGit{})
	var got []string
	s.Policy.AddRule(func(_ context.Context, p Push) []Rejection {
		got = append(got, p.Quarantine)
		return nil
	})
	h := internalMux(s)
	alice := createUser(t, s, "alice")
	repo := mustCreate(t, s, alice, "go-worker-pool", KindKata, VisibilitySignedIn)
	ups := []RefUpdate{{Ref: "refs/tags/v1.0.0", Old: zero, New: oidA}}
	with := map[string]any{"repositoryId": repo.ID, "userId": alice.ID, "updates": ups, "quarantine": "tmp_objdir-incoming-x"}
	without := map[string]any{"repositoryId": repo.ID, "userId": alice.ID, "updates": ups}
	for _, b := range []map[string]any{with, without} {
		if code, out := call(t, h, "/internal/v1/git/pre-receive", b); code != 200 {
			t.Fatalf("status %d (%v)", code, out)
		}
	}
	if len(got) != 2 || got[0] != "tmp_objdir-incoming-x" || got[1] != "" {
		t.Errorf("rule saw quarantine %q", got)
	}
}
