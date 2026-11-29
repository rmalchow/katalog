package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Permission entries and folder trust (guided-setup design.md Decisions 6 and 7). Every file here
// belongs to a harness or the learner: the CLI adds what is missing, keeps every other key and
// entry as it was, and writes atomically with the file's mode.

// grantCommands is the fixed list, as shown before the question.
const grantCommands = "run katalog; git status, diff, log, show; git add, commit; git pull --ff-only; git push origin main"

// claudeAllow are the Claude Code rules; "git push origin main" is exact, not a prefix.
var claudeAllow = []string{
	"Bash(katalog:*)",
	"Bash(git status:*)", "Bash(git diff:*)", "Bash(git log:*)", "Bash(git show:*)",
	"Bash(git add:*)", "Bash(git commit:*)", "Bash(git pull --ff-only:*)",
	"Bash(git push origin main)",
}

// opencodeBash are the same commands as opencode bash patterns.
var opencodeBash = []string{
	"katalog *",
	"git status*", "git diff*", "git log*", "git show*",
	"git add*", "git commit*", "git pull --ff-only*",
	"git push origin main",
}

const (
	claudeLocal   = ".claude/settings.local.json"
	opencodeLocal = ".katalog/local/opencode.json"
)

// grantText is the list shown before the grant question for h, hostDir being the folder of the
// base the links reach.
func grantText(h harness, hostDir string) string {
	if h.id == "codex" {
		return fmt.Sprintf("Let Codex work in this workspace without asking whether to trust it, and reach your attempts\n"+
			"and katas under %s (it still asks before pushing or using the network)", hostDir)
	}
	return fmt.Sprintf("Let %s do these in this workspace without asking each time:\n  %s;\n  reach your attempts and katas under %s\n"+
		"  (anything else, such as editing files, running tests or installing packages, it still asks you)", h.title, grantCommands, hostDir)
}

// writeGrants writes h's permission entries into ws (nothing for Codex) and reports the file
// changed, "" when nothing was written.
func writeGrants(h harness, ws, hostDir string) (string, error) {
	switch h.id {
	case "claude-code":
		changed, err := mergeJSONFile(filepath.Join(ws, claudeLocal), 0o644, func(doc *jsonObject) error {
			perms, err := doc.object("permissions")
			if err != nil {
				return err
			}
			if err := perms.appendStrings("allow", claudeAllow...); err != nil {
				return err
			}
			if hostDir != "" {
				if err := perms.appendStrings("additionalDirectories", hostDir); err != nil {
					return err
				}
			}
			return doc.setObject("permissions", perms)
		})
		if err != nil {
			return "", err
		}
		if err := excludeLocally(ws, claudeLocal); err != nil {
			return "", err
		}
		if changed {
			return claudeLocal, nil
		}
	case "opencode":
		changed, err := mergeJSONFile(filepath.Join(ws, opencodeLocal), 0o644, func(doc *jsonObject) error {
			perm, err := doc.object("permission")
			if err != nil {
				return err
			}
			bash, err := perm.object("bash")
			if err != nil {
				return err
			}
			for _, p := range opencodeBash {
				if err := bash.setDefault(p, `"allow"`); err != nil {
					return err
				}
			}
			if err := perm.setObject("bash", bash); err != nil {
				return err
			}
			if hostDir != "" {
				ext, err := perm.object("external_directory")
				if err != nil {
					return err
				}
				if err := ext.setDefault(filepath.Join(hostDir, "*"), `"allow"`); err != nil {
					return err
				}
				if err := perm.setObject("external_directory", ext); err != nil {
					return err
				}
			}
			return doc.setObject("permission", perm)
		})
		if err != nil {
			return "", err
		}
		if changed {
			return opencodeLocal, nil
		}
	}
	return "", nil
}

// excludeLocally adds rel to the clone's .git/info/exclude unless a line already names it.
func excludeLocally(ws, rel string) error {
	gitDir := filepath.Join(ws, ".git")
	if fi, err := os.Stat(gitDir); err != nil || !fi.IsDir() {
		return nil // not a plain clone (worktree, --separate-git-dir): leave it to the harness
	}
	p := filepath.Join(gitDir, "info", "exclude")
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return failErr("error", "%s", err)
	}
	for _, l := range strings.Split(string(b), "\n") {
		if t := strings.TrimSpace(l); t == rel || t == "/"+rel {
			return nil
		}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	b = append(b, "/"+rel+"\n"...)
	return writeFileKeepMode(p, b, 0o644)
}

// trustFolder marks ws as trusted for h (Claude Code, Codex); it reports whether it wrote. An
// unusable Claude Code file is a warning, never a failure: the trust dialog then shows once.
func (c *ctx) trustFolder(h harness, ws string) (bool, error) {
	switch h.id {
	case "claude-code":
		p, err := claudeUserConfig(c.Getenv)
		if err != nil {
			return false, err
		}
		changed, err := trustClaude(p, ws)
		if err != nil {
			c.warn("%s left unchanged (%s); Claude Code will ask once whether to trust the folder", p, err)
			return false, nil
		}
		return changed, nil
	case "codex":
		p, err := codexConfig(c.Getenv)
		if err != nil {
			return false, err
		}
		return trustCodex(p, ws)
	}
	return false, nil
}

// claudeUserConfig is $CLAUDE_CONFIG_DIR/.claude.json, else ~/.claude.json.
func claudeUserConfig(getenv func(string) string) (string, error) {
	if d := getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return filepath.Join(d, ".claude.json"), nil
	}
	home, err := homeDir(getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude.json"), nil
}

// codexConfig is $CODEX_HOME/config.toml, else ~/.codex/config.toml.
func codexConfig(getenv func(string) string) (string, error) {
	if d := getenv("CODEX_HOME"); d != "" {
		return filepath.Join(d, "config.toml"), nil
	}
	home, err := homeDir(getenv)
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".codex", "config.toml"), nil
}

// trustClaude sets projects[ws].hasTrustDialogAccepted to true in the Claude Code file p and
// nothing else; already true: no write. Every other value keeps its bytes.
func trustClaude(p, ws string) (bool, error) {
	return mergeJSONFile(p, 0o600, func(doc *jsonObject) error {
		projects, err := doc.object("projects")
		if err != nil {
			return err
		}
		proj, err := projects.object(ws)
		if err != nil {
			return err
		}
		if v, ok := proj.get("hasTrustDialogAccepted"); ok && bytes.Equal(bytes.TrimSpace(v), []byte("true")) {
			return nil
		}
		proj.set("hasTrustDialogAccepted", json.RawMessage("true"))
		if err := projects.setObject(ws, proj); err != nil {
			return err
		}
		return doc.setObject("projects", projects)
	})
}

// codexMarker starts the comment line above each table the CLI appends, so the uninstall script
// of this client (katalog or katalog-dev) can remove exactly those and leave the other client's.
const codexMarker = "# added by " + progName + " for "

// trustCodex appends a marked trusted-project table for ws to the Codex file p when it has no
// table for ws. The CLI never rewrites TOML it did not write.
func trustCodex(p, ws string) (bool, error) {
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, failErr("error", "%s", err)
	}
	key := tomlString(ws)
	for _, l := range strings.Split(string(b), "\n") {
		t := strings.TrimSpace(l)
		if t == "[projects."+key+"]" || t == "[projects.'"+ws+"']" {
			return false, nil
		}
	}
	if len(b) > 0 && b[len(b)-1] != '\n' {
		b = append(b, '\n')
	}
	if len(b) > 0 {
		b = append(b, '\n')
	}
	b = append(b, fmt.Sprintf("%s%s\n[projects.%s]\ntrust_level = \"trusted\"\n", codexMarker, ws, key)...)
	if err := writeFileKeepMode(p, b, 0o600); err != nil {
		return false, err
	}
	return true, nil
}

// tomlString is s as a TOML basic string.
func tomlString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// mergeJSONFile applies fn to the JSON object in p (missing: {}) and writes it back when fn
// changed it. A file that is not a JSON object is left untouched and is an error.
func mergeJSONFile(p string, newMode os.FileMode, fn func(*jsonObject) error) (bool, error) {
	b, err := os.ReadFile(p)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, failErr("error", "%s", err)
	}
	if len(bytes.TrimSpace(b)) == 0 {
		b = []byte("{}")
	}
	doc, err := parseJSONObject(b)
	if err != nil {
		return false, failErr("invalid_file", "%s: %s; left unchanged", p, err)
	}
	if err := fn(doc); err != nil {
		return false, failErr("invalid_file", "%s: %s; left unchanged", p, err)
	}
	if !doc.changed {
		return false, nil
	}
	return true, writeFileKeepMode(p, append(doc.render(0), '\n'), newMode)
}

// writeFileKeepMode replaces p atomically (following a symlink to its target), keeping its mode;
// a new file gets newMode and its directory is created.
func writeFileKeepMode(p string, b []byte, newMode os.FileMode) error {
	if real, err := filepath.EvalSymlinks(p); err == nil {
		p = real
	}
	mode := newMode
	if fi, err := os.Stat(p); err == nil {
		mode = fi.Mode().Perm()
	} else if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return failErr("mkdir", "%s", err)
	}
	return writeFileAtomic(filepath.Dir(p), filepath.Base(p), b, mode)
}

// jsonObject is a JSON object whose members keep their order and their values' exact bytes;
// render writes it as JSON.stringify(v, null, 2) does, so a file in that format changes only
// where a value was set.
type jsonObject struct {
	keys    []string
	vals    map[string]json.RawMessage
	changed bool
	// Members set from a changed sub-object or array are rendered from it, at their depth.
	subs map[string]*jsonObject
	arrs map[string][]json.RawMessage
}

func parseJSONObject(b []byte) (*jsonObject, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if t != json.Delim('{') {
		return nil, errors.New("not a JSON object")
	}
	o := &jsonObject{vals: map[string]json.RawMessage{}}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, err
		}
		k, _ := t.(string)
		var v json.RawMessage
		if err := dec.Decode(&v); err != nil {
			return nil, err
		}
		if _, dup := o.vals[k]; !dup {
			o.keys = append(o.keys, k)
		}
		o.vals[k] = v
	}
	if _, err := dec.Token(); err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, errors.New("data after the JSON object")
	}
	return o, nil
}

func (o *jsonObject) get(k string) (json.RawMessage, bool) {
	v, ok := o.vals[k]
	return v, ok
}

// set replaces or appends k.
func (o *jsonObject) set(k string, v json.RawMessage) {
	if _, ok := o.vals[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.vals[k], o.changed = v, true
}

// setDefault sets k to v only when k is missing.
func (o *jsonObject) setDefault(k, v string) error {
	if _, ok := o.vals[k]; !ok {
		o.set(k, json.RawMessage(v))
	}
	return nil
}

// object is member k as an object (missing: empty); another type is an error.
func (o *jsonObject) object(k string) (*jsonObject, error) {
	v, ok := o.vals[k]
	if !ok || bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		return &jsonObject{vals: map[string]json.RawMessage{}}, nil
	}
	sub, err := parseJSONObject(v)
	if err != nil {
		return nil, fmt.Errorf("%q is not an object", k)
	}
	return sub, nil
}

// setObject stores sub as member k when sub changed.
func (o *jsonObject) setObject(k string, sub *jsonObject) error {
	if sub.changed {
		o.set(k, nil) // rendered from sub
		if o.subs == nil {
			o.subs = map[string]*jsonObject{}
		}
		o.subs[k] = sub
	}
	return nil
}

// appendStrings appends to the string array k (missing: empty) each of add it does not contain.
func (o *jsonObject) appendStrings(k string, add ...string) error {
	var arr []json.RawMessage
	if v, ok := o.vals[k]; ok && !bytes.Equal(bytes.TrimSpace(v), []byte("null")) {
		if err := json.Unmarshal(v, &arr); err != nil {
			return fmt.Errorf("%q is not an array", k)
		}
	}
	have := map[string]bool{}
	for _, e := range arr {
		var s string
		if json.Unmarshal(e, &s) == nil {
			have[s] = true
		}
	}
	grew := false
	for _, s := range add {
		if !have[s] {
			q, _ := json.Marshal(s)
			arr, have[s], grew = append(arr, q), true, true
		}
	}
	if grew {
		o.set(k, nil)
		if o.arrs == nil {
			o.arrs = map[string][]json.RawMessage{}
		}
		o.arrs[k] = arr
	}
	return nil
}

func (o *jsonObject) render(depth int) []byte {
	if len(o.keys) == 0 {
		return []byte("{}")
	}
	pad := strings.Repeat("  ", depth+1)
	var b bytes.Buffer
	b.WriteString("{\n")
	for i, k := range o.keys {
		q, _ := json.Marshal(k)
		b.WriteString(pad)
		b.Write(q)
		b.WriteString(": ")
		switch {
		case o.subs[k] != nil:
			b.Write(o.subs[k].render(depth + 1))
		case o.arrs[k] != nil:
			arr := o.arrs[k]
			b.WriteString("[\n")
			for j, e := range arr {
				b.WriteString(pad + "  ")
				b.Write(e)
				if j < len(arr)-1 {
					b.WriteByte(',')
				}
				b.WriteByte('\n')
			}
			b.WriteString(pad + "]")
		default:
			b.Write(o.vals[k])
		}
		if i < len(o.keys)-1 {
			b.WriteByte(',')
		}
		b.WriteByte('\n')
	}
	b.WriteString(strings.Repeat("  ", depth) + "}")
	return b.Bytes()
}
