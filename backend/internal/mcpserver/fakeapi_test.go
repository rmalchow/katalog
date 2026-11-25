package mcpserver

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	testPublicURL = "https://www.katalog.acmealias.org"
	testToken     = "katalog_at_test"     // OAuth token for the MCP resource
	testAPIToken  = "katalog_at_api"      // OAuth token for the api resource
	testGitPAT    = "katalog_pat_gitonly" // PAT with only git:write
)

// apiRequest is one request the fake api received (token checks excluded).
type apiRequest struct {
	Method, Path, Query, Authorization, Body string
}

type answer struct {
	status int
	body   string
}

// fakeAPI is the api as the mcp binary sees it: token descriptions, canned answers, a request log.
type fakeAPI struct {
	srv *httptest.Server

	mu          sync.Mutex
	tokens      map[string]any    // bearer token → description; missing → 401
	answers     map[string]answer // "METHOD /path" → answer; missing → 404 not_found envelope
	reqs        []apiRequest
	tokenChecks int
}

func newFake(t *testing.T) (*fakeAPI, *httptest.Server) {
	t.Helper()
	f := &fakeAPI{
		tokens: map[string]any{
			testToken:    fakeToken("oauth", testPublicURL+"/mcp", "katalog"),
			testAPIToken: fakeToken("oauth", testPublicURL+"/api", "katalog"),
			testGitPAT:   fakeToken("pat", nil, "git:write"),
		},
		answers: map[string]answer{},
	}
	f.srv = httptest.NewServer(http.HandlerFunc(f.serve))
	t.Cleanup(f.srv.Close)
	return f, f.srv
}

func fakeToken(kind string, resource any, scopes ...string) map[string]any {
	return map[string]any{
		"kind": kind, "user": map[string]any{"id": "0193a6f2-0000-7000-8000-000000000001", "handle": "bob"},
		"scopes": scopes, "resource": resource, "clientId": nil, "expiresAt": time.Now().Add(time.Hour),
	}
}

func (f *fakeAPI) serve(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.URL.Path == "/api/v1/auth/token" {
		f.tokenChecks++
		d, ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = io.WriteString(w, `{"error":{"code":"unauthorized","message":"invalid token"}}`)
			return
		}
		_ = json.NewEncoder(w).Encode(d)
		return
	}
	body, _ := io.ReadAll(r.Body)
	f.reqs = append(f.reqs, apiRequest{r.Method, r.URL.Path, r.URL.RawQuery, r.Header.Get("Authorization"), string(body)})
	a, ok := f.answers[r.Method+" "+r.URL.Path]
	if !ok {
		a = answer{http.StatusNotFound, `{"error":{"code":"not_found","message":"no such thing"}}`}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(a.status)
	_, _ = io.WriteString(w, a.body)
}

func (f *fakeAPI) answer(key string, status int, body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.answers[key] = answer{status, body}
}

func (f *fakeAPI) requests() []apiRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]apiRequest(nil), f.reqs...)
}

func (f *fakeAPI) reset() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.reqs = nil
	f.tokenChecks = 0
}

func (f *fakeAPI) checks() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.tokenChecks
}

// newMCP serves New(...) at /mcp, as cmd/mcp mounts it.
func newMCP(t *testing.T, fake *fakeAPI) *httptest.Server {
	t.Helper()
	h, err := New(Options{PublicURL: testPublicURL, APIURL: fake.srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", h)
	s := httptest.NewServer(mux)
	t.Cleanup(s.Close)
	return s
}

type bearer struct{ token string }

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	return http.DefaultTransport.RoundTrip(r)
}

// connect opens an SDK client session to the mcp server at url, sending token on every request.
func connect(t *testing.T, url, token string) *mcp.ClientSession {
	t.Helper()
	c := mcp.NewClient(&mcp.Implementation{Name: "katalog-test", Version: "1"}, nil)
	cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
		Endpoint:   url + "/mcp",
		HTTPClient: &http.Client{Transport: bearer{token}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}
