package gitserver

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const (
	zero = "0000000000000000000000000000000000000000"
	sha1 = "9f8e7d3c9f8e7d3c9f8e7d3c9f8e7d3c9f8e7d3c"
)

func env(m map[string]string) func(string) string { return func(k string) string { return m[k] } }

func hookEnv(url string) map[string]string {
	return map[string]string{"KATALOG_REPO_ID": "r1", "KATALOG_USER_ID": "u1", "KATALOG_API_INTERNAL_URL": url, "KATALOG_INTERNAL_SECRET": testSecret}
}

func fakeAPI(t *testing.T, status int, resp string, got *[]pushBody) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			t.Errorf("auth = %q", r.Header.Get("Authorization"))
		}
		var b pushBody
		json.NewDecoder(r.Body).Decode(&b)
		*got = append(*got, b)
		w.WriteHeader(status)
		io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

const in = sha1 + " " + zero + " refs/tags/v1\n" + zero + " " + sha1 + " refs/heads/x\n"

func run(name, url string, m map[string]string) (int, string) {
	var errb bytes.Buffer
	if m == nil {
		m = hookEnv(url)
	}
	return RunHook(name, strings.NewReader(in), &errb, env(m), nil), errb.String()
}

func TestHookAccept(t *testing.T) {
	t.Parallel()
	var got []pushBody
	srv := fakeAPI(t, 200, `{"rejections":[]}`, &got)
	if code, _ := run("pre-receive", srv.URL, nil); code != 0 {
		t.Fatal(code)
	}
	if len(got) != 1 || got[0].RepositoryID != "r1" || got[0].UserID != "u1" || len(got[0].Updates) != 2 ||
		got[0].Updates[0] != (update{"refs/tags/v1", sha1, zero}) || got[0].Updates[1].Ref != "refs/heads/x" {
		t.Fatalf("body %+v", got)
	}
}

func TestHookReject(t *testing.T) {
	t.Parallel()
	var got []pushBody
	srv := fakeAPI(t, 200, `{"rejections":[{"ref":"refs/tags/v1","reason":"protected"},{"reason":"nope"}]}`, &got)
	code, out := run("pre-receive", srv.URL, nil)
	if code != 1 || out != "katalog: refs/tags/v1: protected\nkatalog: nope\n" {
		t.Fatalf("%d %q", code, out)
	}
}

func TestHookFailures(t *testing.T) {
	t.Parallel()
	var got []pushBody
	down := httptest.NewServer(nil)
	down.Close()
	if code, out := run("pre-receive", down.URL, nil); code != 1 || out != msgUnreachable+"\n" {
		t.Fatalf("pre down: %d %q", code, out)
	}
	if code, out := run("post-receive", down.URL, nil); code != 0 || out != msgNotNotified+"\n" {
		t.Fatalf("post down: %d %q", code, out)
	}
	srv404 := fakeAPI(t, 404, `{}`, &got)
	if code, _ := run("pre-receive", srv404.URL, nil); code != 1 {
		t.Fatalf("404: %d", code)
	}
	m := hookEnv(srv404.URL)
	delete(m, "KATALOG_REPO_ID")
	if code, out := run("pre-receive", "", m); code != 1 || out != msgUnreachable+"\n" {
		t.Fatalf("missing var: %d %q", code, out)
	}
	if code, _ := run("update", srv404.URL, nil); code != 1 {
		t.Fatalf("unknown hook: %d", code)
	}
}

func TestPostReceiveOK(t *testing.T) {
	t.Parallel()
	var got []pushBody
	srv := fakeAPI(t, 204, "", &got)
	if code, out := run("post-receive", srv.URL, nil); code != 0 || out != "" || len(got) != 1 {
		t.Fatalf("%d %q %d", code, out, len(got))
	}
}

func TestHookQuarantine(t *testing.T) {
	t.Parallel()
	var got []pushBody
	srv := fakeAPI(t, 200, `{"rejections":[]}`, &got)
	m := hookEnv(srv.URL)
	m["GIT_QUARANTINE_PATH"] = "/x/objects/tmp_objdir-incoming-AbC123"
	run("pre-receive", srv.URL, m)
	run("post-receive", srv.URL, m)
	run("pre-receive", srv.URL, nil)
	if len(got) != 3 || got[0].Quarantine != "tmp_objdir-incoming-AbC123" || got[1].Quarantine != "" || got[2].Quarantine != "" {
		t.Fatalf("%+v", got)
	}
	b, _ := json.Marshal(got[2])
	if strings.Contains(string(b), "quarantine") {
		t.Fatalf("field present: %s", b)
	}
}
