package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
)

// harness is a coding agent the CLI can start (guided-setup design.md Decision 4). The table is
// the CLI's own: an instance never names a program to run.
type harness struct {
	id      string // the --harness value and the agent definition's name
	ref     string // the platform agent definition, "katalog/<id>"
	title   string
	command string
	install string // the vendor's install line, shown when it is missing
}

// harnessNone is the --harness value for "start nothing".
const harnessNone = "none"

var harnesses = []harness{
	{id: "claude-code", ref: "katalog/claude-code", title: "Claude Code", command: "claude",
		install: "curl -fsSL https://claude.ai/install.sh | bash"},
	{id: "codex", ref: "katalog/codex", title: "Codex", command: "codex",
		install: "npm install -g @openai/codex"},
	{id: "opencode", ref: "katalog/opencode", title: "opencode", command: "opencode",
		install: "curl -fsSL https://opencode.ai/install | bash"},
}

// harnessFor is the table entry for a --harness value or an agent ref; ok is false for "none"
// and for agents not in the table.
func harnessFor(v string) (harness, bool) {
	for _, h := range harnesses {
		if v == h.id || v == h.ref {
			return h, true
		}
	}
	return harness{}, false
}

// find is the harness binary's path, "" when it is not installed: on PATH, and for Claude Code
// also its local install ~/.claude/local/claude.
func (h harness) find(getenv func(string) string) string {
	if p, err := exec.LookPath(h.command); err == nil {
		return p
	}
	if h.id == "claude-code" {
		if home, err := homeDir(getenv); err == nil {
			p := filepath.Join(home, ".claude", "local", "claude")
			if fi, err := os.Stat(p); err == nil && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
				return p
			}
		}
	}
	return ""
}

// startArgs is the argv and extra environment that start h in ws with the first message msg;
// hostDir is the instance's folder of the base ("" outside the layout).
func (h harness) startArgs(path, ws, hostDir, msg string) (argv, env []string) {
	argv = []string{path}
	switch h.id {
	case "codex":
		if hostDir != "" {
			argv = append(argv, "--add-dir", hostDir)
		}
		argv = append(argv, msg)
	case "opencode":
		argv = append(argv, "--prompt", msg)
		if p := filepath.Join(ws, opencodeLocal); exists(p) {
			env = append(env, "OPENCODE_CONFIG="+p)
		}
	default:
		argv = append(argv, msg)
	}
	return argv, env
}

// First messages (design.md Decision 9): fixed texts, never from the instance.
const firstMessageNew = "I just set up this Katalog workspace. Help me find my first kata."

func firstMessageContinue(attempt string) string {
	return fmt.Sprintf("Let's continue my attempt %s.", attempt)
}

// firstMessage continues the open attempt with the most recent activity, else finds a first kata.
// Failing to list attempts is not fatal: the harness still starts.
func (c *ctx) firstMessage(s *session, created bool) string {
	if created {
		return firstMessageNew
	}
	_, items, err := listAttempts(s, "open", "")
	if err != nil || len(items) == 0 {
		return firstMessageNew
	}
	last := items[0]
	for _, a := range items[1:] {
		if a.LastActivityAt.After(last.LastActivityAt) {
			last = a
		}
	}
	return firstMessageContinue(last.Name)
}

// startHarness opens the editor and replaces the process with h in ws. It returns only on
// failure: a vanished binary is exit 1 with the katalog learn line.
func (c *ctx) startHarness(h harness, ws, hostDir, editor, msg string) error {
	path := h.find(c.Getenv)
	if path == "" {
		return failErr("harness_missing", "%s (%s) is not installed; nothing was started", h.title, h.command).
			withHint("install it with: %s, then run: %s learn", h.install, progName)
	}
	c.openEditor(editor, ws)
	fmt.Fprintf(c.Stdout, "Starting %s.\n", h.title)
	argv, extra := h.startArgs(path, ws, hostDir, msg)
	if c.Exec == nil {
		return failErr("error", "cannot start %s here", h.title)
	}
	if err := c.Exec(path, argv, append(os.Environ(), extra...), ws); err != nil {
		return failErr("harness_failed", "starting %s failed: %s", h.title, err).withHint("run: %s learn", progName)
	}
	return nil
}
