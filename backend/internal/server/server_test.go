package server

import (
	"context"
	"errors"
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

func TestReadyz(t *testing.T) {
	for name, c := range map[string]struct {
		ready func(context.Context) error
		code  int
	}{
		"nil":     {nil, 200},
		"passing": {func(context.Context) error { return nil }, 200},
		"failing": {func(context.Context) error { return errors.New("down") }, 503},
	} {
		rec := httptest.NewRecorder()
		readyz(c.ready)(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
		if rec.Code != c.code {
			t.Errorf("%s: got %d", name, rec.Code)
		}
		if c.code == 503 && rec.Body.String() != "not ready\n" {
			t.Errorf("%s: body %q", name, rec.Body.String())
		}
	}
}
