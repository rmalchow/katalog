package gitserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"
)

func TestTokenInfo(t *testing.T) {
	t.Parallel()
	uid := uuid.Must(uuid.NewV7())
	var status int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok" || r.URL.Path != "/api/v1/auth/token" {
			t.Errorf("bad request %s %q", r.URL.Path, r.Header.Get("Authorization"))
		}
		w.WriteHeader(status)
		if status == 200 {
			fmt.Fprintf(w, `{"kind":"pat","user":{"id":%q,"handle":"alice"},"scopes":["git:write"]}`, uid)
		}
	}))
	defer srv.Close()
	c := apiClient{srv.URL, "", srv.Client()}

	status = 200
	id, h, sc, err := c.tokenInfo(context.Background(), "tok")
	if err != nil || id != uid || h != "alice" || len(sc) != 1 || sc[0] != "git:write" {
		t.Fatalf("200: %v %v %v %v", id, h, sc, err)
	}
	status = 401
	if _, _, _, err := c.tokenInfo(context.Background(), "tok"); !errors.Is(err, errUnauthenticated) {
		t.Fatalf("401: %v", err)
	}
	status = 500
	if _, _, _, err := c.tokenInfo(context.Background(), "tok"); !errors.Is(err, errUnavailable) {
		t.Fatalf("500: %v", err)
	}
}

func TestAccess(t *testing.T) {
	t.Parallel()
	rid := uuid.Must(uuid.NewV7())
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			t.Errorf("auth %q", r.Header.Get("Authorization"))
		}
		fmt.Fprintf(w, `{"repositoryId":%q,"kind":"kata","canWrite":true}`, rid)
	}))
	c := apiClient{srv.URL, testSecret, srv.Client()}
	id, w, err := c.access(context.Background(), uuid.New(), "alice", "r")
	if err != nil || id != rid || !w {
		t.Fatalf("%v %v %v", id, w, err)
	}
	srv.Close()

	nf := httptest.NewServer(http.NotFoundHandler())
	defer nf.Close()
	c = apiClient{nf.URL, testSecret, nf.Client()}
	if _, _, err := c.access(context.Background(), uuid.New(), "a", "b"); !errors.Is(err, errNotFound) {
		t.Fatalf("404: %v", err)
	}
}

func TestHasScope(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		scopes      []string
		write, want bool
	}{
		{[]string{"git:read"}, false, true},
		{[]string{"git:read"}, true, false},
		{[]string{"git:write"}, false, true},
		{[]string{"git:write"}, true, true},
		{[]string{"katalog"}, false, false},
		{nil, true, false},
	} {
		if got := hasScope(c.scopes, c.write); got != c.want {
			t.Errorf("%v write=%v: %v", c.scopes, c.write, got)
		}
	}
}
