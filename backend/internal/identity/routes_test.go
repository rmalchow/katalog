package identity

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"gitlab.rand0m.me/share/katalog/backend/internal/httpx"
)

func TestRoutesFullStack(t *testing.T) {
	s, _ := newTestService(t)
	inner := http.NewServeMux()
	Mount(inner, s, NewOIDC(s, nil))
	inner.HandleFunc("/api/v1/", httpx.NotFound)
	h := Protect(s, inner)

	do := func(method, target string, hdr map[string]string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, target, strings.NewReader(`{}`))
		for k, v := range hdr {
			r.Header.Set(k, v)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}

	w := do("POST", "/api/v1/auth/login", map[string]string{"Sec-Fetch-Site": "cross-site"})
	if w.Code != 403 || !strings.Contains(w.Body.String(), `"cross_origin"`) {
		t.Fatalf("cross-site: %d %s", w.Code, w.Body)
	}
	if w = do("POST", "/api/v1/auth/login", nil); w.Code == 403 && strings.Contains(w.Body.String(), "cross_origin") {
		t.Fatalf("no fetch headers must pass: %s", w.Body)
	}
	if w = do("GET", "/api/v1/auth/nope", nil); w.Code != 404 || !strings.Contains(w.Body.String(), `"not_found"`) {
		t.Fatalf("unknown: %d %s", w.Code, w.Body)
	}
	if w = do("GET", "/api/v1/me", nil); w.Code != 401 {
		t.Fatalf("me anonymous: %d", w.Code)
	}
}
