package identity

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// topLevelPaths returns the path values of the top-level entries of the routes array in an
// app.routes.ts source. Child routes (`children: [...]`, e.g. `account` → `inbox`, or the tabs
// under `:handle`) are not first segments, so a plain regexp over every `path:` would report them.
// Instead it tracks bracket depth ([ and { alike), skipping strings and // comments: the routes
// array opens at depth 1, its entries' own keys sit at depth 2, anything nested deeper is a child
// or a value (data, canActivate). Indentation is not used, so reformatting cannot fool it.
func topLevelPaths(src string) []string {
	var paths []string
	depth := 0
	for i := 0; i < len(src); i++ {
		switch c := src[i]; c {
		case '\'', '"', '`':
			j := strings.IndexByte(src[i+1:], c)
			if j < 0 {
				return paths
			}
			i += j + 1
		case '/':
			if strings.HasPrefix(src[i:], "//") {
				if j := strings.IndexByte(src[i:], '\n'); j >= 0 {
					i += j
				} else {
					return paths
				}
			}
		case '[', '{':
			depth++
		case ']', '}':
			depth--
		case 'p':
			if depth == 2 && (i == 0 || !isIdent(src[i-1])) && strings.HasPrefix(src[i:], "path:") {
				rest := strings.TrimLeft(src[i+len("path:"):], " \t\n")
				if len(rest) > 0 && rest[0] == '\'' {
					if j := strings.IndexByte(rest[1:], '\''); j >= 0 {
						paths = append(paths, rest[1:j+1])
					}
				}
			}
		}
	}
	return paths
}

func isIdent(b byte) bool {
	return b == '_' || b == '$' || '0' <= b && b <= '9' || 'a' <= b && b <= 'z' || 'A' <= b && b <= 'Z'
}

var traefikPath = regexp.MustCompile("Path(?:Prefix)?\\(`/([^/`]*)")

// TestRouteSegmentsAreNoHandles: no first path segment of the web app or of Traefik may be a valid
// handle, or a user could take it and shadow the page at /<handle> (profile-hub Decision 1).
func TestRouteSegmentsAreNoHandles(t *testing.T) {
	t.Parallel()
	read := func(p string) string {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	segs := map[string]string{} // segment -> source
	for _, p := range topLevelPaths(read("../../../frontend/projects/www/src/app/app.routes.ts")) {
		segs[strings.SplitN(p, "/", 2)[0]] = "app.routes.ts"
	}
	for _, m := range traefikPath.FindAllStringSubmatch(read("../../../development/docker-compose.yml"), -1) {
		segs[m[1]] = "docker-compose.yml"
	}
	for _, want := range []string{"katas", "account", "api", "k"} {
		if _, ok := segs[want]; !ok {
			t.Errorf("segment %q not found; is the parser still reading the right files?", want)
		}
	}
	for s, src := range segs {
		if s == "" || s == ":handle" || s == "**" {
			continue
		}
		if ValidHandle(s) == nil {
			t.Errorf("route segment %q (%s) could be a handle; add it to reserved in handle.go", s, src)
		}
	}
}

func TestTopLevelPaths(t *testing.T) {
	t.Parallel()
	src := "export const routes: Routes = [\n" +
		"  { path: 'a', data: { path: 'x' }, title: `${'{'}`, children: [{ path: 'child' }] }, // path: 'c'\n" +
		"  { path: 'b/:id', canActivate: [() => true] },\n];"
	if got := strings.Join(topLevelPaths(src), ","); got != "a,b/:id" {
		t.Errorf("got %q", got)
	}
}
