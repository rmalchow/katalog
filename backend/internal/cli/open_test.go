package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// fakeNavigateAPI answers attempts, questionnaire creation and POST /api/v1/navigate; tabs is the
// number of following tabs it reports.
type fakeNavigateAPI struct {
	*httptest.Server
	mu   sync.Mutex
	tabs int
	navs []map[string]string
}

func newFakeNavigateAPI(t *testing.T, tabs int) *fakeNavigateAPI {
	f := &fakeNavigateAPI{tabs: tabs}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/attempts", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"attempts": []any{map[string]any{"id": "0193d1aa-0000-7000-8000-000000000001", "learner": "bob",
			"name": "go-worker-pool-1", "branch": "main", "kata": map[string]any{"owner": "katalog", "name": "go-worker-pool"},
			"version": "v1.0.0", "status": "started"}}})
	})
	mux.HandleFunc("POST /api/v1/questionnaires", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 201, map[string]any{"id": fqID, "url": "https://k.example/q/" + fqID, "title": "t", "status": "open",
			"questions": []any{}})
	})
	mux.HandleFunc("POST /api/v1/navigate", func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		f.mu.Lock()
		f.navs = append(f.navs, b)
		tabs := f.tabs
		f.mu.Unlock()
		path := "/dashboard"
		switch b["target"] {
		case "attempt":
			path = "/attempts/" + b["id"]
		case "kata":
			path = "/katas/" + b["kata"]
		case "questionnaire":
			path = "/q/" + b["id"]
		}
		writeJSON(w, 200, map[string]any{"url": "https://k.example" + path, "path": path, "label": "Page", "shown": tabs > 0, "tabs": tabs})
	})
	f.Server = httptest.NewServer(mux)
	t.Cleanup(f.Close)
	return f
}

func (f *fakeNavigateAPI) sent() []map[string]string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]map[string]string(nil), f.navs...)
}

func TestOpenAttemptByNameShown(t *testing.T) {
	t.Parallel()
	f := newFakeNavigateAPI(t, 1)
	env := loggedIn(t, f.URL)
	env.Browser = func(string) error { t.Error("browser opened although a tab follows"); return nil }
	stdout, stderr, code := run(t, env, "open", "attempt", "go-worker-pool-1")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if n := f.sent(); len(n) != 1 || n[0]["target"] != "attempt" || n[0]["id"] != "0193d1aa-0000-7000-8000-000000000001" {
		t.Fatalf("navigate %v", n)
	}
	if !strings.Contains(stdout, "Shown in your following tab") {
		t.Errorf("stdout %q", stdout)
	}
}

func TestOpenDashboardNotShownOpensBrowser(t *testing.T) {
	t.Parallel()
	f := newFakeNavigateAPI(t, 0)
	env := loggedIn(t, f.URL)
	opened := ""
	env.Browser = func(u string) error { opened = u; return nil }
	stdout, stderr, code := run(t, env, "open")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if opened != "https://k.example/dashboard" || !strings.Contains(stdout, "https://k.example/dashboard") {
		t.Errorf("opened %q stdout %q", opened, stdout)
	}
	if n := f.sent(); len(n) != 1 || n[0]["target"] != "dashboard" {
		t.Fatalf("navigate %v", n)
	}
}

func TestOpenKataTabPrintOnly(t *testing.T) {
	t.Parallel()
	f := newFakeNavigateAPI(t, 0)
	env := loggedIn(t, f.URL)
	env.Browser = func(string) error { t.Error("browser opened despite --print"); return nil }
	stdout, stderr, code := run(t, env, "open", "kata", "alice/go-worker-pool", "--tab", "reviews", "--print")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if n := f.sent(); len(n) != 1 || n[0]["kata"] != "alice/go-worker-pool" || n[0]["tab"] != "reviews" {
		t.Fatalf("navigate %v", n)
	}
	if !strings.Contains(stdout, "https://k.example/katas/alice/go-worker-pool") {
		t.Errorf("stdout %q", stdout)
	}
}

func TestOpenUsageErrors(t *testing.T) {
	t.Parallel()
	f := newFakeNavigateAPI(t, 0)
	env := loggedIn(t, f.URL)
	for _, args := range [][]string{{"open", "settings"}, {"open", "dashboard", "x"}, {"open", "kata"}, {"open", "attempts", "--tab", "files"},
		{"open", "kata", "alice/x", "--tab", "settings"}} {
		if _, _, code := run(t, env, args...); code != 2 {
			t.Errorf("%v: exit %d, want 2", args, code)
		}
	}
	if n := f.sent(); len(n) != 0 {
		t.Errorf("navigate requests for usage errors: %v", n)
	}
}

func TestQuestionnaireCreateShownInFollowingTab(t *testing.T) {
	t.Parallel()
	f := newFakeNavigateAPI(t, 1)
	env := loggedIn(t, f.URL)
	env.Stdin = strings.NewReader(`{"title":"t"}`)
	env.Browser = func(string) error { t.Error("browser opened although a tab follows"); return nil }
	if _, stderr, code := run(t, env, "questionnaire", "create", "-"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if n := f.sent(); len(n) != 1 || n[0]["target"] != "questionnaire" || n[0]["id"] != fqID {
		t.Fatalf("navigate %v", n)
	}
}
