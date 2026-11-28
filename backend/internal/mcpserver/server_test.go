package mcpserver

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
)

const wantChallenge = `Bearer resource_metadata="https://www.katalog.acmealias.org/.well-known/oauth-protected-resource/mcp", scope="katalog"`

const initializeBody = `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"raw","version":"1"}}}`

// rawPost posts a JSON-RPC body to /mcp; token "" sends no Authorization. hdr adds headers as key, value pairs.
func rawPost(t *testing.T, url, token, body string, hdr ...string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, url+"/mcp", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	for i := 0; i+1 < len(hdr); i += 2 {
		req.Header.Set(hdr[i], hdr[i+1])
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func TestNewRequiresURLs(t *testing.T) {
	for _, o := range []Options{{}, {PublicURL: testPublicURL}, {APIURL: "http://api:8080"}} {
		if _, err := New(o); err == nil {
			t.Errorf("New(%+v): want error", o)
		}
	}
}

func TestNoToken(t *testing.T) {
	fake, _ := newFake(t)
	s := newMCP(t, fake)
	resp, _ := rawPost(t, s.URL, "", initializeBody)
	if resp.StatusCode != http.StatusUnauthorized || resp.Header.Get("WWW-Authenticate") != wantChallenge {
		t.Fatalf("status %d, WWW-Authenticate %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
	if fake.checks() != 0 || len(fake.requests()) != 0 {
		t.Fatalf("api called: %d token checks, %v", fake.checks(), fake.requests())
	}
}

func TestTokenRefused(t *testing.T) {
	fake, _ := newFake(t)
	s := newMCP(t, fake)
	for _, c := range []struct {
		token  string
		status int
	}{
		{"unknown", http.StatusUnauthorized},
		{testAPIToken, http.StatusUnauthorized}, // audience: issued for /api
		{testGitPAT, http.StatusForbidden},      // scope: git:write only
	} {
		resp, _ := rawPost(t, s.URL, c.token, initializeBody)
		if resp.StatusCode != c.status || resp.Header.Get("WWW-Authenticate") != wantChallenge {
			t.Errorf("%s: status %d, WWW-Authenticate %q", c.token, resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
		}
	}
}

func TestAPIDownIsNot401(t *testing.T) {
	fake, srv := newFake(t)
	s := newMCP(t, fake)
	srv.Close()
	resp, body := rawPost(t, s.URL, testToken, initializeBody)
	if resp.StatusCode/100 != 5 || resp.Header.Get("WWW-Authenticate") != "" {
		t.Fatalf("status %d, WWW-Authenticate %q", resp.StatusCode, resp.Header.Get("WWW-Authenticate"))
	}
	if !strings.Contains(body, "token check unavailable") || strings.Contains(body, srv.URL) {
		t.Fatalf("body %q", body)
	}
}

func TestOnlyPOSTAtMCP(t *testing.T) {
	fake, _ := newFake(t)
	s := newMCP(t, fake)
	for path, want := range map[string]int{"/mcp": http.StatusMethodNotAllowed, "/mcp/": http.StatusNotFound} {
		req, _ := http.NewRequest(http.MethodGet, s.URL+path, nil)
		req.Header.Set("Authorization", "Bearer "+testToken)
		req.Header.Set("Accept", "text/event-stream")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != want {
			t.Errorf("GET %s: status %d, want %d", path, resp.StatusCode, want)
		}
	}
}

func TestEarlierRevisionWithoutSession(t *testing.T) {
	fake, _ := newFake(t)
	s := newMCP(t, fake)
	resp, body := rawPost(t, s.URL, testToken, initializeBody)
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("initialize: status %d, session %q, body %s", resp.StatusCode, resp.Header.Get("Mcp-Session-Id"), body)
	}
	var init struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			Instructions    string `json:"instructions"`
			ServerInfo      struct{ Name, Version string }
		}
	}
	if err := json.Unmarshal([]byte(body), &init); err != nil {
		t.Fatal(err)
	}
	r := init.Result
	if r.ProtocolVersion != "2025-06-18" || r.Instructions != instructions || r.ServerInfo.Name != "katalog" || r.ServerInfo.Version == "" {
		t.Fatalf("initialize result %+v", r)
	}

	resp, body = rawPost(t, s.URL, testToken, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, "MCP-Protocol-Version", "2025-06-18")
	var list struct {
		Result struct{ Tools []struct{ Name string } }
	}
	_ = json.Unmarshal([]byte(body), &list)
	if resp.StatusCode != http.StatusOK || len(list.Result.Tools) != 19 {
		t.Fatalf("tools/list: status %d, body %s", resp.StatusCode, body)
	}
}

func TestDiscoverCurrentRevision(t *testing.T) {
	fake, _ := newFake(t)
	s := newMCP(t, fake)
	resp, body := rawPost(t, s.URL, testToken,
		`{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{`+
			`"io.modelcontextprotocol/protocolVersion":"2026-07-28",`+
			`"io.modelcontextprotocol/clientInfo":{"name":"raw","version":"1"},`+
			`"io.modelcontextprotocol/clientCapabilities":{}}}}`,
		"MCP-Protocol-Version", "2026-07-28", "Mcp-Method", "server/discover")
	if resp.StatusCode != http.StatusOK || resp.Header.Get("Mcp-Session-Id") != "" {
		t.Fatalf("status %d, session %q, body %s", resp.StatusCode, resp.Header.Get("Mcp-Session-Id"), body)
	}
	var d struct {
		Result struct {
			SupportedVersions []string `json:"supportedVersions"`
			Capabilities      map[string]any
			Instructions      string `json:"instructions"`
		}
	}
	if err := json.Unmarshal([]byte(body), &d); err != nil {
		t.Fatal(err)
	}
	r := d.Result
	if r.Capabilities["tools"] == nil || r.Capabilities["prompts"] == nil || r.Instructions != instructions ||
		len(r.SupportedVersions) == 0 || r.SupportedVersions[0] != "2026-07-28" {
		t.Fatalf("discover result %s", body)
	}
}
