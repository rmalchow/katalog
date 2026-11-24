package httpx

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type body struct {
	Name string `json:"name"`
}

func read(s string) (body, error) {
	var b body
	r := httptest.NewRequest("POST", "/", strings.NewReader(s))
	return b, ReadJSON(httptest.NewRecorder(), r, &b)
}

func TestEnvelope(t *testing.T) {
	w := httptest.NewRecorder()
	Error(w, 400, "bad_request", "nope")
	if w.Code != 400 || w.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status/content-type: %d %q", w.Code, w.Header().Get("Content-Type"))
	}
	if got := strings.TrimSpace(w.Body.String()); got != `{"error":{"code":"bad_request","message":"nope"}}` {
		t.Fatalf("body: %s", got)
	}
	w = httptest.NewRecorder()
	NotFound(w, nil)
	var e envelope
	if json.Unmarshal(w.Body.Bytes(), &e) != nil || w.Code != 404 || e.Error.Code != "not_found" {
		t.Fatalf("not found: %d %s", w.Code, w.Body)
	}
}

func TestReadJSON(t *testing.T) {
	if b, err := read(`{"name":"x"}`); err != nil || b.Name != "x" {
		t.Fatalf("valid: %v %v", b, err)
	}
	big := `{"name":"` + strings.Repeat("a", maxBody) + `"}`
	for name, in := range map[string]string{
		"unknown": `{"nope":1}`, "trailing": `{"name":"x"} {}`, "garbage": `{"name":"x"} x`,
		"oversized": big, "empty": ``, "syntax": `{`,
	} {
		if _, err := read(in); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestInternalDoesNotLeak(t *testing.T) {
	slog.SetDefault(slog.New(slog.NewTextHandler(io.Discard, nil)))
	w := httptest.NewRecorder()
	Internal(w, errors.New("secret pg password"))
	if w.Code != http.StatusInternalServerError || strings.Contains(w.Body.String(), "secret") ||
		!strings.Contains(w.Body.String(), `"code":"internal"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}
