package cli

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
)

// Editors (guided-setup design.md Decision 5). An editor is remembered as its command name, as
// "open -a <App>" for a macOS application, or "none".

const editorNone = "none"

// guiEditors are started detached on the workspace; every other editor is a terminal editor,
// which is remembered but not started (the terminal goes to the harness).
var guiEditors = []string{"code", "cursor", "windsurf", "zed", "subl", "idea", "goland", "pycharm", "webstorm"}

var pathEditors = append(slices.Clone(guiEditors), "nvim", "vim", "emacs")

// macApps are looked for in /Applications on macOS, started with open -a.
var macApps = []string{"Visual Studio Code", "Cursor", "Zed"}

var editorTitles = map[string]string{"code": "VS Code", "cursor": "Cursor", "windsurf": "Windsurf", "zed": "Zed",
	"subl": "Sublime Text", "idea": "IntelliJ IDEA", "goland": "GoLand", "pycharm": "PyCharm", "webstorm": "WebStorm",
	"nvim": "Neovim", "vim": "vim", "emacs": "Emacs"}

// isGUIEditor: a GUI editor command or a macOS application.
func isGUIEditor(e string) bool {
	return slices.Contains(guiEditors, filepath.Base(e)) || strings.HasPrefix(e, "open -a ")
}

// editorTitle is how an editor is shown: "VS Code (code)".
func editorTitle(e string) string {
	if app, ok := strings.CutPrefix(e, "open -a "); ok {
		return app
	}
	if t := editorTitles[filepath.Base(e)]; t != "" && t != e {
		return t + " (" + e + ")"
	}
	return e
}

// editorCandidates are the editors found, in order: $VISUAL, $EDITOR, then those on PATH, then
// macOS applications; duplicates dropped.
func editorCandidates(getenv func(string) string) []string {
	var out []string
	add := func(e string) {
		if e != "" && !slices.Contains(out, e) {
			out = append(out, e)
		}
	}
	for _, v := range []string{"VISUAL", "EDITOR"} {
		if f := strings.Fields(getenv(v)); len(f) > 0 {
			if _, err := exec.LookPath(f[0]); err == nil {
				add(filepath.Base(f[0]))
			}
		}
	}
	for _, e := range pathEditors {
		if _, err := exec.LookPath(e); err == nil {
			add(e)
		}
	}
	if runtime.GOOS == "darwin" {
		for _, app := range macApps {
			if exists(filepath.Join("/Applications", app+".app")) {
				add("open -a " + app)
			}
		}
	}
	return out
}

// defaultEditor is the first GUI editor among the candidates, else none.
func defaultEditor(cands []string) string {
	for _, e := range cands {
		if isGUIEditor(e) {
			return e
		}
	}
	return editorNone
}

// openEditor starts a GUI editor on ws, detached: output discarded, not waited for. A terminal
// editor or none starts nothing; a failure is a warning. It reports whether it started one.
func (c *ctx) openEditor(e, ws string) bool {
	if e == "" || e == editorNone || !isGUIEditor(e) {
		return false
	}
	var cmd *exec.Cmd
	if app, ok := strings.CutPrefix(e, "open -a "); ok {
		cmd = exec.Command("open", "-a", app, ws)
	} else {
		cmd = exec.Command(e, ws)
	}
	cmd.Dir = ws
	if err := cmd.Start(); err != nil {
		c.warn("could not open %s: %s", editorTitle(e), err)
		return false
	}
	go cmd.Wait() //nolint:errcheck // reap it if the CLI is still running; its result does not matter
	return true
}

// openWork opens the editor remembered for the instance on dir, the folder start, resume or kata
// create just cloned or updated (editor-opens-work design.md): a GUI editor detached, also without
// a terminal; a terminal editor only named; nothing without one, with none or with --no-editor
// (no). It never guesses an editor. It reports editorOpened.
func (c *ctx) openWork(s *session, dir string, no bool) bool {
	if no {
		return false
	}
	mem, err := instanceSettings(s.dir, s.instance)
	if err != nil {
		c.warn("editor not opened: %s", err)
		return false
	}
	e := mem.Editor
	if e == "" || e == editorNone {
		return false
	}
	if !isGUIEditor(e) {
		if !c.json {
			fmt.Fprintf(c.Stdout, "Open it yourself with: %s %s\n", e, dir)
		}
		return false
	}
	if !c.openEditor(e, dir) {
		return false
	}
	if !c.json {
		rel := c.relPath(dir)
		if rel == "." {
			rel = dir
		}
		fmt.Fprintf(c.Stdout, "Opening %s on %s.\n", editorTitle(e), rel)
	}
	return true
}
