package cli

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// Terminal questions (guided-setup design.md Decisions 2 and 3). Questions go to stderr, answers
// come from stdin, one line each; they are asked only when interactive.

// interactive reports whether stdin and stdout are terminals and the output is for a human.
func (c *ctx) interactive() bool {
	if c.json {
		return false
	}
	if c.Terminal != nil {
		return c.Terminal()
	}
	return isTerminal(c.Stdin) && isTerminal(c.Stdout)
}

// line reads one answer, trimmed. End of input is an error: nobody is there to answer.
func (c *ctx) line() (string, error) {
	if c.in == nil {
		c.in = bufio.NewReader(c.Stdin)
	}
	s, err := c.in.ReadString('\n')
	if err != nil && (s == "" || !errors.Is(err, io.EOF)) {
		return "", failErr("no_answer", "no answer on standard input; nothing more was changed").
			withHint("answer with flags instead, see katalog setup --help")
	}
	return strings.TrimSpace(s), nil
}

// choice is one numbered option of a question. A disabled option is shown with its note but
// cannot be chosen.
type choice struct {
	label, note string
	disabled    bool
}

// choose asks question with numbered options and returns the chosen index; def is the default
// (Enter), -1 for none.
func (c *ctx) choose(question string, options []choice, def int) (int, error) {
	fmt.Fprintln(c.Stderr, question)
	width := 0
	for _, o := range options {
		width = max(width, len(o.label))
	}
	for i, o := range options {
		if o.note == "" {
			fmt.Fprintf(c.Stderr, "  %d) %s\n", i+1, o.label)
		} else {
			fmt.Fprintf(c.Stderr, "  %d) %-*s  %s\n", i+1, width, o.label, o.note)
		}
	}
	for {
		if def >= 0 {
			fmt.Fprintf(c.Stderr, "[%d] ", def+1)
		} else {
			fmt.Fprint(c.Stderr, "> ")
		}
		a, err := c.line()
		if err != nil {
			return 0, err
		}
		if a == "" && def >= 0 {
			return def, nil
		}
		n, err := strconv.Atoi(a)
		switch {
		case err != nil || n < 1 || n > len(options):
			fmt.Fprintf(c.Stderr, "Type a number from 1 to %d.\n", len(options))
		case options[n-1].disabled:
			fmt.Fprintf(c.Stderr, "%s cannot be chosen: %s\n", options[n-1].label, options[n-1].note)
		default:
			return n - 1, nil
		}
	}
}

// ask asks for free text; Enter gives def.
func (c *ctx) ask(question, def string) (string, error) {
	if def != "" {
		fmt.Fprintf(c.Stderr, "%s [%s] ", question, def)
	} else {
		fmt.Fprintf(c.Stderr, "%s ", question)
	}
	a, err := c.line()
	if err != nil || a == "" {
		return def, err
	}
	return a, nil
}

// confirm asks a yes/no question; Enter gives def.
func (c *ctx) confirm(question string, def bool) (bool, error) {
	hint := "[y/N]"
	if def {
		hint = "[Y/n]"
	}
	for {
		fmt.Fprintf(c.Stderr, "%s %s ", question, hint)
		a, err := c.line()
		if err != nil {
			return false, err
		}
		switch strings.ToLower(a) {
		case "":
			return def, nil
		case "y", "yes":
			return true, nil
		case "n", "no":
			return false, nil
		}
		fmt.Fprintln(c.Stderr, "Type y or n.")
	}
}
