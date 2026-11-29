package oauth

import (
	"slices"
	"testing"
)

func TestStringListRoundTrip(t *testing.T) {
	t.Parallel()
	s := newTestServer(t)
	want := stringList{`https://x.test/a,b`, `he said "hi"`, `back\slash`, `plain`}
	c := Client{ClientID: "rt", Kind: KindDynamic, Name: "rt", RedirectURIs: want}
	if err := s.DB.Create(&c).Error; err != nil {
		t.Fatal(err)
	}
	var got Client
	if err := s.DB.First(&got, "client_id = ?", "rt").Error; err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got.RedirectURIs, want) {
		t.Errorf("got %q, want %q", got.RedirectURIs, want)
	}
	var cli Client
	if err := s.DB.First(&cli, "client_id = ?", "katalog-cli").Error; err != nil || cli.Kind != KindBuiltin {
		t.Errorf("builtin row: %v %+v", err, cli)
	}
}
