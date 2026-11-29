package downloads

import (
	"bytes"
	_ "embed"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"text/template"

	clirelease "gitlab.rand0m.me/share/katalog/backend/internal/release" // aliased: the tests have a helper named release
)

//go:embed install.sh.tmpl
var scriptSrc string

var script = template.Must(template.New("install.sh").Option("missingkey=error").Parse(scriptSrc))

//go:embed uninstall.sh.tmpl
var uninstallSrc string

var uninstallScript = template.Must(template.New("uninstall.sh").Option("missingkey=error").Parse(uninstallSrc))

// instanceRe admits only characters that cannot end the single-quoted shell string they are put in.
var instanceRe = regexp.MustCompile(`^https?://[A-Za-z0-9._~:/\[\]-]+$`)

// Mount registers GET /install.sh, GET /uninstall.sh and GET /downloads/katalog/{version}/{file}
// on the root mux.
func Mount(mux *http.ServeMux, s Store, publicURL string) {
	mux.HandleFunc("GET /install.sh", func(w http.ResponseWriter, r *http.Request) { serveScript(w, s, publicURL) })
	mux.HandleFunc("GET /uninstall.sh", func(w http.ResponseWriter, r *http.Request) { serveUninstall(w, s, publicURL) })
	mux.HandleFunc("GET /downloads/katalog/{version}/{file}", func(w http.ResponseWriter, r *http.Request) {
		serveFile(w, r, s, r.PathValue("version"), r.PathValue("file"))
	})
}

// Render returns the install script for a release; every value is checked before it reaches the script.
func Render(publicURL string, rel *Release) ([]byte, error) {
	if !instanceRe.MatchString(publicURL) {
		return nil, fmt.Errorf("downloads: public URL %q cannot go into the install script", publicURL)
	}
	if !versionRe.MatchString(rel.Version) {
		return nil, fmt.Errorf("downloads: version %q cannot go into the install script", rel.Version)
	}
	for _, b := range Binaries {
		if !sumRe.MatchString(rel.Sums[b]) {
			return nil, fmt.Errorf("downloads: digest of %s is not 64 hex characters", b)
		}
	}
	var buf bytes.Buffer
	err := script.Execute(&buf, map[string]any{"Instance": publicURL, "Version": rel.Version, "Sums": rel.Sums, "Name": ClientName(rel.Version)})
	return buf.Bytes(), err
}

// ClientName is the name the CLI of version is installed under: katalog-dev for a development
// build, katalog otherwise (cli-self-update design.md Decision 21).
func ClientName(version string) string {
	if clirelease.KindOf(version) == clirelease.KindDev {
		return "katalog-dev"
	}
	return "katalog"
}

// RenderUninstall returns the uninstall script for the client called name (ClientName). It needs
// no build: it removes whatever of that client is installed.
func RenderUninstall(publicURL, name string) ([]byte, error) {
	if !instanceRe.MatchString(publicURL) {
		return nil, fmt.Errorf("downloads: public URL %q cannot go into the uninstall script", publicURL)
	}
	if name != "katalog" && name != "katalog-dev" {
		return nil, fmt.Errorf("downloads: %q is not a client name", name)
	}
	other := map[string]string{"katalog": "katalog-dev", "katalog-dev": "katalog"}[name]
	var buf bytes.Buffer
	err := uninstallScript.Execute(&buf, map[string]any{"Instance": publicURL, "Name": name, "Other": other})
	return buf.Bytes(), err
}

func plain(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(code)
	fmt.Fprintln(w, msg)
}

func serveScript(w http.ResponseWriter, s Store, publicURL string) {
	rel, err := s.Current()
	var body []byte
	if err == nil && rel != nil {
		body, err = Render(publicURL, rel)
	}
	if err != nil {
		slog.Error("install.sh: no current CLI build", "err", err)
	}
	if err != nil || rel == nil {
		plain(w, http.StatusServiceUnavailable, "No CLI build is published on this instance yet; the operator must publish one.")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(body)
}

// serveUninstall renders the uninstaller for the client the current build installs; without a
// (valid) current build, for katalog.
func serveUninstall(w http.ResponseWriter, s Store, publicURL string) {
	name := "katalog"
	if rel, err := s.Current(); err == nil && rel != nil {
		name = ClientName(rel.Version)
	}
	body, err := RenderUninstall(publicURL, name)
	if err != nil {
		slog.Error("uninstall.sh", "err", err)
		plain(w, http.StatusInternalServerError, "The uninstall script cannot be rendered on this instance.")
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(body)
}

// otherFiles are the files besides the binaries a version directory may hold, with their types.
// The api never parses or verifies the manifest files (cli-self-update design.md Decision 17).
var otherFiles = map[string]string{
	"SHA256SUMS":        "text/plain; charset=utf-8",
	"manifest.json":     "application/json",
	"manifest.json.sig": "text/plain; charset=utf-8",
}

// serveFile opens only <Dir>/katalog/<version>/<one of seven names>; version cannot contain a slash
// or start with a dot, so nothing outside the version directories is reachable.
func serveFile(w http.ResponseWriter, r *http.Request, s Store, version, file string) {
	isBin := slices.Contains(Binaries, file)
	ct, isOther := otherFiles[file]
	if s.Dir == "" || !versionRe.MatchString(version) || (!isBin && !isOther) {
		plain(w, http.StatusNotFound, "not found")
		return
	}
	f, err := os.Open(filepath.Join(s.Dir, "katalog", version, file))
	if err != nil {
		plain(w, http.StatusNotFound, "not found")
		return
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() {
		plain(w, http.StatusNotFound, "not found")
		return
	}
	if isBin {
		ct = "application/octet-stream"
	}
	w.Header().Set("Content-Type", ct)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeContent(w, r, file, fi.ModTime(), f)
}
