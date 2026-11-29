package search

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestParseFacetParams(t *testing.T) {
	t.Parallel()
	for q, ok := range map[string]bool{
		"field=topic":                       true,
		"field=topic&term=con&limit=50&q=x": true,
		"":                                  false,
		"field=bogus":                       false,
		"field=maxMinutes":                  false,
		"field=topic&term=" + strings.Repeat("a", 101): false,
		"field=topic&limit=0":                          false,
		"field=topic&limit=51":                         false,
		"field=topic&difficulty=expert":                false,
		"field=topic&offset=9999&sort=bogus&q=x":       true, // paging and order are ignored
	} {
		v, _ := url.ParseQuery(q)
		_, err := parseFacetParams(v)
		if (err == nil) != ok {
			t.Errorf("%q: err = %v, want ok=%v", q, err, ok)
		}
	}

	v, _ := url.ParseQuery("field=language&language=go&topic=concurrency&q=x&limit=5&term=%20go%20")
	fp, err := parseFacetParams(v)
	if err != nil || fp.Limit != 5 || fp.Term != "go" || fp.Context.Language != "" || fp.Context.Topic != "concurrency" || fp.Context.Q != "" {
		t.Errorf("parsed %+v, %v", fp, err)
	}
}

func TestFacetsHandlerErrors(t *testing.T) {
	t.Parallel()
	s := &Service{} // both cases answer before touching the database
	for path, want := range map[string]int{
		"/x?field=topic&forMe=true": http.StatusUnauthorized,
		"/x?field=nope":             http.StatusBadRequest,
	} {
		w := httptest.NewRecorder()
		s.facets(w, httptest.NewRequest("GET", path, nil))
		if w.Code != want {
			t.Errorf("%s: status %d, want %d (%s)", path, w.Code, want, w.Body)
		}
	}
}
