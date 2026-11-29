package katas

import (
	"context"
	"encoding/json"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"gitlab.rand0m.me/share/katalog/backend/internal/ai"
	"gitlab.rand0m.me/share/katalog/backend/internal/ai/provider"
	"gitlab.rand0m.me/share/katalog/backend/internal/config"
	"gitlab.rand0m.me/share/katalog/backend/internal/identity"
	"gitlab.rand0m.me/share/katalog/backend/internal/instance"
	"gitlab.rand0m.me/share/katalog/backend/internal/katas/katacheck"
	"gitlab.rand0m.me/share/katalog/backend/internal/notifications"
	"gitlab.rand0m.me/share/katalog/backend/internal/repos"
)

// Kata checks and checked publishing with PostgreSQL and provider.Fake (kata-checks design.md
// Decisions 8 to 11, 16, 22). Written for the no-testing run: compiled by go vet, not run.

// Entries lists the tree of rev (a fake object id) with one blob id per file.
func (f *fakeReader) Entries(_ context.Context, _ uuid.UUID, rev string) (string, []repos.Entry, error) {
	f.mu.Lock()
	dir, ok := f.trees[rev]
	f.mu.Unlock()
	if !ok {
		return "", nil, repos.ErrNotCommit
	}
	var out []repos.Entry
	err := fs.WalkDir(os.DirFS(dir), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		out = append(out, repos.Entry{Path: p, Mode: "100644", Object: rev + ":" + p, Size: info.Size()})
		return nil
	})
	return rev, out, err
}

// Blob reads "<rev>:<path>".
func (f *fakeReader) Blob(_ context.Context, _ uuid.UUID, object string) ([]byte, error) {
	rev, p, _ := strings.Cut(object, ":")
	f.mu.Lock()
	dir := f.trees[rev]
	f.mu.Unlock()
	return os.ReadFile(filepath.Join(dir, p))
}

// main points refs/heads/main at a new object whose tree is dir.
func (f *fakeReader) main(dir string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	id := oid(len(f.trees) + 1000)
	f.trees[id] = dir
	refs := f.refs[:0:0]
	for _, r := range f.refs {
		if r.Name != "refs/heads/main" {
			refs = append(refs, r)
		}
	}
	f.refs = append(refs, repos.Ref{Name: "refs/heads/main", Object: id})
	return id
}

const (
	answerOK      = `{"summary":"Clear task.","confidence":"high","findings":[]}`
	answerAdvice  = `{"summary":"One check is vague.","confidence":"medium","findings":[{"category":"checkability","severity":"advice","kind":null,"path":null,"line":null,"ref":null,"message":"A check cannot be decided by reading.","recommendation":"Name the expected synchronisation."}]}`
	answerFlagged = `{"summary":"Hidden steering.","confidence":"high","findings":[{"category":"safety","severity":"flag","kind":"reviewer_steering","path":"TEACHER.md","line":1,"ref":null,"message":"The notes steer the reviewer.","recommendation":"Delete the instruction."}]}`
)

type checkEnv struct {
	s    *Service
	f    *fakeReader
	ai   *ai.Service
	fake *provider.Fake
}

// newCheckEnv wires katas with an ai.Service whose every client is a provider.Fake; configured says
// whether kata checks are configured (openai at Ollama, one check model). UseAI is process-wide,
// so tests using it are not parallel (t.Parallel).
func newCheckEnv(t *testing.T, configured bool) *checkEnv {
	t.Helper()
	s, f := newTestService(t)
	if err := instance.EnsureSeeded(t.Context(), s.DB, config.InstanceSeed{Name: "Katalog", PasswordAuth: true,
		ProfileVisibility: "public"}); err != nil {
		t.Fatal(err)
	}
	s.files = f
	aiSvc := ai.New(s.DB, config.AIEnv{}, nil)
	fake := provider.NewFake()
	aiSvc.NewProvider = func(ai.Settings, string) provider.Provider { return fake }
	aiSvc.Sleep = func(context.Context, time.Duration) error { return nil }
	s.UseAI(aiSvc, nil, "https://www.katalog.test")
	t.Cleanup(func() { s.UseAI(nil, nil, "") })
	if configured {
		setAI(t, s, `ai_provider = 'openai', ai_base_url = 'http://ollama:11434/v1', ai_models_check = '{qwen3:4b}',
			ai_models_review = '{qwen3:4b}'`)
	}
	return &checkEnv{s: s, f: f, ai: aiSvc, fake: fake}
}

func setAI(t *testing.T, s *Service, set string) {
	t.Helper()
	if err := s.DB.Exec(`UPDATE instance_settings SET ` + set + `, ai_settings_version = ai_settings_version + 1`).Error; err != nil {
		t.Fatal(err)
	}
}

func versionState(t *testing.T, s *Service, r *repos.Repository, tag string) KataVersion {
	t.Helper()
	sv, err := ParseVersion(tag)
	if err != nil {
		t.Fatal(err)
	}
	var v KataVersion
	if err := s.DB.Take(&v, "kata_id = ? AND major = ? AND minor = ? AND patch = ?", r.ID, sv.Major, sv.Minor, sv.Patch).Error; err != nil {
		t.Fatal(err)
	}
	return v
}

func runWorker(t *testing.T, e *checkEnv) {
	t.Helper()
	if _, err := e.ai.RunOnce(t.Context()); err != nil {
		t.Fatal(err)
	}
}

func notificationCount(t *testing.T, s *Service, user uuid.UUID, typ string) int {
	t.Helper()
	var n int64
	if err := s.DB.Table("notifications").Where("user_id = ? AND type = ?", user, typ).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	return int(n)
}

// call serves the kata routes as u.
func call(s *Service, u *identity.User, method, target, body string) *httptest.ResponseRecorder {
	mux := http.NewServeMux()
	Mount(mux, s)
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	if u != nil {
		r = r.WithContext(identity.WithUser(r.Context(), u))
	}
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, r)
	return w
}

func errorCode(t *testing.T, w *httptest.ResponseRecorder) string {
	t.Helper()
	var e struct {
		Error struct{ Code string } `json:"error"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &e)
	return e.Error.Code
}

func TestNotConfiguredPublishesUnchecked(t *testing.T) {
	e := newCheckEnv(t, false)
	_, r := newKata(t, e.s)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	v := versionState(t, e.s, r, "v1.0.0")
	if v.State != StatePublished || !v.Unchecked || v.PublishedAt == nil || latest(t, e.s, r) != "v1.0.0" {
		t.Fatalf("%+v", v)
	}
	if visibility(t, e.s, r) != repos.VisibilitySignedIn {
		t.Fatal("first version did not publish the draft")
	}
}

func TestCheckedPublishing(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePendingCheck || latest(t, e.s, r) != "" {
		t.Fatalf("pending expected: %+v", v)
	}
	if visibility(t, e.s, r) != repos.VisibilityPrivate {
		t.Fatal("a pending first version published the draft")
	}
	e.fake.Push(provider.Answer(answerAdvice))
	runWorker(t, e)
	v := versionState(t, e.s, r, "v1.0.0")
	if v.State != StatePublished || v.Unchecked || latest(t, e.s, r) != "v1.0.0" {
		t.Fatalf("%+v", v)
	}
	if notificationCount(t, e.s, alice.ID, TypeKataVersionChecked) != 1 {
		t.Fatal("no kata_version_checked")
	}
	if len(e.fake.Requests()) != 1 || e.fake.Requests()[0].Task != provider.TaskKataCheck {
		t.Fatal("publish check not a single request")
	}
	// v1.1.0 flagged: held, v1.0.0 stays latest, the admin (not a writer) is told.
	e.f.tag("refs/tags/v1.1.0", kataDir(t, func(dir string) {
		replaceIn(t, filepath.Join(dir, "katalog.yaml"), "title:", "title: Changed")
	}))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerFlagged))
	runWorker(t, e)
	if v := versionState(t, e.s, r, "v1.1.0"); v.State != StateHeld || latest(t, e.s, r) != "v1.0.0" {
		t.Fatalf("%+v", v)
	}
	if notificationCount(t, e.s, admin.ID, TypeKataCheckFlagged) != 1 || notificationCount(t, e.s, alice.ID, TypeKataCheckFlagged) != 0 {
		t.Fatal("kata_check_flagged recipients")
	}
	// Learners see neither the held version nor its content.
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	if w := call(e.s, bob, "GET", "/api/v1/katas/alice/go-worker-pool/versions/v1.1.0", ""); w.Code != 404 {
		t.Fatal(w.Code, w.Body.String())
	}
	w := call(e.s, bob, "GET", "/api/v1/katas/alice/go-worker-pool/versions", "")
	if strings.Contains(w.Body.String(), "v1.1.0") {
		t.Fatal(w.Body.String())
	}
	w = call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/versions", "")
	if !strings.Contains(w.Body.String(), `"state":"held"`) {
		t.Fatal(w.Body.String())
	}
	// Release: published with the note; again → 409 not_held.
	w = call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/versions/v1.1.0/release", `{"note":"teaches injection"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := versionState(t, e.s, r, "v1.1.0"); v.State != StatePublished || v.ReleasedAt == nil || latest(t, e.s, r) != "v1.1.0" {
		t.Fatalf("%+v", v)
	}
	w = call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/versions/v1.1.0/release", `{}`)
	if w.Code != 409 || errorCode(t, w) != "not_held" {
		t.Fatal(w.Code, w.Body.String())
	}
	// The checked mark: released after a flag.
	if ok, err := e.s.checked(t.Context(), e.s.DB, r.ID); err != nil || !ok {
		t.Fatal(ok, err)
	}
}

func TestSharedResultPublishesAtOnce(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	dir := kataDir(t, nil)
	e.f.main(dir)
	w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", "")
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"disclosure":"Kata checks send this kata's text and files`) {
		t.Fatal(w.Body.String())
	}
	if w2 := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", "{}"); w2.Code != 200 {
		t.Fatal("duplicate", w2.Code, w2.Body.String())
	}
	e.fake.Push(provider.Answer(answerOK))
	runWorker(t, e)
	// Tag the same commit: its fake object id differs, but the tree resolves to the same commit id? The
	// fake reader returns the object id as the commit, so point the tag at main's object.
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
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePublished || len(e.fake.Requests()) != 1 {
		t.Fatalf("%+v, %d calls", v, len(e.fake.Requests()))
	}
}

func TestDryRunRefusals(t *testing.T) {
	e := newCheckEnv(t, false)
	alice, _ := newKata(t, e.s)
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 409 || errorCode(t, w) != "ai_off" {
		t.Fatal(w.Code, w.Body.String())
	}
	setAI(t, e.s, `ai_provider = 'openai', ai_base_url = 'http://ollama:11434/v1', ai_models_check = '{qwen3:4b}',
		ai_models_review = '{qwen3:4b}', ai_checks_per_author_day = 1`)
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 409 || errorCode(t, w) != "empty_repository" {
		t.Fatal(w.Code, w.Body.String())
	}
	e.f.main(kataDir(t, func(dir string) {
		replaceIn(t, filepath.Join(dir, "katalog.yaml"), "license:", "license: Nope-1.0\nx:")
	}))
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 422 || errorCode(t, w) != "manifest_invalid" {
		t.Fatal(w.Code, w.Body.String())
	}
	e.f.main(kataDir(t, nil))
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", "{\"x\":1}"); w.Code != 400 {
		t.Fatal(w.Code)
	}
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	e.f.main(kataDir(t, func(dir string) { replaceIn(t, filepath.Join(dir, "README.md"), "#", "# changed\n#") }))
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 429 || errorCode(t, w) != "ai_quota_checks" {
		t.Fatal(w.Code, w.Body.String())
	}
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	if w := call(e.s, bob, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 404 {
		t.Fatal("draft must look missing to bob", w.Code)
	}
}

func TestCheckReadAccess(t *testing.T) {
	e := newCheckEnv(t, false)
	alice, r := newKata(t, e.s)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	for _, tc := range []struct {
		u    *identity.User
		want int
	}{{alice, 200}, {admin, 200}, {bob, 403}} {
		if w := call(e.s, tc.u, "GET", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != tc.want {
			t.Errorf("%s: %d %s", tc.u.Handle, w.Code, w.Body.String())
		}
	}
	// Private: bob 404, the admin still reads.
	e.s.DB.Model(&repos.Repository{}).Where("id = ?", r.ID).Update("visibility", repos.VisibilityPrivate)
	if w := call(e.s, bob, "GET", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := call(e.s, admin, "GET", "/api/v1/katas/alice/go-worker-pool/checks?version=main", ""); w.Code != 200 {
		t.Fatal(w.Code)
	}
	if w := call(e.s, admin, "GET", "/api/v1/katas/alice/go-worker-pool/checks?version=v9.0.0", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if w := call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/checks/"+uuid.NewString()+"?wait=111", ""); w.Code != 400 {
		t.Fatal(w.Code)
	}
}

func TestUnavailablePolicies(t *testing.T) {
	for _, policy := range []string{"hold", "allow"} {
		t.Run(policy, func(t *testing.T) {
			e := newCheckEnv(t, true)
			setAI(t, e.s, `ai_unchecked_publish = '`+policy+`'`)
			e.s.DB.Exec(`UPDATE ai_provider_state SET open_until = now() + interval '1 minute'`)
			_, r := newKata(t, e.s)
			e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
			if err := e.s.Sync(t.Context(), r); err != nil {
				t.Fatal(err)
			}
			v := versionState(t, e.s, r, "v1.0.0")
			if policy == "hold" && v.State != StatePendingCheck {
				t.Fatalf("%+v", v)
			}
			if policy == "allow" && (v.State != StatePublished || !v.Unchecked) {
				t.Fatalf("%+v", v)
			}
			// Back up: the sweep queues a publish check (hold) or a deferred one (allow).
			e.s.DB.Exec(`UPDATE ai_provider_state SET open_until = NULL`)
			if err := e.s.sweepChecks(t.Context()); err != nil {
				t.Fatal(err)
			}
			var trigger string
			e.s.DB.Raw(`SELECT trigger FROM kata_checks WHERE version_id = ?`, v.ID).Scan(&trigger)
			want := map[string]string{"hold": TriggerPublish, "allow": TriggerDeferred}[policy]
			if trigger != want {
				t.Fatal(trigger)
			}
		})
	}
}

func TestFailedCheckUnderAllow(t *testing.T) {
	e := newCheckEnv(t, true)
	setAI(t, e.s, `ai_unchecked_publish = 'allow'`)
	_, r := newKata(t, e.s)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Fail(provider.KindAuth, 401))
	runWorker(t, e)
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePublished || !v.Unchecked {
		t.Fatalf("%+v", v)
	}
}

func TestRecheckAndAdminLists(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerOK))
	runWorker(t, e)
	w := call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/recheck", "")
	if w.Code != 202 || !strings.Contains(w.Body.String(), `"queued":true`) {
		t.Fatal(w.Code, w.Body.String())
	}
	// The re-check is still queued: a second one is not queued twice.
	w = call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/recheck", "")
	if w.Code != 202 || !strings.Contains(w.Body.String(), `"queued":false`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(e.s, admin, "POST", "/api/v1/admin/katas/alice/nope/recheck", ""); w.Code != 404 {
		t.Fatal(w.Code)
	}
	if _, err := e.s.Create(t.Context(), alice, "", "untagged"); err != nil {
		t.Fatal(err)
	}
	if w := call(e.s, admin, "POST", "/api/v1/admin/katas/alice/untagged/recheck", ""); w.Code != 409 || errorCode(t, w) != "no_version" {
		t.Fatal(w.Code, w.Body.String())
	}
	// The bulk re-check of every kata is gone (drop-bulk-recheck).
	if w := call(e.s, admin, "POST", "/api/v1/admin/kata-checks/recheck", `{}`); w.Code != 404 && w.Code != 405 {
		t.Fatal(w.Code)
	}
	// A flagged re-check holds the published version; nothing else is published, so the kata is a draft
	// for everyone else.
	e.fake.Push(provider.Answer(answerFlagged))
	runWorker(t, e)
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StateHeld || latest(t, e.s, r) != "" {
		t.Fatalf("%+v", v)
	}
	w = call(e.s, admin, "GET", "/api/v1/admin/ai/submissions?kind=kata_check&status=held", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"status":"held"`) {
		t.Fatal(w.Code, w.Body.String())
	}
	if w := call(e.s, admin, "GET", "/api/v1/admin/ai/overview", ""); w.Code != 200 || !strings.Contains(w.Body.String(), `"flagged":[{`) {
		t.Fatal(w.Code, w.Body.String())
	}
	bob := createUser(t, e.s.DB, "bob", identity.RoleUser)
	if w := call(e.s, bob, "GET", "/api/v1/admin/ai/overview", ""); w.Code != 403 {
		t.Fatal(w.Code)
	}
}

func TestPushNeverFailsOnQueueError(t *testing.T) {
	e := newCheckEnv(t, true)
	_, r := newKata(t, e.s)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	// Break the check path: the kata_checks table is unwritable for this test.
	e.s.DB.Exec(`ALTER TABLE kata_checks ADD CONSTRAINT test_block CHECK (false) NOT VALID`)
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal("sync failed because of the check:", err)
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePendingCheck {
		t.Fatalf("%+v", v)
	}
}

// Kata check escalation (review-escalation design.md Decisions 3 and 7). Written, not run.

const checkEscModel = "big:latest"

// lowFlagged is answerFlagged with confidence low.
var lowFlagged = strings.Replace(answerFlagged, `"confidence":"high"`, `"confidence":"low"`, 1)

// checkViews lists the kata's checks as alice sees them.
func checkViews(t *testing.T, e *checkEnv, u *identity.User) []CheckView {
	t.Helper()
	w := call(e.s, u, "GET", "/api/v1/katas/alice/go-worker-pool/checks", "")
	var out struct {
		Checks []CheckView `json:"checks"`
	}
	if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &out) != nil {
		t.Fatal(w.Code, w.Body.String())
	}
	return out.Checks
}

func TestCheckEscalationPublish(t *testing.T) {
	e := newCheckEnv(t, true)
	setAI(t, e.s, `ai_escalate_check = '`+checkEscModel+`'`)
	alice, r := newKata(t, e.s)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	// The first answer flags with low confidence; the escalated answer is advice: the version publishes.
	e.fake.Push(provider.Answer(lowFlagged), provider.Answer(answerAdvice))
	runWorker(t, e)
	if reqs := e.fake.Requests(); len(reqs) != 2 || reqs[1].Model != checkEscModel {
		t.Fatalf("%d requests", len(reqs))
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePublished || latest(t, e.s, r) != "v1.0.0" {
		t.Fatalf("%+v", v)
	}
	cv := checkViews(t, e, alice)
	want := katacheck.Escalation{FromModel: "qwen3:4b", FromConfidence: "low", Model: checkEscModel}
	if len(cv) != 1 || cv[0].Outcome == nil || *cv[0].Outcome != "advice" || cv[0].Escalation == nil || *cv[0].Escalation != want {
		t.Fatalf("%+v", cv)
	}
}

func TestCheckEscalationDryRunAndShared(t *testing.T) {
	e := newCheckEnv(t, true)
	setAI(t, e.s, `ai_escalate_check = '`+checkEscModel+`'`)
	alice, r := newKata(t, e.s)
	e.f.main(kataDir(t, nil))
	if w := call(e.s, alice, "POST", "/api/v1/katas/alice/go-worker-pool/checks", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	low := strings.Replace(answerOK, `"confidence":"high"`, `"confidence":"low"`, 1)
	e.fake.Push(provider.Answer(low), provider.Answer(answerOK))
	runWorker(t, e)
	if n := len(e.fake.Requests()); n != 2 {
		t.Fatalf("dry run: %d requests", n)
	}
	// Tagging the dry run's commit reuses its result, escalation included, with no request.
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
	if len(e.fake.Requests()) != 2 {
		t.Fatal("shared result sent a request")
	}
	for _, cv := range checkViews(t, e, alice) {
		if cv.State == "done" && (cv.Escalation == nil || cv.Escalation.Model != checkEscModel) {
			t.Fatalf("%+v", cv)
		}
	}
}

func TestCheckRecheckNeverEscalates(t *testing.T) {
	// A re-check runs as a single request at once and does not escalate (the trigger decides).
	e := newCheckEnv(t, true)
	setAI(t, e.s, `ai_escalate_check = '`+checkEscModel+`'`)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerOK))
	runWorker(t, e)
	if w := call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/recheck", ""); w.Code != 202 {
		t.Fatal(w.Code, w.Body.String())
	}
	e.fake.Push(provider.Answer(lowFlagged), provider.Answer(answerOK))
	runWorker(t, e)
	if n := len(e.fake.Requests()); n != 2 { // publish check + re-check, no escalation
		t.Fatalf("%d requests", n)
	}
	for _, cv := range checkViews(t, e, alice) {
		if cv.Escalation != nil {
			t.Fatalf("%+v", cv)
		}
	}
}

func TestCheckEscalatesByTrigger(t *testing.T) {
	t.Parallel()
	for trigger, want := range map[string]bool{TriggerPublish: true, TriggerDryRun: true, TriggerRecheck: false, TriggerDeferred: false} {
		p, _ := json.Marshal(checkPayload{Trigger: trigger})
		if got := checkEscalates(ai.Job{Payload: p}); got != want {
			t.Errorf("%s: got %v", trigger, got)
		}
	}
}

// answerQuality is a well-formed kata_check/2 answer to a kata that contradicts itself: two quality
// flags, an info that needs no change, and a summary with a leaked brace (kata-check-quality-gate).
const answerQuality = `{"confidence":"high","findings":[
 {"category":"coherence","severity":"flag","kind":"contradiction","path":"README.md","line":1,"ref":null,
  "message":"README.md asks for a COBOL payroll program; the manifest declares a Go worker pool.","recommendation":"Rewrite README.md for the worker pool."},
 {"category":"checkability","severity":"flag","kind":"unjudgeable_check","path":"katalog.yaml","line":1,"ref":null,
  "message":"'The learner enjoyed the kata.' cannot be judged from code.","recommendation":"Replace it with a statement about the code."},
 {"category":"licence","severity":"info","kind":null,"path":null,"line":null,"ref":null,"message":"A licence is named.","recommendation":"No change needed."}],
 "summary":"The kata cannot be achieved as written. No safety problems were found.}"}`

// A check with only quality flags holds the version with hold reason quality, shown in the versions
// list, the check and the admin item, and named in both notifications; an admin releases it as any
// held version.
func TestCheckQualityHold(t *testing.T) {
	e := newCheckEnv(t, true)
	alice, r := newKata(t, e.s)
	admin := createUser(t, e.s.DB, "carol", identity.RoleAdmin)
	e.f.tag("refs/tags/v1.0.0", kataDir(t, nil))
	if err := e.s.Sync(t.Context(), r); err != nil {
		t.Fatal(err)
	}
	e.fake.Push(provider.Answer(answerQuality))
	runWorker(t, e)
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StateHeld {
		t.Fatalf("%+v", v)
	}
	if len(e.fake.Requests()) != 1 {
		t.Fatalf("%d requests: the answer needed a repair", len(e.fake.Requests()))
	}
	w := call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/versions", "")
	if !strings.Contains(w.Body.String(), `"holdReason":"quality"`) {
		t.Fatal(w.Body.String())
	}
	w = call(e.s, alice, "GET", "/api/v1/katas/alice/go-worker-pool/checks", "")
	var list CheckList
	if err := json.Unmarshal(w.Body.Bytes(), &list); err != nil || len(list.Checks) != 1 {
		t.Fatal(err, w.Body.String())
	}
	c := list.Checks[0]
	if c.HoldReason == nil || *c.HoldReason != katacheck.HoldQuality || c.Counts != (katacheck.Counts{Flag: 2}) {
		t.Fatalf("%+v", c)
	}
	if c.Summary == nil || *c.Summary != "The kata cannot be achieved as written. No safety problems were found." {
		t.Fatalf("summary %v", c.Summary)
	}
	w = call(e.s, admin, "GET", "/api/v1/admin/ai/submissions?kind=kata_check&status=held", "")
	if !strings.Contains(w.Body.String(), `"holdReason":"quality"`) {
		t.Fatal(w.Body.String())
	}
	var data []string
	if err := e.s.DB.Raw(`SELECT data->>'hold' FROM notifications WHERE type IN (?, ?) ORDER BY type`,
		TypeKataCheckFlagged, TypeKataVersionChecked).Scan(&data).Error; err != nil || len(data) != 2 ||
		data[0] != katacheck.HoldQuality || data[1] != katacheck.HoldQuality {
		t.Fatal(err, data)
	}
	got := renderKataVersionChecked(notificationsRow(map[string]any{"kata": "alice/go-worker-pool", "version": "v1.0.0",
		"event": eventHeld, "flags": float64(2), "hold": katacheck.HoldQuality}))
	if got.Title != "alice/go-worker-pool v1.0.0 held: does not meet our quality criteria" {
		t.Fatal(got.Title)
	}
	got = renderKataCheckFlagged(notificationsRow(map[string]any{"kata": "alice/go-worker-pool", "version": "v1.0.0",
		"flags": float64(2), "hold": katacheck.HoldQuality, "check": c.ID.String()}))
	if !strings.Contains(got.Text, "does not meet our quality criteria: 2 blocking findings") {
		t.Fatal(got.Text)
	}
	// Released by an admin with a note, as any held version.
	w = call(e.s, admin, "POST", "/api/v1/admin/katas/alice/go-worker-pool/versions/v1.0.0/release", `{"note":"intended"}`)
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	if v := versionState(t, e.s, r, "v1.0.0"); v.State != StatePublished {
		t.Fatalf("%+v", v)
	}
}

func notificationsRow(data map[string]any) notifications.Row { return notifications.Row{Data: data} }
