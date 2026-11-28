package cli

import (
	"bufio"
	"fmt"
	"net/http"
	"net/url"
	"strings"
)

func init() {
	commands["attempt abandon"] = command{run: runAttemptAbandon, usage: "<attempt> [--yes]\tgive up an attempt: deleted for good if nothing was submitted (after typing its name), otherwise hidden from your lists"}
	commands["attempt restore"] = command{run: runAttemptRestore, usage: "<attempt>\tbring an abandoned attempt back into your lists"}
}

// runAttemptAbandon is attempt-abandon design.md Decision 6: an attempt without submissions is
// deleted (DELETE /api/v1/attempts/{id}) after the learner typed its name; one with submissions is
// abandoned (PUT …/abandoned), which hides it and can be undone, so it asks nothing.
func runAttemptAbandon(c *ctx, args []string) error {
	fs := newFlags(c, "attempt abandon")
	yes := fs.Bool("yes", false, "delete an attempt without submissions without asking (for agents and scripts)")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("attempt abandon takes one attempt name or id")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, err := c.findAttempt(s, pos[0])
	if err != nil {
		return err
	}
	path := "/api/v1/attempts/" + url.PathEscape(a.ID)
	if a.SubmissionCount > 0 {
		if a.AbandonedAt != nil {
			return c.abandonDone(a, false, fmt.Sprintf("The attempt %s was already abandoned.", a.Name))
		}
		if err := s.do(c.Ctx, http.MethodPut, path+"/abandoned", nil, nil, nil); err != nil {
			return err
		}
		return c.abandonDone(a, false, fmt.Sprintf("Abandoned the attempt %s: it has %s, so it is hidden from your lists instead of deleted. "+
			"Undo with: katalog attempt restore %s", a.Name, plural(a.SubmissionCount, "submission"), a.Name))
	}
	if !*yes {
		if !isTerminal(c.Stdin) {
			return usageErr("attempt abandon needs --yes when stdin is not a terminal (the attempt has no submissions and would be deleted)")
		}
		fmt.Fprintf(c.Stderr, "Nothing was submitted in %s, so abandoning deletes it and its repository for good.\nType %s to delete it: ", a.Name, a.Name)
		line, _ := bufio.NewReader(c.Stdin).ReadString('\n')
		if strings.TrimSpace(line) != a.Name {
			return failErr("not_confirmed", "not confirmed; nothing was deleted")
		}
	}
	if err := s.do(c.Ctx, http.MethodDelete, path, nil, nil, nil); err != nil {
		return err
	}
	return c.abandonDone(a, true, fmt.Sprintf("Deleted the attempt %s (nothing was submitted). Local clones are untouched; remove them by hand.", a.Name))
}

func (c *ctx) abandonDone(a attemptItem, deleted bool, msg string) error {
	if c.json {
		return c.printJSON(map[string]any{"id": a.ID, "name": a.Name, "deleted": deleted, "abandoned": !deleted})
	}
	fmt.Fprintln(c.Stdout, msg)
	return nil
}

func runAttemptRestore(c *ctx, args []string) error {
	fs := newFlags(c, "attempt restore")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return usageErr("attempt restore takes one attempt name or id")
	}
	s, err := c.session(true)
	if err != nil {
		return err
	}
	a, err := c.findAttempt(s, pos[0])
	if err != nil {
		return err
	}
	if a.AbandonedAt != nil {
		if err := s.do(c.Ctx, http.MethodDelete, "/api/v1/attempts/"+url.PathEscape(a.ID)+"/abandoned", nil, nil, nil); err != nil {
			return err
		}
	}
	if c.json {
		return c.printJSON(map[string]any{"id": a.ID, "name": a.Name, "abandoned": false})
	}
	if a.AbandonedAt == nil {
		fmt.Fprintf(c.Stdout, "The attempt %s is not abandoned.\n", a.Name)
		return nil
	}
	fmt.Fprintf(c.Stdout, "Restored the attempt %s: it is back in your lists.\n", a.Name)
	return nil
}
