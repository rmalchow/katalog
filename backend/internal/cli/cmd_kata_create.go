package cli

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	commands["kata create"] = command{run: runKataCreate, usage: "<name>\tcreate a draft kata on the instance and clone it (or --here: add it as origin)"}
}

func runKataCreate(c *ctx, args []string) error {
	fs := newFlags(c, "kata create")
	owner := fs.String("owner", "", "create the kata for this `owner` (admins: katalog) instead of yourself")
	here := fs.Bool("here", false, "add the kata as origin of the git repository in the current directory instead of cloning")
	noEditor := fs.Bool("no-editor", false, "do not open the remembered editor on the clone")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("kata create takes one kata name")
	}
	name := pos[0]
	if !isSlug(name) {
		return usageErr("invalid kata name %q: lowercase letters, digits and single dashes", name)
	}
	if *owner != "" && !isSlug(*owner) {
		return usageErr("invalid owner %q", *owner)
	}

	s, err := c.session(true)
	if err != nil {
		return err
	}
	// Check the local side first, so a refusal creates nothing on the server. With a base the
	// clone goes into the owner's katas folder of the local layout (local-layout Decision 6).
	target, top := filepath.Join(c.Dir, name), ""
	if l, ok, err := c.knownLayout(s); err != nil {
		return err
	} else if ok && !*here {
		o := *owner
		if o == "" {
			o = s.entry.Handle
		}
		target = filepath.Join(l.katas(o), name)
	}
	if *here {
		out, err := c.quietGit(c.Dir, "rev-parse", "--show-toplevel")
		if err != nil {
			if isGitMissing(err) {
				return err
			}
			return failErr("not_a_repository", "%s is not in a git repository", c.Dir).withHint("run git init first, or leave out --here to clone")
		}
		top = strings.TrimSpace(out)
		if _, err := c.quietGit(top, "remote", "get-url", "origin"); err == nil {
			return failErr("exists", "this repository already has an origin").withHint("leave out --here to clone the kata into ./%s", name)
		}
	} else if exists(target) {
		return failErr("exists", "%s already exists", target)
	}

	body := map[string]string{"name": name}
	if *owner != "" {
		body["owner"] = *owner
	}
	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPost, "/api/v1/katas", nil, body, &raw); err != nil {
		return err
	}
	var k struct {
		Owner    string `json:"owner"`
		Name     string `json:"name"`
		CloneURL string `json:"cloneUrl"`
	}
	if err := json.Unmarshal(raw, &k); err != nil {
		return unreachableErr("unexpected kata answer: %s", err)
	}
	if !c.json {
		fmt.Fprintf(c.Stdout, "Created draft kata %s/%s.\n", k.Owner, k.Name)
	}
	origin := originOf(s.instance)
	if *here {
		if err := c.gitStream(top, "remote", "add", "origin", k.CloneURL); err != nil {
			return err
		}
		if err := c.configureHelper(top, origin); err != nil {
			return err
		}
	} else {
		if _, err := s.fresh(c.Ctx, false); err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return failErr("mkdir", "%s", err)
		}
		if err := c.cloneRepo(origin, k.CloneURL, target); err != nil {
			return err
		}
	}
	if c.json {
		out, err := withFields(raw, map[string]any{"editorOpened": !*here && c.openWork(s, target, *noEditor)})
		if err != nil {
			return err
		}
		return c.printJSON(out)
	}
	if !*here {
		c.openWork(s, target, *noEditor)
	}
	first := "cd " + c.relPath(target) + " && katalog kata init"
	if *here {
		first = "katalog kata init (unless katalog.yaml exists)"
	}
	fmt.Fprintf(c.Stdout, "Next: %s, then commit, git push origin main,\n      git tag v1.0.0 && git push origin v1.0.0 to publish.\n", first)
	return nil
}
