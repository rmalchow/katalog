package gitserver

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"
)

type fakeUser struct {
	id     uuid.UUID
	handle string
}

type fakeRepo struct {
	id      uuid.UUID
	owner   fakeUser
	private bool
}

// gitAPI is the api as the git binary sees it: token descriptions, access decisions and the hooks.
type gitAPI struct {
	tokens map[string]struct {
		user   fakeUser
		scopes []string
	}
	repos     map[string]fakeRepo // "owner/name"
	redirects map[string]string   // "owner/old name" → current name under the same owner

	mu        sync.Mutex
	pre, post []pushBody
}

func (f *gitAPI) bodies() (pre, post []pushBody) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]pushBody(nil), f.pre...), append([]pushBody(nil), f.post...)
}

func newGitAPI(t *testing.T, f *gitAPI) *httptest.Server {
	internal := func(w http.ResponseWriter, r *http.Request) bool {
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			t.Errorf("internal call %s without the secret", r.URL.Path)
			w.WriteHeader(http.StatusUnauthorized)
			return false
		}
		return true
	}
	m := http.NewServeMux()
	m.HandleFunc("GET /api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		tok, ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"kind": "pat",
			"user": map[string]any{"id": tok.user.id, "handle": tok.user.handle}, "scopes": tok.scopes})
	})
	m.HandleFunc("POST /internal/v1/git/access", func(w http.ResponseWriter, r *http.Request) {
		if !internal(w, r) {
			return
		}
		var in struct{ UserID, Owner, Name string }
		json.NewDecoder(r.Body).Decode(&in)
		name, renamed := f.redirects[in.Owner+"/"+in.Name]
		if !renamed {
			name = in.Name
		}
		repo, ok := f.repos[in.Owner+"/"+name]
		isOwner := ok && repo.owner.id.String() == in.UserID
		if !ok || (repo.private && !isOwner) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if renamed {
			json.NewEncoder(w).Encode(map[string]any{"redirect": map[string]string{"owner": in.Owner, "name": name}})
			return
		}
		json.NewEncoder(w).Encode(map[string]any{"repositoryId": repo.id, "kind": "kata", "canWrite": isOwner})
	})
	m.HandleFunc("POST /internal/v1/git/pre-receive", func(w http.ResponseWriter, r *http.Request) {
		if !internal(w, r) {
			return
		}
		var b pushBody
		json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.pre = append(f.pre, b)
		f.mu.Unlock()
		rej := []rejection{}
		for _, u := range b.Updates {
			if strings.HasPrefix(u.Ref, "refs/tags/v") && strings.Trim(u.Old, "0") != "" {
				rej = append(rej, rejection{u.Ref, "protected ref: it cannot be moved or deleted"})
			}
		}
		json.NewEncoder(w).Encode(map[string]any{"rejections": rej})
	})
	m.HandleFunc("POST /internal/v1/git/post-receive", func(w http.ResponseWriter, r *http.Request) {
		if !internal(w, r) {
			return
		}
		var b pushBody
		json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.post = append(f.post, b)
		f.mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	})
	srv := httptest.NewServer(m)
	t.Cleanup(srv.Close)
	return srv
}
