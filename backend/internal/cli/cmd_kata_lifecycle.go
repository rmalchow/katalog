package cli

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	commands["kata rename"] = command{run: runKataRename, usage: "[<owner>/<name>] <new name>\trename a kata (default: the kata of this folder) and update this clone's origin"}
	commands["kata delete"] = command{run: runKataDelete, usage: "<owner>/<name>\tdelete a draft kata after typing its name (--yes: without asking)"}
}

// kataPage is the web page of a kata on inst.
func kataPage(inst, owner, name string) string {
	return strings.TrimRight(inst, "/") + "/katas/" + owner + "/" + name
}

func runKataRename(c *ctx, args []string) error {
	fs := newFlags(c, "kata rename")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) < 1 || len(pos) > 2 {
		return usageErr("kata rename takes [<owner>/<name>] and the new name")
	}
	newName := pos[len(pos)-1]
	if !isSlug(newName) {
		return usageErr("invalid kata name %q: lowercase letters, digits and single dashes", newName)
	}
	var owner, name string
	if len(pos) == 2 {
		if owner, name, _, err = parseKataRef(pos[0]); err != nil || strings.Contains(pos[0], "@") {
			return usageErr("invalid kata reference %q: want <owner>/<name> (lowercase)", pos[0])
		}
	}

	s, err := c.session(true)
	if err != nil {
		return err
	}
	top, oOwner, oName, err := c.originRepo(s.instance, c.Dir)
	if len(pos) == 1 {
		if err != nil {
			return err
		}
		if oOwner == "" {
			return failErr("not_in_kata", "this folder is not a clone of a kata on %s (not_in_kata)", s.instance).
				withHint("run this inside the kata's clone, or pass the kata: katalog kata rename <owner>/<name> %s", newName)
		}
		owner, name = oOwner, oName
	}
	// ponytail: in the by-reference form a failed probe (no git) just means no origin to update.
	updateOrigin := err == nil && oOwner == owner && oName == name

	var raw json.RawMessage
	if err := s.do(c.Ctx, http.MethodPatch, "/api/v1/katas/"+owner+"/"+name, nil, map[string]string{"name": newName}, &raw); err != nil {
		return err
	}
	var k struct {
		Owner    string `json:"owner"`
		Name     string `json:"name"`
		CloneURL string `json:"cloneUrl"`
		ShortURL string `json:"shortUrl"`
	}
	if err := json.Unmarshal(raw, &k); err != nil || k.CloneURL == "" {
		return unreachableErr("unexpected kata answer: %v", err)
	}
	if updateOrigin {
		if err := c.gitStream(top, "remote", "set-url", "origin", k.CloneURL); err != nil {
			return err
		}
	}
	if c.json {
		return c.printJSON(raw)
	}
	fmt.Fprintf(c.Stdout, "Renamed %s/%s to %s/%s.\n", owner, name, k.Owner, k.Name)
	fmt.Fprintf(c.Stdout, "Page:       %s\n", kataPage(s.instance, k.Owner, k.Name))
	if k.ShortURL != "" {
		fmt.Fprintf(c.Stdout, "Short link: %s\n", k.ShortURL)
	}
	if updateOrigin {
		fmt.Fprintf(c.Stdout, "Updated origin to %s.\n", k.CloneURL)
		fmt.Fprintf(c.Stdout, "The folder %s/ keeps its name.\n", filepath.Base(top))
	}
	return nil
}

// isTerminal reports whether r (a reader or writer) is a character device (a terminal), the way os.Stdin is one.
func isTerminal(r any) bool {
	f, ok := r.(interface{ Stat() (os.FileInfo, error) })
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

func runKataDelete(c *ctx, args []string) error {
	fs := newFlags(c, "kata delete")
	yes := fs.Bool("yes", false, "delete without asking (for agents and scripts)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("kata delete takes one kata reference <owner>/<name>")
	}
	owner, name, _, err := parseKataRef(pos[0])
	if err != nil || strings.Contains(pos[0], "@") {
		return usageErr("invalid kata reference %q: want <owner>/<name> (lowercase)", pos[0])
	}
	if !*yes && !isTerminal(c.Stdin) {
		return usageErr("kata delete needs --yes when stdin is not a terminal")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	if !*yes {
		fmt.Fprintf(c.Stderr, "Type %s to delete the draft %s/%s: ", name, owner, name)
		line, _ := bufio.NewReader(c.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != name {
			return failErr("not_confirmed", "not confirmed; nothing was deleted")
		}
	}
	if err := s.do(c.Ctx, http.MethodDelete, "/api/v1/katas/"+owner+"/"+name, nil, nil, nil); err != nil {
		var e *Error
		if errors.As(err, &e) && e.Code == "kata_published" {
			e.Message = fmt.Sprintf("%s/%s is published and cannot be deleted. Make it private on its kata page: %s", owner, name, kataPage(s.instance, owner, name))
		}
		return err
	}
	if c.json {
		return c.printJSON(map[string]any{"owner": owner, "name": name, "deleted": true})
	}
	fmt.Fprintf(c.Stdout, "Deleted the draft %s/%s. Local clones are untouched; remove them by hand.\n", owner, name)
	return nil
}
