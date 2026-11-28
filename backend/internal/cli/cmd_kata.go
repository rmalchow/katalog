package cli

import (
	_ "embed"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"text/template"

	"gitlab.rand0m.me/share/katalog/backend/internal/manifest"
)

//go:embed scaffold.yaml.tmpl
var scaffoldYAML string

//go:embed scaffold-readme.md.tmpl
var scaffoldReadme string

var plainYAML = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9 ._-]*$`)

// yamlScalar leaves plain text alone and double-quotes the rest (a JSON string is a YAML string).
func yamlScalar(s string) string {
	if plainYAML.MatchString(s) && !strings.HasSuffix(s, " ") {
		switch strings.ToLower(s) {
		case "true", "false", "null", "yes", "no", "on", "off", "y", "n":
		default:
			if _, err := strconv.ParseFloat(s, 64); err != nil {
				return s
			}
		}
	}
	return strconv.Quote(s)
}

var (
	scaffoldYAMLTmpl   = template.Must(template.New("yaml").Funcs(template.FuncMap{"yaml": yamlScalar}).Parse(scaffoldYAML))
	scaffoldReadmeTmpl = template.Must(template.New("readme").Parse(scaffoldReadme))
)

func init() {
	commands["kata init"] = command{run: runKataInit, usage: "[dir]\twrite a katalog.yaml and README.md to start a kata"}
	commands["kata star"] = command{run: runKataStar, usage: "<owner>/<name>\tstar a kata and print its number of stars"}
	commands["kata unstar"] = command{run: runKataStar, usage: "<owner>/<name>\tremove your star from a kata"}
	commands["kata validate"] = command{run: runKataValidate, usage: "[dir]\tcheck the kata manifest in dir (default .) the way the server does"}
}

func kataDir(c *ctx, pos []string, cmd string) (string, error) {
	if len(pos) > 1 {
		return "", usageErr("kata %s takes at most one directory", cmd)
	}
	dir := c.Dir
	if len(pos) == 1 {
		dir = pos[0]
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(c.Dir, dir)
		}
	}
	return dir, nil
}

func runKataInit(c *ctx, args []string) error {
	fs := newFlags(c, "kata init")
	title := fs.String("title", "", "kata `title` (default: from the directory name)")
	license := fs.String("license", "", "SPDX `id` of the licence, e.g. MIT")
	language := fs.String("language", "go", "main programming `language`")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	dir, err := kataDir(c, pos, "init")
	if err != nil {
		return err
	}
	for _, n := range manifest.FileNames {
		if _, err := os.Lstat(filepath.Join(dir, n)); err == nil {
			return failErr("exists", "%s already exists", filepath.Join(dir, n))
		}
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	data := struct{ SchemaURL, Title, Author, License, Language string }{
		Title: *title, Author: gitUserName(c, dir), License: *license, Language: *language,
	}
	if data.Title == "" {
		data.Title = titleFromDir(filepath.Base(abs))
	}
	if inst, err := c.instance(""); err == nil && inst != "" {
		data.SchemaURL = inst + "/api/v1/schemas/kata-manifest/v1.json"
	}
	files := []string{"katalog.yaml"}
	if err := writeScaffold(filepath.Join(dir, "katalog.yaml"), scaffoldYAMLTmpl, data, os.O_EXCL); err != nil {
		return err
	}
	switch err := writeScaffold(filepath.Join(dir, "README.md"), scaffoldReadmeTmpl, data, os.O_EXCL); {
	case err == nil:
		files = append(files, "README.md")
	case !errors.Is(err, os.ErrExist): // README.md is kept when present
		return err
	}
	if c.json {
		return c.printJSON(map[string]any{"files": files})
	}
	fmt.Fprintf(c.Stdout, "Wrote %s\n", strings.Join(files, ", "))
	if *license == "" {
		fmt.Fprintln(c.Stdout, "Choose a licence: set `license` in katalog.yaml (or run init with --license).")
	}
	fmt.Fprintln(c.Stdout, "Next: edit katalog.yaml, then katalog kata validate.")
	return nil
}

func writeScaffold(path string, t *template.Template, data any, excl int) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|excl, 0o644)
	if err != nil {
		return err
	}
	if err := t.Execute(f, data); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// titleFromDir turns "go-channels" into "Go channels".
func titleFromDir(name string) string {
	s := strings.TrimSpace(strings.NewReplacer("-", " ", "_", " ").Replace(name))
	if s == "" {
		return "My kata"
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// gitUserName is "git config user.name" in dir, or "Your Name" when git or the setting is missing.
func gitUserName(c *ctx, dir string) string {
	cmd := exec.CommandContext(c.Ctx, "git", "config", "user.name")
	cmd.Dir = dir
	if out, err := cmd.Output(); err == nil {
		if n := strings.TrimSpace(string(out)); n != "" {
			return n
		}
	}
	return "Your Name"
}

func runKataValidate(c *ctx, args []string) error {
	fs := newFlags(c, "kata validate")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	dir, err := kataDir(c, pos, "validate")
	if err != nil {
		return err
	}
	m, err := manifest.Load(os.DirFS(dir))
	if err != nil {
		var errs manifest.Errors
		if !errors.As(err, &errs) {
			return err
		}
		if c.json { // this object is stdout's one value; finish adds no envelope after it
			if err := c.printJSON(map[string]any{"valid": false, "errors": errs}); err != nil {
				return err
			}
		} else {
			for _, e := range errs {
				fmt.Fprintln(c.Stderr, e.Error())
			}
		}
		return failErr("invalid_manifest", "%d problem(s) in the kata manifest", len(errs))
	}
	if c.json {
		return c.printJSON(map[string]any{"valid": true, "file": m.File})
	}
	fmt.Fprintf(c.Stdout, "%s is valid: %s, %d objectives (working tree; commit everything before tagging)\n", m.File, m.Title, len(m.Objectives))
	return nil
}

// runKataStar serves both kata star and kata unstar; the command name picks PUT or DELETE.
func runKataStar(c *ctx, args []string) error {
	cmd, method := "kata star", http.MethodPut
	if c.name == "kata unstar" {
		cmd, method = "kata unstar", http.MethodDelete
	}
	fs := newFlags(c, cmd)
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("%s takes one kata reference <owner>/<name>", cmd)
	}
	owner, name, _, err := parseKataRef(pos[0])
	if err != nil || strings.Contains(pos[0], "@") {
		return usageErr("invalid kata reference %q: want <owner>/<name> (lowercase)", pos[0])
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	var out struct {
		Stars   int  `json:"stars"`
		Starred bool `json:"starred"`
	}
	if err := s.do(c.Ctx, method, "/api/v1/katas/"+owner+"/"+name+"/star", nil, nil, &out); err != nil {
		return err
	}
	if c.json {
		return c.printJSON(out)
	}
	verb := "Starred"
	if !out.Starred {
		verb = "Unstarred"
	}
	fmt.Fprintf(c.Stdout, "%s %s/%s: %d %s\n", verb, owner, name, out.Stars, map[bool]string{true: "star", false: "stars"}[out.Stars == 1])
	return nil
}
