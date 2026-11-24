package gitserver

import (
	"os"
	"testing"
)

// TestMain lets the test binary act as its own hook: the integration test passes
// HookCommand {os.Args[0], "hook"}, so git runs "<test binary> hook pre-receive".
func TestMain(m *testing.M) {
	if len(os.Args) > 2 && os.Args[1] == "hook" {
		os.Exit(RunHook(os.Args[2], os.Stdin, os.Stderr, os.Getenv, nil))
	}
	os.Exit(m.Run())
}
