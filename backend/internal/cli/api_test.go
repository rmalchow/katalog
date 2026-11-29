package cli

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func apiErr(t *testing.T, err error, code string, exit, status int) {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Code != code || e.Exit != exit || e.Status != status {
		t.Fatalf("got %#v, want code %s exit %d status %d", err, code, exit, status)
	}
}

func TestAPIClient(t *testing.T) {
	t.Parallel()
	var auths []string
	var handler http.HandlerFunc
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auths = append(auths, r.Header.Get("Authorization"))
		handler(w, r)
	}))
	defer srv.Close()
	bg := context.Background()
	tok := func(_ context.Context, force bool) (string, error) {
		if force {
			return "forced", nil
		}
		return "t1", nil
	}
	reset := func(h http.HandlerFunc) { auths, handler = nil, h }
	ok := func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"a":1}`))
	}
	envelope := func(status int, code string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			w.Write([]byte(`{"error":{"code":"` + code + `","message":"boom"}}`))
		}
	}

	reset(ok)
	var out struct{ A int }
	c := &apiClient{base: srv.URL, http: srv.Client(), token: tok}
	if err := c.do(bg, "GET", "/x", nil, nil, &out); err != nil || out.A != 1 || auths[0] != "Bearer t1" {
		t.Fatalf("bearer: %v %v %v", err, out, auths)
	}
	var raw json.RawMessage
	if err := c.do(bg, "GET", "/x", nil, nil, &raw); err != nil || string(raw) != `{"a":1}` {
		t.Fatalf("raw: %v %s", err, raw)
	}

	reset(envelope(404, "not_found"))
	apiErr(t, c.do(bg, "GET", "/x", nil, nil, nil), "not_found", 1, 404)

	n := 0
	reset(func(w http.ResponseWriter, r *http.Request) {
		if n++; n == 1 {
			envelope(401, "unauthorized")(w, r)
			return
		}
		ok(w, r)
	})
	if err := c.do(bg, "GET", "/x", nil, nil, nil); err != nil || len(auths) != 2 || auths[1] != "Bearer forced" {
		t.Fatalf("retry: %v %v", err, auths)
	}

	reset(envelope(401, "unauthorized"))
	apiErr(t, c.do(bg, "GET", "/x", nil, nil, nil), "session_expired", 3, 401)
	if len(auths) != 2 {
		t.Fatalf("want exactly one retry, got %v", auths)
	}

	reset(envelope(503, "git_unavailable"))
	apiErr(t, c.do(bg, "GET", "/x", nil, nil, nil), "git_unavailable", 4, 503)

	reset(func(w http.ResponseWriter, r *http.Request) { http.Error(w, "plain", 502) })
	apiErr(t, c.do(bg, "GET", "/x", nil, nil, nil), "http_502", 4, 502)

	reset(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) })
	apiErr(t, c.do(bg, "GET", "/x", nil, nil, &out), "unreachable", 4, 0)

	// token func error comes back unchanged
	want := loginErr("not_logged_in", "no")
	bad := &apiClient{base: srv.URL, token: func(context.Context, bool) (string, error) { return "", want }}
	if err := bad.do(bg, "GET", "/x", nil, nil, nil); err != error(want) {
		t.Fatalf("token error: %v", err)
	}

	reset(ok)
	anon := &apiClient{base: srv.URL}
	if err := anon.do(bg, "GET", "/x", nil, nil, nil); err != nil || auths[0] != "" {
		t.Fatalf("anonymous: %v %v", err, auths)
	}

	srv.Close()
	apiErr(t, anon.do(bg, "GET", "/x", nil, nil, nil), "unreachable", 4, 0)
}
