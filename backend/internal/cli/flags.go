package cli

import (
	"errors"
	"flag"
	"io"
	"regexp"
	"strings"
)

// newFlags is the FlagSet of one command with the common flags --json and --instance.
// flag's own printing is off: Main prints errors and usage (--help to stdout, errors to stderr).
func newFlags(c *ctx, name string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
	fs.BoolVar(&c.json, "json", c.json, "print one JSON value to stdout")
	fs.StringVar(&c.instanceFlag, "instance", "", "the Katalog instance `url`")
	c.fs = fs
	return fs
}

// parseArgs lets flags and positional arguments mix: "search go channels --language go".
// "--" ends flag parsing. ponytail: a flag value starting with "-" needs the --flag=value form.
// It returns flag.ErrHelp for --help and a usage *Error for a bad flag.
func parseArgs(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, usageErr("%s", err.Error())
		}
		rest := fs.Args()
		if n := len(args) - len(rest); n > 0 && args[n-1] == "--" { // Parse consumed a "--"
			return append(pos, rest...), nil
		}
		if len(rest) == 0 {
			return pos, nil
		}
		pos, args = append(pos, rest[0]), rest[1:]
	}
}

var (
	slugRE    = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	versionRE = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)
)

func isSlug(s string) bool { return len(s) <= 100 && slugRE.MatchString(s) }

// parseKataRef parses "<owner>/<name>[@vX.Y.Z]"; version is "" when absent.
func parseKataRef(s string) (owner, name, version string, err error) {
	ref, version, hasVersion := strings.Cut(s, "@")
	owner, name, ok := strings.Cut(ref, "/")
	if !ok || !isSlug(owner) || !isSlug(name) || (hasVersion && !versionRE.MatchString(version)) {
		return "", "", "", usageErr("invalid kata reference %q: want <owner>/<name> or <owner>/<name>@vX.Y.Z (lowercase)", s)
	}
	return owner, name, version, nil
}

// multiFlag is a repeatable string flag: fs.Var(&m, "met", "…").
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }
