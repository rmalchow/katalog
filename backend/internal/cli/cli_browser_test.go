package cli

import (
	"reflect"
	"testing"
)

// The browser workbench's machine has no DISPLAY but sets BROWSER=xdg-open, bridged to the page.
func TestBrowserOpeners(t *testing.T) {
	u := "https://www.katalog.localhost/q/1"
	cases := map[string][][]string{
		"":                       nil,
		"xdg-open":               {{"xdg-open", u}},
		"firefox --new-tab:lynx": {{"firefox", "--new-tab", u}, {"lynx", u}},
		"open -a Safari %s":      {{"open", "-a", "Safari", u}},
	}
	for env, want := range cases {
		if got := browserOpeners(env, u); !reflect.DeepEqual(got, want) {
			t.Errorf("BROWSER=%q: got %q, want %q", env, got, want)
		}
	}
}
