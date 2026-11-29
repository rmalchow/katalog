package attempts

import (
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	"gorm.io/gorm"

	"gitlab.rand0m.me/share/katalog/backend/internal/db/dbtest"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas"
	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

type answer struct {
	status int
	code   string
}

// fakeGit is the git binary: PUT creates, DELETE removes, POST …/fetch seeds, POST …/refs answers from refAnswers
// in order (201 once they run out). It records the bodies of fetch and refs calls.
type fakeGit struct {
	mu         sync.Mutex
	fetches    []map[string]string
	refs       []map[string]string
	refAnswers []answer
	trees      map[string][]repos.Entry  // rev → entries, for GET …/tree (platform reviews)
	blobs      map[string][]byte         // object → content, for GET …/blobs/{object}
	logs       map[string][]repos.Commit // "<from>..<to>" → commits, for GET …/log (none when absent)
	treeFails  bool                      // GET …/tree answers 503
	main       string                    // the object of refs/heads/main for GET …/refs; none when ""
}

// setLog serves commits as the history from..to, for every repository.
func (f *fakeGit) setLog(from, to string, commits []repos.Commit) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.logs == nil {
		f.logs = map[string][]repos.Commit{}
	}
	f.logs[from+".."+to] = commits
}

// setTree serves files (path → content) as the tree of rev, for every repository.
func (f *fakeGit) setTree(rev string, files map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.trees == nil {
		f.trees, f.blobs = map[string][]repos.Entry{}, map[string][]byte{}
	}
	var es []repos.Entry
	for p, c := range files {
		sum := sha1.Sum([]byte(p + "\x00" + c))
		id := hex.EncodeToString(sum[:])
		f.blobs[id] = []byte(c)
		es = append(es, repos.Entry{Path: p, Mode: "100644", Object: id, Size: int64(len(c))})
	}
	f.trees[rev] = es
}

func (f *fakeGit) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Method == http.MethodPut {
		w.WriteHeader(http.StatusCreated)
		return
	}
	if r.Method == http.MethodDelete { // repos.Service.Delete removing the storage
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method == http.MethodGet {
		switch parts := strings.Split(r.URL.Path, "/"); {
		case strings.HasSuffix(r.URL.Path, "/log"):
			q := r.URL.Query()
			cs := f.logs[q.Get("from")+".."+q.Get("to")]
			if cs == nil {
				cs = []repos.Commit{}
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"commits": cs, "total": len(cs)})
		case strings.HasSuffix(r.URL.Path, "/refs"):
			refs := []map[string]string{}
			if f.main != "" && strings.HasPrefix("refs/heads/main", r.URL.Query().Get("prefix")) {
				refs = append(refs, map[string]string{"ref": "refs/heads/main", "object": f.main})
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"refs": refs})
		case strings.HasSuffix(r.URL.Path, "/tree") && f.treeFails:
			w.WriteHeader(http.StatusServiceUnavailable)
		case strings.HasSuffix(r.URL.Path, "/tree"):
			rev := r.URL.Query().Get("rev")
			es, ok := f.trees[rev]
			if !ok {
				w.WriteHeader(http.StatusUnprocessableEntity)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"commit": rev, "entries": es})
		case len(parts) > 1 && parts[len(parts)-2] == "blobs":
			b, ok := f.blobs[parts[len(parts)-1]]
			if !ok {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			_, _ = w.Write(b)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
		return
	}
	var body map[string]string
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case strings.HasSuffix(r.URL.Path, "/fetch"):
		f.fetches = append(f.fetches, body)
		w.WriteHeader(http.StatusCreated)
	case strings.HasSuffix(r.URL.Path, "/refs"):
		f.refs = append(f.refs, body)
		a := answer{status: http.StatusCreated}
		if len(f.refAnswers) > 0 {
			a, f.refAnswers = f.refAnswers[0], f.refAnswers[1:]
		}
		w.WriteHeader(a.status)
		fmt.Fprintf(w, `{"error":{"code":%q}}`, a.code)
	default:
		w.WriteHeader(http.StatusTeapot)
	}
}

func (f *fakeGit) answerRefs(as ...answer) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refAnswers = as
}

func (f *fakeGit) lastRef() map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refs[len(f.refs)-1]
}

func newTestService(t *testing.T) (*Service, *fakeGit) {
	t.Helper()
	f := &fakeGit{}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	rs := repos.New(dbtest.New(t), repos.Config{PublicURL: "https://www.katalog.test",
		GitInternalURL: srv.URL, InternalSecret: "0123456789abcdef0123456789abcdef"})
	return New(rs.DB, rs), f
}

func createUser(t *testing.T, gdb *gorm.DB, handle string, role identity.Role) *identity.User {
	t.Helper()
	u := &identity.User{Handle: handle, Role: role, Status: identity.StatusActive}
	if err := gdb.Create(u).Error; err != nil {
		t.Fatal(err)
	}
	return u
}

// publishKata inserts a published kata of owner with version v1.0.0 (commit "1"×40, the example
// kata's manifest: three objectives) as its latest.
func publishKata(t *testing.T, gdb *gorm.DB, owner *identity.User, name string) (*repos.Repository, *katas.KataVersion) {
	t.Helper()
	r := &repos.Repository{OwnerID: &owner.ID, Name: name, Kind: repos.KindKata, Visibility: repos.VisibilitySignedIn}
	if err := gdb.Create(r).Error; err != nil {
		t.Fatal(err)
	}
	k := &katas.Kata{}
	k.ID = r.ID
	if err := gdb.Create(k).Error; err != nil {
		t.Fatal(err)
	}
	return r, addVersion(t, gdb, r, katas.Semver{Major: 1}, strings.Repeat("1", 40), true)
}

// addVersion inserts a version of the example manifest, making it the latest when latest is set.
func addVersion(t *testing.T, gdb *gorm.DB, kata *repos.Repository, sv katas.Semver, commit string, latest bool) *katas.KataVersion {
	t.Helper()
	m, err := manifest.Load(os.DirFS("../../../examples/katas/go-worker-pool"))
	if err != nil {
		t.Fatal(err)
	}
	v := &katas.KataVersion{KataID: kata.ID, Major: sv.Major, Minor: sv.Minor, Patch: sv.Patch,
		CommitSHA: commit, Manifest: *m, LearnerInstructions: "learn"}
	if err := gdb.Create(v).Error; err != nil {
		t.Fatal(err)
	}
	if latest {
		if err := gdb.Model(&katas.Kata{}).Where("id = ?", kata.ID).Update("latest_version_id", v.ID).Error; err != nil {
			t.Fatal(err)
		}
	}
	return v
}
