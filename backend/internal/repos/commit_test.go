package repos

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestCommit(t *testing.T) {
	t.Parallel()
	id := uuid.New()
	var gotPath, gotAuth, gotBody string
	status, resp := http.StatusCreated, `{"ref":"refs/heads/main","commit":"a11ce","parent":null,"created":true}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotBody = r.Method+" "+r.URL.Path, r.Header.Get("Authorization"), string(b)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	defer srv.Close()
	s := New(nil, Config{PublicURL: testPublicURL, GitInternalURL: srv.URL, InternalSecret: testSecret})
	files := []File{{Path: "AGENTS.md", Content: []byte("hi"), Mode: "100755"}}

	res, err := s.Commit(t.Context(), id, "refs/heads/main", "msg", files, nil)
	if err != nil || res != (CommitResult{Commit: "a11ce", Created: true}) {
		t.Fatalf("201: %+v %v", res, err)
	}
	if gotPath != "POST "+repoPath(id, "/commits") || gotAuth != "Bearer "+testSecret {
		t.Fatalf("request: %s %s", gotPath, gotAuth)
	}
	var b struct {
		Ref, Message string
		Files        []struct{ Path, Content, Mode string }
		Delete       json.RawMessage
	}
	if err := json.Unmarshal([]byte(gotBody), &b); err != nil {
		t.Fatal(err)
	}
	if b.Ref != "refs/heads/main" || b.Message != "msg" || string(b.Delete) != "[]" ||
		len(b.Files) != 1 || b.Files[0].Content != "aGk=" || b.Files[0].Mode != "100755" {
		t.Fatalf("body = %s", gotBody)
	}

	status, resp = http.StatusOK, `{"commit":"c0","parent":"p0","created":false}`
	if res, err = s.Commit(t.Context(), id, "refs/heads/main", "m", nil, []string{"x"}); err != nil ||
		res != (CommitResult{Commit: "c0", Parent: "p0"}) {
		t.Fatalf("200: %+v %v", res, err)
	}

	status = http.StatusConflict
	if _, err = s.Commit(t.Context(), id, "refs/heads/main", "m", files, nil); !errors.Is(err, ErrRefMoved) {
		t.Fatalf("409: %v", err)
	}
	status, resp = http.StatusBadRequest, `{"error":{"code":"bad_request","message":"bad path x"}}`
	if _, err = s.Commit(t.Context(), id, "refs/heads/main", "m", files, nil); err == nil ||
		errors.Is(err, ErrGitUnavailable) || !strings.Contains(err.Error(), "bad path x") {
		t.Fatalf("400: %v", err)
	}
	status = http.StatusServiceUnavailable
	if _, err = s.Commit(t.Context(), id, "refs/heads/main", "m", files, nil); !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("503: %v", err)
	}
	srv.Close()
	if _, err = s.Commit(t.Context(), id, "refs/heads/main", "m", files, nil); !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("closed: %v", err)
	}
	if _, err = New(nil, Config{PublicURL: testPublicURL}).Commit(t.Context(), id, "r", "m", files, nil); !errors.Is(err, ErrGitUnavailable) {
		t.Fatalf("disabled: %v", err)
	}
}
