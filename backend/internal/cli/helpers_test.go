package cli

import (
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
	"time"
)

// run calls Main with buffers. Unset Env fields get test defaults: Dir a temp dir,
// KATALOG_CONFIG_DIR a temp dir unless the test's Getenv (or the process env) sets it,
// empty stdin, time.Now, t.Context(), and a browser that fails.
func run(t *testing.T, env Env, args ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, errb bytes.Buffer
	env.Stdout, env.Stderr = &out, &errb
	if env.Stdin == nil {
		env.Stdin = strings.NewReader("")
	}
	if env.Dir == "" {
		env.Dir = t.TempDir()
	}
	get := env.Getenv
	if get == nil {
		get = os.Getenv
	}
	cfg := t.TempDir()
	env.Getenv = func(k string) string {
		if v := get(k); v != "" || k != "KATALOG_CONFIG_DIR" {
			return v
		}
		return cfg
	}
	if env.Now == nil {
		env.Now = time.Now
	}
	if env.Ctx == nil {
		env.Ctx = t.Context()
	}
	if env.Browser == nil {
		env.Browser = func(string) error { return errors.New("no browser in tests") }
	}
	code = Main(args, env)
	return out.String(), errb.String(), code
}
