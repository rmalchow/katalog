package attempts

import (
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// workspace inserts a workspace repository of owner with its workspaces row (and a platform persona
// and agent for it) and returns its id.
func (f *fixture) workspace(t *testing.T, owner *identity.User, name string) uuid.UUID {
	t.Helper()
	exec := func(q string, args ...any) {
		t.Helper()
		if err := f.s.DB.Exec(q, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	persona, agent, id := uuid.New(), uuid.New(), uuid.New()
	for _, r := range []struct {
		id   uuid.UUID
		kind string
	}{{persona, "persona"}, {agent, "agent"}} {
		exec(`INSERT INTO repositories (id, name, kind, visibility, created_at, updated_at)
			VALUES (?, ?, ?, 'signed_in', now(), now())`, r.id, r.kind+"-"+r.id.String()[:8], r.kind)
	}
	sha := "0123456789012345678901234567890123456789"
	exec(`INSERT INTO personas (id, title, summary, instructions, commit_sha, created_at, updated_at)
		VALUES (?, 'P', '', '', ?, now(), now())`, persona, sha)
	exec(`INSERT INTO agents (id, title, summary, skills_dir, files, commit_sha, created_at, updated_at)
		VALUES (?, 'A', '', '.skills', '[]', ?, now(), now())`, agent, sha)
	exec(`INSERT INTO repositories (id, owner_id, name, kind, visibility, created_at, updated_at)
		VALUES (?, ?, ?, 'workspace', 'private', now(), now())`, id, owner.ID, name)
	exec(`INSERT INTO workspaces (id, owner_id, persona_id, agent_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, now(), now())`, id, owner.ID, persona, agent)
	return id
}

// page-breadcrumbs: the workspace an attempt is worked in, set at start or later, read by the learner only.
func TestAttemptWorkspace(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ws := f.workspace(t, f.bob, "go-practice")
	f.workspace(t, f.carol, "carol-ws")

	// A foreign, missing or malformed workspace is refused before anything is created.
	for _, w := range []string{"carol/carol-ws", "bob/nope", "go-practice"} {
		code, m := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"alice/go-worker-pool","workspace":"`+w+`"}`)
		if code != 400 || errCode(m) != "unknown_workspace" {
			t.Fatalf("workspace %s: %d %v", w, code, m)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM attempts`); n != 0 {
		t.Fatalf("%d attempts created by refused starts", n)
	}

	code, m := f.do(f.bob, "POST", "/api/v1/attempts", `{"kata":"alice/go-worker-pool","workspace":"bob/go-practice"}`)
	if code != 201 || m["workspace"] != "bob/go-practice" || m["workspaceId"] != ws.String() {
		t.Fatalf("start: %d %v", code, m)
	}
	path := "/api/v1/attempts/" + m["id"].(string)

	// Private to the learner: the kata's author and the attempt list of the kata see null.
	if _, m := f.do(f.alice, "GET", path, ""); m["workspace"] != nil || m["workspaceId"] != nil {
		t.Errorf("alice reads the workspace: %v", m)
	}
	if _, m := f.do(f.bob, "GET", "/api/v1/attempts", ""); m["attempts"].([]any)[0].(map[string]any)["workspace"] != "bob/go-practice" {
		t.Errorf("own list: %v", m)
	}

	// Linked later with the PUT; another user may not.
	a := f.start(t)
	put := "/api/v1/attempts/" + a.ID.String() + "/workspace"
	if _, m := f.do(f.bob, "GET", "/api/v1/attempts/"+a.ID.String(), ""); m["workspace"] != nil {
		t.Fatalf("unlinked: %v", m)
	}
	if code, _ := f.do(f.carol, "PUT", put, `{"workspace":"carol/carol-ws"}`); code != 403 {
		t.Errorf("carol links bob's attempt: %d", code)
	}
	if code, m := f.do(f.bob, "PUT", put, `{"workspace":"carol/carol-ws"}`); code != 400 || errCode(m) != "unknown_workspace" {
		t.Errorf("foreign workspace: %d %v", code, m)
	}
	if code, m := f.do(f.bob, "PUT", put, `{}`); code != 400 || errCode(m) != "bad_request" {
		t.Errorf("empty: %d %v", code, m)
	}
	if code, m := f.do(f.bob, "PUT", put, `{"workspace":"bob/go-practice"}`); code != 200 || m["workspace"] != "bob/go-practice" {
		t.Fatalf("put: %d %v", code, m)
	}

	// Deleting the workspace drops the link.
	if err := f.s.DB.Exec(`DELETE FROM repositories WHERE id = ?`, ws).Error; err != nil {
		t.Fatal(err)
	}
	if _, m := f.do(f.bob, "GET", path, ""); m["workspace"] != nil || m["workspaceId"] != nil {
		t.Errorf("after delete: %v", m)
	}
}
