// Package cli is the katalog command-line client: login, git credentials, attempts, reviews and kata authoring against a Katalog instance.
package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"runtime/debug"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"gitlab.rand0m.me/share/katalog/backend/internal/release"
)

// Env is everything the CLI takes from the outside world, so tests can replace all of it.
type Env struct {
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	Getenv         func(string) string
	Dir            string // working directory
	Browser        func(url string) error
	Now            func() time.Time
	Ctx            context.Context
	// Terminal reports whether stdin and stdout are terminals (guided-setup: questions are asked
	// and a harness is started only then); nil detects it from Stdin and Stdout.
	Terminal func() bool
	// Exec replaces the process with path (argv, env) in dir: the harness start. It returns only
	// on failure.
	Exec func(path string, argv, env []string, dir string) error
}

// OS is the real environment.
func OS() Env {
	dir, err := os.Getwd()
	if err != nil {
		dir = "."
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	go func() { <-ctx.Done(); stop() }() // a second Ctrl-C kills the process the default way
	return Env{
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
		Getenv: os.Getenv, Dir: dir, Browser: openBrowser, Now: time.Now, Ctx: ctx, Exec: execProcess,
	}
}

func openBrowser(url string) error {
	openers := browserOpeners(os.Getenv("BROWSER"), url)
	switch {
	case len(openers) > 0:
		// $BROWSER first (the browser workbench's machine sets BROWSER=xdg-open, bridged to the page, and has no DISPLAY).
	case runtime.GOOS == "darwin":
		openers = [][]string{{"open", url}}
	case runtime.GOOS == "windows":
		openers = [][]string{{"rundll32", "url.dll,FileProtocolHandler", url}}
	case os.Getenv("WSL_DISTRO_NAME") != "": // the Windows browser; explorer.exe exits 1 even on success
		openers = [][]string{{"wslview", url}, {"explorer.exe", url}, {"xdg-open", url}}
	case os.Getenv("SSH_CONNECTION") != "" || os.Getenv("DISPLAY") == "" && os.Getenv("WAYLAND_DISPLAY") == "":
		return errors.New("no local graphical session") // xdg-open would start and then fail silently
	default:
		openers = [][]string{{"xdg-open", url}}
	}
	var err error
	for _, o := range openers {
		cmd := exec.Command(o[0], o[1:]...)
		if err = cmd.Start(); err == nil {
			go cmd.Wait() // reap the opener; its result does not matter
			return nil
		}
	}
	return err
}

// browserOpeners reads $BROWSER the way Python's webbrowser and git web--browse do: a colon-separated list of
// commands, each tried in turn; "%s" in one is replaced by the URL, else the URL is its last argument.
func browserOpeners(env, url string) [][]string {
	var out [][]string
	for _, c := range strings.Split(env, ":") {
		f := strings.Fields(c)
		if len(f) == 0 {
			continue
		}
		replaced := false
		for i, a := range f {
			if strings.Contains(a, "%s") {
				f[i] = strings.ReplaceAll(a, "%s", url)
				replaced = true
			}
		}
		if !replaced {
			f = append(f, url)
		}
		out = append(out, f)
	}
	return out
}

// command is one entry of the command table. usage is "<args>\t<one-line summary>", e.g.
// "[words...]\tsearch the kata catalogue"; "[flags]" is appended to the args automatically.
// Sub-commands of a group are keyed "<group> <sub>" ("kata init", "review post").
// run must parse its flags (newFlags + parseArgs) before doing any work: "katalog help <cmd>"
// is "<cmd> --help".
type command struct {
	run    func(c *ctx, args []string) error
	usage  string
	hidden bool
}

// commands is filled by init functions in the command files.
var commands = map[string]command{}

// ctx is the state of one invocation.
type ctx struct {
	Env
	json         bool
	instanceFlag string

	name    string        // the command being run ("kata init"), or a group name
	fs      *flag.FlagSet // set by newFlags, for usage output
	printed bool          // printJSON already wrote stdout's one value; finish adds no envelope

	gitChecked bool // gitPreflight ran; gitErr is its result
	gitErr     error

	bridge       string // KATALOG_BRIDGE, validated; "" outside bridged mode (bridged.go)
	bridgeOrigin string // the instance's origin once a bridged session resolved it, for git's rewrite

	in *bufio.Reader // Stdin for questions, created on the first one
}

// Error is a failure with a stable code (an api code passed through, or one of the CLI's own)
// and the exit code of design.md Decision 4. Status is the HTTP status when there was one.
//
// CLI codes: usage, no_instance, needs_answer (2); not_logged_in, session_expired, login_failed (3);
// unreachable (4); not_in_attempt, wrong_branch, git_failed, git_missing, git_too_old,
// invalid_manifest, exists, wrong_account, dir_exists, device_unsupported, not_in_workspace,
// not_in_kata, not_confirmed, no_submission, no_platform_review, no_cli_build, release_unsigned,
// signature_invalid, manifest_invalid, downgrade_refused, download_mismatch, not_writable,
// update_unsupported, no_answer, no_persona, harness_missing, harness_failed, invalid_file, bridged (1).
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status,omitempty"`
	Exit    int    `json:"-"`
	Hint    string `json:"-"` // printed to stderr as "hint: …" after the message
}

func (e *Error) Error() string { return e.Message }

// withHint sets the hint and returns e, for "return failErr(…).withHint(…)".
func (e *Error) withHint(format string, a ...any) *Error {
	e.Hint = fmt.Sprintf(format, a...)
	return e
}

func newErr(code string, exit int, format string, a ...any) *Error {
	return &Error{Code: code, Message: fmt.Sprintf(format, a...), Exit: exit}
}

// usageErr: bad flags, arguments or references (exit 2, code usage).
func usageErr(format string, a ...any) *Error { return newErr("usage", 2, format, a...) }

// loginErr: a login is needed (exit 3); code is not_logged_in, session_expired or login_failed.
func loginErr(code, format string, a ...any) *Error { return newErr(code, 3, format, a...) }

// unreachableErr: the instance could not be reached or failed (exit 4, code unreachable).
func unreachableErr(format string, a ...any) *Error { return newErr("unreachable", 4, format, a...) }

// failErr: the operation failed or was refused (exit 1).
func failErr(code, format string, a ...any) *Error { return newErr(code, 1, format, a...) }

func init() {
	commands["version"] = command{run: runVersion, usage: "\tprint the version (--check: compare with the instance's)"}
}

// version is stamped at build time: -ldflags "-X gitlab.rand0m.me/share/katalog/backend/internal/cli.version=<v>".
var version string

// instanceInfo is the part of GET /api/v1/instance the CLI reads; empty fields were null.
type instanceInfo struct {
	CLIVersion    string `json:"cliVersion"`
	InstallScript string `json:"installScript"`
}

// fetchInstanceInfo reads GET /api/v1/instance anonymously, giving up after 3 s.
func fetchInstanceInfo(c *ctx, inst string) (*instanceInfo, error) {
	a := newAPIClient(c.apiBase(inst), nil)
	a.http.Timeout = 3 * time.Second
	var info instanceInfo
	if err := a.do(c.Ctx, "GET", "/api/v1/instance", nil, nil, &info); err != nil {
		return nil, err
	}
	return &info, nil
}

// versionNote is the line saying inst serves another CLI version and what to do about it, or ""
// when it serves this one or none (cli-self-update design.md Decision 16): katalog update for a
// newer version of this build's kind, the install script for the other kind. It fetches nothing;
// katalog update --check is the verified answer.
func versionNote(inst string, info *instanceInfo) string {
	running := buildVersion()
	if info == nil || info.CLIVersion == "" || info.CLIVersion == running {
		return ""
	}
	served := info.CLIVersion
	if release.KindOf(served) != buildKind {
		script := info.InstallScript
		if script == "" {
			script = inst + "/install.sh"
		}
		return fmt.Sprintf("%s serves katalog %s, a different kind of build; reinstall with: curl -fsSL %s | sh", inst, served, script)
	}
	if newer, err := release.Newer(running, served, buildKind); err == nil && !newer {
		if c, err := release.Compare(served, running); err == nil && c == 0 {
			return ""
		}
		return fmt.Sprintf("%s serves katalog %s, older than this one.", inst, served)
	}
	return fmt.Sprintf("%s serves katalog %s. To update: %s update", inst, served, progName)
}

func runVersion(c *ctx, args []string) error {
	fs := newFlags(c, "version")
	check := fs.Bool("check", false, "also show the version the instance serves")
	pos, err := parseArgs(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return usageErr("version takes no arguments")
	}
	if !*check {
		if c.json {
			return c.printJSON(map[string]string{"version": buildVersion()})
		}
		fmt.Fprintln(c.Stdout, progName, buildVersion())
		return nil
	}

	inst, info := "", (*instanceInfo)(nil)
	dir, err := configDir(c.Getenv)
	if err != nil {
		return err
	}
	creds := &credentials{}
	if !c.isBridged() {
		if creds, err = loadCredentials(dir, c.warn); err != nil {
			return err
		}
	}
	if inst, err = c.instance(creds.Current); err != nil {
		var e *Error
		if !errors.As(err, &e) || e.Code != "no_instance" {
			return err
		}
	} else if info, err = fetchInstanceInfo(c, inst); err != nil {
		return err
	}
	if c.json {
		var ij any
		if info != nil {
			cv := any(nil)
			if info.CLIVersion != "" {
				cv = info.CLIVersion
			}
			ij = map[string]any{"url": inst, "cliVersion": cv}
		}
		return c.printJSON(map[string]any{"version": buildVersion(), "instance": ij})
	}
	fmt.Fprintln(c.Stdout, progName, buildVersion())
	switch note := versionNote(inst, info); {
	case info == nil:
		fmt.Fprintln(c.Stdout, "No Katalog instance known; pass --instance <url> to compare.")
	case note != "":
		fmt.Fprintln(c.Stdout, note)
	case info.CLIVersion == "":
		fmt.Fprintf(c.Stdout, "%s serves no CLI downloads.\n", inst)
	default:
		fmt.Fprintf(c.Stdout, "%s serves this version.\n", inst)
	}
	return nil
}

// buildVersion is the stamped version, else the module version the binary was built at, else "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if bi, ok := debug.ReadBuildInfo(); ok && bi.Main.Version != "" && bi.Main.Version != "(devel)" {
		return bi.Main.Version
	}
	return "dev"
}

// Main runs the CLI and returns the process exit code.
func Main(args []string, env Env) int {
	c := &ctx{Env: env}
	for _, a := range args { // so even an early usage error answers in JSON
		if a == "--" {
			break
		}
		c.json = c.json || a == "--json" || a == "-json"
	}
	return c.finish(c.dispatch(args))
}

func isHelp(a string) bool { return a == "-h" || a == "-help" || a == "--help" }

func (c *ctx) dispatch(args []string) error {
	if len(args) == 0 {
		c.printUsage(c.Stdout, "")
		return nil
	}
	name, rest := args[0], args[1:]
	switch {
	case name == "help":
		if len(rest) == 0 {
			c.printUsage(c.Stdout, "")
			return nil
		}
		return c.dispatch(append(slices.Clone(rest), "--help"))
	case isHelp(name):
		c.printUsage(c.Stdout, "")
		return nil
	case strings.HasPrefix(name, "-"):
		return usageErr("flag %s before the command", name).withHint("put flags after the command: katalog <command> %s", name)
	}
	c.name = name
	cmd, ok := commands[name]
	if !ok && isGroup(name) {
		if len(rest) > 0 {
			if sub, found := commands[name+" "+rest[0]]; found {
				c.name, cmd, ok, rest = name+" "+rest[0], sub, true, rest[1:]
			}
		}
		if !ok {
			if len(rest) > 0 && isHelp(rest[0]) {
				c.printUsage(c.Stdout, name)
				return nil
			}
			if len(rest) == 0 {
				return usageErr("katalog %s needs a sub-command", name)
			}
			return usageErr("unknown command %q", name+" "+rest[0])
		}
	}
	if !ok {
		c.name = ""
		return usageErr("unknown command %q", name)
	}
	bridge, err := bridgeEnv(c.Getenv)
	if err != nil {
		return err
	}
	c.bridge = bridge
	return cmd.run(c, rest)
}

func isGroup(name string) bool {
	for k := range commands {
		if strings.HasPrefix(k, name+" ") {
			return true
		}
	}
	return false
}

// finish prints err the way design.md Decision 3 says and returns the exit code.
func (c *ctx) finish(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		c.printHelp(c.Stdout)
		return 0
	}
	var e *Error
	if !errors.As(err, &e) {
		if errors.Is(err, context.Canceled) && c.Ctx != nil && c.Ctx.Err() != nil {
			e = newErr("interrupted", 130, "interrupted")
		} else {
			e = newErr("error", 1, "%s", err.Error())
		}
	}
	fmt.Fprintf(c.Stderr, "katalog: %s\n", e.Message)
	if e.Hint != "" {
		fmt.Fprintf(c.Stderr, "hint: %s\n", e.Hint)
	}
	if e.Code == "usage" {
		fmt.Fprintln(c.Stderr)
		c.printHelp(c.Stderr)
	}
	if c.json && !c.printed {
		_ = c.printJSON(map[string]*Error{"error": e})
	}
	return e.Exit
}

// printHelp prints the current command's usage and flags, or the listing for a group or the
// whole CLI when no command was reached.
func (c *ctx) printHelp(w io.Writer) {
	cmd, ok := commands[c.name]
	if !ok || c.fs == nil {
		c.printUsage(w, c.name)
		return
	}
	args, summary, _ := strings.Cut(cmd.usage, "\t")
	fmt.Fprintf(w, "usage: %s %s [flags]\n", progName, strings.TrimSpace(c.name+" "+args))
	if summary != "" {
		fmt.Fprintf(w, "\n%s\n", summary)
	}
	fmt.Fprintln(w, "\nflags:")
	c.fs.SetOutput(w)
	c.fs.PrintDefaults()
	c.fs.SetOutput(io.Discard)
}

// printUsage lists the commands, or those of the group prefix.
func (c *ctx) printUsage(w io.Writer, prefix string) {
	if prefix == "" {
		fmt.Fprintf(w, "usage: %s <command> [arguments] [flags]\n", progName)
	} else {
		fmt.Fprintf(w, "usage: %s %s <command> [arguments] [flags]\n", progName, prefix)
	}
	fmt.Fprintln(w, "\ncommands:")
	names := make([]string, 0, len(commands))
	for name, cmd := range commands {
		if !cmd.hidden && (prefix == "" || name == prefix || strings.HasPrefix(name, prefix+" ")) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	for _, name := range names {
		_, summary, _ := strings.Cut(commands[name].usage, "\t")
		fmt.Fprintf(tw, "  %s\t%s\n", name, summary)
	}
	tw.Flush()
	fmt.Fprintln(w, "\nFlags go after the command. Every command takes --json (one JSON value on stdout)")
	fmt.Fprintf(w, "and --instance <url>. Run %s help <command> for its flags.\n", progName)
	if prefix == "" {
		fmt.Fprintf(w, "\nTo uninstall (logins, git settings and this binary): curl -fsSL %s/uninstall.sh | sh\n", c.knownInstance())
	}
}

// knownInstance is the instance the CLI would use, or "<instance>" when none is known or it
// cannot be resolved; for help texts only, so it never fails and never warns.
func (c *ctx) knownInstance() string {
	current := ""
	if dir, err := configDir(c.Getenv); err == nil && !c.isBridged() {
		if creds, err := loadCredentials(dir, nil); err == nil {
			current = creds.Current
		}
	}
	if inst, err := c.instance(current); err == nil {
		return inst
	}
	return "<instance>"
}

// printJSON writes v as one JSON value and a newline to stdout. A command that prints its
// result and then fails (kata validate) leaves that result as stdout's only value.
func (c *ctx) printJSON(v any) error {
	c.printed = true
	enc := json.NewEncoder(c.Stdout)
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// table writes an aligned table (two spaces between columns) to stdout.
func (c *ctx) table(header []string, rows [][]string) {
	tw := tabwriter.NewWriter(c.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, strings.Join(header, "\t"))
	for _, r := range rows {
		fmt.Fprintln(tw, strings.Join(r, "\t"))
	}
	tw.Flush()
}

// warn writes "warning: …" to stderr.
func (c *ctx) warn(format string, a ...any) {
	fmt.Fprintf(c.Stderr, "warning: "+format+"\n", a...)
}

// fmtTime formats t in local time as human output shows dates; the zero time is "-".
func fmtTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.Local().Format("2006-01-02 15:04")
}
