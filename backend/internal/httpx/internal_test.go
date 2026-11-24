package httpx

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestInternalOnly(t *testing.T) {
	cases := []struct {
		name, auth string
		ok         bool
	}{
		{"right", "Bearer s3cret", true},
		{"missing", "", false},
		{"wrong", "Bearer nope", false},
		{"basic", "Basic s3cret", false},
		{"trailing space", "Bearer s3cret ", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			called := false
			h := InternalOnly("s3cret", http.HandlerFunc(func(http.ResponseWriter, *http.Request) { called = true }))
			r := httptest.NewRequest("GET", "/", nil)
			if c.auth != "" {
				r.Header.Set("Authorization", c.auth)
			}
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if c.ok {
				if !called || w.Code != 200 {
					t.Fatalf("want pass, got called=%v code=%d", called, w.Code)
				}
				return
			}
			want := `{"error":{"code":"unauthorized","message":"internal endpoint: missing or wrong secret"}}`
			if called || w.Code != 401 || strings.TrimSpace(w.Body.String()) != want {
				t.Fatalf("want 401 envelope, got called=%v code=%d body=%s", called, w.Code, w.Body)
			}
		})
	}
}
