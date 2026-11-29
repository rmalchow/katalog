package downloads

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const testURL = "https://www.katalog.acmealias.org"

func serve(t *testing.T, dir, method, path string) *httptest.ResponseRecorder {
	t.Helper()
	mux := http.NewServeMux()
	Mount(mux, Store{Dir: dir}, testURL)
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	return rec
}

func TestScriptNoBuild(t *testing.T) {
	rec := serve(t, t.TempDir(), "GET", "/install.sh")
	if rec.Code != http.StatusServiceUnavailable || !strings.Contains(rec.Body.String(), "No CLI build") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestScriptRendered(t *testing.T) {
	dir, sums := release(t, testVersion)
	rec := serve(t, dir, "GET", "/install.sh")
	body := rec.Body.String()
	h := rec.Header()
	if rec.Code != 200 || h.Get("Content-Type") != "text/plain; charset=utf-8" || h.Get("Cache-Control") != "no-cache" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Fatalf("%d %v", rec.Code, h)
	}
	for _, want := range []string{"instance='" + testURL + "'", "version='" + testVersion + "'",
		"sum_linux_amd64='" + sums["katalog-linux-amd64"] + "'", "sum_linux_arm64='" + sums["katalog-linux-arm64"] + "'",
		"sum_darwin_amd64='" + sums["katalog-darwin-amd64"] + "'", "sum_darwin_arm64='" + sums["katalog-darwin-arm64"] + "'"} {
		if !strings.Contains(body, want) {
			t.Errorf("script lacks %s", want)
		}
	}
	if !strings.HasSuffix(body, "\nmain \"$@\"\n") {
		t.Error(`last line is not main "$@"`)
	}
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("no sh")
	}
	p := filepath.Join(t.TempDir(), "install.sh")
	write(t, p, body)
	if out, err := exec.Command("sh", "-n", p).CombinedOutput(); err != nil {
		t.Fatalf("sh -n: %v %s", err, out)
	}
}

func TestRenderRejects(t *testing.T) {
	_, sums := release(t, testVersion)
	bad := map[string]func() (string, *Release){
		"quote in url": func() (string, *Release) {
			return "https://x'; rm -rf ~; '", &Release{Version: testVersion, Sums: sums}
		},
		"version":     func() (string, *Release) { return testURL, &Release{Version: "v1'$(id)", Sums: sums} },
		"missing sum": func() (string, *Release) { return testURL, &Release{Version: testVersion, Sums: map[string]string{}} },
		"sum not hex64": func() (string, *Release) {
			s := map[string]string{}
			for k := range sums {
				s[k] = "x'"
			}
			return testURL, &Release{Version: testVersion, Sums: s}
		},
	}
	for name, f := range bad {
		if out, err := Render(f()); err == nil || out != nil {
			t.Errorf("%s: rendered", name)
		}
	}
	// A current file naming a bad version never reaches the script.
	dir, _ := release(t, testVersion)
	write(t, filepath.Join(dir, "katalog", "current"), "v1'$(id)\n")
	if rec := serve(t, dir, "GET", "/install.sh"); rec.Code != 503 || strings.Contains(rec.Body.String(), "$(id)") {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}

func TestDownload(t *testing.T) {
	dir, _ := release(t, testVersion)
	for _, m := range []string{"GET", "HEAD"} {
		rec := serve(t, dir, m, "/downloads/katalog/"+testVersion+"/katalog-linux-amd64")
		h := rec.Header()
		if rec.Code != 200 || h.Get("Content-Type") != "application/octet-stream" || h.Get("Cache-Control") != "public, max-age=31536000, immutable" {
			t.Fatalf("%s: %d %v", m, rec.Code, h)
		}
		if want := map[string]string{"GET": "binary katalog-linux-amd64", "HEAD": ""}[m]; rec.Body.String() != want {
			t.Errorf("%s body %q", m, rec.Body)
		}
	}
	rec := serve(t, dir, "GET", "/downloads/katalog/"+testVersion+"/SHA256SUMS")
	if rec.Code != 200 || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" || !strings.Contains(rec.Body.String(), "  katalog-darwin-arm64") {
		t.Fatalf("%d %v %s", rec.Code, rec.Header(), rec.Body)
	}
}

func TestDownloadNotFound(t *testing.T) {
	dir, _ := release(t, testVersion)
	write(t, filepath.Join(dir, "katalog", testVersion, "other"), "x")
	if err := os.WriteFile(filepath.Join(dir, "secret"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{
		"/downloads/katalog/..%2F..%2Fetc/passwd",
		"/downloads/katalog/..%2F" + testVersion + "/katalog-linux-amd64",
		"/downloads/katalog/" + testVersion + "/..%2F..%2Fsecret",
		"/downloads/katalog/" + testVersion + "/other",
		"/downloads/katalog/" + testVersion + "/katalog-windows-amd64",
		"/downloads/katalog/v9.9.9/katalog-linux-amd64",
		"/downloads/katalog/current/SHA256SUMS",
	} {
		if rec := serve(t, dir, "GET", p); rec.Code != 404 {
			t.Errorf("%s: %d", p, rec.Code)
		}
	}
	if rec := serve(t, "", "GET", "/downloads/katalog/"+testVersion+"/SHA256SUMS"); rec.Code != 404 {
		t.Errorf("no dir: %d", rec.Code)
	}
}

func TestManifestDownload(t *testing.T) {
	dir, _ := release(t, testVersion)
	manifest := `{"format":1,"product":"katalog-cli"}` + "\n"
	write(t, filepath.Join(dir, "katalog", testVersion, "manifest.json"), manifest)
	rec := serve(t, dir, "GET", "/downloads/katalog/"+testVersion+"/manifest.json")
	h := rec.Header()
	if rec.Code != 200 || h.Get("Content-Type") != "application/json" || h.Get("Cache-Control") != "public, max-age=31536000, immutable" || rec.Body.String() != manifest {
		t.Fatalf("%d %v %q", rec.Code, h, rec.Body)
	}
	// No signature file yet: 404.
	if rec := serve(t, dir, "GET", "/downloads/katalog/"+testVersion+"/manifest.json.sig"); rec.Code != 404 {
		t.Errorf("missing sig: %d", rec.Code)
	}
	write(t, filepath.Join(dir, "katalog", testVersion, "manifest.json.sig"), "dev-3f9a1c2e AAAA\n")
	if rec := serve(t, dir, "GET", "/downloads/katalog/"+testVersion+"/manifest.json.sig"); rec.Code != 200 || rec.Header().Get("Content-Type") != "text/plain; charset=utf-8" {
		t.Errorf("sig: %d %v", rec.Code, rec.Header())
	}
}

// A build without manifest files stays current: the install script is still served.
func TestBuildWithoutManifest(t *testing.T) {
	dir, _ := release(t, testVersion)
	if rec := serve(t, dir, "GET", "/install.sh"); rec.Code != 200 {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
}
