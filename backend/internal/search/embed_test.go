package search

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type embedRec struct {
	method, path, auth string
	body               map[string]any
}

func fakeEmbedder(t *testing.T, status int, resp string, r *embedRec) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		b, _ := io.ReadAll(req.Body)
		*r = embedRec{method: req.Method, path: req.URL.Path, auth: req.Header.Get("Authorization")}
		_ = json.Unmarshal(b, &r.body)
		w.WriteHeader(status)
		io.WriteString(w, resp)
	}))
}

func TestEmbed(t *testing.T) {
	t.Parallel()
	var r embedRec
	s := fakeEmbedder(t, 200, `{"data":[{"index":1,"embedding":[3,4]},{"index":0,"embedding":[1,2]}]}`, &r)
	defer s.Close()

	vecs, err := newEmbedder(s.URL+"/v1", "m", "").embed(context.Background(), []string{"a", "b"})
	if err != nil {
		t.Fatal(err)
	}
	if vecs[0][0] != 1 || vecs[1][0] != 3 {
		t.Fatalf("not ordered by index: %v", vecs)
	}
	if r.method != "POST" || r.path != "/v1/embeddings" || r.auth != "" || r.body["model"] != "m" {
		t.Fatalf("request: %+v", r)
	}
	if in := r.body["input"].([]any); len(in) != 2 || in[1] != "b" {
		t.Fatalf("input: %v", in)
	}

	if _, err := newEmbedder(s.URL, "m", "k").embed(context.Background(), []string{"a", "b"}); err != nil {
		t.Fatal(err)
	}
	if r.auth != "Bearer k" {
		t.Fatalf("auth %q", r.auth)
	}
}

func TestEmbedErrors(t *testing.T) {
	t.Parallel()
	var r embedRec
	cases := map[string]struct {
		status int
		body   string
		want   string
	}{
		"status": {404, strings.Repeat("x", 500), "status 404"},
		"count":  {200, `{"data":[{"index":0,"embedding":[1]}]}`, "1 vectors for 2"},
		"ragged": {200, `{"data":[{"index":0,"embedding":[1,2]},{"index":1,"embedding":[1]}]}`, "differently sized"},
		"empty":  {200, `{"data":[{"index":0,"embedding":[]},{"index":1,"embedding":[]}]}`, "empty"},
	}
	for name, c := range cases {
		s := fakeEmbedder(t, c.status, c.body, &r)
		_, err := newEmbedder(s.URL, "m", "").embed(context.Background(), []string{"a", "b"})
		s.Close()
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Fatalf("%s: %v", name, err)
		}
		if name == "status" && strings.Count(err.Error(), "x") != 300 {
			t.Fatalf("body excerpt not cut to 300: %d", len(err.Error()))
		}
	}
}

func TestTruncateUTF8(t *testing.T) {
	t.Parallel()
	if got := truncateUTF8("abc", 5); got != "abc" {
		t.Fatal(got)
	}
	if got := truncateUTF8("aäb", 2); got != "a" { // ä is 2 bytes at 1..2
		t.Fatalf("%q", got)
	}
	if got := truncateUTF8("aäb", 3); got != "aä" {
		t.Fatalf("%q", got)
	}
	if got := truncateUTF8("äö", 0); got != "" {
		t.Fatalf("%q", got)
	}
}
