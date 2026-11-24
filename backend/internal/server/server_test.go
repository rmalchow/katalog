package server

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOK(t *testing.T) {
	rec := httptest.NewRecorder()
	ok(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusOK || rec.Body.String() != "ok\n" {
		t.Fatalf("got %d %q", rec.Code, rec.Body.String())
	}
}

func TestEnv(t *testing.T) {
	t.Setenv("KATALOG_TEST_X", "")
	if got := Env("KATALOG_TEST_X", "def"); got != "def" {
		t.Fatalf("empty: got %q", got)
	}
	t.Setenv("KATALOG_TEST_X", "set")
	if got := Env("KATALOG_TEST_X", "def"); got != "set" {
		t.Fatalf("set: got %q", got)
	}
}
