package search

import (
	"encoding/json"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
)

func TestParseParams(t *testing.T) {
	t.Parallel()
	p, err := parseParams(url.Values{})
	if err != nil || p.Limit != 20 || p.ForMe || p.Q != "" {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	p, err = parseParams(url.Values{"q": {"  hi  "}, "forMe": {"true"}, "limit": {"50"}, "maxMinutes": {"10000"}, "difficulty": {"advanced"}})
	if err != nil || p.Q != "hi" || !p.ForMe || p.Limit != 50 || p.MaxMinutes != 10000 || p.Difficulty != "advanced" {
		t.Fatalf("values: %+v %v", p, err)
	}
	if _, err := parseParams(url.Values{"q": {strings.Repeat("é", 500)}}); err != nil {
		t.Fatalf("500 runes ok: %v", err)
	}
	bad := map[string]url.Values{
		"q":          {"q": {strings.Repeat("é", 501)}},
		"difficulty": {"difficulty": {"easy"}},
		"maxMinutes": {"maxMinutes": {"0"}},
		"forMe":      {"forMe": {"1"}},
		"limit":      {"limit": {"51"}},
	}
	for _, name := range []string{"maxMinutes", "limit"} {
		for _, v := range []string{"abc", "0", "-1", "10001"} {
			bad[name+"="+v] = url.Values{name: {v}}
		}
	}
	for name, v := range bad {
		_, err := parseParams(v)
		if err == nil || !strings.Contains(err.Error(), strings.SplitN(name, "=", 2)[0]) {
			t.Errorf("%s: error %v should name the parameter", name, err)
		}
	}
}

func TestParseOffsetSort(t *testing.T) {
	t.Parallel()
	p, err := parseParams(url.Values{})
	if err != nil || p.Offset != 0 || p.Sort != "newest" {
		t.Fatalf("defaults: %+v %v", p, err)
	}
	for _, c := range []struct {
		v    url.Values
		want string // error substring; "" = ok
	}{
		{url.Values{"offset": {"0"}}, ""},
		{url.Values{"offset": {"500"}}, ""},
		{url.Values{"offset": {"-1"}}, "offset must be an integer from 0 to 500"},
		{url.Values{"offset": {"501"}}, "offset must be"},
		{url.Values{"offset": {"x"}}, "offset must be"},
		{url.Values{"sort": {"newest"}}, ""},
		{url.Values{"sort": {"title"}}, ""},
		{url.Values{"sort": {"popular"}}, ""},
		{url.Values{"sort": {"stars"}}, ""},
		{url.Values{"sort": {"rating"}}, "sort must be newest, title, popular or stars"},
		{url.Values{"sort": {"title"}, "q": {"channels"}}, "sort applies only without q"},
		{url.Values{"sort": {"newest"}, "q": {"channels"}}, "sort applies only without q"},
		{url.Values{"sort": {"title"}, "q": {"   "}}, ""}, // blank q is no q
	} {
		p, err := parseParams(c.v)
		switch {
		case c.want == "" && err != nil:
			t.Errorf("%v: %v", c.v, err)
		case c.want != "" && (err == nil || !strings.Contains(err.Error(), c.want)):
			t.Errorf("%v: error %v, want %q", c.v, err, c.want)
		case c.want == "" && c.v.Get("sort") != "" && p.Sort != c.v.Get("sort"):
			t.Errorf("%v: sort %q", c.v, p.Sort)
		}
	}
	if p, _ := parseParams(url.Values{"offset": {"500"}}); p.Offset != 500 {
		t.Errorf("offset %d", p.Offset)
	}
}

func TestQdrantFilter(t *testing.T) {
	t.Parallel()
	if qdrantFilter(filter{}) != nil {
		t.Fatal("expected nil")
	}
	owner := uuid.MustParse("0193a6f2-0000-7000-8000-000000000001")
	ex := uuid.MustParse("0193c2d8-0000-7000-8000-000000000002")
	f := filter{Params: Params{Language: "go", MaxMinutes: 50}, OwnerID: &owner, Exclude: []uuid.UUID{ex}}
	want := `{"must":[{"key":"languages","match":{"value":"go"}},{"key":"estimatedMinutes","range":{"lte":50}},` +
		`{"key":"ownerId","match":{"value":"` + owner.String() + `"}}],"must_not":[{"has_id":["` + ex.String() + `"]}]}`
	if got, _ := json.Marshal(qdrantFilter(f)); string(got) != want {
		t.Fatalf("got %s\nwant %s", got, want)
	}
	got, _ := json.Marshal(qdrantFilter(filter{Platform: true}))
	if string(got) != `{"must":[{"key":"ownerId","match":{"value":"katalog"}}]}` {
		t.Fatalf("platform: %s", got)
	}
}
