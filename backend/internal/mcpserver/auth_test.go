package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/auth"
)

const authTestResource = "https://www.katalog.test/mcp"

var authTestNow = time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)

// tokenAPI is a fake api answering GET /api/v1/auth/token from a table keyed by bearer token.
type tokenAPI struct {
	srv    *httptest.Server
	calls  atomic.Int32
	status int // when non-zero, answered instead of the table
	tokens map[string]any
}

func newTokenAPI(t *testing.T) *tokenAPI {
	f := &tokenAPI{tokens: map[string]any{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/auth/token", func(w http.ResponseWriter, r *http.Request) {
		f.calls.Add(1)
		if f.status != 0 {
			w.WriteHeader(f.status)
			return
		}
		d, ok := f.tokens[strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"error":{"code":"unauthorized","message":"bad token"}}`))
			return
		}
		_ = json.NewEncoder(w).Encode(d)
	})
	f.srv = httptest.NewServer(mux)
	t.Cleanup(f.srv.Close)
	return f
}

func tokenJSON(kind string, resource any, scopes []string, expires time.Time) map[string]any {
	return map[string]any{
		"kind": kind, "user": map[string]any{"id": "u-1", "handle": "bob"},
		"scopes": scopes, "resource": resource, "clientId": nil, "expiresAt": expires,
	}
}

func authTestVerifier(f *tokenAPI) (*verifier, *time.Time) {
	now := authTestNow
	v := newVerifier(newAPIClient(f.srv.URL), authTestResource)
	v.now = func() time.Time { return now }
	return v, &now
}

func TestVerifyAccepts(t *testing.T) {
	f := newTokenAPI(t)
	exp := authTestNow.Add(time.Hour)
	f.tokens["mcp"] = tokenJSON("oauth", authTestResource, []string{"katalog"}, exp)
	f.tokens["null"] = tokenJSON("oauth", nil, []string{"katalog"}, exp)
	f.tokens["pat"] = tokenJSON("pat", nil, []string{"katalog", "git:write"}, exp)
	v, _ := authTestVerifier(f)
	for _, tok := range []string{"mcp", "null", "pat"} {
		info, err := v.Verify(context.Background(), tok, nil)
		if err != nil {
			t.Fatalf("%s: %v", tok, err)
		}
		if info.UserID != "u-1" || !info.Expiration.Equal(exp) || info.Scopes[0] != "katalog" {
			t.Fatalf("%s: info %+v", tok, info)
		}
		d, ok := info.Extra["description"].(*tokenDescription)
		if !ok || d.User.Handle != "bob" {
			t.Fatalf("%s: description %#v", tok, info.Extra["description"])
		}
	}
}

func TestVerifyRefuses(t *testing.T) {
	f := newTokenAPI(t)
	f.tokens["api"] = tokenJSON("oauth", "https://www.katalog.test/api", []string{"katalog"}, authTestNow.Add(time.Hour))
	v, _ := authTestVerifier(f)
	if _, err := v.Verify(context.Background(), "api", nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("/api resource: %v", err)
	}
	if _, err := v.Verify(context.Background(), "unknown", nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("401: %v", err)
	}
	if n := len(v.cache); n != 0 {
		t.Fatalf("failures cached: %d", n)
	}
}

func TestVerifyUnavailable(t *testing.T) {
	f := newTokenAPI(t)
	f.tokens["ok"] = tokenJSON("pat", nil, []string{"katalog"}, authTestNow.Add(time.Hour))
	v, _ := authTestVerifier(f)
	f.status = http.StatusInternalServerError
	if _, err := v.Verify(context.Background(), "ok", nil); err == nil || errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("500: %v", err)
	}
	f.srv.Close()
	if _, err := v.Verify(context.Background(), "ok", nil); err == nil || errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("closed: %v", err)
	}
}

func TestVerifyCache(t *testing.T) {
	f := newTokenAPI(t)
	f.tokens["long"] = tokenJSON("pat", nil, []string{"katalog"}, authTestNow.Add(time.Hour))
	v, now := authTestVerifier(f)
	ctx := context.Background()
	verify := func(tok string, wantCalls int32) {
		t.Helper()
		if _, err := v.Verify(ctx, tok, nil); err != nil {
			t.Fatal(err)
		}
		if got := f.calls.Load(); got != wantCalls {
			t.Fatalf("%s: %d api calls, want %d", tok, got, wantCalls)
		}
	}
	verify("long", 1)
	*now = now.Add(59 * time.Second)
	verify("long", 1) // within 60 s: cached
	*now = now.Add(2 * time.Second)
	verify("long", 2) // past 60 s: re-checked

	f.tokens["short"] = tokenJSON("pat", nil, []string{"katalog"}, now.Add(10*time.Second))
	verify("short", 3)
	*now = now.Add(9 * time.Second)
	verify("short", 3)
	*now = now.Add(time.Second)
	verify("short", 4) // expired after 10 s: re-checked (and refused by the middleware)

	v.evict("bearer long")
	verify("long", 5)
	verify("long", 5)

	// a failed check is not cached: the token becomes valid and works at once
	if _, err := v.Verify(ctx, "fresh", nil); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatal(err)
	}
	f.tokens["fresh"] = tokenJSON("pat", nil, []string{"katalog"}, now.Add(time.Hour))
	verify("fresh", 7)
}

func TestVerifyCacheBound(t *testing.T) {
	f := newTokenAPI(t)
	v, now := authTestVerifier(f)
	exp := now.Add(time.Hour)
	for i := range cacheMax + 5 {
		f.tokens[fmt.Sprint(i)] = tokenJSON("pat", nil, []string{"katalog"}, exp)
	}
	// half the entries expire before the map fills: those are dropped, the rest kept
	for i := range cacheMax {
		if i == cacheMax/2 {
			*now = now.Add(cacheTTL)
		}
		if _, err := v.Verify(context.Background(), fmt.Sprint(i), nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := v.Verify(context.Background(), fmt.Sprint(cacheMax), nil); err != nil {
		t.Fatal(err)
	}
	if n := len(v.cache); n != cacheMax/2+1 {
		t.Fatalf("after dropping expired: %d entries", n)
	}
	// all live and full: cleared
	v.cache = map[[32]byte]cacheEntry{}
	for i := range cacheMax + 5 {
		if _, err := v.Verify(context.Background(), fmt.Sprint(i), nil); err != nil {
			t.Fatal(err)
		}
		if len(v.cache) > cacheMax {
			t.Fatalf("cache holds %d > %d", len(v.cache), cacheMax)
		}
	}
	if n := len(v.cache); n != 5 {
		t.Fatalf("after clear: %d entries", n)
	}
}
