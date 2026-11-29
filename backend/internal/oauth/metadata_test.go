package oauth

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
)

func metaGet(t *testing.T, h http.Handler, method string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(method, "/x", nil))
	var m map[string]any
	if w.Body.Len() > 0 {
		if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
			t.Fatal(err)
		}
	}
	return w, m
}

func TestASMetadata(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	w, m := metaGet(t, cors(s.ASMetadata()), http.MethodGet)
	const base = "https://www.katalog.test"
	for k, want := range map[string]any{
		"issuer":                                         base,
		"authorization_endpoint":                         base + "/oauth/authorize",
		"token_endpoint":                                 base + "/oauth/token",
		"device_authorization_endpoint":                  base + "/oauth/device_authorization",
		"registration_endpoint":                          base + "/oauth/register",
		"revocation_endpoint":                            base + "/oauth/revoke",
		"client_id_metadata_document_supported":          true,
		"authorization_response_iss_parameter_supported": true,
	} {
		if m[k] != want {
			t.Errorf("%s = %v, want %v", k, m[k], want)
		}
	}
	for k, want := range map[string][]any{
		"scopes_supported":                           {"katalog", "git:read", "git:write"},
		"code_challenge_methods_supported":           {"S256"},
		"grant_types_supported":                      {"authorization_code", "refresh_token", "urn:ietf:params:oauth:grant-type:device_code"},
		"token_endpoint_auth_methods_supported":      {"none"},
		"revocation_endpoint_auth_methods_supported": {"none"},
		"response_types_supported":                   {"code"},
		"response_modes_supported":                   {"query"},
	} {
		if !reflect.DeepEqual(m[k], any(want)) {
			t.Errorf("%s = %v, want %v", k, m[k], want)
		}
	}
	if w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Error("missing CORS on GET")
	}
}

func TestResourceMetadata(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	for _, c := range []struct {
		resource, suffix string
		scopes           []string
	}{
		{s.resourceMCP(), "MCP server", []string{"katalog"}},
		{s.resourceAPI(), "API", []string{"katalog", "git:read", "git:write"}},
	} {
		_, m := metaGet(t, s.ResourceMetadata(c.resource, c.scopes, c.suffix), http.MethodGet)
		if m["resource"] != c.resource || m["resource_name"] != "Katalog "+c.suffix ||
			!reflect.DeepEqual(m["authorization_servers"], []any{"https://www.katalog.test"}) ||
			!reflect.DeepEqual(m["bearer_methods_supported"], []any{"header"}) {
			t.Errorf("%s: %v", c.resource, m)
		}
		if len(m["scopes_supported"].([]any)) != len(c.scopes) {
			t.Errorf("%s scopes: %v", c.resource, m["scopes_supported"])
		}
	}
}

func TestCORSPreflight(t *testing.T) {
	t.Parallel()
	called := false
	h := cors(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
	w, _ := metaGet(t, h, http.MethodOptions)
	if w.Code != http.StatusNoContent || called {
		t.Errorf("code %d, handler called %v", w.Code, called)
	}
	hd := w.Header()
	if hd.Get("Access-Control-Allow-Origin") != "*" || hd.Get("Access-Control-Allow-Methods") == "" ||
		hd.Get("Access-Control-Allow-Headers") != "Authorization, Content-Type, MCP-Protocol-Version" {
		t.Errorf("headers: %v", hd)
	}
	if _, ok := hd["Access-Control-Allow-Credentials"]; ok {
		t.Error("Allow-Credentials must be absent")
	}
}
