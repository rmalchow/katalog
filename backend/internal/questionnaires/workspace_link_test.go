package questionnaires

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
)

// workspace inserts a workspace repository of owner with its workspaces row (and a persona and an
// agent for it) and returns its id.
func (f *fixture) workspace(t *testing.T, owner *identity.User, name string) uuid.UUID {
	t.Helper()
	persona, agent := uuid.New(), uuid.New() // platform-owned, like the shipped ones
	for _, r := range []struct {
		id   uuid.UUID
		kind string
	}{{persona, "persona"}, {agent, "agent"}} {
		f.exec(t, `INSERT INTO repositories (id, name, kind, visibility, created_at, updated_at)
			VALUES (?, ?, ?, 'signed_in', now(), now())`, r.id, r.kind+"-"+r.id.String()[:8], r.kind)
	}
	sha := "0123456789012345678901234567890123456789"
	f.exec(t, `INSERT INTO personas (id, title, summary, instructions, commit_sha, created_at, updated_at)
		VALUES (?, 'P', '', '', ?, now(), now())`, persona, sha)
	f.exec(t, `INSERT INTO agents (id, title, summary, skills_dir, files, commit_sha, created_at, updated_at)
		VALUES (?, 'A', '', '.skills', '[]', ?, now(), now())`, agent, sha)
	id := f.repo(t, owner, name, "workspace", "private")
	f.exec(t, `INSERT INTO workspaces (id, owner_id, persona_id, agent_id, created_at, updated_at)
		VALUES (?, ?, ?, ?, now(), now())`, id, owner.ID, persona, agent)
	return id
}

// page-breadcrumbs: an ad-hoc questionnaire links to a workspace of its owner's.
func TestWorkspaceLink(t *testing.T) {
	t.Parallel()
	f := newFixture(t)
	ws := f.workspace(t, f.bob, "go-practice")
	f.workspace(t, f.alice, "alice-ws")

	r := f.call(t, f.bob, claudeCode, "POST", base, `{"workspace":"bob/go-practice",`+fourQuestions[1:])
	if r.Code != 201 || r.str("workspace") != "bob/go-practice" || r.str("workspaceId") != ws.String() ||
		r.Body["attempt"] != nil || r.Body["kata"] != nil {
		t.Fatalf("workspace link: %d %s", r.Code, r.Raw)
	}
	id := r.str("id")

	// Read and list carry the current name after a rename.
	f.exec(t, `UPDATE repositories SET name = 'go-drills' WHERE id = ?`, ws)
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.str("workspace") != "bob/go-drills" || r.str("workspaceId") != ws.String() {
		t.Errorf("read: %s", r.Raw)
	}
	r = f.call(t, f.bob, nil, "GET", base, "")
	if items, _ := r.Body["items"].([]any); len(items) == 0 || items[0].(map[string]any)["workspace"] != "bob/go-drills" {
		t.Errorf("list: %s", r.Raw)
	}

	// profile-crumbs: listed by workspace id; none selects the questionnaires without the link.
	attempt := f.create(t, f.bob, claudeCode, `"attempt":"`+f.bobAttempt.String()+`"`)
	loose := f.create(t, f.bob, claudeCode, "")
	list := func(query string) []string {
		t.Helper()
		r := f.call(t, f.bob, nil, "GET", base+"?"+query, "")
		items, _ := r.Body["items"].([]any)
		var out []string
		for _, it := range items {
			out = append(out, it.(map[string]any)["id"].(string))
		}
		return out
	}
	for q, want := range map[string]string{
		"workspace=" + ws.String():         id,
		"workspace=" + uuid.NewString():    "",
		"workspace=none":                   loose + "," + attempt,
		"attempt=none":                     loose + "," + id,
		"attempt=none&workspace=none":      loose,
		"attempt=" + f.bobAttempt.String(): attempt,
	} {
		if got := strings.Join(list(q), ","); got != want {
			t.Errorf("%s: got %s, want %s", q, got, want)
		}
	}
	if r := f.call(t, f.bob, nil, "GET", base+"?workspace=go-drills", ""); r.Code != 400 {
		t.Errorf("malformed workspace filter: %d", r.Code)
	}

	// Someone else's workspace, a missing one, a repository of another kind: all unknown_workspace.
	for _, w := range []string{"alice/alice-ws", "bob/nope", "bob/go-worker-pool-1", "nobody/x"} {
		if r := f.call(t, f.bob, nil, "POST", base, `{"workspace":"`+w+`",`+fourQuestions[1:]); r.Code != 400 || r.errCode() != "unknown_workspace" {
			t.Errorf("workspace %s: %d %s", w, r.Code, r.Raw)
		}
	}

	// Two links, a malformed workspace, a quiz with a workspace: bad_request.
	for _, body := range []string{
		`{"workspace":"bob/go-drills","attempt":"` + f.bobAttempt.String() + `",` + fourQuestions[1:],
		`{"workspace":"bob/go-drills","kata":"alice/go-worker-pool",` + fourQuestions[1:],
		`{"workspace":"go-drills",` + fourQuestions[1:],
		`{"workspace":"bob/go-drills","attempt":"` + f.bobAttempt.String() + `","quiz":"prediction"}`,
	} {
		if r := f.call(t, f.bob, nil, "POST", base, body); r.Code != 400 || r.errCode() != "bad_request" {
			t.Errorf("%s: %d %s", body[:60], r.Code, r.Raw)
		}
	}

	// Deleting the workspace drops the link.
	f.exec(t, `DELETE FROM repositories WHERE id = ?`, ws)
	if r := f.call(t, f.bob, nil, "GET", base+"/"+id, ""); r.Code != 200 || r.Body["workspace"] != nil || r.Body["workspaceId"] != nil {
		t.Errorf("after delete: %d %s", r.Code, r.Raw)
	}
}
